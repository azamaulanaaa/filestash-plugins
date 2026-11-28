package oidc

import (
	"context"
	"crypto"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"io"
	"math/big"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

// JWK holds one RSA public key from the provider.
type JWK struct {
	Kid string `json:"kid"`
	Kty string `json:"kty"`
	Alg string `json:"alg"`
	Use string `json:"use"`
	N   string `json:"n"`
	E   string `json:"e"`
}

// KeyStore supplies the signing keys for ID tokens.
type KeyStore interface {
	Keys(ctx context.Context) ([]JWK, error)
	Refresh(ctx context.Context) ([]JWK, error)
}

// HTTPKeyStore reads a JWKS document and caches its keys.
// The mutex makes the cache safe for concurrent HTTP requests.
type HTTPKeyStore struct {
	Endpoint string
	Client   HTTPClient
	mu       sync.Mutex
	keys     []JWK
}

// Keys returns the cached keys or reads them from the provider.
func (s *HTTPKeyStore) Keys(ctx context.Context) ([]JWK, error) {
	s.mu.Lock()
	keys := s.keys
	s.mu.Unlock()

	if keys != nil {
		return keys, nil
	}

	return s.Refresh(ctx)
}

// Refresh reads the JWKS document again and replaces the cached keys.
func (s *HTTPKeyStore) Refresh(ctx context.Context) ([]JWK, error) {
	err := checkEndpoint(s.Endpoint)
	if err != nil {
		return nil, err
	}

	request, err := http.NewRequestWithContext(ctx, http.MethodGet, s.Endpoint, nil)
	if err != nil {
		return nil, NewError(CodeConfig, "The JWKS URL has an invalid form.")
	}

	response, err := s.Client.Do(request)
	if err != nil {
		return nil, NewError(CodeRequest, "The package cannot reach the JWKS endpoint.")
	}
	defer response.Body.Close()

	if response.StatusCode != http.StatusOK {
		return nil, NewError(CodeRequest, "The provider rejected the JWKS request.")
	}

	var set struct {
		Keys []JWK `json:"keys"`
	}
	err = json.NewDecoder(io.LimitReader(response.Body, 1<<20)).Decode(&set)
	if err != nil {
		return nil, NewError(CodeToken, "The JWKS document has an invalid form.")
	}

	s.mu.Lock()
	s.keys = set.Keys
	keys := s.keys
	s.mu.Unlock()

	return keys, nil
}

// PublicKey builds an RSA public key from one JWK.
func (k JWK) PublicKey() (*rsa.PublicKey, error) {
	if k.Kty != "RSA" {
		return nil, NewError(CodeToken, "The provider key is not an RSA key.")
	}

	modulus, err := base64.RawURLEncoding.DecodeString(k.N)
	if err != nil {
		return nil, NewError(CodeToken, "The provider key has an invalid form.")
	}

	exponent, err := base64.RawURLEncoding.DecodeString(k.E)
	if err != nil || len(exponent) == 0 || len(exponent) > 4 {
		return nil, NewError(CodeToken, "The provider key has an invalid form.")
	}

	buffer := make([]byte, 4)
	copy(buffer[4-len(exponent):], exponent)
	public := &rsa.PublicKey{
		N: new(big.Int).SetBytes(modulus),
		E: int(binary.BigEndian.Uint32(buffer)),
	}

	return public, nil
}

// TokenResponse holds the values from the token endpoint.
// The flow keeps these values out of the attribute map.
type TokenResponse struct {
	AccessToken  string `json:"access_token"`
	IDToken      string `json:"id_token"`
	TokenType    string `json:"token_type"`
	ExpiresIn    int64  `json:"expires_in"`
	RefreshToken string `json:"refresh_token"`
	Scope        string `json:"scope"`
}

// ExchangeCode sends the authorization code and the PKCE verifier.
func ExchangeCode(ctx context.Context, cfg Config, endpoints Endpoints, client HTTPClient, state LoginState, code string) (TokenResponse, error) {
	var result TokenResponse

	if code == "" {
		return result, NewError(CodeRequest, "The callback has no authorization code.")
	}

	err := checkEndpoint(endpoints.Token)
	if err != nil {
		return result, err
	}

	form := url.Values{}
	form.Set("grant_type", "authorization_code")
	form.Set("code", code)
	form.Set("redirect_uri", cfg.RedirectURI)
	form.Set("client_id", cfg.ClientID)
	form.Set("code_verifier", state.Verifier)

	if cfg.TokenAuth == "post" {
		form.Set("client_secret", cfg.ClientSecret)
	}

	request, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoints.Token, strings.NewReader(form.Encode()))
	if err != nil {
		return result, NewError(CodeConfig, "The token URL has an invalid form.")
	}

	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	if cfg.TokenAuth != "post" {
		request.SetBasicAuth(cfg.ClientID, cfg.ClientSecret)
	}

	response, err := client.Do(request)
	if err != nil {
		return result, NewError(CodeRequest, "The package cannot reach the token endpoint.")
	}
	defer response.Body.Close()

	if response.StatusCode != http.StatusOK {
		return result, NewError(CodeRequest, "The provider rejected the token request.")
	}

	err = json.NewDecoder(io.LimitReader(response.Body, 1<<20)).Decode(&result)
	if err != nil {
		return result, NewError(CodeToken, "The token response has an invalid form.")
	}

	if result.IDToken == "" {
		return TokenResponse{}, NewError(CodeToken, "The token response has no ID token.")
	}

	return result, nil
}

// IDTokenClaims holds the claims from a checked ID token.
type IDTokenClaims struct {
	Values map[string]json.RawMessage
}

// String returns one string claim.
func (c IDTokenClaims) String(name string) (string, bool) {
	raw, ok := c.Values[name]
	if !ok {
		return "", false
	}

	var value string
	err := json.Unmarshal(raw, &value)
	if err != nil {
		return "", false
	}

	return value, true
}

// Strings returns one claim as a list of strings.
func (c IDTokenClaims) Strings(name string) ([]string, bool) {
	raw, ok := c.Values[name]
	if !ok {
		return nil, false
	}

	var one string
	err := json.Unmarshal(raw, &one)
	if err == nil {
		return []string{one}, true
	}

	var many []string
	err = json.Unmarshal(raw, &many)
	if err != nil {
		return nil, false
	}

	return many, true
}

// Int64 returns one numeric claim.
func (c IDTokenClaims) Int64(name string) (int64, bool) {
	raw, ok := c.Values[name]
	if !ok {
		return 0, false
	}

	var value int64
	err := json.Unmarshal(raw, &value)
	if err != nil {
		return 0, false
	}

	return value, true
}

// CheckIDToken checks the signature and the required claims.
func CheckIDToken(ctx context.Context, raw string, cfg Config, keys KeyStore, nonce string, now time.Time) (IDTokenClaims, error) {
	var claims IDTokenClaims

	parts := strings.Split(raw, ".")
	if len(parts) != 3 {
		return claims, NewError(CodeToken, "The ID token has an invalid form.")
	}

	var header struct {
		Alg string `json:"alg"`
		Kid string `json:"kid"`
	}
	head, err := base64.RawURLEncoding.DecodeString(parts[0])
	if err != nil {
		return claims, NewError(CodeToken, "The ID token has an invalid form.")
	}

	err = json.Unmarshal(head, &header)
	if err != nil {
		return claims, NewError(CodeToken, "The ID token has an invalid form.")
	}

	if header.Alg != "RS256" {
		return claims, NewError(CodeToken, "The ID token has an unknown algorithm.")
	}

	list, err := keys.Keys(ctx)
	if err != nil {
		return claims, NewError(CodeRequest, "The package cannot read the provider keys.")
	}

	signature, err := base64.RawURLEncoding.DecodeString(parts[2])
	if err != nil {
		return claims, NewError(CodeToken, "The ID token has an invalid form.")
	}

	message := parts[0] + "." + parts[1]
	verified, tried := verifySignature(list, header.Kid, message, signature)
	if !verified && !tried {
		list, err = keys.Refresh(ctx)
		if err != nil {
			return claims, NewError(CodeRequest, "The package cannot read the provider keys.")
		}

		verified, tried = verifySignature(list, header.Kid, message, signature)
	}

	if !tried {
		return claims, NewError(CodeToken, "The ID token has an unknown key ID.")
	}

	if !verified {
		return claims, NewError(CodeToken, "The ID token has an invalid signature.")
	}

	payload, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return claims, NewError(CodeToken, "The ID token has an invalid form.")
	}

	err = json.Unmarshal(payload, &claims.Values)
	if err != nil || claims.Values == nil {
		return IDTokenClaims{}, NewError(CodeToken, "The ID token has an invalid form.")
	}

	err = checkClaims(claims, cfg, nonce, now)
	if err != nil {
		return IDTokenClaims{}, err
	}

	return claims, nil
}

func verifySignature(list []JWK, kid string, message string, signature []byte) (bool, bool) {
	hash := sha256.Sum256([]byte(message))
	tried := false

	for _, item := range list {
		if item.Kty != "RSA" {
			continue
		}

		if kid != "" && item.Kid != kid {
			continue
		}

		public, err := item.PublicKey()
		if err != nil {
			continue
		}

		tried = true
		err = rsa.VerifyPKCS1v15(public, crypto.SHA256, hash[:], signature)
		if err == nil {
			return true, true
		}
	}

	return false, tried
}

func checkClaims(claims IDTokenClaims, cfg Config, nonce string, now time.Time) error {

	issuer, ok := claims.String("iss")
	if !ok || issuer != cfg.Issuer {
		return NewError(CodeToken, "The ID token has the wrong issuer.")
	}

	audience, ok := claims.Strings("aud")
	if !ok {
		return NewError(CodeToken, "The ID token has no audience.")
	}

	found := false
	for _, value := range audience {
		if value == cfg.ClientID {
			found = true
		}
	}
	if !found {
		return NewError(CodeToken, "The ID token has the wrong audience.")
	}

	if len(audience) > 1 {
		authorizedParty, ok := claims.String("azp")
		if !ok || authorizedParty != cfg.ClientID {
			return NewError(CodeToken, "The ID token has the wrong authorized party.")
		}
	}

	expiry, ok := claims.Int64("exp")
	if !ok {
		return NewError(CodeToken, "The ID token has no expiry time.")
	}

	skew := skewSeconds(cfg.ClockSkew)
	if now.Unix() > expiry+skew {
		return NewError(CodeToken, "The ID token is past its expiry time.")
	}

	notBefore, ok := claims.Int64("nbf")
	if ok && now.Unix() < notBefore-skew {
		return NewError(CodeToken, "The ID token is not valid yet.")
	}

	value, ok := claims.String("nonce")
	if !ok || value != nonce {
		return NewError(CodeToken, "The ID token has no matching nonce.")
	}

	return nil
}

func skewSeconds(value time.Duration) int64 {
	if value < 0 {
		return 0
	}

	return int64(value / time.Second)
}
