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

// CreateInput creates a staff profile for a user.
type CreateInput struct {
	UserID           string
	NIP              string
	Position         string
	Department       string
	Phone            string
	Address          string
	EmploymentStatus string
	JoinedAt         string
}

// UpdateInput replaces mutable staff fields.
type UpdateInput struct {
	ID               string
	NIP              string
	Position         string
	Department       string
	Phone            string
	Address          string
	EmploymentStatus string
	JoinedAt         string
	IsActive         bool
}

// ListInput lists staff with search and pagination.
type ListInput struct {
	Search   string
	Page     int
	PageSize int
}

// ListOutput is a paginated staff list.
type ListOutput struct {
	Items    []*Staff
	Page     int
	PageSize int
	Total    int64
}

// Usecase implements staff orchestration and validation.
type Usecase struct {
	repo  Repository
	users UserExister
	now   func() time.Time
}

// NewUsecase builds the staff usecase.
func NewUsecase(repo Repository, users UserExister) *Usecase {
	return &Usecase{repo: repo, users: users, now: time.Now}
}

// Create creates a staff profile after verifying the linked user.
func (uc *Usecase) Create(ctx context.Context, in CreateInput) (*Staff, error) {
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
	fields, err := validateFields(in.NIP, in.Position, in.Department, in.Phone, in.Address, in.EmploymentStatus, in.JoinedAt)
	if err != nil {
		return nil, err
	}
	now := uc.now().UTC()
	staff := &Staff{
		ID:               uuid.NewString(),
		UserID:           in.UserID,
		NIP:              fields.nip,
		Position:         fields.position,
		Department:       fields.department,
		Phone:            fields.phone,
		Address:          fields.address,
		EmploymentStatus: fields.status,
		JoinedAt:         fields.joinedAt,
		IsActive:         true,
		CreatedAt:        now,
		UpdatedAt:        now,
	}
	if err := uc.repo.Create(ctx, staff); err != nil {
		return nil, mapRepoError(err)
	}
	return staff, nil
}

// Get returns a staff profile by id.
func (uc *Usecase) Get(ctx context.Context, id string) (*Staff, error) {
	if !validate.IsUUID(id) {
		return nil, apperr.Validation("id staff tidak valid")
	}
	staff, err := uc.repo.GetByID(ctx, id)
	if err != nil {
		return nil, mapRepoError(err)
	}
	return staff, nil
}

// GetByUserID returns the staff profile linked to a user.
func (uc *Usecase) GetByUserID(ctx context.Context, userID string) (*Staff, error) {
	if !validate.IsUUID(userID) {
		return nil, apperr.Validation("user_id tidak valid")
	}
	staff, err := uc.repo.GetByUserID(ctx, userID)
	if err != nil {
		return nil, mapRepoError(err)
	}
	return staff, nil
}

// List returns filtered, paginated staff profiles.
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

// Update replaces mutable staff fields.
func (uc *Usecase) Update(ctx context.Context, in UpdateInput) (*Staff, error) {
	if !validate.IsUUID(in.ID) {
		return nil, apperr.Validation("id staff tidak valid")
	}
	existing, err := uc.repo.GetByID(ctx, in.ID)
	if err != nil {
		return nil, mapRepoError(err)
	}
	fields, err := validateFields(in.NIP, in.Position, in.Department, in.Phone, in.Address, in.EmploymentStatus, in.JoinedAt)
	if err != nil {
		return nil, err
	}
	existing.NIP = fields.nip
	existing.Position = fields.position
	existing.Department = fields.department
	existing.Phone = fields.phone
	existing.Address = fields.address
	existing.EmploymentStatus = fields.status
	existing.JoinedAt = fields.joinedAt
	existing.IsActive = in.IsActive
	existing.UpdatedAt = uc.now().UTC()
	if err := uc.repo.Update(ctx, existing); err != nil {
		return nil, mapRepoError(err)
	}
	return existing, nil
}

// Delete removes a staff profile.
func (uc *Usecase) Delete(ctx context.Context, id string) error {
	if !validate.IsUUID(id) {
		return apperr.Validation("id staff tidak valid")
	}
	if err := uc.repo.Delete(ctx, id); err != nil {
		return mapRepoError(err)
	}
	return nil
}

type validatedFields struct {
	nip        string
	position   string
	department string
	phone      string
	address    string
	status     string
	joinedAt   string
}

func validateFields(nip, position, department, phone, address, status, joinedAt string) (validatedFields, error) {
	var out validatedFields
	var ok bool
	if out.nip, ok = validate.OptionalText(nip, 30); !ok {
		return out, apperr.Validation("NIP terlalu panjang")
	}
	if out.position, ok = validate.OptionalText(position, 120); !ok {
		return out, apperr.Validation("jabatan terlalu panjang")
	}
	if out.department, ok = validate.OptionalText(department, 120); !ok {
		return out, apperr.Validation("departemen terlalu panjang")
	}
	if out.phone, ok = validate.OptionalText(phone, 30); !ok {
		return out, apperr.Validation("nomor telepon terlalu panjang")
	}
	if out.address, ok = validate.OptionalText(address, 1000); !ok {
		return out, apperr.Validation("alamat terlalu panjang")
	}
	status = strings.TrimSpace(status)
	if status == "" {
		status = "active"
	}
	if out.status, ok = validate.OneOf(status, "active", "on_leave", "terminated"); !ok {
		return out, apperr.Validation("status kepegawaian tidak valid")
	}
	if out.joinedAt, ok = validate.Date(joinedAt); !ok {
		return out, apperr.Validation("tanggal bergabung harus berformat YYYY-MM-DD")
	}
	return out, nil
}

func mapRepoError(err error) error {
	switch {
	case errors.Is(err, repoerr.ErrNotFound):
		return apperr.NotFound("staff tidak ditemukan")
	case errors.Is(err, repoerr.ErrConflict):
		return apperr.Conflict("staff untuk user ini atau NIP sudah terdaftar")
	default:
		return err
	}
}
