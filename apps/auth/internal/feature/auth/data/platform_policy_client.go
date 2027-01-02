package data

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/edulink/auth/internal/feature/auth/biz"
)

// PlatformPolicyClient resolves organization auth policies from the platform
// config engine (GET /api/v1/internal/auth-policy) using the shared internal
// secret. It implements biz.AuthPolicyResolver.
type PlatformPolicyClient struct {
	baseURL string
	secret  string
	client  *http.Client
}

// NewPlatformPolicyClient builds a client for the platform service. An empty
// baseURL disables resolution (callers should not wire the resolver then).
func NewPlatformPolicyClient(baseURL, secret string, timeout time.Duration) *PlatformPolicyClient {
	if timeout <= 0 {
		timeout = 5 * time.Second
	}
	return &PlatformPolicyClient{
		baseURL: strings.TrimRight(strings.TrimSpace(baseURL), "/"),
		secret:  strings.TrimSpace(secret),
		client:  &http.Client{Timeout: timeout},
	}
}

// ResolveAuthPolicy fetches and validates the flat auth policy for orgID.
func (c *PlatformPolicyClient) ResolveAuthPolicy(ctx context.Context, organizationID string) (*biz.AuthPolicy, error) {
	if c == nil || c.baseURL == "" {
		return nil, fmt.Errorf("platform policy client not configured")
	}
	orgID := strings.TrimSpace(organizationID)
	if orgID == "" {
		return nil, fmt.Errorf("organization id is required")
	}
	endpoint := c.baseURL + "/api/v1/internal/auth-policy?org_id=" + url.QueryEscape(orgID)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, fmt.Errorf("build platform auth policy request: %w", err)
	}
	if c.secret != "" {
		req.Header.Set("X-Internal-Secret", c.secret)
	}
	resp, err := c.client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("request platform auth policy: %w", err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 64<<10))
	if err != nil {
		return nil, fmt.Errorf("read platform auth policy response: %w", err)
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("platform auth policy returned status %d", resp.StatusCode)
	}
	var policy biz.AuthPolicy
	if err := json.Unmarshal(body, &policy); err != nil {
		return nil, fmt.Errorf("decode platform auth policy response: %w", err)
	}
	if policy.OrganizationID != "" && !strings.EqualFold(policy.OrganizationID, orgID) {
		return nil, fmt.Errorf("platform auth policy organization mismatch")
	}
	if !biz.ValidAuthPolicy(&policy) {
		return nil, fmt.Errorf("platform auth policy response failed validation")
	}
	return &policy, nil
}
