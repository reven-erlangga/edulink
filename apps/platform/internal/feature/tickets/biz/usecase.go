package biz

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/edulink/platform/internal/shared/apperr"
	"github.com/edulink/platform/internal/shared/pagination"
	"github.com/edulink/platform/internal/shared/repoerr"
	"github.com/edulink/platform/internal/shared/validate"
)

// UserExister checks that referenced users (creator/assignee) exist.
type UserExister interface {
	Exists(ctx context.Context, id string) (bool, error)
}

// CreateInput creates a support ticket. CreatedBy comes from the authenticated
// identity, never from the request payload.
type CreateInput struct {
	Subject     string
	Description string
	Category    string
	Priority    string
	AssignedTo  string
	CreatedBy   string
}

// UpdateInput updates mutable ticket fields. Empty Category/Priority/Status
// preserve the current value; an empty AssignedTo clears the assignee.
type UpdateInput struct {
	ID          string
	Subject     string
	Description string
	Category    string
	Priority    string
	Status      string
	AssignedTo  string
}

// ListInput lists tickets with search, filters, and pagination.
type ListInput struct {
	Search   string
	Status   string
	Category string
	Priority string
	Page     int
	PageSize int
}

// ListOutput is a paginated ticket list.
type ListOutput struct {
	Items    []*Ticket
	Page     int
	PageSize int
	Total    int64
}

// Usecase implements ticket orchestration and validation.
type Usecase struct {
	repo       Repository
	users      UserExister
	now        func() time.Time
	numberFunc func(time.Time) string
}

// NewUsecase builds the tickets usecase.
func NewUsecase(repo Repository, users UserExister) *Usecase {
	return &Usecase{
		repo:       repo,
		users:      users,
		now:        time.Now,
		numberFunc: generateTicketNumber,
	}
}

const ticketNumberAttempts = 5

// Create creates a ticket with generated unique ticket number and defaults.
func (uc *Usecase) Create(ctx context.Context, in CreateInput) (*Ticket, error) {
	if !validate.IsUUID(in.CreatedBy) {
		return nil, apperr.Unauthorized("identitas pengguna tidak valid")
	}
	creatorExists, err := uc.users.Exists(ctx, in.CreatedBy)
	if err != nil {
		return nil, err
	}
	if !creatorExists {
		return nil, apperr.NotFound("user pembuat tiket tidak ditemukan")
	}
	subject, ok := validate.RequiredText(in.Subject, 255)
	if !ok {
		return nil, apperr.Validation("subjek tiket wajib diisi")
	}
	description, ok := validate.RequiredText(in.Description, 10000)
	if !ok {
		return nil, apperr.Validation("deskripsi tiket wajib diisi")
	}
	category, err := normalizeCategory(in.Category, "technical")
	if err != nil {
		return nil, err
	}
	priority, err := normalizePriority(in.Priority, "normal")
	if err != nil {
		return nil, err
	}
	assignedTo, err := uc.validateAssignee(ctx, in.AssignedTo)
	if err != nil {
		return nil, err
	}
	now := uc.now().UTC()
	ticket := &Ticket{
		ID:          uuid.NewString(),
		Subject:     subject,
		Description: description,
		Category:    category,
		Priority:    priority,
		Status:      "open",
		CreatedBy:   in.CreatedBy,
		AssignedTo:  assignedTo,
		CreatedAt:   now,
		UpdatedAt:   now,
	}
	for attempt := 0; attempt < ticketNumberAttempts; attempt++ {
		ticket.TicketNumber = uc.numberFunc(now)
		err := uc.repo.Create(ctx, ticket)
		if err == nil {
			return ticket, nil
		}
		if errors.Is(err, repoerr.ErrConflict) {
			continue
		}
		return nil, mapRepoError(err)
	}
	return nil, apperr.Conflict("gagal membuat nomor tiket unik")
}

// Get returns a ticket by id.
func (uc *Usecase) Get(ctx context.Context, id string) (*Ticket, error) {
	if !validate.IsUUID(id) {
		return nil, apperr.Validation("id tiket tidak valid")
	}
	ticket, err := uc.repo.GetByID(ctx, id)
	if err != nil {
		return nil, mapRepoError(err)
	}
	return ticket, nil
}

// List returns filtered, paginated tickets.
func (uc *Usecase) List(ctx context.Context, in ListInput) (*ListOutput, error) {
	query := pagination.Normalize(in.Page, in.PageSize)
	search := strings.TrimSpace(in.Search)
	if len(search) > 100 {
		return nil, apperr.Validation("kata pencarian terlalu panjang")
	}
	status, err := normalizeStatus(in.Status)
	if err != nil {
		return nil, err
	}
	category, err := normalizeCategory(in.Category, "")
	if err != nil {
		return nil, err
	}
	priority, err := normalizePriority(in.Priority, "")
	if err != nil {
		return nil, err
	}
	items, total, err := uc.repo.List(ctx, ListFilter{
		Search:   search,
		Status:   status,
		Category: category,
		Priority: priority,
		Page:     query.Page,
		PageSize: query.PageSize,
	})
	if err != nil {
		return nil, mapRepoError(err)
	}
	return &ListOutput{Items: items, Page: query.Page, PageSize: query.PageSize, Total: total}, nil
}

// Update updates a ticket and maintains resolved/closed timestamps.
func (uc *Usecase) Update(ctx context.Context, in UpdateInput) (*Ticket, error) {
	if !validate.IsUUID(in.ID) {
		return nil, apperr.Validation("id tiket tidak valid")
	}
	existing, err := uc.repo.GetByID(ctx, in.ID)
	if err != nil {
		return nil, mapRepoError(err)
	}
	subject, ok := validate.RequiredText(in.Subject, 255)
	if !ok {
		return nil, apperr.Validation("subjek tiket wajib diisi")
	}
	description, ok := validate.RequiredText(in.Description, 10000)
	if !ok {
		return nil, apperr.Validation("deskripsi tiket wajib diisi")
	}
	category := existing.Category
	if strings.TrimSpace(in.Category) != "" {
		if category, err = normalizeCategory(in.Category, ""); err != nil {
			return nil, err
		}
	}
	priority := existing.Priority
	if strings.TrimSpace(in.Priority) != "" {
		if priority, err = normalizePriority(in.Priority, ""); err != nil {
			return nil, err
		}
	}
	status := existing.Status
	if strings.TrimSpace(in.Status) != "" {
		if status, err = normalizeStatus(in.Status); err != nil {
			return nil, err
		}
	}
	assignedTo, err := uc.validateAssignee(ctx, in.AssignedTo)
	if err != nil {
		return nil, err
	}
	now := uc.now().UTC()
	if status != existing.Status {
		switch status {
		case "resolved":
			if existing.ResolvedAt == nil {
				at := now
				existing.ResolvedAt = &at
			}
			existing.ClosedAt = nil
		case "closed":
			if existing.ResolvedAt == nil {
				at := now
				existing.ResolvedAt = &at
			}
			at := now
			existing.ClosedAt = &at
		default:
			existing.ResolvedAt = nil
			existing.ClosedAt = nil
		}
	}
	existing.Subject = subject
	existing.Description = description
	existing.Category = category
	existing.Priority = priority
	existing.Status = status
	existing.AssignedTo = assignedTo
	existing.UpdatedAt = now
	if err := uc.repo.Update(ctx, existing); err != nil {
		return nil, mapRepoError(err)
	}
	return existing, nil
}

// Delete removes a ticket.
func (uc *Usecase) Delete(ctx context.Context, id string) error {
	if !validate.IsUUID(id) {
		return apperr.Validation("id tiket tidak valid")
	}
	if err := uc.repo.Delete(ctx, id); err != nil {
		return mapRepoError(err)
	}
	return nil
}

func (uc *Usecase) validateAssignee(ctx context.Context, raw string) (string, error) {
	id := strings.TrimSpace(raw)
	if id == "" {
		return "", nil
	}
	if !validate.IsUUID(id) {
		return "", apperr.Validation("assigned_to tidak valid")
	}
	exists, err := uc.users.Exists(ctx, id)
	if err != nil {
		return "", err
	}
	if !exists {
		return "", apperr.NotFound("user yang ditugaskan tidak ditemukan")
	}
	return id, nil
}

func normalizeCategory(raw, fallback string) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return fallback, nil
	}
	value, ok := validate.OneOf(raw, "technical", "billing", "feature_request", "account")
	if !ok {
		return "", apperr.Validation("kategori tiket tidak valid")
	}
	return value, nil
}

func normalizePriority(raw, fallback string) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return fallback, nil
	}
	value, ok := validate.OneOf(raw, "low", "normal", "high", "urgent")
	if !ok {
		return "", apperr.Validation("prioritas tiket tidak valid")
	}
	return value, nil
}

func normalizeStatus(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", nil
	}
	value, ok := validate.OneOf(raw, "open", "in_progress", "resolved", "closed")
	if !ok {
		return "", apperr.Validation("status tiket tidak valid")
	}
	return value, nil
}

const ticketNumberAlphabet = "ABCDEFGHJKLMNPQRSTUVWXYZ23456789"

func generateTicketNumber(now time.Time) string {
	buf := make([]byte, 4)
	if _, err := rand.Read(buf); err != nil {
		// crypto/rand failure is practically impossible; fall back to time.
		n := now.UnixNano()
		for i := range buf {
			buf[i] = byte(n >> (i * 8))
		}
	}
	suffix := make([]byte, len(buf))
	for i, b := range buf {
		suffix[i] = ticketNumberAlphabet[int(b)%len(ticketNumberAlphabet)]
	}
	return fmt.Sprintf("TKT-%s-%s", now.UTC().Format("20060102"), suffix)
}

func mapRepoError(err error) error {
	switch {
	case errors.Is(err, repoerr.ErrNotFound):
		return apperr.NotFound("tiket tidak ditemukan")
	case errors.Is(err, repoerr.ErrConflict):
		return apperr.Conflict("nomor tiket sudah terdaftar")
	default:
		return err
	}
}
