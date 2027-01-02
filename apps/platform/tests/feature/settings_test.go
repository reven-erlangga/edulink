package feature_test

import (
	"net/http"
	"testing"

	"google.golang.org/grpc/codes"
	"google.golang.org/protobuf/types/known/structpb"

	platformv1 "github.com/edulink/platform/gen/platform/v1"
	"github.com/edulink/platform/tests/testutil"
)

func TestSettingsHTTPCRUDAndTypedValues(t *testing.T) {
	s := newStack(t)
	token := testutil.AccessToken(operatorID)

	// Create string setting with localized description.
	var created platformv1.CreateSettingResponse
	r := s.do(http.MethodPost, "/settings", token, map[string]any{
		"key":         "platform.name",
		"module":      "core",
		"name":        "  Nama Platform ",
		"description": map[string]string{"id": "Nama platform", "en": "Platform name"},
		"value":       "EduLink",
		"type":        "SETTING_TYPE_STRING",
	})
	s.requireStatus(r, http.StatusCreated)
	r.decode(t, &created)
	setting := created.Setting
	if setting.Key != "platform.name" || setting.Name != "Nama Platform" ||
		setting.Type != platformv1.SettingType_SETTING_TYPE_STRING {
		t.Fatalf("created setting = %+v", setting)
	}
	if setting.Module != "core" {
		t.Fatalf("created setting module = %q, want core", setting.Module)
	}
	if setting.Description["id"] != "Nama platform" || setting.Description["en"] != "Platform name" {
		t.Fatalf("description = %+v", setting.Description)
	}
	if setting.Value.GetStringValue() != "EduLink" {
		t.Fatalf("value = %+v", setting.Value)
	}

	// Duplicate key.
	s.requireError(s.do(http.MethodPost, "/settings", token, map[string]any{
		"key": "platform.name", "name": "Dup", "value": "x", "type": "SETTING_TYPE_STRING",
	}), http.StatusConflict, "CONFLICT")

	// Validation: key format, name, invalid type and value mismatch.
	for _, key := range []string{"", "Platform.Name", "1platform", "platform name"} {
		s.requireError(s.do(http.MethodPost, "/settings", token, map[string]any{
			"key": key, "name": "X", "value": "x", "type": "SETTING_TYPE_STRING",
		}), http.StatusBadRequest, "VALIDATION_FAILED")
	}
	s.requireError(s.do(http.MethodPost, "/settings", token, map[string]any{
		"key": "k.name", "name": "  ", "value": "x", "type": "SETTING_TYPE_STRING",
	}), http.StatusBadRequest, "VALIDATION_FAILED")
	s.requireError(s.do(http.MethodPost, "/settings", token, map[string]any{
		"key": "k.name", "name": "X", "value": "x", "type": "SETTING_TYPE_UNKNOWN",
	}), http.StatusBadRequest, "VALIDATION_FAILED")
	s.requireError(s.do(http.MethodPost, "/settings", token, map[string]any{
		"key": "k.name", "name": "X", "value": "not-int", "type": "SETTING_TYPE_INT",
	}), http.StatusBadRequest, "VALIDATION_FAILED")
	s.requireError(s.do(http.MethodPost, "/settings", token, map[string]any{
		"key": "k.name", "name": "X", "value": 4.5, "type": "SETTING_TYPE_INT",
	}), http.StatusBadRequest, "VALIDATION_FAILED")
	s.requireError(s.do(http.MethodPost, "/settings", token, map[string]any{
		"key": "k.name", "name": "X", "value": "true", "type": "SETTING_TYPE_BOOL",
	}), http.StatusBadRequest, "VALIDATION_FAILED")
	s.requireError(s.do(http.MethodPost, "/settings", token, map[string]any{
		"key": "k.name", "name": "X", "value": map[string]any{"a": 1}, "type": "SETTING_TYPE_STRING",
	}), http.StatusBadRequest, "VALIDATION_FAILED")

	// Every supported type round-trips.
	typed := []struct {
		key   string
		typ   string
		value any
		want  platformv1.SettingType
	}{
		{"example.json", "SETTING_TYPE_JSON", map[string]any{"attendance": true}, platformv1.SettingType_SETTING_TYPE_JSON},
		{"example.int", "SETTING_TYPE_INT", 25, platformv1.SettingType_SETTING_TYPE_INT},
		{"example.float", "SETTING_TYPE_FLOAT", 4.5, platformv1.SettingType_SETTING_TYPE_FLOAT},
		{"example.bool", "SETTING_TYPE_BOOL", true, platformv1.SettingType_SETTING_TYPE_BOOL},
		{"example.text", "SETTING_TYPE_TEXT", "teks", platformv1.SettingType_SETTING_TYPE_TEXT},
		{"example.string", "SETTING_TYPE_STRING", "teks", platformv1.SettingType_SETTING_TYPE_STRING},
	}
	for _, tc := range typed {
		var resp platformv1.CreateSettingResponse
		r := s.do(http.MethodPost, "/settings", token, map[string]any{
			"key": tc.key, "name": "Nama " + tc.key, "value": tc.value, "type": tc.typ,
		})
		s.requireStatus(r, http.StatusCreated)
		r.decode(t, &resp)
		if resp.Setting.Type != tc.want || resp.Setting.Key != tc.key {
			t.Fatalf("typed create %s = %+v", tc.key, resp.Setting)
		}
	}

	// Get by key.
	var got platformv1.GetSettingResponse
	r = s.do(http.MethodGet, "/settings/example.int", token, nil)
	s.requireStatus(r, http.StatusOK)
	r.decode(t, &got)
	if got.Setting.Value.GetNumberValue() != 25 {
		t.Fatalf("GetSetting int value = %+v", got.Setting.Value)
	}
	s.requireError(s.do(http.MethodGet, "/settings/Bad.Key", token, nil), http.StatusBadRequest, "VALIDATION_FAILED")
	s.requireError(s.do(http.MethodGet, "/settings/missing.key", token, nil), http.StatusNotFound, "NOT_FOUND")

	// List with search + pagination.
	var list platformv1.ListSettingsResponse
	r = s.do(http.MethodGet, "/settings?search=example&page=1&page_size=2", token, nil)
	s.requireStatus(r, http.StatusOK)
	r.decode(t, &list)
	if list.Total != 6 || len(list.Items) != 2 || list.Page != 1 || list.PageSize != 2 {
		t.Fatalf("ListSettings = %+v", &list)
	}
	var searched platformv1.ListSettingsResponse
	r = s.do(http.MethodGet, "/settings?search=example.bool", token, nil)
	s.requireStatus(r, http.StatusOK)
	r.decode(t, &searched)
	if searched.Total != 1 || searched.Items[0].Key != "example.bool" {
		t.Fatalf("ListSettings search = %+v", &searched)
	}

	// Update.
	var updated platformv1.UpdateSettingResponse
	r = s.do(http.MethodPut, "/settings/example.int", token, map[string]any{
		"name":        "Batas Operator",
		"description": map[string]string{"id": "Batas operator"},
		"value":       50,
		"type":        "SETTING_TYPE_INT",
	})
	s.requireStatus(r, http.StatusOK)
	r.decode(t, &updated)
	if updated.Setting.Name != "Batas Operator" || updated.Setting.Value.GetNumberValue() != 50 ||
		updated.Setting.Description["id"] != "Batas operator" || updated.Setting.Module != "core" {
		t.Fatalf("updated setting = %+v", updated.Setting)
	}
	s.requireError(s.do(http.MethodPut, "/settings/example.int", token, map[string]any{
		"name": "X", "value": "bad", "type": "SETTING_TYPE_INT",
	}), http.StatusBadRequest, "VALIDATION_FAILED")
	s.requireError(s.do(http.MethodPut, "/settings/missing.key", token, map[string]any{
		"name": "X", "value": 1, "type": "SETTING_TYPE_INT",
	}), http.StatusNotFound, "NOT_FOUND")

	// Delete.
	var deleted platformv1.DeleteSettingResponse
	r = s.do(http.MethodDelete, "/settings/example.int", token, nil)
	s.requireStatus(r, http.StatusOK)
	r.decode(t, &deleted)
	if deleted.Key != "example.int" {
		t.Fatalf("deleted key = %q", deleted.Key)
	}
	s.requireError(s.do(http.MethodGet, "/settings/example.int", token, nil), http.StatusNotFound, "NOT_FOUND")
	s.requireError(s.do(http.MethodDelete, "/settings/example.int", token, nil), http.StatusNotFound, "NOT_FOUND")
}

func TestSettingsGRPC(t *testing.T) {
	s := newStack(t)
	token := testutil.AccessToken(operatorID)

	boolValue, err := structpb.NewValue(true)
	if err != nil {
		t.Fatalf("new value: %v", err)
	}
	var created platformv1.CreateSettingResponse
	if err := s.grpcCall(token, grpcMethod("SettingService", "CreateSetting"),
		&platformv1.CreateSettingRequest{
			Key:         "platform.maintenance",
			Name:        "Mode Maintenance",
			Description: map[string]string{"id": "Mode pemeliharaan", "en": "Maintenance mode"},
			Value:       boolValue,
			Type:        platformv1.SettingType_SETTING_TYPE_BOOL,
		}, &created); err != nil {
		t.Fatalf("CreateSetting gRPC: %v", err)
	}
	if created.Setting.Value.GetBoolValue() != true ||
		created.Setting.Type != platformv1.SettingType_SETTING_TYPE_BOOL {
		t.Fatalf("created setting gRPC = %+v", created.Setting)
	}

	var got platformv1.GetSettingResponse
	if err := s.grpcCall(token, grpcMethod("SettingService", "GetSetting"),
		&platformv1.GetSettingRequest{Key: "platform.maintenance"}, &got); err != nil {
		t.Fatalf("GetSetting gRPC: %v", err)
	}
	if got.Setting.Description["en"] != "Maintenance mode" {
		t.Fatalf("GetSetting gRPC = %+v", got.Setting)
	}

	var list platformv1.ListSettingsResponse
	if err := s.grpcCall(token, grpcMethod("SettingService", "ListSettings"),
		&platformv1.ListSettingsRequest{Search: "maintenance", Page: 1, PageSize: 10}, &list); err != nil {
		t.Fatalf("ListSettings gRPC: %v", err)
	}
	if list.Total != 1 || len(list.Items) != 1 {
		t.Fatalf("ListSettings gRPC = %+v", &list)
	}

	jsonValue, err := structpb.NewValue(map[string]any{"enabled": true, "limit": 5})
	if err != nil {
		t.Fatalf("new json value: %v", err)
	}
	var updated platformv1.UpdateSettingResponse
	if err := s.grpcCall(token, grpcMethod("SettingService", "UpdateSetting"),
		&platformv1.UpdateSettingRequest{
			Key:   "platform.maintenance",
			Name:  "Fitur Platform",
			Value: jsonValue,
			Type:  platformv1.SettingType_SETTING_TYPE_JSON,
		}, &updated); err != nil {
		t.Fatalf("UpdateSetting gRPC: %v", err)
	}
	if updated.Setting.Type != platformv1.SettingType_SETTING_TYPE_JSON ||
		updated.Setting.Value.GetStructValue() == nil {
		t.Fatalf("UpdateSetting gRPC = %+v", updated.Setting)
	}

	invalidErr := s.grpcCall(token, grpcMethod("SettingService", "CreateSetting"),
		&platformv1.CreateSettingRequest{
			Key:   "platform.bad",
			Name:  "Bad",
			Value: structpb.NewStringValue("abc"),
			Type:  platformv1.SettingType_SETTING_TYPE_INT,
		}, &platformv1.CreateSettingResponse{})
	s.requireGRPCCode(invalidErr, codes.InvalidArgument)

	notFoundErr := s.grpcCall(token, grpcMethod("SettingService", "GetSetting"),
		&platformv1.GetSettingRequest{Key: "missing.key"}, &platformv1.GetSettingResponse{})
	s.requireGRPCCode(notFoundErr, codes.NotFound)

	var deleted platformv1.DeleteSettingResponse
	if err := s.grpcCall(token, grpcMethod("SettingService", "DeleteSetting"),
		&platformv1.DeleteSettingRequest{Key: "platform.maintenance"}, &deleted); err != nil {
		t.Fatalf("DeleteSetting gRPC: %v", err)
	}
	if deleted.Key != "platform.maintenance" {
		t.Fatalf("deleted key gRPC = %q", deleted.Key)
	}
}
