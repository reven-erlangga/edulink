// Package biz contains the school settings feature entities, permission
// checks, repository contract, and usecases. It mirrors
// backend/app/features/school_settings plus config engine resolution.
package biz

import (
	"encoding/json"
	"time"
)

// School is a school within the organization (owned by the platform service
// for school-settings scoping).
type School struct {
	ID        string    `json:"id"`
	OrgID     string    `json:"org_id"`
	Name      string    `json:"name"`
	Code      string    `json:"code"`
	Latitude  *float64  `json:"latitude"`
	Longitude *float64  `json:"longitude"`
	RadiusM   *int      `json:"radius_m"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

// Class is a class within a school with optional room/geofence override.
type Class struct {
	ID                string    `json:"id"`
	OrgID             string    `json:"org_id"`
	SchoolID          string    `json:"school_id"`
	Name              string    `json:"name"`
	RoomName          *string   `json:"room_name"`
	Latitude          *float64  `json:"latitude"`
	Longitude         *float64  `json:"longitude"`
	RadiusM           *int      `json:"radius_m"`
	HomeroomTeacherID *string   `json:"homeroom_teacher_id"`
	CreatedAt         time.Time `json:"created_at"`
	UpdatedAt         time.Time `json:"updated_at"`
}

// RegistryEntry is a row of the config registry (key definition + default).
type RegistryEntry struct {
	Key           string
	ValueType     string
	DefaultValue  json.RawMessage
	Label         string
	Description   string
	Group         string
	SortOrder     int
	IsSensitive   bool
	Scopes        []string
	AllowedValues []string
	MinValue      *float64
	MaxValue      *float64
}

// ConfigOverride stores an organization or school-scoped override.
type ConfigOverride struct {
	ID       string
	Key      string
	Scope    string
	OrgID    string
	SchoolID string
	Value    json.RawMessage
	SetBy    string
	SetAt    time.Time
}

// ConfigSetting is the effective value of a registry key for a context.
type ConfigSetting struct {
	Key           string          `json:"key"`
	Value         json.RawMessage `json:"value"`
	Scope         string          `json:"scope"`
	Description   *string         `json:"description"`
	Label         string          `json:"label"`
	Group         string          `json:"group"`
	ValueType     string          `json:"value_type"`
	DefaultValue  json.RawMessage `json:"default_value"`
	AllowedValues []string        `json:"allowed_values"`
	MinValue      *float64        `json:"min_value"`
	MaxValue      *float64        `json:"max_value"`
	Scopes        []string        `json:"scopes"`
}

// GeofenceClass is a class with optional geofence override.
type GeofenceClass struct {
	ClassID   string   `json:"class_id"`
	ClassName string   `json:"class_name"`
	RoomName  *string  `json:"room_name"`
	Latitude  *float64 `json:"latitude"`
	Longitude *float64 `json:"longitude"`
	RadiusM   *int     `json:"radius_m"`
}

// AttendanceGeofence is a school geofence plus class overrides.
type AttendanceGeofence struct {
	SchoolID   string          `json:"school_id"`
	SchoolName string          `json:"school_name"`
	Latitude   *float64        `json:"latitude"`
	Longitude  *float64        `json:"longitude"`
	RadiusM    *int            `json:"radius_m"`
	Classes    []GeofenceClass `json:"classes"`
}

// VoiceConsent is the latest voice-policy consent status for a school.
type VoiceConsent struct {
	SchoolID      string  `json:"school_id"`
	Consented     bool    `json:"consented"`
	PolicyVersion *string `json:"policy_version"`
	AcceptedAt    *string `json:"accepted_at"`
}

// Consent is a consent_records row persisted by the repository.
type Consent struct {
	ID            string
	OrgID         string
	SchoolID      string
	UserID        string
	StudentID     string
	ConsentType   string
	PolicyVersion string
	AcceptedAt    time.Time
	IPAddress     string
}

// ConsentRow is a hydrated consent record for overview responses.
type ConsentRow struct {
	ID               string
	SchoolID         string
	SchoolName       string
	ResolvedSchoolID string
	UserID           string
	UserName         string
	StudentID        string
	StudentName      string
	ConsentType      string
	PolicyVersion    string
	AcceptedAt       time.Time
}

// ConsentRecord is the API representation of a consent row.
type ConsentRecord struct {
	ID            string  `json:"id"`
	SchoolID      *string `json:"school_id"`
	SchoolName    *string `json:"school_name"`
	UserID        string  `json:"user_id"`
	UserName      *string `json:"user_name"`
	StudentID     *string `json:"student_id"`
	StudentName   *string `json:"student_name"`
	ConsentType   string  `json:"consent_type"`
	PolicyVersion string  `json:"policy_version"`
	AcceptedAt    string  `json:"accepted_at"`
}

// ActivePolicy summarizes records per consent type.
type ActivePolicy struct {
	ConsentType      string  `json:"consent_type"`
	PolicyVersion    string  `json:"policy_version"`
	RecordCount      int     `json:"record_count"`
	LatestAcceptedAt *string `json:"latest_accepted_at"`
}

// SchoolConsentStatus is per-school consent status in the overview.
type SchoolConsentStatus struct {
	SchoolID      string  `json:"school_id"`
	SchoolName    string  `json:"school_name"`
	Consented     bool    `json:"consented"`
	PolicyVersion *string `json:"policy_version"`
	AcceptedAt    *string `json:"accepted_at"`
	RecordCount   int     `json:"record_count"`
}

// ConsentOverview is the admin consent dashboard payload.
type ConsentOverview struct {
	Records        []ConsentRecord       `json:"records"`
	ActivePolicies []ActivePolicy        `json:"active_policies"`
	Schools        []SchoolConsentStatus `json:"schools"`
	TotalRecords   int                   `json:"total_records"`
}

// CreateSchoolInput creates a school.
type CreateSchoolInput struct {
	Name string
	Code string
}

// CreateClassInput creates a class in a school.
type CreateClassInput struct {
	SchoolID          string
	Name              string
	HomeroomTeacherID string
}

// ConfigInput stores a config override.
type ConfigInput struct {
	Key      string
	Value    json.RawMessage
	Scope    string
	SchoolID string
}

// AuthPolicy is the flat, typed auth/security policy consumed by the auth
// service. Durations are intentionally represented in the same integer units
// as the platform registry so the internal endpoint stays easy to validate.
type AuthPolicy struct {
	OrganizationID              string `json:"org_id"`
	MaxFailedAttempts           int    `json:"max_failed_attempts"`
	LockMinutes                 int    `json:"lock_minutes"`
	IPMaxAttempts               int    `json:"ip_max_attempts"`
	IPWindowMinutes             int    `json:"ip_window_minutes"`
	PasswordMinLength           int    `json:"password_min_length"`
	PasswordMaxLength           int    `json:"password_max_length"`
	PasswordRequireUppercase    bool   `json:"password_require_uppercase"`
	PasswordRequireLowercase    bool   `json:"password_require_lowercase"`
	PasswordRequireDigit        bool   `json:"password_require_digit"`
	PasswordRequireSymbol       bool   `json:"password_require_symbol"`
	ResetTTLHours               int    `json:"reset_ttl_hours"`
	ResetCooldownSeconds        int    `json:"reset_cooldown_seconds"`
	ResetIPMaxRequests          int    `json:"reset_ip_max_requests"`
	ResetAccountMaxRequests     int    `json:"reset_account_max_requests"`
	ResetRateWindowMinutes      int    `json:"reset_rate_window_minutes"`
	InvitationTTLDays           int    `json:"invitation_ttl_days"`
	ActivationTTLDays           int    `json:"activation_ttl_days"`
	SessionTTLHours             int    `json:"session_ttl_hours"`
	IntrospectionCacheSeconds   int    `json:"introspection_cache_seconds"`
	RevokeOtherSessionsOnReset  bool   `json:"revoke_other_sessions_on_reset"`
	MfaEnabled                  bool   `json:"mfa_enabled"`
	MfaRequiredRoles            string `json:"mfa_required_roles"`
	MfaPendingTTLMinutes        int    `json:"mfa_pending_ttl_minutes"`
	MfaTotpPeriodSeconds        int    `json:"mfa_totp_period_seconds"`
	MfaTotpDigits               int    `json:"mfa_totp_digits"`
	MfaMaxAttempts              int    `json:"mfa_max_attempts"`
	EmailVerificationTTLMinutes int    `json:"email_verification_ttl_minutes"`
}

// GeofenceInput updates a school geofence. Both coordinates must be set or
// both nil; radius nil clears the override.
type GeofenceInput struct {
	Latitude  *float64
	Longitude *float64
	RadiusM   *int
}

// ClassGeofenceInput updates a class geofence and room name.
type ClassGeofenceInput struct {
	RoomName  *string
	Latitude  *float64
	Longitude *float64
	RadiusM   *int
}
