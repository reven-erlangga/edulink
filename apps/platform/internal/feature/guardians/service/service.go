// Package service exposes guardian links over Kratos HTTP/JSON.
package service

import (
	"net/http"

	"github.com/go-kratos/kratos/v2/log"
	khttp "github.com/go-kratos/kratos/v2/transport/http"

	"github.com/edulink/platform/internal/feature/guardians/biz"
	"github.com/edulink/platform/internal/shared/apperr"
	"github.com/edulink/platform/internal/shared/authctx"
	"github.com/edulink/platform/internal/shared/httpx"
)

// Service handles guardian link HTTP requests.
type Service struct {
	uc  *biz.Usecase
	log *log.Helper
}

// New builds the guardian links service.
func New(uc *biz.Usecase, logger log.Logger) *Service {
	if logger == nil {
		logger = log.DefaultLogger
	}
	return &Service{uc: uc, log: log.NewHelper(logger)}
}

// RegisterHTTP mounts guardian link routes on the versioned API router.
func (s *Service) RegisterHTTP(r *khttp.Router) {
	r.POST("/students/{student_id}/guardians", s.httpLink)
	r.GET("/students/{student_id}/guardians", s.httpListByStudent)
	r.DELETE("/students/{student_id}/guardians/{guardian_id}", s.httpUnlink)
	r.GET("/guardians/{guardian_id}/students", s.httpListByGuardian)
	r.GET("/my-children", s.httpMyChildren)
}

type linkRequest struct {
	GuardianID string `json:"guardian_id"`
	IsPrimary  bool   `json:"is_primary"`
}

type itemsResponse[T any] struct {
	Items []T `json:"items"`
}

type childResponse struct {
	StudentID     string `json:"student_id"`
	NIS           string `json:"nis"`
	NISN          string `json:"nisn"`
	PreferredName string `json:"preferred_name"`
	IsPrimary     bool   `json:"is_primary"`
}

func (s *Service) httpLink(ctx khttp.Context) error {
	var req linkRequest
	if err := httpx.DecodeJSON(ctx.Request(), &req); err != nil {
		return httpx.ToKratosError(s.log, err)
	}
	link, err := s.uc.Link(ctx.Request().Context(), biz.LinkInput{
		StudentID:  ctx.Vars().Get("student_id"),
		GuardianID: req.GuardianID,
		IsPrimary:  req.IsPrimary,
	})
	if err != nil {
		return httpx.ToKratosError(s.log, err)
	}
	return httpx.WriteJSON(ctx, http.StatusCreated, link)
}

func (s *Service) httpListByStudent(ctx khttp.Context) error {
	links, err := s.uc.ListByStudent(ctx.Request().Context(), ctx.Vars().Get("student_id"))
	if err != nil {
		return httpx.ToKratosError(s.log, err)
	}
	return httpx.WriteJSON(ctx, http.StatusOK, itemsResponse[*biz.GuardianLink]{Items: links})
}

func (s *Service) httpUnlink(ctx khttp.Context) error {
	if err := s.uc.Unlink(ctx.Request().Context(), ctx.Vars().Get("student_id"), ctx.Vars().Get("guardian_id")); err != nil {
		return httpx.ToKratosError(s.log, err)
	}
	return httpx.WriteJSON(ctx, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Service) httpListByGuardian(ctx khttp.Context) error {
	links, err := s.uc.ListByGuardian(ctx.Request().Context(), ctx.Vars().Get("guardian_id"))
	if err != nil {
		return httpx.ToKratosError(s.log, err)
	}
	return httpx.WriteJSON(ctx, http.StatusOK, itemsResponse[*biz.GuardianLink]{Items: links})
}

func (s *Service) httpMyChildren(ctx khttp.Context) error {
	identity, ok := authctx.FromContext(ctx.Request().Context())
	if !ok {
		return httpx.ToKratosError(s.log, apperr.Unauthorized(""))
	}
	children, err := s.uc.MyChildren(ctx.Request().Context(), identity.UserID)
	if err != nil {
		return httpx.ToKratosError(s.log, err)
	}
	items := make([]childResponse, 0, len(children))
	for _, child := range children {
		student := child.Student
		if student == nil {
			continue
		}
		items = append(items, childResponse{
			StudentID:     student.ID,
			NIS:           student.NIS,
			NISN:          student.NISN,
			PreferredName: student.PreferredName,
			IsPrimary:     child.IsPrimary,
		})
	}
	return httpx.WriteJSON(ctx, http.StatusOK, itemsResponse[childResponse]{Items: items})
}
