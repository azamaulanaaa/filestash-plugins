package oidc

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"strings"
)

const (
	minVerifierLength = 43
	maxVerifierLength = 128
	verifierBytes     = 32
	nonceBytes        = 16
	verifierAlphabet  = "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789-._~"
)

// NewCodeVerifier creates a PKCE verifier with 43 characters.
func NewCodeVerifier() (string, error) {
	raw := make([]byte, verifierBytes)
	_, err := rand.Read(raw)
	if err != nil {
		return "", NewError(CodeRequest, "The package cannot create a code verifier.")
	}
	return base64.RawURLEncoding.EncodeToString(raw), nil
}

// CodeChallenge hashes a verifier with SHA-256 for the S256 method.
func CodeChallenge(verifier string) string {
	sum := sha256.Sum256([]byte(verifier))
	return base64.RawURLEncoding.EncodeToString(sum[:])
}

// CheckCodeVerifier reports whether a verifier follows the PKCE rules.
func CheckCodeVerifier(verifier string) error {
	if len(verifier) < minVerifierLength || len(verifier) > maxVerifierLength {
		return NewError(CodeState, "The code verifier has an invalid length.")
	}
	for _, r := range verifier {
		if !isVerifierRune(r) {
			return NewError(CodeState, "The code verifier has an invalid character.")
		}
	}
	return nil
}

func isVerifierRune(r rune) bool {
	return strings.ContainsRune(verifierAlphabet, r)
}

func newNonce() (string, error) {
	raw := make([]byte, nonceBytes)
	_, err := rand.Read(raw)
	if err != nil {
		return "", NewError(CodeRequest, "The package cannot create a nonce.")
	}
	return base64.RawURLEncoding.EncodeToString(raw), nil
}
