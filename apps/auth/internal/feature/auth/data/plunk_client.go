package data

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/edulink/auth/internal/conf"
	"github.com/edulink/auth/internal/feature/auth/biz"
)

// PlunkClient sends transactional email through self-hosted Plunk's POST /v1/send.
type PlunkClient struct {
	baseURL    string
	apiKey     string
	templateID string
	fromEmail  string
	fromName   string
	client     *http.Client
}

// NewPlunkClient builds a Plunk API client from auth config.
func NewPlunkClient(cfg conf.PlunkConfig) *PlunkClient {
	timeout := cfg.Timeout.Duration
	if timeout <= 0 {
		timeout = 5 * time.Second
	}
	return &PlunkClient{
		baseURL:    strings.TrimRight(cfg.BaseURL, "/"),
		apiKey:     cfg.APIKey,
		templateID: cfg.TemplateID,
		fromEmail:  cfg.FromEmail,
		fromName:   cfg.FromName,
		client:     &http.Client{Timeout: timeout},
	}
}

type plunkSendRequest struct {
	To       map[string]any `json:"to"`
	From     map[string]any `json:"from"`
	Template string         `json:"template"`
	Data     map[string]any `json:"data"`
}

type plunkTransient struct {
	Value      any  `json:"value"`
	Persistent bool `json:"persistent"`
}

func transient(value any) plunkTransient {
	return plunkTransient{Value: value, Persistent: false}
}

// SendPasswordReset delivers the reset email using the configured Plunk template.
// Reset URL/token values are passed as transient template data and are never
// included in returned error messages.
func (c *PlunkClient) SendPasswordReset(ctx context.Context, email biz.PasswordResetEmail) error {
	displayName := strings.TrimSpace(email.ToName)
	if displayName == "" {
		displayName = "Pengguna"
	}
	from := map[string]any{"email": c.fromEmail}
	if strings.TrimSpace(c.fromName) != "" {
		from["name"] = c.fromName
	}
	payload := plunkSendRequest{
		To:       map[string]any{"email": email.ToEmail},
		From:     from,
		Template: c.templateID,
		Data: map[string]any{
			"name":            transient(displayName),
			"reset_url":       transient(email.ResetURL),
			"expires_minutes": transient(email.ExpiresMinutes),
			"tenant":          transient(email.Tenant),
		},
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return fmt.Errorf("plunk encode request: %w", err)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+"/v1/send", bytes.NewReader(body))
	if err != nil {
		return fmt.Errorf("plunk build request: %w", err)
	}
	req.Header.Set("Authorization", "Bearer "+c.apiKey)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")

	resp, err := c.client.Do(req)
	if err != nil {
		return fmt.Errorf("plunk send request failed: %w", err)
	}
	defer resp.Body.Close()
	raw, readErr := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if readErr != nil {
		return fmt.Errorf("plunk read response: %w", readErr)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("plunk send failed with HTTP %d", resp.StatusCode)
	}
	var result struct {
		Success bool `json:"success"`
	}
	if err := json.Unmarshal(raw, &result); err != nil {
		return fmt.Errorf("plunk decode response: %w", err)
	}
	if !result.Success {
		return fmt.Errorf("plunk send was not accepted")
	}
	return nil
}

// SendInvitation delivers an invitation email using the configured Plunk
// template with transient invitation data.
func (c *PlunkClient) SendInvitation(ctx context.Context, email biz.InvitationEmail) error {
	displayName := strings.TrimSpace(email.ToName)
	if displayName == "" {
		displayName = "Pengguna"
	}
	from := map[string]any{"email": c.fromEmail}
	if strings.TrimSpace(c.fromName) != "" {
		from["name"] = c.fromName
	}
	payload := plunkSendRequest{
		To:       map[string]any{"email": email.ToEmail},
		From:     from,
		Template: c.templateID,
		Data: map[string]any{
			"name":            transient(displayName),
			"invitation_url":  transient(email.InvitationURL),
			"expires_minutes": transient(email.ExpiresMinutes),
			"tenant":          transient(email.Tenant),
			"role":            transient(email.Role),
		},
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return fmt.Errorf("plunk encode request: %w", err)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+"/v1/send", bytes.NewReader(body))
	if err != nil {
		return fmt.Errorf("plunk build request: %w", err)
	}
	req.Header.Set("Authorization", "Bearer "+c.apiKey)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	resp, err := c.client.Do(req)
	if err != nil {
		return fmt.Errorf("plunk send request failed: %w", err)
	}
	defer resp.Body.Close()
	raw, readErr := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if readErr != nil {
		return fmt.Errorf("plunk read response: %w", readErr)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("plunk send failed with HTTP %d", resp.StatusCode)
	}
	var result struct {
		Success bool `json:"success"`
	}
	if err := json.Unmarshal(raw, &result); err != nil {
		return fmt.Errorf("plunk decode response: %w", err)
	}
	if !result.Success {
		return fmt.Errorf("plunk send was not accepted")
	}
	return nil
}
