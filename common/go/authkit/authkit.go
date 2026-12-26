// Package authkit holds the small, shared primitives of the netbar auth system:
// opaque tokens (only SHA-256 stored), user_id derivation and HMAC signing.
// It is dependency-free (stdlib only) and used by both portal-ui and idcd.
package authkit

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"strings"
)

// NewToken returns a random opaque token with the given prefix (e.g. "nbp_u_")
// and its SHA-256 hex digest. Only the digest is persisted; the plaintext is
// returned to the caller exactly once.
func NewToken(prefix string) (plain, hash string, err error) {
	b := make([]byte, 32)
	if _, err = rand.Read(b); err != nil {
		return "", "", err
	}
	plain = prefix + base64.RawURLEncoding.EncodeToString(b)
	return plain, Hash(plain), nil
}

// RandomHex returns n random bytes as lowercase hex (2n chars).
func RandomHex(n int) string {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		return ""
	}
	return hex.EncodeToString(b)
}

// Hash is the SHA-256 hex digest of s. Every token is stored as Hash(token).
func Hash(s string) string {
	sum := sha256.Sum256([]byte(s))
	return hex.EncodeToString(sum[:])
}

// UserID derives the stable natural-person id from a phone number:
// "u_" + first 16 hex of sha256(phone). Digits only, E.164 normalized.
func UserID(phone string) string {
	p := normalizePhone(phone)
	sum := sha256.Sum256([]byte(p))
	return "u_" + hex.EncodeToString(sum[:8])
}

// NormalizePhone trims spaces/dashes and normalizes a leading +86 / 86.
func NormalizePhone(phone string) string { return normalizePhone(phone) }

func normalizePhone(phone string) string {
	var b strings.Builder
	for _, r := range phone {
		if r >= '0' && r <= '9' {
			b.WriteRune(r)
		}
	}
	p := b.String()
	if len(p) == 11 && strings.HasPrefix(p, "1") {
		return p
	}
	if len(p) == 13 && strings.HasPrefix(p, "861") {
		return p[2:]
	}
	return p
}

// Sign returns hex(HMAC-SHA256(secret, msg)).
func Sign(secret, msg string) string {
	mac := hmac.New(sha256.New, []byte(secret))
	_, _ = mac.Write([]byte(msg))
	return hex.EncodeToString(mac.Sum(nil))
}

// Verify compares sig with Sign(secret, msg) in constant time.
func Verify(secret, msg, sig string) bool {
	want := Sign(secret, msg)
	return subtle.ConstantTimeCompare([]byte(want), []byte(sig)) == 1
}

// Equal is a constant-time string comparison.
func Equal(a, b string) bool {
	return subtle.ConstantTimeCompare([]byte(a), []byte(b)) == 1
}

// PrefixOf returns the token prefix up to and including the first '_'.
// Unknown tokens (no '_') return the whole string.
func PrefixOf(token string) string {
	if i := strings.IndexByte(token, '_'); i >= 0 {
		return token[:i+1]
	}
	return token
}
