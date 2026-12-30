package mqttapi

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/IoTOpen/go-lynx"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestPublisher_Publish(t *testing.T) {
	t.Parallel()

	tests := map[string]struct {
		givenStatus   int
		givenBody     string
		wantErr       bool
		wantErrDetail string
	}{
		"published":            {givenStatus: http.StatusOK, givenBody: `{"message":"MQTT message has been sent"}`},
		"bad request":          {givenStatus: http.StatusBadRequest, givenBody: `{"message":"topic too short"}`, wantErr: true, wantErrDetail: "status 400: topic too short"},
		"permission denied":    {givenStatus: http.StatusForbidden, givenBody: `{"message":"Forbidden"}`, wantErr: true, wantErrDetail: "MQTT publish permission"},
		"unauthorized":         {givenStatus: http.StatusUnauthorized, wantErr: true, wantErrDetail: "status 401: Unauthorized"},
		"error without a body": {givenStatus: http.StatusInternalServerError, wantErr: true, wantErrDetail: "status 500: Internal Server Error"},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			lynxServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				assert.Equal(t, http.MethodPost, r.Method)
				assert.Equal(t, "/api/v2/mqtt/publish/42", r.URL.Path)
				assert.Equal(t, "secret-key", r.Header.Get("X-API-Key"))
				assert.Equal(t, "application/json", r.Header.Get("Content-Type"))

				var body map[string]any
				assert.NoError(t, json.NewDecoder(r.Body).Decode(&body))
				assert.Equal(t, map[string]any{
					"topic":    "100/actuator/value",
					"qos":      float64(1),
					"retained": false,
					"payload":  map[string]any{"value": 2.5},
				}, body)

				w.WriteHeader(tt.givenStatus)
				_, _ = w.Write([]byte(tt.givenBody))
			}))
			t.Cleanup(lynxServer.Close)

			publisher := &Publisher{
				APIBase:    lynxServer.URL + "/",
				Auth:       lynx.AuthAPIKey{Key: "secret-key"},
				HTTPClient: lynxServer.Client(),
			}
			err := publisher.Publish(t.Context(), 42, "100/actuator/value", lynx.Message{Value: 2.5}, 1)

			if !tt.wantErr {
				require.NoError(t, err)

				return
			}

			require.Error(t, err)
			assert.Contains(t, err.Error(), tt.wantErrDetail)
			assert.NotContains(t, err.Error(), "secret-key")
		})
	}
}

func TestPublisher_Publish_Canceled(t *testing.T) {
	t.Parallel()

	lynxServer := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		t.Error("a canceled request reached Lynx")
	}))
	t.Cleanup(lynxServer.Close)

	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	publisher := &Publisher{APIBase: lynxServer.URL, HTTPClient: lynxServer.Client()}
	err := publisher.Publish(ctx, 42, "100/actuator/value", lynx.Message{Value: 1}, 1)
	require.ErrorIs(t, err, context.Canceled)
}
