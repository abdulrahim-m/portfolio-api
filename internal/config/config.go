// Package config loads runtime settings from environment variables.
package config

import (
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"
)

type Config struct {
	Env     string // "development" or "production"
	Addr    string
	DBPath  string
	Version string

	// Admin security.
	AdminPasswordHash  string // pbkdf2 hash (required in production)
	AdminPassword      string // plaintext, development only
	GeneratedPassword  bool   // true when no password was configured and one was invented
	TokenSecret        []byte
	TokenSecretEphemer bool // true when the secret was generated at boot (tokens die on restart)
	TokenTTL           time.Duration

	// HTTP behaviour.
	AllowedOrigins []string // CORS allow-list; "*" allows any origin
	TrustProxy     bool     // read the client IP from X-Forwarded-For (only behind a proxy you control)
	PublicURL      string   // optional canonical base URL, used in the terminal card

	// CV storage. Uploaded CVs are kept on disk, one file per version, and never deleted.
	CVDir      string
	CVMaxBytes int64

	// Optional integrations.
	NotifyWebhook string // POSTed a JSON message for each new contact-form submission
}

func (c Config) IsProduction() bool { return c.Env == "production" }

// Load reads PORTFOLIO_* environment variables and applies safe defaults.
func Load() (Config, error) {
	c := Config{
		Env:           strings.ToLower(get("PORTFOLIO_ENV", "development")),
		Addr:          get("PORTFOLIO_ADDR", ":8080"),
		DBPath:        get("PORTFOLIO_DB", "data/portfolio.db"),
		TrustProxy:    getBool("PORTFOLIO_TRUST_PROXY"),
		PublicURL:     strings.TrimRight(get("PORTFOLIO_PUBLIC_URL", ""), "/"),
		NotifyWebhook: get("PORTFOLIO_NOTIFY_WEBHOOK", ""),
		CVDir:         get("PORTFOLIO_CV_DIR", "data/cv"),
	}
	cvMax, err := strconv.ParseInt(get("PORTFOLIO_CV_MAX_BYTES", "10485760"), 10, 64)
	if err != nil || cvMax < 1<<10 || cvMax > 100<<20 {
		return c, errors.New("PORTFOLIO_CV_MAX_BYTES must be between 1024 and 104857600")
	}
	c.CVMaxBytes = cvMax
	if c.Env != "development" && c.Env != "production" {
		return c, fmt.Errorf("PORTFOLIO_ENV must be development or production, got %q", c.Env)
	}

	ttl, err := time.ParseDuration(get("PORTFOLIO_TOKEN_TTL", "1h"))
	if err != nil || ttl < time.Minute || ttl > 30*24*time.Hour {
		return c, errors.New("PORTFOLIO_TOKEN_TTL must be a duration between 1m and 720h (e.g. 1h)")
	}
	c.TokenTTL = ttl

	for _, o := range strings.Split(get("PORTFOLIO_ALLOWED_ORIGINS", ""), ",") {
		if o = strings.TrimSpace(o); o != "" {
			c.AllowedOrigins = append(c.AllowedOrigins, strings.TrimRight(o, "/"))
		}
	}

	c.AdminPasswordHash = get("PORTFOLIO_ADMIN_PASSWORD_HASH", "")
	c.AdminPassword = get("PORTFOLIO_ADMIN_PASSWORD", "")
	secret := get("PORTFOLIO_TOKEN_SECRET", "")

	if c.IsProduction() {
		switch {
		case c.AdminPasswordHash == "":
			return c, errors.New("production requires PORTFOLIO_ADMIN_PASSWORD_HASH (generate with `server hashpw`)")
		case c.AdminPassword != "":
			return c, errors.New("PORTFOLIO_ADMIN_PASSWORD (plaintext) is not allowed in production; use the hash")
		case len(secret) < 32:
			return c, errors.New("production requires PORTFOLIO_TOKEN_SECRET of at least 32 characters")
		}
	}

	if len(secret) > 0 && len(secret) < 32 {
		return c, errors.New("PORTFOLIO_TOKEN_SECRET must be at least 32 characters")
	}
	if secret == "" {
		secret = randomString(32)
		c.TokenSecretEphemer = true
	}
	c.TokenSecret = []byte(secret)

	if c.AdminPasswordHash == "" && c.AdminPassword == "" {
		c.AdminPassword = randomString(12)
		c.GeneratedPassword = true
	}
	if c.AdminPasswordHash == "" && len(c.AdminPassword) < 8 {
		return c, errors.New("PORTFOLIO_ADMIN_PASSWORD must be at least 8 characters")
	}
	return c, nil
}

func get(key, def string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return def
}

func getBool(key string) bool {
	b, _ := strconv.ParseBool(os.Getenv(key))
	return b
}

func randomString(n int) string {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		panic(err) // the OS entropy source is gone; nothing sensible left to do
	}
	return base64.RawURLEncoding.EncodeToString(b)[:n]
}
