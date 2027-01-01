package conf_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/edulink/academic/internal/conf"
)

func TestDefaultValid(t *testing.T) {
	cfg := conf.Default()
	if err := cfg.Validate(); err != nil {
		t.Fatalf("default config invalid: %v", err)
	}
	if cfg.Server.HTTPAddr != ":8105" || cfg.Server.GRPCAddr != ":9105" {
		t.Fatalf("unexpected default ports: %+v", cfg.Server)
	}
}

func TestLoadYAMLAndEnvOverrides(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.yaml")
	raw := `server:
  http_addr: ":18105"
  grpc_addr: ":19105"
  timeout: 7s
database:
  store: memory
auth:
  jwt_secret: "yaml-secret"
  jwt_issuer: "edulink"
  jwt_leeway: 2s
integration:
  storage_driver: memory
  timezone: "Asia/Jakarta"
  public_base_url: "http://example.test"
academic:
  class_capacity_min: 1
  class_capacity_max: 50
  class_default_capacity: 30
  weekly_hours_min: 1
  weekly_hours_max: 20
  weekly_hours_default: 4
  passing_grade_min: 0
  passing_grade_max: 100
  period_min_days: 30
  period_max_days: 300
  auto_years_min: 1
  auto_years_max: 5
  weight_daily: 0.5
  weight_midterm: 0.25
  weight_final: 0.25
  completeness_min: 0.75
  max_remedial_per_subject: 1
  material_max_upload_mb: 10
  video_segment_seconds: 4
`
	if err := os.WriteFile(path, []byte(raw), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("ACADEMIC_HTTP_ADDR", ":28105")
	t.Setenv("ACADEMIC_DB_STORE", "memory")
	t.Setenv("ACADEMIC_JWT_SECRET", "env-secret")
	t.Setenv("ACADEMIC_DEFAULT_PASSING_GRADE", "72.5")
	t.Setenv("ACADEMIC_COMPLETENESS_MIN", "0.8")
	t.Setenv("ACADEMIC_MAX_REMEDIAL_PER_SUBJECT", "3")
	t.Setenv("ACADEMIC_MATERIAL_MAX_UPLOAD_MB", "12")

	cfg, err := conf.Load(path)
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if cfg.Server.HTTPAddr != ":28105" {
		t.Fatalf("http addr = %s", cfg.Server.HTTPAddr)
	}
	if cfg.Server.Timeout.Duration != 7*time.Second {
		t.Fatalf("timeout = %v", cfg.Server.Timeout.Duration)
	}
	if cfg.Auth.JWTSecret != "env-secret" || cfg.Auth.JWTLeeway.Duration != 2*time.Second {
		t.Fatalf("auth = %+v", cfg.Auth)
	}
	if cfg.Academic.DefaultPassingGrade != 72.5 || cfg.Academic.CompletenessMin != 0.8 ||
		cfg.Academic.MaxRemedialPerSubject != 3 || cfg.Academic.MaterialMaxUploadMB != 12 {
		t.Fatalf("academic = %+v", cfg.Academic)
	}
	if cfg.Academic.WeeklyHoursDefault != 4 || cfg.Academic.PeriodMinDays != 30 {
		t.Fatalf("yaml academic = %+v", cfg.Academic)
	}
}

func TestValidateRejectsBadConfig(t *testing.T) {
	cases := map[string]func(*conf.Config){
		"missing http":          func(c *conf.Config) { c.Server.HTTPAddr = "" },
		"bad store":             func(c *conf.Config) { c.Database.Store = "mysql" },
		"postgres without url":  func(c *conf.Config) { c.Database.Store = "postgres"; c.Database.URL = "" },
		"missing jwt secret":    func(c *conf.Config) { c.Auth.JWTSecret = "" },
		"negative leeway":       func(c *conf.Config) { c.Auth.JWTLeeway.Duration = -time.Second },
		"bad storage driver":    func(c *conf.Config) { c.Integration.StorageDriver = "s3" },
		"fs without dir":        func(c *conf.Config) { c.Integration.StorageDriver = "fs"; c.Integration.StorageDir = "" },
		"invalid capacity":      func(c *conf.Config) { c.Academic.ClassDefaultCapacity = 0 },
		"invalid weekly hours":  func(c *conf.Config) { c.Academic.WeeklyHoursMax = 0 },
		"invalid passing range": func(c *conf.Config) { c.Academic.PassingGradeMax = c.Academic.PassingGradeMin },
		"invalid period":        func(c *conf.Config) { c.Academic.PeriodMaxDays = 1 },
		"invalid completeness":  func(c *conf.Config) { c.Academic.CompletenessMin = 1.5 },
		"invalid upload":        func(c *conf.Config) { c.Academic.MaterialMaxUploadMB = 0 },
		"invalid segment":       func(c *conf.Config) { c.Academic.VideoSegmentSeconds = 0 },
	}
	for name, mutate := range cases {
		t.Run(name, func(t *testing.T) {
			cfg := conf.Default()
			mutate(cfg)
			if err := cfg.Validate(); err == nil {
				t.Fatalf("expected validation error")
			}
		})
	}
}

func TestLoadMissingFile(t *testing.T) {
	if _, err := conf.Load(filepath.Join(t.TempDir(), "missing.yaml")); err == nil || !strings.Contains(err.Error(), "read config") {
		t.Fatalf("expected read error, got %v", err)
	}
}
