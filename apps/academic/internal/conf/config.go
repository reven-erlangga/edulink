// Package conf loads academic service configuration from YAML and environment.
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

// Config is the root academic service configuration.
type Config struct {
	Server      ServerConfig      `yaml:"server"`
	Database    DatabaseConfig    `yaml:"database"`
	Auth        AuthConfig        `yaml:"auth"`
	Integration IntegrationConfig `yaml:"integration"`
	Academic    AcademicConfig    `yaml:"academic"`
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

// IntegrationConfig controls platform, storage, and URL integration.
type IntegrationConfig struct {
	PlatformBaseURL         string   `yaml:"platform_base_url"`
	PlatformTimeout         Duration `yaml:"platform_timeout"`
	DefaultSchoolID         string   `yaml:"default_school_id"`
	DefaultSchoolName       string   `yaml:"default_school_name"`
	Timezone                string   `yaml:"timezone"`
	Subdomain               string   `yaml:"subdomain"`
	PublicBaseURL           string   `yaml:"public_base_url"`
	FrontendURL             string   `yaml:"frontend_url"`
	StorageDriver           string   `yaml:"storage_driver"` // memory | fs
	StorageDir              string   `yaml:"storage_dir"`
	MessagingBaseURL        string   `yaml:"messaging_base_url"`
	MessagingTimeout        Duration `yaml:"messaging_timeout"`
	MessagingInternalSecret string   `yaml:"messaging_internal_secret"`
}

// AcademicConfig carries all business thresholds and defaults; usecases must
// not hardcode these values.
type AcademicConfig struct {
	ClassCapacityMin       int     `yaml:"class_capacity_min"`
	ClassCapacityMax       int     `yaml:"class_capacity_max"`
	ClassDefaultCapacity   int     `yaml:"class_default_capacity"`
	WeeklyHoursMin         int     `yaml:"weekly_hours_min"`
	WeeklyHoursMax         int     `yaml:"weekly_hours_max"`
	WeeklyHoursDefault     int     `yaml:"weekly_hours_default"`
	PassingGradeMin        float64 `yaml:"passing_grade_min"`
	PassingGradeMax        float64 `yaml:"passing_grade_max"`
	TimetableDayMin        int     `yaml:"timetable_day_min"`
	TimetableDayMax        int     `yaml:"timetable_day_max"`
	TeacherWeeklyJPWarning int     `yaml:"teacher_weekly_jp_warning"`
	PeriodMinDays          int     `yaml:"period_min_days"`
	PeriodMaxDays          int     `yaml:"period_max_days"`
	AutoYearsMin           int     `yaml:"auto_years_min"`
	AutoYearsMax           int     `yaml:"auto_years_max"`
	MaxGradesPerBatch      int     `yaml:"max_grades_per_batch"`
	DefaultPassingGrade    float64 `yaml:"default_passing_grade"`
	WeightDaily            float64 `yaml:"weight_daily"`
	WeightMidterm          float64 `yaml:"weight_midterm"`
	WeightFinal            float64 `yaml:"weight_final"`
	CompletenessMin        float64 `yaml:"completeness_min"`
	MaxRemedialPerSubject  int     `yaml:"max_remedial_per_subject"`
	MaterialMaxUploadMB    int64   `yaml:"material_max_upload_mb"`
	VideoSegmentSeconds    int     `yaml:"video_segment_seconds"`

	// Attendance automation thresholds (backend/scripts/seed_config.py).
	AttendanceCheckinEnabled          bool  `yaml:"attendance_checkin_enabled"`
	AttendancePushCheckinEnabled      bool  `yaml:"attendance_push_checkin_enabled"`
	AttendanceQRRotationSeconds       int   `yaml:"attendance_qr_rotation_seconds"`
	AttendanceQRTTLGraceBuckets       int   `yaml:"attendance_qr_ttl_grace_buckets"`
	AttendanceCheckinWindowMinutes    int   `yaml:"attendance_checkin_window_minutes"`
	AttendanceCheckinBeforeMinutes    int   `yaml:"attendance_checkin_before_minutes"`
	AttendanceLateAfterMinutes        int   `yaml:"attendance_late_after_minutes"`
	AttendanceGeofenceEnabled         bool  `yaml:"attendance_geofence_enabled"`
	AttendanceGeofenceRadiusM         int   `yaml:"attendance_geofence_radius_m"`
	AttendanceGeofenceRequiredCheckin bool  `yaml:"attendance_geofence_required_for_checkin"`
	AttendanceGeofenceMaxAccuracyM    int   `yaml:"attendance_geofence_max_accuracy_m"`
	AttendanceAllowEmptySubmit        bool  `yaml:"attendance_allow_empty_submit"`
	AttendanceMaxUploadMB             int64 `yaml:"attendance_max_upload_mb"`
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
			HTTPAddr: ":8105",
			GRPCAddr: ":9105",
			Timeout:  Duration{15 * time.Second},
		},
		Database: DatabaseConfig{
			Store: "memory",
		},
		Auth: AuthConfig{
			JWTSecret: "dev-only-academic-jwt-secret-change-me",
			JWTIssuer: "edulink",
		},
		Integration: IntegrationConfig{
			PlatformTimeout:   Duration{3 * time.Second},
			DefaultSchoolID:   "00000000-0000-0000-0000-000000000001",
			DefaultSchoolName: "Sekolah Demo",
			Timezone:          "Asia/Jakarta",
			Subdomain:         "demo",
			PublicBaseURL:     "http://localhost:8105",
			FrontendURL:       "http://localhost:4321",
			StorageDriver:     "memory",
			MessagingTimeout:  Duration{3 * time.Second},
		},
		Academic: AcademicConfig{
			ClassCapacityMin:                  1,
			ClassCapacityMax:                  200,
			ClassDefaultCapacity:              32,
			WeeklyHoursMin:                    1,
			WeeklyHoursMax:                    40,
			WeeklyHoursDefault:                2,
			PassingGradeMin:                   0,
			PassingGradeMax:                   100,
			TimetableDayMin:                   0,
			TimetableDayMax:                   6,
			TeacherWeeklyJPWarning:            24,
			PeriodMinDays:                     60,
			PeriodMaxDays:                     400,
			AutoYearsMin:                      1,
			AutoYearsMax:                      10,
			MaxGradesPerBatch:                 500,
			DefaultPassingGrade:               70,
			WeightDaily:                       0.4,
			WeightMidterm:                     0.3,
			WeightFinal:                       0.3,
			CompletenessMin:                   0.5,
			MaxRemedialPerSubject:             2,
			MaterialMaxUploadMB:               25,
			VideoSegmentSeconds:               6,
			AttendanceCheckinEnabled:          false,
			AttendancePushCheckinEnabled:      false,
			AttendanceQRRotationSeconds:       20,
			AttendanceQRTTLGraceBuckets:       1,
			AttendanceCheckinWindowMinutes:    30,
			AttendanceCheckinBeforeMinutes:    10,
			AttendanceLateAfterMinutes:        10,
			AttendanceGeofenceEnabled:         true,
			AttendanceGeofenceRadiusM:         100,
			AttendanceGeofenceRequiredCheckin: true,
			AttendanceGeofenceMaxAccuracyM:    100,
			AttendanceAllowEmptySubmit:        true,
			AttendanceMaxUploadMB:             5,
		},
	}
}

func applyEnv(cfg *Config) {
	if v := os.Getenv("ACADEMIC_HTTP_ADDR"); v != "" {
		cfg.Server.HTTPAddr = v
	}
	if v := os.Getenv("ACADEMIC_GRPC_ADDR"); v != "" {
		cfg.Server.GRPCAddr = v
	}
	if v := os.Getenv("ACADEMIC_HTTP_TIMEOUT"); v != "" {
		if d, err := time.ParseDuration(v); err == nil {
			cfg.Server.Timeout = Duration{d}
		}
	}
	if v := os.Getenv("ACADEMIC_DB_STORE"); v != "" {
		cfg.Database.Store = strings.ToLower(strings.TrimSpace(v))
	}
	if v := os.Getenv("ACADEMIC_DATABASE_URL"); v != "" {
		cfg.Database.URL = v
	}
	if v := os.Getenv("ACADEMIC_JWT_SECRET"); v != "" {
		cfg.Auth.JWTSecret = v
	}
	if v := os.Getenv("ACADEMIC_JWT_ISSUER"); v != "" {
		cfg.Auth.JWTIssuer = v
	}
	if v := os.Getenv("ACADEMIC_JWT_AUDIENCE"); v != "" {
		cfg.Auth.JWTAudience = v
	}
	if v := os.Getenv("ACADEMIC_JWT_LEEWAY"); v != "" {
		if d, err := time.ParseDuration(v); err == nil {
			cfg.Auth.JWTLeeway = Duration{d}
		}
	}
	if v := os.Getenv("ACADEMIC_AUTH_INTROSPECTION_URL"); v != "" {
		cfg.Auth.IntrospectionURL = v
	}
	if v := os.Getenv("ACADEMIC_AUTH_INTROSPECTION_CLIENT_ID"); v != "" {
		cfg.Auth.IntrospectionClientID = v
	}
	if v := os.Getenv("ACADEMIC_AUTH_INTROSPECTION_CLIENT_SECRET"); v != "" {
		cfg.Auth.IntrospectionClientSecret = v
	}
	if v := os.Getenv("ACADEMIC_AUTH_INTROSPECTION_TIMEOUT"); v != "" {
		if d, err := time.ParseDuration(v); err == nil {
			cfg.Auth.IntrospectionTimeout = Duration{d}
		}
	}
	if v := os.Getenv("ACADEMIC_PLATFORM_URL"); v != "" {
		cfg.Integration.PlatformBaseURL = v
	}
	if v := os.Getenv("ACADEMIC_PLATFORM_TIMEOUT"); v != "" {
		if d, err := time.ParseDuration(v); err == nil {
			cfg.Integration.PlatformTimeout = Duration{d}
		}
	}
	if v := os.Getenv("ACADEMIC_DEFAULT_SCHOOL_ID"); v != "" {
		cfg.Integration.DefaultSchoolID = v
	}
	if v := os.Getenv("ACADEMIC_DEFAULT_SCHOOL_NAME"); v != "" {
		cfg.Integration.DefaultSchoolName = v
	}
	if v := os.Getenv("ACADEMIC_TIMEZONE"); v != "" {
		cfg.Integration.Timezone = v
	}
	if v := os.Getenv("ACADEMIC_SUBDOMAIN"); v != "" {
		cfg.Integration.Subdomain = v
	}
	if v := os.Getenv("ACADEMIC_PUBLIC_BASE_URL"); v != "" {
		cfg.Integration.PublicBaseURL = v
	}
	if v := os.Getenv("ACADEMIC_FRONTEND_URL"); v != "" {
		cfg.Integration.FrontendURL = v
	}
	if v := os.Getenv("ACADEMIC_STORAGE_DRIVER"); v != "" {
		cfg.Integration.StorageDriver = strings.ToLower(strings.TrimSpace(v))
	}
	if v := os.Getenv("ACADEMIC_STORAGE_DIR"); v != "" {
		cfg.Integration.StorageDir = v
	}
	if v := os.Getenv("ACADEMIC_MESSAGING_URL"); v != "" {
		cfg.Integration.MessagingBaseURL = v
	}
	if v := os.Getenv("ACADEMIC_MESSAGING_TIMEOUT"); v != "" {
		if d, err := time.ParseDuration(v); err == nil {
			cfg.Integration.MessagingTimeout = Duration{d}
		}
	}
	if v := os.Getenv("ACADEMIC_MESSAGING_INTERNAL_SECRET"); v != "" {
		cfg.Integration.MessagingInternalSecret = v
	}
	if v := os.Getenv("ACADEMIC_DEFAULT_PASSING_GRADE"); v != "" {
		if f, err := strconv.ParseFloat(v, 64); err == nil {
			cfg.Academic.DefaultPassingGrade = f
		}
	}
	if v := os.Getenv("ACADEMIC_COMPLETENESS_MIN"); v != "" {
		if f, err := strconv.ParseFloat(v, 64); err == nil {
			cfg.Academic.CompletenessMin = f
		}
	}
	if v := os.Getenv("ACADEMIC_MAX_REMEDIAL_PER_SUBJECT"); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			cfg.Academic.MaxRemedialPerSubject = n
		}
	}
	if v := os.Getenv("ACADEMIC_MATERIAL_MAX_UPLOAD_MB"); v != "" {
		if n, err := strconv.ParseInt(v, 10, 64); err == nil {
			cfg.Academic.MaterialMaxUploadMB = n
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
	switch c.Integration.StorageDriver {
	case "memory", "fs":
	default:
		return fmt.Errorf("integration.storage_driver must be memory or fs")
	}
	if c.Integration.StorageDriver == "fs" && strings.TrimSpace(c.Integration.StorageDir) == "" {
		return fmt.Errorf("integration.storage_dir is required when storage_driver=fs")
	}
	a := c.Academic
	if a.ClassCapacityMin < 1 || a.ClassCapacityMax < a.ClassCapacityMin ||
		a.ClassDefaultCapacity < a.ClassCapacityMin || a.ClassDefaultCapacity > a.ClassCapacityMax {
		return fmt.Errorf("invalid class capacity configuration")
	}
	if a.WeeklyHoursMin < 1 || a.WeeklyHoursMax < a.WeeklyHoursMin ||
		a.WeeklyHoursDefault < a.WeeklyHoursMin || a.WeeklyHoursDefault > a.WeeklyHoursMax {
		return fmt.Errorf("invalid weekly hours configuration")
	}
	if a.PassingGradeMax <= a.PassingGradeMin {
		return fmt.Errorf("passing_grade_max must exceed passing_grade_min")
	}
	if a.PeriodMinDays < 1 || a.PeriodMaxDays < a.PeriodMinDays {
		return fmt.Errorf("invalid period duration configuration")
	}
	if a.AutoYearsMin < 1 || a.AutoYearsMax < a.AutoYearsMin {
		return fmt.Errorf("invalid auto years configuration")
	}
	if a.CompletenessMin < 0 || a.CompletenessMin > 1 {
		return fmt.Errorf("academic.completeness_min must be between 0 and 1")
	}
	if a.MaxRemedialPerSubject < 0 {
		return fmt.Errorf("academic.max_remedial_per_subject must not be negative")
	}
	if a.MaterialMaxUploadMB < 1 {
		return fmt.Errorf("academic.material_max_upload_mb must be positive")
	}
	if a.VideoSegmentSeconds < 1 {
		return fmt.Errorf("academic.video_segment_seconds must be positive")
	}
	if a.AttendanceQRRotationSeconds <= 0 || a.AttendanceQRTTLGraceBuckets < 0 {
		return fmt.Errorf("invalid attendance QR configuration")
	}
	if a.AttendanceCheckinWindowMinutes <= 0 || a.AttendanceLateAfterMinutes < 0 ||
		a.AttendanceCheckinBeforeMinutes < 0 || a.AttendanceGeofenceRadiusM <= 0 ||
		a.AttendanceGeofenceMaxAccuracyM <= 0 || a.AttendanceMaxUploadMB <= 0 {
		return fmt.Errorf("invalid attendance configuration")
	}
	return nil
}
