package authctx

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/edulink/messaging/internal/shared/apperr"
)

type contextKey struct{}

type Identity struct {
	UserID         string
	Email          string
	Name           string
	OrganizationID string
	Role           string
	Roles          []string
	Schools        []string
	Classes        []string
	RawToken       string
}

func WithIdentity(ctx context.Context, identity Identity) context.Context {
	return context.WithValue(ctx, contextKey{}, identity)
}

func FromContext(ctx context.Context) (Identity, bool) {
	id, ok := ctx.Value(contextKey{}).(Identity)
	return id, ok
}

type Config struct {
	Secret                    string
	Issuer                    string
	Audience                  string
	Leeway                    time.Duration
	IntrospectionURL          string
	IntrospectionClientID     string
	IntrospectionClientSecret string
	IntrospectionTimeout      time.Duration
}

type Verifier struct {
	secret            []byte
	issuer            string
	audience          string
	leeway            time.Duration
	now               func() time.Time
	introURL          string
	introClientID     string
	introClientSecret string
	httpClient        *http.Client
	cacheMu           sync.Mutex
	cache             map[string]introspectionCacheEntry
}

func NewVerifier(cfg Config) (*Verifier, error) {
	if strings.TrimSpace(cfg.Secret) == "" {
		return nil, errors.New("auth.jwt_secret is required")
	}
	leeway := cfg.Leeway
	if leeway < 0 {
		leeway = 0
	}
	introURL := strings.TrimSpace(cfg.IntrospectionURL)
	if introURL != "" && !(strings.HasPrefix(introURL, "http://") || strings.HasPrefix(introURL, "https://")) {
		return nil, errors.New("auth.introspection_url must start with http:// or https://")
	}
	timeout := cfg.IntrospectionTimeout
	if timeout <= 0 {
		timeout = 3 * time.Second
	}
	return &Verifier{
		secret:            []byte(cfg.Secret),
		issuer:            strings.TrimSpace(cfg.Issuer),
		audience:          strings.TrimSpace(cfg.Audience),
		leeway:            leeway,
		now:               time.Now,
		introURL:          introURL,
		introClientID:     strings.TrimSpace(cfg.IntrospectionClientID),
		introClientSecret: strings.TrimSpace(cfg.IntrospectionClientSecret),
		httpClient:        &http.Client{Timeout: timeout},
		cache:             map[string]introspectionCacheEntry{},
	}, nil
}

func (v *Verifier) WithClock(now func() time.Time) *Verifier {
	if now != nil {
		v.now = now
	}
	return v
}

func ParseBearer(header string) (string, error) {
	header = strings.TrimSpace(header)
	if header == "" {
		return "", apperr.Unauthorized("")
	}
	parts := strings.Fields(header)
	if len(parts) != 2 || !strings.EqualFold(parts[0], "Bearer") || parts[1] == "" {
		return "", apperr.Unauthorized("format Authorization harus Bearer <token>")
	}
	return parts[1], nil
}

func (v *Verifier) Verify(token string) (Identity, error) {
	if v.introURL != "" && !looksLikeHS256(token) {
		return v.verifyIntrospection(token)
	}
	invalid := apperr.Unauthorized("token autentikasi tidak valid atau kedaluwarsa")
	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		return Identity{}, invalid
	}
	headerBytes, err := base64.RawURLEncoding.DecodeString(parts[0])
	if err != nil {
		return Identity{}, invalid
	}
	var header struct {
		Alg string `json:"alg"`
	}
	if err := json.Unmarshal(headerBytes, &header); err != nil || header.Alg != "HS256" {
		return Identity{}, invalid
	}
	mac := hmac.New(sha256.New, v.secret)
	_, _ = mac.Write([]byte(parts[0] + "." + parts[1]))
	signature, err := base64.RawURLEncoding.DecodeString(parts[2])
	if err != nil || !hmac.Equal(signature, mac.Sum(nil)) {
		return Identity{}, invalid
	}
	claimsBytes, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return Identity{}, invalid
	}
	decoder := json.NewDecoder(strings.NewReader(string(claimsBytes)))
	decoder.UseNumber()
	var claims map[string]any
	if err := decoder.Decode(&claims); err != nil {
		return Identity{}, invalid
	}
	if !v.validTimes(claims, v.now().UTC()) {
		return Identity{}, invalid
	}
	if v.issuer != "" && claimString(claims, "iss") != v.issuer {
		return Identity{}, invalid
	}
	if v.audience != "" && !claimContainsAudience(claims["aud"], v.audience) {
		return Identity{}, invalid
	}
	if typ := claimString(claims, "typ"); typ != "" && typ != "access" {
		return Identity{}, invalid
	}
	sub := claimString(claims, "sub")
	if !IsUUID(sub) {
		return Identity{}, invalid
	}
	roles := claimList(claims, "roles", "role")
	role := strings.ToLower(claimString(claims, "role"))
	if role == "" && len(roles) > 0 {
		role = roles[0]
	}
	if role != "" && !contains(roles, role) {
		roles = append(roles, role)
	}
	org := claimString(claims, "org")
	if org == "" {
		org = claimString(claims, "org_id")
	}
	if org == "" {
		org = claimString(claims, "organization_id")
	}
	if org != "" && !IsUUID(org) {
		return Identity{}, invalid
	}
	if org == "" {
		org = claimString(claims, "default_org_id")
	}
	schools := claimList(claims, "schools", "accessible_schools", "school_ids")
	classes := claimList(claims, "classes", "class_ids", "taught_classes", "homeroom_classes")
	return Identity{
		UserID:         sub,
		Email:          claimString(claims, "email"),
		Name:           claimString(claims, "name"),
		OrganizationID: org,
		Role:           role,
		Roles:          roles,
		Schools:        schools,
		Classes:        classes,
		RawToken:       token,
	}, nil
}

func (v *Verifier) validTimes(claims map[string]any, now time.Time) bool {
	exp, ok := claimTimestamp(claims["exp"])
	if !ok || now.After(exp.Add(v.leeway)) {
		return false
	}
	if nbfRaw, exists := claims["nbf"]; exists {
		nbf, ok := claimTimestamp(nbfRaw)
		if !ok || now.Add(v.leeway).Before(nbf) {
			return false
		}
	}
	return true
}

func IsUUID(s string) bool {
	if len(s) != 36 {
		return false
	}
	if s[8] != '-' || s[13] != '-' || s[18] != '-' || s[23] != '-' {
		return false
	}
	for i, r := range s {
		if i == 8 || i == 13 || i == 18 || i == 23 {
			continue
		}
		if !((r >= '0' && r <= '9') || (r >= 'a' && r <= 'f') || (r >= 'A' && r <= 'F')) {
			return false
		}
	}
	return true
}

func claimString(claims map[string]any, key string) string {
	v, ok := claims[key].(string)
	if !ok {
		return ""
	}
	return strings.TrimSpace(v)
}

func claimList(claims map[string]any, keys ...string) []string {
	var out []string
	seen := map[string]bool{}
	add := func(raw string) {
		s := strings.ToLower(strings.TrimSpace(raw))
		if s != "" && !seen[s] {
			seen[s] = true
			out = append(out, s)
		}
	}
	for _, key := range keys {
		switch v := claims[key].(type) {
		case []any:
			for _, item := range v {
				if s, ok := item.(string); ok {
					add(s)
				}
			}
		case string:
			for _, part := range strings.Split(v, ",") {
				add(part)
			}
		}
	}
	return out
}

func claimTimestamp(raw any) (time.Time, bool) {
	switch v := raw.(type) {
	case json.Number:
		n, err := v.Int64()
		if err != nil {
			f, ferr := v.Float64()
			if ferr != nil {
				return time.Time{}, false
			}
			return time.Unix(int64(f), 0).UTC(), true
		}
		return time.Unix(n, 0).UTC(), true
	case float64:
		return time.Unix(int64(v), 0).UTC(), true
	case string:
		n, err := strconv.ParseInt(v, 10, 64)
		if err != nil {
			return time.Time{}, false
		}
		return time.Unix(n, 0).UTC(), true
	default:
		return time.Time{}, false
	}
}

func claimContainsAudience(raw any, expected string) bool {
	switch v := raw.(type) {
	case string:
		return v == expected
	case []any:
		for _, item := range v {
			if s, ok := item.(string); ok && s == expected {
				return true
			}
		}
	}
	return false
}

func contains(list []string, value string) bool {
	for _, item := range list {
		if item == value {
			return true
		}
	}
	return false
}

func (i Identity) HasRole(role string) bool {
	role = strings.ToLower(role)
	if strings.ToLower(i.Role) == role {
		return true
	}
	return contains(i.Roles, role)
}

func (i Identity) HasAnyRole(roles ...string) bool {
	for _, r := range roles {
		if i.HasRole(r) {
			return true
		}
	}
	return false
}

func (i Identity) HasOrgRole() bool {
	return i.HasAnyRole("owner", "admin", "treasurer")
}

func (i Identity) CanAccessSchool(schoolID string) bool {
	if schoolID == "" {
		return true
	}
	if len(i.Schools) == 0 {
		return i.HasOrgRole()
	}
	return contains(i.Schools, strings.ToLower(schoolID))
}

func (i Identity) HasClass(classID string) bool {
	return contains(i.Classes, strings.ToLower(classID))
}
