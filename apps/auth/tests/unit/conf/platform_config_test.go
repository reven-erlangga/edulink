package conf_test

import (
	"testing"
	"time"

	"github.com/edulink/auth/internal/conf"
)

func TestPlatformEnvOverridesAndValidation(t *testing.T) {
	// Unconfigured platform keeps local policy authoritative and stays valid.
	cfg := conf.Default()
	if cfg.Platform.URL != "" {
		t.Fatalf("default platform URL = %q, want empty (disabled)", cfg.Platform.URL)
	}
	if err := cfg.Validate(); err != nil {
		t.Fatalf("default config with disabled platform must validate: %v", err)
	}

	t.Setenv("AUTH_PLATFORM_URL", "http://platform:8104")
	t.Setenv("AUTH_PLATFORM_INTERNAL_SECRET", "test-platform-secret")
	t.Setenv("AUTH_PLATFORM_TIMEOUT", "7s")

	loaded, err := conf.Load("")
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if loaded.Platform.URL != "http://platform:8104" ||
		loaded.Platform.InternalSecret != "test-platform-secret" ||
		loaded.Platform.Timeout.Duration != 7*time.Second {
		t.Fatalf("env platform overrides not applied: %+v", loaded.Platform)
	}

	// A malformed platform URL is rejected when set.
	bad := conf.Default()
	bad.Platform.URL = "://not-a-url"
	if err := bad.Validate(); err == nil {
		t.Fatal("expected validation error for malformed platform URL")
	}
	bad = conf.Default()
	bad.Platform.URL = "platform:8104"
	if err := bad.Validate(); err == nil {
		t.Fatal("expected validation error for platform URL without scheme")
	}
}
