package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/edulink/auth/internal/conf"
)

func main() {
	configPath := os.Getenv("AUTH_CONFIG_PATH")
	if configPath == "" {
		configPath = "configs/config.yaml"
	}
	cfg, err := conf.Load(configPath)
	if err != nil {
		fatalf("load config: %v", err)
	}
	client := &http.Client{Timeout: 10 * time.Second}
	adminURL := strings.TrimRight(cfg.Hydra.AdminURL, "/")

	payload := map[string]any{
		"client_id":                  cfg.Hydra.ClientID,
		"client_name":                "EduLink Auth Service",
		"grant_types":                []string{"authorization_code", "refresh_token"},
		"response_types":             []string{"code"},
		"redirect_uris":              []string{cfg.Hydra.RedirectURI, "http://localhost:4321/api/auth/callback"},
		"post_logout_redirect_uris":  postLogoutURIs(),
		"scope":                      strings.Join(cfg.Hydra.Scopes, " "),
		"audience":                   []string{cfg.Hydra.Audience},
		"token_endpoint_auth_method": "client_secret_basic",
		"skip_consent":               true,
		"skip_logout_consent":        true,
	}
	if cfg.Hydra.ClientSecret != "" {
		payload["client_secret"] = cfg.Hydra.ClientSecret
	} else {
		payload["token_endpoint_auth_method"] = "none"
	}

	exists, err := clientExists(client, adminURL, cfg.Hydra.ClientID)
	if err != nil {
		fatalf("list hydra clients: %v", err)
	}
	method := http.MethodPost
	endpoint := adminURL + "/admin/clients"
	action := "created"
	if exists {
		method = http.MethodPut
		endpoint = adminURL + "/admin/clients/" + url.PathEscape(cfg.Hydra.ClientID)
		action = "updated"
	}
	raw, _ := json.Marshal(payload)
	req, err := http.NewRequest(method, endpoint, bytes.NewReader(raw))
	if err != nil {
		fatalf("build request: %v", err)
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := client.Do(req)
	if err != nil {
		fatalf("register hydra client: %v", err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 8192))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		fatalf("register hydra client HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}
	fmt.Printf("%s Hydra client %s (auth method=%s)\n", action, cfg.Hydra.ClientID, payload["token_endpoint_auth_method"])
}

func postLogoutURIs() []string {
	raw := strings.TrimSpace(os.Getenv("AUTH_HYDRA_POST_LOGOUT_URIS"))
	if raw == "" {
		return []string{"http://localhost:4321/auth/login"}
	}
	parts := strings.Split(raw, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if v := strings.TrimSpace(p); v != "" {
			out = append(out, v)
		}
	}
	return out
}

func clientExists(client *http.Client, adminURL, clientID string) (bool, error) {
	resp, err := client.Get(adminURL + "/admin/clients?limit=1000")
	if err != nil {
		return false, err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		return false, fmt.Errorf("HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}
	var clients []struct {
		ClientID string `json:"client_id"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&clients); err != nil {
		return false, err
	}
	for _, c := range clients {
		if c.ClientID == clientID {
			return true, nil
		}
	}
	return false, nil
}

func fatalf(format string, args ...any) {
	fmt.Fprintf(os.Stderr, format+"\n", args...)
	os.Exit(1)
}
