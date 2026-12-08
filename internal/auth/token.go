package auth

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"strings"
	"time"
)

var (
	ErrInvalidToken = errors.New("invalid token")
	ErrExpiredToken = errors.New("token expired")
)

const (
	issuer  = "portfolio-api"
	subject = "admin"
)

var (
	b64url = base64.RawURLEncoding
	// The header is fixed. Verify requires an exact match, which removes the
	// whole "alg confusion" class of JWT bugs (alg:none, RS/HS swaps).
	headerSegment = b64url.EncodeToString([]byte(`{"alg":"HS256","typ":"JWT"}`))
)

type claims struct {
	Iss string `json:"iss"`
	Sub string `json:"sub"`
	Iat int64  `json:"iat"`
	Exp int64  `json:"exp"`
	Jti string `json:"jti"`
}

// Signer issues and verifies compact HS256 JWTs for the single admin user.
type Signer struct {
	secret []byte
	ttl    time.Duration
	now    func() time.Time
}

func NewSigner(secret []byte, ttl time.Duration) *Signer {
	return &Signer{secret: secret, ttl: ttl, now: time.Now}
}

func (s *Signer) sign(signingInput string) []byte {
	m := hmac.New(sha256.New, s.secret)
	m.Write([]byte(signingInput))
	return m.Sum(nil)
}

// Issue returns a signed token and its expiry time.
func (s *Signer) Issue() (string, time.Time, error) {
	jti := make([]byte, 8)
	if _, err := rand.Read(jti); err != nil {
		return "", time.Time{}, err
	}
	now := s.now()
	exp := now.Add(s.ttl)
	payload, err := json.Marshal(claims{
		Iss: issuer, Sub: subject, Iat: now.Unix(), Exp: exp.Unix(), Jti: hex.EncodeToString(jti),
	})
	if err != nil {
		return "", time.Time{}, err
	}
	input := headerSegment + "." + b64url.EncodeToString(payload)
	return input + "." + b64url.EncodeToString(s.sign(input)), exp, nil
}

// Verify checks structure, signature, issuer, subject and expiry.
func (s *Signer) Verify(token string) error {
	parts := strings.Split(token, ".")
	if len(parts) != 3 || parts[0] != headerSegment {
		return ErrInvalidToken
	}
	sig, err := b64url.DecodeString(parts[2])
	if err != nil || !hmac.Equal(sig, s.sign(parts[0]+"."+parts[1])) {
		return ErrInvalidToken
	}
	raw, err := b64url.DecodeString(parts[1])
	if err != nil {
		return ErrInvalidToken
	}
	var c claims
	if err := json.Unmarshal(raw, &c); err != nil || c.Iss != issuer || c.Sub != subject {
		return ErrInvalidToken
	}
	if !s.now().Before(time.Unix(c.Exp, 0)) {
		return ErrExpiredToken
	}
	return nil
}
