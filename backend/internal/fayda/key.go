package fayda

import (
	"crypto/rsa"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"math/big"
	"regexp"
	"strings"
)

var (
	envPrefix  = regexp.MustCompile(`^[A-Z_]{3,}=`) // "PRIVATE_KEY=" pasted along with the value
	whitespace = regexp.MustCompile(`\s+`)
)

// readPrivateKey reads the key the way Fayda hands it out: base64 of a JSON key.
// Quotes, spaces and line breaks around it are ignored.
func readPrivateKey(raw string) (*rsa.PrivateKey, error) {
	s := strings.Trim(strings.TrimSpace(raw), "\"'`")
	s = envPrefix.ReplaceAllString(s, "")
	s = whitespace.ReplaceAllString(strings.Trim(s, "\"'`"), "")

	var decoded []byte
	err := errors.New("empty")
	for _, enc := range []*base64.Encoding{base64.StdEncoding, base64.RawStdEncoding, base64.URLEncoding, base64.RawURLEncoding} {
		if decoded, err = enc.DecodeString(s); err == nil {
			break
		}
	}
	if err != nil {
		// Describe the SHAPE only. Never print any part of the key.
		return nil, fmt.Errorf("not valid base64 (%d characters): copy the whole value after PRIVATE_KEY=", len(s))
	}

	var jwk struct {
		Kty string `json:"kty"`
		N   string `json:"n"`
		E   string `json:"e"`
		D   string `json:"d"`
		P   string `json:"p"`
		Q   string `json:"q"`
	}
	if err := json.Unmarshal(decoded, &jwk); err != nil {
		return nil, fmt.Errorf("not a complete JSON key (%d characters): it may be cut off", len(s))
	}
	if jwk.Kty != "RSA" {
		return nil, errors.New("not an RSA key")
	}
	num := func(v string) *big.Int {
		b, err := unb64(v)
		if err != nil || len(b) == 0 {
			return nil
		}
		return new(big.Int).SetBytes(b)
	}
	n, e, d, p, q := num(jwk.N), num(jwk.E), num(jwk.D), num(jwk.P), num(jwk.Q)
	if n == nil || e == nil || d == nil || p == nil || q == nil {
		return nil, errors.New("the key is missing one of n, e, d, p, q")
	}
	key := &rsa.PrivateKey{PublicKey: rsa.PublicKey{N: n, E: int(e.Int64())}, D: d, Primes: []*big.Int{p, q}}
	if err := key.Validate(); err != nil {
		return nil, errors.New("the key's numbers do not fit together")
	}
	key.Precompute()
	return key, nil
}
