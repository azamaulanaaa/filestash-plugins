package oidc

import (
	"crypto/sha256"
	"encoding/base64"
	"strings"
	"testing"
)

func TestGeneratedVerifierFollowsPKCERules(t *testing.T) {
	verifier, err := NewCodeVerifier()
	if err != nil {
		t.Fatalf("Cannot create a verifier: %v", err)
	}

	if len(verifier) != minVerifierLength {
		t.Errorf("Want %d characters. Got %d.", minVerifierLength, len(verifier))
	}

	err = CheckCodeVerifier(verifier)
	if err != nil {
		t.Fatalf("The generated verifier failed the check: %v", err)
	}

	for _, r := range verifier {
		if !isVerifierRune(r) {
			t.Errorf("The verifier holds the invalid rune %q.", r)
		}
	}
}

func TestCodeChallengeUsesS256(t *testing.T) {
	verifier := strings.Repeat("a", minVerifierLength)
	want := base64.RawURLEncoding.EncodeToString(sha256Sum(verifier))

	if CodeChallenge(verifier) != want {
		t.Errorf("Want challenge %q. Got %q.", want, CodeChallenge(verifier))
	}
}

func TestCheckVerifierRejectsShortValue(t *testing.T) {
	err := CheckCodeVerifier(strings.Repeat("a", minVerifierLength-1))
	assertErrorCode(t, err, CodeState)
}

func TestCheckVerifierRejectsLongValue(t *testing.T) {
	err := CheckCodeVerifier(strings.Repeat("a", maxVerifierLength+1))
	assertErrorCode(t, err, CodeState)
}

func TestCheckVerifierRejectsInvalidCharacter(t *testing.T) {
	verifier := strings.Repeat("a", minVerifierLength-1) + "!"
	err := CheckCodeVerifier(verifier)
	assertErrorCode(t, err, CodeState)
}

func sha256Sum(text string) []byte {
	sum := sha256.Sum256([]byte(text))
	return sum[:]
}
