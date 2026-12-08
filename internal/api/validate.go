package api

import (
	"fmt"
	"net/http"
	"net/mail"
	"net/url"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"portfolio-api/internal/httpx"
)

// checkLen validates the rune length of s. min == 1 reads as "required".
func checkLen(v *httpx.Validator, field, s string, min, max int) {
	n := utf8.RuneCountInString(s)
	switch {
	case n == 0 && min >= 1:
		v.Add(field, "is required")
	case n < min:
		v.Add(field, fmt.Sprintf("must be at least %d characters", min))
	case n > max:
		v.Add(field, fmt.Sprintf("must be at most %d characters", max))
	}
}

func validHTTPURL(s string) bool {
	if len(s) > 2048 || strings.ContainsAny(s, " \t\r\n") {
		return false
	}
	u, err := url.Parse(s)
	// Only http(s): rules out javascript:, data: and friends if a frontend ever renders the link.
	return err == nil && (u.Scheme == "http" || u.Scheme == "https") && u.Host != ""
}

func checkURL(v *httpx.Validator, field, s string) {
	if s != "" && !validHTTPURL(s) {
		v.Add(field, "must be a valid http(s) URL")
	}
}

func validEmail(s string) bool {
	if len(s) > 254 || strings.ContainsAny(s, " \t\r\n<>") {
		return false
	}
	a, err := mail.ParseAddress(s)
	if err != nil || a.Address != s { // rejects "Name <addr>" forms
		return false
	}
	at := strings.LastIndexByte(s, '@')
	return strings.Contains(s[at+1:], ".")
}

func checkEmail(v *httpx.Validator, field, s string) {
	if !validEmail(s) {
		v.Add(field, "must be a valid email address")
	}
}

const dateLayout = "2006-01-02"

func validDate(s string) bool {
	_, err := time.Parse(dateLayout, s)
	return err == nil
}

// validMonthOrDate accepts "2026-03" or "2026-03-15".
func validMonthOrDate(s string) bool {
	if _, err := time.Parse("2006-01", s); err == nil {
		return true
	}
	return validDate(s)
}

// pathID parses a numeric {id} path value. A non-numeric id can never exist, so it's a 404.
func pathID(r *http.Request, what string) (int64, error) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id < 1 {
		return 0, httpx.NotFound(what)
	}
	return id, nil
}

func itoa(n int64) string { return strconv.FormatInt(n, 10) }

func trimPtr(p *string) *string {
	if p == nil {
		return nil
	}
	s := strings.TrimSpace(*p)
	if s == "" {
		return nil
	}
	return &s
}

func truncate(s string, n int) string {
	if utf8.RuneCountInString(s) <= n {
		return s
	}
	return string([]rune(s)[:n])
}
