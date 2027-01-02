// Package testutil provides shared JWT, IDs, and fake platform helpers for
// academic service tests.
package testutil

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"time"

	"github.com/edulink/academic/internal/integration"
)

// Secret is the JWT secret used across academic tests.
const Secret = "test-academic-jwt-secret"

// Shared test identifiers.
const (
	OrgID          = "11111111-1111-4111-8111-111111111111"
	SchoolID       = "22222222-2222-4222-8222-222222222222"
	OtherSchoolID  = "22222222-2222-4222-8222-222222222223"
	OwnerID        = "33333333-3333-4333-8333-333333333331"
	AdminID        = "33333333-3333-4333-8333-333333333332"
	TeacherID      = "33333333-3333-4333-8333-333333333333"
	StudentUserID  = "33333333-3333-4333-8333-333333333334"
	ParentID       = "33333333-3333-4333-8333-333333333335"
	StudentID      = "44444444-4444-4444-8444-444444444441"
	OtherStudentID = "44444444-4444-4444-8444-444444444442"
)

// SignToken signs a compact HS256 JWT with the provided claims.
func SignToken(secret string, claims map[string]any) string {
	header := map[string]any{"alg": "HS256", "typ": "JWT"}
	headerJSON, _ := json.Marshal(header)
	payloadJSON, _ := json.Marshal(claims)
	unsigned := base64.RawURLEncoding.EncodeToString(headerJSON) + "." +
		base64.RawURLEncoding.EncodeToString(payloadJSON)
	mac := hmac.New(sha256.New, []byte(secret))
	_, _ = mac.Write([]byte(unsigned))
	return unsigned + "." + base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
}

// Token returns a valid access token for the user with extra claim overrides.
func Token(userID string, extra map[string]any) string {
	now := time.Now().UTC()
	claims := map[string]any{
		"sub":     userID,
		"iss":     "edulink",
		"typ":     "access",
		"email":   "operator@edulink.id",
		"org":     OrgID,
		"roles":   []string{"owner"},
		"schools": []string{SchoolID},
		"iat":     now.Add(-time.Minute).Unix(),
		"exp":     now.Add(time.Hour).Unix(),
	}
	for k, v := range extra {
		if v == nil {
			delete(claims, k)
			continue
		}
		claims[k] = v
	}
	return SignToken(Secret, claims)
}

// OwnerToken returns an owner token scoped to the test organization.
func OwnerToken() string { return Token(OwnerID, map[string]any{"roles": []string{"owner"}}) }

// TeacherToken returns a teacher token scoped to the test school.
func TeacherToken() string {
	return Token(TeacherID, map[string]any{"roles": []string{"teacher"}, "schools": []string{SchoolID}})
}

// StudentToken returns a student token scoped to the test school.
func StudentToken() string {
	return Token(StudentUserID, map[string]any{"roles": []string{"student"}, "schools": []string{SchoolID}})
}

// ParentToken returns a parent token scoped to the test school.
func ParentToken() string {
	return Token(ParentID, map[string]any{"roles": []string{"parent"}, "schools": []string{SchoolID}, "school": nil})
}

// FakePlatform is a configurable in-memory platform integration client.
type FakePlatform struct {
	Users     map[string]*integration.User
	Students  map[string]*integration.Student
	ByUser    map[string]string
	Children  map[string][]string
	Settings  map[string]any
	Geofences map[string]*integration.SchoolGeofence
}

// NewFakePlatform returns a fake platform preloaded with a teacher, a student
// user mapping, and a parent-child link.
func NewFakePlatform() *FakePlatform {
	return &FakePlatform{
		Users: map[string]*integration.User{
			TeacherID:     {ID: TeacherID, FullName: "Ibu Guru", Roles: []string{"teacher"}},
			StudentUserID: {ID: StudentUserID, FullName: "Budi Santoso", Roles: []string{"student"}},
		},
		Students: map[string]*integration.Student{
			StudentID: {ID: StudentID, UserID: StudentUserID, NIS: "12345", IsActive: true},
		},
		ByUser:    map[string]string{StudentUserID: StudentID},
		Children:  map[string][]string{ParentID: {StudentID}},
		Settings:  map[string]any{},
		Geofences: map[string]*integration.SchoolGeofence{},
	}
}

// GetUser returns a configured user or ErrNotFound.
func (f *FakePlatform) GetUser(_ context.Context, id string) (*integration.User, error) {
	if u, ok := f.Users[id]; ok {
		return u, nil
	}
	return nil, integration.ErrNotFound
}

// GetStudent returns a configured student or ErrNotFound.
func (f *FakePlatform) GetStudent(_ context.Context, id string) (*integration.Student, error) {
	if s, ok := f.Students[id]; ok {
		return s, nil
	}
	return nil, integration.ErrNotFound
}

// GetStudentByUser resolves a student id linked to a user id.
func (f *FakePlatform) GetStudentByUser(_ context.Context, userID string) (*integration.Student, error) {
	if id, ok := f.ByUser[userID]; ok {
		if s, ok := f.Students[id]; ok {
			return s, nil
		}
	}
	return nil, integration.ErrNotFound
}

// GetSetting returns a configured threshold setting when present.
func (f *FakePlatform) GetSetting(_ context.Context, key string) (any, bool, error) {
	if f.Settings == nil {
		return nil, false, nil
	}
	v, ok := f.Settings[key]
	return v, ok, nil
}

// GetSchoolGeofence returns a configured geofence or ErrNotFound.
func (f *FakePlatform) GetSchoolGeofence(_ context.Context, schoolID string) (*integration.SchoolGeofence, error) {
	if f.Geofences != nil {
		if geo, ok := f.Geofences[schoolID]; ok {
			return geo, nil
		}
	}
	return nil, integration.ErrNotFound
}

// ListChildren returns linked student ids for a guardian user.
func (f *FakePlatform) ListChildren(_ context.Context, parentUserID string) ([]string, error) {
	if f.Children == nil {
		return nil, nil
	}
	return append([]string(nil), f.Children[parentUserID]...), nil
}

// ListGuardianUserIDs reverses the Children links (parent user -> students).
func (f *FakePlatform) ListGuardianUserIDs(_ context.Context, studentID string) ([]string, error) {
	out := []string{}
	for parentID, children := range f.Children {
		for _, child := range children {
			if child == studentID {
				out = append(out, parentID)
			}
		}
	}
	return out, nil
}

var _ integration.PlatformClient = (*FakePlatform)(nil)
