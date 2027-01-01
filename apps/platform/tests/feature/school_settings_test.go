package feature_test

import (
	"net/http"
	"testing"

	"github.com/edulink/platform/tests/testutil"
)

const (
	ssOrg      = "11111111-1111-4111-8111-111111111111"
	ssOtherOrg = "22222222-2222-4222-8222-222222222222"
	ssOwner    = "33333333-3333-4333-8333-333333333331"
	ssAdmin    = "33333333-3333-4333-8333-333333333332"
	ssTeacher  = "33333333-3333-4333-8333-333333333333"
	ssTeacher2 = "33333333-3333-4333-8333-333333333334"
	ssSchool   = "44444444-4444-4444-8444-444444444441"
	ssSchool2  = "44444444-4444-4444-8444-444444444442"
	ssClass    = "55555555-5555-4555-8555-555555555551"
)

func ssToken(userID, org string, roles []string, schools []string) string {
	claims := map[string]any{"roles": roles, "role": roles[0]}
	if org != "" {
		claims["org"] = org
	}
	if schools != nil {
		claims["schools"] = schools
	}
	return testutil.AccessTokenWithClaims(userID, claims)
}

func TestSchoolSettingsFeatureFlow(t *testing.T) {
	s := newStack(t)
	owner := ssToken(ssOwner, ssOrg, []string{"owner"}, nil)
	outsider := ssToken(ssOwner, ssOtherOrg, []string{"owner"}, nil)

	// Missing org claim is rejected.
	noOrg := ssToken(ssAdmin, "", []string{"admin"}, []string{ssSchool})
	s.requireError(s.do(http.MethodGet, "/schools", noOrg, nil), http.StatusForbidden, "FORBIDDEN")

	// Create school + class; conflicts and cross-org isolation.
	var school map[string]any
	r := s.do(http.MethodPost, "/schools", owner, map[string]any{"name": "  SMA Setting  ", "code": "SMA1"})
	s.requireStatus(r, http.StatusCreated)
	_ = r
	school = r.asMap(t)
	schoolID := school["id"].(string)
	admin := ssToken(ssAdmin, ssOrg, []string{"admin"}, []string{schoolID})
	teacher := ssToken(ssTeacher, ssOrg, []string{"teacher"}, []string{schoolID})
	teacher2 := ssToken(ssTeacher2, ssOrg, []string{"teacher"}, []string{schoolID})
	if school["name"] != "SMA Setting" || school["org_id"] != ssOrg {
		t.Fatalf("created school = %v", school)
	}
	s.requireError(s.do(http.MethodPost, "/schools", owner, map[string]any{"name": "Dup", "code": "sma1"}),
		http.StatusConflict, "CONFLICT")
	s.requireError(s.do(http.MethodPost, "/schools", owner, map[string]any{"name": "  "}),
		http.StatusBadRequest, "VALIDATION_FAILED")
	s.requireError(s.do(http.MethodPost, "/schools", teacher, map[string]any{"name": "No Perm"}),
		http.StatusForbidden, "FORBIDDEN")
	s.requireError(s.do(http.MethodGet, "/schools/"+schoolID, outsider, nil), http.StatusNotFound, "NOT_FOUND")
	s.requireError(s.do(http.MethodGet, "/schools/"+schoolID, noOrg, nil), http.StatusForbidden, "FORBIDDEN")

	// Admin scoped to ssSchool cannot read a second school.
	var school2 map[string]any
	r = s.do(http.MethodPost, "/schools", owner, map[string]any{"name": "SMA Dua", "code": "SMA2"})
	s.requireStatus(r, http.StatusCreated)
	school2 = r.asMap(t)
	school2ID := school2["id"].(string)
	s.requireError(s.do(http.MethodGet, "/schools/"+school2ID, admin, nil), http.StatusForbidden, "FORBIDDEN")

	// Classes.
	r = s.do(http.MethodPost, "/classes", admin, map[string]any{
		"school_id": schoolID, "name": "7A", "homeroom_teacher_id": ssTeacher,
	})
	s.requireStatus(r, http.StatusCreated)
	cls := r.asMap(t)
	classID := cls["id"].(string)
	if cls["school_id"] != schoolID || cls["homeroom_teacher_id"] != ssTeacher {
		t.Fatalf("created class = %v", cls)
	}
	r = s.do(http.MethodGet, "/classes?school_id="+schoolID, admin, nil)
	s.requireStatus(r, http.StatusOK)
	if items := r.asMap(t)["items"].([]any); len(items) != 1 {
		t.Fatalf("classes = %v", items)
	}
	r = s.do(http.MethodGet, "/classes/"+classID, teacher, nil)
	s.requireStatus(r, http.StatusOK)
	s.requireError(s.do(http.MethodGet, "/classes/"+classID, outsider, nil), http.StatusNotFound, "NOT_FOUND")

	// Geofence: admin sets school geofence, validation errors.
	r = s.do(http.MethodPut, "/school-settings/geofence/"+schoolID, admin, map[string]any{
		"latitude": -6.2, "longitude": 106.8, "radius_m": 200,
	})
	s.requireStatus(r, http.StatusOK)
	geo := r.asMap(t)
	if geo["school_id"] != schoolID || geo["radius_m"].(float64) != 200 {
		t.Fatalf("geofence = %v", geo)
	}
	s.requireError(s.do(http.MethodPut, "/school-settings/geofence/"+schoolID, admin, map[string]any{
		"latitude": -6.2,
	}), http.StatusBadRequest, "BAD_REQUEST")
	s.requireError(s.do(http.MethodPut, "/school-settings/geofence/"+schoolID, admin, map[string]any{
		"latitude": 91, "longitude": 106.8,
	}), http.StatusBadRequest, "BAD_REQUEST")
	s.requireError(s.do(http.MethodPut, "/school-settings/geofence/"+schoolID, admin, map[string]any{
		"latitude": -6.2, "longitude": 106.8, "radius_m": 9,
	}), http.StatusBadRequest, "BAD_REQUEST")
	s.requireError(s.do(http.MethodPut, "/school-settings/geofence/"+schoolID, teacher, map[string]any{
		"latitude": -6.2, "longitude": 106.8, "radius_m": 200,
	}), http.StatusForbidden, "FORBIDDEN")

	// Teacher (homeroom) can read geofence and set class geofence.
	r = s.do(http.MethodGet, "/school-settings/geofence/"+schoolID, teacher, nil)
	s.requireStatus(r, http.StatusOK)
	s.requireError(s.do(http.MethodGet, "/school-settings/geofence/"+schoolID, teacher2, nil),
		http.StatusForbidden, "FORBIDDEN")
	r = s.do(http.MethodPut, "/school-settings/classes/"+classID+"/geofence", teacher, map[string]any{
		"room_name": " Lab ", "latitude": -6.21, "longitude": 106.81, "radius_m": 100,
	})
	s.requireStatus(r, http.StatusOK)
	clsGeo := r.asMap(t)
	if clsGeo["room_name"] != "Lab" || clsGeo["radius_m"].(float64) != 100 {
		t.Fatalf("class geofence = %v", clsGeo)
	}
	r = s.do(http.MethodGet, "/school-settings/geofence/"+schoolID, admin, nil)
	s.requireStatus(r, http.StatusOK)
	classes := r.asMap(t)["classes"].([]any)
	if len(classes) != 1 || classes[0].(map[string]any)["room_name"] != "Lab" {
		t.Fatalf("geofence classes = %v", classes)
	}
	s.requireError(s.do(http.MethodPut, "/school-settings/classes/"+classID+"/geofence", teacher, map[string]any{
		"radius_m": 5001,
	}), http.StatusBadRequest, "BAD_REQUEST")

	// Config registry + effective resolution with org and school overrides.
	r = s.do(http.MethodGet, "/school-settings/config?school_id="+schoolID, admin, nil)
	s.requireStatus(r, http.StatusOK)
	configItems := r.asMap(t)["items"].([]any)
	foundVoice := false
	foundGeo := false
	for _, raw := range configItems {
		item := raw.(map[string]any)
		switch item["key"] {
		case "attendance.voice_enabled":
			foundVoice = true
			if item["value"] != false || item["scope"] != "default" || item["value_type"] != "bool" {
				t.Fatalf("voice config default = %v", item)
			}
		case "attendance.geofence_enabled":
			foundGeo = true
			if item["value"] != true {
				t.Fatalf("geofence config default = %v", item)
			}
		}
	}
	if !foundVoice || !foundGeo {
		t.Fatalf("missing attendance config keys in %d items", len(configItems))
	}

	// Validation and permissions on config overrides.
	s.requireError(s.do(http.MethodPut, "/school-settings/config/unknown.key", admin, map[string]any{
		"value": true, "scope": "school", "school_id": schoolID,
	}), http.StatusNotFound, "NOT_FOUND")
	s.requireError(s.do(http.MethodPut, "/school-settings/config/attendance.checkin_window_minutes", admin, map[string]any{
		"value": 0, "scope": "school", "school_id": schoolID,
	}), http.StatusBadRequest, "BAD_REQUEST")
	s.requireError(s.do(http.MethodPut, "/school-settings/config/attendance.checkin_window_minutes", admin, map[string]any{
		"value": "abc", "scope": "school", "school_id": schoolID,
	}), http.StatusBadRequest, "BAD_REQUEST")
	s.requireError(s.do(http.MethodPut, "/school-settings/config/org.branding_scope", admin, map[string]any{
		"value": "school", "scope": "school", "school_id": schoolID,
	}), http.StatusBadRequest, "BAD_REQUEST")
	s.requireError(s.do(http.MethodPut, "/school-settings/config/attendance.voice_enabled", admin, map[string]any{
		"value": true, "scope": "school",
	}), http.StatusBadRequest, "BAD_REQUEST")
	s.requireError(s.do(http.MethodPut, "/school-settings/config/attendance.voice_enabled", teacher, map[string]any{
		"value": true, "scope": "school", "school_id": schoolID,
	}), http.StatusForbidden, "FORBIDDEN")

	// Org override makes voice_enabled true by default; school override flips to false.
	r = s.do(http.MethodPut, "/school-settings/config/attendance.voice_enabled", owner, map[string]any{
		"value": true, "scope": "organization",
	})
	s.requireStatus(r, http.StatusOK)
	if r.asMap(t)["scope"] != "organization" || r.asMap(t)["value"] != true {
		t.Fatalf("org override = %v", r.asMap(t))
	}
	r = s.do(http.MethodGet, "/school-settings/config?school_id="+schoolID, admin, nil)
	s.requireStatus(r, http.StatusOK)
	if v := configValue(t, r.asMap(t)["items"].([]any), "attendance.voice_enabled"); v["value"] != true || v["scope"] != "organization" {
		t.Fatalf("org effective = %v", v)
	}
	r = s.do(http.MethodPut, "/school-settings/config/attendance.voice_enabled", admin, map[string]any{
		"value": false, "scope": "school", "school_id": schoolID,
	})
	s.requireStatus(r, http.StatusOK)
	r = s.do(http.MethodGet, "/school-settings/config?school_id="+schoolID, admin, nil)
	s.requireStatus(r, http.StatusOK)
	if v := configValue(t, r.asMap(t)["items"].([]any), "attendance.voice_enabled"); v["value"] != false || v["scope"] != "school" {
		t.Fatalf("school effective = %v", v)
	}
	// Second school still sees organization value.
	r = s.do(http.MethodGet, "/school-settings/config?school_id="+school2ID, owner, nil)
	s.requireStatus(r, http.StatusOK)
	if v := configValue(t, r.asMap(t)["items"].([]any), "attendance.voice_enabled"); v["value"] != true || v["scope"] != "organization" {
		t.Fatalf("second school effective = %v", v)
	}
	// Numeric coercion (string "45" -> int 45) and range validation.
	r = s.do(http.MethodPut, "/school-settings/config/attendance.checkin_window_minutes", admin, map[string]any{
		"value": "45", "scope": "school", "school_id": schoolID,
	})
	s.requireStatus(r, http.StatusOK)
	if r.asMap(t)["value"].(float64) != 45 {
		t.Fatalf("int coercion = %v", r.asMap(t))
	}

	// Voice consent status + recording by admin and homeroom teacher.
	r = s.do(http.MethodGet, "/school-settings/voice-consent/"+schoolID, admin, nil)
	s.requireStatus(r, http.StatusOK)
	if r.asMap(t)["consented"] != false {
		t.Fatalf("voice consent initial = %v", r.asMap(t))
	}
	s.requireError(s.do(http.MethodGet, "/school-settings/voice-consent/"+schoolID, teacher2, nil),
		http.StatusForbidden, "FORBIDDEN")
	r = s.do(http.MethodPost, "/school-settings/voice-consent/"+schoolID, teacher, map[string]any{"policy_version": "v1"})
	s.requireStatus(r, http.StatusCreated)
	vc := r.asMap(t)
	if vc["consented"] != true || vc["policy_version"] != "v1" || vc["accepted_at"] == nil {
		t.Fatalf("recorded voice consent = %v", vc)
	}
	r = s.do(http.MethodGet, "/school-settings/voice-consent/"+schoolID, admin, nil)
	s.requireStatus(r, http.StatusOK)
	if r.asMap(t)["consented"] != true || r.asMap(t)["policy_version"] != "v1" {
		t.Fatalf("voice consent latest = %v", r.asMap(t))
	}

	// Generic consent (no auth role restriction beyond valid token).
	r = s.do(http.MethodPost, "/school-settings/consents", teacher, map[string]any{
		"consent_type": "parental_consent", "policy_version": "v2",
	})
	s.requireStatus(r, http.StatusOK)
	if r.asMap(t)["ok"] != true {
		t.Fatalf("record consent = %v", r.asMap(t))
	}
	s.requireError(s.do(http.MethodPost, "/school-settings/consents", teacher, map[string]any{
		"consent_type": "parental_consent", "policy_version": "v2", "student_id": "bad",
	}), http.StatusBadRequest, "VALIDATION_FAILED")

	// Consent overview: school filter shows school voice record; all shows unbound too.
	r = s.do(http.MethodGet, "/school-settings/consent-overview?school_id="+schoolID, admin, nil)
	s.requireStatus(r, http.StatusOK)
	ov := r.asMap(t)
	if ov["total_records"].(float64) != 1 {
		t.Fatalf("overview school total = %v", ov)
	}
	statuses := ov["schools"].([]any)
	if len(statuses) != 1 {
		t.Fatalf("overview schools = %v", statuses)
	}
	status := statuses[0].(map[string]any)
	if status["consented"] != true || status["policy_version"] != "v1" || status["record_count"].(float64) != 1 {
		t.Fatalf("overview school status = %v", status)
	}
	policies := ov["active_policies"].([]any)
	if len(policies) != 1 || policies[0].(map[string]any)["consent_type"] != "attendance_voice_policy" {
		t.Fatalf("overview active policies = %v", policies)
	}
	records := ov["records"].([]any)
	if len(records) != 1 || records[0].(map[string]any)["school_id"] != schoolID {
		t.Fatalf("overview records = %v", records)
	}

	r = s.do(http.MethodGet, "/school-settings/consent-overview", owner, nil)
	s.requireStatus(r, http.StatusOK)
	ovAll := r.asMap(t)
	if ovAll["total_records"].(float64) < 2 {
		t.Fatalf("overview all total = %v", ovAll)
	}
	if len(ovAll["active_policies"].([]any)) < 2 {
		t.Fatalf("overview all policies = %v", ovAll["active_policies"])
	}
	if len(ovAll["schools"].([]any)) < 2 {
		t.Fatalf("overview all schools = %v", ovAll["schools"])
	}
	s.requireError(s.do(http.MethodGet, "/school-settings/consent-overview", teacher, nil),
		http.StatusForbidden, "FORBIDDEN")
	s.requireError(s.do(http.MethodGet, "/school-settings/consent-overview?school_id="+school2ID, admin, nil),
		http.StatusForbidden, "FORBIDDEN")
}

func configValue(t *testing.T, items []any, key string) map[string]any {
	t.Helper()
	for _, raw := range items {
		item := raw.(map[string]any)
		if item["key"] == key {
			return item
		}
	}
	t.Fatalf("config key %s not found", key)
	return nil
}
