// Package biz contains the student import/export usecases (CSV template,
// preview, confirm, export) used by the school-admin People slice.
package biz

import (
	"bytes"
	"context"
	"encoding/csv"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"

	studentsbiz "github.com/edulink/platform/internal/feature/students/biz"
	usersbiz "github.com/edulink/platform/internal/feature/users/biz"
	"github.com/edulink/platform/internal/shared/apperr"
	"github.com/edulink/platform/internal/shared/validate"
)

// StudentStore persists student profiles for imports/exports.
type StudentStore interface {
	Create(ctx context.Context, student *studentsbiz.Student) error
	List(ctx context.Context, filter studentsbiz.ListFilter) ([]*studentsbiz.Student, int64, error)
}

// UserStore checks and creates users referenced by imported students.
type UserStore interface {
	Exists(ctx context.Context, id string) (bool, error)
	Get(ctx context.Context, id string) (*usersbiz.User, error)
	Create(ctx context.Context, in usersbiz.CreateInput) (*usersbiz.User, error)
}

// ImportRow is one student import row.
type ImportRow struct {
	NIS           string `json:"nis"`
	FullName      string `json:"full_name"`
	Gender        string `json:"gender"`
	BirthDate     string `json:"birth_date"`
	BirthPlace    string `json:"birth_place"`
	Address       string `json:"address"`
	Religion      string `json:"religion"`
	EntryYear     string `json:"entry_year"`
	PreferredName string `json:"preferred_name"`
	Email         string `json:"email"`
	UserID        string `json:"user_id"`
}

// RowError reports a single row validation/import error.
type RowError struct {
	Row     int      `json:"row"`
	Reasons []string `json:"reasons"`
}

// PreviewResult is the dry-run result for an import batch.
type PreviewResult struct {
	Total  int        `json:"total"`
	Valid  int        `json:"valid"`
	Errors []RowError `json:"errors"`
}

// ConfirmResult is the confirmed import result.
type ConfirmResult struct {
	Created int        `json:"created"`
	Errors  []RowError `json:"errors"`
}

// Usecase implements student import/export orchestration.
type Usecase struct {
	students StudentStore
	users    UserStore
	now      func() time.Time
}

// NewUsecase builds the student imports usecase.
func NewUsecase(students StudentStore, users UserStore) *Usecase {
	return &Usecase{students: students, users: users, now: time.Now}
}

// TemplateCSV returns the import template header row.
func (uc *Usecase) TemplateCSV() string {
	return "nis,full_name,gender,birth_date,preferred_name,email\n"
}

// ParseCSV converts a CSV payload into import rows.
func (uc *Usecase) ParseCSV(csvText string) ([]ImportRow, error) {
	reader := csv.NewReader(strings.NewReader(strings.TrimSpace(csvText)))
	reader.TrimLeadingSpace = true
	reader.FieldsPerRecord = -1
	records, err := reader.ReadAll()
	if err != nil {
		return nil, apperr.Validation("CSV tidak valid")
	}
	if len(records) == 0 {
		return nil, apperr.Validation("CSV kosong")
	}
	index := map[string]int{}
	for i, head := range records[0] {
		key := normalizeHeader(head)
		if key != "" {
			index[key] = i
		}
	}
	if _, ok := index["nis"]; !ok {
		return nil, apperr.Validation("kolom nis wajib ada")
	}
	if _, ok := index["full_name"]; !ok {
		return nil, apperr.Validation("kolom full_name wajib ada")
	}
	rows := make([]ImportRow, 0, len(records)-1)
	for _, record := range records[1:] {
		if isBlankRecord(record) {
			continue
		}
		get := func(key string) string {
			idx, ok := index[key]
			if !ok || idx >= len(record) {
				return ""
			}
			return strings.TrimSpace(record[idx])
		}
		rows = append(rows, ImportRow{
			NIS:           get("nis"),
			FullName:      get("full_name"),
			Gender:        get("gender"),
			BirthDate:     get("birth_date"),
			BirthPlace:    get("birth_place"),
			Address:       get("address"),
			Religion:      get("religion"),
			EntryYear:     get("entry_year"),
			PreferredName: get("preferred_name"),
			Email:         get("email"),
			UserID:        get("user_id"),
		})
	}
	return rows, nil
}

// Preview validates rows without writing anything.
func (uc *Usecase) Preview(ctx context.Context, rows []ImportRow) (*PreviewResult, error) {
	if len(rows) == 0 {
		return nil, apperr.Validation("tidak ada baris untuk diimpor")
	}
	if len(rows) > 1000 {
		return nil, apperr.Validation("maksimal 1000 baris per impor")
	}
	seen := map[string]int{}
	errorsOut := make([]RowError, 0)
	valid := 0
	for i, raw := range rows {
		rowNum := i + 1
		row, reasons := uc.validateRow(raw)
		if _, dup := seen[strings.ToUpper(row.NIS)]; dup && row.NIS != "" {
			reasons = append(reasons, "NIS duplikat dalam file")
		} else if row.NIS != "" {
			seen[strings.ToUpper(row.NIS)] = rowNum
		}
		if len(reasons) == 0 {
			exists, err := uc.nisExists(ctx, row.NIS)
			if err != nil {
				return nil, err
			}
			if exists {
				reasons = append(reasons, "NIS sudah terdaftar")
			}
		}
		if len(reasons) > 0 {
			errorsOut = append(errorsOut, RowError{Row: rowNum, Reasons: reasons})
			continue
		}
		valid++
	}
	return &PreviewResult{Total: len(rows), Valid: valid, Errors: errorsOut}, nil
}

// Confirm validates and imports rows, creating placeholder users when needed.
func (uc *Usecase) Confirm(ctx context.Context, rows []ImportRow) (*ConfirmResult, error) {
	if len(rows) == 0 {
		return nil, apperr.Validation("tidak ada baris untuk diimpor")
	}
	if len(rows) > 1000 {
		return nil, apperr.Validation("maksimal 1000 baris per impor")
	}
	seen := map[string]int{}
	result := &ConfirmResult{Created: 0, Errors: make([]RowError, 0)}
	for i, raw := range rows {
		rowNum := i + 1
		row, reasons := uc.validateRow(raw)
		if _, dup := seen[strings.ToUpper(row.NIS)]; dup && row.NIS != "" {
			reasons = append(reasons, "NIS duplikat dalam file")
		} else if row.NIS != "" {
			seen[strings.ToUpper(row.NIS)] = rowNum
		}
		if len(reasons) == 0 {
			exists, err := uc.nisExists(ctx, row.NIS)
			if err != nil {
				return nil, err
			}
			if exists {
				reasons = append(reasons, "NIS sudah terdaftar")
			}
		}
		if len(reasons) > 0 {
			result.Errors = append(result.Errors, RowError{Row: rowNum, Reasons: reasons})
			continue
		}
		if err := uc.createStudent(ctx, row); err != nil {
			result.Errors = append(result.Errors, RowError{Row: rowNum, Reasons: []string{err.Error()}})
			continue
		}
		result.Created++
	}
	return result, nil
}

// ExportCSV renders all students as CSV rows compatible with the importer.
func (uc *Usecase) ExportCSV(ctx context.Context) (string, error) {
	var buf bytes.Buffer
	writer := csv.NewWriter(&buf)
	if err := writer.Write([]string{"nis", "full_name", "gender", "birth_date", "preferred_name", "email"}); err != nil {
		return "", apperr.Internal("")
	}
	page := 1
	for {
		items, total, err := uc.students.List(ctx, studentsbiz.ListFilter{Page: page, PageSize: 100})
		if err != nil {
			return "", err
		}
		for _, student := range items {
			fullName, email := student.PreferredName, ""
			if user, err := uc.users.Get(ctx, student.UserID); err == nil && user != nil {
				fullName = user.FullName
				email = user.Email
			}
			if err := writer.Write([]string{
				student.NIS, fullName, student.Gender, student.BirthDate, student.PreferredName, email,
			}); err != nil {
				return "", apperr.Internal("")
			}
		}
		if int64(page*100) >= total || len(items) == 0 {
			break
		}
		page++
	}
	writer.Flush()
	if err := writer.Error(); err != nil {
		return "", apperr.Internal("")
	}
	return buf.String(), nil
}

func (uc *Usecase) validateRow(raw ImportRow) (ImportRow, []string) {
	row := ImportRow{
		NIS:           strings.TrimSpace(raw.NIS),
		FullName:      strings.TrimSpace(raw.FullName),
		Gender:        strings.ToUpper(strings.TrimSpace(raw.Gender)),
		BirthDate:     strings.TrimSpace(raw.BirthDate),
		BirthPlace:    strings.TrimSpace(raw.BirthPlace),
		Address:       strings.TrimSpace(raw.Address),
		Religion:      strings.TrimSpace(raw.Religion),
		EntryYear:     strings.TrimSpace(raw.EntryYear),
		PreferredName: strings.TrimSpace(raw.PreferredName),
		Email:         strings.TrimSpace(raw.Email),
		UserID:        strings.TrimSpace(raw.UserID),
	}
	reasons := make([]string, 0)
	if row.NIS == "" || len(row.NIS) > 50 {
		reasons = append(reasons, "NIS wajib diisi (maks 50 karakter)")
	}
	if row.FullName == "" || len(row.FullName) > 255 {
		reasons = append(reasons, "nama lengkap wajib diisi (maks 255 karakter)")
	}
	if row.Gender != "" && row.Gender != "L" && row.Gender != "P" {
		reasons = append(reasons, "gender harus L atau P")
	}
	if _, ok := validate.Date(row.BirthDate); !ok {
		reasons = append(reasons, "birth_date harus YYYY-MM-DD")
	}
	if _, ok := validate.Year(row.EntryYear); !ok {
		reasons = append(reasons, "entry_year harus 4 digit tahun")
	}
	if row.Email != "" {
		if _, ok := validate.Email(row.Email); !ok {
			reasons = append(reasons, "email tidak valid")
		}
	}
	if row.UserID != "" && !validate.IsUUID(row.UserID) {
		reasons = append(reasons, "user_id tidak valid")
	}
	return row, reasons
}

func (uc *Usecase) nisExists(ctx context.Context, nis string) (bool, error) {
	items, _, err := uc.students.List(ctx, studentsbiz.ListFilter{Search: nis, Page: 1, PageSize: 100})
	if err != nil {
		return false, err
	}
	for _, student := range items {
		if strings.EqualFold(student.NIS, nis) {
			return true, nil
		}
	}
	return false, nil
}

func (uc *Usecase) createStudent(ctx context.Context, row ImportRow) error {
	userID := row.UserID
	if userID == "" {
		email := row.Email
		if email == "" {
			email = fmt.Sprintf("student-%s@import.local", strings.ToLower(row.NIS))
		}
		user, err := uc.users.Create(ctx, usersbiz.CreateInput{
			Email:    email,
			FullName: row.FullName,
			Roles:    []string{"student"},
		})
		if err != nil {
			var appErr *apperr.Error
			if errors.As(err, &appErr) && appErr.Status >= 400 && appErr.Status < 500 {
				return fmt.Errorf("gagal membuat akun siswa: %s", appErr.Message)
			}
			return err
		}
		userID = user.ID
	} else {
		exists, err := uc.users.Exists(ctx, userID)
		if err != nil {
			return err
		}
		if !exists {
			return fmt.Errorf("user_id tidak ditemukan")
		}
	}
	now := uc.now().UTC()
	preferred := row.PreferredName
	if preferred == "" {
		preferred = row.FullName
	}
	student := &studentsbiz.Student{
		ID:            uuid.NewString(),
		UserID:        userID,
		NIS:           row.NIS,
		Gender:        row.Gender,
		BirthDate:     row.BirthDate,
		BirthPlace:    row.BirthPlace,
		Address:       row.Address,
		Religion:      row.Religion,
		EntryYear:     row.EntryYear,
		PreferredName: preferred,
		IsActive:      true,
		CreatedAt:     now,
		UpdatedAt:     now,
	}
	if err := uc.students.Create(ctx, student); err != nil {
		return fmt.Errorf("gagal menyimpan siswa: %v", err)
	}
	return nil
}

func normalizeHeader(raw string) string {
	key := strings.ToLower(strings.TrimSpace(raw))
	key = strings.ReplaceAll(key, " ", "_")
	switch key {
	case "nama", "nama_lengkap", "fullname", "full_name":
		return "full_name"
	case "tanggal_lahir", "birthdate", "birth_date":
		return "birth_date"
	case "jenis_kelamin", "jk":
		return "gender"
	default:
		return key
	}
}

func isBlankRecord(record []string) bool {
	for _, cell := range record {
		if strings.TrimSpace(cell) != "" {
			return false
		}
	}
	return true
}
