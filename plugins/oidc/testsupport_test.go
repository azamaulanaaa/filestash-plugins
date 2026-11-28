package oidc

import (
	"bytes"
	"context"
	"crypto"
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
	"strings"
	"testing"
	"time"
)

func testConfig() Config {

	cfg := Config{
		Issuer:        "https://issuer.example",
		ClientID:      "client-1",
		ClientSecret:  "client-secret-xyz",
		RedirectURI:   "https://app.example/api/session/auth/",
		Scope:         "openid profile email",
		StateKey:      bytes.Repeat([]byte{0x2A}, 32),
		ClockSkew:     30 * time.Second,
		StateLifetime: 600 * time.Second,
		TokenAuth:     "basic",

		Endpoints: StaticEndpoints{
			Authorization: "https://issuer.example/authorize",
			Token:         "https://issuer.example/token",
			JWKS:          "https://issuer.example/jwks",
			Userinfo:      "https://issuer.example/userinfo",
		},
	}

	return cfg.ApplyDefaults()
}

func testEndpoints() Endpoints {
	return Endpoints{
		Authorization: "https://issuer.example/authorize",
		Token:         "https://issuer.example/token",
		JWKS:          "https://issuer.example/jwks",
		Userinfo:      "https://issuer.example/userinfo",
	}
}

type fixedClock struct {
	now time.Time
}

func (c fixedClock) Now() time.Time {
	return c.now
}

type keyStoreStub struct {
	keys         []JWK
	next         []JWK
	refreshCalls int
}

func (s *keyStoreStub) Keys(ctx context.Context) ([]JWK, error) {
	return s.keys, nil
}

func (s *keyStoreStub) Refresh(ctx context.Context) ([]JWK, error) {
	s.refreshCalls++

	if s.next != nil {
		s.keys = s.next
	}

	return s.keys, nil
}

type clientStub struct {
	status   int
	body     string
	requests []*http.Request
	lastForm url.Values
}

func (s *clientStub) Do(request *http.Request) (*http.Response, error) {
	s.requests = append(s.requests, request)

	if request.Method == http.MethodPost {
		raw, err := io.ReadAll(request.Body)
		if err != nil {
			return nil, err
		}

		form, err := url.ParseQuery(string(raw))
		if err != nil {
			return nil, err
		}

		s.lastForm = form
	}

	status := s.status
	if status == 0 {
		status = http.StatusOK
	}

	return &http.Response{
		StatusCode: status,
		Body:       io.NopCloser(strings.NewReader(s.body)),
		Header:     http.Header{},
	}, nil
}

func testKeyPair(t *testing.T, kid string) (*rsa.PrivateKey, JWK) {
	t.Helper()
	private, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatalf("Cannot create an RSA key: %v", err)
	}

	jwk := JWK{
		Kid: kid,
		Kty: "RSA",
		Alg: "RS256",
		Use: "sig",
		N:   base64.RawURLEncoding.EncodeToString(private.N.Bytes()),
		E:   base64.RawURLEncoding.EncodeToString(big.NewInt(int64(private.E)).Bytes()),
	}

	return private, jwk
}

func signTestJWT(t *testing.T, private *rsa.PrivateKey, kid string, claims string) string {
	t.Helper()
	header := fmt.Sprintf(`{"alg":"RS256","kid":%q}`, kid)
	head := base64.RawURLEncoding.EncodeToString([]byte(header))
	body := base64.RawURLEncoding.EncodeToString([]byte(claims))
	message := head + "." + body
	hash := sha256.Sum256([]byte(message))
	signature, err := rsa.SignPKCS1v15(rand.Reader, private, crypto.SHA256, hash[:])
	if err != nil {
		t.Fatalf("Cannot sign the ID token: %v", err)
	}

	return message + "." + base64.RawURLEncoding.EncodeToString(signature)
}

func testClaims(cfg Config, nonce string, expiry int64) string {
	return fmt.Sprintf(
		`{"iss":%q,"aud":%q,"exp":%d,"nonce":%q,"sub":"user-1","preferred_username":"alice","email":"alice@example.com","groups":["staff","admin"]}`,
		cfg.Issuer,
		cfg.ClientID,
		expiry,
		nonce,
	)
}

func claimsFromJSON(t *testing.T, text string) IDTokenClaims {
	t.Helper()
	values := map[string]json.RawMessage{}
	err := json.Unmarshal([]byte(text), &values)
	if err != nil {
		t.Fatalf("Cannot read the test claims: %v", err)
	}

	return IDTokenClaims{Values: values}
}

func assertErrorCode(t *testing.T, err error, want Code) {
	t.Helper()

	if err == nil {
		t.Fatalf("Want error code %q. Got no error.", want)
	}

	var oidcError *Error
	if !errors.As(err, &oidcError) {
		t.Fatalf("Want an OIDC error. Got %T.", err)
	}

	if oidcError.Code != want {
		t.Fatalf("Want error code %q. Got %q.", want, oidcError.Code)
	}
}

func assertNoSecret(t *testing.T, text string, secret string) {
	t.Helper()

	if strings.Contains(text, secret) {
		t.Errorf("The text holds the value %q.", secret)
	}
}
