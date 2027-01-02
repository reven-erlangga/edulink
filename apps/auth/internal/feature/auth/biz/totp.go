package biz

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha1" //nolint:gosec // SHA-1 is mandated by RFC 4226/6238 HOTP/TOTP.
	"encoding/base32"
	"encoding/binary"
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// TOTP (RFC 6238) over HOTP (RFC 4226): HMAC-SHA1, dynamic truncation.
// Period and digits come from the resolved auth policy, never from code.

var totpEncoding = base32.StdEncoding.WithPadding(base32.NoPadding)

// GenerateTotpSecret returns a new random base32 TOTP secret (20 bytes).
func GenerateTotpSecret() (string, error) {
	buf := make([]byte, 20)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return totpEncoding.EncodeToString(buf), nil
}

// TotpOtpAuthURI builds the otpauth:// provisioning URI for authenticator apps.
func TotpOtpAuthURI(issuer, accountName, secret string, digits int, period time.Duration) string {
	label := url.PathEscape(issuer + ":" + accountName)
	q := url.Values{}
	q.Set("secret", secret)
	q.Set("issuer", issuer)
	q.Set("algorithm", "SHA1")
	q.Set("digits", strconv.Itoa(digits))
	q.Set("period", strconv.Itoa(int(period/time.Second)))
	return "otpauth://totp/" + label + "?" + q.Encode()
}

func hotpCode(secret string, counter uint64, digits int) (string, error) {
	key, err := totpEncoding.DecodeString(strings.ToUpper(strings.ReplaceAll(strings.TrimSpace(secret), " ", "")))
	if err != nil {
		return "", fmt.Errorf("decode totp secret: %w", err)
	}
	var counterBytes [8]byte
	binary.BigEndian.PutUint64(counterBytes[:], counter)
	mac := hmac.New(sha1.New, key)
	if _, err := mac.Write(counterBytes[:]); err != nil {
		return "", err
	}
	sum := mac.Sum(nil)
	offset := sum[len(sum)-1] & 0x0f
	value := (uint32(sum[offset])&0x7f)<<24 |
		(uint32(sum[offset+1])&0xff)<<16 |
		(uint32(sum[offset+2])&0xff)<<8 |
		(uint32(sum[offset+3]) & 0xff)
	mod := uint32(1)
	for i := 0; i < digits; i++ {
		mod *= 10
	}
	return fmt.Sprintf(fmt.Sprintf("%%0%dd", digits), value%mod), nil
}

// TotpCodeAt computes the code for time t (exposed for tests and enrollment).
func TotpCodeAt(secret string, period time.Duration, digits int, t time.Time) (string, error) {
	if period <= 0 {
		period = 30 * time.Second
	}
	if digits <= 0 {
		digits = 6
	}
	counter := uint64(t.Unix()) / uint64(period/time.Second)
	return hotpCode(secret, counter, digits)
}

// VerifyTotp reports whether code matches the secret at t, allowing one
// adjacent period of clock skew in either direction. Comparison is
// constant-time per candidate.
func VerifyTotp(secret, code string, period time.Duration, digits int, t time.Time) bool {
	cleaned := strings.NewReplacer(" ", "", "-", "").Replace(strings.TrimSpace(code))
	if period <= 0 {
		period = 30 * time.Second
	}
	if digits <= 0 {
		digits = 6
	}
	if cleaned == "" || len(cleaned) != digits {
		return false
	}
	step := uint64(period / time.Second)
	counter := uint64(t.Unix()) / step
	for _, delta := range []int64{0, -1, 1} {
		c := int64(counter) + delta
		if c < 0 {
			continue
		}
		expected, err := hotpCode(secret, uint64(c), digits)
		if err != nil {
			return false
		}
		if hmac.Equal([]byte(expected), []byte(cleaned)) {
			return true
		}
	}
	return false
}
