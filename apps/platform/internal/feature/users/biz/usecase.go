package biz

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/edulink/platform/internal/shared/apperr"
	"github.com/edulink/platform/internal/shared/pagination"
	"github.com/edulink/platform/internal/shared/repoerr"
	"github.com/edulink/platform/internal/shared/validate"
)

// CreateInput creates a platform user.
type CreateInput struct {
	Email    string
	FullName string
	Phone    string
	PhotoURL string
	Roles    []string
}

// UpdateInput replaces mutable user fields.
type UpdateInput struct {
	ID       string
	Email    string
	FullName string
	Phone    string
	PhotoURL string
	Roles    []string
	IsActive bool
}

// ListInput lists users with search and pagination.
type ListInput struct {
	Search   string
	Page     int
	PageSize int
}

// ListOutput is a paginated user list.
type ListOutput struct {
	Items    []*User
	Page     int
	PageSize int
	Total    int64
}

// Usecase implements user orchestration and validation.
type Usecase struct {
	repo Repository
	now  func() time.Time
}

// NewUsecase builds the users usecase.
func NewUsecase(repo Repository) *Usecase {
	return &Usecase{repo: repo, now: time.Now}
}

// Create registers a new active user.
func (uc *Usecase) Create(ctx context.Context, in CreateInput) (*User, error) {
	email, ok := validate.Email(in.Email)
	if !ok {
		return nil, apperr.Validation("email tidak valid")
	}
	fullName, ok := validate.RequiredText(in.FullName, 255)
	if !ok {
		return nil, apperr.Validation("nama lengkap wajib diisi")
	}
	phone, ok := validate.OptionalText(in.Phone, 30)
	if !ok {
		return nil, apperr.Validation("nomor telepon terlalu panjang")
	}
	photo, ok := validate.OptionalText(in.PhotoURL, 500)
	if !ok {
		return nil, apperr.Validation("URL foto terlalu panjang")
	}
	roles, err := normalizeRoles(in.Roles)
	if err != nil {
		return nil, err
	}
	now := uc.now().UTC()
	user := &User{
		ID:        uuid.NewString(),
		Email:     email,
		FullName:  fullName,
		Phone:     phone,
		PhotoURL:  photo,
		Roles:     roles,
		IsActive:  true,
		CreatedAt: now,
		UpdatedAt: now,
	}
	if err := uc.repo.Create(ctx, user); err != nil {
		return nil, mapRepoError(err, "email sudah terdaftar")
	}
	return user, nil
}

// Exists reports whether a user with id exists. It satisfies the UserExister
// contract used by features that reference users.
func (uc *Usecase) Exists(ctx context.Context, id string) (bool, error) {
	if !validate.IsUUID(id) {
		return false, nil
	}
	exists, err := uc.repo.Exists(ctx, id)
	if err != nil {
		return false, mapRepoError(err, "")
	}
	return exists, nil
}

// Get returns one user by id.
func (uc *Usecase) Get(ctx context.Context, id string) (*User, error) {
	if !validate.IsUUID(id) {
		return nil, apperr.Validation("id user tidak valid")
	}
	user, err := uc.repo.GetByID(ctx, id)
	if err != nil {
		return nil, mapRepoError(err, "")
	}
	return user, nil
}

// List returns filtered, paginated users.
func (uc *Usecase) List(ctx context.Context, in ListInput) (*ListOutput, error) {
	query := pagination.Normalize(in.Page, in.PageSize)
	search := strings.TrimSpace(in.Search)
	if len(search) > 100 {
		return nil, apperr.Validation("kata pencarian terlalu panjang")
	}
	items, total, err := uc.repo.List(ctx, ListFilter{
		Search:   search,
		Page:     query.Page,
		PageSize: query.PageSize,
	})
	if err != nil {
		return nil, mapRepoError(err, "")
	}
	return &ListOutput{Items: items, Page: query.Page, PageSize: query.PageSize, Total: total}, nil
}

// Update replaces mutable user fields.
func (uc *Usecase) Update(ctx context.Context, in UpdateInput) (*User, error) {
	if !validate.IsUUID(in.ID) {
		return nil, apperr.Validation("id user tidak valid")
	}
	existing, err := uc.repo.GetByID(ctx, in.ID)
	if err != nil {
		return nil, mapRepoError(err, "")
	}
	email, ok := validate.Email(in.Email)
	if !ok {
		return nil, apperr.Validation("email tidak valid")
	}
	fullName, ok := validate.RequiredText(in.FullName, 255)
	if !ok {
		return nil, apperr.Validation("nama lengkap wajib diisi")
	}
	phone, ok := validate.OptionalText(in.Phone, 30)
	if !ok {
		return nil, apperr.Validation("nomor telepon terlalu panjang")
	}
	photo, ok := validate.OptionalText(in.PhotoURL, 500)
	if !ok {
		return nil, apperr.Validation("URL foto terlalu panjang")
	}
	roles, err := normalizeRoles(in.Roles)
	if err != nil {
		return nil, err
	}
	existing.Email = email
	existing.FullName = fullName
	existing.Phone = phone
	existing.PhotoURL = photo
	existing.Roles = roles
	existing.IsActive = in.IsActive
	existing.UpdatedAt = uc.now().UTC()
	if err := uc.repo.Update(ctx, existing); err != nil {
		return nil, mapRepoError(err, "email sudah terdaftar")
	}
	return existing, nil
}

// Delete removes a user. Linked staff/student/parent rows cascade in storage.
func (uc *Usecase) Delete(ctx context.Context, id string) error {
	if !validate.IsUUID(id) {
		return apperr.Validation("id user tidak valid")
	}
	if err := uc.repo.Delete(ctx, id); err != nil {
		return mapRepoError(err, "")
	}
	return nil
}

func normalizeRoles(raw []string) ([]string, error) {
	seen := make(map[string]struct{}, len(raw))
	out := make([]string, 0, len(raw))
	for _, item := range raw {
		role := strings.ToLower(strings.TrimSpace(item))
		if role == "" {
			continue
		}
		if len(role) > 30 {
			return nil, apperr.Validation("role terlalu panjang")
		}
		if _, dup := seen[role]; dup {
			continue
		}
		seen[role] = struct{}{}
		out = append(out, role)
	}
	return out, nil
}

func mapRepoError(err error, conflictMessage string) error {
	switch {
	case errors.Is(err, repoerr.ErrNotFound):
		return apperr.NotFound("user tidak ditemukan")
	case errors.Is(err, repoerr.ErrConflict):
		if conflictMessage == "" {
			conflictMessage = "data user sudah terdaftar"
		}
		return apperr.Conflict(conflictMessage)
	default:
		return err
	}
}
