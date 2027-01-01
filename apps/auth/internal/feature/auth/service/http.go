// Package service exposes the auth feature over Kratos HTTP transport.
package service

import (
	"errors"
	stdhttp "net/http"

	kratoserrors "github.com/go-kratos/kratos/v2/errors"
	"github.com/go-kratos/kratos/v2/log"
	khttp "github.com/go-kratos/kratos/v2/transport/http"

	"github.com/edulink/auth/internal/feature/auth/biz"
	"github.com/edulink/auth/internal/shared/apperr"
)

// HTTPService exposes auth endpoints.
type HTTPService struct {
	uc  *biz.Usecase
	log *log.Helper
}

// NewHTTPService builds an HTTP service around the auth usecase.
func NewHTTPService(uc *biz.Usecase, logger log.Logger) *HTTPService {
	if logger == nil {
		logger = log.DefaultLogger
	}
	return &HTTPService{uc: uc, log: log.NewHelper(logger)}
}

// Register mounts auth routes on a Kratos router.
func (s *HTTPService) Register(r *khttp.Router) {
	r.GET("/healthz", s.Health)
	r.POST("/api/v1/auth/login", s.Login)
	r.POST("/api/v1/auth/refresh", s.Refresh)
	r.POST("/api/v1/auth/logout", s.Logout)
}

type healthResponse struct {
	Status string `json:"status"`
}

// Health is a lightweight liveness endpoint.
func (s *HTTPService) Health(ctx khttp.Context) error {
	return ctx.JSON(stdhttp.StatusOK, healthResponse{Status: "ok"})
}

type loginRequest struct {
	Tenant     string `json:"tenant"`
	Identifier string `json:"identifier"`
	Email      string `json:"email"`
	Password   string `json:"password"`
	Role       string `json:"role"`
}

type tokenResponse struct {
	AccessToken  string `json:"access_token"`
	RefreshToken string `json:"refresh_token"`
	IDToken      string `json:"id_token,omitempty"`
	TokenType    string `json:"token_type"`
	ExpiresIn    int    `json:"expires_in"`
	Scope        string `json:"scope,omitempty"`
}

type loginResponse struct {
	tokenResponse
	Subject        string   `json:"subject"`
	Tenant         string   `json:"tenant"`
	OrganizationID string   `json:"organization_id"`
	Role           string   `json:"role"`
	Roles          []string `json:"roles"`
}

// Login authenticates credentials and returns Hydra-issued tokens.
func (s *HTTPService) Login(ctx khttp.Context) error {
	var req loginRequest
	if err := ctx.Bind(&req); err != nil {
		return toKratosError(apperr.Validation("body JSON tidak valid"))
	}
	identifier := req.Identifier
	if identifier == "" {
		identifier = req.Email
	}
	out, err := s.uc.Login(ctx.Request().Context(), biz.LoginInput{
		Tenant:     req.Tenant,
		Identifier: identifier,
		Password:   req.Password,
		Role:       req.Role,
	})
	if err != nil {
		return s.handleError(err)
	}
	return ctx.JSON(stdhttp.StatusOK, loginResponse{
		tokenResponse: tokenResponse{
			AccessToken:  out.Tokens.AccessToken,
			RefreshToken: out.Tokens.RefreshToken,
			IDToken:      out.Tokens.IDToken,
			TokenType:    out.Tokens.TokenType,
			ExpiresIn:    out.Tokens.ExpiresIn,
			Scope:        out.Tokens.Scope,
		},
		Subject:        out.User.ID,
		Tenant:         out.User.Tenant,
		OrganizationID: out.User.OrganizationID,
		Role:           out.Role,
		Roles:          out.User.Roles,
	})
}

type refreshRequest struct {
	RefreshToken string `json:"refresh_token"`
}

// Refresh rotates tokens through Hydra.
func (s *HTTPService) Refresh(ctx khttp.Context) error {
	var req refreshRequest
	if err := ctx.Bind(&req); err != nil {
		return toKratosError(apperr.Validation("body JSON tidak valid"))
	}
	tokens, err := s.uc.Refresh(ctx.Request().Context(), biz.RefreshInput{RefreshToken: req.RefreshToken})
	if err != nil {
		return s.handleError(err)
	}
	return ctx.JSON(stdhttp.StatusOK, tokenResponse{
		AccessToken:  tokens.AccessToken,
		RefreshToken: tokens.RefreshToken,
		IDToken:      tokens.IDToken,
		TokenType:    tokens.TokenType,
		ExpiresIn:    tokens.ExpiresIn,
		Scope:        tokens.Scope,
	})
}

type logoutRequest struct {
	AccessToken           string `json:"access_token"`
	RefreshToken          string `json:"refresh_token"`
	Subject               string `json:"subject"`
	IDTokenHint           string `json:"id_token_hint"`
	PostLogoutRedirectURI string `json:"post_logout_redirect_uri"`
}

type logoutResponse struct {
	Status    string `json:"status"`
	Subject   string `json:"subject,omitempty"`
	LogoutURL string `json:"logout_url,omitempty"`
}

// Logout revokes tokens and removes Hydra login sessions.
func (s *HTTPService) Logout(ctx khttp.Context) error {
	var req logoutRequest
	if err := ctx.Bind(&req); err != nil {
		return toKratosError(apperr.Validation("body JSON tidak valid"))
	}
	out, err := s.uc.Logout(ctx.Request().Context(), biz.LogoutInput{
		AccessToken:           req.AccessToken,
		RefreshToken:          req.RefreshToken,
		Subject:               req.Subject,
		IDTokenHint:           req.IDTokenHint,
		PostLogoutRedirectURI: req.PostLogoutRedirectURI,
	})
	if err != nil {
		return s.handleError(err)
	}
	return ctx.JSON(stdhttp.StatusOK, logoutResponse{
		Status:    "ok",
		Subject:   out.Subject,
		LogoutURL: out.LogoutURL,
	})
}

func (s *HTTPService) handleError(err error) error {
	var appErr *apperr.Error
	if errors.As(err, &appErr) {
		if appErr.Status >= 500 {
			s.log.Errorf("auth error code=%s status=%d: %v", appErr.Code, appErr.Status, err)
		}
		return toKratosError(appErr)
	}
	s.log.Errorf("unexpected auth error: %v", err)
	return kratoserrors.New(stdhttp.StatusInternalServerError, "INTERNAL", "terjadi kesalahan internal")
}

func toKratosError(err error) error {
	var appErr *apperr.Error
	if errors.As(err, &appErr) {
		return kratoserrors.New(appErr.Status, appErr.Code, appErr.Message)
	}
	return kratoserrors.New(stdhttp.StatusInternalServerError, "INTERNAL", "terjadi kesalahan internal")
}
