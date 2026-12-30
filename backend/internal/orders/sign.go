package orders

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"regexp"
	"strings"
)

// A QR says "BE1.<ticket code>.<signature>". BE1 is the format's version,
// so a future format can be told apart from this one.
const tokenPrefix = "BE1."

var ticketCodeFormat = regexp.MustCompile(`^[2-9A-HJ-NP-Z]{4}-[2-9A-HJ-NP-Z]{4}-[2-9A-HJ-NP-Z]{4}$`)

// IsTicketCode reports whether s has the shape of a ticket code.
func IsTicketCode(s string) bool { return ticketCodeFormat.MatchString(s) }

// Signer stamps ticket codes with a signature only this server can make.
type Signer struct{ key []byte }

func NewSigner(key string) (*Signer, error) {
	if len(key) < 32 {
		return nil, errors.New("ticket signing key must be at least 32 characters")
	}
	return &Signer{key: []byte(key)}, nil
}

// mac mixes the code with the secret key. Change one letter of the code, or use
// a different key, and the result is completely different.
func (s *Signer) mac(code string) []byte {
	h := hmac.New(sha256.New, s.key)
	h.Write([]byte(tokenPrefix + code))
	return h.Sum(nil)[:16] // 128 bits: far beyond guessing, and it keeps the QR small
}

// Token returns what goes inside a ticket's QR code.
func (s *Signer) Token(code string) string {
	return tokenPrefix + code + "." + base64.RawURLEncoding.EncodeToString(s.mac(code))
}

// Verify checks a scanned QR and returns the ticket code inside it.
// false means: not one of ours, or tampered with.
func (s *Signer) Verify(token string) (string, bool) {
	rest, ok := strings.CutPrefix(token, tokenPrefix)
	if !ok {
		return "", false
	}
	code, sig, ok := strings.Cut(rest, ".")
	if !ok || !IsTicketCode(code) {
		return "", false
	}
	got, err := base64.RawURLEncoding.DecodeString(sig)
	if err != nil {
		return "", false
	}
	// hmac.Equal takes the same time whether the first byte or the last is wrong,
	// so timing the answer teaches a forger nothing.
	return code, hmac.Equal(got, s.mac(code))
}
