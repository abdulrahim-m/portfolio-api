// Package auth implements the admin security model using only the standard
// library: a PBKDF2-hashed admin password, and short-lived HS256-signed tokens.
package auth

import (
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"strconv"
	"strings"
)

// 600k iterations of PBKDF2-HMAC-SHA256 is OWASP's current floor for this KDF.
const (
	scheme     = "pbkdf2-sha256"
	iterations = 600_000
	saltLen    = 16
	keyLen     = 32
)

var b64 = base64.RawStdEncoding

// HashPassword returns a self-describing hash: pbkdf2-sha256$<iters>$<salt>$<key>.
func HashPassword(plain string) (string, error) {
	salt := make([]byte, saltLen)
	if _, err := rand.Read(salt); err != nil {
		return "", err
	}
	key, err := pbkdf2.Key(sha256.New, plain, salt, iterations, keyLen)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("%s$%d$%s$%s", scheme, iterations, b64.EncodeToString(salt), b64.EncodeToString(key)), nil
}

// Password verifies candidates against a stored hash.
type Password struct {
	iters     int
	salt, key []byte
}

// ParsePasswordHash validates and loads a hash produced by HashPassword.
func ParsePasswordHash(h string) (*Password, error) {
	parts := strings.Split(strings.TrimSpace(h), "$")
	if len(parts) != 4 || parts[0] != scheme {
		return nil, errors.New("unrecognised password hash format (generate one with `server hashpw`)")
	}
	iters, err := strconv.Atoi(parts[1])
	if err != nil || iters < 100_000 || iters > 10_000_000 {
		return nil, errors.New("password hash has an invalid iteration count")
	}
	salt, err1 := b64.DecodeString(parts[2])
	key, err2 := b64.DecodeString(parts[3])
	if err1 != nil || err2 != nil || len(salt) == 0 || len(key) == 0 {
		return nil, errors.New("password hash is corrupt")
	}
	return &Password{iters: iters, salt: salt, key: key}, nil
}

// Verify compares in constant time.
func (p *Password) Verify(plain string) bool {
	got, err := pbkdf2.Key(sha256.New, plain, p.salt, p.iters, len(p.key))
	if err != nil {
		return false
	}
	return subtle.ConstantTimeCompare(got, p.key) == 1
}
