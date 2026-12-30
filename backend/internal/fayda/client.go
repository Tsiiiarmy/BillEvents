// Package fayda signs people in with Fayda (Ethiopia's national ID) through
// eSignet, using OpenID Connect: authorization code + PKCE + private_key_jwt.
package fayda

import (
	"context"
	"crypto"
	"crypto/ecdsa"
	"crypto/ed25519"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/big"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
)

const (
	attemptTTL  = 10 * time.Minute // how long we remember someone who is on Fayda's page
	maxAttempts = 10000
	keysTTL     = time.Hour // how long we reuse Fayda's public keys
	claimsWant  = `{"userinfo":{"name":{"essential":true},"birthdate":{"essential":true},"phone_number":{"essential":true}},"id_token":{}}`
)

var (
	// ErrUnknownAttempt: the state is unknown, expired, already used, or belongs to another account.
	ErrUnknownAttempt = errors.New("fayda: unknown or expired verification attempt")
	// ErrRejected: Fayda answered, and the answer was no (or could not be trusted).
	ErrRejected = errors.New("fayda: the answer was refused")
)

// Config is everything that differs between the sandbox and production.
type Config struct {
	ClientID      string
	PrivateKeyB64 string // base64 of the private JWK. A SECRET.
	RedirectURI   string // must match what Fayda registered, character for character
	AuthorizeURL  string
	TokenURL      string
	UserinfoURL   string
	JWKSURL       string // optional: normally read from Fayda's discovery document
	RequireSigned bool   // refuse any answer whose signature we could not check
}

// Identity is what Fayda told us about a person.
type Identity struct {
	Sub        string // Fayda's private identifier for this person, unique to our client
	FullName   string
	Phone      string
	Birthdate  *time.Time
	ClaimNames []string // the NAMES of the fields Fayda sent (never the values): for logs
	Signed     bool     // true when both signatures were checked against Fayda's keys
}

type attempt struct {
	userID   uuid.UUID
	nonce    string
	verifier string
	expires  time.Time
}

// Client talks to Fayda. Safe for use by many requests at once.
type Client struct {
	cfg  Config
	key  *rsa.PrivateKey
	http *http.Client

	mu       sync.Mutex         // guards attempts
	attempts map[string]attempt // by state. In memory: lost on restart, one server only.

	keysMu sync.Mutex // guards the three below, so a slow key download never blocks Begin
	keys   map[string]crypto.PublicKey
	issuer string
	keysAt time.Time
}

// New checks the settings and reads the private key, so mistakes show at startup.
func New(cfg Config) (*Client, error) {
	for name, v := range map[string]string{
		"client id": cfg.ClientID, "private key": cfg.PrivateKeyB64, "redirect URI": cfg.RedirectURI,
		"authorize URL": cfg.AuthorizeURL, "token URL": cfg.TokenURL, "userinfo URL": cfg.UserinfoURL,
	} {
		if strings.TrimSpace(v) == "" {
			return nil, fmt.Errorf("fayda: %s is missing", name)
		}
	}
	key, err := readPrivateKey(cfg.PrivateKeyB64)
	if err != nil {
		return nil, fmt.Errorf("fayda: private key: %w", err)
	}
	return &Client{
		cfg: cfg, key: key,
		http:     &http.Client{Timeout: 15 * time.Second},
		attempts: map[string]attempt{},
	}, nil
}

// Begin starts one verification for this account and returns the Fayda address
// to send the browser to.
func (c *Client) Begin(userID uuid.UUID) (string, error) {
	state, err1 := random(32)
	nonce, err2 := random(32)
	verifier, err3 := random(48)
	if err := errors.Join(err1, err2, err3); err != nil {
		return "", fmt.Errorf("fayda: random: %w", err)
	}

	now := time.Now()
	c.mu.Lock()
	for s, a := range c.attempts { // sweep the abandoned ones
		if now.After(a.expires) {
			delete(c.attempts, s)
		}
	}
	if len(c.attempts) >= maxAttempts {
		c.mu.Unlock()
		return "", errors.New("fayda: too many verifications in progress")
	}
	c.attempts[state] = attempt{userID: userID, nonce: nonce, verifier: verifier, expires: now.Add(attemptTTL)}
	c.mu.Unlock()

	// PKCE: we send only a fingerprint of the verifier now, and the verifier
	// itself later. A stolen code is useless without it.
	sum := sha256.Sum256([]byte(verifier))
	q := url.Values{}
	q.Set("response_type", "code")
	q.Set("client_id", c.cfg.ClientID)
	q.Set("redirect_uri", c.cfg.RedirectURI)
	q.Set("scope", "openid profile email")
	q.Set("acr_values", "mosip:idp:acr:generated-code") // a one-time code
	q.Set("claims", claimsWant)
	q.Set("state", state)
	q.Set("nonce", nonce)
	q.Set("code_challenge", b64(sum[:]))
	q.Set("code_challenge_method", "S256")
	q.Set("ui_locales", "en")
	return c.cfg.AuthorizeURL + "?" + strings.ReplaceAll(q.Encode(), "+", "%20"), nil
}

// Finish swaps the code for the person's details. Each state works once.
func (c *Client) Finish(ctx context.Context, userID uuid.UUID, state, code string) (Identity, error) {
	c.mu.Lock()
	a, ok := c.attempts[state]
	delete(c.attempts, state) // one use only, whatever happens next
	c.mu.Unlock()
	if !ok || time.Now().After(a.expires) || a.userID != userID {
		return Identity{}, ErrUnknownAttempt
	}

	access, idToken, err := c.exchange(ctx, code, a.verifier)
	if err != nil {
		return Identity{}, err
	}

	// The ID token: from Fayda, made for US, for THIS attempt, and still fresh?
	idc, signed1, err := c.verify(ctx, idToken)
	if err != nil {
		return Identity{}, fmt.Errorf("%w: id token: %v", ErrRejected, err)
	}
	if s, _ := idc["nonce"].(string); s != a.nonce {
		return Identity{}, fmt.Errorf("%w: id token is for a different attempt", ErrRejected)
	}
	if !audienceHas(idc["aud"], c.cfg.ClientID) {
		return Identity{}, fmt.Errorf("%w: id token is for a different client", ErrRejected)
	}
	if exp, _ := idc["exp"].(float64); time.Now().After(time.Unix(int64(exp), 0).Add(time.Minute)) {
		return Identity{}, fmt.Errorf("%w: id token expired", ErrRejected)
	}
	if want := c.knownIssuer(); want != "" {
		// Fayda's discovery page names the bare host, but its tokens add "/v1/esignet". Accept exactly those two.
		alsoOK := strings.TrimSuffix(c.cfg.TokenURL, "/oauth/v2/token")
		if got, _ := idc["iss"].(string); got != alsoOK && strings.TrimRight(got, "/") != strings.TrimRight(want, "/") {
			return Identity{}, fmt.Errorf("%w: id token issuer is %q, expected %q", ErrRejected, got, want)
		}
	}

	// The person's details: a signed token too.
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.cfg.UserinfoURL, nil)
	if err != nil {
		return Identity{}, err
	}
	req.Header.Set("Authorization", "Bearer "+access)
	body, err := c.do(req, "userinfo")
	if err != nil {
		return Identity{}, err
	}
	raw := strings.Trim(strings.TrimSpace(string(body)), `"`)
	if strings.Count(raw, ".") == 4 {
		return Identity{}, fmt.Errorf("%w: userinfo is encrypted; this client needs a decryption key", ErrRejected)
	}
	info, signed2, err := c.verify(ctx, raw)
	if err != nil {
		return Identity{}, fmt.Errorf("%w: userinfo: %v", ErrRejected, err)
	}
	if c.cfg.RequireSigned && !(signed1 && signed2) {
		return Identity{}, fmt.Errorf("%w: a signature could not be checked", ErrRejected)
	}

	sub, _ := info["sub"].(string)
	idSub, _ := idc["sub"].(string)
	if sub == "" || sub != idSub {
		return Identity{}, fmt.Errorf("%w: the two answers are about different people", ErrRejected)
	}
	name := text(info, "name")
	if name == "" {
		return Identity{}, fmt.Errorf("%w: no name in the answer", ErrRejected)
	}

	names := make([]string, 0, len(info))
	for k := range info {
		names = append(names, k)
	}
	sort.Strings(names)
	return Identity{
		Sub: sub, FullName: name, Phone: text(info, "phone_number"),
		Birthdate: parseDate(text(info, "birthdate")), ClaimNames: names, Signed: signed1 && signed2,
	}, nil
}

// exchange swaps the one-time code for tokens.
func (c *Client) exchange(ctx context.Context, code, verifier string) (access, idToken string, err error) {
	assertion, err := c.clientAssertion()
	if err != nil {
		return "", "", err
	}
	form := url.Values{}
	form.Set("grant_type", "authorization_code")
	form.Set("code", code)
	form.Set("redirect_uri", c.cfg.RedirectURI)
	form.Set("client_id", c.cfg.ClientID)
	form.Set("client_assertion_type", "urn:ietf:params:oauth:client-assertion-type:jwt-bearer")
	form.Set("client_assertion", assertion)
	form.Set("code_verifier", verifier)

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.cfg.TokenURL, strings.NewReader(form.Encode()))
	if err != nil {
		return "", "", err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	body, err := c.do(req, "token")
	if err != nil {
		return "", "", err
	}
	var tok struct {
		AccessToken string `json:"access_token"`
		IDToken     string `json:"id_token"`
	}
	if err := json.Unmarshal(body, &tok); err != nil || tok.AccessToken == "" || tok.IDToken == "" {
		return "", "", fmt.Errorf("%w: token answer had no tokens", ErrRejected)
	}
	return tok.AccessToken, tok.IDToken, nil
}

// clientAssertion is how we prove we are BillEvents: a short note signed with our
// private key, valid for five minutes, usable once (jti).
func (c *Client) clientAssertion() (string, error) {
	jti, err := random(16)
	if err != nil {
		return "", err
	}
	now := time.Now().Unix()
	return signJWT(c.key, map[string]any{"alg": "RS256", "typ": "JWT"}, map[string]any{
		"iss": c.cfg.ClientID, "sub": c.cfg.ClientID, "aud": c.cfg.TokenURL,
		"iat": now, "exp": now + 300, "jti": jti,
	})
}

func signJWT(key *rsa.PrivateKey, head, claims map[string]any) (string, error) {
	h, err1 := json.Marshal(head)
	p, err2 := json.Marshal(claims)
	if err := errors.Join(err1, err2); err != nil {
		return "", err
	}
	signing := b64(h) + "." + b64(p)
	sum := sha256.Sum256([]byte(signing))
	sig, err := rsa.SignPKCS1v15(rand.Reader, key, crypto.SHA256, sum[:])
	if err != nil {
		return "", fmt.Errorf("fayda: sign: %w", err)
	}
	return signing + "." + b64(sig), nil
}

// do sends one request and returns the body. On a refusal it keeps a short piece
// of Fayda's error text for the log.
func (c *Client) do(req *http.Request, what string) ([]byte, error) {
	res, err := c.http.Do(req)
	if err != nil {
		return nil, fmt.Errorf("fayda: %s request: %w", what, err)
	}
	defer res.Body.Close()
	body, err := io.ReadAll(io.LimitReader(res.Body, 1<<20))
	if err != nil {
		return nil, fmt.Errorf("fayda: %s read: %w", what, err)
	}
	if res.StatusCode != http.StatusOK {
		snippet := string(body)
		if len(snippet) > 300 {
			snippet = snippet[:300]
		}
		return nil, fmt.Errorf("%w: %s endpoint answered %d: %s %s", ErrRejected, what, res.StatusCode, snippet, res.Header.Get("WWW-Authenticate"))
	}
	return body, nil
}

// verify reads a signed token. A broken token or a WRONG signature is an error.
// signed is false only when Fayda's matching public key could not be found.
func (c *Client) verify(ctx context.Context, token string) (claims map[string]any, signed bool, err error) {
	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		return nil, false, errors.New("not a signed token")
	}
	hb, err1 := unb64(parts[0])
	pb, err2 := unb64(parts[1])
	sig, err3 := unb64(parts[2])
	if errors.Join(err1, err2, err3) != nil {
		return nil, false, errors.New("token is not valid base64")
	}
	var head struct {
		Alg string `json:"alg"`
		Kid string `json:"kid"`
	}
	if json.Unmarshal(hb, &head) != nil || json.Unmarshal(pb, &claims) != nil {
		return nil, false, errors.New("token is not valid JSON")
	}
	switch head.Alg {
	case "RS256", "PS256", "ES256", "EdDSA":
		// Public-key signatures: only Fayda can make them, anyone can check them.
	default: // above all, never "none"
		return nil, false, fmt.Errorf("unexpected signing method %q", head.Alg)
	}

	message := []byte(parts[0] + "." + parts[1])
	keys := c.publicKeys(ctx, head.Kid)

	if head.Kid != "" {
		k, found := keys[head.Kid]
		if !found {
			return claims, false, nil
		}
		if !signatureOK(head.Alg, k, message, sig) {
			return nil, false, fmt.Errorf("%s signature does not match Fayda's key", head.Alg)
		}
		return claims, true, nil
	}
	for _, k := range keys {
		if signatureOK(head.Alg, k, message, sig) {
			return claims, true, nil
		}
	}
	if len(keys) > 0 {
		return nil, false, fmt.Errorf("%s signature does not match any of Fayda's keys", head.Alg)
	}
	return claims, false, nil
}

// signatureOK checks one signature. The key must be the right KIND for the method,
// so a token cannot trick us into using a key in a way it was not made for.
func signatureOK(alg string, key crypto.PublicKey, message, sig []byte) bool {
	sum := sha256.Sum256(message)
	switch alg {
	case "RS256":
		k, ok := key.(*rsa.PublicKey)
		return ok && rsa.VerifyPKCS1v15(k, crypto.SHA256, sum[:], sig) == nil
	case "PS256":
		k, ok := key.(*rsa.PublicKey)
		return ok && rsa.VerifyPSS(k, crypto.SHA256, sum[:], sig,
			&rsa.PSSOptions{SaltLength: rsa.PSSSaltLengthEqualsHash}) == nil
	case "ES256":
		k, ok := key.(*ecdsa.PublicKey)
		if !ok || len(sig) != 64 {
			return false
		}
		return ecdsa.Verify(k, sum[:], new(big.Int).SetBytes(sig[:32]), new(big.Int).SetBytes(sig[32:]))
	case "EdDSA":
		k, ok := key.(ed25519.PublicKey)
		return ok && ed25519.Verify(k, message, sig)
	}
	return false
}

// publicKeys returns Fayda's public keys. Downloaded once an hour, or at most once
// a minute when a token names a key we have not seen.
func (c *Client) publicKeys(ctx context.Context, kid string) map[string]crypto.PublicKey {
	c.keysMu.Lock()
	defer c.keysMu.Unlock()
	_, known := c.keys[kid]
	age := time.Since(c.keysAt)
	if age > keysTTL || (age > time.Minute && (c.keys == nil || (kid != "" && !known))) {
		c.keysAt = time.Now()
		if keys, issuer := c.download(ctx); len(keys) > 0 {
			c.keys = keys // a new map each time, never changed afterwards
			if issuer != "" {
				c.issuer = issuer
			}
		}
	}
	return c.keys
}

func (c *Client) knownIssuer() string {
	c.keysMu.Lock()
	defer c.keysMu.Unlock()
	return c.issuer
}

// download reads the discovery document, then the keys it points to.
func (c *Client) download(ctx context.Context) (map[string]crypto.PublicKey, string) {
	u, err := url.Parse(c.cfg.TokenURL)
	if err != nil {
		return nil, ""
	}
	origin := u.Scheme + "://" + u.Host

	var meta struct {
		Issuer string `json:"issuer"`
		JWKS   string `json:"jwks_uri"`
	}
	if b, err := c.getJSON(ctx, origin+"/.well-known/openid-configuration"); err == nil {
		_ = json.Unmarshal(b, &meta) // unreadable = we fall back to the usual address
	}
	for _, place := range []string{c.cfg.JWKSURL, meta.JWKS, origin + "/v1/esignet/oauth/v2/jwks.json"} {
		if place == "" {
			continue
		}
		b, err := c.getJSON(ctx, place)
		if err != nil {
			continue
		}
		if keys := parseKeys(b); len(keys) > 0 {
			return keys, meta.Issuer
		}
	}
	return nil, ""
}

// parseKeys reads a list of public keys. Kinds we do not know are skipped.
func parseKeys(b []byte) map[string]crypto.PublicKey {
	var set struct {
		Keys []struct {
			Kty string `json:"kty"`
			Kid string `json:"kid"`
			Crv string `json:"crv"`
			N   string `json:"n"`
			E   string `json:"e"`
			X   string `json:"x"`
			Y   string `json:"y"`
		} `json:"keys"`
	}
	if json.Unmarshal(b, &set) != nil {
		return nil
	}
	out := map[string]crypto.PublicKey{}
	for i, k := range set.Keys {
		n, err1 := unb64(k.N)
		e, err2 := unb64(k.E)
		x, err3 := unb64(k.X)
		y, err4 := unb64(k.Y)
		if errors.Join(err1, err2, err3, err4) != nil {
			continue
		}
		kid := k.Kid
		if kid == "" {
			kid = fmt.Sprintf("#%d", i)
		}
		switch {
		case k.Kty == "RSA" && len(n) > 0 && len(e) > 0:
			out[kid] = &rsa.PublicKey{N: new(big.Int).SetBytes(n), E: int(new(big.Int).SetBytes(e).Int64())}
		case k.Kty == "EC" && k.Crv == "P-256" && len(x) > 0 && len(y) > 0:
			out[kid] = &ecdsa.PublicKey{Curve: elliptic.P256(), X: new(big.Int).SetBytes(x), Y: new(big.Int).SetBytes(y)}
		case k.Kty == "OKP" && k.Crv == "Ed25519" && len(x) == ed25519.PublicKeySize:
			out[kid] = ed25519.PublicKey(x)
		}
	}
	return out
}

func (c *Client) getJSON(ctx context.Context, address string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return nil, err
	}
	return c.do(req, "keys")
}

// text reads one field. Fayda may send a plain string, a list of
// {language, value} pairs, or keys like "name#en".
func text(claims map[string]any, key string) string {
	pick := func(v any) string {
		switch t := v.(type) {
		case string:
			return strings.TrimSpace(t)
		case []any:
			first := ""
			for _, item := range t {
				m, ok := item.(map[string]any)
				if !ok {
					continue
				}
				val, _ := m["value"].(string)
				lang, _ := m["language"].(string)
				if lang == "eng" || lang == "en" {
					return strings.TrimSpace(val)
				}
				if first == "" {
					first = strings.TrimSpace(val)
				}
			}
			return first
		}
		return ""
	}
	for _, k := range []string{key, key + "#en", key + "#eng", key + "#am", key + "#amh"} {
		if s := pick(claims[k]); s != "" {
			return s
		}
	}
	return ""
}

func parseDate(s string) *time.Time {
	for _, layout := range []string{"2006-01-02", "2006/01/02"} {
		if t, err := time.Parse(layout, s); err == nil {
			return &t
		}
	}
	return nil
}

func audienceHas(aud any, want string) bool {
	switch t := aud.(type) {
	case string:
		return t == want
	case []any:
		for _, a := range t {
			if s, _ := a.(string); s == want {
				return true
			}
		}
	}
	return false
}

func random(n int) (string, error) {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return b64(b), nil
}

func b64(b []byte) string { return base64.RawURLEncoding.EncodeToString(b) }

func unb64(s string) ([]byte, error) {
	return base64.RawURLEncoding.DecodeString(strings.TrimRight(s, "="))
}
