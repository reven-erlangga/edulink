package biz_test

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	settingsbiz "github.com/edulink/platform/internal/feature/settings/biz"
	settingsdata "github.com/edulink/platform/internal/feature/settings/data"
	usersbiz "github.com/edulink/platform/internal/feature/users/biz"
	usersdata "github.com/edulink/platform/internal/feature/users/data"
	"github.com/edulink/platform/internal/shared/repoerr"
)

func TestMemorySettingsRepositoryClonesStoredValues(t *testing.T) {
	ctx := context.Background()
	repo := settingsdata.NewMemoryRepository()
	uc := settingsbiz.NewUsecase(repo)
	created, err := uc.Create(ctx, settingsbiz.CreateInput{
		Key: "platform.features", Name: "Fitur",
		Description: map[string]string{"id": "Daftar fitur"},
		Value:       json.RawMessage(`{"attendance":true}`), Type: "json",
	})
	if err != nil {
		t.Fatalf("create setting: %v", err)
	}
	got, err := repo.GetByKey(ctx, created.Key)
	if err != nil {
		t.Fatalf("get setting: %v", err)
	}
	got.Description["id"] = "mutated"
	got.Value[0] = '['
	fresh, err := repo.GetByKey(ctx, created.Key)
	if err != nil {
		t.Fatalf("get fresh setting: %v", err)
	}
	if fresh.Description["id"] != "Daftar fitur" {
		t.Fatalf("description mutated through alias: %+v", fresh.Description)
	}
	if string(fresh.Value) != `{"attendance":true}` {
		t.Fatalf("value mutated through alias: %s", fresh.Value)
	}
}

func TestMemoryUserRepositoryErrors(t *testing.T) {
	ctx := context.Background()
	repo := usersdata.NewMemoryRepository()
	if _, err := repo.GetByID(ctx, "11111111-1111-4111-8111-111111111111"); !errors.Is(err, repoerr.ErrNotFound) {
		t.Fatalf("GetByID missing err = %v, want ErrNotFound", err)
	}
	first := &usersbiz.User{ID: "11111111-1111-4111-8111-111111111111", Email: "a@example.com"}
	if err := repo.Create(ctx, first); err != nil {
		t.Fatalf("create first: %v", err)
	}
	duplicate := &usersbiz.User{ID: "22222222-2222-4222-8222-222222222222", Email: "A@Example.com"}
	if err := repo.Create(ctx, duplicate); !errors.Is(err, repoerr.ErrConflict) {
		t.Fatalf("duplicate email err = %v, want ErrConflict", err)
	}
	if err := repo.Delete(ctx, "22222222-2222-4222-8222-222222222222"); !errors.Is(err, repoerr.ErrNotFound) {
		t.Fatalf("delete missing err = %v, want ErrNotFound", err)
	}
	if err := repo.Update(ctx, duplicate); !errors.Is(err, repoerr.ErrNotFound) {
		t.Fatalf("update missing err = %v, want ErrNotFound", err)
	}
}
