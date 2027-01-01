// Package conf loads auth service configuration from YAML and environment.
package conf

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
)

// Duration accepts YAML strings like "15s".
type Duration struct {
	time.Duration
}

// UnmarshalYAML parses a duration string.
func (d *Duration) UnmarshalYAML(value *yaml.Node) error {
	var raw string
	if err := value.Decode(&raw); err != nil {
		return err
	}
	parsed, err := time.ParseDuration(raw)
	if err != nil {
		return fmt.Errorf("invalid duration %q: %w", raw, err)
	}
	d.Duration = parsed
	return nil
}

// Config is the root auth service configuration.
type Config struct {
	Server        ServerConfig        `yaml:"server"`
	Hydra         HydraConfig         `yaml:"hydra"`
	Database      DatabaseConfig      `yaml:"database"`
	PasswordReset PasswordResetConfig `yaml:"password_reset"`
	Plunk         PlunkConfig         `yaml:"plunk"`
	Security      SecurityConfig      `yaml:"security"`
	Invitations   InvitationConfig    `yaml:"invitations"`
	Internal      InternalConfig      `yaml:"internal"`
	LegacyJWT     LegacyJWTConfig     `yaml:"legacy_jwt"`
}

// SecurityConfig controls login throttling, lockout, sessions, and cache.
type SecurityConfig struct {
	LoginMaxAttempts      int      `yaml:"login_max_attempts"`
	LoginLockMinutes      int      `yaml:"login_lock_minutes"`
	IPMaxAttempts         int      `yaml:"ip_max_attempts"`
	IPWindowSeconds       int      `yaml:"ip_window_seconds"`
	SessionTTL            Duration `yaml:"session_ttl"`
	IntrospectionCacheTTL Duration `yaml:"introspection_cache_ttl"`
	ActivationTTL         Duration `yaml:"activation_ttl"`
}

// InvitationConfig controls invitation link URL and lifetime.
type InvitationConfig struct {
	URL string   `yaml:"url"`
	TTL Duration `yaml:"ttl"`
}

// InternalConfig protects internal sync endpoints.
type InternalConfig struct {
	Secret string `yaml:"secret"`
}

// LegacyJWTConfig enables dual-mode verification of legacy HS256 access tokens.
type LegacyJWTConfig struct {
	Secret string `yaml:"secret"`
	Issuer string `yaml:"issuer"`
}

// PasswordResetConfig controls forgot/reset password token policy and link URL.
type PasswordResetConfig struct {
	URL               string   `yaml:"url"`
	TokenTTL          Duration `yaml:"token_ttl"`
	Cooldown          Duration `yaml:"cooldown"`
	MinPasswordLength int      `yaml:"min_password_length"`
}

// PlunkConfig controls transactional email delivery through self-hosted Plunk.
type PlunkConfig struct {
	BaseURL    string   `yaml:"base_url"`
	APIKey     string   `yaml:"api_key"`
	TemplateID string   `yaml:"template_id"`
	FromEmail  string   `yaml:"from_email"`
	FromName   string   `yaml:"from_name"`
	Timeout    Duration `yaml:"timeout"`
}

// ServerConfig controls the Kratos HTTP transport.
type ServerConfig struct {
	HTTPAddr string   `yaml:"http_addr"`
	Timeout  Duration `yaml:"timeout"`
}

// HydraConfig controls the Ory Hydra OAuth2/OIDC integration.
type HydraConfig struct {
	PublicURL    string   `yaml:"public_url"`
	InternalURL  string   `yaml:"internal_url"`
	AdminURL     string   `yaml:"admin_url"`
	Issuer       string   `yaml:"issuer"`
	ClientID     string   `yaml:"client_id"`
	ClientSecret string   `yaml:"client_secret"`
	RedirectURI  string   `yaml:"redirect_uri"`
	Audience     string   `yaml:"audience"`
	Scopes       []string `yaml:"scopes"`
	Timeout      Duration `yaml:"timeout"`
}

// DatabaseConfig controls the auth service's own identity database.
type DatabaseConfig struct {
	UserStore string `yaml:"user_store"` // postgres | memory (memory is dev/test only)
	URL       string `yaml:"url"`
}

// Load reads YAML from path and applies environment overrides. Defaults match
// local development compose wiring. Secrets are expected to be injected by
// DopBase (or explicit environment in development).
func Load(path string) (*Config, error) {
	cfg := Default()
	if path != "" {
		raw, err := os.ReadFile(path)
		if err != nil {
			return nil, fmt.Errorf("read config %s: %w", path, err)
		}
		if err := yaml.Unmarshal(raw, cfg); err != nil {
			return nil, fmt.Errorf("parse config %s: %w", path, err)
		}
	}
	applyEnv(cfg)
	if err := cfg.Validate(); err != nil {
		return nil, err
	}
	return cfg, nil
}

// Default returns built-in development defaults before YAML/env overrides.
func Default() *Config {
	return &Config{
		Server: ServerConfig{
			HTTPAddr: ":8102",
			Timeout:  Duration{15 * time.Second},
		},
		Hydra: HydraConfig{
			PublicURL:    "http://localhost:4444",
			InternalURL:  "http://localhost:4444",
			AdminURL:     "http://127.0.0.1:4445",
			Issuer:       "http://localhost:4444/",
			ClientID:     "edulink-auth",
			ClientSecret: "dev-only-hydra-auth-secret",
			RedirectURI:  "http://localhost:8102/api/v1/auth/callback",
			Audience:     "https://api.edulink.id",
			Scopes:       []string{"openid", "offline_access"},
			Timeout:      Duration{5 * time.Second},
		},
		Database: DatabaseConfig{
			UserStore: "memory",
			URL:       "",
		},
		PasswordReset: PasswordResetConfig{
			URL:               "http://localhost:4321/auth/reset-password",
			TokenTTL:          Duration{30 * time.Minute},
			Cooldown:          Duration{60 * time.Second},
			MinPasswordLength: 8,
		},
		Plunk: PlunkConfig{
			BaseURL:    "http://localhost:8092",
			APIKey:     "sk_plunk_EduLinkLocalDevKey20270000000000000000000001lkINx",
			TemplateID: "11111111-1111-4111-8111-111111111111",
			FromEmail:  "noreply@edulink.local",
			FromName:   "EduLink",
			Timeout:    Duration{5 * time.Second},
		},
		Security: SecurityConfig{
			LoginMaxAttempts:      5,
			LoginLockMinutes:      15,
			IPMaxAttempts:         5,
			IPWindowSeconds:       900,
			SessionTTL:            Duration{30 * 24 * time.Hour},
			IntrospectionCacheTTL: Duration{30 * time.Second},
			ActivationTTL:         Duration{7 * 24 * time.Hour},
		},
		Invitations: InvitationConfig{
			URL: "http://localhost:4321/auth/invite",
			TTL: Duration{7 * 24 * time.Hour},
		},
		Internal: InternalConfig{
			Secret: "dev-only-auth-internal-secret-change-me",
		},
		LegacyJWT: LegacyJWTConfig{
			Secret: "",
			Issuer: "edulink",
		},
	}
}

func applyEnv(cfg *Config) {
	if v := os.Getenv("AUTH_HTTP_ADDR"); v != "" {
		cfg.Server.HTTPAddr = v
	}
	if v := os.Getenv("AUTH_HTTP_TIMEOUT"); v != "" {
		if d, err := time.ParseDuration(v); err == nil {
			cfg.Server.Timeout = Duration{d}
		}
	}
	if v := os.Getenv("AUTH_HYDRA_PUBLIC_URL"); v != "" {
		cfg.Hydra.PublicURL = v
	}
	if v := os.Getenv("AUTH_HYDRA_INTERNAL_URL"); v != "" {
		cfg.Hydra.InternalURL = v
	}
	if v := os.Getenv("AUTH_HYDRA_ADMIN_URL"); v != "" {
		cfg.Hydra.AdminURL = v
	}
	if v := os.Getenv("AUTH_HYDRA_ISSUER"); v != "" {
		cfg.Hydra.Issuer = v
	}
	if v := os.Getenv("AUTH_HYDRA_CLIENT_ID"); v != "" {
		cfg.Hydra.ClientID = v
	}
	if v := os.Getenv("AUTH_HYDRA_CLIENT_SECRET"); v != "" {
		cfg.Hydra.ClientSecret = v
	}
	if v := os.Getenv("AUTH_HYDRA_REDIRECT_URI"); v != "" {
		cfg.Hydra.RedirectURI = v
	}
	if v := os.Getenv("AUTH_HYDRA_AUDIENCE"); v != "" {
		cfg.Hydra.Audience = v
	}
	if v := os.Getenv("AUTH_HYDRA_SCOPES"); v != "" {
		cfg.Hydra.Scopes = splitCSV(v)
	}
	if v := os.Getenv("AUTH_HYDRA_TIMEOUT"); v != "" {
		if d, err := time.ParseDuration(v); err == nil {
			cfg.Hydra.Timeout = Duration{d}
		}
	}
	if v := os.Getenv("AUTH_USER_STORE"); v != "" {
		cfg.Database.UserStore = strings.ToLower(strings.TrimSpace(v))
	}
	if v := os.Getenv("AUTH_DATABASE_URL"); v != "" {
		cfg.Database.URL = v
	}
	if v := os.Getenv("AUTH_PASSWORD_RESET_URL"); v != "" {
		cfg.PasswordReset.URL = v
	}
	if v := os.Getenv("AUTH_PASSWORD_RESET_TTL"); v != "" {
		if d, err := time.ParseDuration(v); err == nil {
			cfg.PasswordReset.TokenTTL = Duration{d}
		}
	}
	if v := os.Getenv("AUTH_PASSWORD_RESET_COOLDOWN"); v != "" {
		if d, err := time.ParseDuration(v); err == nil {
			cfg.PasswordReset.Cooldown = Duration{d}
		}
	}
	if v := os.Getenv("AUTH_PASSWORD_MIN_LENGTH"); v != "" {
		if n, err := strconv.Atoi(strings.TrimSpace(v)); err == nil {
			cfg.PasswordReset.MinPasswordLength = n
		}
	}
	if v := os.Getenv("AUTH_PLUNK_URL"); v != "" {
		cfg.Plunk.BaseURL = v
	}
	if v := os.Getenv("AUTH_PLUNK_API_KEY"); v != "" {
		cfg.Plunk.APIKey = v
	}
	if v := os.Getenv("AUTH_PLUNK_TEMPLATE_ID"); v != "" {
		cfg.Plunk.TemplateID = v
	}
	if v := os.Getenv("AUTH_PLUNK_FROM_EMAIL"); v != "" {
		cfg.Plunk.FromEmail = v
	}
	if v := os.Getenv("AUTH_PLUNK_FROM_NAME"); v != "" {
		cfg.Plunk.FromName = v
	}
	if v := os.Getenv("AUTH_PLUNK_TIMEOUT"); v != "" {
		if d, err := time.ParseDuration(v); err == nil {
			cfg.Plunk.Timeout = Duration{d}
		}
	}
	if v := os.Getenv("AUTH_LOGIN_MAX_ATTEMPTS"); v != "" {
		if n, err := strconv.Atoi(strings.TrimSpace(v)); err == nil {
			cfg.Security.LoginMaxAttempts = n
		}
	}
	if v := os.Getenv("AUTH_LOGIN_LOCK_MINUTES"); v != "" {
		if n, err := strconv.Atoi(strings.TrimSpace(v)); err == nil {
			cfg.Security.LoginLockMinutes = n
		}
	}
	if v := os.Getenv("AUTH_IP_MAX_ATTEMPTS"); v != "" {
		if n, err := strconv.Atoi(strings.TrimSpace(v)); err == nil {
			cfg.Security.IPMaxAttempts = n
		}
	}
	if v := os.Getenv("AUTH_IP_WINDOW_SECONDS"); v != "" {
		if n, err := strconv.Atoi(strings.TrimSpace(v)); err == nil {
			cfg.Security.IPWindowSeconds = n
		}
	}
	if v := os.Getenv("AUTH_SESSION_TTL"); v != "" {
		if d, err := time.ParseDuration(v); err == nil {
			cfg.Security.SessionTTL = Duration{d}
		}
	}
	if v := os.Getenv("AUTH_INTROSPECTION_CACHE_TTL"); v != "" {
		if d, err := time.ParseDuration(v); err == nil {
			cfg.Security.IntrospectionCacheTTL = Duration{d}
		}
	}
	if v := os.Getenv("AUTH_ACTIVATION_TTL"); v != "" {
		if d, err := time.ParseDuration(v); err == nil {
			cfg.Security.ActivationTTL = Duration{d}
		}
	}
	if v := os.Getenv("AUTH_INVITATION_URL"); v != "" {
		cfg.Invitations.URL = v
	}
	if v := os.Getenv("AUTH_INVITATION_TTL"); v != "" {
		if d, err := time.ParseDuration(v); err == nil {
			cfg.Invitations.TTL = Duration{d}
		}
	}
	if v := os.Getenv("AUTH_INTERNAL_SECRET"); v != "" {
		cfg.Internal.Secret = v
	}
	if v := os.Getenv("AUTH_LEGACY_JWT_SECRET"); v != "" {
		cfg.LegacyJWT.Secret = v
	}
	if v := os.Getenv("AUTH_LEGACY_JWT_ISSUER"); v != "" {
		cfg.LegacyJWT.Issuer = v
	}
}

func splitCSV(v string) []string {
	parts := strings.Split(v, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if s := strings.TrimSpace(p); s != "" {
			out = append(out, s)
		}
	}
	return out
}

// Validate checks required fields before wiring the app.
func (c *Config) Validate() error {
	if strings.TrimSpace(c.Server.HTTPAddr) == "" {
		return fmt.Errorf("server.http_addr is required")
	}
	if c.Server.Timeout.Duration <= 0 || c.Hydra.Timeout.Duration <= 0 {
		return fmt.Errorf("timeouts must be positive")
	}
	if strings.TrimSpace(c.Hydra.PublicURL) == "" || strings.TrimSpace(c.Hydra.InternalURL) == "" || strings.TrimSpace(c.Hydra.AdminURL) == "" {
		return fmt.Errorf("hydra public/internal/admin URLs are required")
	}
	if strings.TrimSpace(c.Hydra.ClientID) == "" {
		return fmt.Errorf("hydra.client_id is required")
	}
	if strings.TrimSpace(c.Hydra.RedirectURI) == "" {
		return fmt.Errorf("hydra.redirect_uri is required")
	}
	if strings.TrimSpace(c.Hydra.Audience) == "" {
		return fmt.Errorf("hydra.audience is required")
	}
	if len(c.Hydra.Scopes) == 0 {
		return fmt.Errorf("hydra.scopes must not be empty")
	}
	switch c.Database.UserStore {
	case "memory", "postgres":
	default:
		return fmt.Errorf("database.user_store must be memory or postgres")
	}
	if c.Database.UserStore == "postgres" && strings.TrimSpace(c.Database.URL) == "" {
		return fmt.Errorf("database.url is required when user_store=postgres")
	}
	if strings.TrimSpace(c.PasswordReset.URL) == "" {
		return fmt.Errorf("password_reset.url is required")
	}
	if c.PasswordReset.TokenTTL.Duration <= 0 || c.PasswordReset.Cooldown.Duration <= 0 {
		return fmt.Errorf("password_reset token_ttl and cooldown must be positive")
	}
	if c.PasswordReset.MinPasswordLength <= 0 {
		return fmt.Errorf("password_reset.min_password_length must be positive")
	}
	if strings.TrimSpace(c.Plunk.BaseURL) == "" || strings.TrimSpace(c.Plunk.APIKey) == "" || strings.TrimSpace(c.Plunk.TemplateID) == "" || strings.TrimSpace(c.Plunk.FromEmail) == "" {
		return fmt.Errorf("plunk base_url, api_key, template_id, and from_email are required")
	}
	if c.Plunk.Timeout.Duration <= 0 {
		return fmt.Errorf("plunk.timeout must be positive")
	}
	if c.Security.LoginMaxAttempts <= 0 || c.Security.LoginLockMinutes <= 0 {
		return fmt.Errorf("security.login_max_attempts and login_lock_minutes must be positive")
	}
	if c.Security.IPMaxAttempts <= 0 || c.Security.IPWindowSeconds <= 0 {
		return fmt.Errorf("security.ip_max_attempts and ip_window_seconds must be positive")
	}
	if c.Security.SessionTTL.Duration <= 0 || c.Security.IntrospectionCacheTTL.Duration <= 0 || c.Security.ActivationTTL.Duration <= 0 {
		return fmt.Errorf("security durations must be positive")
	}
	if strings.TrimSpace(c.Invitations.URL) == "" || c.Invitations.TTL.Duration <= 0 {
		return fmt.Errorf("invitations.url and invitations.ttl are required")
	}
	if strings.TrimSpace(c.Internal.Secret) == "" {
		return fmt.Errorf("internal.secret is required")
	}
	if strings.TrimSpace(c.LegacyJWT.Issuer) == "" {
		return fmt.Errorf("legacy_jwt.issuer is required")
	}
	return nil
}
