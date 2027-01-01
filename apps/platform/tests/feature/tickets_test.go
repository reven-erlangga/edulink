package feature_test

import (
	"net/http"
	"strings"
	"testing"
	"time"

	"google.golang.org/grpc/codes"

	platformv1 "github.com/edulink/platform/gen/platform/v1"
	"github.com/edulink/platform/tests/testutil"
)

func TestTicketsHTTPLifecycleAndFilters(t *testing.T) {
	s := newStack(t)
	operator := testutil.AccessToken(operatorID)
	creator := createUserHTTP(t, s, operator, "ticket-creator@example.com", "staff")
	assignee := createUserHTTP(t, s, operator, "ticket-assignee@example.com", "it")
	creatorToken := testutil.AccessToken(creator.Id)

	// Creator must exist in the database.
	ghostToken := testutil.AccessToken("11111111-1111-4111-8111-111111111111")
	s.requireError(s.do(http.MethodPost, "/tickets", ghostToken, map[string]any{
		"subject": "Ghost", "description": "No user",
	}), http.StatusNotFound, "NOT_FOUND")

	// Validation errors.
	s.requireError(s.do(http.MethodPost, "/tickets", creatorToken, map[string]any{
		"subject": "", "description": "x",
	}), http.StatusBadRequest, "VALIDATION_FAILED")
	s.requireError(s.do(http.MethodPost, "/tickets", creatorToken, map[string]any{
		"subject": "x", "description": "",
	}), http.StatusBadRequest, "VALIDATION_FAILED")
	s.requireError(s.do(http.MethodPost, "/tickets", creatorToken, map[string]any{
		"subject": "x", "description": "y", "assigned_to": "not-a-uuid",
	}), http.StatusBadRequest, "VALIDATION_FAILED")
	s.requireError(s.do(http.MethodPost, "/tickets", creatorToken, map[string]any{
		"subject": "x", "description": "y", "assigned_to": "11111111-1111-4111-8111-111111111111",
	}), http.StatusNotFound, "NOT_FOUND")

	// Create with explicit enums and assignee.
	var created platformv1.CreateTicketResponse
	r := s.do(http.MethodPost, "/tickets", creatorToken, map[string]any{
		"subject":     "  Tagihan ganda  ",
		"description": "Terjadi dua tagihan pada bulan ini",
		"category":    "TICKET_CATEGORY_BILLING",
		"priority":    "TICKET_PRIORITY_HIGH",
		"assigned_to": assignee.Id,
	})
	s.requireStatus(r, http.StatusCreated)
	r.decode(t, &created)
	ticket := created.Ticket
	if ticket.Subject != "Tagihan ganda" || ticket.Category != platformv1.TicketCategory_TICKET_CATEGORY_BILLING ||
		ticket.Priority != platformv1.TicketPriority_TICKET_PRIORITY_HIGH ||
		ticket.Status != platformv1.TicketStatus_TICKET_STATUS_OPEN {
		t.Fatalf("created ticket = %+v", ticket)
	}
	if ticket.CreatedBy != creator.Id || ticket.AssignedTo != assignee.Id {
		t.Fatalf("created_by/assigned_to = %q/%q", ticket.CreatedBy, ticket.AssignedTo)
	}
	prefix := "TKT-" + time.Now().UTC().Format("20060102") + "-"
	if !strings.HasPrefix(ticket.TicketNumber, prefix) {
		t.Fatalf("ticket_number = %q, want prefix %q", ticket.TicketNumber, prefix)
	}
	if len(ticket.TicketNumber) != len("TKT-20270101-ABCD") {
		t.Fatalf("ticket_number length = %d", len(ticket.TicketNumber))
	}

	// Wire format uses proto enum names.
	wire := r.asMap(t)
	ticketMap := wire["ticket"].(map[string]any)
	if ticketMap["status"] != "TICKET_STATUS_OPEN" || ticketMap["category"] != "TICKET_CATEGORY_BILLING" {
		t.Fatalf("unexpected ticket enum wire format: %s", r.body)
	}

	// Defaults.
	var defaults platformv1.CreateTicketResponse
	r = s.do(http.MethodPost, "/tickets", creatorToken, map[string]any{
		"subject": "Fitur baru", "description": "Minta laporan bulanan",
	})
	s.requireStatus(r, http.StatusCreated)
	r.decode(t, &defaults)
	if defaults.Ticket.Category != platformv1.TicketCategory_TICKET_CATEGORY_TECHNICAL ||
		defaults.Ticket.Priority != platformv1.TicketPriority_TICKET_PRIORITY_NORMAL ||
		defaults.Ticket.Status != platformv1.TicketStatus_TICKET_STATUS_OPEN ||
		defaults.Ticket.AssignedTo != "" {
		t.Fatalf("default ticket = %+v", defaults.Ticket)
	}

	// Get.
	var got platformv1.GetTicketResponse
	r = s.do(http.MethodGet, "/tickets/"+ticket.Id, creatorToken, nil)
	s.requireStatus(r, http.StatusOK)
	r.decode(t, &got)
	if got.Ticket.Id != ticket.Id {
		t.Fatalf("GetTicket = %+v", got.Ticket)
	}
	s.requireError(s.do(http.MethodGet, "/tickets/not-a-uuid", creatorToken, nil), http.StatusBadRequest, "VALIDATION_FAILED")
	s.requireError(s.do(http.MethodGet, "/tickets/11111111-1111-4111-8111-111111111111", creatorToken, nil), http.StatusNotFound, "NOT_FOUND")

	// List filters with friendly query names and enum query names.
	var filtered platformv1.ListTicketsResponse
	r = s.do(http.MethodGet, "/tickets?status=open&category=billing&priority=high&search=Tagihan", creatorToken, nil)
	s.requireStatus(r, http.StatusOK)
	r.decode(t, &filtered)
	if filtered.Total != 1 || filtered.Items[0].Id != ticket.Id {
		t.Fatalf("filtered tickets = %+v", &filtered)
	}
	var enumFiltered platformv1.ListTicketsResponse
	r = s.do(http.MethodGet, "/tickets?status=TICKET_STATUS_OPEN&category=TICKET_CATEGORY_TECHNICAL", creatorToken, nil)
	s.requireStatus(r, http.StatusOK)
	r.decode(t, &enumFiltered)
	if enumFiltered.Total != 1 || enumFiltered.Items[0].Id != defaults.Ticket.Id {
		t.Fatalf("enum filtered tickets = %+v", &enumFiltered)
	}
	s.requireError(s.do(http.MethodGet, "/tickets?status=unknown", creatorToken, nil), http.StatusBadRequest, "VALIDATION_FAILED")
	s.requireError(s.do(http.MethodGet, "/tickets?category=unknown", creatorToken, nil), http.StatusBadRequest, "VALIDATION_FAILED")
	s.requireError(s.do(http.MethodGet, "/tickets?priority=unknown", creatorToken, nil), http.StatusBadRequest, "VALIDATION_FAILED")

	// Resolve sets resolved_at and keeps category/priority when empty.
	var resolved platformv1.UpdateTicketResponse
	r = s.do(http.MethodPut, "/tickets/"+ticket.Id, creatorToken, map[string]any{
		"subject":     "Tagihan ganda",
		"description": "Sudah dicek",
		"status":      "TICKET_STATUS_RESOLVED",
		"assigned_to": assignee.Id,
	})
	s.requireStatus(r, http.StatusOK)
	r.decode(t, &resolved)
	if resolved.Ticket.Status != platformv1.TicketStatus_TICKET_STATUS_RESOLVED ||
		resolved.Ticket.ResolvedAt == nil || resolved.Ticket.ClosedAt != nil {
		t.Fatalf("resolved ticket = %+v", resolved.Ticket)
	}
	if resolved.Ticket.Category != platformv1.TicketCategory_TICKET_CATEGORY_BILLING ||
		resolved.Ticket.Priority != platformv1.TicketPriority_TICKET_PRIORITY_HIGH {
		t.Fatalf("update should preserve category/priority: %+v", resolved.Ticket)
	}
	firstResolvedAt := resolved.Ticket.ResolvedAt.AsTime()

	// Close keeps resolved_at and sets closed_at; empty assigned_to clears it.
	var closed platformv1.UpdateTicketResponse
	r = s.do(http.MethodPut, "/tickets/"+ticket.Id, creatorToken, map[string]any{
		"subject": "Tagihan ganda", "description": "Selesai",
		"status": "TICKET_STATUS_CLOSED",
	})
	s.requireStatus(r, http.StatusOK)
	r.decode(t, &closed)
	if closed.Ticket.ClosedAt == nil || closed.Ticket.ResolvedAt == nil ||
		!closed.Ticket.ResolvedAt.AsTime().Equal(firstResolvedAt) {
		t.Fatalf("closed ticket timestamps = %+v", closed.Ticket)
	}
	if closed.Ticket.AssignedTo != "" {
		t.Fatalf("expected cleared assignee, got %q", closed.Ticket.AssignedTo)
	}

	// Reopen clears resolved_at and closed_at.
	var reopened platformv1.UpdateTicketResponse
	r = s.do(http.MethodPut, "/tickets/"+ticket.Id, creatorToken, map[string]any{
		"subject": "Tagihan ganda", "description": "Dibuka lagi",
		"status": "TICKET_STATUS_IN_PROGRESS",
	})
	s.requireStatus(r, http.StatusOK)
	r.decode(t, &reopened)
	if reopened.Ticket.ResolvedAt != nil || reopened.Ticket.ClosedAt != nil {
		t.Fatalf("reopened ticket timestamps = %+v", reopened.Ticket)
	}
	if reopened.Ticket.Status != platformv1.TicketStatus_TICKET_STATUS_IN_PROGRESS {
		t.Fatalf("reopened status = %v", reopened.Ticket.Status)
	}

	s.requireError(s.do(http.MethodPut, "/tickets/"+ticket.Id, creatorToken, map[string]any{
		"subject": "", "description": "x",
	}), http.StatusBadRequest, "VALIDATION_FAILED")
	s.requireError(s.do(http.MethodPut, "/tickets/11111111-1111-4111-8111-111111111111", creatorToken, map[string]any{
		"subject": "x", "description": "y",
	}), http.StatusNotFound, "NOT_FOUND")

	// Delete.
	var deleted platformv1.DeleteTicketResponse
	r = s.do(http.MethodDelete, "/tickets/"+ticket.Id, creatorToken, nil)
	s.requireStatus(r, http.StatusOK)
	r.decode(t, &deleted)
	if deleted.Id != ticket.Id {
		t.Fatalf("deleted id = %q", deleted.Id)
	}
	s.requireError(s.do(http.MethodGet, "/tickets/"+ticket.Id, creatorToken, nil), http.StatusNotFound, "NOT_FOUND")
	s.requireError(s.do(http.MethodDelete, "/tickets/"+ticket.Id, creatorToken, nil), http.StatusNotFound, "NOT_FOUND")
}

func TestTicketsGRPC(t *testing.T) {
	s := newStack(t)
	operator := testutil.AccessToken(operatorID)
	creator := createUserHTTP(t, s, operator, "ticket-grpc@example.com", "staff")
	creatorToken := testutil.AccessToken(creator.Id)

	var created platformv1.CreateTicketResponse
	if err := s.grpcCall(creatorToken, grpcMethod("TicketService", "CreateTicket"),
		&platformv1.CreateTicketRequest{
			Subject:     "Masalah akun",
			Description: "Tidak bisa masuk",
			Category:    platformv1.TicketCategory_TICKET_CATEGORY_ACCOUNT,
			Priority:    platformv1.TicketPriority_TICKET_PRIORITY_URGENT,
		}, &created); err != nil {
		t.Fatalf("CreateTicket gRPC: %v", err)
	}
	id := created.Ticket.Id
	if created.Ticket.Status != platformv1.TicketStatus_TICKET_STATUS_OPEN ||
		created.Ticket.CreatedBy != creator.Id {
		t.Fatalf("created gRPC ticket = %+v", created.Ticket)
	}

	var got platformv1.GetTicketResponse
	if err := s.grpcCall(creatorToken, grpcMethod("TicketService", "GetTicket"),
		&platformv1.GetTicketRequest{Id: id}, &got); err != nil {
		t.Fatalf("GetTicket gRPC: %v", err)
	}
	if got.Ticket.Subject != "Masalah akun" {
		t.Fatalf("GetTicket gRPC = %+v", got.Ticket)
	}

	var list platformv1.ListTicketsResponse
	if err := s.grpcCall(creatorToken, grpcMethod("TicketService", "ListTickets"),
		&platformv1.ListTicketsRequest{
			Status:   platformv1.TicketStatus_TICKET_STATUS_OPEN,
			Category: platformv1.TicketCategory_TICKET_CATEGORY_ACCOUNT,
			Priority: platformv1.TicketPriority_TICKET_PRIORITY_URGENT,
			Page:     1,
			PageSize: 10,
		}, &list); err != nil {
		t.Fatalf("ListTickets gRPC: %v", err)
	}
	if list.Total != 1 || len(list.Items) != 1 {
		t.Fatalf("ListTickets gRPC = %+v", &list)
	}

	var updated platformv1.UpdateTicketResponse
	if err := s.grpcCall(creatorToken, grpcMethod("TicketService", "UpdateTicket"),
		&platformv1.UpdateTicketRequest{
			Id:          id,
			Subject:     "Masalah akun",
			Description: "Sudah ditangani",
			Status:      platformv1.TicketStatus_TICKET_STATUS_RESOLVED,
		}, &updated); err != nil {
		t.Fatalf("UpdateTicket gRPC: %v", err)
	}
	if updated.Ticket.Status != platformv1.TicketStatus_TICKET_STATUS_RESOLVED || updated.Ticket.ResolvedAt == nil {
		t.Fatalf("UpdateTicket gRPC = %+v", updated.Ticket)
	}

	ghostErr := s.grpcCall(testutil.AccessToken("11111111-1111-4111-8111-111111111111"),
		grpcMethod("TicketService", "CreateTicket"),
		&platformv1.CreateTicketRequest{Subject: "x", Description: "y"},
		&platformv1.CreateTicketResponse{})
	s.requireGRPCCode(ghostErr, codes.NotFound)

	invalidErr := s.grpcCall(creatorToken, grpcMethod("TicketService", "CreateTicket"),
		&platformv1.CreateTicketRequest{Subject: "", Description: "y"},
		&platformv1.CreateTicketResponse{})
	s.requireGRPCCode(invalidErr, codes.InvalidArgument)

	if err := s.grpcCall(creatorToken, grpcMethod("TicketService", "DeleteTicket"),
		&platformv1.DeleteTicketRequest{Id: id}, &platformv1.DeleteTicketResponse{}); err != nil {
		t.Fatalf("DeleteTicket gRPC: %v", err)
	}
}
