package auth

import (
	"strings"
	"testing"
	"time"
)

func TestTokenRoundTripAndTampering(t *testing.T) {
	s := NewSigner([]byte("0123456789abcdef0123456789abcdef"), time.Hour)
	tok, exp, err := s.Issue()
	if err != nil || !exp.After(time.Now()) {
		t.Fatalf("issue: %v %v", err, exp)
	}
	if err := s.Verify(tok); err != nil {
		t.Fatalf("verify: %v", err)
	}

	parts := strings.Split(tok, ".")
	cases := map[string]string{
		"empty":          "",
		"two parts":      parts[0] + "." + parts[1],
		"bad signature":  parts[0] + "." + parts[1] + "." + flipFirst(parts[2]),
		"swapped header": "eyJhbGciOiJub25lIn0." + parts[1] + ".",
		"other payload":  parts[0] + "." + parts[1] + "x." + parts[2],
	}
	for name, bad := range cases {
		if err := s.Verify(bad); err == nil {
			t.Errorf("%s: token accepted", name)
		}
	}

	other := NewSigner([]byte("ffffffffffffffffffffffffffffffff"), time.Hour)
	if err := other.Verify(tok); err == nil {
		t.Error("token verified under a different secret")
	}
}

func TestTokenExpiry(t *testing.T) {
	s := NewSigner([]byte("0123456789abcdef0123456789abcdef"), time.Minute)
	now := time.Now()
	s.now = func() time.Time { return now }
	tok, _, _ := s.Issue()
	s.now = func() time.Time { return now.Add(2 * time.Minute) }
	if err := s.Verify(tok); err != ErrExpiredToken {
		t.Fatalf("err = %v, want ErrExpiredToken", err)
	}
}

func TestPasswordHash(t *testing.T) {
	h, err := HashPassword("correct-horse-battery")
	if err != nil {
		t.Fatal(err)
	}
	p, err := ParsePasswordHash(h)
	if err != nil {
		t.Fatal(err)
	}
	if !p.Verify("correct-horse-battery") || p.Verify("wrong") || p.Verify("") {
		t.Fatal("verification result wrong")
	}
	for _, bad := range []string{"", "plaintext", "pbkdf2-sha256$10$aa$bb", "md5$1$a$b"} {
		if _, err := ParsePasswordHash(bad); err == nil {
			t.Errorf("accepted bad hash %q", bad)
		}
	}
}

// flipFirst changes the first character of s. Unlike edits at the end of a
// base64url string, this always changes the decoded bytes.
func flipFirst(s string) string {
	if s[0] == 'A' {
		return "B" + s[1:]
	}
	return "A" + s[1:]
}
