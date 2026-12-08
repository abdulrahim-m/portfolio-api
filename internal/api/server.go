// Package api wires the HTTP surface: routes, handlers and the middleware stack.
package api

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/http"
	"sort"
	"strings"
	"time"

	"portfolio-api/internal/auth"
	"portfolio-api/internal/config"
	"portfolio-api/internal/httpx"
	"portfolio-api/internal/middleware"
	"portfolio-api/internal/notify"
	"portfolio-api/internal/store"
)

type Options struct {
	Config   config.Config
	Store    *store.Store
	Notifier notify.Notifier // optional; defaults to a no-op
}

type Server struct {
	cfg      config.Config
	store    *store.Store
	signer   *auth.Signer
	password *auth.Password
	notifier notify.Notifier
	started  time.Time

	mux    *http.ServeMux
	routes []route
}

type route struct{ method, path string }

func New(o Options) (*Server, error) {
	hash := o.Config.AdminPasswordHash
	if hash == "" { // development convenience: hash the plaintext once at boot
		h, err := auth.HashPassword(o.Config.AdminPassword)
		if err != nil {
			return nil, fmt.Errorf("hash admin password: %w", err)
		}
		hash = h
	}
	pw, err := auth.ParsePasswordHash(hash)
	if err != nil {
		return nil, fmt.Errorf("PORTFOLIO_ADMIN_PASSWORD_HASH: %w", err)
	}
	n := o.Notifier
	if n == nil {
		n = notify.Nop{}
	}
	s := &Server{
		cfg:      o.Config,
		store:    o.Store,
		signer:   auth.NewSigner(o.Config.TokenSecret, o.Config.TokenTTL),
		password: pw,
		notifier: n,
		started:  time.Now(),
		mux:      http.NewServeMux(),
	}
	s.registerRoutes()
	return s, nil
}

// Handler returns the full application: routes wrapped in the middleware stack
// (first listed = outermost).
func (s *Server) Handler() http.Handler {
	return middleware.Chain(s.mux,
		middleware.RequestMeta(s.cfg.TrustProxy),
		middleware.Logger(),
		middleware.Recover(),
		middleware.SecurityHeaders(s.cfg.IsProduction()),
		middleware.CORS(s.cfg.AllowedOrigins),
		middleware.BodyLimit(1<<20),
	)
}

// Routes lists every registered "METHOD /path" pattern (used by the spec drift test).
func (s *Server) Routes() []string {
	out := make([]string, len(s.routes))
	for i, r := range s.routes {
		out[i] = r.method + " " + r.path
	}
	return out
}

func (s *Server) handle(pattern string, h httpx.HandlerFunc, mws ...middleware.Middleware) {
	method, path, _ := strings.Cut(pattern, " ")
	s.routes = append(s.routes, route{method, path})
	s.mux.Handle(pattern, middleware.Chain(h, mws...))
}

// notFound is the catch-all. ServeMux would answer unknown paths and wrong
// methods with plain text; this keeps every response in the JSON error shape,
// and tells apart "no such path" (404) from "wrong method" (405 + Allow).
func (s *Server) notFound(w http.ResponseWriter, r *http.Request) error {
	allow := map[string]bool{}
	for _, rt := range s.routes {
		if matchPath(rt.path, r.URL.Path) {
			allow[rt.method] = true
			if rt.method == http.MethodGet {
				allow[http.MethodHead] = true
			}
		}
	}
	if len(allow) > 0 {
		methods := make([]string, 0, len(allow))
		for m := range allow {
			methods = append(methods, m)
		}
		sort.Strings(methods)
		return httpx.MethodNotAllowed(methods)
	}
	return httpx.NotFound("endpoint")
}

// matchPath reports whether a ServeMux-style pattern path ("/a/{id}/b", "/{$}")
// matches a concrete request path.
func matchPath(pattern, path string) bool {
	pattern = strings.TrimSuffix(pattern, "{$}")
	ps := strings.Split(strings.Trim(pattern, "/"), "/")
	xs := strings.Split(strings.Trim(path, "/"), "/")
	if len(ps) != len(xs) {
		return false
	}
	for i := range ps {
		if strings.HasPrefix(ps[i], "{") && strings.HasSuffix(ps[i], "}") {
			if xs[i] == "" {
				return false
			}
			continue
		}
		if ps[i] != xs[i] {
			return false
		}
	}
	return true
}

// hashIP produces a salted, truncated digest so repeat abusers can be spotted
// without ever storing a raw IP address.
func (s *Server) hashIP(ip string) string {
	sum := sha256.Sum256(append(append([]byte{}, s.cfg.TokenSecret...), ip...))
	return hex.EncodeToString(sum[:8])
}
