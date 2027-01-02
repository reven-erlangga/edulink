package conf_test

import (
	"testing"
	"time"

	"github.com/edulink/auth/internal/conf"
)

func TestIdentityConfigDefaults(t *testing.T) {
	cfg := conf.Default()
	if err := cfg.Validate(); err != nil {
		t.Fatalf("Default().Validate() = %v", err)
	}
	if cfg.Security.LoginMaxAttempts != 5 || cfg.Security.LoginLockMinutes != 15 {
		t.Fatalf("unexpected lockout defaults: %+v", cfg.Security)
	}
	if cfg.Security.IPMaxAttempts != 5 || cfg.Security.IPWindowSeconds != 900 {
		t.Fatalf("unexpected throttle defaults: %+v", cfg.Security)
	}
	if cfg.Security.SessionTTL.Duration != 720*time.Hour {
		t.Fatalf("session ttl = %v", cfg.Security.SessionTTL.Duration)
	}
	if len(cfg.Security.AllowedOrigins) == 0 {
		t.Fatalf("default allowed origins must not be empty")
	}
	if cfg.Invitations.URL == "" || cfg.Invitations.TTL.Duration != 168*time.Hour {
		t.Fatalf("invitation defaults = %+v", cfg.Invitations)
	}
	if cfg.Internal.Secret == "" || cfg.LegacyJWT.Issuer != "edulink" || cfg.LegacyJWT.Secret != "" {
		t.Fatalf("internal/legacy defaults = %+v %+v", cfg.Internal, cfg.LegacyJWT)
	}
}

func TestIdentityConfigEnvOverrides(t *testing.T) {
	t.Setenv("AUTH_LOGIN_MAX_ATTEMPTS", "7")
	t.Setenv("AUTH_LOGIN_LOCK_MINUTES", "30")
	t.Setenv("AUTH_IP_MAX_ATTEMPTS", "9")
	t.Setenv("AUTH_IP_WINDOW_SECONDS", "600")
	t.Setenv("AUTH_SESSION_TTL", "24h")
	t.Setenv("AUTH_INTROSPECTION_CACHE_TTL", "15s")
	t.Setenv("AUTH_ACTIVATION_TTL", "48h")
	t.Setenv("AUTH_ALLOWED_ORIGINS", "https://app.edulink.id,https://*.edulink.id")
	t.Setenv("AUTH_INVITATION_URL", "https://app.edulink.id/invite")
	t.Setenv("AUTH_INVITATION_TTL", "72h")
	t.Setenv("AUTH_INTERNAL_SECRET", "internal-secret")
	t.Setenv("AUTH_LEGACY_JWT_SECRET", "legacy-secret")
	t.Setenv("AUTH_LEGACY_JWT_ISSUER", "edulink")
	cfg, err := conf.Load("")
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.Security.LoginMaxAttempts != 7 || cfg.Security.LoginLockMinutes != 30 ||
		cfg.Security.IPMaxAttempts != 9 || cfg.Security.IPWindowSeconds != 600 ||
		cfg.Security.SessionTTL.Duration != 24*time.Hour ||
		cfg.Security.IntrospectionCacheTTL.Duration != 15*time.Second ||
		cfg.Security.ActivationTTL.Duration != 48*time.Hour {
		t.Fatalf("security env overrides not applied: %+v", cfg.Security)
	}
	if len(cfg.Security.AllowedOrigins) != 2 || cfg.Security.AllowedOrigins[0] != "https://app.edulink.id" {
		t.Fatalf("allowed origins env override not applied: %+v", cfg.Security.AllowedOrigins)
	}
	if cfg.Invitations.URL != "https://app.edulink.id/invite" || cfg.Invitations.TTL.Duration != 72*time.Hour {
		t.Fatalf("invitation env overrides not applied: %+v", cfg.Invitations)
	}
	if cfg.Internal.Secret != "internal-secret" || cfg.LegacyJWT.Secret != "legacy-secret" {
		t.Fatalf("internal/legacy env overrides not applied: %+v %+v", cfg.Internal, cfg.LegacyJWT)
	}
}
