// Package testutil provides JWT signing helpers shared by platform tests.
package testutil

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"time"
)

// Secret is the JWT secret used across platform tests.
const Secret = "test-platform-jwt-secret"

// SignToken signs a compact HS256 JWT with the provided claims.
func SignToken(secret string, claims map[string]any) string {
	header := map[string]any{"alg": "HS256", "typ": "JWT"}
	headerJSON, _ := json.Marshal(header)
	payloadJSON, _ := json.Marshal(claims)
	unsigned := base64.RawURLEncoding.EncodeToString(headerJSON) + "." +
		base64.RawURLEncoding.EncodeToString(payloadJSON)
	mac := hmac.New(sha256.New, []byte(secret))
	_, _ = mac.Write([]byte(unsigned))
	return unsigned + "." + base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
}

// AccessToken returns a valid access token for the given user id.
func AccessToken(userID string) string {
	return AccessTokenWithClaims(userID, nil)
}

// AccessTokenWithClaims returns a valid access token merging extra claims.
func AccessTokenWithClaims(userID string, extra map[string]any) string {
	now := time.Now().UTC()
	claims := map[string]any{
		"sub":   userID,
		"iss":   "edulink",
		"typ":   "access",
		"email": "operator@edulink.id",
		"iat":   now.Add(-time.Minute).Unix(),
		"exp":   now.Add(time.Hour).Unix(),
		"roles": []string{"superadmin"},
	}
	for k, v := range extra {
		if v == nil {
			delete(claims, k)
			continue
		}
		claims[k] = v
	}
	return SignToken(Secret, claims)
}
