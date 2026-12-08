package api

import (
	"time"

	"portfolio-api/internal/httpx"
	"portfolio-api/internal/middleware"
)

func (s *Server) registerRoutes() {
	admin := middleware.RequireAdmin(s.signer)
	maybeAdmin := middleware.OptionalAdmin(s.signer)

	// Abuse protection for the two unauthenticated write endpoints.
	loginLimit := middleware.RateLimit(middleware.NewLimiter(12*time.Second, 5)) // ~5/min after a burst of 5
	contactLimit := middleware.RateLimit(middleware.NewLimiter(time.Minute, 3))  // 3 messages, then 1/min

	// ---- System & docs -----------------------------------------------------
	s.handle("GET /{$}", s.root)
	s.handle("GET /card", s.card)
	s.handle("GET /healthz", s.health)
	s.handle("GET /docs", s.docsPage)
	s.handle("GET /openapi.yaml", s.openapi)
	s.handle("GET /api/v1/stats", s.stats, admin)

	// ---- Auth --------------------------------------------------------------
	s.handle("POST /api/v1/auth/login", s.login, loginLimit)

	// ---- Projects ----------------------------------------------------------
	// Reads are public (admins also see drafts); writes need a token.
	s.handle("GET /api/v1/projects", s.listProjects, maybeAdmin)
	s.handle("GET /api/v1/projects/{slug}", s.getProject, maybeAdmin)
	s.handle("GET /api/v1/projects/{slug}/badge.svg", s.projectBadge, maybeAdmin)
	s.handle("POST /api/v1/projects", s.createProject, admin)
	s.handle("PUT /api/v1/projects/{slug}", s.replaceProject, admin)
	s.handle("PATCH /api/v1/projects/{slug}", s.patchProject, admin)
	s.handle("DELETE /api/v1/projects/{slug}", s.deleteProject, admin)

	// ---- Connections (contact form) ---------------------------------------
	s.handle("POST /api/v1/connections", s.createConnection, contactLimit)
	s.handle("GET /api/v1/connections", s.listConnections, admin)
	s.handle("GET /api/v1/connections/{id}", s.getConnection, admin)
	s.handle("PATCH /api/v1/connections/{id}", s.updateConnection, admin)
	s.handle("DELETE /api/v1/connections/{id}", s.deleteConnection, admin)

	// ---- Profile, experience, skills --------------------------------------
	s.handle("GET /api/v1/profile", s.getProfile)
	s.handle("PUT /api/v1/profile", s.putProfile, admin)

	s.handle("GET /api/v1/experience", s.listExperience)
	s.handle("POST /api/v1/experience", s.createExperience, admin)
	s.handle("PUT /api/v1/experience/{id}", s.replaceExperience, admin)
	s.handle("DELETE /api/v1/experience/{id}", s.deleteExperience, admin)

	s.handle("GET /api/v1/skills", s.listSkills)
	s.handle("POST /api/v1/skills", s.createSkill, admin)
	s.handle("PUT /api/v1/skills/{id}", s.replaceSkill, admin)
	s.handle("DELETE /api/v1/skills/{id}", s.deleteSkill, admin)

	// Catch-all (not listed in Routes): consistent JSON 404 / 405.
	s.mux.Handle("/", httpx.HandlerFunc(s.notFound))
}
