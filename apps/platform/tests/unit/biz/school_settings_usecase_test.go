package biz_test

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/edulink/platform/internal/feature/schoolsettings/biz"
	"github.com/edulink/platform/internal/feature/schoolsettings/data"
	"github.com/edulink/platform/internal/shared/authctx"
)

const (
	ssOrgID    = "11111111-1111-4111-8111-111111111111"
	ssOwnerID  = "33333333-3333-4333-8333-333333333331"
	ssSchoolID = "44444444-4444-4444-8444-444444444441"
)

func ssCtx(userID string, roles []string, schools []string) context.Context {
	return authctx.WithIdentity(context.Background(), authctx.Identity{
		UserID: userID, OrganizationID: ssOrgID, Role: roles[0], Roles: roles, Schools: schools,
	})
}

func TestSchoolSettingsPermissionAndGeofenceRules(t *testing.T) {
	if !biz.HasPermission([]string{"owner"}, biz.PermOrgConfigUpdate) {
		t.Fatal("owner should have org.config.update")
	}
	if biz.HasPermission([]string{"teacher"}, biz.PermSchoolConfigUpdate) {
		t.Fatal("teacher must not have school.config.update")
	}
	if !biz.HasPermission([]string{"principal"}, biz.PermSchoolConfigUpdate) {
		t.Fatal("principal should have school.config.update")
	}

	repo := data.NewMemoryRepository()
	uc := biz.NewUsecase(repo)
	ownerCtx := ssCtx(ssOwnerID, []string{"owner"}, nil)
	school, err := uc.CreateSchool(ownerCtx, biz.CreateSchoolInput{Name: "SMA Unit", Code: "U1"})
	if err != nil {
		t.Fatalf("create school: %v", err)
	}
	// One coordinate only and invalid radius are rejected.
	if _, err := uc.SetSchoolGeofence(ownerCtx, school.ID, biz.GeofenceInput{Latitude: ptr(-6.2)}); err == nil {
		t.Fatal("expected geofence validation error")
	}
	radius := 5
	if _, err := uc.SetSchoolGeofence(ownerCtx, school.ID, biz.GeofenceInput{Latitude: ptr(-6.2), Longitude: ptr(106.8), RadiusM: &radius}); err == nil {
		t.Fatal("expected radius range error")
	}
	lat, lng, okRadius := -6.2, 106.8, 200
	geo, err := uc.SetSchoolGeofence(ownerCtx, school.ID, biz.GeofenceInput{
		Latitude: &lat, Longitude: &lng, RadiusM: &okRadius,
	})
	if err != nil || geo.RadiusM == nil || *geo.RadiusM != 200 {
		t.Fatalf("set geofence = %+v, %v", geo, err)
	}
	// Scoped admin sees the school but not another school.
	scopedCtx := ssCtx(ssOwnerID, []string{"admin"}, []string{school.ID})
	if _, err := uc.GetSchool(scopedCtx, school.ID); err != nil {
		t.Fatalf("scoped get school: %v", err)
	}
	if _, err := uc.GetSchool(scopedCtx, "44444444-4444-4444-8444-444444444442"); err == nil {
		t.Fatal("expected out-of-scope school denial")
	}
}

func TestSchoolSettingsConfigPrecedenceAndConsent(t *testing.T) {
	repo := data.NewMemoryRepository()
	uc := biz.NewUsecase(repo)
	ownerCtx := ssCtx(ssOwnerID, []string{"owner"}, nil)
	school, err := uc.CreateSchool(ownerCtx, biz.CreateSchoolInput{Name: "SMA Config"})
	if err != nil {
		t.Fatalf("create school: %v", err)
	}
	// Org override then school override wins in school context.
	if _, err := uc.SetConfigSetting(ownerCtx, biz.ConfigInput{
		Key: "attendance.voice_enabled", Value: json.RawMessage("true"), Scope: "organization",
	}); err != nil {
		t.Fatalf("set org override: %v", err)
	}
	if _, err := uc.SetConfigSetting(ownerCtx, biz.ConfigInput{
		Key: "attendance.voice_enabled", Value: json.RawMessage("false"), Scope: "school", SchoolID: school.ID,
	}); err != nil {
		t.Fatalf("set school override: %v", err)
	}
	settings, err := uc.ListConfigSettings(ownerCtx, school.ID)
	if err != nil {
		t.Fatalf("list settings: %v", err)
	}
	found := false
	for _, setting := range settings {
		if setting.Key == "attendance.voice_enabled" {
			found = true
			if setting.Scope != "school" || string(setting.Value) != "false" {
				t.Fatalf("effective setting = %+v", setting)
			}
		}
	}
	if !found {
		t.Fatal("attendance.voice_enabled missing")
	}
	// Range validation is enforced from registry metadata.
	zero := json.RawMessage("0")
	if _, err := uc.SetConfigSetting(ownerCtx, biz.ConfigInput{
		Key: "attendance.checkin_window_minutes", Value: zero, Scope: "organization",
	}); err == nil {
		t.Fatal("expected min value validation error")
	}
	// Voice consent and overview.
	consent, err := uc.RecordSchoolConsent(ownerCtx, school.ID, "v1")
	if err != nil || !consent.Consented {
		t.Fatalf("record school consent = %+v, %v", consent, err)
	}
	if err := uc.RecordConsent(ownerCtx, "parental_consent", "v2", ""); err != nil {
		t.Fatalf("record consent: %v", err)
	}
	overview, err := uc.GetConsentOverview(ownerCtx, school.ID)
	if err != nil {
		t.Fatalf("overview: %v", err)
	}
	if overview.TotalRecords != 1 || len(overview.Schools) != 1 || !overview.Schools[0].Consented {
		t.Fatalf("overview = %+v", overview)
	}
	all, err := uc.GetConsentOverview(ownerCtx, "")
	if err != nil {
		t.Fatalf("overview all: %v", err)
	}
	if all.TotalRecords != 2 || len(all.ActivePolicies) != 2 {
		t.Fatalf("overview all = %+v", all)
	}
}

func ptr[T any](v T) *T { return &v }
