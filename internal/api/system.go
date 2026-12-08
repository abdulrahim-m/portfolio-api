package api

import (
	"context"
	"net/http"
	"strings"
	"time"

	"portfolio-api/internal/card"
	"portfolio-api/internal/docs"
	"portfolio-api/internal/httpx"
	"portfolio-api/internal/store"
)

func (s *Server) health(w http.ResponseWriter, r *http.Request) error {
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
	defer cancel()
	if err := s.store.Ping(ctx); err != nil {
		return httpx.Unavailable(err)
	}
	return httpx.JSON(w, http.StatusOK, map[string]any{
		"status":         "ok",
		"version":        s.cfg.Version,
		"uptime_seconds": int(time.Since(s.started).Seconds()),
	})
}

func (s *Server) stats(w http.ResponseWriter, r *http.Request) error {
	st, err := s.store.Stats(r.Context())
	if err != nil {
		return err
	}
	return httpx.JSON(w, http.StatusOK, st)
}

// ---- Root & the terminal card ------------------------------------------------

// wantsText decides whether GET / should return the terminal card: command-line
// HTTP clients get it by default, and ?format=text|json overrides.
func wantsText(r *http.Request) bool {
	switch r.URL.Query().Get("format") {
	case "text":
		return true
	case "json":
		return false
	}
	ua := strings.ToLower(r.UserAgent())
	for _, cli := range []string{"curl/", "wget/", "httpie/", "xh/", "powershell"} {
		if strings.Contains(ua, cli) {
			return true
		}
	}
	return false
}

func (s *Server) root(w http.ResponseWriter, r *http.Request) error {
	if wantsText(r) {
		return s.card(w, r)
	}
	return httpx.JSON(w, http.StatusOK, map[string]any{
		"name":    "Portfolio API",
		"version": s.cfg.Version,
		"docs":    "/docs",
		"openapi": "/openapi.yaml",
		"links": map[string]string{
			"profile":     "/api/v1/profile",
			"projects":    "/api/v1/projects",
			"experience":  "/api/v1/experience",
			"skills":      "/api/v1/skills",
			"connections": "/api/v1/connections",
			"card":        "/card",
		},
		"hint": "Try `curl " + s.baseURL(r) + "` in a terminal.",
	})
}

func (s *Server) baseURL(r *http.Request) string {
	if s.cfg.PublicURL != "" {
		return s.cfg.PublicURL
	}
	scheme := "http"
	if r.TLS != nil || (s.cfg.TrustProxy && r.Header.Get("X-Forwarded-Proto") == "https") {
		scheme = "https"
	}
	return scheme + "://" + r.Host
}

// card renders the profile and projects as a coloured text business card.
func (s *Server) card(w http.ResponseWriter, r *http.Request) error {
	profile, err := s.store.GetProfile(r.Context())
	if err != nil {
		return err
	}
	projects, _, err := s.store.ListProjects(r.Context(), store.ProjectFilter{Limit: 20})
	if err != nil {
		return err
	}
	color := true
	switch strings.ToLower(r.URL.Query().Get("color")) {
	case "0", "false", "no", "off":
		color = false
	}
	out := card.Render(*profile, projects, card.Options{Color: color, BaseURL: s.baseURL(r)})
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	_, err = w.Write([]byte(out))
	return err
}

// ---- Docs ----------------------------------------------------------------------

func (s *Server) openapi(w http.ResponseWriter, r *http.Request) error {
	w.Header().Set("Content-Type", "application/yaml; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache")
	_, err := w.Write(docs.Spec)
	return err
}

func (s *Server) docsPage(w http.ResponseWriter, r *http.Request) error {
	h := w.Header()
	h.Set("Content-Type", "text/html; charset=utf-8")
	// Swagger UI loads its assets from jsDelivr, so the page needs a looser CSP
	// than the JSON API's default-src 'none'.
	h.Set("Content-Security-Policy", "default-src 'none'; script-src 'self' 'unsafe-inline' https://cdn.jsdelivr.net; "+
		"style-src 'self' 'unsafe-inline' https://cdn.jsdelivr.net; img-src 'self' data: https://cdn.jsdelivr.net; "+
		"font-src https://cdn.jsdelivr.net; connect-src 'self'; frame-ancestors 'none'")
	h.Set("Cache-Control", "no-cache")
	_, err := w.Write([]byte(docs.PageHTML))
	return err
}
