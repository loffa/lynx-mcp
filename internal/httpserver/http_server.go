package httpserver

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"

	"github.com/IoTOpen/go-lynx"
	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/modelcontextprotocol/go-sdk/auth"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/modelcontextprotocol/go-sdk/oauthex"

	"lynx-mcp/internal/config"
	"lynx-mcp/internal/mqttapi"
	"lynx-mcp/internal/oauth"
	"lynx-mcp/internal/service"
)

// protectedResourcePath is where RFC 9728 protected resource metadata is served.
const protectedResourcePath = "/.well-known/oauth-protected-resource"

// Server is an HTTP server that can be opened.
type Server interface {
	Open(ctx context.Context, cfg config.HTTPConfig) error
}

// serviceProvider is something that can return a mcpService.
type serviceProvider interface {
	// service returns the service to use for a tool call.
	service(req *mcp.CallToolRequest) (mcpService, error)
}

// PlainServer exposes the Lynx service through MCP over HTTP.
type PlainServer struct {
	// Service serves every request when OAuth2 is nil.
	Service mcpService
	// Stateless serves MCP without sessions. Each POST is handled on its own, with no
	// Mcp-Session-Id, and GET and DELETE return 405 Method Not Allowed.
	Stateless bool
}

// NewPlainServer creates a server that uses the same service for every request.
func NewPlainServer(svc mcpService, stateless bool) *PlainServer {
	return &PlainServer{
		Service:   svc,
		Stateless: stateless,
	}
}

// Open serves HTTP requests until the context is canceled or the server fails.
func (s *PlainServer) Open(ctx context.Context, cfg config.HTTPConfig) error {
	return open(ctx, cfg, s.routes())
}

func (s *PlainServer) routes() http.Handler {
	routes := chi.NewRouter()

	routes.Use(middleware.Logger)
	routes.Handle("/mcp", mcpHandlers(s, s.Stateless))

	return routes
}

func (s *PlainServer) service(_ *mcp.CallToolRequest) (mcpService, error) {
	return s.Service, nil
}

// OAuth2Server configures the server as an OAuth 2.0 protected resource.
type OAuth2Server struct {
	// Verifier checks bearer tokens. The TokenInfo it returns must carry the token; see oauth.Token.
	Verifier auth.TokenVerifier
	// Metadata is served as protected resource metadata. Metadata.Resource is the public MCP URL.
	Metadata *oauthex.ProtectedResourceMetadata
	// ServiceForToken creates a service that calls Lynx with a client's access token.
	// It is required when OAuth2 is set.
	ServiceForToken func(token string) mcpService
	// Stateless serves MCP without sessions. Each POST is handled on its own, with no
	// Mcp-Session-Id, and GET and DELETE return 405 Method Not Allowed.
	Stateless bool
}

// NewOauth2Server creates a server that uses each caller's verified Lynx access token.
func NewOauth2Server(cfg *config.Config, httpClient *http.Client) Server {
	apiBase := strings.TrimSuffix(cfg.Lynx.APIBase, "/")
	verifier := &oauth.Verifier{
		UserInfoURL: apiBase + "/api/v2/oauth2/userinfo",
		HTTPClient:  httpClient,
	}

	return &OAuth2Server{
		Verifier: verifier.Verify,
		Metadata: &oauthex.ProtectedResourceMetadata{
			Resource:               cfg.OAuth2.Resource,
			AuthorizationServers:   []string{cfg.OAuth2.AuthorizationServer},
			ScopesSupported:        cfg.OAuth2.Scopes,
			BearerMethodsSupported: []string{"header"},
			ResourceName:           "IoT Open Lynx",
		},
		ServiceForToken: func(token string) mcpService {
			bearer := lynx.AuthBearer{Token: token}
			client := lynx.NewClient(&lynx.Options{
				Authenticator: bearer,
				APIBase:       cfg.Lynx.APIBase,
				HTTPClient:    httpClient,
			})

			return &service.Service{
				V3Client:    client.V3(),
				V2Client:    client,
				MQTTClient:  &mqttapi.Publisher{APIBase: cfg.Lynx.APIBase, Auth: bearer, HTTPClient: httpClient},
				Permissions: cfg.Permissions,
			}
		},
		Stateless: cfg.HTTP.Stateless,
	}
}

// Open serves HTTP requests until the context is canceled or the server fails.
func (s *OAuth2Server) Open(ctx context.Context, cfg config.HTTPConfig) error {
	return open(ctx, cfg, s.routes())
}

func (s *OAuth2Server) routes() http.Handler {
	routes := chi.NewRouter()
	routes.Use(middleware.Logger)

	metadataURL, metadataPath := protectedResourceMetadataURL(s.Metadata.Resource)
	metadataHandler := auth.ProtectedResourceMetadataHandler(s.Metadata)
	routes.Handle(metadataPath, metadataHandler)

	if metadataPath != protectedResourcePath {
		routes.Handle(protectedResourcePath, metadataHandler)
	}

	requireToken := auth.RequireBearerToken(s.Verifier, &auth.RequireBearerTokenOptions{
		ResourceMetadataURL: metadataURL,
		// Lynx tokens are opaque and the userinfo response has no expiry; the verifier
		// rechecks each token with Lynx after a short cache period instead.
		AllowMissingExpiration: true,
	})
	routes.Handle("/mcp", challengeScopeMiddleware(requireToken(mcpHandlers(s, s.Stateless)), s.Metadata.ScopesSupported))

	return routes
}

func (s *OAuth2Server) service(req *mcp.CallToolRequest) (mcpService, error) {
	var info *auth.TokenInfo
	if req != nil && req.Extra != nil {
		info = req.Extra.TokenInfo
	}

	token, ok := oauth.Token(info)
	if !ok || s.ServiceForToken == nil {
		return nil, errors.New("the request has no verified Lynx access token")
	}

	return s.ServiceForToken(token), nil
}

func open(ctx context.Context, cfg config.HTTPConfig, handler http.Handler) error {
	httpServer := &http.Server{
		Addr:              cfg.Listen,
		Handler:           handler,
		ReadTimeout:       cfg.ReadTimeout,
		ReadHeaderTimeout: cfg.ReadHeaderTimeout,
		WriteTimeout:      cfg.WriteTimeout,
		IdleTimeout:       cfg.IdleTimeout,
	}

	shutdown := make(chan error, 1)

	go func() {
		<-ctx.Done()

		shutdownCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), cfg.ShutdownTimeout)
		defer cancel()

		if err := httpServer.Shutdown(shutdownCtx); err != nil {
			if closeErr := httpServer.Close(); closeErr != nil {
				err = errors.Join(err, fmt.Errorf("failed to close HTTP server: %w", closeErr))
			}

			shutdown <- fmt.Errorf("failed to shut down HTTP server: %w", err)

			return
		}

		shutdown <- nil
	}()

	err := httpServer.ListenAndServe()
	if errors.Is(err, http.ErrServerClosed) {
		return <-shutdown
	}

	return fmt.Errorf("failed to start HTTP server connections: %w", err)
}

// protectedResourceMetadataURL returns the RFC 9728 metadata URL for a resource, and its path.
// The resource is validated by config, so it is an absolute URL.
func protectedResourceMetadataURL(resource string) (string, string) {
	parsed, err := url.Parse(resource)
	if err != nil {
		return "", protectedResourcePath
	}

	path := protectedResourcePath + strings.TrimSuffix(parsed.EscapedPath(), "/")
	metadata := url.URL{Scheme: parsed.Scheme, Host: parsed.Host, Path: path}

	return metadata.String(), path
}
