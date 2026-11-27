// Package oidc implements an OpenID Connect login flow for Filestash.
// The package uses the Go standard library only.
// The plugin glue in filestash.go compiles with the fts5 or filestash build tag.
package oidc

import "time"

// Config holds the settings for one login flow.
type Config struct {
	Issuer        string
	ClientID      string
	ClientSecret  string
	RedirectURI   string
	Scope         string
	Claims        ClaimMapping
	StateKey      []byte
	ClockSkew     time.Duration
	StateLifetime time.Duration
	Endpoints     StaticEndpoints
	TokenAuth     string
}

// ClaimMapping names the claims that supply the canonical keys.
type ClaimMapping struct {
	User  string
	ID    string
	Email string
	Role  string
}

// StaticEndpoints holds endpoint overrides for deployments without discovery.
type StaticEndpoints struct {
	Authorization string
	Token         string
	JWKS          string
	Userinfo      string
}

// Defaults for one login flow.
const (
	DefaultScope         = "openid profile email"
	DefaultClockSkew     = 30 * time.Second
	DefaultStateLifetime = 600 * time.Second
	DefaultUserClaim     = "preferred_username"
	DefaultIDClaim       = "sub"
	DefaultEmailClaim    = "email"
	DefaultRoleClaim     = "groups"
	DefaultTokenAuth     = "basic"
)

// ApplyDefaults fills the unset settings with the package defaults.
func (c Config) ApplyDefaults() Config {
	if c.Scope == "" {
		c.Scope = DefaultScope
	}

	if c.ClockSkew == 0 {
		c.ClockSkew = DefaultClockSkew
	}

	if c.StateLifetime == 0 {
		c.StateLifetime = DefaultStateLifetime
	}

	if c.Claims.User == "" {
		c.Claims.User = DefaultUserClaim
	}

	if c.Claims.ID == "" {
		c.Claims.ID = DefaultIDClaim
	}

	if c.Claims.Email == "" {
		c.Claims.Email = DefaultEmailClaim
	}

	if c.Claims.Role == "" {
		c.Claims.Role = DefaultRoleClaim
	}

	if c.TokenAuth == "" {
		c.TokenAuth = DefaultTokenAuth
	}

	return c
}

// Check reports the first config problem that the package finds.
func (c Config) Check() error {
	if c.Issuer == "" {
		return NewError(CodeConfig, "The config has no issuer.")
	}
	if c.ClientID == "" {
		return NewError(CodeConfig, "The config has no client ID.")
	}
	if c.ClientSecret == "" {
		return NewError(CodeConfig, "The config has no client secret.")
	}
	if c.RedirectURI == "" {
		return NewError(CodeConfig, "The config has no redirect URI.")
	}
	if len(c.StateKey) < 16 {
		return NewError(CodeConfig, "The state key is too short.")
	}
	if c.ClockSkew < 0 {
		return NewError(CodeConfig, "The clock skew is negative.")
	}
	if c.StateLifetime <= 0 {
		return NewError(CodeConfig, "The state lifetime is not positive.")
	}
	if c.TokenAuth != "basic" && c.TokenAuth != "post" {
		return NewError(CodeConfig, "The token auth has an unknown value.")
	}
	return nil
}
