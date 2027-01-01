package authctx

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/edulink/academic/internal/shared/apperr"
	"github.com/edulink/academic/internal/shared/validate"
)

type introspectionCacheEntry struct {
	expires  time.Time
	identity Identity
}

func looksLikeHS256(token string) bool {
	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		return false
	}
	raw, err := base64.RawURLEncoding.DecodeString(parts[0])
	if err != nil {
		return false
	}
	var header struct {
		Alg string `json:"alg"`
	}
	return json.Unmarshal(raw, &header) == nil && header.Alg == "HS256"
}

func (v *Verifier) verifyIntrospection(token string) (Identity, error) {
	invalid := apperr.Unauthorized("token autentikasi tidak valid atau kedaluwarsa")
	now := v.now().UTC()
	sum := sha256.Sum256([]byte(token))
	cacheKey := base64.RawURLEncoding.EncodeToString(sum[:])
	v.cacheMu.Lock()
	if entry, ok := v.cache[cacheKey]; ok && entry.expires.After(now) {
		v.cacheMu.Unlock()
		return entry.identity, nil
	}
	v.cacheMu.Unlock()

	form := url.Values{}
	form.Set("token", token)
	req, err := http.NewRequestWithContext(context.Background(), http.MethodPost, v.introURL, strings.NewReader(form.Encode()))
	if err != nil {
		return Identity{}, invalid
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Accept", "application/json")
	if v.introClientID != "" {
		req.SetBasicAuth(v.introClientID, v.introClientSecret)
	}
	resp, err := v.httpClient.Do(req)
	if err != nil {
		return Identity{}, apperr.New(http.StatusServiceUnavailable, "AUTH_UNAVAILABLE", "layanan autentikasi tidak tersedia")
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return Identity{}, apperr.New(http.StatusServiceUnavailable, "AUTH_UNAVAILABLE", "layanan autentikasi tidak tersedia")
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return Identity{}, invalid
	}
	decoder := json.NewDecoder(strings.NewReader(string(raw)))
	decoder.UseNumber()
	var data map[string]any
	if err := decoder.Decode(&data); err != nil {
		return Identity{}, invalid
	}
	if active, _ := data["active"].(bool); !active {
		return Identity{}, invalid
	}
	expAt, hasExp := claimTimestamp(data["exp"])
	if hasExp && !expAt.After(now) {
		return Identity{}, invalid
	}
	sub := claimString(data, "sub")
	if sub == "" {
		sub = claimString(data, "user_id")
	}
	if !validate.IsUUID(sub) {
		return Identity{}, invalid
	}
	roles := claimList(data, "roles", "role")
	role := strings.ToLower(claimString(data, "role"))
	if role == "" && len(roles) > 0 {
		role = roles[0]
	}
	if role != "" && !contains(roles, role) {
		roles = append(roles, role)
	}
	org := claimString(data, "org_id")
	if org == "" {
		org = claimString(data, "org")
	}
	if org == "" {
		org = claimString(data, "organization_id")
	}
	identity := Identity{
		UserID:         sub,
		Email:          claimString(data, "email"),
		Name:           claimString(data, "name"),
		OrganizationID: org,
		Tenant:         claimString(data, "tenant"),
		Role:           role,
		Roles:          roles,
		Schools:        claimList(data, "schools", "accessible_schools", "school_ids"),
		Classes:        claimList(data, "classes", "class_ids", "taught_classes", "homeroom_classes"),
		RawToken:       token,
	}
	ttl := 30 * time.Second
	if hasExp {
		remaining := expAt.Sub(now)
		if remaining < ttl {
			ttl = remaining
		}
	}
	if ttl > 0 {
		v.cacheMu.Lock()
		v.cache[cacheKey] = introspectionCacheEntry{expires: now.Add(ttl), identity: identity}
		v.cacheMu.Unlock()
	}
	return identity, nil
}
