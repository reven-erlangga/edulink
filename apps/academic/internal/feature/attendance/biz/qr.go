package biz

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"
)

const qrTokenPrefix = "v1"

var qrBucketPattern = regexp.MustCompile(`^-?\d{1,12}$`)

// NewQRSecret generates a per-session QR signing secret (never exposed).
func NewQRSecret() (string, error) {
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(buf), nil
}

// BucketFor computes the time bucket for rotation seconds.
func BucketFor(now time.Time, rotationSeconds int) (int64, error) {
	if rotationSeconds <= 0 {
		return 0, errors.New("rotation_seconds harus > 0")
	}
	return now.UTC().Unix() / int64(rotationSeconds), nil
}

func qrSignature(sessionID, secret string, bucket int64) string {
	msg := fmt.Sprintf("%s|%s|%d", qrTokenPrefix, sessionID, bucket)
	mac := hmac.New(sha256.New, []byte(secret))
	_, _ = mac.Write([]byte(msg))
	sum := mac.Sum(nil)
	return base64.RawURLEncoding.EncodeToString(sum[:16])
}

// MakeQRToken produces v1|<sessionId>|<bucket>|<hmac>.
func MakeQRToken(sessionID, secret string, bucket int64) string {
	return fmt.Sprintf("%s|%s|%d|%s", qrTokenPrefix, sessionID, bucket, qrSignature(sessionID, secret, bucket))
}

// TokenExpiresAt returns when the token issued at now expires (UTC).
func TokenExpiresAt(now time.Time, rotationSeconds, graceBuckets int) time.Time {
	if rotationSeconds <= 0 {
		rotationSeconds = 20
	}
	bucket := now.UTC().Unix() / int64(rotationSeconds)
	if graceBuckets < 0 {
		graceBuckets = 0
	}
	expires := (bucket + int64(graceBuckets) + 1) * int64(rotationSeconds)
	return time.Unix(expires, 0).UTC()
}

// VerifyQRToken checks token format, HMAC signature, and bucket window.
func VerifyQRToken(token, sessionID, secret string, now time.Time, rotationSeconds, graceBuckets int) (bool, string) {
	if strings.TrimSpace(token) == "" || secret == "" || rotationSeconds <= 0 {
		return false, "QR_INVALID"
	}
	parts := strings.Split(strings.TrimSpace(token), "|")
	if len(parts) != 4 || parts[0] != qrTokenPrefix {
		return false, "QR_INVALID"
	}
	tokSession, bucketRaw, sig := parts[1], parts[2], parts[3]
	if !qrBucketPattern.MatchString(bucketRaw) {
		return false, "QR_INVALID"
	}
	bucket, err := strconv.ParseInt(bucketRaw, 10, 64)
	if err != nil || tokSession != sessionID {
		return false, "QR_INVALID"
	}
	expected := qrSignature(sessionID, secret, bucket)
	if !hmac.Equal([]byte(sig), []byte(expected)) {
		return false, "QR_INVALID"
	}
	current, err := BucketFor(now, rotationSeconds)
	if err != nil {
		return false, "QR_INVALID"
	}
	if graceBuckets < 0 {
		graceBuckets = 0
	}
	if bucket < current-int64(graceBuckets) || bucket > current+int64(graceBuckets) {
		return false, "QR_EXPIRED"
	}
	return true, "OK"
}
