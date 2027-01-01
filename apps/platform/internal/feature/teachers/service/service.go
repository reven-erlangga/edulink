// Package service exposes teacher profiles over Kratos HTTP/JSON.
package service

import (
	"net/http"

	"github.com/go-kratos/kratos/v2/log"
	khttp "github.com/go-kratos/kratos/v2/transport/http"

	"github.com/edulink/platform/internal/feature/teachers/biz"
	"github.com/edulink/platform/internal/shared/httpx"
)

// Service handles teacher HTTP requests.
type Service struct {
	uc  *biz.Usecase
	log *log.Helper
}

// New builds the teachers service.
func New(uc *biz.Usecase, logger log.Logger) *Service {
	if logger == nil {
		logger = log.DefaultLogger
	}
	return &Service{uc: uc, log: log.NewHelper(logger)}
}

// RegisterHTTP mounts teacher routes on the versioned API router.
func (s *Service) RegisterHTTP(r *khttp.Router) {
	r.POST("/teachers", s.httpCreate)
	r.GET("/teachers", s.httpList)
	r.GET("/teachers/by-user/{user_id}", s.httpGetByUser)
	r.GET("/teachers/{id}", s.httpGet)
	r.PUT("/teachers/{id}", s.httpUpdate)
	r.DELETE("/teachers/{id}", s.httpDelete)
}

type createRequest struct {
	UserID string `json:"user_id"`
	NIP    string `json:"nip"`
}

type updateRequest struct {
	NIP      string `json:"nip"`
	IsActive *bool  `json:"is_active"`
}

func (s *Service) httpCreate(ctx khttp.Context) error {
	var req createRequest
	if err := httpx.DecodeJSON(ctx.Request(), &req); err != nil {
		return httpx.ToKratosError(s.log, err)
	}
	teacher, err := s.uc.Create(ctx.Request().Context(), biz.CreateInput{UserID: req.UserID, NIP: req.NIP})
	if err != nil {
		return httpx.ToKratosError(s.log, err)
	}
	return httpx.WriteJSON(ctx, http.StatusCreated, teacher)
}

func (s *Service) httpList(ctx khttp.Context) error {
	out, err := s.uc.List(ctx.Request().Context(), biz.ListInput{
		Search:   ctx.Query().Get("search"),
		Page:     int(httpx.QueryInt(ctx, "page")),
		PageSize: int(httpx.QueryInt(ctx, "page_size")),
	})
	if err != nil {
		return httpx.ToKratosError(s.log, err)
	}
	return httpx.WriteJSON(ctx, http.StatusOK, out)
}

func (s *Service) httpGet(ctx khttp.Context) error {
	teacher, err := s.uc.Get(ctx.Request().Context(), ctx.Vars().Get("id"))
	if err != nil {
		return httpx.ToKratosError(s.log, err)
	}
	return httpx.WriteJSON(ctx, http.StatusOK, teacher)
}

func (s *Service) httpGetByUser(ctx khttp.Context) error {
	teacher, err := s.uc.GetByUserID(ctx.Request().Context(), ctx.Vars().Get("user_id"))
	if err != nil {
		return httpx.ToKratosError(s.log, err)
	}
	return httpx.WriteJSON(ctx, http.StatusOK, teacher)
}

func (s *Service) httpUpdate(ctx khttp.Context) error {
	var req updateRequest
	if err := httpx.DecodeJSON(ctx.Request(), &req); err != nil {
		return httpx.ToKratosError(s.log, err)
	}
	existing, err := s.uc.Get(ctx.Request().Context(), ctx.Vars().Get("id"))
	if err != nil {
		return httpx.ToKratosError(s.log, err)
	}
	isActive := existing.IsActive
	if req.IsActive != nil {
		isActive = *req.IsActive
	}
	teacher, err := s.uc.Update(ctx.Request().Context(), biz.UpdateInput{
		ID:       existing.ID,
		NIP:      req.NIP,
		IsActive: isActive,
	})
	if err != nil {
		return httpx.ToKratosError(s.log, err)
	}
	return httpx.WriteJSON(ctx, http.StatusOK, teacher)
}

func (s *Service) httpDelete(ctx khttp.Context) error {
	if err := s.uc.Delete(ctx.Request().Context(), ctx.Vars().Get("id")); err != nil {
		return httpx.ToKratosError(s.log, err)
	}
	return httpx.WriteJSON(ctx, http.StatusOK, map[string]bool{"ok": true})
}
