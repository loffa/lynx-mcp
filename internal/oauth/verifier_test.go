package oauth_test

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/auth"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"lynx-mcp/internal/oauth"
)

func TestVerifier_Verify(t *testing.T) {
	t.Parallel()

	tests := map[string]struct {
		givenStatus      int
		givenBody        string
		wantUserID       string
		wantInvalidToken bool
		wantErr          bool
	}{
		"valid token":                {givenStatus: http.StatusOK, givenBody: `{"sub":"17","name":"Ada"}`, wantUserID: "17"},
		"token rejected by Lynx":     {givenStatus: http.StatusUnauthorized, wantInvalidToken: true, wantErr: true},
		"token forbidden by Lynx":    {givenStatus: http.StatusForbidden, wantInvalidToken: true, wantErr: true},
		"userinfo without a subject": {givenStatus: http.StatusOK, givenBody: `{"name":"Ada"}`, wantInvalidToken: true, wantErr: true},
		"Lynx fails":                 {givenStatus: http.StatusInternalServerError, wantErr: true},
		"malformed userinfo":         {givenStatus: http.StatusOK, givenBody: `{`, wantErr: true},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			lynxServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				assert.Equal(t, "Bearer secret-token", r.Header.Get("Authorization"))
				w.WriteHeader(tt.givenStatus)
				_, _ = w.Write([]byte(tt.givenBody))
			}))
			t.Cleanup(lynxServer.Close)

			verifier := &oauth.Verifier{UserInfoURL: lynxServer.URL, HTTPClient: lynxServer.Client()}
			info, err := verifier.Verify(t.Context(), "secret-token", nil)

			if tt.wantErr {
				require.Error(t, err)
				assert.Equal(t, tt.wantInvalidToken, errors.Is(err, auth.ErrInvalidToken))
				assert.NotContains(t, err.Error(), "secret-token")

				return
			}

			require.NoError(t, err)
			assert.Equal(t, tt.wantUserID, info.UserID)
			token, ok := oauth.Token(info)
			assert.True(t, ok)
			assert.Equal(t, "secret-token", token)
		})
	}
}

func TestVerifier_VerifyCachesValidTokens(t *testing.T) {
	t.Parallel()

	var calls atomic.Int32
	lynxServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		if r.Header.Get("Authorization") != "Bearer good" {
			w.WriteHeader(http.StatusUnauthorized)

			return
		}
		_, _ = w.Write([]byte(`{"sub":"17"}`))
	}))
	t.Cleanup(lynxServer.Close)

	now := time.Date(2026, 12, 8, 12, 0, 0, 0, time.UTC)
	verifier := &oauth.Verifier{
		UserInfoURL: lynxServer.URL,
		HTTPClient:  lynxServer.Client(),
		CacheTTL:    time.Minute,
		Clock:       func() time.Time { return now },
	}

	for range 3 {
		_, err := verifier.Verify(t.Context(), "good", nil)
		require.NoError(t, err)
	}
	assert.Equal(t, int32(1), calls.Load(), "a valid token is verified once per cache period")

	for range 2 {
		_, err := verifier.Verify(t.Context(), "bad", nil)
		require.ErrorIs(t, err, auth.ErrInvalidToken)
	}
	assert.Equal(t, int32(3), calls.Load(), "rejected tokens are not cached")

	now = now.Add(time.Minute)
	_, err := verifier.Verify(t.Context(), "good", nil)
	require.NoError(t, err)
	assert.Equal(t, int32(4), calls.Load(), "the token is verified again when the cache period ends")
}

func TestToken(t *testing.T) {
	t.Parallel()

	_, ok := oauth.Token(nil)
	assert.False(t, ok)

	_, ok = oauth.Token(&auth.TokenInfo{Extra: map[string]any{}})
	assert.False(t, ok)
}
