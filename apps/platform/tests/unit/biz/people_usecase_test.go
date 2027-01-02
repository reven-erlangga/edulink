package biz_test

import (
	"context"
	"testing"

	parentsbiz "github.com/edulink/platform/internal/feature/parents/biz"
	parentsdata "github.com/edulink/platform/internal/feature/parents/data"
	staffbiz "github.com/edulink/platform/internal/feature/staff/biz"
	staffdata "github.com/edulink/platform/internal/feature/staff/data"
	studentsbiz "github.com/edulink/platform/internal/feature/students/biz"
	studentsdata "github.com/edulink/platform/internal/feature/students/data"
)

func TestStaffUsecase(t *testing.T) {
	ctx := context.Background()
	users, _ := newUsersUsecase()
	user1 := mustCreateUser(t, users, "staff1@example.com")
	user2 := mustCreateUser(t, users, "staff2@example.com")
	uc := staffbiz.NewUsecase(staffdata.NewMemoryRepository(), users)

	_, err := uc.Create(ctx, staffbiz.CreateInput{UserID: "bad", NIP: "1"})
	requireAppError(t, err, 400, "VALIDATION_FAILED")
	_, err = uc.Create(ctx, staffbiz.CreateInput{
		UserID: "11111111-1111-4111-8111-111111111111", NIP: "1",
	})
	requireAppError(t, err, 404, "NOT_FOUND")

	staff, err := uc.Create(ctx, staffbiz.CreateInput{
		UserID: user1.ID, NIP: "19800101", Position: "Guru", Department: "Akademik",
		JoinedAt: "2026-01-02",
	})
	if err != nil {
		t.Fatalf("create staff: %v", err)
	}
	if staff.EmploymentStatus != "active" || !staff.IsActive {
		t.Fatalf("defaults = %+v", staff)
	}
	_, err = uc.Create(ctx, staffbiz.CreateInput{UserID: user1.ID, NIP: "other"})
	requireAppError(t, err, 409, "CONFLICT")
	_, err = uc.Create(ctx, staffbiz.CreateInput{UserID: user2.ID, NIP: "19800101"})
	requireAppError(t, err, 409, "CONFLICT")
	_, err = uc.Create(ctx, staffbiz.CreateInput{UserID: user2.ID, JoinedAt: "02-01-2026"})
	requireAppError(t, err, 400, "VALIDATION_FAILED")
	_, err = uc.Create(ctx, staffbiz.CreateInput{
		UserID: user2.ID, EmploymentStatus: "retired",
	})
	requireAppError(t, err, 400, "VALIDATION_FAILED")

	byUser, err := uc.GetByUserID(ctx, user1.ID)
	if err != nil || byUser.ID != staff.ID {
		t.Fatalf("GetByUserID = %+v, %v", byUser, err)
	}
	_, err = uc.GetByUserID(ctx, "bad")
	requireAppError(t, err, 400, "VALIDATION_FAILED")

	updated, err := uc.Update(ctx, staffbiz.UpdateInput{
		ID: staff.ID, NIP: "19800101", Position: "Kepala Sekolah", Department: "Pimpinan",
		EmploymentStatus: "on_leave", IsActive: false,
	})
	if err != nil {
		t.Fatalf("update staff: %v", err)
	}
	if updated.Position != "Kepala Sekolah" || updated.EmploymentStatus != "on_leave" || updated.IsActive {
		t.Fatalf("updated staff = %+v", updated)
	}

	list, err := uc.List(ctx, staffbiz.ListInput{Search: "Kepala", Page: 1, PageSize: 10})
	if err != nil || list.Total != 1 || list.Items[0].ID != staff.ID {
		t.Fatalf("List staff = %+v, %v", list, err)
	}
	_, err = uc.Update(ctx, staffbiz.UpdateInput{ID: "bad", Position: "X"})
	requireAppError(t, err, 400, "VALIDATION_FAILED")

	if err := uc.Delete(ctx, staff.ID); err != nil {
		t.Fatalf("delete staff: %v", err)
	}
	_, err = uc.Get(ctx, staff.ID)
	requireAppError(t, err, 404, "NOT_FOUND")
	err = uc.Delete(ctx, staff.ID)
	requireAppError(t, err, 404, "NOT_FOUND")
}

func TestStudentsUsecase(t *testing.T) {
	ctx := context.Background()
	users, _ := newUsersUsecase()
	user1 := mustCreateUser(t, users, "student1@example.com")
	user2 := mustCreateUser(t, users, "student2@example.com")
	user3 := mustCreateUser(t, users, "student3@example.com")
	uc := studentsbiz.NewUsecase(studentsdata.NewMemoryRepository(), users)

	_, err := uc.Create(ctx, studentsbiz.CreateInput{UserID: user1.ID})
	requireAppError(t, err, 400, "VALIDATION_FAILED")
	_, err = uc.Create(ctx, studentsbiz.CreateInput{UserID: user1.ID, NIS: "1001", Gender: "X"})
	requireAppError(t, err, 400, "VALIDATION_FAILED")
	_, err = uc.Create(ctx, studentsbiz.CreateInput{UserID: user1.ID, NIS: "1001", BirthDate: "2010-13-01"})
	requireAppError(t, err, 400, "VALIDATION_FAILED")
	_, err = uc.Create(ctx, studentsbiz.CreateInput{UserID: user1.ID, NIS: "1001", EntryYear: "26"})
	requireAppError(t, err, 400, "VALIDATION_FAILED")

	student, err := uc.Create(ctx, studentsbiz.CreateInput{
		UserID: user1.ID, NIS: "1001", NISN: "0011223344", Gender: "l",
		BirthDate: "2010-05-12", BirthPlace: "Bandung", EntryYear: "2026", PreferredName: "Ana",
	})
	if err != nil {
		t.Fatalf("create student: %v", err)
	}
	if student.Gender != "L" || student.BirthDate != "2010-05-12" {
		t.Fatalf("student fields = %+v", student)
	}
	_, err = uc.Create(ctx, studentsbiz.CreateInput{UserID: user1.ID, NIS: "9999"})
	requireAppError(t, err, 409, "CONFLICT")
	_, err = uc.Create(ctx, studentsbiz.CreateInput{UserID: user2.ID, NIS: "1001"})
	requireAppError(t, err, 409, "CONFLICT")
	_, err = uc.Create(ctx, studentsbiz.CreateInput{UserID: user3.ID, NIS: "1002", NISN: "0011223344"})
	requireAppError(t, err, 409, "CONFLICT")

	byUser, err := uc.GetByUserID(ctx, user1.ID)
	if err != nil || byUser.ID != student.ID {
		t.Fatalf("GetByUserID = %+v, %v", byUser, err)
	}

	updated, err := uc.Update(ctx, studentsbiz.UpdateInput{
		ID: student.ID, NIS: "1001", NISN: "0011223344", Gender: "P",
		BirthDate: "2010-05-12", PreferredName: "Ani", IsActive: false,
	})
	if err != nil {
		t.Fatalf("update student: %v", err)
	}
	if updated.Gender != "P" || updated.PreferredName != "Ani" || updated.IsActive {
		t.Fatalf("updated student = %+v", updated)
	}

	list, err := uc.List(ctx, studentsbiz.ListInput{Search: "Ani", Page: 1, PageSize: 10})
	if err != nil || list.Total != 1 || list.Items[0].ID != student.ID {
		t.Fatalf("List students = %+v, %v", list, err)
	}
	if err := uc.Delete(ctx, student.ID); err != nil {
		t.Fatalf("delete student: %v", err)
	}
	_, err = uc.Get(ctx, student.ID)
	requireAppError(t, err, 404, "NOT_FOUND")
}

func TestParentsUsecase(t *testing.T) {
	ctx := context.Background()
	users, _ := newUsersUsecase()
	user1 := mustCreateUser(t, users, "parent1@example.com")
	user2 := mustCreateUser(t, users, "parent2@example.com")
	uc := parentsbiz.NewUsecase(parentsdata.NewMemoryRepository(), users)

	_, err := uc.Create(ctx, parentsbiz.CreateInput{UserID: user1.ID, Relationship: "uncle"})
	requireAppError(t, err, 400, "VALIDATION_FAILED")
	_, err = uc.Create(ctx, parentsbiz.CreateInput{UserID: "11111111-1111-4111-8111-111111111111"})
	requireAppError(t, err, 404, "NOT_FOUND")

	parent, err := uc.Create(ctx, parentsbiz.CreateInput{
		UserID: user1.ID, Relationship: "MOTHER", Occupation: "Dokter", Phone: "0812",
	})
	if err != nil {
		t.Fatalf("create parent: %v", err)
	}
	if parent.Relationship != "mother" || !parent.IsActive {
		t.Fatalf("parent = %+v", parent)
	}
	_, err = uc.Create(ctx, parentsbiz.CreateInput{UserID: user1.ID})
	requireAppError(t, err, 409, "CONFLICT")

	defaultParent, err := uc.Create(ctx, parentsbiz.CreateInput{UserID: user2.ID})
	if err != nil {
		t.Fatalf("create default parent: %v", err)
	}
	if defaultParent.Relationship != "guardian" {
		t.Fatalf("default relationship = %q", defaultParent.Relationship)
	}

	byUser, err := uc.GetByUserID(ctx, user1.ID)
	if err != nil || byUser.ID != parent.ID {
		t.Fatalf("GetByUserID = %+v, %v", byUser, err)
	}
	updated, err := uc.Update(ctx, parentsbiz.UpdateInput{
		ID: parent.ID, Relationship: "father", Occupation: "Guru", IsActive: false,
	})
	if err != nil {
		t.Fatalf("update parent: %v", err)
	}
	if updated.Relationship != "father" || updated.IsActive {
		t.Fatalf("updated parent = %+v", updated)
	}
	list, err := uc.List(ctx, parentsbiz.ListInput{Search: "Guru", Page: 1, PageSize: 10})
	if err != nil || list.Total != 1 || list.Items[0].ID != parent.ID {
		t.Fatalf("List parents = %+v, %v", list, err)
	}
	if err := uc.Delete(ctx, parent.ID); err != nil {
		t.Fatalf("delete parent: %v", err)
	}
	_, err = uc.Get(ctx, parent.ID)
	requireAppError(t, err, 404, "NOT_FOUND")
}
