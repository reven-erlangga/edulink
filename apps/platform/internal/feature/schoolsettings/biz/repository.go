package biz

import "context"

// Repository persists school settings data. All queries must be scoped by
// organization id (and school id where applicable).
type Repository interface {
	// Schools and classes
	CreateSchool(ctx context.Context, school *School) error
	GetSchool(ctx context.Context, orgID, id string) (*School, error)
	ListSchools(ctx context.Context, orgID string) ([]*School, error)
	UpdateSchoolGeofence(ctx context.Context, orgID, schoolID string, lat, lng *float64, radius *int) error

	CreateClass(ctx context.Context, class *Class) error
	GetClass(ctx context.Context, orgID, id string) (*Class, error)
	ListClassesBySchool(ctx context.Context, orgID, schoolID string) ([]*Class, error)
	ListClassesByOrg(ctx context.Context, orgID string) ([]*Class, error)
	UpdateClassGeofence(ctx context.Context, orgID, classID string, roomName *string, lat, lng *float64, radius *int) error
	TeacherAssignedToSchool(ctx context.Context, orgID, schoolID, userID string) (bool, error)
	TeacherAssignedToClass(ctx context.Context, orgID, classID, userID string) (bool, error)

	// Config registry and overrides
	ListRegistry(ctx context.Context) ([]*RegistryEntry, error)
	GetRegistry(ctx context.Context, key string) (*RegistryEntry, error)
	ListOrgOverrides(ctx context.Context, orgID string) ([]*ConfigOverride, error)
	ListSchoolOverrides(ctx context.Context, orgID, schoolID string) ([]*ConfigOverride, error)
	UpsertOverride(ctx context.Context, override *ConfigOverride) error

	// Consents
	InsertConsent(ctx context.Context, consent *Consent) error
	LatestVoiceConsent(ctx context.Context, orgID, schoolID string) (*Consent, error)
	ListConsentRows(ctx context.Context, orgID string, schoolID string, schoolIDs []string) ([]*ConsentRow, error)
}
