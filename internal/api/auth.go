package api

import (
	"log/slog"
	"net/http"
	"time"

	"portfolio-api/internal/httpx"
)

type loginRequest struct {
	Password string `json:"password"`
}

type loginResponse struct {
	Token     string    `json:"token"`
	TokenType string    `json:"token_type"`
	ExpiresAt time.Time `json:"expires_at"`
}

// login exchanges the admin password for a short-lived bearer token. The route
// is rate limited per client IP; the password check is a slow, salted KDF.
func (s *Server) login(w http.ResponseWriter, r *http.Request) error {
	var in loginRequest
	if err := httpx.DecodeJSON(r, &in); err != nil {
		return err
	}
	var v httpx.Validator
	v.Check(in.Password != "", "password", "is required")
	v.Check(len(in.Password) <= 256, "password", "is too long")
	if err := v.Err(); err != nil {
		return err
	}

	if !s.password.Verify(in.Password) {
		slog.Warn("failed admin login", "request_id", httpx.RequestID(r.Context()),
			"ip", httpx.ClientIP(r.Context()))
		return httpx.InvalidCredentials()
	}
	token, exp, err := s.signer.Issue()
	if err != nil {
		return httpx.Internal(err)
	}
	return httpx.JSON(w, http.StatusOK, loginResponse{Token: token, TokenType: "Bearer", ExpiresAt: exp.UTC()})
}
