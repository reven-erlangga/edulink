package biz_test

import (
	"context"
	"strings"
	"testing"

	parentsbiz "github.com/edulink/platform/internal/feature/parents/biz"
	parentsdata "github.com/edulink/platform/internal/feature/parents/data"
	profilebiz "github.com/edulink/platform/internal/feature/profile/biz"
	staffbiz "github.com/edulink/platform/internal/feature/staff/biz"
	staffdata "github.com/edulink/platform/internal/feature/staff/data"
	studentsbiz "github.com/edulink/platform/internal/feature/students/biz"
	studentsdata "github.com/edulink/platform/internal/feature/students/data"
)

func TestProfileGetMeAndUpdate(t *testing.T) {
	ctx := context.Background()
	users, _ := newUsersUsecase()
	staffUC := staffbiz.NewUsecase(staffdata.NewMemoryRepository(), users)
	studentsUC := studentsbiz.NewUsecase(studentsdata.NewMemoryRepository(), users)
	parentsUC := parentsbiz.NewUsecase(parentsdata.NewMemoryRepository(), users)
	profileUC := profilebiz.NewUsecase(users, staffUC, studentsUC, parentsUC)

	user := mustCreateUser(t, users, "profile@example.com")
	profile, err := profileUC.GetMe(ctx, user.ID)
	if err != nil {
		t.Fatalf("GetMe: %v", err)
	}
	if profile.User.ID != user.ID || profile.Staff != nil || profile.Student != nil || profile.Parent != nil {
		t.Fatalf("initial profile = %+v", profile)
	}

	if _, err := staffUC.Create(ctx, staffbiz.CreateInput{UserID: user.ID, Position: "Guru"}); err != nil {
		t.Fatalf("create staff: %v", err)
	}
	if _, err := studentsUC.Create(ctx, studentsbiz.CreateInput{UserID: user.ID, NIS: "1001"}); err != nil {
		t.Fatalf("create student: %v", err)
	}
	if _, err := parentsUC.Create(ctx, parentsbiz.CreateInput{UserID: user.ID, Relationship: "father"}); err != nil {
		t.Fatalf("create parent: %v", err)
	}
	profile, err = profileUC.GetMe(ctx, user.ID)
	if err != nil {
		t.Fatalf("GetMe with relations: %v", err)
	}
	if profile.Staff == nil || profile.Student == nil || profile.Parent == nil {
		t.Fatalf("relations missing: %+v", profile)
	}

	updated, err := profileUC.UpdateProfile(ctx, user.ID, profilebiz.UpdateProfileInput{
		FullName: "  Nama Baru ", Phone: "08129999", PhotoURL: "https://cdn.example/a.png",
	})
	if err != nil {
		t.Fatalf("UpdateProfile: %v", err)
	}
	if updated.User.FullName != "Nama Baru" || updated.User.Phone != "08129999" ||
		updated.User.PhotoURL != "https://cdn.example/a.png" {
		t.Fatalf("updated user = %+v", updated.User)
	}
	if updated.User.Email != "profile@example.com" || len(updated.User.Roles) != 1 {
		t.Fatalf("email/roles changed unexpectedly: %+v", updated.User)
	}
	if updated.Staff == nil || updated.Student == nil || updated.Parent == nil {
		t.Fatalf("profile relations lost after update: %+v", updated)
	}

	partial, err := profileUC.UpdateProfile(ctx, user.ID, profilebiz.UpdateProfileInput{
		Phone: "08120000",
	})
	if err != nil {
		t.Fatalf("partial UpdateProfile: %v", err)
	}
	if partial.User.FullName != "Nama Baru" || partial.User.Phone != "08120000" ||
		partial.User.PhotoURL != "https://cdn.example/a.png" {
		t.Fatalf("partial update = %+v", partial.User)
	}

	_, err = profileUC.UpdateProfile(ctx, user.ID, profilebiz.UpdateProfileInput{
		FullName: strings.Repeat("x", 256),
	})
	requireAppError(t, err, 400, "VALIDATION_FAILED")
	_, err = profileUC.UpdateProfile(ctx, user.ID, profilebiz.UpdateProfileInput{
		Phone: strings.Repeat("1", 31),
	})
	requireAppError(t, err, 400, "VALIDATION_FAILED")
	_, err = profileUC.UpdateProfile(ctx, user.ID, profilebiz.UpdateProfileInput{
		PhotoURL: strings.Repeat("x", 501),
	})
	requireAppError(t, err, 400, "VALIDATION_FAILED")

	_, err = profileUC.GetMe(ctx, "bad")
	requireAppError(t, err, 401, "UNAUTHORIZED")
	_, err = profileUC.GetMe(ctx, "11111111-1111-4111-8111-111111111111")
	requireAppError(t, err, 404, "NOT_FOUND")
	_, err = profileUC.UpdateProfile(ctx, "11111111-1111-4111-8111-111111111111", profilebiz.UpdateProfileInput{FullName: "X"})
	requireAppError(t, err, 404, "NOT_FOUND")
}
