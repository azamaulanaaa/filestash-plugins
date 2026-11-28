package oidc

import (
	"fmt"
	"strings"
	"testing"
)

func TestMapClaimsUsesConfiguredUserClaim(t *testing.T) {
	claims := claimsFromJSON(t, `{"login":"configured","preferred_username":"fallback","sub":"user-1"}`)
	mapping := ClaimMapping{User: "login"}

	attributes, err := MapClaims(claims, mapping)
	if err != nil {
		t.Fatalf("Cannot map the claims: %v", err)
	}

	if attributes["user"] != "configured" {
		t.Errorf("Want the configured user. Got %q.", attributes["user"])
	}
}

func TestMapClaimsUsesDefaultUserPrecedence(t *testing.T) {
	claims := claimsFromJSON(t, `{"preferred_username":"alice","email":"alice@example.com","sub":"user-1"}`)

	attributes, err := MapClaims(claims, ClaimMapping{})
	if err != nil {
		t.Fatalf("Cannot map the claims: %v", err)
	}

	if attributes["user"] != "alice" {
		t.Errorf("Want alice. Got %q.", attributes["user"])
	}
}

func TestMapClaimsFallsBackToEmailThenSubject(t *testing.T) {
	claims := claimsFromJSON(t, `{"email":"alice@example.com","sub":"user-1"}`)
	attributes, err := MapClaims(claims, ClaimMapping{})
	if err != nil {
		t.Fatalf("Cannot map the claims: %v", err)
	}

	if attributes["user"] != "alice@example.com" {
		t.Errorf("Want the email user. Got %q.", attributes["user"])
	}

	claims = claimsFromJSON(t, `{"sub":"user-1"}`)
	attributes, err = MapClaims(claims, ClaimMapping{})
	if err != nil {
		t.Fatalf("Cannot map the claims: %v", err)
	}

	if attributes["user"] != "user-1" {
		t.Errorf("Want the subject user. Got %q.", attributes["user"])
	}
}

func TestMapClaimsSetsIDEmailAndRole(t *testing.T) {
	claims := claimsFromJSON(t, `{"sub":"user-1","preferred_username":"alice","email":"alice@example.com","groups":["staff","admin"]}`)

	attributes, err := MapClaims(claims, ClaimMapping{})
	if err != nil {
		t.Fatalf("Cannot map the claims: %v", err)
	}

	if attributes["id"] != "user-1" {
		t.Errorf("Want the ID user-1. Got %q.", attributes["id"])
	}

	if attributes["email"] != "alice@example.com" {
		t.Errorf("Want the email claim. Got %q.", attributes["email"])
	}

	if attributes["role"] != "staff,admin" {
		t.Errorf("Want the joined roles. Got %q.", attributes["role"])
	}
}

func TestMapClaimsUsesConfiguredRoleClaim(t *testing.T) {
	claims := claimsFromJSON(t, `{"preferred_username":"alice","roles":["viewer","editor"],"groups":["staff"]}`)
	mapping := ClaimMapping{Role: "roles"}

	attributes, err := MapClaims(claims, mapping)
	if err != nil {
		t.Fatalf("Cannot map the claims: %v", err)
	}

	if attributes["role"] != "viewer,editor" {
		t.Errorf("Want the configured roles. Got %q.", attributes["role"])
	}
}

func TestMapClaimsRejectsClaimsWithNoUser(t *testing.T) {
	claims := claimsFromJSON(t, `{"sub":""}`)
	_, err := MapClaims(claims, ClaimMapping{})
	assertErrorCode(t, err, CodeClaims)
}

func TestMapClaimsKeepsSecretsOutOfAttributes(t *testing.T) {
	text := `{"sub":"user-1","preferred_username":"alice","access_token":"AT-SECRET-1","id_token":"IT-SECRET-2","refresh_token":"RT-SECRET-3","client_secret":"CS-SECRET-4","state_key":"SK-SECRET-5","state":"ST-SECRET-6","code":"CD-SECRET-7","nonce":"NO-SECRET-8","custom_api_key":"AK-SECRET-9"}`
	claims := claimsFromJSON(t, text)

	attributes, err := MapClaims(claims, ClaimMapping{})
	if err != nil {
		t.Fatalf("Cannot map the claims: %v", err)
	}

	blocked := []string{
		"access_token",
		"id_token",
		"refresh_token",
		"client_secret",
		"state_key",
		"state",
		"code",
		"nonce",
		"custom_api_key",
	}

	for _, name := range blocked {
		_, ok := attributes[name]
		if ok {
			t.Errorf("The attributes hold the key %q.", name)
		}
	}

	all := fmt.Sprint(attributes)
	secrets := []string{
		"AT-SECRET-1",
		"IT-SECRET-2",
		"RT-SECRET-3",
		"CS-SECRET-4",
		"SK-SECRET-5",
		"ST-SECRET-6",
		"CD-SECRET-7",
		"NO-SECRET-8",
		"AK-SECRET-9",
	}

	for _, secret := range secrets {
		assertNoSecret(t, all, secret)
	}

	if strings.Contains(all, "SECRET") {
		t.Error("The attributes hold a secret value.")
	}
}

func TestMapClaimsKeepsKeycloakUser(t *testing.T) {
	claims := claimsFromJSON(t, `{"preferred_username":"alice","keycloak_user":"kc-1"}`)

	attributes, err := MapClaims(claims, ClaimMapping{})
	if err != nil {
		t.Fatalf("Cannot map the claims: %v", err)
	}

	if attributes["keycloak_user"] != "kc-1" {
		t.Errorf("Want the keycloak user. Got %q.", attributes["keycloak_user"])
	}
}

func TestMapClaimsBlocksKeyAndSecretNames(t *testing.T) {
	text := `{"preferred_username":"alice","custom_key":"CK-SECRET-1","my-key":"MK-SECRET-2","keys":"KS-SECRET-3","https://example.com/key":"UK-SECRET-4","access_token":"AT-SECRET-5","client_secret":"CS-SECRET-6"}`
	claims := claimsFromJSON(t, text)

	attributes, err := MapClaims(claims, ClaimMapping{})
	if err != nil {
		t.Fatalf("Cannot map the claims: %v", err)
	}

	blocked := []string{
		"custom_key",
		"my-key",
		"keys",
		"https://example.com/key",
		"access_token",
		"client_secret",
	}

	for _, name := range blocked {
		_, ok := attributes[name]
		if ok {
			t.Errorf("The attributes hold the key %q.", name)
		}
	}

	all := fmt.Sprint(attributes)
	secrets := []string{
		"CK-SECRET-1",
		"MK-SECRET-2",
		"KS-SECRET-3",
		"UK-SECRET-4",
		"AT-SECRET-5",
		"CS-SECRET-6",
	}

	for _, secret := range secrets {
		assertNoSecret(t, all, secret)
	}
}
