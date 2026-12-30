package fayda

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"encoding/base64"
	"encoding/json"
	"errors"
	"math/big"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
	"time"

	"github.com/google/uuid"
)

func newKey(t *testing.T) *rsa.PrivateKey {
	t.Helper()
	k, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	return k
}

type fakeFayda struct {
	signer *rsa.PrivateKey // signs userinfo; swap it to forge an answer
	nonce  string          // goes into the ID token
}

func setup(t *testing.T) (*Client, *fakeFayda) {
	t.Helper()
	ours, theirs := newKey(t), newKey(t)
	f := &fakeFayda{signer: theirs}
	mux := http.NewServeMux()
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)

	reply := func(w http.ResponseWriter, v any) { _ = json.NewEncoder(w).Encode(v) }
	head := map[string]any{"alg": "RS256", "kid": "k1"}
	mux.HandleFunc("/.well-known/openid-configuration", func(w http.ResponseWriter, _ *http.Request) {
		reply(w, map[string]string{"issuer": srv.URL, "jwks_uri": srv.URL + "/jwks"})
	})
	mux.HandleFunc("/jwks", func(w http.ResponseWriter, _ *http.Request) {
		reply(w, map[string]any{"keys": []map[string]string{{
			"kty": "RSA", "kid": "k1", "n": b64(theirs.N.Bytes()), "e": b64(big.NewInt(int64(theirs.E)).Bytes()),
		}}})
	})
	mux.HandleFunc("/token", func(w http.ResponseWriter, r *http.Request) {
		if r.FormValue("code_verifier") == "" || r.FormValue("client_assertion") == "" {
			http.Error(w, "invalid_client", http.StatusBadRequest)
			return
		}
		id, _ := signJWT(theirs, head, map[string]any{
			"iss": srv.URL, "aud": "client-1", "sub": "person-1", "nonce": f.nonce, "exp": time.Now().Add(time.Hour).Unix(),
		})
		reply(w, map[string]string{"access_token": "access", "id_token": id})
	})
	mux.HandleFunc("/userinfo", func(w http.ResponseWriter, _ *http.Request) {
		tok, _ := signJWT(f.signer, head, map[string]any{
			"sub": "person-1", "name": "Abebe Kebede", "birthdate": "1995/03/14", "phone_number": "0911234567",
		})
		_, _ = w.Write([]byte(tok))
	})

	jwk, _ := json.Marshal(map[string]string{
		"kty": "RSA", "n": b64(ours.N.Bytes()), "e": b64(big.NewInt(int64(ours.E)).Bytes()),
		"d": b64(ours.D.Bytes()), "p": b64(ours.Primes[0].Bytes()), "q": b64(ours.Primes[1].Bytes()),
	})
	c, err := New(Config{
		ClientID: "client-1", PrivateKeyB64: base64.StdEncoding.EncodeToString(jwk),
		RedirectURI: "http://localhost:3001/callback", AuthorizeURL: srv.URL + "/authorize",
		TokenURL: srv.URL + "/token", UserinfoURL: srv.URL + "/userinfo", RequireSigned: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	return c, f
}

// begin starts an attempt, lets the fake echo its nonce, and returns the state.
func begin(t *testing.T, c *Client, f *fakeFayda, user uuid.UUID) string {
	t.Helper()
	address, err := c.Begin(user)
	if err != nil {
		t.Fatal(err)
	}
	u, err := url.Parse(address)
	if err != nil {
		t.Fatal(err)
	}
	f.nonce = u.Query().Get("nonce")
	return u.Query().Get("state")
}

func TestVerification(t *testing.T) {
	c, f := setup(t)
	ctx, user := context.Background(), uuid.New()

	state := begin(t, c, f, user)
	id, err := c.Finish(ctx, user, state, "code")
	if err != nil {
		t.Fatalf("Finish: %v", err)
	}
	if id.FullName != "Abebe Kebede" || id.Sub != "person-1" || id.Birthdate == nil || !id.Signed {
		t.Errorf("identity = %+v", id)
	}
	if _, err := c.Finish(ctx, user, state, "code"); !errors.Is(err, ErrUnknownAttempt) {
		t.Errorf("the same state twice: err = %v", err)
	}

	state = begin(t, c, f, user)
	if _, err := c.Finish(ctx, uuid.New(), state, "code"); !errors.Is(err, ErrUnknownAttempt) {
		t.Errorf("another account's attempt: err = %v", err)
	}

	state = begin(t, c, f, user)
	f.nonce = "someone-elses"
	if _, err := c.Finish(ctx, user, state, "code"); !errors.Is(err, ErrRejected) {
		t.Errorf("a replayed ID token: err = %v", err)
	}

	state = begin(t, c, f, user)
	f.signer = newKey(t) // details signed by a stranger
	if _, err := c.Finish(ctx, user, state, "code"); !errors.Is(err, ErrRejected) {
		t.Errorf("forged details: err = %v", err)
	}
}

func TestBadPrivateKeys(t *testing.T) {
	for _, raw := range []string{"", "<paste here>", "aGVsbG8="} {
		if _, err := readPrivateKey(raw); err == nil {
			t.Errorf("accepted %q", raw)
		}
	}
}
