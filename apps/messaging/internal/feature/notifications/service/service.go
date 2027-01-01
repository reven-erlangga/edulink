package service

import (
	"net/http"
	"strings"

	"github.com/go-kratos/kratos/v2/log"
	khttp "github.com/go-kratos/kratos/v2/transport/http"

	"github.com/edulink/messaging/internal/feature/notifications/biz"
	"github.com/edulink/messaging/internal/shared/apperr"
	"github.com/edulink/messaging/internal/shared/httpx"
)

type Service struct {
	uc  *biz.Usecase
	log *log.Helper
}

func New(uc *biz.Usecase, logger log.Logger) *Service {
	if logger == nil {
		logger = log.DefaultLogger
	}
	return &Service{uc: uc, log: log.NewHelper(logger)}
}

func (s *Service) Register(r *khttp.Router) {
	r.GET("/notifications", s.httpList)
	r.GET("/notifications/unread-count", s.httpUnreadCount)
	r.POST("/notifications/read-all", s.httpMarkAllRead)
	r.POST("/notifications/{id}/read", s.httpMarkRead)
	r.POST("/notifications", s.httpCreate)
}

type notificationResponse struct {
	ID        string  `json:"id"`
	SchoolID  *string `json:"school_id,omitempty"`
	UserID    string  `json:"user_id"`
	Title     string  `json:"title"`
	Body      string  `json:"body"`
	Category  string  `json:"category"`
	Link      *string `json:"link"`
	IsRead    bool    `json:"is_read"`
	ReadAt    *string `json:"read_at,omitempty"`
	CreatedAt string  `json:"created_at"`
}

func toResponse(n *biz.Notification) notificationResponse {
	r := notificationResponse{
		ID:        n.ID,
		SchoolID:  n.SchoolID,
		UserID:    n.UserID,
		Title:     n.Title,
		Body:      n.Body,
		Category:  n.Category,
		Link:      n.Link,
		IsRead:    n.IsRead,
		CreatedAt: n.CreatedAt.UTC().Format("2006-01-02T15:04:05.999999999Z07:00"),
	}
	if n.ReadAt != nil {
		v := n.ReadAt.UTC().Format("2006-01-02T15:04:05.999999999Z07:00")
		r.ReadAt = &v
	}
	return r
}

func (s *Service) httpList(ctx khttp.Context) error {
	unread := parseBool(ctx.Query().Get("unread_only"))
	rows, err := s.uc.List(ctx.Request().Context(), unread)
	if err != nil {
		return httpx.ToKratosError(s.log, err)
	}
	items := make([]notificationResponse, 0, len(rows))
	for _, n := range rows {
		items = append(items, toResponse(n))
	}
	return ctx.JSON(http.StatusOK, map[string]any{"items": items})
}

func (s *Service) httpUnreadCount(ctx khttp.Context) error {
	count, err := s.uc.UnreadCount(ctx.Request().Context())
	if err != nil {
		return httpx.ToKratosError(s.log, err)
	}
	return ctx.JSON(http.StatusOK, map[string]any{"unread_count": count})
}

func (s *Service) httpMarkRead(ctx khttp.Context) error {
	if err := s.uc.MarkRead(ctx.Request().Context(), ctx.Vars().Get("id")); err != nil {
		return httpx.ToKratosError(s.log, err)
	}
	return ctx.JSON(http.StatusOK, map[string]any{"ok": true})
}

func (s *Service) httpMarkAllRead(ctx khttp.Context) error {
	if err := s.uc.MarkAllRead(ctx.Request().Context()); err != nil {
		return httpx.ToKratosError(s.log, err)
	}
	return ctx.JSON(http.StatusOK, map[string]any{"ok": true})
}

type createRequest struct {
	UserID   string `json:"user_id"`
	Title    string `json:"title"`
	Body     string `json:"body"`
	Category string `json:"category"`
	Link     string `json:"link"`
	SchoolID string `json:"school_id"`
}

func (s *Service) httpCreate(ctx khttp.Context) error {
	var req createRequest
	if err := ctx.Bind(&req); err != nil {
		return httpx.ToKratosError(s.log, apperr.Validation("body JSON tidak valid"))
	}
	n, err := s.uc.Create(ctx.Request().Context(), biz.CreateInput{
		UserID: req.UserID, Title: req.Title, Body: req.Body, Category: req.Category, Link: req.Link, SchoolID: req.SchoolID,
	})
	if err != nil {
		return httpx.ToKratosError(s.log, err)
	}
	return ctx.JSON(http.StatusCreated, toResponse(n))
}

func parseBool(raw string) bool {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "1", "true", "yes", "on":
		return true
	default:
		return false
	}
}
