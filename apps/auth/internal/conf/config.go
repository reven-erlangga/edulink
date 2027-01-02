// Package conf loads auth service configuration from YAML and environment.
package conf

import (
	"fmt"
	"net"
	"net/url"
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
	Environment    string               `yaml:"environment"`
	Server         ServerConfig         `yaml:"server"`
	Hydra          HydraConfig          `yaml:"hydra"`
	Database       DatabaseConfig       `yaml:"database"`
	PasswordReset  PasswordResetConfig  `yaml:"password_reset"`
	PasswordPolicy PasswordPolicyConfig `yaml:"password_policy"`
	Plunk          PlunkConfig          `yaml:"plunk"`
	Platform       PlatformConfig       `yaml:"platform"`
	Security       SecurityConfig       `yaml:"security"`
	Invitations    InvitationConfig     `yaml:"invitations"`
	Internal       InternalConfig       `yaml:"internal"`
	LegacyJWT      LegacyJWTConfig      `yaml:"legacy_jwt"`
	Audit          AuditConfig          `yaml:"audit"`
}

// AuditConfig controls the structured audit log sink consumed by Fluent Bit.
type AuditConfig struct {
	LogPath string `yaml:"log_path"`
}

// SecurityConfig controls login throttling, lockout, sessions, and cache.
type SecurityConfig struct {
	LoginMaxAttempts      int      `yaml:"login_max_attempts"`
	LoginLockMinutes      int      `yaml:"login_lock_minutes"`
	IPMaxAttempts         int      `yaml:"ip_max_attempts"`
	IPWindowSeconds       int      `yaml:"ip_window_seconds"`
	SessionTTL            Duration `yaml:"session_ttl"`
	IntrospectionCacheTTL Duration `yaml:"introspection_cache_ttl"`
	IntrospectionCacheMax int      `yaml:"introspection_cache_max_entries"`
	ActivationTTL         Duration `yaml:"activation_ttl"`
	// RefreshGrace is how long a just-rotated refresh token still resolves
	// to its replacement during Refresh. Negative disables the grace cache.
	RefreshGrace Duration `yaml:"refresh_grace"`
	// AllowedOrigins is the browser Origin/Referer allowlist for state-changing
	// auth API requests. Exact origins and wildcard hosts (https://*.edulink.id)
	// are supported; missing Origin/Referer is allowed for server-to-server calls.
	AllowedOrigins []string `yaml:"allowed_origins"`
	// MFA (TOTP two-step login) local fallback policy. The platform config
	// engine overrides these per organization when wired; see
	// docs/mfa.md. MFAEnabled is the deployment kill-switch default.
	MFAEnabled                  bool     `yaml:"mfa_enabled"`
	MFARequiredRoles            []string `yaml:"mfa_required_roles"`
	MFAPendingTTLMinutes        int      `yaml:"mfa_pending_ttl_minutes"`
	MFATotpPeriodSeconds        int      `yaml:"mfa_totp_period_seconds"`
	MFATotpDigits               int      `yaml:"mfa_totp_digits"`
	MFAMaxAttempts              int      `yaml:"mfa_max_attempts"`
	EmailVerificationTTLMinutes int      `yaml:"email_verification_ttl_minutes"`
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

// PasswordResetConfig controls forgot/reset password token policy, link URL
// build, and per-IP / per-account request throttling.
type PasswordResetConfig struct {
	URL                string   `yaml:"url"`
	URLTemplate        string   `yaml:"url_template"`
	TokenTTL           Duration `yaml:"token_ttl"`
	Cooldown           Duration `yaml:"cooldown"`
	MinPasswordLength  int      `yaml:"min_password_length"`
	IPMaxRequests      int      `yaml:"ip_max_requests"`
	AccountMaxRequests int      `yaml:"account_max_requests"`
	RateWindow         Duration `yaml:"rate_window"`
}

// PasswordPolicyConfig is the password strength policy consumed by reset,
// change-password, invitation and activation flows.
type PasswordPolicyConfig struct {
	MinLength        int  `yaml:"min_length"`
	MaxLength        int  `yaml:"max_length"`
	RequireUppercase bool `yaml:"require_uppercase"`
	RequireLowercase bool `yaml:"require_lowercase"`
	RequireDigit     bool `yaml:"require_digit"`
	RequireSymbol    bool `yaml:"require_symbol"`
}

// PlunkConfig controls transactional email delivery through self-hosted Plunk.
type PlunkConfig struct {
	BaseURL                 string   `yaml:"base_url"`
	APIKey                  string   `yaml:"api_key"`
	TemplateID              string   `yaml:"template_id"`
	PasswordResetTemplateID string   `yaml:"password_reset_template_id"`
	NotificationTemplateID  string   `yaml:"notification_template_id"`
	FromEmail               string   `yaml:"from_email"`
	FromName                string   `yaml:"from_name"`
	Timeout                 Duration `yaml:"timeout"`
}

// PlatformConfig controls optional resolution of organization auth policies
// from the platform config engine. An empty URL disables the resolver and
// keeps local configuration authoritative.
type PlatformConfig struct {
	URL            string   `yaml:"url"`
	InternalSecret string   `yaml:"internal_secret"`
	Timeout        Duration `yaml:"timeout"`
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
		Environment: "development",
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
			URL:                "http://localhost:4321/auth/forgot-password",
			URLTemplate:        "http://{tenant}.localhost:4321/auth/forgot-password",
			TokenTTL:           Duration{30 * time.Minute},
			Cooldown:           Duration{60 * time.Second},
			MinPasswordLength:  8,
			IPMaxRequests:      20,
			AccountMaxRequests: 5,
			RateWindow:         Duration{15 * time.Minute},
		},
		PasswordPolicy: PasswordPolicyConfig{
			MinLength:        0, // 0 = inherit password_reset.min_password_length in Validate
			MaxLength:        128,
			RequireUppercase: false,
			RequireLowercase: false,
			RequireDigit:     false,
			RequireSymbol:    false,
		},
		Plunk: PlunkConfig{
			BaseURL:                 "http://localhost:8092",
			APIKey:                  "sk_plunk_EduLinkLocalDevKey20270000000000000000000001lkINx",
			TemplateID:              "11111111-1111-4111-8111-111111111111",
			PasswordResetTemplateID: "11111111-1111-4111-8111-111111111111",
			NotificationTemplateID:  "11111111-1111-4111-8111-111111111111",
			FromEmail:               "noreply@edulink.local",
			FromName:                "EduLink",
			Timeout:                 Duration{5 * time.Second},
		},
		Platform: PlatformConfig{
			URL:            "",
			InternalSecret: "",
			Timeout:        Duration{5 * time.Second},
		},
		Security: SecurityConfig{
			LoginMaxAttempts:            5,
			LoginLockMinutes:            15,
			IPMaxAttempts:               5,
			IPWindowSeconds:             900,
			SessionTTL:                  Duration{30 * 24 * time.Hour},
			IntrospectionCacheTTL:       Duration{30 * time.Second},
			IntrospectionCacheMax:       2048,
			ActivationTTL:               Duration{7 * 24 * time.Hour},
			RefreshGrace:                Duration{10 * time.Second},
			MFAEnabled:                  true,
			MFAPendingTTLMinutes:        10,
			MFATotpPeriodSeconds:        30,
			MFATotpDigits:               6,
			MFAMaxAttempts:              5,
			EmailVerificationTTLMinutes: 15,
			AllowedOrigins: []string{
				"http://localhost:4321",
				"http://localhost:4323",
				"http://localhost:4324",
				"http://*.localhost:4321",
				"http://*.localhost:4323",
				"http://*.localhost:4324",
				"http://127.0.0.1:4321",
				"http://127.0.0.1:4323",
				"http://127.0.0.1:4324",
			},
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
		Audit: AuditConfig{
			LogPath: "",
		},
	}
}

func applyEnv(cfg *Config) {
	if v := os.Getenv("AUTH_ENV"); v != "" {
		cfg.Environment = strings.ToLower(strings.TrimSpace(v))
	}
	if v := os.Getenv("AUTH_AUDIT_LOG_PATH"); v != "" {
		cfg.Audit.LogPath = strings.TrimSpace(v)
	}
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
	if v := os.Getenv("AUTH_PASSWORD_RESET_URL_TEMPLATE"); v != "" {
		cfg.PasswordReset.URLTemplate = v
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
	if v := os.Getenv("AUTH_PASSWORD_RESET_IP_MAX"); v != "" {
		if n, err := strconv.Atoi(strings.TrimSpace(v)); err == nil {
			cfg.PasswordReset.IPMaxRequests = n
		}
	}
	if v := os.Getenv("AUTH_PASSWORD_RESET_ACCOUNT_MAX"); v != "" {
		if n, err := strconv.Atoi(strings.TrimSpace(v)); err == nil {
			cfg.PasswordReset.AccountMaxRequests = n
		}
	}
	if v := os.Getenv("AUTH_PASSWORD_RESET_RATE_WINDOW"); v != "" {
		if d, err := time.ParseDuration(v); err == nil {
			cfg.PasswordReset.RateWindow = Duration{d}
		}
	}
	if v := os.Getenv("AUTH_PASSWORD_MIN_LENGTH"); v != "" {
		if n, err := strconv.Atoi(strings.TrimSpace(v)); err == nil {
			cfg.PasswordReset.MinPasswordLength = n
			cfg.PasswordPolicy.MinLength = n
		}
	}
	if v := os.Getenv("AUTH_PASSWORD_MAX_LENGTH"); v != "" {
		if n, err := strconv.Atoi(strings.TrimSpace(v)); err == nil {
			cfg.PasswordPolicy.MaxLength = n
		}
	}
	if v := os.Getenv("AUTH_PASSWORD_REQUIRE_UPPER"); v != "" {
		if b, ok := parseBool(v); ok {
			cfg.PasswordPolicy.RequireUppercase = b
		}
	}
	if v := os.Getenv("AUTH_PASSWORD_REQUIRE_LOWER"); v != "" {
		if b, ok := parseBool(v); ok {
			cfg.PasswordPolicy.RequireLowercase = b
		}
	}
	if v := os.Getenv("AUTH_PASSWORD_REQUIRE_DIGIT"); v != "" {
		if b, ok := parseBool(v); ok {
			cfg.PasswordPolicy.RequireDigit = b
		}
	}
	if v := os.Getenv("AUTH_PASSWORD_REQUIRE_SYMBOL"); v != "" {
		if b, ok := parseBool(v); ok {
			cfg.PasswordPolicy.RequireSymbol = b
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
	if v := os.Getenv("AUTH_PLUNK_PASSWORD_RESET_TEMPLATE_ID"); v != "" {
		cfg.Plunk.PasswordResetTemplateID = v
	}
	if v := os.Getenv("AUTH_PLUNK_NOTIFICATION_TEMPLATE_ID"); v != "" {
		cfg.Plunk.NotificationTemplateID = v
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
	if v := os.Getenv("AUTH_INTROSPECTION_CACHE_MAX_ENTRIES"); v != "" {
		if n, err := strconv.Atoi(strings.TrimSpace(v)); err == nil {
			cfg.Security.IntrospectionCacheMax = n
		}
	}
	if v := os.Getenv("AUTH_ACTIVATION_TTL"); v != "" {
		if d, err := time.ParseDuration(v); err == nil {
			cfg.Security.ActivationTTL = Duration{d}
		}
	}
	if v := os.Getenv("AUTH_REFRESH_GRACE"); v != "" {
		if d, err := time.ParseDuration(v); err == nil {
			cfg.Security.RefreshGrace = Duration{d}
		}
	}
	if v := os.Getenv("AUTH_ALLOWED_ORIGINS"); v != "" {
		cfg.Security.AllowedOrigins = splitCSV(v)
	}
	if v := os.Getenv("AUTH_MFA_ENABLED"); v != "" {
		if enabled, err := strconv.ParseBool(strings.TrimSpace(v)); err == nil {
			cfg.Security.MFAEnabled = enabled
		}
	}
	if v := os.Getenv("AUTH_MFA_REQUIRED_ROLES"); v != "" {
		cfg.Security.MFARequiredRoles = splitCSV(v)
	}
	if v := os.Getenv("AUTH_MFA_PENDING_TTL_MINUTES"); v != "" {
		if n, err := strconv.Atoi(strings.TrimSpace(v)); err == nil {
			cfg.Security.MFAPendingTTLMinutes = n
		}
	}
	if v := os.Getenv("AUTH_MFA_TOTP_PERIOD_SECONDS"); v != "" {
		if n, err := strconv.Atoi(strings.TrimSpace(v)); err == nil {
			cfg.Security.MFATotpPeriodSeconds = n
		}
	}
	if v := os.Getenv("AUTH_MFA_TOTP_DIGITS"); v != "" {
		if n, err := strconv.Atoi(strings.TrimSpace(v)); err == nil {
			cfg.Security.MFATotpDigits = n
		}
	}
	if v := os.Getenv("AUTH_MFA_MAX_ATTEMPTS"); v != "" {
		if n, err := strconv.Atoi(strings.TrimSpace(v)); err == nil {
			cfg.Security.MFAMaxAttempts = n
		}
	}
	if v := os.Getenv("AUTH_EMAIL_VERIFICATION_TTL_MINUTES"); v != "" {
		if n, err := strconv.Atoi(strings.TrimSpace(v)); err == nil {
			cfg.Security.EmailVerificationTTLMinutes = n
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
	if v := os.Getenv("AUTH_PLATFORM_URL"); v != "" {
		cfg.Platform.URL = strings.TrimSpace(v)
	}
	if v := os.Getenv("AUTH_PLATFORM_INTERNAL_SECRET"); v != "" {
		cfg.Platform.InternalSecret = strings.TrimSpace(v)
	}
	if v := os.Getenv("AUTH_PLATFORM_TIMEOUT"); v != "" {
		if d, err := time.ParseDuration(v); err == nil {
			cfg.Platform.Timeout = Duration{d}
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

func parseBool(v string) (bool, bool) {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case "1", "true", "yes", "on":
		return true, true
	case "0", "false", "no", "off":
		return false, true
	default:
		return false, false
	}
}

// Validate checks required fields before wiring the app.
func (c *Config) Validate() error {
	env := strings.ToLower(strings.TrimSpace(c.Environment))
	if env == "" {
		env = "development"
		c.Environment = env
	}
	switch env {
	case "development", "test", "production":
	default:
		return fmt.Errorf("environment must be development, test, or production")
	}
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
	if strings.TrimSpace(c.PasswordReset.URL) == "" && strings.TrimSpace(c.PasswordReset.URLTemplate) == "" {
		return fmt.Errorf("password_reset.url or password_reset.url_template is required")
	}
	if c.PasswordReset.TokenTTL.Duration <= 0 || c.PasswordReset.Cooldown.Duration <= 0 {
		return fmt.Errorf("password_reset token_ttl and cooldown must be positive")
	}
	if c.PasswordReset.MinPasswordLength <= 0 {
		return fmt.Errorf("password_reset.min_password_length must be positive")
	}
	if c.PasswordReset.IPMaxRequests <= 0 || c.PasswordReset.AccountMaxRequests <= 0 || c.PasswordReset.RateWindow.Duration <= 0 {
		return fmt.Errorf("password_reset rate limits and window must be positive")
	}
	if c.PasswordPolicy.MinLength <= 0 {
		// Unset policy minimum inherits password_reset.min_password_length.
		c.PasswordPolicy.MinLength = c.PasswordReset.MinPasswordLength
	}
	if c.PasswordPolicy.MaxLength <= 0 {
		c.PasswordPolicy.MaxLength = 128
	}
	if c.PasswordPolicy.MinLength <= 0 {
		return fmt.Errorf("password_policy.min_length must be positive")
	}
	if c.PasswordPolicy.MaxLength < c.PasswordPolicy.MinLength {
		return fmt.Errorf("password_policy.max_length must be >= min_length")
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
	if c.Security.IntrospectionCacheMax <= 0 {
		return fmt.Errorf("security.introspection_cache_max_entries must be positive")
	}
	if c.Security.MFAPendingTTLMinutes < 1 || c.Security.MFAPendingTTLMinutes > 60 ||
		c.Security.MFATotpPeriodSeconds < 15 || c.Security.MFATotpPeriodSeconds > 120 ||
		c.Security.MFATotpDigits < 6 || c.Security.MFATotpDigits > 8 ||
		c.Security.MFAMaxAttempts < 1 || c.Security.MFAMaxAttempts > 20 ||
		c.Security.EmailVerificationTTLMinutes < 1 || c.Security.EmailVerificationTTLMinutes > 1440 {
		return fmt.Errorf("security mfa/email verification settings out of range")
	}
	for _, origin := range c.Security.AllowedOrigins {
		if strings.TrimSpace(origin) == "" {
			return fmt.Errorf("security.allowed_origins must not contain empty entries")
		}
	}
	if strings.TrimSpace(c.Invitations.URL) == "" || c.Invitations.TTL.Duration <= 0 {
		return fmt.Errorf("invitations.url and invitations.ttl are required")
	}
	if strings.TrimSpace(c.Internal.Secret) == "" {
		return fmt.Errorf("internal.secret is required")
	}
	if strings.TrimSpace(c.Platform.URL) != "" {
		parsed, err := url.Parse(strings.TrimSpace(c.Platform.URL))
		if err != nil || parsed.Scheme == "" || parsed.Host == "" ||
			(parsed.Scheme != "http" && parsed.Scheme != "https") {
			return fmt.Errorf("platform.url must be a valid http(s) URL when set")
		}
		if c.Platform.Timeout.Duration <= 0 {
			return fmt.Errorf("platform.timeout must be positive when platform.url is set")
		}
	}
	if strings.TrimSpace(c.LegacyJWT.Issuer) == "" {
		return fmt.Errorf("legacy_jwt.issuer is required")
	}
	if env == "production" {
		if err := c.validateProduction(); err != nil {
			return err
		}
	}
	return nil
}

const (
	defaultHydraClientSecret = "dev-only-hydra-auth-secret"
	defaultInternalSecret    = "dev-only-auth-internal-secret-change-me"
	defaultPlunkAPIKey       = "sk_plunk_EduLinkLocalDevKey20270000000000000000000001lkINx"
)

// validateProduction enforces hardening rules for production deployments:
// persistent storage, TLS endpoints, strong secrets, encrypted database
// connections, and an audit sink for the Fluent Bit pipeline.
func (c *Config) validateProduction() error {
	if c.Database.UserStore != "postgres" {
		return fmt.Errorf("production: database.user_store must be postgres")
	}
	if err := validatePostgresURL(c.Database.URL); err != nil {
		return fmt.Errorf("production: database.url: %w", err)
	}
	if strings.TrimSpace(c.Audit.LogPath) == "" {
		return fmt.Errorf("production: audit.log_path is required")
	}
	for name, raw := range map[string]string{
		"hydra.public_url":   c.Hydra.PublicURL,
		"hydra.internal_url": c.Hydra.InternalURL,
		"hydra.admin_url":    c.Hydra.AdminURL,
		"hydra.issuer":       c.Hydra.Issuer,
		"hydra.redirect_uri": c.Hydra.RedirectURI,
		"invitations.url":    c.Invitations.URL,
		"plunk.base_url":     c.Plunk.BaseURL,
	} {
		if err := validatePublicHTTPSURL(raw); err != nil {
			return fmt.Errorf("production: %s: %w", name, err)
		}
	}
	if raw := strings.TrimSpace(c.PasswordReset.URL); raw != "" {
		if err := validatePublicHTTPSURL(raw); err != nil {
			return fmt.Errorf("production: password_reset.url: %w", err)
		}
	}
	if raw := strings.TrimSpace(c.PasswordReset.URLTemplate); raw != "" {
		// Render the tenant placeholder with a safe label before URL validation.
		if err := validatePublicHTTPSURL(strings.ReplaceAll(raw, "{tenant}", "tenant")); err != nil {
			return fmt.Errorf("production: password_reset.url_template: %w", err)
		}
	}
	if err := validateSecret("hydra.client_secret", c.Hydra.ClientSecret, 16, defaultHydraClientSecret); err != nil {
		return err
	}
	if err := validateSecret("internal.secret", c.Internal.Secret, 24, defaultInternalSecret); err != nil {
		return err
	}
	if err := validateSecret("plunk.api_key", c.Plunk.APIKey, 16, defaultPlunkAPIKey); err != nil {
		return err
	}
	if c.LegacyJWT.Secret != "" {
		if err := validateSecret("legacy_jwt.secret", c.LegacyJWT.Secret, 32, ""); err != nil {
			return err
		}
	}
	if strings.TrimSpace(c.Platform.URL) != "" {
		if err := validatePublicHTTPSURL(c.Platform.URL); err != nil {
			return fmt.Errorf("production: platform.url: %w", err)
		}
		if err := validateSecret("platform.internal_secret", c.Platform.InternalSecret, 24, ""); err != nil {
			return err
		}
	}
	if len(c.Security.AllowedOrigins) == 0 {
		return fmt.Errorf("production: security.allowed_origins is required")
	}
	for _, origin := range c.Security.AllowedOrigins {
		if err := validateOriginPattern(origin); err != nil {
			return fmt.Errorf("production: security.allowed_origins: %w", err)
		}
	}
	return nil
}

// validateOriginPattern requires HTTPS public origins; wildcard host entries
// such as https://*.edulink.id are accepted.
func validateOriginPattern(raw string) error {
	origin := strings.TrimSpace(raw)
	if origin == "" {
		return fmt.Errorf("origin must not be empty")
	}
	u, err := url.Parse(origin)
	if err != nil || u.Scheme == "" || u.Host == "" {
		return fmt.Errorf("must be a valid absolute origin")
	}
	if !strings.EqualFold(u.Scheme, "https") {
		return fmt.Errorf("origin %q scheme must be https", origin)
	}
	host := u.Hostname()
	if isLoopbackHost(host) {
		return fmt.Errorf("origin %q host must not be loopback/localhost in production", origin)
	}
	return nil
}

func validatePostgresURL(raw string) error {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.Scheme == "" || u.Host == "" {
		return fmt.Errorf("must be a valid postgres URL")
	}
	if u.Scheme != "postgres" && u.Scheme != "postgresql" {
		return fmt.Errorf("scheme must be postgres or postgresql")
	}
	host := u.Hostname()
	if isLoopbackHost(host) {
		return fmt.Errorf("host %q must not be loopback/localhost in production", host)
	}
	mode := strings.ToLower(strings.TrimSpace(u.Query().Get("sslmode")))
	switch mode {
	case "require", "verify-ca", "verify-full":
	default:
		return fmt.Errorf("sslmode must be require, verify-ca, or verify-full")
	}
	return nil
}

func validatePublicHTTPSURL(raw string) error {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.Scheme == "" || u.Host == "" {
		return fmt.Errorf("must be a valid absolute URL")
	}
	if !strings.EqualFold(u.Scheme, "https") {
		return fmt.Errorf("scheme must be https")
	}
	if isLoopbackHost(u.Hostname()) {
		return fmt.Errorf("host %q must not be loopback/localhost in production", u.Hostname())
	}
	return nil
}

func isLoopbackHost(host string) bool {
	host = strings.ToLower(strings.TrimSpace(host))
	if host == "" || host == "localhost" || strings.HasSuffix(host, ".localhost") {
		return true
	}
	if ip := net.ParseIP(host); ip != nil {
		return ip.IsLoopback() || ip.IsUnspecified()
	}
	return false
}

func validateSecret(name, value string, minLen int, knownDefault string) error {
	value = strings.TrimSpace(value)
	if value == "" {
		return fmt.Errorf("production: %s is required", name)
	}
	if knownDefault != "" && value == knownDefault {
		return fmt.Errorf("production: %s must not use the development default", name)
	}
	lower := strings.ToLower(value)
	for _, marker := range []string{"dev-only", "change-me", "changeme"} {
		if strings.Contains(lower, marker) {
			return fmt.Errorf("production: %s must not contain placeholder text %q", name, marker)
		}
	}
	if len(value) < minLen {
		return fmt.Errorf("production: %s must be at least %d characters", name, minLen)
	}
	return nil
}
