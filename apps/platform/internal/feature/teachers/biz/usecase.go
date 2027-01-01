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

// UserExister checks that a referenced user exists.
type UserExister interface {
	Exists(ctx context.Context, id string) (bool, error)
}

// CreateInput creates a teacher profile for a user.
type CreateInput struct {
	UserID string
	NIP    string
}

// UpdateInput replaces mutable teacher fields.
type UpdateInput struct {
	ID       string
	NIP      string
	IsActive bool
}

// ListInput lists teachers with search and pagination.
type ListInput struct {
	Search   string
	Page     int
	PageSize int
}

// ListOutput is a paginated teacher list.
type ListOutput struct {
	Items    []*Teacher `json:"items"`
	Page     int        `json:"page"`
	PageSize int        `json:"page_size"`
	Total    int64      `json:"total"`
}

// Usecase implements teacher orchestration and validation.
type Usecase struct {
	repo  Repository
	users UserExister
	now   func() time.Time
}

// NewUsecase builds the teachers usecase.
func NewUsecase(repo Repository, users UserExister) *Usecase {
	return &Usecase{repo: repo, users: users, now: time.Now}
}

// Create creates a teacher profile after verifying the linked user.
func (uc *Usecase) Create(ctx context.Context, in CreateInput) (*Teacher, error) {
	if !validate.IsUUID(in.UserID) {
		return nil, apperr.Validation("user_id tidak valid")
	}
	exists, err := uc.users.Exists(ctx, in.UserID)
	if err != nil {
		return nil, err
	}
	if !exists {
		return nil, apperr.NotFound("user tidak ditemukan")
	}
	nip, ok := validate.OptionalText(in.NIP, 50)
	if !ok {
		return nil, apperr.Validation("NIP terlalu panjang")
	}
	now := uc.now().UTC()
	teacher := &Teacher{
		ID:        uuid.NewString(),
		UserID:    in.UserID,
		NIP:       nip,
		IsActive:  true,
		CreatedAt: now,
		UpdatedAt: now,
	}
	if err := uc.repo.Create(ctx, teacher); err != nil {
		return nil, mapRepoError(err, "guru untuk user ini sudah terdaftar atau NIP sudah dipakai")
	}
	return teacher, nil
}

// Get returns one teacher by id.
func (uc *Usecase) Get(ctx context.Context, id string) (*Teacher, error) {
	if !validate.IsUUID(id) {
		return nil, apperr.Validation("id guru tidak valid")
	}
	teacher, err := uc.repo.GetByID(ctx, id)
	if err != nil {
		return nil, mapRepoError(err, "")
	}
	return teacher, nil
}

// GetByUserID returns the teacher linked to a user.
func (uc *Usecase) GetByUserID(ctx context.Context, userID string) (*Teacher, error) {
	if !validate.IsUUID(userID) {
		return nil, apperr.Validation("user_id tidak valid")
	}
	teacher, err := uc.repo.GetByUserID(ctx, userID)
	if err != nil {
		return nil, mapRepoError(err, "")
	}
	return teacher, nil
}

// List returns filtered, paginated teachers.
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

// Update replaces mutable teacher fields.
func (uc *Usecase) Update(ctx context.Context, in UpdateInput) (*Teacher, error) {
	if !validate.IsUUID(in.ID) {
		return nil, apperr.Validation("id guru tidak valid")
	}
	existing, err := uc.repo.GetByID(ctx, in.ID)
	if err != nil {
		return nil, mapRepoError(err, "")
	}
	nip, ok := validate.OptionalText(in.NIP, 50)
	if !ok {
		return nil, apperr.Validation("NIP terlalu panjang")
	}
	existing.NIP = nip
	existing.IsActive = in.IsActive
	existing.UpdatedAt = uc.now().UTC()
	if err := uc.repo.Update(ctx, existing); err != nil {
		return nil, mapRepoError(err, "NIP sudah dipakai guru lain")
	}
	return existing, nil
}

// Delete removes a teacher profile.
func (uc *Usecase) Delete(ctx context.Context, id string) error {
	if !validate.IsUUID(id) {
		return apperr.Validation("id guru tidak valid")
	}
	if err := uc.repo.Delete(ctx, id); err != nil {
		return mapRepoError(err, "")
	}
	return nil
}

func mapRepoError(err error, conflictMsg string) error {
	if errors.Is(err, repoerr.ErrNotFound) {
		return apperr.NotFound("guru tidak ditemukan")
	}
	if errors.Is(err, repoerr.ErrConflict) {
		if conflictMsg == "" {
			conflictMsg = "data guru sudah ada"
		}
		return apperr.Conflict(conflictMsg)
	}
	return err
}
