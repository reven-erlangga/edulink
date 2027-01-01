package conf_test

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/edulink/platform/internal/conf"
)

func TestDefaultConfigIsValid(t *testing.T) {
	cfg := conf.Default()
	if err := cfg.Validate(); err != nil {
		t.Fatalf("default config invalid: %v", err)
	}
	if cfg.Server.HTTPAddr != ":8104" || cfg.Server.GRPCAddr != ":9104" {
		t.Fatalf("unexpected default addresses: %+v", cfg.Server)
	}
	if cfg.Database.Store != "memory" {
		t.Fatalf("default store = %q, want memory", cfg.Database.Store)
	}
	if cfg.Server.Timeout.Duration != 15*time.Second {
		t.Fatalf("default timeout = %s, want 15s", cfg.Server.Timeout.Duration)
	}
}

func TestLoadYAMLAndEnvOverrides(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.yaml")
	raw := `server:
  http_addr: "127.0.0.1:9999"
  grpc_addr: "127.0.0.1:9998"
  timeout: 5s
database:
  store: postgres
  url: "postgres://u:p@localhost/db"
auth:
  jwt_secret: "file-secret"
  jwt_issuer: "issuer-from-file"
  jwt_audience: "aud"
  jwt_leeway: 2s
`
	if err := os.WriteFile(path, []byte(raw), 0o600); err != nil {
		t.Fatalf("write config: %v", err)
	}
	t.Setenv("PLATFORM_HTTP_ADDR", ":8204")
	t.Setenv("PLATFORM_JWT_SECRET", "env-secret")
	t.Setenv("PLATFORM_JWT_LEEWAY", "3s")
	cfg, err := conf.Load(path)
	if err != nil {
		t.Fatalf("load config: %v", err)
	}
	if cfg.Server.HTTPAddr != ":8204" {
		t.Fatalf("env HTTP override failed: %q", cfg.Server.HTTPAddr)
	}
	if cfg.Server.GRPCAddr != "127.0.0.1:9998" {
		t.Fatalf("grpc addr = %q", cfg.Server.GRPCAddr)
	}
	if cfg.Server.Timeout.Duration != 5*time.Second {
		t.Fatalf("timeout = %s", cfg.Server.Timeout.Duration)
	}
	if cfg.Database.Store != "postgres" || cfg.Database.URL != "postgres://u:p@localhost/db" {
		t.Fatalf("database = %+v", cfg.Database)
	}
	if cfg.Auth.JWTSecret != "env-secret" || cfg.Auth.JWTIssuer != "issuer-from-file" {
		t.Fatalf("auth = %+v", cfg.Auth)
	}
	if cfg.Auth.JWTLeeway.Duration != 3*time.Second {
		t.Fatalf("leeway = %s", cfg.Auth.JWTLeeway.Duration)
	}
}

func TestLoadRejectsInvalidConfiguration(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "bad.yaml")
	raw := `server:
  http_addr: ""
  grpc_addr: ":9104"
  timeout: 1s
database:
  store: memory
auth:
  jwt_secret: "x"
`
	if err := os.WriteFile(path, []byte(raw), 0o600); err != nil {
		t.Fatalf("write config: %v", err)
	}
	if _, err := conf.Load(path); err == nil {
		t.Fatal("expected validation error for empty http_addr")
	}
	if _, err := conf.Load(filepath.Join(dir, "missing.yaml")); err == nil {
		t.Fatal("expected error for missing config file")
	}
}

func TestValidatePostgresRequiresURL(t *testing.T) {
	cfg := conf.Default()
	cfg.Database.Store = "postgres"
	if err := cfg.Validate(); err == nil {
		t.Fatal("expected error when postgres url missing")
	}
	cfg.Database.URL = "postgres://x"
	if err := cfg.Validate(); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	cfg.Database.Store = "sqlite"
	if err := cfg.Validate(); err == nil {
		t.Fatal("expected error for unsupported store")
	}
}
