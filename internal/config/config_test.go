package config

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestConfig_Validate(t *testing.T) {
	t.Parallel()

	http := HTTPConfig{
		Listen:            ":8080",
		ReadTimeout:       time.Second,
		ReadHeaderTimeout: time.Second,
		WriteTimeout:      LynxRequestTimeout,
		IdleTimeout:       time.Minute,
		ShutdownTimeout:   time.Second,
	}
	lynx := LynxConfig{
		APIBase: "https://lynx.example.com",
		APIKey:  "test-key",
	}
	oauth2 := OAuth2Config{
		Enabled:             true,
		Resource:            "https://mcp.example.com/mcp",
		AuthorizationServer: "https://lynx.example.com",
		Scopes:              defaultOAuth2Scopes,
	}
	withScopes := func(scopes ...string) OAuth2Config {
		c := oauth2
		c.Scopes = scopes

		return c
	}

	tests := map[string]struct {
		givenConfig Config
		wantErr     bool
	}{
		"valid with control disabled": {
			givenConfig: Config{HTTP: http, Lynx: lynx},
		},
		"valid with control enabled": {
			givenConfig: Config{HTTP: http, Lynx: lynx, Permissions: PermissionsConfig{AllowControl: true}},
		},
		"invalid HTTP config": {
			givenConfig: Config{Lynx: lynx},
			wantErr:     true,
		},
		"invalid Lynx config": {
			givenConfig: Config{HTTP: http},
			wantErr:     true,
		},
		"valid with OAuth 2.0": {
			givenConfig: Config{HTTP: http, Lynx: LynxConfig{APIBase: lynx.APIBase}, OAuth2: oauth2},
		},
		"OAuth 2.0 with a shared API key": {
			givenConfig: Config{HTTP: http, Lynx: LynxConfig{APIBase: lynx.APIBase, APIKey: lynx.APIKey}, OAuth2: oauth2},
			wantErr:     true,
		},
		"OAuth 2.0 with control and the publish scope": {
			givenConfig: Config{
				HTTP: http, Lynx: LynxConfig{APIBase: lynx.APIBase}, OAuth2: withScopes("device:read", "mqtt:publish"),
				Permissions: PermissionsConfig{AllowControl: true},
			},
		},
		"OAuth 2.0 with control and only the publish scope": {
			givenConfig: Config{
				HTTP: http, Lynx: LynxConfig{APIBase: lynx.APIBase}, OAuth2: withScopes("openid", "mqtt:publish"),
				Permissions: PermissionsConfig{AllowControl: true},
			},
			wantErr: true,
		},
		"OAuth 2.0 with the publish scope but without control": {
			givenConfig: Config{
				HTTP: http, Lynx: LynxConfig{APIBase: lynx.APIBase}, OAuth2: withScopes("device:read", "mqtt:publish"),
			},
			wantErr: true,
		},
		"OAuth 2.0 with control but without the publish scope": {
			givenConfig: Config{
				HTTP: http, Lynx: LynxConfig{APIBase: lynx.APIBase}, OAuth2: oauth2,
				Permissions: PermissionsConfig{AllowControl: true},
			},
			wantErr: true,
		},
		"OAuth 2.0 without an API base": {
			givenConfig: Config{HTTP: http, OAuth2: oauth2},
			wantErr:     true,
		},
		"OAuth 2.0 without a resource": {
			givenConfig: Config{
				HTTP: http, Lynx: LynxConfig{APIBase: lynx.APIBase},
				OAuth2: OAuth2Config{Enabled: true, AuthorizationServer: oauth2.AuthorizationServer},
			},
			wantErr: true,
		},
		"OAuth 2.0 without an authorization server": {
			givenConfig: Config{
				HTTP: http, Lynx: LynxConfig{APIBase: lynx.APIBase},
				OAuth2: OAuth2Config{Enabled: true, Resource: oauth2.Resource},
			},
			wantErr: true,
		},
		"OAuth 2.0 with a single API scope": {
			givenConfig: Config{HTTP: http, Lynx: LynxConfig{APIBase: lynx.APIBase}, OAuth2: withScopes("device:read")},
		},
		"OAuth 2.0 without scopes": {
			givenConfig: Config{HTTP: http, Lynx: LynxConfig{APIBase: lynx.APIBase}, OAuth2: withScopes()},
			wantErr:     true,
		},
		"OAuth 2.0 with only sign-in scopes": {
			givenConfig: Config{
				HTTP: http, Lynx: LynxConfig{APIBase: lynx.APIBase}, OAuth2: withScopes("openid", "offline_access"),
			},
			wantErr: true,
		},
		"OAuth 2.0 with an MQTT scope": {
			givenConfig: Config{
				HTTP: http, Lynx: LynxConfig{APIBase: lynx.APIBase}, OAuth2: withScopes("device:read", "mqtt:subscribe"),
			},
			wantErr: true,
		},
		"OAuth 2.0 with a space in a scope": {
			givenConfig: Config{
				HTTP: http, Lynx: LynxConfig{APIBase: lynx.APIBase}, OAuth2: withScopes("openid device:read"),
			},
			wantErr: true,
		},
		"OAuth 2.0 with an empty scope": {
			givenConfig: Config{HTTP: http, Lynx: LynxConfig{APIBase: lynx.APIBase}, OAuth2: withScopes("device:read", "")},
			wantErr:     true,
		},
	}

	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			err := tt.givenConfig.Validate()
			if tt.wantErr {
				require.Error(t, err)
			} else {
				require.NoError(t, err)
			}
		})
	}
}

func TestLoad_DefaultOAuth2Scopes(t *testing.T) {
	t.Parallel()

	path := filepath.Join(t.TempDir(), "lynx-mcp.yaml")
	require.NoError(t, os.WriteFile(path, []byte(`
http:
  listen: ":8080"
  read_timeout: 1s
  read_header_timeout: 1s
  write_timeout: 30s
  idle_timeout: 1m
  shutdown_timeout: 1s
lynx:
  api_base: "https://lynx.example.com"
oauth2:
  enabled: true
  resource: "https://mcp.example.com/mcp"
  authorization_server: "https://lynx.example.com"
`), 0o600))

	cfg, err := Load(path)
	require.NoError(t, err)
	require.Equal(t, defaultOAuth2Scopes, cfg.OAuth2.Scopes)
	require.True(t, cfg.HTTP.Stateless, "sessions stay off unless http.stateless is false")
}

func TestLoad_ControlAddsPublishScope(t *testing.T) {
	t.Parallel()

	path := filepath.Join(t.TempDir(), "lynx-mcp.yaml")
	require.NoError(t, os.WriteFile(path, []byte(`
permissions:
  allow_control: true
http:
  listen: ":8080"
  read_timeout: 1s
  read_header_timeout: 1s
  write_timeout: 30s
  idle_timeout: 1m
  shutdown_timeout: 1s
lynx:
  api_base: "https://lynx.example.com"
oauth2:
  enabled: true
  resource: "https://mcp.example.com/mcp"
  authorization_server: "https://lynx.example.com"
`), 0o600))

	cfg, err := Load(path)
	require.NoError(t, err)
	require.Equal(t, append(Default().OAuth2.Scopes, "mqtt:publish"), cfg.OAuth2.Scopes)
}

func TestLoad_Sessions(t *testing.T) {
	t.Parallel()

	path := filepath.Join(t.TempDir(), "lynx-mcp.yaml")
	require.NoError(t, os.WriteFile(path, []byte(`
http:
  listen: ":8080"
  stateless: false
  read_timeout: 1s
  read_header_timeout: 1s
  write_timeout: 30s
  idle_timeout: 1m
  shutdown_timeout: 1s
lynx:
  api_base: "https://lynx.example.com"
oauth2:
  enabled: true
  resource: "https://mcp.example.com/mcp"
  authorization_server: "https://lynx.example.com"
`), 0o600))

	cfg, err := Load(path)
	require.NoError(t, err)
	require.False(t, cfg.HTTP.Stateless)
}

func TestDefault_DoesNotShareScopes(t *testing.T) {
	t.Parallel()

	cfg := Default()
	cfg.OAuth2.Scopes[0] = "changed"

	require.Equal(t, "openid", Default().OAuth2.Scopes[0])
}

func TestHTTPConfig_Validate(t *testing.T) {
	t.Parallel()

	tests := map[string]struct {
		givenChange func(*HTTPConfig)
		wantErr     bool
	}{
		"valid config": {},
		"empty listen address": {
			givenChange: func(c *HTTPConfig) { c.Listen = "" },
			wantErr:     true,
		},
		"zero read timeout": {
			givenChange: func(c *HTTPConfig) { c.ReadTimeout = 0 },
			wantErr:     true,
		},
		"negative read timeout": {
			givenChange: func(c *HTTPConfig) { c.ReadTimeout = -time.Second },
			wantErr:     true,
		},
		"zero read header timeout": {
			givenChange: func(c *HTTPConfig) { c.ReadHeaderTimeout = 0 },
			wantErr:     true,
		},
		"negative read header timeout": {
			givenChange: func(c *HTTPConfig) { c.ReadHeaderTimeout = -time.Second },
			wantErr:     true,
		},
		"zero write timeout": {
			givenChange: func(c *HTTPConfig) { c.WriteTimeout = 0 },
			wantErr:     true,
		},
		"negative write timeout": {
			givenChange: func(c *HTTPConfig) { c.WriteTimeout = -time.Second },
			wantErr:     true,
		},
		"write timeout below Lynx request timeout": {
			givenChange: func(c *HTTPConfig) { c.WriteTimeout = LynxRequestTimeout - time.Nanosecond },
			wantErr:     true,
		},
		"write timeout equals Lynx request timeout": {
			givenChange: func(c *HTTPConfig) { c.WriteTimeout = LynxRequestTimeout },
		},
		"zero idle timeout": {
			givenChange: func(c *HTTPConfig) { c.IdleTimeout = 0 },
			wantErr:     true,
		},
		"negative idle timeout": {
			givenChange: func(c *HTTPConfig) { c.IdleTimeout = -time.Second },
			wantErr:     true,
		},
		"zero shutdown timeout": {
			givenChange: func(c *HTTPConfig) { c.ShutdownTimeout = 0 },
			wantErr:     true,
		},
		"negative shutdown timeout": {
			givenChange: func(c *HTTPConfig) { c.ShutdownTimeout = -time.Second },
			wantErr:     true,
		},
		"positive timeout boundaries": {
			givenChange: func(c *HTTPConfig) {
				c.ReadTimeout = time.Nanosecond
				c.ReadHeaderTimeout = time.Nanosecond
				c.WriteTimeout = LynxRequestTimeout
				c.IdleTimeout = time.Nanosecond
				c.ShutdownTimeout = time.Nanosecond
			},
		},
	}

	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			givenConfig := HTTPConfig{
				Listen:            ":8080",
				ReadTimeout:       time.Second,
				ReadHeaderTimeout: time.Second,
				WriteTimeout:      time.Minute,
				IdleTimeout:       time.Minute,
				ShutdownTimeout:   time.Second,
			}
			if tt.givenChange != nil {
				tt.givenChange(&givenConfig)
			}

			err := givenConfig.Validate()
			if tt.wantErr {
				require.Error(t, err)
			} else {
				require.NoError(t, err)
			}
		})
	}
}

func TestLynxConfig_Validate(t *testing.T) {
	t.Parallel()

	tests := map[string]struct {
		givenConfig LynxConfig
		wantErr     bool
	}{
		"HTTPS API": {
			givenConfig: LynxConfig{APIBase: "https://lynx.example.com", APIKey: "test-key"},
		},
		"HTTP API with port and path": {
			givenConfig: LynxConfig{APIBase: "http://localhost:8080/api", APIKey: "test-key"},
		},
		"missing API key": {
			givenConfig: LynxConfig{APIBase: "https://lynx.example.com"},
			wantErr:     true,
		},
		"empty API base": {
			givenConfig: LynxConfig{APIKey: "test-key"},
			wantErr:     true,
		},
		"malformed API URL": {
			givenConfig: LynxConfig{APIBase: "https://lynx.example.com/%zz", APIKey: "test-key"},
			wantErr:     true,
		},
		"relative API path": {
			givenConfig: LynxConfig{APIBase: "/api", APIKey: "test-key"},
			wantErr:     true,
		},
		"API URL without host": {
			givenConfig: LynxConfig{APIBase: "https:///api", APIKey: "test-key"},
			wantErr:     true,
		},
		"unsupported API scheme": {
			givenConfig: LynxConfig{APIBase: "ftp://lynx.example.com", APIKey: "test-key"},
			wantErr:     true,
		},
	}

	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			err := tt.givenConfig.Validate()
			if tt.wantErr {
				require.Error(t, err)
			} else {
				require.NoError(t, err)
			}
		})
	}
}
