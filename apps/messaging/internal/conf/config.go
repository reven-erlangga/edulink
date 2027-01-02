package conf

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
)

type Duration struct {
	time.Duration
}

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

type Config struct {
	Server       ServerConfig       `yaml:"server"`
	Database     DatabaseConfig     `yaml:"database"`
	Auth         AuthConfig         `yaml:"auth"`
	Notification NotificationConfig `yaml:"notification"`
	Announcement AnnouncementConfig `yaml:"announcement"`
}

type ServerConfig struct {
	HTTPAddr string   `yaml:"http_addr"`
	Timeout  Duration `yaml:"timeout"`
}

type DatabaseConfig struct {
	Store string `yaml:"store"` // postgres | memory
	URL   string `yaml:"url"`
}

type AuthConfig struct {
	JWTSecret                 string   `yaml:"jwt_secret"`
	JWTIssuer                 string   `yaml:"jwt_issuer"`
	JWTAudience               string   `yaml:"jwt_audience"`
	JWTLeeway                 Duration `yaml:"jwt_leeway"`
	IntrospectionURL          string   `yaml:"introspection_url"`
	IntrospectionClientID     string   `yaml:"introspection_client_id"`
	IntrospectionClientSecret string   `yaml:"introspection_client_secret"`
	IntrospectionTimeout      Duration `yaml:"introspection_timeout"`
	// InternalSecret authenticates service-to-service notification creation
	// (X-Internal-Secret on POST /notifications only; see server.AuthFilter).
	InternalSecret string `yaml:"internal_secret"`
}

type NotificationConfig struct {
	MaxTitleLen int `yaml:"max_title_len"`
	MaxBodyLen  int `yaml:"max_body_len"`
	FetchLimit  int `yaml:"fetch_limit"`
}

type AnnouncementConfig struct {
	MaxTitleLen int `yaml:"max_title_len"`
	MaxBodyLen  int `yaml:"max_body_len"`
	FetchLimit  int `yaml:"fetch_limit"`
}

func Default() *Config {
	return &Config{
		Server: ServerConfig{
			HTTPAddr: ":8107",
			Timeout:  Duration{15 * time.Second},
		},
		Database: DatabaseConfig{Store: "memory"},
		Auth: AuthConfig{
			JWTSecret: "dev-only-messaging-jwt-secret-change-me",
			JWTIssuer: "edulink",
		},
		Notification: NotificationConfig{MaxTitleLen: 200, MaxBodyLen: 5000, FetchLimit: 50},
		Announcement: AnnouncementConfig{MaxTitleLen: 200, MaxBodyLen: 5000, FetchLimit: 50},
	}
}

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

func applyEnv(cfg *Config) {
	if v := os.Getenv("MESSAGING_HTTP_ADDR"); v != "" {
		cfg.Server.HTTPAddr = v
	}
	if v := os.Getenv("MESSAGING_HTTP_TIMEOUT"); v != "" {
		if d, err := time.ParseDuration(v); err == nil {
			cfg.Server.Timeout = Duration{d}
		}
	}
	if v := os.Getenv("MESSAGING_DB_STORE"); v != "" {
		cfg.Database.Store = strings.ToLower(strings.TrimSpace(v))
	}
	if v := os.Getenv("MESSAGING_DATABASE_URL"); v != "" {
		cfg.Database.URL = v
	}
	if v := os.Getenv("MESSAGING_JWT_SECRET"); v != "" {
		cfg.Auth.JWTSecret = v
	}
	if v := os.Getenv("MESSAGING_JWT_ISSUER"); v != "" {
		cfg.Auth.JWTIssuer = v
	}
	if v := os.Getenv("MESSAGING_JWT_AUDIENCE"); v != "" {
		cfg.Auth.JWTAudience = v
	}
	if v := os.Getenv("MESSAGING_JWT_LEEWAY"); v != "" {
		if d, err := time.ParseDuration(v); err == nil {
			cfg.Auth.JWTLeeway = Duration{d}
		}
	}
	if v := os.Getenv("MESSAGING_AUTH_INTROSPECTION_URL"); v != "" {
		cfg.Auth.IntrospectionURL = v
	}
	if v := os.Getenv("MESSAGING_AUTH_INTROSPECTION_CLIENT_ID"); v != "" {
		cfg.Auth.IntrospectionClientID = v
	}
	if v := os.Getenv("MESSAGING_AUTH_INTROSPECTION_CLIENT_SECRET"); v != "" {
		cfg.Auth.IntrospectionClientSecret = v
	}
	if v := os.Getenv("MESSAGING_AUTH_INTROSPECTION_TIMEOUT"); v != "" {
		if d, err := time.ParseDuration(v); err == nil {
			cfg.Auth.IntrospectionTimeout = Duration{d}
		}
	}
	if v := os.Getenv("MESSAGING_INTERNAL_SECRET"); v != "" {
		cfg.Auth.InternalSecret = v
	}
	if v := os.Getenv("MESSAGING_NOTIFICATION_FETCH_LIMIT"); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			cfg.Notification.FetchLimit = n
		}
	}
	if v := os.Getenv("MESSAGING_ANNOUNCEMENT_FETCH_LIMIT"); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			cfg.Announcement.FetchLimit = n
		}
	}
}

func (c *Config) Validate() error {
	if strings.TrimSpace(c.Server.HTTPAddr) == "" {
		return fmt.Errorf("server.http_addr is required")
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
	if c.Notification.MaxTitleLen < 1 || c.Notification.MaxBodyLen < 1 || c.Notification.FetchLimit < 1 {
		return fmt.Errorf("invalid notification limits")
	}
	if c.Announcement.MaxTitleLen < 1 || c.Announcement.MaxBodyLen < 1 || c.Announcement.FetchLimit < 1 {
		return fmt.Errorf("invalid announcement limits")
	}
	return nil
}
