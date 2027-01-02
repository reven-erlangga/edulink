package biz

import (
	"context"
	"errors"
	"net/http"
	"time"

	parentsbiz "github.com/edulink/platform/internal/feature/parents/biz"
	studentsbiz "github.com/edulink/platform/internal/feature/students/biz"
	"github.com/edulink/platform/internal/shared/apperr"
	"github.com/edulink/platform/internal/shared/repoerr"
	"github.com/edulink/platform/internal/shared/validate"
)

// StudentGetter resolves students for link validation and child views.
type StudentGetter interface {
	Get(ctx context.Context, id string) (*studentsbiz.Student, error)
}

// GuardianGetter resolves guardian (parent) profiles.
type GuardianGetter interface {
	Get(ctx context.Context, id string) (*parentsbiz.Parent, error)
	GetByUserID(ctx context.Context, userID string) (*parentsbiz.Parent, error)
}

// Child is a student linked to a guardian.
type Child struct {
	Student   *studentsbiz.Student
	IsPrimary bool
}

// LinkInput links a guardian to a student.
type LinkInput struct {
	StudentID  string
	GuardianID string
	IsPrimary  bool
}

// Usecase implements guardian link orchestration.
type Usecase struct {
	repo      Repository
	students  StudentGetter
	guardians GuardianGetter
	now       func() time.Time
}

// NewUsecase builds the guardian links usecase.
func NewUsecase(repo Repository, students StudentGetter, guardians GuardianGetter) *Usecase {
	return &Usecase{repo: repo, students: students, guardians: guardians, now: time.Now}
}

// Link creates a student ↔ guardian link.
func (uc *Usecase) Link(ctx context.Context, in LinkInput) (*GuardianLink, error) {
	if !validate.IsUUID(in.StudentID) {
		return nil, apperr.Validation("student_id tidak valid")
	}
	if !validate.IsUUID(in.GuardianID) {
		return nil, apperr.Validation("guardian_id tidak valid")
	}
	if _, err := uc.students.Get(ctx, in.StudentID); err != nil {
		return nil, err
	}
	if _, err := uc.guardians.Get(ctx, in.GuardianID); err != nil {
		return nil, err
	}
	link := &GuardianLink{
		StudentID:  in.StudentID,
		GuardianID: in.GuardianID,
		IsPrimary:  in.IsPrimary,
		CreatedAt:  uc.now().UTC(),
	}
	if err := uc.repo.Link(ctx, link); err != nil {
		return nil, mapRepoError(err)
	}
	return link, nil
}

// Unlink removes a student ↔ guardian link.
func (uc *Usecase) Unlink(ctx context.Context, studentID, guardianID string) error {
	if !validate.IsUUID(studentID) {
		return apperr.Validation("student_id tidak valid")
	}
	if !validate.IsUUID(guardianID) {
		return apperr.Validation("guardian_id tidak valid")
	}
	if err := uc.repo.Unlink(ctx, studentID, guardianID); err != nil {
		return mapRepoError(err)
	}
	return nil
}

// ListByStudent lists guardians linked to a student.
func (uc *Usecase) ListByStudent(ctx context.Context, studentID string) ([]*GuardianLink, error) {
	if !validate.IsUUID(studentID) {
		return nil, apperr.Validation("student_id tidak valid")
	}
	if _, err := uc.students.Get(ctx, studentID); err != nil {
		return nil, err
	}
	links, err := uc.repo.ListByStudent(ctx, studentID)
	if err != nil {
		return nil, mapRepoError(err)
	}
	return links, nil
}

// ListByGuardian lists links held by a guardian.
func (uc *Usecase) ListByGuardian(ctx context.Context, guardianID string) ([]*GuardianLink, error) {
	if !validate.IsUUID(guardianID) {
		return nil, apperr.Validation("guardian_id tidak valid")
	}
	if _, err := uc.guardians.Get(ctx, guardianID); err != nil {
		return nil, err
	}
	links, err := uc.repo.ListByGuardian(ctx, guardianID)
	if err != nil {
		return nil, mapRepoError(err)
	}
	return links, nil
}

// MyChildren returns the students linked to the authenticated guardian user.
func (uc *Usecase) MyChildren(ctx context.Context, userID string) ([]*Child, error) {
	if !validate.IsUUID(userID) {
		return nil, apperr.Validation("user_id tidak valid")
	}
	guardian, err := uc.guardians.GetByUserID(ctx, userID)
	if err != nil {
		if isNotFound(err) {
			return []*Child{}, nil
		}
		return nil, err
	}
	links, err := uc.repo.ListByGuardian(ctx, guardian.ID)
	if err != nil {
		return nil, mapRepoError(err)
	}
	children := make([]*Child, 0, len(links))
	for _, link := range links {
		student, err := uc.students.Get(ctx, link.StudentID)
		if err != nil {
			if isNotFound(err) {
				continue
			}
			return nil, err
		}
		children = append(children, &Child{Student: student, IsPrimary: link.IsPrimary})
	}
	return children, nil
}

func mapRepoError(err error) error {
	switch {
	case errors.Is(err, repoerr.ErrNotFound):
		return apperr.NotFound("relasi wali tidak ditemukan")
	case errors.Is(err, repoerr.ErrConflict):
		return apperr.Conflict("relasi wali sudah ada")
	default:
		return err
	}
}

func isNotFound(err error) bool {
	var appErr *apperr.Error
	return errors.As(err, &appErr) && appErr.Status == http.StatusNotFound
}
