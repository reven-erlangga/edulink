package biz

import (
	"strings"
	"unicode/utf8"
)

// RedactedAuditValue replaces secrets (passwords, tokens, activation codes).
const RedactedAuditValue = "[redacted]"

var secretAuditKeys = []string{
	"password", "passwd", "pwd", "passphrase",
	"token", "accesstoken", "refreshtoken", "idtoken", "resettoken", "activationtoken",
	"secret", "authorization", "cookie", "apikey", "credential", "otp",
	"hash", "passwordhash", "code", "activationcode", "otpcode",
}

var piiAuditKeys = []string{
	"email", "useremail", "guardianemail", "studentemail", "identifier",
	"phone", "phonenumber", "whatsapp", "fullname", "studentname", "guardianname", "name",
	"nik", "nisn", "nis", "address", "birthdate", "birthplace",
}

// MaskAuditEvent returns a copy of event with secrets removed and PII masked in
// Before, After, and Meta. It never mutates the caller's maps.
func MaskAuditEvent(event AuditEvent) AuditEvent {
	event.Before = MaskAuditMap(event.Before)
	event.After = MaskAuditMap(event.After)
	event.Meta = MaskAuditMap(event.Meta)
	return event
}

// MaskAuditMap sanitizes a nested audit payload map.
func MaskAuditMap(values map[string]any) map[string]any {
	if values == nil {
		return nil
	}
	masked := make(map[string]any, len(values))
	for key, value := range values {
		masked[key] = maskAuditKeyValue(key, value)
	}
	return masked
}

func maskAuditKeyValue(key string, value any) any {
	normalized := normalizeAuditKey(key)
	if isSecretAuditKey(normalized) {
		return RedactedAuditValue
	}
	if isPIIAuditKey(normalized) {
		return maskPIIValue(value)
	}
	switch typed := value.(type) {
	case map[string]any:
		return MaskAuditMap(typed)
	case map[string]string:
		converted := make(map[string]any, len(typed))
		for nestedKey, nestedValue := range typed {
			converted[nestedKey] = nestedValue
		}
		return MaskAuditMap(converted)
	case []any:
		return maskAuditSlice(typed)
	case []string:
		out := make([]any, 0, len(typed))
		for _, item := range typed {
			out = append(out, item)
		}
		return out
	default:
		return value
	}
}

func maskAuditSlice(values []any) []any {
	if values == nil {
		return nil
	}
	masked := make([]any, 0, len(values))
	for _, item := range values {
		switch typed := item.(type) {
		case map[string]any:
			masked = append(masked, MaskAuditMap(typed))
		case []any:
			masked = append(masked, maskAuditSlice(typed))
		default:
			// Arrays carry values without their key context, so free-form
			// strings are masked defensively as PII.
			if text, ok := item.(string); ok {
				masked = append(masked, MaskPII(text))
				continue
			}
			masked = append(masked, item)
		}
	}
	return masked
}

func isSecretAuditKey(normalized string) bool {
	for _, secret := range secretAuditKeys {
		if normalized == secret {
			return true
		}
	}
	// Compound credential names (`access_token`, `password_hash`) are
	// secrets too, but unrelated keys such as `status_code` are not.
	for _, suffix := range []string{"token", "password", "secret", "hash", "credential"} {
		if strings.HasSuffix(normalized, suffix) {
			return true
		}
	}
	return false
}

func isPIIAuditKey(normalized string) bool {
	for _, key := range piiAuditKeys {
		if normalized == key {
			return true
		}
	}
	return false
}

func normalizeAuditKey(key string) string {
	key = strings.ToLower(strings.TrimSpace(key))
	key = strings.ReplaceAll(key, "_", "")
	key = strings.ReplaceAll(key, "-", "")
	key = strings.ReplaceAll(key, ".", "")
	return key
}

func maskPIIValue(value any) any {
	text, ok := value.(string)
	if !ok {
		return value
	}
	return MaskPII(text)
}

// MaskPII masks common personal identifiers while keeping enough shape to
// correlate events (first character, domain suffix, and last phone digits).
func MaskPII(value string) string {
	trimmed := strings.TrimSpace(value)
	if trimmed == "" {
		return ""
	}
	if strings.Contains(trimmed, "@") {
		return MaskEmail(trimmed)
	}
	if digits := countDigits(trimmed); digits >= 7 {
		return MaskPhone(trimmed)
	}
	return MaskName(trimmed)
}

// MaskEmail masks the local part and domain label: `ani@demo.sch.id` becomes
// `a***@***.id`.
func MaskEmail(email string) string {
	at := strings.LastIndex(email, "@")
	if at <= 0 || at == len(email)-1 {
		return MaskName(email)
	}
	local := email[:at]
	domain := email[at+1:]
	maskedLocal := string(firstRune(local)) + "***"
	suffix := ""
	if dot := strings.LastIndex(domain, "."); dot >= 0 && dot < len(domain)-1 {
		suffix = domain[dot:]
	}
	return maskedLocal + "@***" + suffix
}

// MaskPhone keeps a dialing prefix and the last four digits.
func MaskPhone(phone string) string {
	trimmed := strings.TrimSpace(phone)
	if len(trimmed) <= 4 {
		return "***"
	}
	last := trimmed[len(trimmed)-4:]
	prefix := ""
	if strings.HasPrefix(trimmed, "+") {
		prefix = "+"
	}
	return prefix + "***" + last
}

// MaskName keeps the first rune and hides the rest.
func MaskName(name string) string {
	trimmed := strings.TrimSpace(name)
	if trimmed == "" {
		return ""
	}
	r, _ := utf8.DecodeRuneInString(trimmed)
	return string(r) + "***"
}

func firstRune(value string) rune {
	r, _ := utf8.DecodeRuneInString(value)
	return r
}

func countDigits(value string) int {
	count := 0
	for _, r := range value {
		if r >= '0' && r <= '9' {
			count++
		}
	}
	return count
}
