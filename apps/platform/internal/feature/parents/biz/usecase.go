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

// CreateInput creates a parent profile for a user.
type CreateInput struct {
	UserID       string
	Relationship string
	Occupation   string
	Phone        string
	Address      string
}

// UpdateInput replaces mutable parent fields.
type UpdateInput struct {
	ID           string
	Relationship string
	Occupation   string
	Phone        string
	Address      string
	IsActive     bool
}

// ListInput lists parents with search and pagination.
type ListInput struct {
	Search   string
	Page     int
	PageSize int
}

// ListOutput is a paginated parent list.
type ListOutput struct {
	Items    []*Parent
	Page     int
	PageSize int
	Total    int64
}

// Usecase implements parent orchestration and validation.
type Usecase struct {
	repo  Repository
	users UserExister
	now   func() time.Time
}

// NewUsecase builds the parents usecase.
func NewUsecase(repo Repository, users UserExister) *Usecase {
	return &Usecase{repo: repo, users: users, now: time.Now}
}

// Create creates a parent profile after verifying the linked user.
func (uc *Usecase) Create(ctx context.Context, in CreateInput) (*Parent, error) {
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
	fields, err := validateFields(in.Relationship, in.Occupation, in.Phone, in.Address)
	if err != nil {
		return nil, err
	}
	now := uc.now().UTC()
	parent := &Parent{
		ID:           uuid.NewString(),
		UserID:       in.UserID,
		Relationship: fields.relationship,
		Occupation:   fields.occupation,
		Phone:        fields.phone,
		Address:      fields.address,
		IsActive:     true,
		CreatedAt:    now,
		UpdatedAt:    now,
	}
	if err := uc.repo.Create(ctx, parent); err != nil {
		return nil, mapRepoError(err)
	}
	return parent, nil
}

// Get returns a parent profile by id.
func (uc *Usecase) Get(ctx context.Context, id string) (*Parent, error) {
	if !validate.IsUUID(id) {
		return nil, apperr.Validation("id parent tidak valid")
	}
	parent, err := uc.repo.GetByID(ctx, id)
	if err != nil {
		return nil, mapRepoError(err)
	}
	return parent, nil
}

// GetByUserID returns the parent profile linked to a user.
func (uc *Usecase) GetByUserID(ctx context.Context, userID string) (*Parent, error) {
	if !validate.IsUUID(userID) {
		return nil, apperr.Validation("user_id tidak valid")
	}
	parent, err := uc.repo.GetByUserID(ctx, userID)
	if err != nil {
		return nil, mapRepoError(err)
	}
	return parent, nil
}

// List returns filtered, paginated parent profiles.
func (uc *Usecase) List(ctx context.Context, in ListInput) (*ListOutput, error) {
	query := pagination.Normalize(in.Page, in.PageSize)
	search := strings.TrimSpace(in.Search)
	if len(search) > 100 {
		return nil, apperr.Validation("kata pencarian terlalu panjang")
	}
	items, total, err := uc.repo.List(ctx, ListFilter{Search: search, Page: query.Page, PageSize: query.PageSize})
	if err != nil {
		return nil, mapRepoError(err)
	}
	return &ListOutput{Items: items, Page: query.Page, PageSize: query.PageSize, Total: total}, nil
}

// Update replaces mutable parent fields.
func (uc *Usecase) Update(ctx context.Context, in UpdateInput) (*Parent, error) {
	if !validate.IsUUID(in.ID) {
		return nil, apperr.Validation("id parent tidak valid")
	}
	existing, err := uc.repo.GetByID(ctx, in.ID)
	if err != nil {
		return nil, mapRepoError(err)
	}
	fields, err := validateFields(in.Relationship, in.Occupation, in.Phone, in.Address)
	if err != nil {
		return nil, err
	}
	existing.Relationship = fields.relationship
	existing.Occupation = fields.occupation
	existing.Phone = fields.phone
	existing.Address = fields.address
	existing.IsActive = in.IsActive
	existing.UpdatedAt = uc.now().UTC()
	if err := uc.repo.Update(ctx, existing); err != nil {
		return nil, mapRepoError(err)
	}
	return existing, nil
}

// Delete removes a parent profile.
func (uc *Usecase) Delete(ctx context.Context, id string) error {
	if !validate.IsUUID(id) {
		return apperr.Validation("id parent tidak valid")
	}
	if err := uc.repo.Delete(ctx, id); err != nil {
		return mapRepoError(err)
	}
	return nil
}

type validatedFields struct {
	relationship string
	occupation   string
	phone        string
	address      string
}

func validateFields(relationship, occupation, phone, address string) (validatedFields, error) {
	var out validatedFields
	var ok bool
	relationship = strings.TrimSpace(relationship)
	if relationship == "" {
		relationship = "guardian"
	}
	if out.relationship, ok = validate.OneOf(relationship, "father", "mother", "guardian", "other"); !ok {
		return out, apperr.Validation("hubungan keluarga tidak valid")
	}
	if out.occupation, ok = validate.OptionalText(occupation, 120); !ok {
		return out, apperr.Validation("pekerjaan terlalu panjang")
	}
	if out.phone, ok = validate.OptionalText(phone, 30); !ok {
		return out, apperr.Validation("nomor telepon terlalu panjang")
	}
	if out.address, ok = validate.OptionalText(address, 1000); !ok {
		return out, apperr.Validation("alamat terlalu panjang")
	}
	return out, nil
}

func mapRepoError(err error) error {
	switch {
	case errors.Is(err, repoerr.ErrNotFound):
		return apperr.NotFound("parent tidak ditemukan")
	case errors.Is(err, repoerr.ErrConflict):
		return apperr.Conflict("parent untuk user ini sudah terdaftar")
	default:
		return err
	}
}
