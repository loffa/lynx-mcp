package config

import (
	"fmt"
	"log/slog"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/spf13/viper"
)

// LynxRequestTimeout bounds individual requests to the Lynx API.
const LynxRequestTimeout = 30 * time.Second

// Config holds the server, Lynx connection, and permission settings.
type Config struct {
	HTTP        HTTPConfig        `mapstructure:"http"`
	Lynx        LynxConfig        `mapstructure:"lynx"`
	Permissions PermissionsConfig `mapstructure:"permissions"`
	OAuth2      OAuth2Config      `mapstructure:"oauth2"`
}

// OAuth2Config makes the server an OAuth 2.0 protected resource. Each MCP client then
// signs in with Lynx and calls the server with its own Lynx access token, which the
// server uses for the Lynx requests it makes on the client's behalf.
type OAuth2Config struct {
	Enabled bool `mapstructure:"enabled"`
	// Resource is the public URL of the MCP endpoint, such as https://mcp.example.com/mcp.
	Resource string `mapstructure:"resource"`
	// AuthorizationServer is the issuer URL of the Lynx OAuth 2.0 authorization server.
	AuthorizationServer string `mapstructure:"authorization_server"`
	// Scopes are the scopes that clients should request from Lynx. Load uses
	// defaultOAuth2Scopes when the setting is missing.
	Scopes []string `mapstructure:"scopes"`
}

// defaultOAuth2Scopes cover the read-only tools: openid and offline_access for sign-in
// and refresh, and the Lynx API scopes that the tools' REST calls need.
var defaultOAuth2Scopes = []string{
	"openid",
	"offline_access",
	"installation:read",
	"device:read",
	"log:read",
	"schedule:read",
	"edge:read",
}

// PermissionsConfig controls access to operations that change objects or states.
type PermissionsConfig struct {
	AllowControl bool `mapstructure:"allow_control"`
}

// HTTPConfig defines the listening address and HTTP server timeouts.
type HTTPConfig struct {
	Listen            string        `mapstructure:"listen"`
	ReadTimeout       time.Duration `mapstructure:"read_timeout"`
	ReadHeaderTimeout time.Duration `mapstructure:"read_header_timeout"`
	WriteTimeout      time.Duration `mapstructure:"write_timeout"`
	IdleTimeout       time.Duration `mapstructure:"idle_timeout"`
	ShutdownTimeout   time.Duration `mapstructure:"shutdown_timeout"`
	// Stateless serves MCP without sessions: every POST stands alone, and GET and DELETE
	// return 405. It defaults to true because ChatGPT works only in this mode.
	Stateless bool `mapstructure:"stateless"`
}

// LynxConfig configures authentication and connections to Lynx.
type LynxConfig struct {
	APIBase string     `mapstructure:"api_base"`
	APIKey  string     `mapstructure:"api_key"`
	MQTT    MQTTConfig `mapstructure:"mqtt"`
}

// MQTTConfig identifies the broker and this server's MQTT client.
type MQTTConfig struct {
	Broker   string `mapstructure:"broker"`
	ClientID string `mapstructure:"client_id"`
}

// Validate checks the HTTP, Lynx, and OAuth 2.0 configuration.
func (c *Config) Validate() error {
	if err := c.HTTP.Validate(); err != nil {
		return fmt.Errorf("http config invalid: %w", err)
	}

	if c.OAuth2.Enabled {
		if err := c.OAuth2.Validate(); err != nil {
			return fmt.Errorf("oauth2 config invalid: %w", err)
		}

		if err := validateHTTPURL("api_base", c.Lynx.APIBase); err != nil {
			return fmt.Errorf("lynx config invalid: %w", err)
		}

		// Every client authenticates with its own token. A configured key would go
		// unused, so it most likely means the configuration is mixed up.
		if c.Lynx.APIKey != "" {
			return fmt.Errorf("lynx config invalid: api_key must be empty when oauth2 is enabled")
		}

		// Control publishes over MQTT, which still uses one shared connection.
		if c.Permissions.AllowControl {
			return fmt.Errorf("permissions.allow_control is not supported when oauth2 is enabled")
		}

		return nil
	}

	if err := c.Lynx.Validate(); err != nil {
		return fmt.Errorf("lynx config invalid: %w", err)
	}

	return nil
}

// Validate checks the resource and authorization server URLs and the scopes.
func (c *OAuth2Config) Validate() error {
	if err := validateHTTPURL("resource", c.Resource); err != nil {
		return err
	}

	if err := validateHTTPURL("authorization_server", c.AuthorizationServer); err != nil {
		return err
	}

	return validateScopes(c.Scopes)
}

// validateScopes keeps MQTT out of the scopes and requires at least one Lynx API scope.
//
// The server does not use MQTT in OAuth 2.0 mode, so a token with MQTT scopes would only
// grant access the server never needs. An API scope is required because Lynx gives a
// token with no API scope (only openid, offline_access, and similar) an empty permission
// list, which the Lynx MQTT broker currently treats as all of the user's permissions.
func validateScopes(scopes []string) error {
	hasAPIScope := false

	for _, scope := range scopes {
		switch {
		case scope == "" || strings.ContainsAny(scope, " \t\r\n\"\\"):
			return fmt.Errorf("scopes must not be empty or contain spaces or quotes: %q", scope)
		case strings.HasPrefix(scope, "mqtt:"):
			return fmt.Errorf("scope %q is not allowed: MQTT is not used when oauth2 is enabled", scope)
		case strings.Contains(scope, ":"):
			hasAPIScope = true
		}
	}

	if !hasAPIScope {
		return fmt.Errorf("scopes must include at least one Lynx API scope, such as installation:read")
	}

	return nil
}

// Validate checks the API credentials, base URL, and MQTT configuration.
func (c *LynxConfig) Validate() error {
	if c.APIKey == "" {
		return fmt.Errorf("api_key can not be empty")
	}

	if err := validateHTTPURL("api_base", c.APIBase); err != nil {
		return err
	}

	if err := c.MQTT.Validate(); err != nil {
		return fmt.Errorf("MQTT config invalid: %w", err)
	}

	return nil
}

func validateHTTPURL(name, value string) error {
	parsed, err := url.ParseRequestURI(value)
	if err != nil || parsed.Scheme == "" || parsed.Host == "" {
		return fmt.Errorf("%s must be an absolute URL", name)
	}

	switch parsed.Scheme {
	case "http", "https":
		return nil
	default:
		return fmt.Errorf("%s must use HTTP or HTTPS", name)
	}
}

// Validate checks the broker URL scheme and MQTT client ID.
func (c *MQTTConfig) Validate() error {
	broker, err := url.ParseRequestURI(c.Broker)
	if err != nil || broker.Host == "" {
		return fmt.Errorf("broker must be an absolute MQTT broker URL")
	}

	switch broker.Scheme {
	case "tcp", "mqtt", "ssl", "tls", "mqtts", "mqtt+ssl", "tcps", "ws", "wss":
	default:
		return fmt.Errorf("broker must use a supported MQTT or WebSocket scheme")
	}

	if strings.TrimSpace(c.ClientID) == "" || strings.ContainsRune(c.ClientID, '\x00') {
		return fmt.Errorf("client_id must be nonempty and contain no null characters")
	}

	return nil
}

// Validate checks the listening address and timeout constraints.
func (c *HTTPConfig) Validate() error {
	if c.Listen == "" {
		return fmt.Errorf("listen can not be empty")
	}

	if c.ReadTimeout <= 0 {
		return fmt.Errorf("read_timeout must be greater than zero")
	}

	if c.ReadHeaderTimeout <= 0 {
		return fmt.Errorf("read_header_timeout must be greater than zero")
	}

	if c.WriteTimeout <= 0 {
		return fmt.Errorf("write_timeout must be greater than zero")
	}

	if c.WriteTimeout < LynxRequestTimeout {
		return fmt.Errorf("write_timeout must be at least %s to support Lynx requests", LynxRequestTimeout)
	}

	if c.IdleTimeout <= 0 {
		return fmt.Errorf("idle_timeout must be greater than zero")
	}

	if c.ShutdownTimeout <= 0 {
		return fmt.Errorf("shutdown_timeout must be greater than zero")
	}

	return nil
}

// Default returns the full Config with defaults set.
func Default() *Config {
	return &Config{
		HTTP: HTTPConfig{
			Stateless: true,
		},
		OAuth2: OAuth2Config{
			// Unmarshal writes into an existing slice, so the shared defaults must be copied.
			Scopes: slices.Clone(defaultOAuth2Scopes),
		},
	}
}

// Load reads and validates a configuration file. An empty path uses the default search locations.
func Load(filePath string) (*Config, error) {
	v := viper.New()

	if filePath != "" {
		v.SetConfigFile(filePath)
	} else {
		v.AddConfigPath(".")
		v.AddConfigPath("/etc/iot-open")
		v.SetConfigName("lynx-mcp")
		v.SetConfigType("yaml")
	}

	if err := v.ReadInConfig(); err != nil {
		return nil, fmt.Errorf("could not load config: %w", err)
	}

	slog.Info("Using config file", "file", v.ConfigFileUsed())

	cfg := Default()
	if err := v.Unmarshal(cfg); err != nil {
		return nil, fmt.Errorf("could not unmarshal config: %w", err)
	}

	if err := cfg.Validate(); err != nil {
		return nil, fmt.Errorf("invalid config: %w", err)
	}

	return cfg, nil
}
