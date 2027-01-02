package conf_test

import (
	"strings"
	"testing"

	"github.com/edulink/auth/internal/conf"
)

func validProductionConfig() *conf.Config {
	cfg := conf.Default()
	cfg.Environment = "production"
	cfg.Database.UserStore = "postgres"
	cfg.Database.URL = "postgres://auth:strong-db-password@db.internal:5432/edulink_auth?sslmode=require"
	cfg.Hydra.PublicURL = "https://sso.edulink.id"
	cfg.Hydra.InternalURL = "https://hydra.internal:4444"
	cfg.Hydra.AdminURL = "https://hydra-admin.internal:4445"
	cfg.Hydra.Issuer = "https://sso.edulink.id/"
	cfg.Hydra.ClientSecret = "prod-hydra-secret-abcdefghijkl"
	cfg.Hydra.RedirectURI = "https://auth.edulink.id/api/v1/auth/callback"
	cfg.PasswordReset.URL = "https://app.edulink.id/auth/forgot-password"
	cfg.PasswordReset.URLTemplate = "https://{tenant}.edulink.id/auth/forgot-password"
	cfg.Invitations.URL = "https://app.edulink.id/auth/invite"
	cfg.Plunk.BaseURL = "https://plunk.edulink.id"
	cfg.Plunk.APIKey = "sk_plunk_prod_key_abcdefghijklmnop"
	cfg.Internal.Secret = "prod-internal-secret-abcdefghijklmnopqrst"
	cfg.Audit.LogPath = "/var/log/edulink/auth-audit.log"
	cfg.Security.AllowedOrigins = []string{"https://app.edulink.id", "https://*.edulink.id"}
	return cfg
}

func TestProductionConfigAcceptsHardenedSettings(t *testing.T) {
	cfg := validProductionConfig()
	if err := cfg.Validate(); err != nil {
		t.Fatalf("valid production config rejected: %v", err)
	}
}

func TestProductionConfigRejectsInsecureSettings(t *testing.T) {
	cases := []struct {
		name   string
		mutate func(*conf.Config)
		want   string
	}{
		{"memory store", func(c *conf.Config) { c.Database.UserStore = "memory" }, "user_store"},
		{"database sslmode disable", func(c *conf.Config) {
			c.Database.URL = "postgres://auth:pw@db.internal:5432/edulink_auth?sslmode=disable"
		}, "sslmode"},
		{"database missing sslmode", func(c *conf.Config) { c.Database.URL = "postgres://auth:pw@db.internal:5432/edulink_auth" }, "sslmode"},
		{"database localhost", func(c *conf.Config) {
			c.Database.URL = "postgres://auth:pw@localhost:5432/edulink_auth?sslmode=require"
		}, "loopback"},
		{"database non-postgres scheme", func(c *conf.Config) { c.Database.URL = "http://db.internal/edulink_auth?sslmode=require" }, "scheme"},
		{"hydra public http", func(c *conf.Config) { c.Hydra.PublicURL = "http://sso.edulink.id" }, "https"},
		{"hydra public localhost", func(c *conf.Config) { c.Hydra.PublicURL = "https://localhost:4444" }, "loopback"},
		{"hydra internal http", func(c *conf.Config) { c.Hydra.InternalURL = "http://hydra.internal:4444" }, "https"},
		{"hydra admin localhost", func(c *conf.Config) { c.Hydra.AdminURL = "https://127.0.0.1:4445" }, "loopback"},
		{"hydra issuer http", func(c *conf.Config) { c.Hydra.Issuer = "http://sso.edulink.id/" }, "https"},
		{"redirect http", func(c *conf.Config) { c.Hydra.RedirectURI = "http://auth.edulink.id/callback" }, "https"},
		{"password reset http", func(c *conf.Config) { c.PasswordReset.URL = "http://app.edulink.id/reset" }, "https"},
		{"password reset template http", func(c *conf.Config) {
			c.PasswordReset.URLTemplate = "http://{tenant}.edulink.id/auth/forgot-password"
		}, "https"},
		{"password reset template localhost", func(c *conf.Config) {
			c.PasswordReset.URLTemplate = "https://{tenant}.localhost/auth/forgot-password"
		}, "loopback"},
		{"invitation localhost", func(c *conf.Config) { c.Invitations.URL = "https://localhost/invite" }, "loopback"},
		{"plunk http", func(c *conf.Config) { c.Plunk.BaseURL = "http://plunk.edulink.id" }, "https"},
		{"hydra secret default", func(c *conf.Config) { c.Hydra.ClientSecret = "dev-only-hydra-auth-secret" }, "client_secret"},
		{"hydra secret short", func(c *conf.Config) { c.Hydra.ClientSecret = "short" }, "client_secret"},
		{"hydra secret placeholder", func(c *conf.Config) { c.Hydra.ClientSecret = "please-change-me-now" }, "client_secret"},
		{"internal secret default", func(c *conf.Config) { c.Internal.Secret = "dev-only-auth-internal-secret-change-me" }, "internal.secret"},
		{"internal secret short", func(c *conf.Config) { c.Internal.Secret = "short-internal" }, "internal.secret"},
		{"plunk key default", func(c *conf.Config) {
			c.Plunk.APIKey = "sk_plunk_EduLinkLocalDevKey20270000000000000000000001lkINx"
		}, "plunk.api_key"},
		{"plunk key short", func(c *conf.Config) { c.Plunk.APIKey = "short" }, "plunk.api_key"},
		{"legacy jwt weak", func(c *conf.Config) { c.LegacyJWT.Secret = "too-short" }, "legacy_jwt.secret"},
		{"missing audit path", func(c *conf.Config) { c.Audit.LogPath = "" }, "audit.log_path"},
		{"missing allowed origins", func(c *conf.Config) { c.Security.AllowedOrigins = nil }, "allowed_origins"},
		{"http allowed origin", func(c *conf.Config) {
			c.Security.AllowedOrigins = []string{"http://app.edulink.id"}
		}, "allowed_origins"},
		{"loopback allowed origin", func(c *conf.Config) {
			c.Security.AllowedOrigins = []string{"https://localhost:4321"}
		}, "allowed_origins"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			cfg := validProductionConfig()
			tc.mutate(cfg)
			err := cfg.Validate()
			if err == nil {
				t.Fatalf("expected validation error for %s", tc.name)
			}
			if !strings.Contains(strings.ToLower(err.Error()), tc.want) {
				t.Fatalf("error %q does not mention %q", err.Error(), tc.want)
			}
		})
	}
}

func TestEnvironmentValidationAndEnvOverrides(t *testing.T) {
	t.Setenv("AUTH_ENV", "production")
	t.Setenv("AUTH_AUDIT_LOG_PATH", "/var/log/edulink/auth-audit.log")
	if cfg, err := conf.Load(""); err == nil || !strings.Contains(err.Error(), "user_store") {
		t.Fatalf("production default memory config must be rejected, got cfg=%v err=%v", cfg, err)
	}
	t.Setenv("AUTH_ENV", "staging")
	if cfg, err := conf.Load(""); err == nil || !strings.Contains(err.Error(), "environment") {
		t.Fatalf("invalid AUTH_ENV must be rejected, got cfg=%v err=%v", cfg, err)
	}
	t.Setenv("AUTH_ENV", "development")
	cfg, err := conf.Load("")
	if err != nil {
		t.Fatalf("development default must stay valid: %v", err)
	}
	if cfg.Environment != "development" {
		t.Fatalf("environment = %q", cfg.Environment)
	}
}
