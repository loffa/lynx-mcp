// Package mqttapi publishes MQTT messages through the Lynx HTTP API, so the server
// needs no MQTT connection of its own.
package mqttapi

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"

	"github.com/IoTOpen/go-lynx"
)

// MinTopicLength is the shortest topic, including the client ID prefix, that the
// Lynx publish endpoint accepts. Lynx rejects shorter topics with 400.
const MinTopicLength = 10

// Publisher sends messages with POST /api/v2/mqtt/publish/{installation_id}. Lynx
// checks that the caller has the mqtt/publish/all or mqtt/publish/assigned permission
// for the installation and publishes the message on its own broker connection.
type Publisher struct {
	// APIBase is the Lynx API base URL, such as https://lynx.example.com.
	APIBase string
	// Auth sets the caller's credentials on each request.
	Auth       lynx.Authentication
	HTTPClient *http.Client
}

type publishRequest struct {
	Topic    string `json:"topic"`
	QoS      byte   `json:"qos"`
	Retained bool   `json:"retained"`
	Payload  any    `json:"payload"`
}

type messageResponse struct {
	Message string `json:"message"`
}

// Publish sends payload as JSON to topic in the installation, without the retain flag.
// Success means that Lynx handed the message to its broker, not that a device acted on it.
func (p *Publisher) Publish(ctx context.Context, installationID int64, topic string, payload any, qos byte) error {
	body, err := json.Marshal(publishRequest{Topic: topic, QoS: qos, Payload: payload})
	if err != nil {
		return fmt.Errorf("encode MQTT publish request: %w", err)
	}

	url := fmt.Sprintf("%s/api/v2/mqtt/publish/%d", strings.TrimSuffix(p.APIBase, "/"), installationID)

	request, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(body))
	if err != nil {
		return fmt.Errorf("create MQTT publish request: %w", err)
	}

	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Accept", "application/json")

	if p.Auth != nil {
		p.Auth.SetHTTPAuth(request)
	}

	client := p.HTTPClient
	if client == nil {
		client = http.DefaultClient
	}

	response, err := client.Do(request)
	if err != nil {
		return fmt.Errorf("publish through Lynx: %w", err)
	}

	defer func() { _ = response.Body.Close() }()

	if response.StatusCode == http.StatusOK {
		return nil
	}

	return statusError(response)
}

func statusError(response *http.Response) error {
	var message messageResponse

	_ = json.NewDecoder(io.LimitReader(response.Body, 1<<16)).Decode(&message)

	detail := strings.TrimSpace(message.Message)
	if detail == "" {
		detail = http.StatusText(response.StatusCode)
	}

	err := fmt.Errorf("publish through Lynx: status %d: %s", response.StatusCode, detail)

	switch response.StatusCode {
	case http.StatusUnauthorized, http.StatusForbidden:
		return fmt.Errorf("%w (the credentials need MQTT publish permission for the installation; "+
			"with OAuth 2.0, the mqtt:publish scope)", err)
	default:
		return err
	}
}
