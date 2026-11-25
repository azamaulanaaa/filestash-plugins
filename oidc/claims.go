package oidc

import (
	"encoding/json"
	"strings"
)

var blockedAttributes = []string{
	"state",
	"code",
	"nonce",
}

var blockedTerms = []string{
	"token",
	"secret",
	"password",
	"credential",
	"verifier",
}

var blockedKeyTerms = []string{
	"key",
	"keys",
}

// MapClaims maps claims to safe session attributes.
func MapClaims(claims IDTokenClaims, mapping ClaimMapping) (map[string]string, error) {
	attributes := map[string]string{}

	for name, raw := range claims.Values {
		if isBlockedAttribute(name) {
			continue
		}

		value, ok := attributeValue(raw)
		if !ok || value == "" {
			continue
		}

		attributes[name] = value
	}

	user := firstClaim(claims, mapping.User, DefaultUserClaim, "email", DefaultIDClaim)
	id := firstClaim(claims, mapping.ID, DefaultIDClaim)
	email := firstClaim(claims, mapping.Email, DefaultEmailClaim)

	role := ""
	for _, name := range []string{mapping.Role, DefaultRoleClaim} {
		values, ok := claims.Strings(name)
		if !ok {
			continue
		}

		role = strings.Join(values, ",")
		if role != "" {
			break
		}
	}

	if user == "" {
		return nil, NewError(CodeClaims, "The claims do not supply a user value.")
	}

	setAttribute(attributes, "user", user)
	setAttribute(attributes, "id", id)
	setAttribute(attributes, "email", email)
	setAttribute(attributes, "role", role)

	return attributes, nil
}

func isBlockedAttribute(name string) bool {
	lower := strings.ToLower(name)

	for _, blocked := range blockedAttributes {
		if lower == blocked {
			return true
		}
	}

	for _, term := range blockedTerms {
		if strings.Contains(lower, term) {
			return true
		}
	}

	for _, term := range blockedKeyTerms {
		if hasWord(lower, term) {
			return true
		}
	}

	return false
}

func hasWord(text string, word string) bool {
	start := 0

	for {
		index := strings.Index(text[start:], word)
		if index < 0 {
			return false
		}

		index += start
		before := index == 0 || !isLetter(text[index-1])
		end := index + len(word)
		after := end == len(text) || !isLetter(text[end])
		if before && after {
			return true
		}

		start = index + 1
	}
}

func isLetter(value byte) bool {
	return (value >= 'a' && value <= 'z') || (value >= 'A' && value <= 'Z')
}

func attributeValue(raw json.RawMessage) (string, bool) {
	text := strings.TrimSpace(string(raw))
	if text == "" || text == "null" || strings.HasPrefix(text, "{") {
		return "", false
	}

	if strings.HasPrefix(text, "[") {
		var values []string
		err := json.Unmarshal(raw, &values)
		if err != nil {
			return "", false
		}

		return strings.Join(values, ","), true
	}

	if strings.HasPrefix(text, "\"") {
		var value string
		err := json.Unmarshal(raw, &value)
		if err != nil {
			return "", false
		}

		return value, true
	}

	return text, true
}

func firstClaim(claims IDTokenClaims, names ...string) string {
	for _, name := range names {
		if name == "" {
			continue
		}

		value, ok := claims.String(name)
		if ok && value != "" {
			return value
		}
	}

	return ""
}

func setAttribute(attributes map[string]string, name string, value string) {
	if value != "" {
		attributes[name] = value
	}
}
