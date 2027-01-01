// Package conf loads platform service configuration from YAML and environment.
package conf

import (
	"fmt"
	"os"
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

// Config is the root platform service configuration.
type Config struct {
	Server   ServerConfig   `yaml:"server"`
	Database DatabaseConfig `yaml:"database"`
	Auth     AuthConfig     `yaml:"auth"`
}

// ServerConfig controls Kratos HTTP and gRPC transports.
type ServerConfig struct {
	HTTPAddr string   `yaml:"http_addr"`
	GRPCAddr string   `yaml:"grpc_addr"`
	Timeout  Duration `yaml:"timeout"`
}

// DatabaseConfig selects the repository backend.
type DatabaseConfig struct {
	Store string `yaml:"store"` // postgres | memory (memory is dev/test only)
	URL   string `yaml:"url"`
}

// AuthConfig controls JWT access-token verification for protected endpoints.
type AuthConfig struct {
	JWTSecret                 string   `yaml:"jwt_secret"`
	JWTIssuer                 string   `yaml:"jwt_issuer"`
	JWTAudience               string   `yaml:"jwt_audience"`
	JWTLeeway                 Duration `yaml:"jwt_leeway"`
	IntrospectionURL          string   `yaml:"introspection_url"`
	IntrospectionClientID     string   `yaml:"introspection_client_id"`
	IntrospectionClientSecret string   `yaml:"introspection_client_secret"`
	IntrospectionTimeout      Duration `yaml:"introspection_timeout"`
}

// Load reads YAML from path and applies environment overrides.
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
			HTTPAddr: ":8104",
			GRPCAddr: ":9104",
			Timeout:  Duration{15 * time.Second},
		},
		Database: DatabaseConfig{
			Store: "memory",
			URL:   "",
		},
		Auth: AuthConfig{
			JWTSecret: "dev-only-platform-jwt-secret-change-me",
			JWTIssuer: "edulink",
			JWTLeeway: Duration{0},
		},
	}
}

func applyEnv(cfg *Config) {
	if v := os.Getenv("PLATFORM_HTTP_ADDR"); v != "" {
		cfg.Server.HTTPAddr = v
	}
	if v := os.Getenv("PLATFORM_GRPC_ADDR"); v != "" {
		cfg.Server.GRPCAddr = v
	}
	if v := os.Getenv("PLATFORM_HTTP_TIMEOUT"); v != "" {
		if d, err := time.ParseDuration(v); err == nil {
			cfg.Server.Timeout = Duration{d}
		}
	}
	if v := os.Getenv("PLATFORM_DB_STORE"); v != "" {
		cfg.Database.Store = strings.ToLower(strings.TrimSpace(v))
	}
	if v := os.Getenv("PLATFORM_DATABASE_URL"); v != "" {
		cfg.Database.URL = v
	}
	if v := os.Getenv("PLATFORM_JWT_SECRET"); v != "" {
		cfg.Auth.JWTSecret = v
	}
	if v := os.Getenv("PLATFORM_JWT_ISSUER"); v != "" {
		cfg.Auth.JWTIssuer = v
	}
	if v := os.Getenv("PLATFORM_JWT_AUDIENCE"); v != "" {
		cfg.Auth.JWTAudience = v
	}
	if v := os.Getenv("PLATFORM_JWT_LEEWAY"); v != "" {
		if d, err := time.ParseDuration(v); err == nil {
			cfg.Auth.JWTLeeway = Duration{d}
		}
	}
	if v := os.Getenv("PLATFORM_AUTH_INTROSPECTION_URL"); v != "" {
		cfg.Auth.IntrospectionURL = v
	}
	if v := os.Getenv("PLATFORM_AUTH_INTROSPECTION_CLIENT_ID"); v != "" {
		cfg.Auth.IntrospectionClientID = v
	}
	if v := os.Getenv("PLATFORM_AUTH_INTROSPECTION_CLIENT_SECRET"); v != "" {
		cfg.Auth.IntrospectionClientSecret = v
	}
	if v := os.Getenv("PLATFORM_AUTH_INTROSPECTION_TIMEOUT"); v != "" {
		if d, err := time.ParseDuration(v); err == nil {
			cfg.Auth.IntrospectionTimeout = Duration{d}
		}
	}
}

// Validate checks required fields before wiring the app.
func (c *Config) Validate() error {
	if strings.TrimSpace(c.Server.HTTPAddr) == "" {
		return fmt.Errorf("server.http_addr is required")
	}
	if strings.TrimSpace(c.Server.GRPCAddr) == "" {
		return fmt.Errorf("server.grpc_addr is required")
	}
	if c.Server.Timeout.Duration <= 0 {
		return fmt.Errorf("server.timeout must be positive")
	}
	switch c.Database.Store {
	case "memory", "postgres":
	default:
		return fmt.Errorf("database.store must be memory or postgres")
	}
	if c.Database.Store == "postgres" && strings.TrimSpace(c.Database.URL) == "" {
		return fmt.Errorf("database.url is required when store=postgres")
	}
	if strings.TrimSpace(c.Auth.JWTSecret) == "" {
		return fmt.Errorf("auth.jwt_secret is required")
	}
	if c.Auth.JWTLeeway.Duration < 0 {
		return fmt.Errorf("auth.jwt_leeway must not be negative")
	}
	if u := strings.TrimSpace(c.Auth.IntrospectionURL); u != "" && !strings.HasPrefix(u, "http://") && !strings.HasPrefix(u, "https://") {
		return fmt.Errorf("auth.introspection_url must start with http:// or https://")
	}
	if c.Auth.IntrospectionTimeout.Duration < 0 {
		return fmt.Errorf("auth.introspection_timeout must not be negative")
	}
	return nil
}
