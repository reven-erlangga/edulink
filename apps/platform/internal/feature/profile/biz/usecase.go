package biz

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"time"

	parentsbiz "github.com/edulink/platform/internal/feature/parents/biz"
	staffbiz "github.com/edulink/platform/internal/feature/staff/biz"
	studentsbiz "github.com/edulink/platform/internal/feature/students/biz"
	usersbiz "github.com/edulink/platform/internal/feature/users/biz"
	"github.com/edulink/platform/internal/shared/apperr"
	"github.com/edulink/platform/internal/shared/validate"
)

// UserStore reads and updates users for profile operations.
type UserStore interface {
	Get(ctx context.Context, id string) (*usersbiz.User, error)
	Update(ctx context.Context, in usersbiz.UpdateInput) (*usersbiz.User, error)
}

// StaffReader looks up the staff profile linked to a user.
type StaffReader interface {
	GetByUserID(ctx context.Context, userID string) (*staffbiz.Staff, error)
}

// StudentReader looks up the student profile linked to a user.
type StudentReader interface {
	GetByUserID(ctx context.Context, userID string) (*studentsbiz.Student, error)
}

// ParentReader looks up the parent profile linked to a user.
type ParentReader interface {
	GetByUserID(ctx context.Context, userID string) (*parentsbiz.Parent, error)
}

// Usecase implements current-user profile operations.
type Usecase struct {
	users    UserStore
	staff    StaffReader
	students StudentReader
	parents  ParentReader
	now      func() time.Time
}

// NewUsecase builds the profile usecase.
func NewUsecase(users UserStore, staff StaffReader, students StudentReader, parents ParentReader) *Usecase {
	return &Usecase{
		users:    users,
		staff:    staff,
		students: students,
		parents:  parents,
		now:      time.Now,
	}
}

// GetMe returns the current user with any linked 1:1 profiles.
func (uc *Usecase) GetMe(ctx context.Context, userID string) (*Profile, error) {
	if !validate.IsUUID(userID) {
		return nil, apperr.Unauthorized("identitas pengguna tidak valid")
	}
	user, err := uc.users.Get(ctx, userID)
	if err != nil {
		return nil, err
	}
	profile := &Profile{User: user}
	if uc.staff != nil {
		staff, err := uc.staff.GetByUserID(ctx, userID)
		if err != nil && !isNotFound(err) {
			return nil, err
		}
		profile.Staff = staff
	}
	if uc.students != nil {
		student, err := uc.students.GetByUserID(ctx, userID)
		if err != nil && !isNotFound(err) {
			return nil, err
		}
		profile.Student = student
	}
	if uc.parents != nil {
		parent, err := uc.parents.GetByUserID(ctx, userID)
		if err != nil && !isNotFound(err) {
			return nil, err
		}
		profile.Parent = parent
	}
	return profile, nil
}

// UpdateProfile patches the authenticated user's profile fields and returns
// the refreshed profile aggregate.
func (uc *Usecase) UpdateProfile(ctx context.Context, userID string, in UpdateProfileInput) (*Profile, error) {
	if !validate.IsUUID(userID) {
		return nil, apperr.Unauthorized("identitas pengguna tidak valid")
	}
	existing, err := uc.users.Get(ctx, userID)
	if err != nil {
		return nil, err
	}
	fullName := existing.FullName
	if strings.TrimSpace(in.FullName) != "" {
		value, ok := validate.RequiredText(in.FullName, 255)
		if !ok {
			return nil, apperr.Validation("nama lengkap terlalu panjang")
		}
		fullName = value
	}
	phone := existing.Phone
	if strings.TrimSpace(in.Phone) != "" {
		value, ok := validate.OptionalText(in.Phone, 30)
		if !ok {
			return nil, apperr.Validation("nomor telepon terlalu panjang")
		}
		phone = value
	}
	photoURL := existing.PhotoURL
	if strings.TrimSpace(in.PhotoURL) != "" {
		value, ok := validate.OptionalText(in.PhotoURL, 500)
		if !ok {
			return nil, apperr.Validation("URL foto terlalu panjang")
		}
		photoURL = value
	}
	if _, err := uc.users.Update(ctx, usersbiz.UpdateInput{
		ID:       existing.ID,
		Email:    existing.Email,
		FullName: fullName,
		Phone:    phone,
		PhotoURL: photoURL,
		Roles:    existing.Roles,
		IsActive: existing.IsActive,
	}); err != nil {
		return nil, err
	}
	return uc.GetMe(ctx, userID)
}

func isNotFound(err error) bool {
	var appErr *apperr.Error
	return errors.As(err, &appErr) && appErr.Status == http.StatusNotFound
}
