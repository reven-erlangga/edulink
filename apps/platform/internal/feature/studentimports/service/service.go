// Package service exposes student import/export over Kratos HTTP/JSON.
package service

import (
	"context"
	"net/http"

	"github.com/go-kratos/kratos/v2/log"
	khttp "github.com/go-kratos/kratos/v2/transport/http"

	"github.com/edulink/platform/internal/feature/studentimports/biz"
	"github.com/edulink/platform/internal/shared/httpx"
)

// Service handles student import HTTP requests.
type Service struct {
	uc  *biz.Usecase
	log *log.Helper
}

// New builds the student imports service.
func New(uc *biz.Usecase, logger log.Logger) *Service {
	if logger == nil {
		logger = log.DefaultLogger
	}
	return &Service{uc: uc, log: log.NewHelper(logger)}
}

// RegisterHTTP mounts student import routes on the versioned API router.
func (s *Service) RegisterHTTP(r *khttp.Router) {
	r.GET("/student-imports/template", s.httpTemplate)
	r.POST("/student-imports/preview", s.httpPreview)
	r.POST("/student-imports/confirm", s.httpConfirm)
	r.GET("/student-imports/export", s.httpExport)
}

type importRequest struct {
	CSVText string          `json:"csv_text"`
	Rows    []biz.ImportRow `json:"rows"`
}

type csvResponse struct {
	CSV string `json:"csv"`
}

func (s *Service) resolveRows(ctx context.Context, req importRequest) ([]biz.ImportRow, error) {
	if len(req.Rows) > 0 {
		return req.Rows, nil
	}
	if req.CSVText != "" {
		return s.uc.ParseCSV(req.CSVText)
	}
	return nil, nil
}

func (s *Service) httpTemplate(ctx khttp.Context) error {
	return httpx.WriteJSON(ctx, http.StatusOK, csvResponse{CSV: s.uc.TemplateCSV()})
}

func (s *Service) httpPreview(ctx khttp.Context) error {
	var req importRequest
	if err := httpx.DecodeJSON(ctx.Request(), &req); err != nil {
		return httpx.ToKratosError(s.log, err)
	}
	rows, err := s.resolveRows(ctx.Request().Context(), req)
	if err != nil {
		return httpx.ToKratosError(s.log, err)
	}
	result, err := s.uc.Preview(ctx.Request().Context(), rows)
	if err != nil {
		return httpx.ToKratosError(s.log, err)
	}
	return httpx.WriteJSON(ctx, http.StatusOK, result)
}

func (s *Service) httpConfirm(ctx khttp.Context) error {
	var req importRequest
	if err := httpx.DecodeJSON(ctx.Request(), &req); err != nil {
		return httpx.ToKratosError(s.log, err)
	}
	rows, err := s.resolveRows(ctx.Request().Context(), req)
	if err != nil {
		return httpx.ToKratosError(s.log, err)
	}
	result, err := s.uc.Confirm(ctx.Request().Context(), rows)
	if err != nil {
		return httpx.ToKratosError(s.log, err)
	}
	return httpx.WriteJSON(ctx, http.StatusOK, result)
}

func (s *Service) httpExport(ctx khttp.Context) error {
	csvText, err := s.uc.ExportCSV(ctx.Request().Context())
	if err != nil {
		return httpx.ToKratosError(s.log, err)
	}
	return httpx.WriteJSON(ctx, http.StatusOK, csvResponse{CSV: csvText})
}
