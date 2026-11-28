package oidc

import (
	"context"
	"encoding/json"
	"strconv"
	"time"
)

// ExampleAdapter maps admin params to the flow.
// The plugin glue in filestash.go uses this adapter.
// This file imports no Filestash code.
type ExampleAdapter struct {
	Flow Flow
}

// ConfigFromParams builds a config from admin form values.
func ConfigFromParams(params map[string]string) (Config, error) {

	cfg := Config{
		Issuer:       params["issuer"],
		ClientID:     params["client_id"],
		ClientSecret: params["client_secret"],
		RedirectURI:  params["redirect_uri"],
		Scope:        params["scope"],
		StateKey:     []byte(params["state_key"]),
		TokenAuth:    params["token_auth"],

		Claims: ClaimMapping{
			User:  params["claim_user"],
			ID:    params["claim_id"],
			Email: params["claim_email"],
			Role:  params["claim_role"],
		},
	}

	skew, err := paramSeconds(params, "clock_skew")
	if err != nil {
		return Config{}, err
	}

	cfg.ClockSkew = skew
	lifetime, err := paramSeconds(params, "state_lifetime")

	if err != nil {
		return Config{}, err
	}

	cfg.StateLifetime = lifetime
	endpoints, err := paramEndpoints(params["endpoints"])
	if err != nil {
		return Config{}, err
	}

	cfg.Endpoints = endpoints

	return cfg.ApplyDefaults(), nil
}

// NewExampleAdapter builds an adapter from admin params.
func NewExampleAdapter(params map[string]string, client HTTPClient, keys KeyStore) (ExampleAdapter, error) {
	cfg, err := ConfigFromParams(params)
	if err != nil {
		return ExampleAdapter{}, err
	}

	endpoints, err := ResolveEndpoints(context.Background(), cfg, client)
	if err != nil {
		return ExampleAdapter{}, err
	}

	flow := Flow{
		Config:    cfg,
		Endpoints: endpoints,
		Client:    client,
		Keys:      keys,
	}

	return ExampleAdapter{Flow: flow}, nil
}

// EntryPoint builds the authorization redirect URL.
func (a ExampleAdapter) EntryPoint(original string) (string, error) {
	return a.Flow.AuthorizationURL(original)
}

// Callback maps the provider response to session attributes.
func (a ExampleAdapter) Callback(ctx context.Context, encoded string, code string) (map[string]string, error) {
	return a.Flow.Callback(ctx, encoded, code)
}

func paramSeconds(params map[string]string, name string) (time.Duration, error) {
	text := params[name]
	if text == "" {
		return 0, nil
	}

	value, err := strconv.ParseInt(text, 10, 64)
	if err != nil || value < 0 {
		return 0, NewError(CodeConfig, "A time value has an invalid form.")
	}

	return time.Duration(value) * time.Second, nil
}

func paramEndpoints(text string) (StaticEndpoints, error) {
	var endpoints StaticEndpoints
	if text == "" {
		return endpoints, nil
	}

	err := json.Unmarshal([]byte(text), &endpoints)
	if err != nil {
		return StaticEndpoints{}, NewError(CodeConfig, "The endpoint config has an invalid form.")
	}

	return endpoints, nil
}
