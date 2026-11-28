package oidc

import (
	"encoding/base64"
	"encoding/json"
	"testing"
	"time"
)

func TestStateRoundTripPreservesOriginalKeys(t *testing.T) {
	cfg := testConfig()
	now := time.Unix(1700000000, 0).UTC()
	original := base64.StdEncoding.EncodeToString([]byte(`{"label":"team","state":"abc"}`))

	state, err := NewLoginState(original, cfg, now)
	if err != nil {
		t.Fatalf("Cannot build the state: %v", err)
	}

	parsed, err := ParseLoginState(state.Encoded, cfg, now)
	if err != nil {
		t.Fatalf("Cannot read the state: %v", err)
	}

	if parsed.Verifier != state.Verifier {
		t.Errorf("The verifier changed. Want %q. Got %q.", state.Verifier, parsed.Verifier)
	}

	if parsed.Nonce != state.Nonce {
		t.Errorf("The nonce changed. Want %q. Got %q.", state.Nonce, parsed.Nonce)
	}

	if string(parsed.Keys["label"]) != `"team"` {
		t.Errorf("The label key changed. Got %s.", parsed.Keys["label"])
	}

	if string(parsed.Keys["state"]) != `"abc"` {
		t.Errorf("The state key changed. Got %s.", parsed.Keys["state"])
	}

	_, ok := parsed.Keys[stateKeyName]
	if !ok {
		t.Error("The parsed state has no oidc key.")
	}
}

func TestStateRejectsTamperedEncryptedValue(t *testing.T) {
	cfg := testConfig()
	now := time.Unix(1700000000, 0).UTC()
	state, err := NewLoginState("", cfg, now)
	if err != nil {
		t.Fatalf("Cannot build the state: %v", err)
	}

	raw, err := base64.StdEncoding.DecodeString(state.Encoded)
	if err != nil {
		t.Fatalf("Cannot read the encoded state: %v", err)
	}

	keys := map[string]json.RawMessage{}
	err = json.Unmarshal(raw, &keys)
	if err != nil {
		t.Fatalf("Cannot read the state keys: %v", err)
	}

	var sealed string
	err = json.Unmarshal(keys[stateKeyName], &sealed)
	if err != nil {
		t.Fatalf("Cannot read the oidc key: %v", err)
	}

	sealedBytes, err := base64.RawURLEncoding.DecodeString(sealed)
	if err != nil {
		t.Fatalf("Cannot read the encrypted value: %v", err)
	}

	sealedBytes[len(sealedBytes)-1] ^= 1
	keys[stateKeyName], err = json.Marshal(base64.RawURLEncoding.EncodeToString(sealedBytes))
	if err != nil {
		t.Fatalf("Cannot encode the changed value: %v", err)
	}

	raw, err = json.Marshal(keys)
	if err != nil {
		t.Fatalf("Cannot encode the changed state: %v", err)
	}

	_, err = ParseLoginState(base64.StdEncoding.EncodeToString(raw), cfg, now)
	assertErrorCode(t, err, CodeState)
}

func TestStateRejectsWrongStateKey(t *testing.T) {
	cfg := testConfig()
	now := time.Unix(1700000000, 0).UTC()
	state, err := NewLoginState("", cfg, now)
	if err != nil {
		t.Fatalf("Cannot build the state: %v", err)
	}

	other := cfg
	other.StateKey = []byte("a-different-key-with-32-bytes-xx")
	_, err = ParseLoginState(state.Encoded, other, now)
	assertErrorCode(t, err, CodeState)
}

func TestStateRejectsStaleValue(t *testing.T) {
	cfg := testConfig()
	now := time.Unix(1700000000, 0).UTC()
	state, err := NewLoginState("", cfg, now)
	if err != nil {
		t.Fatalf("Cannot build the state: %v", err)
	}

	_, err = ParseLoginState(state.Encoded, cfg, now.Add(631*time.Second))
	assertErrorCode(t, err, CodeStaleState)
}

func TestStateAcceptsValueInsideSkew(t *testing.T) {
	cfg := testConfig()
	now := time.Unix(1700000000, 0).UTC()
	state, err := NewLoginState("", cfg, now)
	if err != nil {
		t.Fatalf("Cannot build the state: %v", err)
	}

	_, err = ParseLoginState(state.Encoded, cfg, now.Add(620*time.Second))
	if err != nil {
		t.Fatalf("The state inside the skew failed: %v", err)
	}
}

func TestStateRejectsFutureValue(t *testing.T) {
	cfg := testConfig()
	now := time.Unix(1700000000, 0).UTC()
	state, err := NewLoginState("", cfg, now)
	if err != nil {
		t.Fatalf("Cannot build the state: %v", err)
	}

	_, err = ParseLoginState(state.Encoded, cfg, now.Add(-31*time.Second))
	assertErrorCode(t, err, CodeStaleState)
}
