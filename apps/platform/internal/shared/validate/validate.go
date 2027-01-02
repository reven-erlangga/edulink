// Package validate contains small shared validation helpers used by feature
// usecases. Business thresholds remain configurable and are not hardcoded here.
package validate

import (
	"net/mail"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
)

// Trim collapses surrounding whitespace.
func Trim(v string) string {
	return strings.TrimSpace(v)
}

// IsUUID reports whether v is a canonical UUID.
func IsUUID(v string) bool {
	_, err := uuid.Parse(strings.TrimSpace(v))
	return err == nil
}

// Email normalizes and validates an email address.
func Email(v string) (string, bool) {
	v = strings.ToLower(strings.TrimSpace(v))
	if v == "" || len(v) > 255 || strings.ContainsAny(v, " \t\r\n") {
		return "", false
	}
	addr, err := mail.ParseAddress(v)
	if err != nil || addr.Address != v {
		return "", false
	}
	return v, true
}

// RequiredText trims v and verifies it is non-empty and within maxRunes.
func RequiredText(v string, maxRunes int) (string, bool) {
	v = strings.TrimSpace(v)
	if v == "" || (maxRunes > 0 && utf8.RuneCountInString(v) > maxRunes) {
		return "", false
	}
	return v, true
}

// OptionalText trims v and verifies it is within maxRunes when provided.
func OptionalText(v string, maxRunes int) (string, bool) {
	v = strings.TrimSpace(v)
	if maxRunes > 0 && utf8.RuneCountInString(v) > maxRunes {
		return "", false
	}
	return v, true
}

// Date validates an optional YYYY-MM-DD date string.
func Date(v string) (string, bool) {
	v = strings.TrimSpace(v)
	if v == "" {
		return "", true
	}
	if len(v) != 10 {
		return "", false
	}
	if _, err := time.Parse("2006-01-02", v); err != nil {
		return "", false
	}
	return v, true
}

// Year validates an optional four-digit year string.
func Year(v string) (string, bool) {
	v = strings.TrimSpace(v)
	if v == "" {
		return "", true
	}
	if len(v) != 4 {
		return "", false
	}
	for _, r := range v {
		if r < '0' || r > '9' {
			return "", false
		}
	}
	return v, true
}

// OneOf reports whether v equals one of the allowed values (case-insensitive).
func OneOf(v string, allowed ...string) (string, bool) {
	v = strings.ToLower(strings.TrimSpace(v))
	for _, a := range allowed {
		if v == a {
			return v, true
		}
	}
	return "", false
}
