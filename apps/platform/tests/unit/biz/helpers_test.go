package biz_test

import (
	"context"
	"errors"
	"testing"

	"github.com/edulink/platform/internal/feature/users/biz"
	"github.com/edulink/platform/internal/feature/users/data"
	"github.com/edulink/platform/internal/shared/apperr"
)

func newUsersUsecase() (*biz.Usecase, *data.MemoryRepository) {
	repo := data.NewMemoryRepository()
	return biz.NewUsecase(repo), repo
}

func mustCreateUser(t *testing.T, uc *biz.Usecase, email string) *biz.User {
	t.Helper()
	user, err := uc.Create(context.Background(), biz.CreateInput{
		Email:    email,
		FullName: "Test User",
		Roles:    []string{"admin"},
	})
	if err != nil {
		t.Fatalf("create user %s: %v", email, err)
	}
	return user
}

func requireAppError(t *testing.T, err error, status int, code string) {
	t.Helper()
	if err == nil {
		t.Fatalf("expected app error status=%d code=%s, got nil", status, code)
	}
	var appErr *apperr.Error
	if !errors.As(err, &appErr) {
		t.Fatalf("expected app error, got %T: %v", err, err)
	}
	if appErr.Status != status || (code != "" && appErr.Code != code) {
		t.Fatalf("app error = status %d code %s (%s), want status %d code %s",
			appErr.Status, appErr.Code, appErr.Message, status, code)
	}
}
