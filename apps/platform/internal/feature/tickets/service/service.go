// Package service exposes the support tickets feature over HTTP/JSON and gRPC.
package service

import (
	"context"
	"net/http"
	"strings"

	"github.com/go-kratos/kratos/v2/log"
	kgrpc "github.com/go-kratos/kratos/v2/transport/grpc"
	khttp "github.com/go-kratos/kratos/v2/transport/http"
	"google.golang.org/grpc"

	platformv1 "github.com/edulink/platform/gen/platform/v1"
	"github.com/edulink/platform/internal/feature/tickets/biz"
	"github.com/edulink/platform/internal/shared/apperr"
	"github.com/edulink/platform/internal/shared/authctx"
	"github.com/edulink/platform/internal/shared/grpcx"
	"github.com/edulink/platform/internal/shared/httpx"
	"github.com/edulink/platform/internal/shared/protoconv"
)

// Service implements TicketService over HTTP and gRPC.
type Service struct {
	uc  *biz.Usecase
	log *log.Helper
}

// New builds the tickets service.
func New(uc *biz.Usecase, logger log.Logger) *Service {
	if logger == nil {
		logger = log.DefaultLogger
	}
	return &Service{uc: uc, log: log.NewHelper(logger)}
}

// RegisterHTTP mounts ticket routes on the versioned API router.
func (s *Service) RegisterHTTP(r *khttp.Router) {
	r.POST("/tickets", s.httpCreate)
	r.GET("/tickets", s.httpList)
	r.GET("/tickets/{id}", s.httpGet)
	r.PUT("/tickets/{id}", s.httpUpdate)
	r.DELETE("/tickets/{id}", s.httpDelete)
}

// RegisterGRPC registers the TicketService descriptor on a Kratos gRPC server.
func (s *Service) RegisterGRPC(srv *kgrpc.Server) {
	desc := &grpc.ServiceDesc{
		ServiceName: "edulink.platform.v1.TicketService",
		HandlerType: (*TicketServiceServer)(nil),
		Methods: []grpc.MethodDesc{
			grpcx.Method("CreateTicket", "/edulink.platform.v1.TicketService/CreateTicket",
				func(ctx context.Context, req *platformv1.CreateTicketRequest) (*platformv1.CreateTicketResponse, error) {
					return s.CreateTicket(ctx, req)
				}),
			grpcx.Method("GetTicket", "/edulink.platform.v1.TicketService/GetTicket",
				func(ctx context.Context, req *platformv1.GetTicketRequest) (*platformv1.GetTicketResponse, error) {
					return s.GetTicket(ctx, req)
				}),
			grpcx.Method("ListTickets", "/edulink.platform.v1.TicketService/ListTickets",
				func(ctx context.Context, req *platformv1.ListTicketsRequest) (*platformv1.ListTicketsResponse, error) {
					return s.ListTickets(ctx, req)
				}),
			grpcx.Method("UpdateTicket", "/edulink.platform.v1.TicketService/UpdateTicket",
				func(ctx context.Context, req *platformv1.UpdateTicketRequest) (*platformv1.UpdateTicketResponse, error) {
					return s.UpdateTicket(ctx, req)
				}),
			grpcx.Method("DeleteTicket", "/edulink.platform.v1.TicketService/DeleteTicket",
				func(ctx context.Context, req *platformv1.DeleteTicketRequest) (*platformv1.DeleteTicketResponse, error) {
					return s.DeleteTicket(ctx, req)
				}),
		},
		Streams:  []grpc.StreamDesc{},
		Metadata: "platform/v1/platform.proto",
	}
	srv.RegisterService(desc, s)
}

// CreateTicket creates a ticket whose created_by is the authenticated caller.
func (s *Service) CreateTicket(ctx context.Context, req *platformv1.CreateTicketRequest) (*platformv1.CreateTicketResponse, error) {
	identity, ok := authctx.FromContext(ctx)
	if !ok {
		return nil, apperr.Unauthorized("")
	}
	ticket, err := s.uc.Create(ctx, biz.CreateInput{
		Subject:     req.GetSubject(),
		Description: req.GetDescription(),
		Category:    categoryFromProto(req.GetCategory()),
		Priority:    priorityFromProto(req.GetPriority()),
		AssignedTo:  req.GetAssignedTo(),
		CreatedBy:   identity.UserID,
	})
	if err != nil {
		return nil, err
	}
	return &platformv1.CreateTicketResponse{Ticket: toProtoTicket(ticket)}, nil
}

// GetTicket returns a ticket by id.
func (s *Service) GetTicket(ctx context.Context, req *platformv1.GetTicketRequest) (*platformv1.GetTicketResponse, error) {
	ticket, err := s.uc.Get(ctx, req.GetId())
	if err != nil {
		return nil, err
	}
	return &platformv1.GetTicketResponse{Ticket: toProtoTicket(ticket)}, nil
}

// ListTickets returns filtered tickets.
func (s *Service) ListTickets(ctx context.Context, req *platformv1.ListTicketsRequest) (*platformv1.ListTicketsResponse, error) {
	out, err := s.uc.List(ctx, biz.ListInput{
		Search:   req.GetSearch(),
		Status:   statusFromProto(req.GetStatus()),
		Category: categoryFromProto(req.GetCategory()),
		Priority: priorityFromProto(req.GetPriority()),
		Page:     int(req.GetPage()),
		PageSize: int(req.GetPageSize()),
	})
	if err != nil {
		return nil, err
	}
	resp := &platformv1.ListTicketsResponse{
		Items:    make([]*platformv1.Ticket, 0, len(out.Items)),
		Page:     int32(out.Page),
		PageSize: int32(out.PageSize),
		Total:    out.Total,
	}
	for _, item := range out.Items {
		resp.Items = append(resp.Items, toProtoTicket(item))
	}
	return resp, nil
}

// UpdateTicket updates a ticket.
func (s *Service) UpdateTicket(ctx context.Context, req *platformv1.UpdateTicketRequest) (*platformv1.UpdateTicketResponse, error) {
	ticket, err := s.uc.Update(ctx, biz.UpdateInput{
		ID:          req.GetId(),
		Subject:     req.GetSubject(),
		Description: req.GetDescription(),
		Category:    categoryFromProto(req.GetCategory()),
		Priority:    priorityFromProto(req.GetPriority()),
		Status:      statusFromProto(req.GetStatus()),
		AssignedTo:  req.GetAssignedTo(),
	})
	if err != nil {
		return nil, err
	}
	return &platformv1.UpdateTicketResponse{Ticket: toProtoTicket(ticket)}, nil
}

// DeleteTicket removes a ticket.
func (s *Service) DeleteTicket(ctx context.Context, req *platformv1.DeleteTicketRequest) (*platformv1.DeleteTicketResponse, error) {
	if err := s.uc.Delete(ctx, req.GetId()); err != nil {
		return nil, err
	}
	return &platformv1.DeleteTicketResponse{Id: req.GetId()}, nil
}

func (s *Service) httpCreate(ctx khttp.Context) error {
	var req platformv1.CreateTicketRequest
	if err := httpx.DecodeProto(ctx.Request(), &req); err != nil {
		return httpx.ToKratosError(s.log, err)
	}
	resp, err := s.CreateTicket(ctx.Request().Context(), &req)
	if err != nil {
		return httpx.ToKratosError(s.log, err)
	}
	return httpx.WriteProto(ctx, http.StatusCreated, resp)
}

func (s *Service) httpList(ctx khttp.Context) error {
	status, err := parseStatusQuery(ctx.Query().Get("status"))
	if err != nil {
		return httpx.ToKratosError(s.log, err)
	}
	category, err := parseCategoryQuery(ctx.Query().Get("category"))
	if err != nil {
		return httpx.ToKratosError(s.log, err)
	}
	priority, err := parsePriorityQuery(ctx.Query().Get("priority"))
	if err != nil {
		return httpx.ToKratosError(s.log, err)
	}
	req := &platformv1.ListTicketsRequest{
		Page:     httpx.QueryInt(ctx, "page"),
		PageSize: httpx.QueryInt(ctx, "page_size"),
		Search:   ctx.Query().Get("search"),
		Status:   status,
		Category: category,
		Priority: priority,
	}
	resp, err := s.ListTickets(ctx.Request().Context(), req)
	if err != nil {
		return httpx.ToKratosError(s.log, err)
	}
	return httpx.WriteProto(ctx, http.StatusOK, resp)
}

func (s *Service) httpGet(ctx khttp.Context) error {
	resp, err := s.GetTicket(ctx.Request().Context(), &platformv1.GetTicketRequest{Id: ctx.Vars().Get("id")})
	if err != nil {
		return httpx.ToKratosError(s.log, err)
	}
	return httpx.WriteProto(ctx, http.StatusOK, resp)
}

func (s *Service) httpUpdate(ctx khttp.Context) error {
	var req platformv1.UpdateTicketRequest
	if err := httpx.DecodeProto(ctx.Request(), &req); err != nil {
		return httpx.ToKratosError(s.log, err)
	}
	req.Id = ctx.Vars().Get("id")
	resp, err := s.UpdateTicket(ctx.Request().Context(), &req)
	if err != nil {
		return httpx.ToKratosError(s.log, err)
	}
	return httpx.WriteProto(ctx, http.StatusOK, resp)
}

func (s *Service) httpDelete(ctx khttp.Context) error {
	resp, err := s.DeleteTicket(ctx.Request().Context(), &platformv1.DeleteTicketRequest{Id: ctx.Vars().Get("id")})
	if err != nil {
		return httpx.ToKratosError(s.log, err)
	}
	return httpx.WriteProto(ctx, http.StatusOK, resp)
}

func categoryFromProto(v platformv1.TicketCategory) string {
	switch v {
	case platformv1.TicketCategory_TICKET_CATEGORY_TECHNICAL:
		return "technical"
	case platformv1.TicketCategory_TICKET_CATEGORY_BILLING:
		return "billing"
	case platformv1.TicketCategory_TICKET_CATEGORY_FEATURE_REQUEST:
		return "feature_request"
	case platformv1.TicketCategory_TICKET_CATEGORY_ACCOUNT:
		return "account"
	default:
		return ""
	}
}

func categoryToProto(v string) platformv1.TicketCategory {
	switch v {
	case "technical":
		return platformv1.TicketCategory_TICKET_CATEGORY_TECHNICAL
	case "billing":
		return platformv1.TicketCategory_TICKET_CATEGORY_BILLING
	case "feature_request":
		return platformv1.TicketCategory_TICKET_CATEGORY_FEATURE_REQUEST
	case "account":
		return platformv1.TicketCategory_TICKET_CATEGORY_ACCOUNT
	default:
		return platformv1.TicketCategory_TICKET_CATEGORY_UNSPECIFIED
	}
}

func priorityFromProto(v platformv1.TicketPriority) string {
	switch v {
	case platformv1.TicketPriority_TICKET_PRIORITY_LOW:
		return "low"
	case platformv1.TicketPriority_TICKET_PRIORITY_NORMAL:
		return "normal"
	case platformv1.TicketPriority_TICKET_PRIORITY_HIGH:
		return "high"
	case platformv1.TicketPriority_TICKET_PRIORITY_URGENT:
		return "urgent"
	default:
		return ""
	}
}

func priorityToProto(v string) platformv1.TicketPriority {
	switch v {
	case "low":
		return platformv1.TicketPriority_TICKET_PRIORITY_LOW
	case "normal":
		return platformv1.TicketPriority_TICKET_PRIORITY_NORMAL
	case "high":
		return platformv1.TicketPriority_TICKET_PRIORITY_HIGH
	case "urgent":
		return platformv1.TicketPriority_TICKET_PRIORITY_URGENT
	default:
		return platformv1.TicketPriority_TICKET_PRIORITY_UNSPECIFIED
	}
}

func statusFromProto(v platformv1.TicketStatus) string {
	switch v {
	case platformv1.TicketStatus_TICKET_STATUS_OPEN:
		return "open"
	case platformv1.TicketStatus_TICKET_STATUS_IN_PROGRESS:
		return "in_progress"
	case platformv1.TicketStatus_TICKET_STATUS_RESOLVED:
		return "resolved"
	case platformv1.TicketStatus_TICKET_STATUS_CLOSED:
		return "closed"
	default:
		return ""
	}
}

func statusToProto(v string) platformv1.TicketStatus {
	switch v {
	case "open":
		return platformv1.TicketStatus_TICKET_STATUS_OPEN
	case "in_progress":
		return platformv1.TicketStatus_TICKET_STATUS_IN_PROGRESS
	case "resolved":
		return platformv1.TicketStatus_TICKET_STATUS_RESOLVED
	case "closed":
		return platformv1.TicketStatus_TICKET_STATUS_CLOSED
	default:
		return platformv1.TicketStatus_TICKET_STATUS_UNSPECIFIED
	}
}

func parseCategoryQuery(raw string) (platformv1.TicketCategory, error) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "":
		return platformv1.TicketCategory_TICKET_CATEGORY_UNSPECIFIED, nil
	case "technical", "ticket_category_technical":
		return platformv1.TicketCategory_TICKET_CATEGORY_TECHNICAL, nil
	case "billing", "ticket_category_billing":
		return platformv1.TicketCategory_TICKET_CATEGORY_BILLING, nil
	case "feature_request", "ticket_category_feature_request":
		return platformv1.TicketCategory_TICKET_CATEGORY_FEATURE_REQUEST, nil
	case "account", "ticket_category_account":
		return platformv1.TicketCategory_TICKET_CATEGORY_ACCOUNT, nil
	default:
		return 0, apperr.Validation("kategori tiket tidak valid")
	}
}

func parsePriorityQuery(raw string) (platformv1.TicketPriority, error) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "":
		return platformv1.TicketPriority_TICKET_PRIORITY_UNSPECIFIED, nil
	case "low", "ticket_priority_low":
		return platformv1.TicketPriority_TICKET_PRIORITY_LOW, nil
	case "normal", "ticket_priority_normal":
		return platformv1.TicketPriority_TICKET_PRIORITY_NORMAL, nil
	case "high", "ticket_priority_high":
		return platformv1.TicketPriority_TICKET_PRIORITY_HIGH, nil
	case "urgent", "ticket_priority_urgent":
		return platformv1.TicketPriority_TICKET_PRIORITY_URGENT, nil
	default:
		return 0, apperr.Validation("prioritas tiket tidak valid")
	}
}

func parseStatusQuery(raw string) (platformv1.TicketStatus, error) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "":
		return platformv1.TicketStatus_TICKET_STATUS_UNSPECIFIED, nil
	case "open", "ticket_status_open":
		return platformv1.TicketStatus_TICKET_STATUS_OPEN, nil
	case "in_progress", "ticket_status_in_progress":
		return platformv1.TicketStatus_TICKET_STATUS_IN_PROGRESS, nil
	case "resolved", "ticket_status_resolved":
		return platformv1.TicketStatus_TICKET_STATUS_RESOLVED, nil
	case "closed", "ticket_status_closed":
		return platformv1.TicketStatus_TICKET_STATUS_CLOSED, nil
	default:
		return 0, apperr.Validation("status tiket tidak valid")
	}
}

func toProtoTicket(ticket *biz.Ticket) *platformv1.Ticket {
	if ticket == nil {
		return nil
	}
	return &platformv1.Ticket{
		Id:            ticket.ID,
		TicketNumber:  ticket.TicketNumber,
		Subject:       ticket.Subject,
		Description:   ticket.Description,
		Category:      categoryToProto(ticket.Category),
		Priority:      priorityToProto(ticket.Priority),
		Status:        statusToProto(ticket.Status),
		CreatedBy:     ticket.CreatedBy,
		AssignedTo:    ticket.AssignedTo,
		ResolvedAt:    protoconv.TimestampPtr(ticket.ResolvedAt),
		ClosedAt:      protoconv.TimestampPtr(ticket.ClosedAt),
		LastMessageAt: protoconv.TimestampPtr(ticket.LastMessageAt),
		CreatedAt:     protoconv.Timestamp(ticket.CreatedAt),
		UpdatedAt:     protoconv.Timestamp(ticket.UpdatedAt),
	}
}

// TicketServiceServer is the gRPC service interface matching platform.proto.
type TicketServiceServer interface {
	CreateTicket(context.Context, *platformv1.CreateTicketRequest) (*platformv1.CreateTicketResponse, error)
	GetTicket(context.Context, *platformv1.GetTicketRequest) (*platformv1.GetTicketResponse, error)
	ListTickets(context.Context, *platformv1.ListTicketsRequest) (*platformv1.ListTicketsResponse, error)
	UpdateTicket(context.Context, *platformv1.UpdateTicketRequest) (*platformv1.UpdateTicketResponse, error)
	DeleteTicket(context.Context, *platformv1.DeleteTicketRequest) (*platformv1.DeleteTicketResponse, error)
}
