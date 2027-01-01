package conf_test

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/edulink/auth/internal/conf"
)

func TestDefaultConfigIsValid(t *testing.T) {
	cfg := conf.Default()
	if err := cfg.Validate(); err != nil {
		t.Fatalf("Default().Validate() = %v", err)
	}
	if cfg.PasswordReset.TokenTTL.Duration != 30*time.Minute || cfg.PasswordReset.Cooldown.Duration != time.Minute {
		t.Fatalf("unexpected reset defaults: %+v", cfg.PasswordReset)
	}
	if cfg.PasswordReset.MinPasswordLength != 8 {
		t.Fatalf("min password length = %d, want 8", cfg.PasswordReset.MinPasswordLength)
	}
	if cfg.Plunk.BaseURL != "http://localhost:8092" || cfg.Plunk.TemplateID == "" {
		t.Fatalf("unexpected plunk defaults: %+v", cfg.Plunk)
	}
}

func TestLoadAppliesEnvOverrides(t *testing.T) {
	t.Setenv("AUTH_PASSWORD_RESET_URL", "https://app.edulink.id/reset")
	t.Setenv("AUTH_PASSWORD_RESET_TTL", "45m")
	t.Setenv("AUTH_PASSWORD_RESET_COOLDOWN", "2m")
	t.Setenv("AUTH_PASSWORD_MIN_LENGTH", "12")
	t.Setenv("AUTH_PLUNK_URL", "http://plunk:80")
	t.Setenv("AUTH_PLUNK_API_KEY", "sk_override")
	t.Setenv("AUTH_PLUNK_TEMPLATE_ID", "template-override")
	t.Setenv("AUTH_PLUNK_FROM_EMAIL", "no-reply@edulink.id")
	t.Setenv("AUTH_PLUNK_FROM_NAME", "EduLink ID")
	t.Setenv("AUTH_PLUNK_TIMEOUT", "9s")
	t.Setenv("AUTH_DATABASE_URL", "postgres://auth:auth@auth-postgres:5432/edulink_auth")
	t.Setenv("AUTH_USER_STORE", " POSTGRES ")

	cfg, err := conf.Load("")
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.PasswordReset.URL != "https://app.edulink.id/reset" ||
		cfg.PasswordReset.TokenTTL.Duration != 45*time.Minute ||
		cfg.PasswordReset.Cooldown.Duration != 2*time.Minute ||
		cfg.PasswordReset.MinPasswordLength != 12 {
		t.Fatalf("env reset overrides not applied: %+v", cfg.PasswordReset)
	}
	if cfg.Plunk.BaseURL != "http://plunk:80" || cfg.Plunk.APIKey != "sk_override" ||
		cfg.Plunk.TemplateID != "template-override" || cfg.Plunk.FromEmail != "no-reply@edulink.id" ||
		cfg.Plunk.FromName != "EduLink ID" || cfg.Plunk.Timeout.Duration != 9*time.Second {
		t.Fatalf("env plunk overrides not applied: %+v", cfg.Plunk)
	}
	if cfg.Database.UserStore != "postgres" || cfg.Database.URL == "" {
		t.Fatalf("database overrides not applied: %+v", cfg.Database)
	}
}

func TestLoadIgnoresMalformedEnvDurationsAndNumbers(t *testing.T) {
	t.Setenv("AUTH_PASSWORD_RESET_TTL", "not-a-duration")
	t.Setenv("AUTH_PASSWORD_RESET_COOLDOWN", "bogus")
	t.Setenv("AUTH_PASSWORD_MIN_LENGTH", "many")
	t.Setenv("AUTH_PLUNK_TIMEOUT", "never")

	cfg, err := conf.Load("")
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.PasswordReset.TokenTTL.Duration != 30*time.Minute ||
		cfg.PasswordReset.Cooldown.Duration != time.Minute ||
		cfg.PasswordReset.MinPasswordLength != 8 ||
		cfg.Plunk.Timeout.Duration != 5*time.Second {
		t.Fatalf("malformed env should keep defaults: %+v %+v", cfg.PasswordReset, cfg.Plunk)
	}
}

func TestLoadYAMLAndValidationErrors(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.yaml")
	yaml := []byte(`
server:
  http_addr: ":9999"
  timeout: 7s
password_reset:
  url: "https://example.test/reset"
  token_ttl: 10m
  cooldown: 5s
  min_password_length: 10
plunk:
  base_url: "http://plunk"
  api_key: "key"
  template_id: "tpl"
  from_email: "a@b.c"
  from_name: "Name"
  timeout: 3s
database:
  user_store: memory
`)
	if err := os.WriteFile(path, yaml, 0o600); err != nil {
		t.Fatal(err)
	}
	cfg, err := conf.Load(path)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.Server.HTTPAddr != ":9999" || cfg.PasswordReset.TokenTTL.Duration != 10*time.Minute {
		t.Fatalf("yaml not loaded: %+v", cfg)
	}

	invalidCases := []struct {
		name   string
		mutate func(*conf.Config)
	}{
		{"empty reset url", func(c *conf.Config) { c.PasswordReset.URL = "" }},
		{"zero ttl", func(c *conf.Config) { c.PasswordReset.TokenTTL = conf.Duration{} }},
		{"zero cooldown", func(c *conf.Config) { c.PasswordReset.Cooldown = conf.Duration{} }},
		{"zero min length", func(c *conf.Config) { c.PasswordReset.MinPasswordLength = 0 }},
		{"empty plunk url", func(c *conf.Config) { c.Plunk.BaseURL = "" }},
		{"empty api key", func(c *conf.Config) { c.Plunk.APIKey = "" }},
		{"empty template", func(c *conf.Config) { c.Plunk.TemplateID = "" }},
		{"empty from email", func(c *conf.Config) { c.Plunk.FromEmail = "" }},
		{"zero plunk timeout", func(c *conf.Config) { c.Plunk.Timeout = conf.Duration{} }},
	}
	for _, tc := range invalidCases {
		t.Run(tc.name, func(t *testing.T) {
			cfg := conf.Default()
			tc.mutate(cfg)
			if err := cfg.Validate(); err == nil {
				t.Fatalf("expected validation error")
			}
		})
	}
}
