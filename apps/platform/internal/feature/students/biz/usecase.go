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

// CreateInput creates a student profile for a user.
type CreateInput struct {
	UserID        string
	NIS           string
	NISN          string
	Gender        string
	BirthDate     string
	BirthPlace    string
	Address       string
	Religion      string
	EntryYear     string
	PreferredName string
}

// UpdateInput replaces mutable student fields.
type UpdateInput struct {
	ID            string
	NIS           string
	NISN          string
	Gender        string
	BirthDate     string
	BirthPlace    string
	Address       string
	Religion      string
	EntryYear     string
	PreferredName string
	IsActive      bool
}

// ListInput lists students with search and pagination.
type ListInput struct {
	Search   string
	Page     int
	PageSize int
}

// ListOutput is a paginated student list.
type ListOutput struct {
	Items    []*Student
	Page     int
	PageSize int
	Total    int64
}

// Usecase implements student orchestration and validation.
type Usecase struct {
	repo  Repository
	users UserExister
	now   func() time.Time
}

// NewUsecase builds the students usecase.
func NewUsecase(repo Repository, users UserExister) *Usecase {
	return &Usecase{repo: repo, users: users, now: time.Now}
}

// Create creates a student profile after verifying the linked user.
func (uc *Usecase) Create(ctx context.Context, in CreateInput) (*Student, error) {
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
	fields, err := validateFields(in.NIS, in.NISN, in.Gender, in.BirthDate, in.BirthPlace, in.Address, in.Religion, in.EntryYear, in.PreferredName)
	if err != nil {
		return nil, err
	}
	now := uc.now().UTC()
	student := &Student{
		ID:            uuid.NewString(),
		UserID:        in.UserID,
		NIS:           fields.nis,
		NISN:          fields.nisn,
		Gender:        fields.gender,
		BirthDate:     fields.birthDate,
		BirthPlace:    fields.birthPlace,
		Address:       fields.address,
		Religion:      fields.religion,
		EntryYear:     fields.entryYear,
		PreferredName: fields.preferredName,
		IsActive:      true,
		CreatedAt:     now,
		UpdatedAt:     now,
	}
	if err := uc.repo.Create(ctx, student); err != nil {
		return nil, mapRepoError(err)
	}
	return student, nil
}

// Get returns a student profile by id.
func (uc *Usecase) Get(ctx context.Context, id string) (*Student, error) {
	if !validate.IsUUID(id) {
		return nil, apperr.Validation("id student tidak valid")
	}
	student, err := uc.repo.GetByID(ctx, id)
	if err != nil {
		return nil, mapRepoError(err)
	}
	return student, nil
}

// GetByUserID returns the student profile linked to a user.
func (uc *Usecase) GetByUserID(ctx context.Context, userID string) (*Student, error) {
	if !validate.IsUUID(userID) {
		return nil, apperr.Validation("user_id tidak valid")
	}
	student, err := uc.repo.GetByUserID(ctx, userID)
	if err != nil {
		return nil, mapRepoError(err)
	}
	return student, nil
}

// List returns filtered, paginated student profiles.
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

// Update replaces mutable student fields.
func (uc *Usecase) Update(ctx context.Context, in UpdateInput) (*Student, error) {
	if !validate.IsUUID(in.ID) {
		return nil, apperr.Validation("id student tidak valid")
	}
	existing, err := uc.repo.GetByID(ctx, in.ID)
	if err != nil {
		return nil, mapRepoError(err)
	}
	fields, err := validateFields(in.NIS, in.NISN, in.Gender, in.BirthDate, in.BirthPlace, in.Address, in.Religion, in.EntryYear, in.PreferredName)
	if err != nil {
		return nil, err
	}
	existing.NIS = fields.nis
	existing.NISN = fields.nisn
	existing.Gender = fields.gender
	existing.BirthDate = fields.birthDate
	existing.BirthPlace = fields.birthPlace
	existing.Address = fields.address
	existing.Religion = fields.religion
	existing.EntryYear = fields.entryYear
	existing.PreferredName = fields.preferredName
	existing.IsActive = in.IsActive
	existing.UpdatedAt = uc.now().UTC()
	if err := uc.repo.Update(ctx, existing); err != nil {
		return nil, mapRepoError(err)
	}
	return existing, nil
}

// Delete removes a student profile.
func (uc *Usecase) Delete(ctx context.Context, id string) error {
	if !validate.IsUUID(id) {
		return apperr.Validation("id student tidak valid")
	}
	if err := uc.repo.Delete(ctx, id); err != nil {
		return mapRepoError(err)
	}
	return nil
}

type validatedFields struct {
	nis           string
	nisn          string
	gender        string
	birthDate     string
	birthPlace    string
	address       string
	religion      string
	entryYear     string
	preferredName string
}

func validateFields(nis, nisn, gender, birthDate, birthPlace, address, religion, entryYear, preferredName string) (validatedFields, error) {
	var out validatedFields
	var ok bool
	if out.nis, ok = validate.RequiredText(nis, 30); !ok {
		return out, apperr.Validation("NIS wajib diisi")
	}
	if out.nisn, ok = validate.OptionalText(nisn, 30); !ok {
		return out, apperr.Validation("NISN terlalu panjang")
	}
	gender = strings.ToUpper(strings.TrimSpace(gender))
	if gender != "" && gender != "L" && gender != "P" {
		return out, apperr.Validation("gender harus L atau P")
	}
	out.gender = gender
	if out.birthDate, ok = validate.Date(birthDate); !ok {
		return out, apperr.Validation("tanggal lahir harus berformat YYYY-MM-DD")
	}
	if out.birthPlace, ok = validate.OptionalText(birthPlace, 120); !ok {
		return out, apperr.Validation("tempat lahir terlalu panjang")
	}
	if out.address, ok = validate.OptionalText(address, 1000); !ok {
		return out, apperr.Validation("alamat terlalu panjang")
	}
	if out.religion, ok = validate.OptionalText(religion, 30); !ok {
		return out, apperr.Validation("agama terlalu panjang")
	}
	if out.entryYear, ok = validate.Year(entryYear); !ok {
		return out, apperr.Validation("tahun masuk harus 4 digit")
	}
	if out.preferredName, ok = validate.OptionalText(preferredName, 100); !ok {
		return out, apperr.Validation("nama panggilan terlalu panjang")
	}
	return out, nil
}

func mapRepoError(err error) error {
	switch {
	case errors.Is(err, repoerr.ErrNotFound):
		return apperr.NotFound("student tidak ditemukan")
	case errors.Is(err, repoerr.ErrConflict):
		return apperr.Conflict("student untuk user ini, NIS, atau NISN sudah terdaftar")
	default:
		return err
	}
}
