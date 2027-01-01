// Package service exposes activation codes over Kratos HTTP/JSON.
package service

import (
	"net/http"

	"github.com/go-kratos/kratos/v2/log"
	khttp "github.com/go-kratos/kratos/v2/transport/http"

	"github.com/edulink/platform/internal/feature/activation/biz"
	"github.com/edulink/platform/internal/shared/apperr"
	"github.com/edulink/platform/internal/shared/authctx"
	"github.com/edulink/platform/internal/shared/httpx"
)

// Service handles activation code HTTP requests.
type Service struct {
	uc  *biz.Usecase
	log *log.Helper
}

// New builds the activation service.
func New(uc *biz.Usecase, logger log.Logger) *Service {
	if logger == nil {
		logger = log.DefaultLogger
	}
	return &Service{uc: uc, log: log.NewHelper(logger)}
}

// RegisterHTTP mounts activation code routes on the versioned API router.
func (s *Service) RegisterHTTP(r *khttp.Router) {
	r.POST("/activation-codes", s.httpIssue)
	r.GET("/activation-codes", s.httpList)
	r.POST("/activation-codes/activate", s.httpActivate)
	r.DELETE("/activation-codes/{id}", s.httpRevoke)
}

type issueRequest struct {
	Role           string `json:"role"`
	StudentID      string `json:"student_id"`
	GuardianID     string `json:"guardian_id"`
	ExpiresInHours int    `json:"expires_in_hours"`
}

type activateRequest struct {
	Code string `json:"code"`
}

type itemsResponse[T any] struct {
	Items []T `json:"items"`
}

func (s *Service) httpIssue(ctx khttp.Context) error {
	var req issueRequest
	if err := httpx.DecodeJSON(ctx.Request(), &req); err != nil {
		return httpx.ToKratosError(s.log, err)
	}
	identity, ok := authctx.FromContext(ctx.Request().Context())
	if !ok {
		return httpx.ToKratosError(s.log, apperr.Unauthorized(""))
	}
	code, err := s.uc.Issue(ctx.Request().Context(), biz.IssueInput{
		Role:           req.Role,
		StudentID:      req.StudentID,
		GuardianID:     req.GuardianID,
		ExpiresInHours: req.ExpiresInHours,
		CreatedBy:      identity.UserID,
	})
	if err != nil {
		return httpx.ToKratosError(s.log, err)
	}
	return httpx.WriteJSON(ctx, http.StatusCreated, code)
}

func (s *Service) httpList(ctx khttp.Context) error {
	items, err := s.uc.List(ctx.Request().Context(), ctx.Query().Get("status"))
	if err != nil {
		return httpx.ToKratosError(s.log, err)
	}
	return httpx.WriteJSON(ctx, http.StatusOK, itemsResponse[*biz.ActivationCode]{Items: items})
}

func (s *Service) httpActivate(ctx khttp.Context) error {
	var req activateRequest
	if err := httpx.DecodeJSON(ctx.Request(), &req); err != nil {
		return httpx.ToKratosError(s.log, err)
	}
	code, err := s.uc.Activate(ctx.Request().Context(), req.Code)
	if err != nil {
		return httpx.ToKratosError(s.log, err)
	}
	return httpx.WriteJSON(ctx, http.StatusOK, code)
}

func (s *Service) httpRevoke(ctx khttp.Context) error {
	code, err := s.uc.Revoke(ctx.Request().Context(), ctx.Vars().Get("id"))
	if err != nil {
		return httpx.ToKratosError(s.log, err)
	}
	return httpx.WriteJSON(ctx, http.StatusOK, code)
}
