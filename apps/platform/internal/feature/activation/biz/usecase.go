package biz

import (
	"context"
	"crypto/rand"
	"errors"
	"strings"
	"time"

	"github.com/google/uuid"

	parentsbiz "github.com/edulink/platform/internal/feature/parents/biz"
	studentsbiz "github.com/edulink/platform/internal/feature/students/biz"
	"github.com/edulink/platform/internal/shared/apperr"
	"github.com/edulink/platform/internal/shared/repoerr"
	"github.com/edulink/platform/internal/shared/validate"
)

const activationCodeAlphabet = "ABCDEFGHJKLMNPQRSTUVWXYZ23456789"

// StudentGetter resolves students referenced by an activation code.
type StudentGetter interface {
	Get(ctx context.Context, id string) (*studentsbiz.Student, error)
}

// GuardianGetter resolves guardians referenced by an activation code.
type GuardianGetter interface {
	Get(ctx context.Context, id string) (*parentsbiz.Parent, error)
}

// UserGetter resolves the email of an already-linked user account.
type UserGetter interface {
	EmailByID(ctx context.Context, id string) (string, error)
}

// IssueInput creates an activation code.
type IssueInput struct {
	Role           string
	StudentID      string
	GuardianID     string
	RecipientEmail string
	RecipientName  string
	Subdomain      string
	ExpiresInHours int
	CreatedBy      string
}

// Usecase implements activation code orchestration.
type Usecase struct {
	repo      Repository
	students  StudentGetter
	guardians GuardianGetter
	users     UserGetter // optional: resolves recipient email from the linked user
	now       func() time.Time
	genCode   func() (string, error)
}

// NewUsecase builds the activation codes usecase.
func NewUsecase(repo Repository, students StudentGetter, guardians GuardianGetter) *Usecase {
	return &Usecase{repo: repo, students: students, guardians: guardians, now: time.Now, genCode: generateCode}
}

// SetUserGetter optionally enables resolving the recipient email from the
// user account already linked to the student/parent profile.
func (uc *Usecase) SetUserGetter(users UserGetter) {
	uc.users = users
}

// Issue creates a single-use activation code.
func (uc *Usecase) Issue(ctx context.Context, in IssueInput) (*ActivationCode, error) {
	role, ok := validate.OneOf(in.Role, "student", "parent")
	if !ok {
		return nil, apperr.Validation("role harus student atau parent")
	}
	var student *studentsbiz.Student
	studentID := strings.TrimSpace(in.StudentID)
	if studentID != "" {
		if !validate.IsUUID(studentID) {
			return nil, apperr.Validation("student_id tidak valid")
		}
		s, err := uc.students.Get(ctx, studentID)
		if err != nil {
			return nil, err
		}
		student = s
	}
	var guardian *parentsbiz.Parent
	guardianID := strings.TrimSpace(in.GuardianID)
	if guardianID != "" {
		if !validate.IsUUID(guardianID) {
			return nil, apperr.Validation("guardian_id tidak valid")
		}
		g, err := uc.guardians.Get(ctx, guardianID)
		if err != nil {
			return nil, err
		}
		guardian = g
	}
	recipientEmail := ""
	if v := strings.TrimSpace(in.RecipientEmail); v != "" {
		email, ok := validate.Email(v)
		if !ok {
			return nil, apperr.Validation("recipient_email tidak valid")
		}
		recipientEmail = email
	}
	if recipientEmail == "" && uc.users != nil {
		linkedUserID := ""
		if student != nil {
			linkedUserID = student.UserID
		} else if guardian != nil {
			linkedUserID = guardian.UserID
		}
		if linkedUserID != "" {
			if email, err := uc.users.EmailByID(ctx, linkedUserID); err == nil {
				if normalized, ok := validate.Email(email); ok {
					recipientEmail = normalized
				}
			}
		}
	}
	recipientName := strings.TrimSpace(in.RecipientName)
	if len([]rune(recipientName)) > 100 {
		return nil, apperr.Validation("recipient_name terlalu panjang")
	}
	subdomain := strings.ToLower(strings.TrimSpace(in.Subdomain))
	expiresHours := in.ExpiresInHours
	if expiresHours == 0 {
		expiresHours = 168
	}
	if expiresHours < 0 || expiresHours > 24*365 {
		return nil, apperr.Validation("expires_in_hours tidak valid")
	}
	now := uc.now().UTC()
	expiresAt := now.Add(time.Duration(expiresHours) * time.Hour)

	for attempt := 0; attempt < 5; attempt++ {
		raw, err := uc.genCode()
		if err != nil {
			return nil, apperr.Internal("")
		}
		code := &ActivationCode{
			ID:             uuid.NewString(),
			Code:           raw,
			Role:           role,
			StudentID:      studentID,
			GuardianID:     guardianID,
			Status:         StatusActive,
			RecipientEmail: recipientEmail,
			RecipientName:  recipientName,
			Subdomain:      subdomain,
			ExpiresAt:      &expiresAt,
			CreatedBy:      strings.TrimSpace(in.CreatedBy),
			CreatedAt:      now,
		}
		err = uc.repo.Create(ctx, code)
		if err == nil {
			return code, nil
		}
		if !errors.Is(err, repoerr.ErrConflict) {
			return nil, err
		}
	}
	return nil, apperr.Conflict("gagal membuat kode aktivasi unik")
}

// List returns activation codes, optionally filtered by status.
func (uc *Usecase) List(ctx context.Context, status string) ([]*ActivationCode, error) {
	status = strings.ToLower(strings.TrimSpace(status))
	if status != "" {
		if _, ok := validate.OneOf(status, StatusActive, StatusUsed, StatusRevoked, StatusExpired); !ok {
			return nil, apperr.Validation("status aktivasi tidak valid")
		}
	}
	items, err := uc.repo.List(ctx, status)
	if err != nil {
		return nil, err
	}
	return items, nil
}

// Activate consumes an active activation code.
func (uc *Usecase) Activate(ctx context.Context, rawCode string) (*ActivationCode, error) {
	codeValue := strings.ToUpper(strings.TrimSpace(rawCode))
	if codeValue == "" {
		return nil, apperr.Validation("code wajib diisi")
	}
	code, err := uc.repo.GetByCode(ctx, codeValue)
	if err != nil {
		if errors.Is(err, repoerr.ErrNotFound) {
			return nil, apperr.NotFound("kode aktivasi tidak ditemukan")
		}
		return nil, err
	}
	if code.Status != StatusActive {
		return nil, apperr.Validation("kode aktivasi sudah tidak aktif")
	}
	now := uc.now().UTC()
	if code.ExpiresAt != nil && !code.ExpiresAt.After(now) {
		code.Status = StatusExpired
		if err := uc.repo.Update(ctx, code); err != nil {
			return nil, err
		}
		return nil, apperr.Validation("kode aktivasi kedaluwarsa")
	}
	code.Status = StatusUsed
	code.UsedAt = &now
	if err := uc.repo.Update(ctx, code); err != nil {
		return nil, err
	}
	return code, nil
}

// GetByCode returns the code row for a raw code value.
func (uc *Usecase) GetByCode(ctx context.Context, rawCode string) (*ActivationCode, error) {
	codeValue := strings.ToUpper(strings.TrimSpace(rawCode))
	if codeValue == "" {
		return nil, apperr.Validation("code wajib diisi")
	}
	code, err := uc.repo.GetByCode(ctx, codeValue)
	if err != nil {
		if errors.Is(err, repoerr.ErrNotFound) {
			return nil, apperr.NotFound("kode aktivasi tidak ditemukan")
		}
		return nil, err
	}
	return code, nil
}

// Expire marks an active activation code as expired. It is idempotent:
// already used/revoked codes are left untouched. Used by the Temporal
// activation workflow when the waiting period lapses.
func (uc *Usecase) Expire(ctx context.Context, id string) error {
	if !validate.IsUUID(id) {
		return apperr.Validation("id kode aktivasi tidak valid")
	}
	code, err := uc.repo.GetByID(ctx, id)
	if err != nil {
		return err
	}
	if code.Status != StatusActive {
		return nil
	}
	code.Status = StatusExpired
	return uc.repo.Update(ctx, code)
}

// Revoke marks an activation code as revoked.
func (uc *Usecase) Revoke(ctx context.Context, id string) (*ActivationCode, error) {
	if !validate.IsUUID(id) {
		return nil, apperr.Validation("id kode aktivasi tidak valid")
	}
	code, err := uc.repo.GetByID(ctx, id)
	if err != nil {
		if errors.Is(err, repoerr.ErrNotFound) {
			return nil, apperr.NotFound("kode aktivasi tidak ditemukan")
		}
		return nil, err
	}
	if code.Status == StatusUsed {
		return nil, apperr.Validation("kode aktivasi sudah digunakan")
	}
	code.Status = StatusRevoked
	if err := uc.repo.Update(ctx, code); err != nil {
		return nil, err
	}
	return code, nil
}

func generateCode() (string, error) {
	buf := make([]byte, 8)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	var out strings.Builder
	out.WriteString("EDU-")
	for i, b := range buf {
		if i == 4 {
			out.WriteByte('-')
		}
		out.WriteByte(activationCodeAlphabet[int(b)&31])
	}
	return out.String(), nil
}
