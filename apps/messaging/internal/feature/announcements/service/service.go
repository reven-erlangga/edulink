package service

import (
	"net/http"

	"github.com/go-kratos/kratos/v2/log"
	khttp "github.com/go-kratos/kratos/v2/transport/http"

	"github.com/edulink/messaging/internal/feature/announcements/biz"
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
	r.GET("/announcements", s.httpList)
	r.POST("/announcements", s.httpCreate)
}

type announcementResponse struct {
	ID          string  `json:"id"`
	SchoolID    *string `json:"school_id"`
	ClassID     *string `json:"class_id"`
	AuthorID    string  `json:"author_id"`
	Title       string  `json:"title"`
	Body        string  `json:"body"`
	Audience    string  `json:"audience"`
	IsPinned    bool    `json:"is_pinned"`
	PublishedAt string  `json:"published_at"`
}

func toResponse(a *biz.Announcement) announcementResponse {
	return announcementResponse{
		ID: a.ID, SchoolID: a.SchoolID, ClassID: a.ClassID, AuthorID: a.AuthorID,
		Title: a.Title, Body: a.Body, Audience: a.Audience, IsPinned: a.IsPinned,
		PublishedAt: a.PublishedAt.UTC().Format("2006-01-02T15:04:05.999999999Z07:00"),
	}
}

func (s *Service) httpList(ctx khttp.Context) error {
	rows, err := s.uc.List(ctx.Request().Context())
	if err != nil {
		return httpx.ToKratosError(s.log, err)
	}
	items := make([]announcementResponse, 0, len(rows))
	for _, a := range rows {
		items = append(items, toResponse(a))
	}
	return ctx.JSON(http.StatusOK, map[string]any{"items": items})
}

type createRequest struct {
	Title        string   `json:"title"`
	Body         string   `json:"body"`
	Audience     string   `json:"audience"`
	SchoolID     string   `json:"school_id"`
	ClassID      string   `json:"class_id"`
	IsPinned     bool     `json:"is_pinned"`
	RecipientIDs []string `json:"recipient_ids"`
}

func (s *Service) httpCreate(ctx khttp.Context) error {
	var req createRequest
	if err := ctx.Bind(&req); err != nil {
		return httpx.ToKratosError(s.log, apperr.Validation("body JSON tidak valid"))
	}
	ann, err := s.uc.Create(ctx.Request().Context(), biz.CreateInput{
		Title: req.Title, Body: req.Body, Audience: req.Audience,
		SchoolID: req.SchoolID, ClassID: req.ClassID, IsPinned: req.IsPinned,
		RecipientIDs: req.RecipientIDs,
	})
	if err != nil {
		return httpx.ToKratosError(s.log, err)
	}
	return ctx.JSON(http.StatusCreated, toResponse(ann))
}
