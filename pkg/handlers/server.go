package handlers

import (
	"net/http"
	"strings"
	"time"
)

const (
	// Public pages load the newsletter script, which pulls in other hosts, so
	// scripts are only restricted on admin pages.
	publicCSP = "base-uri 'self'; object-src 'none'; frame-ancestors 'none'"
	// The editor fetches its spell-check dictionaries from jsdelivr as data.
	adminCSP = publicCSP + "; default-src 'self'; script-src 'self'; style-src 'self' 'unsafe-inline'; " +
		"img-src 'self' https: data:; connect-src 'self' https://cdn.jsdelivr.net; form-action 'self'"
)

// NewServer returns the blog's HTTP server with timeouts and security headers.
func NewServer(addr string, app *Application) *http.Server {
	mux := http.NewServeMux()
	RegisterRoutes(mux, app)

	return &http.Server{
		Addr:              addr,
		Handler:           securityHeaders(mux),
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      60 * time.Second, // allows for the database waking from idle
		IdleTimeout:       5 * time.Minute,
	}
}

func securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		csp := publicCSP
		if strings.HasPrefix(r.URL.Path, "/admin/") {
			csp = adminCSP
		}
		w.Header().Set("Content-Security-Policy", csp)
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("Referrer-Policy", "strict-origin-when-cross-origin")
		next.ServeHTTP(w, r)
	})
}
