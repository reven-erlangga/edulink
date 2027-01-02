package biz_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/edulink/platform/internal/feature/tickets/biz"
	ticketsdata "github.com/edulink/platform/internal/feature/tickets/data"
	"github.com/edulink/platform/internal/shared/repoerr"
)

func TestTicketsCreateDefaultsAndValidation(t *testing.T) {
	ctx := context.Background()
	users, _ := newUsersUsecase()
	creator := mustCreateUser(t, users, "creator@example.com")
	assignee := mustCreateUser(t, users, "assignee@example.com")
	uc := biz.NewUsecase(ticketsdata.NewMemoryRepository(), users)

	ticket, err := uc.Create(ctx, biz.CreateInput{
		Subject: "Tidak bisa login", Description: "Muncul pesan kesalahan",
		CreatedBy: creator.ID, AssignedTo: assignee.ID,
	})
	if err != nil {
		t.Fatalf("create ticket: %v", err)
	}
	if ticket.Category != "technical" || ticket.Priority != "normal" || ticket.Status != "open" {
		t.Fatalf("ticket defaults = %+v", ticket)
	}
	if !strings.HasPrefix(ticket.TicketNumber, "TKT-"+time.Now().UTC().Format("20060102")+"-") {
		t.Fatalf("ticket number = %q", ticket.TicketNumber)
	}
	if len(ticket.TicketNumber) != len("TKT-20270101-ABCD") {
		t.Fatalf("ticket number length = %d", len(ticket.TicketNumber))
	}
	if ticket.CreatedBy != creator.ID || ticket.AssignedTo != assignee.ID {
		t.Fatalf("ticket users = created_by=%s assigned_to=%s", ticket.CreatedBy, ticket.AssignedTo)
	}

	_, err = uc.Create(ctx, biz.CreateInput{Subject: "", Description: "x", CreatedBy: creator.ID})
	requireAppError(t, err, 400, "VALIDATION_FAILED")
	_, err = uc.Create(ctx, biz.CreateInput{Subject: "x", Description: "", CreatedBy: creator.ID})
	requireAppError(t, err, 400, "VALIDATION_FAILED")
	_, err = uc.Create(ctx, biz.CreateInput{
		Subject: "x", Description: "y", Category: "other", CreatedBy: creator.ID,
	})
	requireAppError(t, err, 400, "VALIDATION_FAILED")
	_, err = uc.Create(ctx, biz.CreateInput{
		Subject: "x", Description: "y", Priority: "critical", CreatedBy: creator.ID,
	})
	requireAppError(t, err, 400, "VALIDATION_FAILED")
	_, err = uc.Create(ctx, biz.CreateInput{
		Subject: "x", Description: "y", CreatedBy: creator.ID, AssignedTo: "bad",
	})
	requireAppError(t, err, 400, "VALIDATION_FAILED")
	_, err = uc.Create(ctx, biz.CreateInput{
		Subject: "x", Description: "y", CreatedBy: creator.ID,
		AssignedTo: "11111111-1111-4111-8111-111111111111",
	})
	requireAppError(t, err, 404, "NOT_FOUND")
	_, err = uc.Create(ctx, biz.CreateInput{
		Subject: "x", Description: "y", CreatedBy: "11111111-1111-4111-8111-111111111111",
	})
	requireAppError(t, err, 404, "NOT_FOUND")
	_, err = uc.Create(ctx, biz.CreateInput{
		Subject: "x", Description: "y", CreatedBy: "bad",
	})
	requireAppError(t, err, 401, "UNAUTHORIZED")
}

func TestTicketsUpdateStatusTimestampsFiltersAndDelete(t *testing.T) {
	ctx := context.Background()
	users, _ := newUsersUsecase()
	creator := mustCreateUser(t, users, "creator@example.com")
	assignee := mustCreateUser(t, users, "assignee@example.com")
	uc := biz.NewUsecase(ticketsdata.NewMemoryRepository(), users)

	ticket, err := uc.Create(ctx, biz.CreateInput{
		Subject: "Tagihan ganda", Description: "Terjadi dua tagihan", Category: "billing",
		Priority: "high", CreatedBy: creator.ID,
	})
	if err != nil {
		t.Fatalf("create ticket: %v", err)
	}

	resolved, err := uc.Update(ctx, biz.UpdateInput{
		ID: ticket.ID, Subject: ticket.Subject, Description: ticket.Description,
		Priority: "urgent", Status: "resolved", AssignedTo: assignee.ID,
	})
	if err != nil {
		t.Fatalf("resolve ticket: %v", err)
	}
	if resolved.Status != "resolved" || resolved.ResolvedAt == nil || resolved.ClosedAt != nil {
		t.Fatalf("resolved ticket = %+v", resolved)
	}
	if resolved.Priority != "urgent" || resolved.Category != "billing" || resolved.AssignedTo != assignee.ID {
		t.Fatalf("resolved fields = %+v", resolved)
	}

	firstResolvedAt := *resolved.ResolvedAt
	closed, err := uc.Update(ctx, biz.UpdateInput{
		ID: ticket.ID, Subject: "Tagihan ganda", Description: "Terjadi dua tagihan", Status: "closed",
	})
	if err != nil {
		t.Fatalf("close ticket: %v", err)
	}
	if closed.ClosedAt == nil || closed.ResolvedAt == nil || !closed.ResolvedAt.Equal(firstResolvedAt) {
		t.Fatalf("closed ticket = %+v", closed)
	}
	if closed.AssignedTo != "" {
		t.Fatalf("expected assignee cleared, got %q", closed.AssignedTo)
	}

	reopened, err := uc.Update(ctx, biz.UpdateInput{
		ID: ticket.ID, Subject: "Tagihan ganda", Description: "Terjadi dua tagihan", Status: "in_progress",
	})
	if err != nil {
		t.Fatalf("reopen ticket: %v", err)
	}
	if reopened.ResolvedAt != nil || reopened.ClosedAt != nil {
		t.Fatalf("reopened ticket timestamps = %+v", reopened)
	}

	second, err := uc.Create(ctx, biz.CreateInput{
		Subject: "Fitur baru", Description: "Minta laporan", Category: "feature_request",
		CreatedBy: creator.ID,
	})
	if err != nil {
		t.Fatalf("create second ticket: %v", err)
	}

	filtered, err := uc.List(ctx, biz.ListInput{
		Status: "in_progress", Category: "billing", Priority: "urgent", Search: "Tagihan",
	})
	if err != nil || filtered.Total != 1 || filtered.Items[0].ID != ticket.ID {
		t.Fatalf("filtered list = %+v, %v", filtered, err)
	}
	searched, err := uc.List(ctx, biz.ListInput{Search: "laporan", Page: 1, PageSize: 1})
	if err != nil || searched.Total != 1 || searched.Items[0].ID != second.ID {
		t.Fatalf("search list = %+v, %v", searched, err)
	}
	_, err = uc.List(ctx, biz.ListInput{Status: "unknown"})
	requireAppError(t, err, 400, "VALIDATION_FAILED")
	_, err = uc.List(ctx, biz.ListInput{Category: "unknown"})
	requireAppError(t, err, 400, "VALIDATION_FAILED")
	_, err = uc.List(ctx, biz.ListInput{Priority: "unknown"})
	requireAppError(t, err, 400, "VALIDATION_FAILED")

	_, err = uc.Update(ctx, biz.UpdateInput{ID: ticket.ID, Subject: "", Description: "x"})
	requireAppError(t, err, 400, "VALIDATION_FAILED")
	_, err = uc.Update(ctx, biz.UpdateInput{
		ID: ticket.ID, Subject: "x", Description: "y", Status: "unknown",
	})
	requireAppError(t, err, 400, "VALIDATION_FAILED")
	_, err = uc.Update(ctx, biz.UpdateInput{ID: "bad", Subject: "x", Description: "y"})
	requireAppError(t, err, 400, "VALIDATION_FAILED")
	_, err = uc.Update(ctx, biz.UpdateInput{
		ID: "11111111-1111-4111-8111-111111111111", Subject: "x", Description: "y",
	})
	requireAppError(t, err, 404, "NOT_FOUND")

	if err := uc.Delete(ctx, ticket.ID); err != nil {
		t.Fatalf("delete ticket: %v", err)
	}
	_, err = uc.Get(ctx, ticket.ID)
	requireAppError(t, err, 404, "NOT_FOUND")
	err = uc.Delete(ctx, ticket.ID)
	requireAppError(t, err, 404, "NOT_FOUND")
}

type flakyTicketRepo struct {
	biz.Repository
	failures int
}

func (r *flakyTicketRepo) Create(ctx context.Context, ticket *biz.Ticket) error {
	if r.failures > 0 {
		r.failures--
		return repoerr.ErrConflict
	}
	return r.Repository.Create(ctx, ticket)
}

func TestTicketsRetryOnTicketNumberConflict(t *testing.T) {
	ctx := context.Background()
	users, _ := newUsersUsecase()
	creator := mustCreateUser(t, users, "retry@example.com")

	repo := &flakyTicketRepo{Repository: ticketsdata.NewMemoryRepository(), failures: 2}
	uc := biz.NewUsecase(repo, users)
	ticket, err := uc.Create(ctx, biz.CreateInput{
		Subject: "Retry", Description: "Retries conflicting ticket numbers", CreatedBy: creator.ID,
	})
	if err != nil {
		t.Fatalf("create with retries: %v", err)
	}
	if ticket.TicketNumber == "" {
		t.Fatal("missing ticket number after retries")
	}

	exhausted := &flakyTicketRepo{Repository: ticketsdata.NewMemoryRepository(), failures: 10}
	ucExhausted := biz.NewUsecase(exhausted, users)
	_, err = ucExhausted.Create(ctx, biz.CreateInput{
		Subject: "Exhausted", Description: "Conflicts forever", CreatedBy: creator.ID,
	})
	requireAppError(t, err, 409, "CONFLICT")
}
