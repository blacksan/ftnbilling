package web

import (
	"net/http"
	"strings"
	"time"
)

// redactPath hides secrets in a request path before it is logged: a join token
// is a credential.
func redactPath(p string) string {
	if strings.HasPrefix(p, "/j/") {
		return "/j/[redacted]"
	}
	// An API path may carry a device id or payment key, never a token, but the
	// sign-in endpoints are kept out of the log entirely beyond their name.
	if strings.HasPrefix(p, "/api/v1/auth/") {
		if rest := strings.TrimPrefix(p, "/api/v1/auth/"); strings.HasPrefix(rest, "devices/") {
			return "/api/v1/auth/devices/[id]"
		}
	}
	// /pay/cb/t/<token>/stk: the token is a credential.
	if rest, ok := strings.CutPrefix(p, "/pay/cb/t/"); ok {
		if i := strings.Index(rest, "/"); i >= 0 {
			return "/pay/cb/t/[redacted]" + rest[i:]
		}
		return "/pay/cb/t/[redacted]"
	}
	return p
}

// ---- middleware ---------------------------------------------------------

type statusWriter struct {
	http.ResponseWriter
	code int
}

func (w *statusWriter) WriteHeader(c int) { w.code = c; w.ResponseWriter.WriteHeader(c) }

// Unwrap lets http.ResponseController (and the WebSocket upgrade of the live terminal) reach the connection.
func (w *statusWriter) Unwrap() http.ResponseWriter { return w.ResponseWriter }

func (s *Server) middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		sw := &statusWriter{ResponseWriter: w, code: 200}
		s.securityHeaders(sw.Header(), r)
		defer func() {
			if rec := recover(); rec != nil {
				s.log.Error("panic in handler", "path", redactPath(r.URL.Path), "panic", rec)
				http.Error(sw, "internal error", 500)
			}
			if r.URL.Path != "/healthz" {
				// Query strings, headers and bodies are deliberately not logged:
				// they carry passwords, codes and tokens.
				s.log.Info("http", "method", r.Method, "path", redactPath(r.URL.Path), "status", sw.code, "ms", time.Since(start).Milliseconds())
			}
		}()
		if s.fromTunnel(r) && (r.URL.Path == "/admin" || strings.HasPrefix(r.URL.Path, "/admin/") || strings.HasPrefix(r.URL.Path, "/api/v1/") || r.URL.Path == "/api/v1") {
			// Routers reach the server over their tunnel and must never see the
			// admin pages or the API. (The customer portal's /api/orders/ poll
			// is not part of the API and stays.)
			http.NotFound(sw, r)
			return
		}
		r.Body = http.MaxBytesReader(sw, r.Body, 1<<20)
		next.ServeHTTP(sw, r)
	})
}
