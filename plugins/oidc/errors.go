package oidc

import "errors"

// Code names one class of OIDC failure.
type Code string

// The package defines one code for each failure class.
const (
	CodeConfig     Code = "config"
	CodeState      Code = "state"
	CodeStaleState Code = "stale_state"
	CodeRequest    Code = "request"
	CodeToken      Code = "token"
	CodeClaims     Code = "claims"
)

// Error carries a safe message for one failure class.
// The message never holds a token, a secret, or a key.
type Error struct {
	Code    Code
	Message string
}

// Error returns the code and the safe message.
func (e *Error) Error() string {
	return "oidc: " + string(e.Code) + ": " + e.Message
}

// NewError builds an error with a safe message.
func NewError(code Code, message string) error {
	return &Error{Code: code, Message: message}
}

// ErrAuthenticationFailed tells the core to ask the user to retry.
var ErrAuthenticationFailed = errors.New("oidc: authentication failed")
