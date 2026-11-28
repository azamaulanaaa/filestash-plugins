package oidc

import (
	"context"
	"encoding/base64"
	"fmt"
	"strings"
	"testing"
	"time"
)

func TestCheckIDTokenAcceptsValidClaims(t *testing.T) {
	cfg := testConfig()
	now := time.Unix(1700000000, 0).UTC()
	private, jwk := testKeyPair(t, "kid-1")
	keys := &keyStoreStub{keys: []JWK{jwk}}
	claims := testClaims(cfg, "nonce-1", now.Unix()+300)
	token := signTestJWT(t, private, "kid-1", claims)

	result, err := CheckIDToken(context.Background(), token, cfg, keys, "nonce-1", now)
	if err != nil {
		t.Fatalf("The valid ID token failed: %v", err)
	}

	value, ok := result.String("preferred_username")
	if !ok || value != "alice" {
		t.Errorf("Want the user alice. Got %q.", value)
	}
}

func TestCheckIDTokenRejectsIssuerMismatch(t *testing.T) {

	cfg := testConfig()
	now := time.Unix(1700000000, 0).UTC()
	private, jwk := testKeyPair(t, "kid-1")
	keys := &keyStoreStub{keys: []JWK{jwk}}
	claims := strings.Replace(testClaims(cfg, "nonce-1", now.Unix()+300), cfg.Issuer, "https://other.example", 1)
	token := signTestJWT(t, private, "kid-1", claims)

	_, err := CheckIDToken(context.Background(), token, cfg, keys, "nonce-1", now)
	assertErrorCode(t, err, CodeToken)
}

func TestCheckIDTokenRejectsAudienceMismatch(t *testing.T) {

	cfg := testConfig()
	now := time.Unix(1700000000, 0).UTC()
	private, jwk := testKeyPair(t, "kid-1")
	keys := &keyStoreStub{keys: []JWK{jwk}}
	claims := strings.Replace(testClaims(cfg, "nonce-1", now.Unix()+300), cfg.ClientID, "other-client", 1)
	token := signTestJWT(t, private, "kid-1", claims)

	_, err := CheckIDToken(context.Background(), token, cfg, keys, "nonce-1", now)
	assertErrorCode(t, err, CodeToken)
}

func TestCheckIDTokenRejectsNonceMismatch(t *testing.T) {
	cfg := testConfig()
	now := time.Unix(1700000000, 0).UTC()
	private, jwk := testKeyPair(t, "kid-1")
	keys := &keyStoreStub{keys: []JWK{jwk}}
	claims := testClaims(cfg, "nonce-1", now.Unix()+300)
	token := signTestJWT(t, private, "kid-1", claims)

	_, err := CheckIDToken(context.Background(), token, cfg, keys, "other-nonce", now)
	assertErrorCode(t, err, CodeToken)
}

func TestCheckIDTokenRejectsExpiredClaims(t *testing.T) {
	cfg := testConfig()
	now := time.Unix(1700000000, 0).UTC()
	private, jwk := testKeyPair(t, "kid-1")
	keys := &keyStoreStub{keys: []JWK{jwk}}
	claims := testClaims(cfg, "nonce-1", now.Unix()-100)
	token := signTestJWT(t, private, "kid-1", claims)

	_, err := CheckIDToken(context.Background(), token, cfg, keys, "nonce-1", now)
	assertErrorCode(t, err, CodeToken)
}

func TestCheckIDTokenRejectsBadSignature(t *testing.T) {

	cfg := testConfig()
	now := time.Unix(1700000000, 0).UTC()
	_, jwk := testKeyPair(t, "kid-1")
	other, _ := testKeyPair(t, "kid-2")
	keys := &keyStoreStub{keys: []JWK{jwk}}
	claims := testClaims(cfg, "nonce-1", now.Unix()+300)
	token := signTestJWT(t, other, "kid-1", claims)

	_, err := CheckIDToken(context.Background(), token, cfg, keys, "nonce-1", now)
	assertErrorCode(t, err, CodeToken)
}

func TestCheckIDTokenRefreshesKeysOnUnknownID(t *testing.T) {

	cfg := testConfig()
	now := time.Unix(1700000000, 0).UTC()
	private, newKey := testKeyPair(t, "kid-new")
	_, oldKey := testKeyPair(t, "kid-old")
	keys := &keyStoreStub{keys: []JWK{oldKey}, next: []JWK{newKey}}

	claims := testClaims(cfg, "nonce-1", now.Unix()+300)
	token := signTestJWT(t, private, "kid-new", claims)

	_, err := CheckIDToken(context.Background(), token, cfg, keys, "nonce-1", now)
	if err != nil {
		t.Fatalf("The refreshed key failed: %v", err)
	}

	if keys.refreshCalls != 1 {
		t.Errorf("Want one key refresh. Got %d.", keys.refreshCalls)
	}
}

func TestCheckIDTokenRejectsUnknownAlgorithm(t *testing.T) {

	cfg := testConfig()
	now := time.Unix(1700000000, 0).UTC()
	private, jwk := testKeyPair(t, "kid-1")
	keys := &keyStoreStub{keys: []JWK{jwk}}
	claims := testClaims(cfg, "nonce-1", now.Unix()+300)
	token := signTestJWT(t, private, "kid-1", claims)
	parts := strings.Split(token, ".")
	parts[0] = encodeTestHeader(`{"alg":"HS256","kid":"kid-1"}`)
	token = strings.Join(parts, ".")

	_, err := CheckIDToken(context.Background(), token, cfg, keys, "nonce-1", now)
	assertErrorCode(t, err, CodeToken)
}

func encodeTestHeader(text string) string {
	return base64.RawURLEncoding.EncodeToString([]byte(text))
}

func multiAudienceClaims(cfg Config, nonce string, expiry int64, azp string) string {
	azpClaim := ""
	if azp != "" {
		azpClaim = fmt.Sprintf(`,"azp":%q`, azp)
	}

	return fmt.Sprintf(
		`{"iss":%q,"aud":[%q,"other-client"],"exp":%d,"nonce":%q%s,"sub":"user-1","preferred_username":"alice"}`,
		cfg.Issuer,
		cfg.ClientID,
		expiry,
		nonce,
		azpClaim,
	)
}

func TestCheckIDTokenChecksAuthorizedParty(t *testing.T) {
	cfg := testConfig()
	now := time.Unix(1700000000, 0).UTC()
	private, jwk := testKeyPair(t, "kid-1")
	keys := &keyStoreStub{keys: []JWK{jwk}}

	cases := []struct {
		name     string
		azp      string
		wantFail bool
	}{
		{"missing azp", "", true},
		{"wrong azp", "other-client", true},
		{"correct azp", cfg.ClientID, false},
	}

	for _, item := range cases {
		t.Run(item.name, func(t *testing.T) {
			claims := multiAudienceClaims(cfg, "nonce-1", now.Unix()+300, item.azp)
			token := signTestJWT(t, private, "kid-1", claims)

			_, err := CheckIDToken(context.Background(), token, cfg, keys, "nonce-1", now)
			if item.wantFail {
				assertErrorCode(t, err, CodeToken)
				return
			}

			if err != nil {
				t.Fatalf("The token with azp failed: %v", err)
			}
		})
	}
}

func TestCheckIDTokenFindsKeyWithoutKid(t *testing.T) {
	cfg := testConfig()
	now := time.Unix(1700000000, 0).UTC()
	_, first := testKeyPair(t, "kid-1")
	private, second := testKeyPair(t, "kid-2")
	keys := &keyStoreStub{keys: []JWK{first, second}}
	claims := testClaims(cfg, "nonce-1", now.Unix()+300)
	token := signTestJWT(t, private, "", claims)

	result, err := CheckIDToken(context.Background(), token, cfg, keys, "nonce-1", now)
	if err != nil {
		t.Fatalf("The token without a key ID failed: %v", err)
	}

	value, ok := result.String("preferred_username")
	if !ok || value != "alice" {
		t.Errorf("Want the user alice. Got %q.", value)
	}

	if keys.refreshCalls != 0 {
		t.Errorf("Want no key refresh. Got %d.", keys.refreshCalls)
	}
}
