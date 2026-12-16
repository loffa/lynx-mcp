// Package oauth verifies the Lynx access tokens that MCP clients send.
package oauth

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/modelcontextprotocol/go-sdk/auth"
)

// DefaultCacheTTL is how long a verified token is trusted before Lynx is asked again.
const DefaultCacheTTL = time.Minute

// tokenKey is the TokenInfo.Extra key that holds the verified access token.
const tokenKey = "lynx_access_token"

// Verifier checks access tokens against the Lynx OpenID Connect userinfo endpoint.
// Lynx issues opaque tokens and has no introspection endpoint, so a successful
// userinfo request is the only proof that a token is valid.
type Verifier struct {
	// UserInfoURL is the Lynx userinfo endpoint, such as https://lynx.example.com/api/v2/oauth2/userinfo.
	UserInfoURL string
	HTTPClient  *http.Client
	// CacheTTL limits how often the same token is verified; zero uses DefaultCacheTTL.
	CacheTTL time.Duration
	// Clock returns the current time; nil uses time.Now.
	Clock func() time.Time

	mu    sync.Mutex
	cache map[[sha256.Size]byte]cachedToken
}

type cachedToken struct {
	userID string
	until  time.Time
}

type userInfo struct {
	Sub string `json:"sub"`
}

// Verify implements auth.TokenVerifier. The returned TokenInfo carries the token, so
// tools can call Lynx as the user; read it with Token.
func (v *Verifier) Verify(ctx context.Context, token string, _ *http.Request) (*auth.TokenInfo, error) {
	key := sha256.Sum256([]byte(token))
	now := v.now()

	if userID, ok := v.cached(key, now); ok {
		return NewTokenInfo(userID, token), nil
	}

	userID, err := v.fetchUserID(ctx, token)
	if err != nil {
		return nil, err
	}

	v.store(key, userID, now)

	return NewTokenInfo(userID, token), nil
}

// Token returns the verified Lynx access token from a TokenInfo created by Verify.
func Token(info *auth.TokenInfo) (string, bool) {
	if info == nil {
		return "", false
	}

	token, ok := info.Extra[tokenKey].(string)

	return token, ok && token != ""
}

// NewTokenInfo returns a TokenInfo for a verified token, readable with Token.
func NewTokenInfo(userID, token string) *auth.TokenInfo {
	return &auth.TokenInfo{
		// UserID binds MCP sessions to the user, so another user's token cannot reuse a session.
		UserID: userID,
		Extra:  map[string]any{tokenKey: token},
	}
}

func (v *Verifier) fetchUserID(ctx context.Context, token string) (string, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, v.UserInfoURL, http.NoBody)
	if err != nil {
		return "", fmt.Errorf("create userinfo request: %w", err)
	}

	request.Header.Set("Authorization", "Bearer "+token)
	request.Header.Set("Accept", "application/json")

	client := v.HTTPClient
	if client == nil {
		client = http.DefaultClient
	}

	response, err := client.Do(request)
	if err != nil {
		return "", fmt.Errorf("verify token with Lynx: %w", err)
	}

	defer func() { _ = response.Body.Close() }()

	switch {
	case response.StatusCode == http.StatusUnauthorized || response.StatusCode == http.StatusForbidden:
		return "", fmt.Errorf("%w: rejected by Lynx", auth.ErrInvalidToken)
	case response.StatusCode != http.StatusOK:
		return "", fmt.Errorf("verify token with Lynx: unexpected status %d", response.StatusCode)
	}

	var info userInfo
	if err := json.NewDecoder(io.LimitReader(response.Body, 1<<20)).Decode(&info); err != nil {
		return "", fmt.Errorf("verify token with Lynx: decode userinfo: %w", err)
	}

	if strings.TrimSpace(info.Sub) == "" {
		return "", fmt.Errorf("%w: userinfo has no subject", auth.ErrInvalidToken)
	}

	return info.Sub, nil
}

func (v *Verifier) cached(key [sha256.Size]byte, now time.Time) (string, bool) {
	v.mu.Lock()
	defer v.mu.Unlock()

	entry, ok := v.cache[key]
	if !ok || !now.Before(entry.until) {
		return "", false
	}

	return entry.userID, true
}

func (v *Verifier) store(key [sha256.Size]byte, userID string, now time.Time) {
	ttl := v.CacheTTL
	if ttl <= 0 {
		ttl = DefaultCacheTTL
	}

	v.mu.Lock()
	defer v.mu.Unlock()

	if v.cache == nil {
		v.cache = make(map[[sha256.Size]byte]cachedToken)
	}

	for k, entry := range v.cache {
		if !now.Before(entry.until) {
			delete(v.cache, k)
		}
	}

	v.cache[key] = cachedToken{userID: userID, until: now.Add(ttl)}
}

func (v *Verifier) now() time.Time {
	if v.Clock != nil {
		return v.Clock()
	}

	return time.Now()
}
