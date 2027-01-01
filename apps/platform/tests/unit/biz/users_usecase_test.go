package biz_test

import (
	"context"
	"strings"
	"testing"

	"github.com/edulink/platform/internal/feature/users/biz"
)

func TestUsersCreateNormalizesAndValidates(t *testing.T) {
	uc, _ := newUsersUsecase()
	ctx := context.Background()

	user, err := uc.Create(ctx, biz.CreateInput{
		Email:    "  Admin@Example.COM ",
		FullName: "  Budi Santoso ",
		Phone:    "081200000001",
		PhotoURL: "https://cdn.example/photo.png",
		Roles:    []string{" Admin ", "admin", "IT", "  "},
	})
	if err != nil {
		t.Fatalf("create user: %v", err)
	}
	if user.Email != "admin@example.com" || user.FullName != "Budi Santoso" {
		t.Fatalf("normalization failed: %+v", user)
	}
	if len(user.Roles) != 2 || user.Roles[0] != "admin" || user.Roles[1] != "it" {
		t.Fatalf("roles = %+v, want [admin it]", user.Roles)
	}
	if !user.IsActive || user.CreatedAt.IsZero() || user.UpdatedAt.IsZero() {
		t.Fatalf("unexpected defaults: %+v", user)
	}
	if len(user.ID) != 36 {
		t.Fatalf("id = %q, want uuid", user.ID)
	}

	_, err = uc.Create(ctx, biz.CreateInput{Email: "ADMIN@example.com", FullName: "Duplicate"})
	requireAppError(t, err, 409, "CONFLICT")

	_, err = uc.Create(ctx, biz.CreateInput{Email: "invalid", FullName: "X"})
	requireAppError(t, err, 400, "VALIDATION_FAILED")

	_, err = uc.Create(ctx, biz.CreateInput{Email: "a@b.id", FullName: "   "})
	requireAppError(t, err, 400, "VALIDATION_FAILED")

	_, err = uc.Create(ctx, biz.CreateInput{
		Email: "a@b.id", FullName: "Valid", Phone: strings.Repeat("1", 31),
	})
	requireAppError(t, err, 400, "VALIDATION_FAILED")

	_, err = uc.Create(ctx, biz.CreateInput{
		Email: "a@b.id", FullName: "Valid", Roles: []string{strings.Repeat("r", 31)},
	})
	requireAppError(t, err, 400, "VALIDATION_FAILED")
}

func TestUsersGetListUpdateDelete(t *testing.T) {
	uc, _ := newUsersUsecase()
	ctx := context.Background()
	first := mustCreateUser(t, uc, "first@example.com")
	second := mustCreateUser(t, uc, "second@example.com")

	got, err := uc.Get(ctx, first.ID)
	if err != nil || got.Email != "first@example.com" {
		t.Fatalf("Get = %+v, %v", got, err)
	}
	_, err = uc.Get(ctx, "not-a-uuid")
	requireAppError(t, err, 400, "VALIDATION_FAILED")
	_, err = uc.Get(ctx, "11111111-1111-4111-8111-111111111111")
	requireAppError(t, err, 404, "NOT_FOUND")

	list, err := uc.List(ctx, biz.ListInput{Search: "second", Page: 1, PageSize: 10})
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if list.Total != 1 || len(list.Items) != 1 || list.Items[0].ID != second.ID {
		t.Fatalf("List search = %+v", list)
	}
	page, err := uc.List(ctx, biz.ListInput{Page: 1, PageSize: 1})
	if err != nil {
		t.Fatalf("List page: %v", err)
	}
	if page.Total != 2 || len(page.Items) != 1 || page.PageSize != 1 {
		t.Fatalf("List pagination = %+v", page)
	}
	_, err = uc.List(ctx, biz.ListInput{Search: strings.Repeat("x", 101)})
	requireAppError(t, err, 400, "VALIDATION_FAILED")

	updated, err := uc.Update(ctx, biz.UpdateInput{
		ID:       first.ID,
		Email:    "First@Example.com",
		FullName: "First Updated",
		Phone:    "08123",
		Roles:    []string{"Owner"},
		IsActive: false,
	})
	if err != nil {
		t.Fatalf("Update: %v", err)
	}
	if updated.FullName != "First Updated" || updated.IsActive || len(updated.Roles) != 1 || updated.Roles[0] != "owner" {
		t.Fatalf("updated = %+v", updated)
	}
	_, err = uc.Update(ctx, biz.UpdateInput{
		ID: first.ID, Email: second.Email, FullName: "Conflict", IsActive: true,
	})
	requireAppError(t, err, 409, "CONFLICT")

	if err := uc.Delete(ctx, first.ID); err != nil {
		t.Fatalf("Delete: %v", err)
	}
	_, err = uc.Get(ctx, first.ID)
	requireAppError(t, err, 404, "NOT_FOUND")
	err = uc.Delete(ctx, first.ID)
	requireAppError(t, err, 404, "NOT_FOUND")

	exists, err := uc.Exists(ctx, first.ID)
	if err != nil || exists {
		t.Fatalf("Exists deleted = %v, %v", exists, err)
	}
	exists, err = uc.Exists(ctx, second.ID)
	if err != nil || !exists {
		t.Fatalf("Exists second = %v, %v", exists, err)
	}
}
