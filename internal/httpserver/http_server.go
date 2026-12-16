package httpserver

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/modelcontextprotocol/go-sdk/auth"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/modelcontextprotocol/go-sdk/oauthex"

	"lynx-mcp/internal/config"
	"lynx-mcp/internal/oauth"
)

// protectedResourcePath is where RFC 9728 protected resource metadata is served.
const protectedResourcePath = "/.well-known/oauth-protected-resource"

// Server exposes the Lynx service through MCP over HTTP.
type Server struct {
	// Service serves every request when OAuth2 is nil.
	Service mcpService
	// ServiceForToken creates a service that calls Lynx with a client's access token.
	// It is required when OAuth2 is set.
	ServiceForToken func(token string) mcpService
	// OAuth2 requires a Lynx access token on every MCP request when set.
	OAuth2 *OAuth2
	// Stateless serves MCP without sessions. Each POST is handled on its own, with no
	// Mcp-Session-Id, and GET and DELETE return 405 Method Not Allowed.
	Stateless bool
}

// OAuth2 configures the server as an OAuth 2.0 protected resource.
type OAuth2 struct {
	// Verifier checks bearer tokens. The TokenInfo it returns must carry the token; see oauth.Token.
	Verifier auth.TokenVerifier
	// Metadata is served as protected resource metadata. Metadata.Resource is the public MCP URL.
	Metadata *oauthex.ProtectedResourceMetadata
}

// Open serves HTTP requests until the context is canceled or the server fails.
func (s *Server) Open(ctx context.Context, cfg config.HTTPConfig) error {
	httpServer := &http.Server{
		Addr:              cfg.Listen,
		Handler:           s.routes(),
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

func (s *Server) routes() http.Handler {
	routes := chi.NewRouter()
	routes.Use(middleware.Logger)

	if s.OAuth2 == nil {
		routes.Handle("/mcp", s.mcpHandler())

		return routes
	}

	metadataURL, metadataPath := protectedResourceMetadataURL(s.OAuth2.Metadata.Resource)
	metadataHandler := auth.ProtectedResourceMetadataHandler(s.OAuth2.Metadata)
	routes.Handle(metadataPath, metadataHandler)

	if metadataPath != protectedResourcePath {
		routes.Handle(protectedResourcePath, metadataHandler)
	}

	requireToken := auth.RequireBearerToken(s.OAuth2.Verifier, &auth.RequireBearerTokenOptions{
		ResourceMetadataURL: metadataURL,
		// Lynx tokens are opaque and the userinfo response has no expiry; the verifier
		// rechecks each token with Lynx after a short cache period instead.
		AllowMissingExpiration: true,
	})
	routes.Handle("/mcp", withChallengeScope(requireToken(s.mcpHandler()), s.OAuth2.Metadata.ScopesSupported))

	return routes
}

// withChallengeScope adds the scopes to the WWW-Authenticate challenge of a 401 response,
// so that MCP clients request them when they sign in (RFC 6750 section 3). The SDK can only
// add scopes that it also requires in the token, and Lynx does not tell which scopes a
// token has.
func withChallengeScope(next http.Handler, scopes []string) http.Handler {
	if len(scopes) == 0 {
		return next
	}

	scope := fmt.Sprintf("scope=%q", strings.Join(scopes, " "))

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		next.ServeHTTP(&challengeScopeWriter{ResponseWriter: w, scope: scope}, r)
	})
}

// challengeScopeWriter adds a scope parameter to a Bearer challenge when a 401 is written.
type challengeScopeWriter struct {
	http.ResponseWriter

	scope       string
	wroteHeader bool
}

func (w *challengeScopeWriter) WriteHeader(code int) {
	if !w.wroteHeader && code == http.StatusUnauthorized {
		header := w.Header()
		challenge := header.Get("WWW-Authenticate")

		if strings.HasPrefix(challenge, "Bearer ") && !strings.Contains(challenge, "scope=") {
			header.Set("WWW-Authenticate", challenge+", "+w.scope)
		}
	}

	w.wroteHeader = true
	w.ResponseWriter.WriteHeader(code)
}

func (w *challengeScopeWriter) Write(b []byte) (int, error) {
	w.wroteHeader = true

	return w.ResponseWriter.Write(b)
}

// Unwrap lets http.ResponseController reach the underlying writer, which the
// streamable MCP transport uses to flush events.
func (w *challengeScopeWriter) Unwrap() http.ResponseWriter {
	return w.ResponseWriter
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

// service returns the service to use for a tool call.
func (s *Server) service(req *mcp.CallToolRequest) (mcpService, error) {
	if s.OAuth2 == nil {
		return s.Service, nil
	}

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
