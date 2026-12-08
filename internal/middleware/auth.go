package middleware

import (
	"errors"
	"net/http"
	"strings"

	"portfolio-api/internal/auth"
	"portfolio-api/internal/httpx"
)

// bearer extracts the token from "Authorization: Bearer <token>".
func bearer(r *http.Request) (string, bool) {
	h := r.Header.Get("Authorization")
	if h == "" {
		return "", false
	}
	scheme, tok, found := strings.Cut(h, " ")
	if !found || !strings.EqualFold(scheme, "Bearer") || strings.TrimSpace(tok) == "" {
		return "", true // header present but malformed
	}
	return strings.TrimSpace(tok), true
}

func verify(s *auth.Signer, r *http.Request) (present bool, err error) {
	tok, present := bearer(r)
	if !present {
		return false, nil
	}
	if tok == "" {
		return true, httpx.Unauthorized("malformed Authorization header, expected: Bearer <token>")
	}
	if verr := s.Verify(tok); verr != nil {
		if errors.Is(verr, auth.ErrExpiredToken) {
			return true, httpx.Unauthorized("token expired, log in again")
		}
		return true, httpx.Unauthorized("invalid token")
	}
	return true, nil
}

// RequireAdmin rejects requests without a valid admin token.
func RequireAdmin(s *auth.Signer) Middleware {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			present, err := verify(s, r)
			if err == nil && !present {
				err = httpx.Unauthorized("authentication required")
			}
			if err != nil {
				httpx.WriteError(w, r, err)
				return
			}
			next.ServeHTTP(w, r.WithContext(httpx.WithAdmin(r.Context())))
		})
	}
}

// OptionalAdmin lets anonymous requests through, flags valid admin tokens, and
// rejects a token that is present but bad (so a stale token never silently
// downgrades to the public view).
func OptionalAdmin(s *auth.Signer) Middleware {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			present, err := verify(s, r)
			if err != nil {
				httpx.WriteError(w, r, err)
				return
			}
			if present {
				r = r.WithContext(httpx.WithAdmin(r.Context()))
			}
			next.ServeHTTP(w, r)
		})
	}
}
