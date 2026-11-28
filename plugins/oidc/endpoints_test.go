package oidc

import (
	"context"
	"testing"
)

const discoveryTestBody = `{"issuer":"https://issuer.example","authorization_endpoint":"https://issuer.example/authorize","token_endpoint":"https://issuer.example/token","jwks_uri":"https://issuer.example/jwks","userinfo_endpoint":"https://issuer.example/userinfo"}`

func TestResolveEndpointsUsesFullStaticSet(t *testing.T) {
	cfg := testConfig()
	client := &clientStub{}

	endpoints, err := ResolveEndpoints(context.Background(), cfg, client)
	if err != nil {
		t.Fatalf("Cannot resolve the endpoints: %v", err)
	}

	if endpoints != testEndpoints() {
		t.Errorf("Want the static endpoints. Got %v.", endpoints)
	}

	if len(client.requests) != 0 {
		t.Errorf("Want no discovery request. Got %d.", len(client.requests))
	}
}

func TestResolveEndpointsMergesPartialStaticOverride(t *testing.T) {
	cfg := testConfig()
	cfg.Endpoints = StaticEndpoints{JWKS: "https://static.example/jwks"}
	client := &clientStub{body: discoveryTestBody}

	endpoints, err := ResolveEndpoints(context.Background(), cfg, client)
	if err != nil {
		t.Fatalf("Cannot resolve the endpoints: %v", err)
	}

	if endpoints.Authorization != "https://issuer.example/authorize" {
		t.Errorf("Want the discovered authorization endpoint. Got %q.", endpoints.Authorization)
	}

	if endpoints.Token != "https://issuer.example/token" {
		t.Errorf("Want the discovered token endpoint. Got %q.", endpoints.Token)
	}

	if endpoints.JWKS != "https://static.example/jwks" {
		t.Errorf("Want the static JWKS endpoint. Got %q.", endpoints.JWKS)
	}

	if endpoints.Userinfo != "https://issuer.example/userinfo" {
		t.Errorf("Want the discovered userinfo endpoint. Got %q.", endpoints.Userinfo)
	}
}

func TestResolveEndpointsRejectsInsecureOverride(t *testing.T) {
	cfg := testConfig()
	cfg.Endpoints = StaticEndpoints{JWKS: "http://static.example/jwks"}
	client := &clientStub{body: discoveryTestBody}

	_, err := ResolveEndpoints(context.Background(), cfg, client)
	assertErrorCode(t, err, CodeConfig)
}
