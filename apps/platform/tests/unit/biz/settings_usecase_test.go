package biz_test

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/edulink/platform/internal/feature/settings/biz"
	settingsdata "github.com/edulink/platform/internal/feature/settings/data"
)

func TestSettingsCreateValidateAndTypes(t *testing.T) {
	ctx := context.Background()
	uc := biz.NewUsecase(settingsdata.NewMemoryRepository())

	setting, err := uc.Create(ctx, biz.CreateInput{
		Key: "platform.name", Name: "  Nama Platform ",
		Description: map[string]string{" ID ": " Nama platform ", "en": "Platform name"},
		Value:       json.RawMessage(`"EduLink"`), Type: " STRING ",
	})
	if err != nil {
		t.Fatalf("create setting: %v", err)
	}
	if setting.Key != "platform.name" || setting.Name != "Nama Platform" || setting.Type != "string" {
		t.Fatalf("setting = %+v", setting)
	}
	if setting.Module != "core" {
		t.Fatalf("default module = %q, want core", setting.Module)
	}
	if setting.Description["id"] != "Nama platform" || setting.Description["en"] != "Platform name" {
		t.Fatalf("description = %+v", setting.Description)
	}
	if string(setting.Value) != `"EduLink"` {
		t.Fatalf("value = %s", setting.Value)
	}

	_, err = uc.Create(ctx, biz.CreateInput{
		Key: "platform.name", Name: "Duplicate", Value: json.RawMessage(`"x"`), Type: "string",
	})
	requireAppError(t, err, 409, "CONFLICT")

	for _, key := range []string{"", "Platform.Name", "1platform", "platform name", strings.Repeat("a", 101)} {
		_, err = uc.Create(ctx, biz.CreateInput{
			Key: key, Name: "X", Value: json.RawMessage(`"x"`), Type: "string",
		})
		requireAppError(t, err, 400, "VALIDATION_FAILED")
	}
	_, err = uc.Create(ctx, biz.CreateInput{
		Key: "k", Name: " ", Value: json.RawMessage(`"x"`), Type: "string",
	})
	requireAppError(t, err, 400, "VALIDATION_FAILED")
	_, err = uc.Create(ctx, biz.CreateInput{
		Key: "k", Name: "X", Description: map[string]string{" ": "x"},
		Value: json.RawMessage(`"x"`), Type: "string",
	})
	requireAppError(t, err, 400, "VALIDATION_FAILED")
	_, err = uc.Create(ctx, biz.CreateInput{
		Key: "k", Name: "X", Description: map[string]string{"en": strings.Repeat("x", 1001)},
		Value: json.RawMessage(`"x"`), Type: "string",
	})
	requireAppError(t, err, 400, "VALIDATION_FAILED")
	_, err = uc.Create(ctx, biz.CreateInput{
		Key: "k", Name: "X", Value: json.RawMessage(`"x"`), Type: "date",
	})
	requireAppError(t, err, 400, "VALIDATION_FAILED")
	for _, module := range []string{"Core", "core module", strings.Repeat("a", 51)} {
		_, err = uc.Create(ctx, biz.CreateInput{
			Key: "k", Module: module, Name: "X", Value: json.RawMessage(`"x"`), Type: "string",
		})
		requireAppError(t, err, 400, "VALIDATION_FAILED")
	}
	scoped, err := uc.Create(ctx, biz.CreateInput{
		Key: "scoped.setting", Module: "  academic ", Name: "Scoped",
		Value: json.RawMessage(`"x"`), Type: "string",
	})
	if err != nil || scoped.Module != "academic" {
		t.Fatalf("scoped setting = %+v, %v", scoped, err)
	}

	validCases := []struct {
		name       string
		typ        string
		value      string
		wantPrefix bool
	}{
		{"json-object", "json", `{"enabled":true}`, true},
		{"json-array", "json", `[1,2]`, true},
		{"int", "int", `42`, true},
		{"int-negative", "int", `-7`, true},
		{"float-integral", "float", `42`, true},
		{"float-decimal", "float", `4.25`, true},
		{"bool-true", "bool", `true`, true},
		{"bool-false", "bool", `false`, true},
		{"text", "text", `"halo"`, true},
		{"string", "string", `"halo"`, true},
	}
	for i, tc := range validCases {
		key := "valid" + string(rune('a'+i))
		_, err := uc.Create(ctx, biz.CreateInput{
			Key: key, Name: tc.name, Value: json.RawMessage(tc.value), Type: tc.typ,
		})
		if err != nil {
			t.Fatalf("valid case %s rejected: %v", tc.name, err)
		}
	}

	invalidCases := []struct {
		name  string
		typ   string
		value string
	}{
		{"int-float", "int", `4.5`},
		{"int-string", "int", `"42"`},
		{"float-string", "float", `"4.5"`},
		{"bool-string", "bool", `"true"`},
		{"bool-number", "bool", `1`},
		{"text-number", "text", `123`},
		{"string-object", "string", `{}`},
		{"null-all", "json", `null`},
		{"null-string", "string", `null`},
		{"empty-value", "string", ``},
		{"malformed-json", "json", `{`},
	}
	for i, tc := range invalidCases {
		_, err := uc.Create(ctx, biz.CreateInput{
			Key: "invalid" + string(rune('a'+i)), Name: tc.name,
			Value: json.RawMessage(tc.value), Type: tc.typ,
		})
		requireAppError(t, err, 400, "VALIDATION_FAILED")
	}
}

func TestSettingsGetListUpdateDelete(t *testing.T) {
	ctx := context.Background()
	uc := biz.NewUsecase(settingsdata.NewMemoryRepository())
	_, err := uc.Create(ctx, biz.CreateInput{
		Key: "portal.max_operators", Name: "Batas Operator", Description: map[string]string{"id": "Batas"},
		Value: json.RawMessage(`25`), Type: "int",
	})
	if err != nil {
		t.Fatalf("create setting: %v", err)
	}
	_, err = uc.Create(ctx, biz.CreateInput{
		Key: "platform.maintenance", Name: "Mode Maintenance",
		Value: json.RawMessage(`false`), Type: "bool",
	})
	if err != nil {
		t.Fatalf("create second setting: %v", err)
	}

	got, err := uc.Get(ctx, "portal.max_operators")
	if err != nil || got.Name != "Batas Operator" || string(got.Value) != "25" {
		t.Fatalf("Get = %+v, %v", got, err)
	}
	_, err = uc.Get(ctx, "Portal.Max")
	requireAppError(t, err, 400, "VALIDATION_FAILED")
	_, err = uc.Get(ctx, "missing.key")
	requireAppError(t, err, 404, "NOT_FOUND")

	list, err := uc.List(ctx, biz.ListInput{Search: "maintenance", Page: 1, PageSize: 10})
	if err != nil || list.Total != 1 || list.Items[0].Key != "platform.maintenance" {
		t.Fatalf("List = %+v, %v", list, err)
	}
	_, err = uc.List(ctx, biz.ListInput{Search: strings.Repeat("x", 101)})
	requireAppError(t, err, 400, "VALIDATION_FAILED")

	updated, err := uc.Update(ctx, biz.UpdateInput{
		Key: "portal.max_operators", Name: "Batas Operator Portal",
		Description: map[string]string{"en": "Operator limit"},
		Value:       json.RawMessage(`50`), Type: "int",
	})
	if err != nil {
		t.Fatalf("Update: %v", err)
	}
	if updated.Name != "Batas Operator Portal" || string(updated.Value) != "50" || updated.Module != "core" {
		t.Fatalf("updated setting = %+v", updated)
	}
	updated, err = uc.Update(ctx, biz.UpdateInput{
		Key: "portal.max_operators", Module: "billing", Name: "Batas Operator Portal",
		Value: json.RawMessage(`50`), Type: "int",
	})
	if err != nil || updated.Module != "billing" {
		t.Fatalf("updated module = %+v, %v", updated, err)
	}
	_, err = uc.Update(ctx, biz.UpdateInput{
		Key: "missing.key", Name: "X", Value: json.RawMessage(`1`), Type: "int",
	})
	requireAppError(t, err, 404, "NOT_FOUND")
	_, err = uc.Update(ctx, biz.UpdateInput{
		Key: "portal.max_operators", Name: "X", Value: json.RawMessage(`"bad"`), Type: "int",
	})
	requireAppError(t, err, 400, "VALIDATION_FAILED")

	if err := uc.Delete(ctx, "portal.max_operators"); err != nil {
		t.Fatalf("Delete: %v", err)
	}
	_, err = uc.Get(ctx, "portal.max_operators")
	requireAppError(t, err, 404, "NOT_FOUND")
	err = uc.Delete(ctx, "portal.max_operators")
	requireAppError(t, err, 404, "NOT_FOUND")
	err = uc.Delete(ctx, "Bad.Key")
	requireAppError(t, err, 400, "VALIDATION_FAILED")
}
