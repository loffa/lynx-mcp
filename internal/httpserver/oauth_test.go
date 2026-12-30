package httpserver

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/auth"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/modelcontextprotocol/go-sdk/oauthex"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"lynx-mcp/internal/config"
	"lynx-mcp/internal/domain"
	"lynx-mcp/internal/oauth"
)

// fakeVerifier accepts the tokens in users, mapped to their user IDs.
func fakeVerifier(users map[string]string) auth.TokenVerifier {
	return func(_ context.Context, token string, _ *http.Request) (*auth.TokenInfo, error) {
		userID, ok := users[token]
		if !ok {
			return nil, fmt.Errorf("%w: unknown token", auth.ErrInvalidToken)
		}

		return oauth.NewTokenInfo(userID, token), nil
	}
}

func newOAuth2Server(serviceForToken func(string) mcpService) *OAuth2Server {
	return &OAuth2Server{
		ServiceForToken: serviceForToken,
		Verifier:        fakeVerifier(map[string]string{"token-a": "1", "token-b": "2"}),
		Metadata: &oauthex.ProtectedResourceMetadata{
			Resource:             "https://mcp.example.com/mcp",
			AuthorizationServers: []string{"https://lynx.example.com"},
			ScopesSupported:      []string{"openid", "device:read"},
		},
	}
}

func TestNewOauth2Server(t *testing.T) {
	t.Parallel()

	type lynxRequest struct{ path, authorization string }
	requests := make(chan lynxRequest, 4)
	lynxServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests <- lynxRequest{r.URL.Path, r.Header.Get("Authorization")}
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/api/v2/oauth2/userinfo":
			_, _ = w.Write([]byte(`{"sub":"user-1"}`))
		case "/api/v2/installationinfo":
			_, _ = w.Write([]byte(`[]`))
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(lynxServer.Close)

	cfg := &config.Config{
		HTTP: config.HTTPConfig{Stateless: true},
		Lynx: config.LynxConfig{APIBase: lynxServer.URL + "/"},
		OAuth2: config.OAuth2Config{
			Resource:            "https://mcp.example.com/mcp",
			AuthorizationServer: "https://lynx.example.com",
			Scopes:              []string{"openid", "installation:read"},
		},
	}
	s, ok := NewOauth2Server(cfg, lynxServer.Client()).(*OAuth2Server)
	require.True(t, ok)
	handler := s.routes()

	metadataResponse := httptest.NewRecorder()
	handler.ServeHTTP(metadataResponse, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/.well-known/oauth-protected-resource/mcp", nil))
	require.Equal(t, http.StatusOK, metadataResponse.Code)
	var metadata oauthex.ProtectedResourceMetadata
	require.NoError(t, json.Unmarshal(metadataResponse.Body.Bytes(), &metadata))
	assert.Equal(t, cfg.OAuth2.Resource, metadata.Resource)
	assert.Equal(t, []string{cfg.OAuth2.AuthorizationServer}, metadata.AuthorizationServers)
	assert.Equal(t, cfg.OAuth2.Scopes, metadata.ScopesSupported)

	for _, token := range []string{"token-a", "token-b"} {
		body := `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"iot_list_installations","arguments":{}}}`
		request := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/mcp", strings.NewReader(body))
		request.Header.Set("Content-Type", "application/json")
		request.Header.Set("Accept", "application/json, text/event-stream")
		request.Header.Set("Authorization", "Bearer "+token)
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, request)
		require.Equal(t, http.StatusOK, response.Code, response.Body.String())
		assert.Empty(t, response.Header().Get("Mcp-Session-Id"))
		var rpcResponse struct {
			Result struct {
				IsError bool `json:"isError"`
			} `json:"result"`
			Error json.RawMessage `json:"error"`
		}
		require.NoError(t, json.Unmarshal(response.Body.Bytes(), &rpcResponse))
		assert.Empty(t, rpcResponse.Error, response.Body.String())
		assert.False(t, rpcResponse.Result.IsError, response.Body.String())
		require.Len(t, requests, 2, response.Body.String())
		assert.Equal(t, lynxRequest{"/api/v2/oauth2/userinfo", "Bearer " + token}, <-requests)
		assert.Equal(t, lynxRequest{"/api/v2/installationinfo", "Bearer " + token}, <-requests)
	}
}

func TestNewOauth2Server_ControlUsesCallerToken(t *testing.T) {
	t.Parallel()

	published := make(chan string, 1)
	lynxServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/api/v2/oauth2/userinfo":
			_, _ = w.Write([]byte(`{"sub":"user-1"}`))
		case "/api/v2/installation/42":
			_, _ = w.Write([]byte(`{"id":42,"client_id":100}`))
		case "/api/v2/functionx/42/7":
			_, _ = w.Write([]byte(`{"id":7,"installation_id":42,"meta":{"topic_write":"actuator/set"}}`))
		case "/api/v2/mqtt/publish/42":
			published <- r.Header.Get("Authorization")
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(lynxServer.Close)

	s, ok := NewOauth2Server(&config.Config{
		Lynx:        config.LynxConfig{APIBase: lynxServer.URL},
		Permissions: config.PermissionsConfig{AllowControl: true},
	}, lynxServer.Client()).(*OAuth2Server)
	require.True(t, ok)

	writes := []domain.ControlWrite{{TopicKey: "topic_write", Value: 1}}
	result, err := s.ServiceForToken("token-a").ControlFunction(t.Context(), 42, 7, writes)
	require.NoError(t, err)
	assert.Equal(t, "submitted", result.Writes[0].Status)
	assert.Equal(t, "Bearer token-a", <-published)
}

func TestOAuth2Server_Routes(t *testing.T) {
	t.Parallel()

	initialize := `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-11-25","capabilities":{},"clientInfo":{"name":"test-client","version":"1.0.0"}}}`
	tests := map[string]struct {
		givenMethod   string
		givenPath     string
		givenToken    string
		wantStatus    int
		wantChallenge bool
		wantMetadata  bool
	}{
		"path-specific metadata": {givenMethod: http.MethodGet, givenPath: "/.well-known/oauth-protected-resource/mcp", wantStatus: http.StatusOK, wantMetadata: true},
		"root metadata":          {givenMethod: http.MethodGet, givenPath: "/.well-known/oauth-protected-resource", wantStatus: http.StatusOK, wantMetadata: true},
		"MCP without a token":    {givenMethod: http.MethodPost, givenPath: "/mcp", wantStatus: http.StatusUnauthorized, wantChallenge: true},
		"MCP with an unknown token": {
			givenMethod: http.MethodPost, givenPath: "/mcp", givenToken: "wrong", wantStatus: http.StatusUnauthorized, wantChallenge: true,
		},
		"MCP with a valid token": {givenMethod: http.MethodPost, givenPath: "/mcp", givenToken: "token-a", wantStatus: http.StatusOK},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			handler := newOAuth2Server(func(string) mcpService { return &mcpServiceMock{} }).routes()
			request := httptest.NewRequestWithContext(t.Context(), tt.givenMethod, tt.givenPath, nil)
			if tt.givenMethod == http.MethodPost {
				request = httptest.NewRequestWithContext(t.Context(), tt.givenMethod, tt.givenPath, strings.NewReader(initialize))
				request.Header.Set("Content-Type", "application/json")
				request.Header.Set("Accept", "application/json, text/event-stream")
			}
			if tt.givenToken != "" {
				request.Header.Set("Authorization", "Bearer "+tt.givenToken)
			}
			recorder := httptest.NewRecorder()
			handler.ServeHTTP(recorder, request)

			assert.Equal(t, tt.wantStatus, recorder.Code)
			if tt.wantChallenge {
				assert.Equal(t,
					`Bearer resource_metadata="https://mcp.example.com/.well-known/oauth-protected-resource/mcp", scope="openid device:read"`,
					recorder.Header().Get("WWW-Authenticate"))
			}
			if tt.wantMetadata {
				var metadata oauthex.ProtectedResourceMetadata
				require.NoError(t, json.Unmarshal(recorder.Body.Bytes(), &metadata))
				assert.Equal(t, "https://mcp.example.com/mcp", metadata.Resource)
				assert.Equal(t, []string{"https://lynx.example.com"}, metadata.AuthorizationServers)
				assert.Equal(t, []string{"openid", "device:read"}, metadata.ScopesSupported)
			}
		})
	}
}

func TestOAuth2Server_ToolsUseCallerToken(t *testing.T) {
	t.Parallel()

	tokens := make(chan string, 1)
	s := newOAuth2Server(func(token string) mcpService {
		tokens <- token

		return &mcpServiceMock{ListInstallationsFunc: func() (*domain.ListInstallationsResult, error) {
			return &domain.ListInstallationsResult{}, nil
		}}
	})
	httpServer := httptest.NewServer(s.routes())
	t.Cleanup(httpServer.Close)

	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	t.Cleanup(cancel)

	client := mcp.NewClient(&mcp.Implementation{Name: "test-client", Version: "1.0.0"}, nil)
	session, err := client.Connect(ctx, &mcp.StreamableClientTransport{
		Endpoint:             httpServer.URL + "/mcp",
		HTTPClient:           &http.Client{Transport: bearerTransport{token: "token-b"}},
		DisableStandaloneSSE: true,
	}, nil)
	require.NoError(t, err)
	t.Cleanup(func() { assert.NoError(t, session.Close()) })

	result, err := session.CallTool(ctx, &mcp.CallToolParams{Name: "iot_list_installations", Arguments: map[string]any{}})
	require.NoError(t, err)
	assert.False(t, result.IsError)
	assert.Equal(t, "token-b", <-tokens)
}

// TestOAuth2Server_Stateless sends requests the way a client without sessions does:
// each POST on its own, with no initialize first and no Mcp-Session-Id.
func TestOAuth2Server_Stateless(t *testing.T) {
	t.Parallel()

	listTools := `{"jsonrpc":"2.0","id":1,"method":"tools/list"}`
	callTool := `{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"iot_list_installations","arguments":{}}}`
	tests := map[string]struct {
		givenStateless bool
		givenMethod    string
		givenBody      string
		givenToken     string
		wantStatus     int
		wantRPCError   bool
		wantToken      string
	}{
		"stateless lists tools without a session":        {givenStateless: true, givenMethod: http.MethodPost, givenBody: listTools, givenToken: "token-a", wantStatus: http.StatusOK},
		"stateless calls a tool with the caller's token": {givenStateless: true, givenMethod: http.MethodPost, givenBody: callTool, givenToken: "token-b", wantStatus: http.StatusOK, wantToken: "token-b"},
		"stateless still requires a token":               {givenStateless: true, givenMethod: http.MethodPost, givenBody: listTools, wantStatus: http.StatusUnauthorized},
		"stateless has no stream to GET":                 {givenStateless: true, givenMethod: http.MethodGet, givenToken: "token-a", wantStatus: http.StatusMethodNotAllowed},
		"sessions require initialize first": {
			givenMethod: http.MethodPost, givenBody: listTools, givenToken: "token-a", wantStatus: http.StatusOK, wantRPCError: true,
		},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			tokens := make(chan string, 1)
			s := newOAuth2Server(func(token string) mcpService {
				tokens <- token

				return &mcpServiceMock{ListInstallationsFunc: func() (*domain.ListInstallationsResult, error) {
					return &domain.ListInstallationsResult{}, nil
				}}
			})
			s.Stateless = tt.givenStateless
			request := httptest.NewRequestWithContext(t.Context(), tt.givenMethod, "/mcp", strings.NewReader(tt.givenBody))
			request.Header.Set("Content-Type", "application/json")
			request.Header.Set("Accept", "application/json, text/event-stream")
			if tt.givenToken != "" {
				request.Header.Set("Authorization", "Bearer "+tt.givenToken)
			}
			recorder := httptest.NewRecorder()
			s.routes().ServeHTTP(recorder, request)

			assert.Equal(t, tt.wantStatus, recorder.Code, recorder.Body.String())
			assert.Empty(t, recorder.Header().Get("Mcp-Session-Id"))
			if tt.wantStatus == http.StatusOK {
				var response struct {
					Result json.RawMessage `json:"result"`
					Error  json.RawMessage `json:"error"`
				}
				require.NoError(t, json.Unmarshal(recorder.Body.Bytes(), &response))
				assert.Equal(t, tt.wantRPCError, len(response.Error) > 0, recorder.Body.String())
				assert.Equal(t, !tt.wantRPCError, len(response.Result) > 0, recorder.Body.String())
			}
			if tt.wantToken != "" {
				select {
				case got := <-tokens:
					assert.Equal(t, tt.wantToken, got)
				default:
					t.Error("the tool did not call Lynx")
				}
			}
		})
	}
}

func TestOAuth2Server_ServiceRequiresVerifiedToken(t *testing.T) {
	t.Parallel()

	s := newOAuth2Server(func(string) mcpService { return &mcpServiceMock{} })

	_, err := s.service(&mcp.CallToolRequest{})
	require.Error(t, err)

	_, err = s.service(&mcp.CallToolRequest{Extra: &mcp.RequestExtra{TokenInfo: &auth.TokenInfo{UserID: "1"}}})
	require.Error(t, err)

	got, err := s.service(&mcp.CallToolRequest{Extra: &mcp.RequestExtra{TokenInfo: oauth.NewTokenInfo("1", "token-a")}})
	require.NoError(t, err)
	assert.NotNil(t, got)
}

type bearerTransport struct {
	token string
}

func (b bearerTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	r = r.Clone(r.Context())
	r.Header.Set("Authorization", "Bearer "+b.token)

	return http.DefaultTransport.RoundTrip(r)
}
