package main

import (
	"context"
	"flag"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"

	"github.com/IoTOpen/go-lynx"
	"github.com/modelcontextprotocol/go-sdk/oauthex"
	"github.com/spf13/viper"

	"lynx-mcp/internal/config"
	"lynx-mcp/internal/httpserver"
	"lynx-mcp/internal/oauth"
	"lynx-mcp/internal/service"
)

func main() {
	var configPath string

	flag.StringVar(&configPath, "config", "", "Path to the config file (default: search /etc/iot-open and the current directory)")
	flag.StringVar(&configPath, "c", "", "Shorthand for -config")
	flag.Parse()

	if err := run(configPath); err != nil {
		slog.Error("Lynx MCP stopped", "error", err)
		os.Exit(1)
	}
}

func run(configPath string) error {
	cfg, err := config.Load(configPath)
	if err != nil {
		return fmt.Errorf("load config: %w", err)
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	httpClient := &http.Client{
		Timeout: config.LynxRequestTimeout,
	}

	var server httpserver.Server

	if cfg.OAuth2.Enabled {
		server = oauth2Server(cfg, httpClient)
	} else {
		lynxClient := lynx.NewClient(&lynx.Options{
			Authenticator: lynx.AuthAPIKey{Key: cfg.Lynx.APIKey},
			APIBase:       cfg.Lynx.APIBase,
			MqttOptions:   lynx.NewMqttOptions(mqttConfig(cfg.Lynx.MQTT), nil, nil),
			HTTPClient:    httpClient,
		})

		defer lynxClient.MQTTDisconnect()

		if err := lynxClient.MQTTConnect(); err != nil {
			return fmt.Errorf("connect to Lynx MQTT: %w", err)
		}

		server.Service = &service.Service{
			V3Client:    lynxClient.V3(),
			V2Client:    lynxClient,
			MQTTClient:  lynxClient,
			Permissions: cfg.Permissions,
		}
	}

	server.Stateless = cfg.HTTP.Stateless
	if !server.Stateless {
		slog.Info("MCP sessions enabled; ChatGPT needs http.stateless: true")
	}

	serverErr := make(chan error, 1)
	go func() {
		serverErr <- server.Open(ctx, cfg.HTTP)
	}()

	select {
	case err := <-serverErr:
		return err
	case <-ctx.Done():
		return <-serverErr
	}
}

func mqttConfig(cfg config.MQTTConfig) *viper.Viper {
	v := viper.New()
	v.Set("broker", cfg.Broker)
	v.Set("client_id", cfg.ClientID)
	v.Set("connection_log", true)

	return v
}

// oauth2Server creates a server where every MCP client calls Lynx with its own
// access token. MQTT is not used, since control is not allowed in this mode.
func oauth2Server(cfg *config.Config, httpClient *http.Client) httpserver.Server {
	apiBase := strings.TrimSuffix(cfg.Lynx.APIBase, "/")
	verifier := &oauth.Verifier{
		UserInfoURL: apiBase + "/api/v2/oauth2/userinfo",
		HTTPClient:  httpClient,
	}

	slog.Info("OAuth 2.0 enabled", "resource", cfg.OAuth2.Resource, "authorization_server", cfg.OAuth2.AuthorizationServer)

	return httpserver.Server{
		ServiceForToken: func(token string) httpserver.Service {
			client := lynx.NewClient(&lynx.Options{
				Authenticator: lynx.AuthBearer{Token: token},
				APIBase:       cfg.Lynx.APIBase,
				HTTPClient:    httpClient,
			})

			return &service.Service{
				V3Client:    client.V3(),
				V2Client:    client,
				Permissions: cfg.Permissions,
			}
		},
		OAuth2: &httpserver.OAuth2{
			Verifier: verifier.Verify,
			Metadata: &oauthex.ProtectedResourceMetadata{
				Resource:               cfg.OAuth2.Resource,
				AuthorizationServers:   []string{cfg.OAuth2.AuthorizationServer},
				ScopesSupported:        cfg.OAuth2.Scopes,
				BearerMethodsSupported: []string{"header"},
				ResourceName:           "IoT Open Lynx",
			},
		},
	}
}
