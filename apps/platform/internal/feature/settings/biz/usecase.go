package biz

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"

	"github.com/edulink/platform/internal/shared/apperr"
	"github.com/edulink/platform/internal/shared/pagination"
	"github.com/edulink/platform/internal/shared/repoerr"
	"github.com/edulink/platform/internal/shared/validate"
)

var keyPattern = regexp.MustCompile(`^[a-z][a-z0-9_.-]*$`)

// defaultModule is used when a setting is created without an explicit module.
const defaultModule = "core"

// CreateInput creates a setting.
type CreateInput struct {
	Key         string
	Module      string
	Name        string
	Description map[string]string
	Value       json.RawMessage
	Type        string
}

// UpdateInput replaces mutable setting fields for the given key.
type UpdateInput struct {
	Key         string
	Module      string
	Name        string
	Description map[string]string
	Value       json.RawMessage
	Type        string
}

// ListInput lists settings with search and pagination.
type ListInput struct {
	Search   string
	Page     int
	PageSize int
}

// ListOutput is a paginated setting list.
type ListOutput struct {
	Items    []*Setting
	Page     int
	PageSize int
	Total    int64
}

// Usecase implements setting orchestration and typed value validation.
type Usecase struct {
	repo Repository
	now  func() time.Time
}

// NewUsecase builds the settings usecase.
func NewUsecase(repo Repository) *Usecase {
	return &Usecase{repo: repo, now: time.Now}
}

// Create registers a new setting with a unique key.
func (uc *Usecase) Create(ctx context.Context, in CreateInput) (*Setting, error) {
	key, err := validateKey(in.Key)
	if err != nil {
		return nil, err
	}
	module, err := normalizeModule(in.Module, defaultModule)
	if err != nil {
		return nil, err
	}
	name, description, settingType, value, err := validateFields(in.Name, in.Description, in.Type, in.Value)
	if err != nil {
		return nil, err
	}
	now := uc.now().UTC()
	setting := &Setting{
		ID:          uuid.NewString(),
		Key:         key,
		Module:      module,
		Name:        name,
		Description: description,
		Value:       value,
		Type:        settingType,
		CreatedAt:   now,
		UpdatedAt:   now,
	}
	if err := uc.repo.Create(ctx, setting); err != nil {
		return nil, mapRepoError(err)
	}
	return setting, nil
}

// Get returns a setting by key.
func (uc *Usecase) Get(ctx context.Context, key string) (*Setting, error) {
	key, err := validateKey(key)
	if err != nil {
		return nil, err
	}
	setting, err := uc.repo.GetByKey(ctx, key)
	if err != nil {
		return nil, mapRepoError(err)
	}
	return setting, nil
}

// List returns filtered, paginated settings.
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

// Update replaces mutable setting fields while keeping the key stable.
func (uc *Usecase) Update(ctx context.Context, in UpdateInput) (*Setting, error) {
	key, err := validateKey(in.Key)
	if err != nil {
		return nil, err
	}
	existing, err := uc.repo.GetByKey(ctx, key)
	if err != nil {
		return nil, mapRepoError(err)
	}
	fallbackModule := existing.Module
	if fallbackModule == "" {
		fallbackModule = defaultModule
	}
	module, err := normalizeModule(in.Module, fallbackModule)
	if err != nil {
		return nil, err
	}
	name, description, settingType, value, err := validateFields(in.Name, in.Description, in.Type, in.Value)
	if err != nil {
		return nil, err
	}
	existing.Module = module
	existing.Name = name
	existing.Description = description
	existing.Type = settingType
	existing.Value = value
	existing.UpdatedAt = uc.now().UTC()
	if err := uc.repo.Update(ctx, existing); err != nil {
		return nil, mapRepoError(err)
	}
	return existing, nil
}

// Delete removes a setting by key.
func (uc *Usecase) Delete(ctx context.Context, key string) error {
	key, err := validateKey(key)
	if err != nil {
		return err
	}
	if err := uc.repo.Delete(ctx, key); err != nil {
		return mapRepoError(err)
	}
	return nil
}

func validateKey(raw string) (string, error) {
	key := strings.TrimSpace(raw)
	if key == "" || len(key) > 100 || !keyPattern.MatchString(key) {
		return "", apperr.Validation("key setting tidak valid")
	}
	return key, nil
}

func normalizeModule(raw, fallback string) (string, error) {
	module := strings.TrimSpace(raw)
	if module == "" {
		return fallback, nil
	}
	if len(module) > 50 || !keyPattern.MatchString(module) {
		return "", apperr.Validation("module setting tidak valid")
	}
	return module, nil
}

func validateFields(name string, description map[string]string, settingType string, rawValue json.RawMessage) (string, map[string]string, string, json.RawMessage, error) {
	name, ok := validate.RequiredText(name, 255)
	if !ok {
		return "", nil, "", nil, apperr.Validation("nama setting wajib diisi")
	}
	desc, err := sanitizeDescription(description)
	if err != nil {
		return "", nil, "", nil, err
	}
	typ, err := normalizeType(settingType)
	if err != nil {
		return "", nil, "", nil, err
	}
	value, err := validateValue(typ, rawValue)
	if err != nil {
		return "", nil, "", nil, err
	}
	return name, desc, typ, value, nil
}

func sanitizeDescription(raw map[string]string) (map[string]string, error) {
	out := make(map[string]string, len(raw))
	for lang, text := range raw {
		lang = strings.ToLower(strings.TrimSpace(lang))
		if lang == "" || len(lang) > 16 || strings.ContainsAny(lang, " \t\r\n") {
			return nil, apperr.Validation("kode bahasa deskripsi tidak valid")
		}
		text = strings.TrimSpace(text)
		if utf8.RuneCountInString(text) > 1000 {
			return nil, apperr.Validation("deskripsi setting terlalu panjang")
		}
		out[lang] = text
	}
	return out, nil
}

func normalizeType(raw string) (string, error) {
	value, ok := validate.OneOf(raw, TypeJSON, TypeInt, TypeBool, TypeText, TypeString, TypeFloat)
	if !ok {
		return "", apperr.Validation("type setting tidak valid")
	}
	return value, nil
}

func validateValue(settingType string, raw json.RawMessage) (json.RawMessage, error) {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 {
		return nil, apperr.Validation("value setting wajib diisi")
	}
	if !json.Valid(trimmed) {
		return nil, apperr.Validation("value setting harus JSON yang valid")
	}
	if bytes.Equal(trimmed, []byte("null")) {
		return nil, apperr.Validation("value setting tidak boleh null")
	}
	switch settingType {
	case TypeJSON:
		// Any non-null JSON document is valid.
	case TypeInt:
		v, err := decodeNumber(trimmed)
		if err != nil {
			return nil, apperr.Validation("value harus bilangan bulat")
		}
		if _, err := v.Int64(); err != nil {
			return nil, apperr.Validation("value harus bilangan bulat")
		}
	case TypeFloat:
		v, err := decodeNumber(trimmed)
		if err != nil {
			return nil, apperr.Validation("value harus angka")
		}
		if _, err := v.Float64(); err != nil {
			return nil, apperr.Validation("value harus angka")
		}
	case TypeBool:
		var b bool
		if err := json.Unmarshal(trimmed, &b); err != nil {
			return nil, apperr.Validation("value harus boolean")
		}
	case TypeText, TypeString:
		var s string
		if err := json.Unmarshal(trimmed, &s); err != nil {
			return nil, apperr.Validation("value harus teks")
		}
	default:
		return nil, apperr.Validation("type setting tidak valid")
	}
	return append(json.RawMessage(nil), trimmed...), nil
}

func decodeNumber(raw []byte) (json.Number, error) {
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	var v any
	if err := dec.Decode(&v); err != nil {
		return "", err
	}
	num, ok := v.(json.Number)
	if !ok {
		return "", errors.New("not a number")
	}
	return num, nil
}

func mapRepoError(err error) error {
	switch {
	case errors.Is(err, repoerr.ErrNotFound):
		return apperr.NotFound("setting tidak ditemukan")
	case errors.Is(err, repoerr.ErrConflict):
		return apperr.Conflict("key setting sudah terdaftar")
	default:
		return err
	}
}
