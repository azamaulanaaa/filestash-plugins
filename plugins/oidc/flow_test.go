package oidc

import (
	"context"
	"encoding/base64"
	"fmt"
	"net/url"
	"testing"
	"time"
)

func TestFlowAuthorizationURLUsesS256PKCE(t *testing.T) {
	cfg := testConfig()
	now := time.Unix(1700000000, 0).UTC()
	flow := Flow{
		Config:    cfg,
		Endpoints: testEndpoints(),
		Clock:     fixedClock{now},
	}

	original := base64.StdEncoding.EncodeToString([]byte(`{"label":"team"}`))
	address, err := flow.AuthorizationURL(original)
	if err != nil {
		t.Fatalf("Cannot build the authorization URL: %v", err)
	}

	parsed, err := url.Parse(address)
	if err != nil {
		t.Fatalf("Cannot parse the authorization URL: %v", err)
	}

	values := parsed.Query()
	if values.Get("response_type") != "code" {
		t.Errorf("Want the code response type. Got %q.", values.Get("response_type"))
	}

	if values.Get("code_challenge_method") != "S256" {
		t.Errorf("Want S256. Got %q.", values.Get("code_challenge_method"))
	}

	state, err := ParseLoginState(values.Get("state"), cfg, now)
	if err != nil {
		t.Fatalf("Cannot read the state from the URL: %v", err)
	}

	if values.Get("code_challenge") != CodeChallenge(state.Verifier) {
		t.Error("The challenge does not match the verifier.")
	}

	if values.Get("nonce") != state.Nonce {
		t.Error("The nonce does not match the state.")
	}

	if string(state.Keys["label"]) != `"team"` {
		t.Error("The original state key did not survive the redirect.")
	}
}

func TestFlowCallbackRejectsTamperedState(t *testing.T) {
	cfg := testConfig()
	now := time.Unix(1700000000, 0).UTC()
	state, err := NewLoginState("", cfg, now)
	if err != nil {
		t.Fatalf("Cannot build the state: %v", err)
	}

	flow := Flow{
		Config:    cfg,
		Endpoints: testEndpoints(),
		Clock:     fixedClock{now},
	}

	_, err = flow.Callback(context.Background(), state.Encoded+"x", "code-1")
	assertErrorCode(t, err, CodeState)
}

func TestFlowCallbackReturnsMappedAttributes(t *testing.T) {

	cfg := testConfig()
	now := time.Unix(1700000000, 0).UTC()
	private, jwk := testKeyPair(t, "kid-1")
	state, err := NewLoginState("", cfg, now)
	if err != nil {
		t.Fatalf("Cannot build the state: %v", err)
	}

	claims := testClaims(cfg, state.Nonce, now.Unix()+300)
	token := signTestJWT(t, private, "kid-1", claims)
	body := fmt.Sprintf(`{"access_token":"AT-SECRET-1","id_token":%q,"token_type":"Bearer"}`, token)
	client := &clientStub{body: body}
	keys := &keyStoreStub{keys: []JWK{jwk}}

	flow := Flow{
		Config:    cfg,
		Endpoints: testEndpoints(),
		Client:    client,
		Keys:      keys,
		Clock:     fixedClock{now},
	}

	attributes, err := flow.Callback(context.Background(), state.Encoded, "code-1")
	if err != nil {
		t.Fatalf("The login failed: %v", err)
	}

	if attributes["user"] != "alice" {
		t.Errorf("Want the user alice. Got %q.", attributes["user"])
	}

	if attributes["id"] != "user-1" {
		t.Errorf("Want the ID user-1. Got %q.", attributes["id"])
	}

	if attributes["role"] != "staff,admin" {
		t.Errorf("Want the joined roles. Got %q.", attributes["role"])
	}

	all := fmt.Sprint(attributes)
	assertNoSecret(t, all, "AT-SECRET-1")
	assertNoSecret(t, all, cfg.ClientSecret)
	assertNoSecret(t, all, string(cfg.StateKey))
}

func TestFlowSendsPKCEVerifierWithoutSecretInForm(t *testing.T) {

	cfg := testConfig()
	now := time.Unix(1700000000, 0).UTC()
	private, jwk := testKeyPair(t, "kid-1")
	state, err := NewLoginState("", cfg, now)
	if err != nil {
		t.Fatalf("Cannot build the state: %v", err)
	}

	claims := testClaims(cfg, state.Nonce, now.Unix()+300)
	token := signTestJWT(t, private, "kid-1", claims)
	body := fmt.Sprintf(`{"id_token":%q}`, token)
	client := &clientStub{body: body}
	keys := &keyStoreStub{keys: []JWK{jwk}}

	flow := Flow{
		Config:    cfg,
		Endpoints: testEndpoints(),
		Client:    client,
		Keys:      keys,
		Clock:     fixedClock{now},
	}

	_, err = flow.Callback(context.Background(), state.Encoded, "code-1")
	if err != nil {
		t.Fatalf("The login failed: %v", err)
	}

	if client.lastForm.Get("code_verifier") != state.Verifier {
		t.Error("The token request has the wrong verifier.")
	}

	if client.lastForm.Get("grant_type") != "authorization_code" {
		t.Error("The token request has the wrong grant type.")
	}

	if client.lastForm.Get("client_secret") != "" {
		t.Error("The token form holds the client secret.")
	}
}

func TestFlowErrorsNeverHoldSecrets(t *testing.T) {

	cfg := testConfig()
	now := time.Unix(1700000000, 0).UTC()
	body := `{"error":"invalid_client","client_secret":"LEAK-SECRET-1","access_token":"LEAK-SECRET-2"}`
	client := &clientStub{status: 400, body: body}
	state, err := NewLoginState("", cfg, now)
	if err != nil {
		t.Fatalf("Cannot build the state: %v", err)
	}

	flow := Flow{
		Config:    cfg,
		Endpoints: testEndpoints(),
		Client:    client,
		Clock:     fixedClock{now},
	}

	_, err = flow.Callback(context.Background(), state.Encoded, "code-1")
	assertErrorCode(t, err, CodeRequest)
	assertNoSecret(t, err.Error(), "LEAK-SECRET-1")
	assertNoSecret(t, err.Error(), "LEAK-SECRET-2")
}
