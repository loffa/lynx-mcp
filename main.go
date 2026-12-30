package main

import (
	"context"
	"flag"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"

	"github.com/IoTOpen/go-lynx"
	"github.com/spf13/viper"

	"lynx-mcp/internal/config"
	"lynx-mcp/internal/httpserver"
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

	if !cfg.HTTP.Stateless {
		slog.Info("MCP sessions enabled; ChatGPT needs http.stateless: true")
	}

	if cfg.OAuth2.Enabled {
		slog.Info("OAuth 2.0 enabled", "resource", cfg.OAuth2.Resource, "authorization_server", cfg.OAuth2.AuthorizationServer)

		server = httpserver.NewOauth2Server(cfg, httpClient)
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

		svc := &service.Service{
			V3Client:    lynxClient.V3(),
			V2Client:    lynxClient,
			MQTTClient:  lynxClient,
			Permissions: cfg.Permissions,
		}

		server = httpserver.NewPlainServer(svc, cfg.HTTP.Stateless)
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
