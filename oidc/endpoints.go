package oidc

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"strings"
)

// HTTPClient sends requests to the provider.
type HTTPClient interface {
	Do(*http.Request) (*http.Response, error)
}

// Endpoints holds the provider URLs for one login flow.
type Endpoints struct {
	Authorization string
	Token         string
	JWKS          string
	Userinfo      string
}

type discoveryDocument struct {
	Issuer        string `json:"issuer"`
	Authorization string `json:"authorization_endpoint"`
	Token         string `json:"token_endpoint"`
	JWKS          string `json:"jwks_uri"`
	Userinfo      string `json:"userinfo_endpoint"`
}

// ResolveEndpoints reads the discovery data or uses static endpoints.
// A partial static set applies each value as an override.
func ResolveEndpoints(ctx context.Context, cfg Config, client HTTPClient) (Endpoints, error) {
	static := cfg.Endpoints
	if static.Authorization != "" && static.Token != "" && static.JWKS != "" {
		endpoints := Endpoints{
			Authorization: static.Authorization,
			Token:         static.Token,
			JWKS:          static.JWKS,
			Userinfo:      static.Userinfo,
		}

		err := checkEndpoint(endpoints.Authorization)
		if err != nil {
			return Endpoints{}, err
		}

		err = checkEndpoint(endpoints.Token)
		if err != nil {
			return Endpoints{}, err
		}

		err = checkEndpoint(endpoints.JWKS)
		if err != nil {
			return Endpoints{}, err
		}

		if endpoints.Userinfo != "" {
			err = checkEndpoint(endpoints.Userinfo)
			if err != nil {
				return Endpoints{}, err
			}
		}

		return endpoints, nil
	}

	doc, err := readDiscovery(ctx, cfg.Issuer, client)
	if err != nil {
		return Endpoints{}, err
	}

	endpoints := Endpoints{
		Authorization: doc.Authorization,
		Token:         doc.Token,
		JWKS:          doc.JWKS,
		Userinfo:      doc.Userinfo,
	}

	overrides := []struct {
		value  string
		target *string
	}{
		{static.Authorization, &endpoints.Authorization},
		{static.Token, &endpoints.Token},
		{static.JWKS, &endpoints.JWKS},
		{static.Userinfo, &endpoints.Userinfo},
	}

	for _, item := range overrides {
		if item.value == "" {
			continue
		}

		err = checkEndpoint(item.value)
		if err != nil {
			return Endpoints{}, err
		}

		*item.target = item.value
	}

	return endpoints, nil
}

// AuthorizationURL builds the browser redirect with S256 PKCE.
func AuthorizationURL(cfg Config, endpoints Endpoints, state LoginState) (string, error) {
	err := checkEndpoint(endpoints.Authorization)
	if err != nil {
		return "", err
	}

	target, err := url.Parse(endpoints.Authorization)
	if err != nil {
		return "", NewError(CodeConfig, "The authorization URL has an invalid endpoint.")
	}

	values := target.Query()
	values.Set("response_type", "code")
	values.Set("client_id", cfg.ClientID)
	values.Set("redirect_uri", cfg.RedirectURI)

	if cfg.Scope != "" {
		values.Set("scope", cfg.Scope)
	}

	values.Set("state", state.Encoded)
	values.Set("code_challenge", CodeChallenge(state.Verifier))
	values.Set("code_challenge_method", "S256")
	values.Set("nonce", state.Nonce)
	target.RawQuery = values.Encode()

	return target.String(), nil
}

func readDiscovery(ctx context.Context, issuer string, client HTTPClient) (discoveryDocument, error) {
	var doc discoveryDocument

	err := checkEndpoint(issuer)
	if err != nil {
		return doc, err
	}

	base := strings.TrimRight(issuer, "/")
	address := base + "/.well-known/openid-configuration"
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return doc, NewError(CodeConfig, "The discovery URL has an invalid form.")
	}

	response, err := client.Do(request)
	if err != nil {
		return doc, NewError(CodeRequest, "The package cannot reach the discovery endpoint.")
	}
	defer response.Body.Close()

	if response.StatusCode != http.StatusOK {
		return doc, NewError(CodeRequest, "The provider rejected the discovery request.")
	}

	err = json.NewDecoder(io.LimitReader(response.Body, 1<<20)).Decode(&doc)
	if err != nil {
		return doc, NewError(CodeToken, "The discovery document has an invalid form.")
	}

	if doc.Issuer != issuer {
		return doc, NewError(CodeToken, "The discovery issuer differs from the config.")
	}

	err = checkEndpoint(doc.Authorization)
	if err != nil {
		return doc, err
	}

	err = checkEndpoint(doc.Token)
	if err != nil {
		return doc, err
	}

	err = checkEndpoint(doc.JWKS)
	if err != nil {
		return doc, err
	}

	return doc, nil
}

func checkEndpoint(raw string) error {
	parsed, err := url.Parse(raw)
	if err != nil || parsed.Scheme != "https" || parsed.Host == "" {
		return NewError(CodeConfig, "The provider endpoint must use TLS.")
	}

	return nil
}
