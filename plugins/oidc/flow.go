package oidc

import (
	"context"
	"time"
)

// Clock supplies the current time.
type Clock interface {
	Now() time.Time
}

type wallClock struct{}

// Now returns the current UTC time.
func (wallClock) Now() time.Time {
	return time.Now().UTC()
}

// Flow joins the login steps for one provider.
type Flow struct {
	Config    Config
	Endpoints Endpoints
	Client    HTTPClient
	Keys      KeyStore
	Clock     Clock
}

// AuthorizationURL builds the redirect for the browser.
func (f Flow) AuthorizationURL(original string) (string, error) {
	cfg, err := f.checkedConfig()
	if err != nil {
		return "", err
	}

	state, err := NewLoginState(original, cfg, f.now())
	if err != nil {
		return "", err
	}

	return AuthorizationURL(cfg, f.Endpoints, state)
}

// Callback checks the state and the token, then maps the claims.
func (f Flow) Callback(ctx context.Context, encoded string, code string) (map[string]string, error) {
	cfg, err := f.checkedConfig()
	if err != nil {
		return nil, err
	}

	state, err := ParseLoginState(encoded, cfg, f.now())
	if err != nil {
		return nil, err
	}

	response, err := ExchangeCode(ctx, cfg, f.Endpoints, f.Client, state, code)
	if err != nil {
		return nil, err
	}

	claims, err := CheckIDToken(ctx, response.IDToken, cfg, f.Keys, state.Nonce, f.now())
	if err != nil {
		return nil, err
	}

	return MapClaims(claims, cfg.Claims)
}

func (f Flow) checkedConfig() (Config, error) {
	cfg := f.Config.ApplyDefaults()
	err := cfg.Check()
	if err != nil {
		return Config{}, err
	}

	return cfg, nil
}

func (f Flow) now() time.Time {
	if f.Clock == nil {
		return wallClock{}.Now()
	}

	return f.Clock.Now()
}
