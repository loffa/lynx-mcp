package httpserver

import (
	"fmt"
	"net/http"
	"strings"
)

// challengeScopeMiddleware adds the scopes to the WWW-Authenticate challenge of a 401 response,
// so that MCP clients request them when they sign in (RFC 6750 section 3). The SDK can only
// add scopes that it also requires in the token, and Lynx does not tell which scopes a
// token has.
func challengeScopeMiddleware(next http.Handler, scopes []string) http.Handler {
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
