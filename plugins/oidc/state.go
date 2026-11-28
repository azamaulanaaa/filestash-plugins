package oidc

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"time"
)

const (
	stateKeyName        = "oidc"
	statePayloadVersion = 1
)

type statePayload struct {
	Version  int    `json:"v"`
	Verifier string `json:"verifier"`
	Nonce    string `json:"nonce"`
	Created  int64  `json:"created"`
}

// LoginState carries the encoded state and its encrypted values.
type LoginState struct {
	Encoded  string
	Verifier string
	Nonce    string
	Created  time.Time
	Keys     map[string]json.RawMessage
}

// NewLoginState keeps the keys of original and adds an encrypted oidc key.
func NewLoginState(original string, cfg Config, now time.Time) (LoginState, error) {
	keys, err := decodeStateKeys(original)
	if err != nil {
		return LoginState{}, err
	}

	verifier, err := NewCodeVerifier()
	if err != nil {
		return LoginState{}, err
	}

	nonce, err := newNonce()
	if err != nil {
		return LoginState{}, err
	}

	payload := statePayload{
		Version:  statePayloadVersion,
		Verifier: verifier,
		Nonce:    nonce,
		Created:  now.Unix(),
	}

	sealed, err := encryptPayload(payload, cfg.StateKey)
	if err != nil {
		return LoginState{}, err
	}

	keys[stateKeyName], err = json.Marshal(sealed)
	if err != nil {
		return LoginState{}, NewError(CodeState, "The package cannot encode the state.")
	}

	raw, err := json.Marshal(keys)
	if err != nil {
		return LoginState{}, NewError(CodeState, "The package cannot encode the state.")
	}

	return LoginState{
		Encoded:  base64.StdEncoding.EncodeToString(raw),
		Verifier: verifier,
		Nonce:    nonce,
		Created:  now,
		Keys:     keys,
	}, nil
}

// ParseLoginState reads the encrypted values and checks their age.
func ParseLoginState(encoded string, cfg Config, now time.Time) (LoginState, error) {
	raw, err := decodeStateBase64(encoded)
	if err != nil {
		return LoginState{}, NewError(CodeState, "The state value has an invalid form.")
	}

	keys := map[string]json.RawMessage{}
	err = json.Unmarshal(raw, &keys)
	if err != nil || keys[stateKeyName] == nil {
		return LoginState{}, NewError(CodeState, "The state value has an invalid form.")
	}

	var sealed string
	err = json.Unmarshal(keys[stateKeyName], &sealed)
	if err != nil {
		return LoginState{}, NewError(CodeState, "The state value has an invalid form.")
	}

	payload, err := decryptPayload(sealed, cfg.StateKey)
	if err != nil {
		return LoginState{}, err
	}

	if payload.Version != statePayloadVersion {
		return LoginState{}, NewError(CodeState, "The state value has an unknown version.")
	}

	err = CheckCodeVerifier(payload.Verifier)
	if err != nil {
		return LoginState{}, err
	}

	created := time.Unix(payload.Created, 0)
	age := now.Sub(created)
	lifetime := cfg.StateLifetime
	skew := cfg.ClockSkew

	if lifetime <= 0 {
		lifetime = DefaultStateLifetime
	}

	if skew < 0 {
		skew = 0
	}

	if age > lifetime+skew {
		return LoginState{}, NewError(CodeStaleState, "The state value is too old.")
	}

	if age < -skew {
		return LoginState{}, NewError(CodeStaleState, "The state value is too new.")
	}

	return LoginState{
		Encoded:  encoded,
		Verifier: payload.Verifier,
		Nonce:    payload.Nonce,
		Created:  created,
		Keys:     keys,
	}, nil
}

func decodeStateKeys(original string) (map[string]json.RawMessage, error) {
	keys := map[string]json.RawMessage{}
	if original == "" {
		return keys, nil
	}

	raw, err := decodeStateBase64(original)
	if err != nil {
		return nil, NewError(CodeState, "The state value has an invalid form.")
	}

	err = json.Unmarshal(raw, &keys)
	if err != nil || keys == nil {
		return nil, NewError(CodeState, "The state value has an invalid form.")
	}

	delete(keys, stateKeyName)
	return keys, nil
}

func decodeStateBase64(text string) ([]byte, error) {
	encodings := []*base64.Encoding{
		base64.StdEncoding,
		base64.RawStdEncoding,
		base64.URLEncoding,
		base64.RawURLEncoding,
	}

	for _, enc := range encodings {
		raw, err := enc.DecodeString(text)
		if err == nil {
			return raw, nil
		}
	}

	return nil, NewError(CodeState, "The state value has an invalid form.")
}

func stateAESKey(secret []byte) [32]byte {
	return sha256.Sum256(secret)
}

func encryptPayload(payload statePayload, secret []byte) (string, error) {
	raw, err := json.Marshal(payload)
	if err != nil {
		return "", NewError(CodeState, "The package cannot encode the state.")
	}

	key := stateAESKey(secret)
	block, err := aes.NewCipher(key[:])
	if err != nil {
		return "", NewError(CodeState, "The package cannot encrypt the state.")
	}

	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", NewError(CodeState, "The package cannot encrypt the state.")
	}

	nonce := make([]byte, gcm.NonceSize())
	_, err = rand.Read(nonce)
	if err != nil {
		return "", NewError(CodeState, "The package cannot encrypt the state.")
	}

	sealed := gcm.Seal(nonce, nonce, raw, nil)
	return base64.RawURLEncoding.EncodeToString(sealed), nil
}

func decryptPayload(encoded string, secret []byte) (statePayload, error) {
	var payload statePayload

	sealed, err := base64.RawURLEncoding.DecodeString(encoded)
	if err != nil {
		return payload, NewError(CodeState, "The state value has an invalid form.")
	}

	key := stateAESKey(secret)
	block, err := aes.NewCipher(key[:])
	if err != nil {
		return payload, NewError(CodeState, "The package cannot decrypt the state.")
	}

	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return payload, NewError(CodeState, "The package cannot decrypt the state.")
	}

	if len(sealed) < gcm.NonceSize() {
		return payload, NewError(CodeState, "The state value has an invalid form.")
	}

	raw, err := gcm.Open(nil, sealed[:gcm.NonceSize()], sealed[gcm.NonceSize():], nil)
	if err != nil {
		return payload, NewError(CodeState, "The state value has an invalid form.")
	}

	err = json.Unmarshal(raw, &payload)
	if err != nil {
		return payload, NewError(CodeState, "The state value has an invalid form.")
	}

	return payload, nil
}
