// Package service exposes the auth feature over Kratos HTTP transport.
package service

import (
	"encoding/json"
	"errors"
	"io"
	"net"
	stdhttp "net/http"
	"strconv"
	"strings"
	"time"

	kratoserrors "github.com/go-kratos/kratos/v2/errors"
	"github.com/go-kratos/kratos/v2/log"
	khttp "github.com/go-kratos/kratos/v2/transport/http"

	"github.com/edulink/auth/internal/feature/auth/biz"
	"github.com/edulink/auth/internal/shared/apperr"
	"github.com/edulink/auth/internal/shared/metrics"
)

// HTTPService exposes auth endpoints.
type HTTPService struct {
	uc             *biz.Usecase
	log            *log.Helper
	internalSecret string
	metrics        *metrics.Registry
}

// NewHTTPService builds an HTTP service around the auth usecase.
func NewHTTPService(uc *biz.Usecase, logger log.Logger) *HTTPService {
	if logger == nil {
		logger = log.DefaultLogger
	}
	return &HTTPService{uc: uc, log: log.NewHelper(logger)}
}

// SetInternalSecret configures the shared secret for internal sync endpoints.
func (s *HTTPService) SetInternalSecret(secret string) {
	s.internalSecret = strings.TrimSpace(secret)
}

// SetMetrics attaches the auth security counter registry for /metrics.
func (s *HTTPService) SetMetrics(registry *metrics.Registry) {
	s.metrics = registry
}

// Register mounts auth routes on a Kratos router.
func (s *HTTPService) Register(r *khttp.Router) {
	r.GET("/healthz", s.Health)
	r.GET("/metrics", s.Metrics)
	r.POST("/api/v1/auth/login", s.Login)
	r.POST("/api/v1/auth/refresh", s.Refresh)
	r.POST("/api/v1/auth/logout", s.Logout)
	r.POST("/api/v1/auth/forgot-password", s.ForgotPassword)
	r.POST("/api/v1/auth/reset-password", s.ResetPassword)
	r.GET("/api/v1/auth/password-policy", s.PasswordPolicy)
	r.POST("/api/v1/auth/introspect", s.Introspect)

	r.GET("/api/v1/auth/me", s.Me)
	r.POST("/api/v1/auth/change-password", s.ChangePassword)
	r.POST("/api/v1/auth/mfa/verify", s.VerifyMFA)
	r.POST("/api/v1/auth/mfa/enroll/start", s.MfaEnrollStart)
	r.POST("/api/v1/auth/mfa/enroll/confirm", s.MfaEnrollConfirm)
	r.POST("/api/v1/auth/mfa/disable", s.MfaDisable)
	r.GET("/api/v1/auth/mfa/status", s.MfaStatus)
	r.POST("/api/v1/auth/email/request-verification", s.EmailRequestVerification)
	r.POST("/api/v1/auth/email/verify", s.EmailVerify)
	r.GET("/api/v1/auth/sessions", s.ListSessions)
	r.POST("/api/v1/auth/sessions/{id}/revoke", s.RevokeSession)
	r.POST("/api/v1/auth/sessions/revoke-all", s.RevokeAllSessions)

	r.POST("/api/v1/auth/invitations", s.CreateInvitation)
	r.GET("/api/v1/auth/invitations", s.ListInvitations)
	r.POST("/api/v1/auth/invitations/{id}/resend", s.ResendInvitation)
	r.POST("/api/v1/auth/invitations/{id}/cancel", s.CancelInvitation)
	r.POST("/api/v1/auth/invitations/accept", s.AcceptInvitation)

	r.POST("/api/v1/auth/activation/issue", s.IssueActivationCode)
	r.POST("/api/v1/auth/activation/accept", s.AcceptActivation)
	r.POST("/api/v1/auth/activate", s.AcceptActivation)

	r.GET("/api/v1/auth/users", s.ListUsers)
	r.PATCH("/api/v1/auth/users/{id}", s.UpdateUser)
	r.PUT("/api/v1/auth/users/{id}", s.UpdateUser)
	r.POST("/api/v1/auth/users/import", s.ImportUsers)
	r.POST("/api/v1/auth/users/{id}/request-password-reset", s.RequestPasswordReset)
	r.POST("/api/v1/auth/users/{id}/password-reset", s.RequestPasswordReset)
	r.POST("/api/v1/auth/users/{id}/reset-password", s.RequestPasswordReset)
	r.POST("/api/v1/auth/users/{id}/deactivate", s.DeactivateUser)
	r.POST("/api/v1/auth/users/{id}/reactivate", s.ReactivateUser)
	r.GET("/api/v1/auth/admin/users", s.ListUsers)
	r.PATCH("/api/v1/auth/admin/users/{id}", s.UpdateUser)
	r.PUT("/api/v1/auth/admin/users/{id}", s.UpdateUser)
	r.POST("/api/v1/auth/admin/users/import", s.ImportUsers)
	r.POST("/api/v1/auth/admin/users/{id}/request-password-reset", s.RequestPasswordReset)
	r.POST("/api/v1/auth/admin/users/{id}/password-reset", s.RequestPasswordReset)
	r.POST("/api/v1/auth/admin/users/{id}/deactivate", s.DeactivateUser)
	r.POST("/api/v1/auth/admin/users/{id}/reactivate", s.ReactivateUser)

	r.POST("/api/v1/auth/internal/roles/sync", s.SyncRoles)
}

type healthResponse struct {
	Status string `json:"status"`
}

// Health is a lightweight liveness endpoint.
func (s *HTTPService) Health(ctx khttp.Context) error {
	return ctx.JSON(stdhttp.StatusOK, healthResponse{Status: "ok"})
}

// Metrics serves Prometheus text exposition for internal scraping.
func (s *HTTPService) Metrics(ctx khttp.Context) error {
	payload := ""
	if s.metrics != nil {
		payload = s.metrics.Render()
	}
	ctx.Response().Header().Set("Content-Type", "text/plain; version=0.0.4; charset=utf-8")
	ctx.Response().Header().Set("Cache-Control", "no-store")
	_, err := ctx.Response().Write([]byte(payload))
	return err
}

type loginRequest struct {
	Tenant     string `json:"tenant"`
	Identifier string `json:"identifier"`
	Email      string `json:"email"`
	Password   string `json:"password"`
	Role       string `json:"role"`
	Device     string `json:"device"`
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
	SessionID      string   `json:"session_id,omitempty"`
	Tenant         string   `json:"tenant"`
	OrganizationID string   `json:"organization_id"`
	Role           string   `json:"role"`
	Roles          []string `json:"roles"`

	// MFA second step: when MfaRequired is true, token fields are empty and
	// the client must complete /api/v1/auth/mfa/verify (or enrollment when
	// EnrollmentRequired) with MfaToken before any session exists.
	MfaRequired        bool   `json:"mfa_required,omitempty"`
	MfaToken           string `json:"mfa_token,omitempty"`
	EnrollmentRequired bool   `json:"enrollment_required,omitempty"`
	MfaExpiresIn       int    `json:"mfa_expires_in,omitempty"`
}

func toLoginResponse(out *biz.LoginOutput) loginResponse {
	return loginResponse{
		tokenResponse: tokenResponse{
			AccessToken:  out.Tokens.AccessToken,
			RefreshToken: out.Tokens.RefreshToken,
			IDToken:      out.Tokens.IDToken,
			TokenType:    out.Tokens.TokenType,
			ExpiresIn:    out.Tokens.ExpiresIn,
			Scope:        out.Tokens.Scope,
		},
		Subject:            out.User.ID,
		SessionID:          out.SessionID,
		Tenant:             out.User.Tenant,
		OrganizationID:     out.User.OrganizationID,
		Role:               out.Role,
		Roles:              out.User.Roles,
		MfaRequired:        out.MfaRequired,
		MfaToken:           out.MfaToken,
		EnrollmentRequired: out.EnrollmentRequired,
		MfaExpiresIn:       out.MfaExpiresIn,
	}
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
		Tenant:        req.Tenant,
		Host:          ctx.Request().Host,
		ForwardedHost: forwardedHost(ctx.Request()),
		Identifier:    identifier,
		Password:      req.Password,
		Role:          req.Role,
		IP:            clientIP(ctx.Request()),
		UserAgent:     userAgent(ctx.Request()),
		Device:        req.Device,
	})
	if err != nil {
		return s.handleError(err)
	}
	return ctx.JSON(stdhttp.StatusOK, toLoginResponse(out))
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
	tokens, err := s.uc.Refresh(ctx.Request().Context(), biz.RefreshInput{
		RefreshToken: req.RefreshToken,
		IP:           clientIP(ctx.Request()),
		UserAgent:    userAgent(ctx.Request()),
	})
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
		IP:                    clientIP(ctx.Request()),
		UserAgent:             userAgent(ctx.Request()),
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

type forgotPasswordRequest struct {
	Tenant     string `json:"tenant"`
	Subdomain  string `json:"subdomain"`
	Email      string `json:"email"`
	Identifier string `json:"identifier"`
}

type forgotPasswordResponse struct {
	Status  string `json:"status"`
	Message string `json:"message"`
}

// ForgotPassword starts the password reset flow with an enumeration-safe
// response. Tenant is resolved from the server-validated Host (or trusted
// X-Forwarded-Host set by the BFF); the body tenant/subdomain fields are
// deprecated cross-checks only and a conflicting value is rejected.
// Validation errors keep their status; rate limits return 429 RATE_LIMITED;
// lookup/token/email failures are logged and masked as generic success.
func (s *HTTPService) ForgotPassword(ctx khttp.Context) error {
	var req forgotPasswordRequest
	if err := ctx.Bind(&req); err != nil {
		return toKratosError(apperr.Validation("body JSON tidak valid"))
	}
	email := req.Email
	if email == "" {
		email = req.Identifier
	}
	r := ctx.Request()
	tenant := firstNonEmptyString(req.Tenant, req.Subdomain)
	scheme := "http"
	if proto := strings.TrimSpace(r.Header.Get("X-Forwarded-Proto")); proto != "" {
		scheme = proto
	} else if r.TLS != nil {
		scheme = "https"
	}
	err := s.uc.ForgotPassword(ctx.Request().Context(), biz.ForgotPasswordInput{
		Tenant:        tenant,
		Email:         email,
		IP:            clientIP(r),
		UserAgent:     userAgent(r),
		Host:          r.Host,
		ForwardedHost: forwardedHost(r),
		Scheme:        scheme,
	})
	if err != nil {
		var appErr *apperr.Error
		if errors.As(err, &appErr) && (appErr.Code == "VALIDATION_FAILED" || appErr.Code == "PASSWORD_RESET_UNAVAILABLE" || appErr.Code == "RATE_LIMITED") {
			return s.handleError(err)
		}
		s.log.Errorf("forgot password failed: %v", err)
	}
	return ctx.JSON(stdhttp.StatusOK, forgotPasswordResponse{
		Status:  "ok",
		Message: biz.ForgotPasswordMessage,
	})
}

type passwordPolicyResponse struct {
	MinLength        int  `json:"min_length"`
	MaxLength        int  `json:"max_length"`
	RequireUppercase bool `json:"require_uppercase"`
	RequireLowercase bool `json:"require_lowercase"`
	RequireDigit     bool `json:"require_digit"`
	RequireSymbol    bool `json:"require_symbol"`
}

// PasswordPolicy exposes the effective password policy for frontend hints.
// When org_id/organization_id is provided the organization policy from the
// platform config engine is resolved; otherwise the public local fallback is
// returned so unauthenticated pre-login pages keep working.
func (s *HTTPService) PasswordPolicy(ctx khttp.Context) error {
	orgID := firstNonEmptyString(ctx.Query().Get("org_id"), ctx.Query().Get("organization_id"))
	policy := s.uc.PasswordPolicyForOrg(ctx.Request().Context(), orgID)
	return ctx.JSON(stdhttp.StatusOK, passwordPolicyResponse{
		MinLength:        policy.MinLength,
		MaxLength:        policy.MaxLength,
		RequireUppercase: policy.RequireUppercase,
		RequireLowercase: policy.RequireLowercase,
		RequireDigit:     policy.RequireDigit,
		RequireSymbol:    policy.RequireSymbol,
	})
}

func firstNonEmptyString(values ...string) string {
	for _, v := range values {
		if strings.TrimSpace(v) != "" {
			return strings.TrimSpace(v)
		}
	}
	return ""
}

type resetPasswordRequest struct {
	Token            string `json:"token"`
	Password         string `json:"password"`
	NewPassword      string `json:"new_password"`
	NewPasswordCamel string `json:"newPassword"`
}

type resetPasswordResponse struct {
	Status  string `json:"status"`
	Message string `json:"message"`
}

// ResetPassword completes a password reset with a single-use token.
func (s *HTTPService) ResetPassword(ctx khttp.Context) error {
	var req resetPasswordRequest
	if err := ctx.Bind(&req); err != nil {
		return toKratosError(apperr.Validation("body JSON tidak valid"))
	}
	password := req.Password
	if password == "" {
		password = req.NewPassword
	}
	if password == "" {
		password = req.NewPasswordCamel
	}
	if err := s.uc.ResetPassword(ctx.Request().Context(), biz.ResetPasswordInput{
		Token:    req.Token,
		Password: password,
		IP:       clientIP(ctx.Request()),
	}); err != nil {
		return s.handleError(err)
	}
	return ctx.JSON(stdhttp.StatusOK, resetPasswordResponse{
		Status:  "ok",
		Message: "Password berhasil diperbarui",
	})
}

type introspectRequest struct {
	Token string `json:"token"`
}

// Introspect verifies a token and returns normalized claims (active flag +
// roles/schools/classes/org aliases). It accepts JSON or form-encoded token and
// falls back to an Authorization: Bearer header.
func (s *HTTPService) Introspect(ctx khttp.Context) error {
	token := ""
	ct := strings.ToLower(ctx.Request().Header.Get("Content-Type"))
	if strings.Contains(ct, "application/x-www-form-urlencoded") {
		_ = ctx.Request().ParseForm()
		token = ctx.Request().FormValue("token")
	} else if ctx.Request().Body != nil {
		var req introspectRequest
		if err := ctx.Bind(&req); err == nil {
			token = req.Token
		}
	}
	if token == "" {
		if t, err := bearerToken(ctx.Request()); err == nil {
			token = t
		}
	}
	claims, err := s.uc.Introspect(ctx.Request().Context(), token)
	if err != nil {
		return s.handleError(err)
	}
	return ctx.JSON(stdhttp.StatusOK, claims)
}

// Me returns the current user profile, roles, permissions, and schools.
func (s *HTTPService) Me(ctx khttp.Context) error {
	token, err := bearerToken(ctx.Request())
	if err != nil {
		return s.handleError(err)
	}
	out, err := s.uc.Me(ctx.Request().Context(), token)
	if err != nil {
		return s.handleError(err)
	}
	return ctx.JSON(stdhttp.StatusOK, out)
}

type changePasswordRequest struct {
	OldPassword      string `json:"old_password"`
	OldPasswordCamel string `json:"oldPassword"`
	NewPassword      string `json:"new_password"`
	NewPasswordCamel string `json:"newPassword"`
}

type statusResponse struct {
	Status string `json:"status"`
}

// ChangePassword verifies the old password and revokes other sessions.
func (s *HTTPService) ChangePassword(ctx khttp.Context) error {
	token, err := bearerToken(ctx.Request())
	if err != nil {
		return s.handleError(err)
	}
	var req changePasswordRequest
	if err := ctx.Bind(&req); err != nil {
		return toKratosError(apperr.Validation("body JSON tidak valid"))
	}
	oldPassword := req.OldPassword
	if oldPassword == "" {
		oldPassword = req.OldPasswordCamel
	}
	newPassword := req.NewPassword
	if newPassword == "" {
		newPassword = req.NewPasswordCamel
	}
	if err := s.uc.ChangePassword(ctx.Request().Context(), token, biz.ChangePasswordInput{
		OldPassword: oldPassword,
		NewPassword: newPassword,
		IP:          clientIP(ctx.Request()),
		UserAgent:   userAgent(ctx.Request()),
	}); err != nil {
		return s.handleError(err)
	}
	return ctx.JSON(stdhttp.StatusOK, map[string]any{
		"status":  "ok",
		"message": "Password berhasil diperbarui",
	})
}

// ListSessions returns active sessions for the current user.
func (s *HTTPService) ListSessions(ctx khttp.Context) error {
	token, err := bearerToken(ctx.Request())
	if err != nil {
		return s.handleError(err)
	}
	items, err := s.uc.ListSessions(ctx.Request().Context(), token)
	if err != nil {
		return s.handleError(err)
	}
	if items == nil {
		items = []biz.Session{}
	}
	return ctx.JSON(stdhttp.StatusOK, map[string]any{"sessions": items, "items": items})
}

// RevokeSession revokes one session by id.
func (s *HTTPService) RevokeSession(ctx khttp.Context) error {
	token, err := bearerToken(ctx.Request())
	if err != nil {
		return s.handleError(err)
	}
	revoked, err := s.uc.RevokeSession(ctx.Request().Context(), token, ctx.Vars().Get("id"))
	if err != nil {
		return s.handleError(err)
	}
	return ctx.JSON(stdhttp.StatusOK, map[string]any{
		"status":  "ok",
		"revoked": revoked,
		"id":      ctx.Vars().Get("id"),
	})
}

type revokeAllRequest struct {
	KeepCurrent bool `json:"keep_current"`
}

// RevokeAllSessions revokes every session (optionally keeping the current one).
func (s *HTTPService) RevokeAllSessions(ctx khttp.Context) error {
	token, err := bearerToken(ctx.Request())
	if err != nil {
		return s.handleError(err)
	}
	var req revokeAllRequest
	if ctx.Request().ContentLength != 0 && ctx.Request().Body != nil {
		if err := ctx.Bind(&req); err != nil && ctx.Request().ContentLength > 0 {
			return toKratosError(apperr.Validation("body JSON tidak valid"))
		}
	}
	count, err := s.uc.RevokeAllSessions(ctx.Request().Context(), token, req.KeepCurrent)
	if err != nil {
		return s.handleError(err)
	}
	return ctx.JSON(stdhttp.StatusOK, map[string]any{
		"status":       "ok",
		"revoked":      count,
		"keep_current": req.KeepCurrent,
	})
}

type createInvitationRequest struct {
	FullName string `json:"full_name"`
	Name     string `json:"name"`
	Email    string `json:"email"`
	Phone    string `json:"phone"`
	Role     string `json:"role"`
	SchoolID string `json:"school_id"`
}

// CreateInvitation creates a pending invitation.
func (s *HTTPService) CreateInvitation(ctx khttp.Context) error {
	token, err := bearerToken(ctx.Request())
	if err != nil {
		return s.handleError(err)
	}
	var req createInvitationRequest
	if err := ctx.Bind(&req); err != nil {
		return toKratosError(apperr.Validation("body JSON tidak valid"))
	}
	fullName := req.FullName
	if fullName == "" {
		fullName = req.Name
	}
	inv, err := s.uc.CreateInvitation(ctx.Request().Context(), token, biz.CreateInvitationInput{
		FullName:  fullName,
		Email:     req.Email,
		Phone:     req.Phone,
		Role:      req.Role,
		SchoolID:  req.SchoolID,
		IP:        clientIP(ctx.Request()),
		UserAgent: userAgent(ctx.Request()),
	})
	if err != nil {
		return s.handleError(err)
	}
	return ctx.JSON(stdhttp.StatusOK, inv)
}

// ListInvitations lists invitations for the caller's organization.
func (s *HTTPService) ListInvitations(ctx khttp.Context) error {
	token, err := bearerToken(ctx.Request())
	if err != nil {
		return s.handleError(err)
	}
	items, err := s.uc.ListInvitations(ctx.Request().Context(), token, ctx.Query().Get("status"))
	if err != nil {
		return s.handleError(err)
	}
	if items == nil {
		items = []biz.Invitation{}
	}
	return ctx.JSON(stdhttp.StatusOK, map[string]any{"invitations": items, "items": items})
}

// ResendInvitation rotates and re-sends an invitation.
func (s *HTTPService) ResendInvitation(ctx khttp.Context) error {
	token, err := bearerToken(ctx.Request())
	if err != nil {
		return s.handleError(err)
	}
	inv, err := s.uc.ResendInvitation(ctx.Request().Context(), token, ctx.Vars().Get("id"))
	if err != nil {
		return s.handleError(err)
	}
	return ctx.JSON(stdhttp.StatusOK, inv)
}

// CancelInvitation cancels a pending invitation.
func (s *HTTPService) CancelInvitation(ctx khttp.Context) error {
	token, err := bearerToken(ctx.Request())
	if err != nil {
		return s.handleError(err)
	}
	if err := s.uc.CancelInvitation(ctx.Request().Context(), token, ctx.Vars().Get("id")); err != nil {
		return s.handleError(err)
	}
	return ctx.JSON(stdhttp.StatusOK, map[string]any{
		"status": "ok",
		"id":     ctx.Vars().Get("id"),
	})
}

type acceptInvitationRequest struct {
	Token       string `json:"token"`
	Password    string `json:"password"`
	NewPassword string `json:"new_password"`
	FullName    string `json:"full_name"`
	Phone       string `json:"phone"`
	Email       string `json:"email"`
}

type activationResponse struct {
	Status         string    `json:"status"`
	UserID         string    `json:"user_id"`
	OrganizationID string    `json:"organization_id"`
	Tenant         string    `json:"tenant"`
	Email          string    `json:"email"`
	Role           string    `json:"role"`
	InvitationID   string    `json:"invitation_id,omitempty"`
	Code           string    `json:"code,omitempty"`
	User           *biz.User `json:"user,omitempty"`
}

// AcceptInvitation accepts an invitation token and creates/activates the user.
func (s *HTTPService) AcceptInvitation(ctx khttp.Context) error {
	var req acceptInvitationRequest
	if err := ctx.Bind(&req); err != nil {
		return toKratosError(apperr.Validation("body JSON tidak valid"))
	}
	password := req.Password
	if password == "" {
		password = req.NewPassword
	}
	user, inv, err := s.uc.AcceptInvitation(ctx.Request().Context(), biz.AcceptInvitationInput{
		Token:     req.Token,
		Password:  password,
		FullName:  req.FullName,
		Phone:     req.Phone,
		Email:     req.Email,
		IP:        clientIP(ctx.Request()),
		UserAgent: userAgent(ctx.Request()),
	})
	if err != nil {
		return s.handleError(err)
	}
	role := ""
	if len(user.Roles) > 0 {
		role = user.Roles[0]
	}
	return ctx.JSON(stdhttp.StatusOK, activationResponse{
		Status:         "ok",
		UserID:         user.ID,
		OrganizationID: user.OrganizationID,
		Tenant:         user.Tenant,
		Email:          user.Email,
		Role:           role,
		InvitationID:   inv.ID,
		User:           user,
	})
}

type issueActivationRequest struct {
	Role          string `json:"role"`
	SchoolID      string `json:"school_id"`
	TargetID      string `json:"target_id"`
	TargetNIS     string `json:"target_nis"`
	FullName      string `json:"full_name"`
	Email         string `json:"email"`
	ExpiresInDays int    `json:"expires_in_days"`
}

// IssueActivationCode creates a student/guardian activation code.
func (s *HTTPService) IssueActivationCode(ctx khttp.Context) error {
	token, err := bearerToken(ctx.Request())
	if err != nil {
		return s.handleError(err)
	}
	var req issueActivationRequest
	if err := ctx.Bind(&req); err != nil {
		return toKratosError(apperr.Validation("body JSON tidak valid"))
	}
	targetID := req.TargetID
	if targetID == "" {
		targetID = req.TargetNIS
	}
	in := biz.IssueActivationInput{
		Role:      req.Role,
		SchoolID:  req.SchoolID,
		TargetID:  targetID,
		FullName:  req.FullName,
		Email:     req.Email,
		IssuedBy:  "",
		IP:        clientIP(ctx.Request()),
		UserAgent: userAgent(ctx.Request()),
	}
	if req.ExpiresInDays > 0 {
		in.ExpiresIn = timeDurationDays(req.ExpiresInDays)
	}
	code, err := s.uc.IssueActivationCode(ctx.Request().Context(), token, in)
	if err != nil {
		return s.handleError(err)
	}
	return ctx.JSON(stdhttp.StatusOK, code)
}

type acceptActivationRequest struct {
	Code        string `json:"code"`
	Password    string `json:"password"`
	NewPassword string `json:"new_password"`
	Email       string `json:"email"`
	FullName    string `json:"full_name"`
	Tenant      string `json:"tenant"`
	Subdomain   string `json:"subdomain"`
}

// AcceptActivation consumes an activation code and creates the user.
func (s *HTTPService) AcceptActivation(ctx khttp.Context) error {
	var req acceptActivationRequest
	if err := ctx.Bind(&req); err != nil {
		return toKratosError(apperr.Validation("body JSON tidak valid"))
	}
	password := req.Password
	if password == "" {
		password = req.NewPassword
	}
	tenant := req.Tenant
	if tenant == "" {
		tenant = req.Subdomain
	}
	user, code, err := s.uc.AcceptActivation(ctx.Request().Context(), biz.AcceptActivationInput{
		Code:          req.Code,
		Password:      password,
		Email:         req.Email,
		FullName:      req.FullName,
		Tenant:        tenant,
		Host:          ctx.Request().Host,
		ForwardedHost: forwardedHost(ctx.Request()),
		IP:            clientIP(ctx.Request()),
		UserAgent:     userAgent(ctx.Request()),
	})
	if err != nil {
		return s.handleError(err)
	}
	role := ""
	if len(user.Roles) > 0 {
		role = user.Roles[0]
	}
	return ctx.JSON(stdhttp.StatusOK, activationResponse{
		Status:         "ok",
		UserID:         user.ID,
		OrganizationID: user.OrganizationID,
		Tenant:         user.Tenant,
		Email:          user.Email,
		Role:           role,
		Code:           code.Code,
		User:           user,
	})
}

type adminUpdateUserRequest struct {
	Email    *string   `json:"email"`
	FullName *string   `json:"full_name"`
	Phone    *string   `json:"phone"`
	PhotoURL *string   `json:"photo_url"`
	Roles    *[]string `json:"roles"`
	Schools  *[]string `json:"schools"`
	Classes  *[]string `json:"classes"`
	IsActive *bool     `json:"is_active"`
}

type userEnvelope struct {
	Status string `json:"status,omitempty"`
	*biz.User
}

// UpdateUser applies admin identity updates.
func (s *HTTPService) UpdateUser(ctx khttp.Context) error {
	token, err := bearerToken(ctx.Request())
	if err != nil {
		return s.handleError(err)
	}
	var req adminUpdateUserRequest
	if err := ctx.Bind(&req); err != nil {
		return toKratosError(apperr.Validation("body JSON tidak valid"))
	}
	user, err := s.uc.UpdateUser(ctx.Request().Context(), token, ctx.Vars().Get("id"), biz.AdminUpdateUserInput{
		Email:     req.Email,
		FullName:  req.FullName,
		Phone:     req.Phone,
		PhotoURL:  req.PhotoURL,
		Roles:     req.Roles,
		Schools:   req.Schools,
		Classes:   req.Classes,
		IsActive:  req.IsActive,
		IP:        clientIP(ctx.Request()),
		UserAgent: userAgent(ctx.Request()),
	})
	if err != nil {
		return s.handleError(err)
	}
	return ctx.JSON(stdhttp.StatusOK, userEnvelope{Status: "ok", User: user})
}

// ListUsers lists identities in the caller's tenant.
func (s *HTTPService) ListUsers(ctx khttp.Context) error {
	token, err := bearerToken(ctx.Request())
	if err != nil {
		return s.handleError(err)
	}
	limit, _ := strconv.Atoi(ctx.Query().Get("limit"))
	offset, _ := strconv.Atoi(ctx.Query().Get("offset"))
	users, err := s.uc.ListUsers(ctx.Request().Context(), token, ctx.Query().Get("search"), limit, offset)
	if err != nil {
		return s.handleError(err)
	}
	return ctx.JSON(stdhttp.StatusOK, map[string]any{"users": users, "items": users})
}

// RequestPasswordReset issues a reset token for an admin-managed user.
func (s *HTTPService) RequestPasswordReset(ctx khttp.Context) error {
	token, err := bearerToken(ctx.Request())
	if err != nil {
		return s.handleError(err)
	}
	rawToken, err := s.uc.RequestPasswordReset(ctx.Request().Context(), token, ctx.Vars().Get("id"), clientIP(ctx.Request()))
	if err != nil {
		return s.handleError(err)
	}
	return ctx.JSON(stdhttp.StatusOK, map[string]any{
		"status": "ok",
		"token":  rawToken,
	})
}

// DeactivateUser disables a user and revokes sessions/tokens.
func (s *HTTPService) DeactivateUser(ctx khttp.Context) error {
	token, err := bearerToken(ctx.Request())
	if err != nil {
		return s.handleError(err)
	}
	if err := s.uc.DeactivateUser(ctx.Request().Context(), token, ctx.Vars().Get("id"), clientIP(ctx.Request()), userAgent(ctx.Request())); err != nil {
		return s.handleError(err)
	}
	return ctx.JSON(stdhttp.StatusOK, map[string]any{
		"status":    "ok",
		"user_id":   ctx.Vars().Get("id"),
		"is_active": false,
	})
}

// ReactivateUser re-enables a user and clears lockout.
func (s *HTTPService) ReactivateUser(ctx khttp.Context) error {
	token, err := bearerToken(ctx.Request())
	if err != nil {
		return s.handleError(err)
	}
	user, err := s.uc.ReactivateUser(ctx.Request().Context(), token, ctx.Vars().Get("id"), clientIP(ctx.Request()), userAgent(ctx.Request()))
	if err != nil {
		return s.handleError(err)
	}
	return ctx.JSON(stdhttp.StatusOK, userEnvelope{Status: "ok", User: user})
}

// ImportUsers creates users in bulk from a JSON array or {users:[...]} object.
func (s *HTTPService) ImportUsers(ctx khttp.Context) error {
	token, err := bearerToken(ctx.Request())
	if err != nil {
		return s.handleError(err)
	}
	raw, err := io.ReadAll(io.LimitReader(ctx.Request().Body, 4<<20))
	if err != nil {
		return toKratosError(apperr.Validation("body JSON tidak valid"))
	}
	var rows []biz.ImportUserInput
	if err := json.Unmarshal(raw, &rows); err != nil {
		var wrapper struct {
			Users []biz.ImportUserInput `json:"users"`
		}
		if err2 := json.Unmarshal(raw, &wrapper); err2 != nil {
			return toKratosError(apperr.Validation("body JSON tidak valid"))
		}
		rows = wrapper.Users
	}
	out, err := s.uc.ImportUsers(ctx.Request().Context(), token, rows, clientIP(ctx.Request()), userAgent(ctx.Request()))
	if err != nil {
		return s.handleError(err)
	}
	return ctx.JSON(stdhttp.StatusOK, out)
}

type roleSyncRequest struct {
	UserID            string          `json:"user_id"`
	OrganizationID    string          `json:"organization_id"`
	OrgID             string          `json:"org_id"`
	Tenant            string          `json:"tenant"`
	Email             string          `json:"email"`
	FullName          string          `json:"full_name"`
	Roles             json.RawMessage `json:"roles"`
	Schools           *[]string       `json:"schools"`
	AccessibleSchools *[]string       `json:"accessible_schools"`
	Classes           *[]string       `json:"classes"`
	ActorID           string          `json:"actor_id"`
}

type roleSyncResponse struct {
	Status            string    `json:"status"`
	UserID            string    `json:"user_id"`
	Roles             []string  `json:"roles"`
	Schools           []string  `json:"schools"`
	AccessibleSchools []string  `json:"accessible_schools"`
	Classes           []string  `json:"classes"`
	User              *biz.User `json:"user,omitempty"`
}

// SyncRoles is the internal contract used by access/backfill to push role,
// school, and class snapshots into auth.
func (s *HTTPService) SyncRoles(ctx khttp.Context) error {
	if s.internalSecret != "" {
		secret := strings.TrimSpace(ctx.Request().Header.Get("X-Internal-Secret"))
		if secret == "" {
			if bearer, err := bearerToken(ctx.Request()); err == nil {
				secret = bearer
			}
		}
		if secret != s.internalSecret {
			return s.handleError(apperr.PermissionDenied("secret internal tidak valid"))
		}
	}
	var req roleSyncRequest
	if err := ctx.Bind(&req); err != nil {
		return toKratosError(apperr.Validation("body JSON tidak valid"))
	}
	orgID := req.OrganizationID
	if orgID == "" {
		orgID = req.OrgID
	}
	var roles *[]string
	if len(req.Roles) > 0 && string(req.Roles) != "null" {
		parsed, scopedSchools, err := parseSyncRoles(req.Roles)
		if err != nil {
			return toKratosError(apperr.Validation("format roles tidak valid"))
		}
		roles = &parsed
		if len(scopedSchools) > 0 {
			if req.Schools == nil {
				req.Schools = &scopedSchools
			} else {
				merged := append([]string{}, (*req.Schools)...)
				merged = append(merged, scopedSchools...)
				req.Schools = &merged
			}
		}
	}
	schools := req.Schools
	if schools == nil {
		schools = req.AccessibleSchools
	}
	user, err := s.uc.SyncRoles(ctx.Request().Context(), biz.RoleSyncInput{
		UserID:         req.UserID,
		OrganizationID: orgID,
		Tenant:         req.Tenant,
		Email:          req.Email,
		FullName:       req.FullName,
		Roles:          roles,
		Schools:        schools,
		Classes:        req.Classes,
		ActorID:        req.ActorID,
		IP:             clientIP(ctx.Request()),
	})
	if err != nil {
		return s.handleError(err)
	}
	return ctx.JSON(stdhttp.StatusOK, roleSyncResponse{
		Status:            "ok",
		UserID:            user.ID,
		Roles:             user.Roles,
		Schools:           user.Schools,
		AccessibleSchools: user.Schools,
		Classes:           user.Classes,
		User:              user,
	})
}

func parseSyncRoles(raw json.RawMessage) ([]string, []string, error) {
	var scalar []string
	if err := json.Unmarshal(raw, &scalar); err == nil {
		return biz.NormalizeRoles(scalar), nil, nil
	}
	var objects []struct {
		Role     string `json:"role"`
		SchoolID string `json:"school_id"`
	}
	if err := json.Unmarshal(raw, &objects); err != nil {
		return nil, nil, err
	}
	roles := make([]string, 0, len(objects))
	schools := make([]string, 0)
	for _, item := range objects {
		if role := strings.TrimSpace(item.Role); role != "" {
			roles = append(roles, role)
		}
		if sid := strings.TrimSpace(item.SchoolID); sid != "" {
			schools = append(schools, sid)
		}
	}
	return biz.NormalizeRoles(roles), biz.NormalizeIDs(schools), nil
}

func bearerToken(r *stdhttp.Request) (string, error) {
	header := strings.TrimSpace(r.Header.Get("Authorization"))
	if header == "" {
		return "", apperr.TokenInvalid()
	}
	parts := strings.Fields(header)
	if len(parts) != 2 || !strings.EqualFold(parts[0], "Bearer") || parts[1] == "" {
		return "", apperr.TokenInvalid()
	}
	return parts[1], nil
}

func clientIP(r *stdhttp.Request) string {
	if forwarded := strings.TrimSpace(r.Header.Get("X-Forwarded-For")); forwarded != "" {
		if i := strings.Index(forwarded, ","); i >= 0 {
			forwarded = strings.TrimSpace(forwarded[:i])
		}
		if forwarded != "" {
			return forwarded
		}
	}
	if realIP := strings.TrimSpace(r.Header.Get("X-Real-IP")); realIP != "" {
		return realIP
	}
	host, _, err := net.SplitHostPort(strings.TrimSpace(r.RemoteAddr))
	if err == nil {
		return host
	}
	return strings.TrimSpace(r.RemoteAddr)
}

func userAgent(r *stdhttp.Request) string {
	return strings.TrimSpace(r.Header.Get("User-Agent"))
}

// forwardedHost returns the X-Forwarded-Host set by the BFF/gateway from its
// own server-validated host. Only the first entry is used. The custom
// X-Tenant-Host header is deliberately never consulted for tenant routing.
func forwardedHost(r *stdhttp.Request) string {
	v := strings.TrimSpace(r.Header.Get("X-Forwarded-Host"))
	if i := strings.Index(v, ","); i >= 0 {
		v = strings.TrimSpace(v[:i])
	}
	return v
}

func timeDurationDays(days int) time.Duration {
	return time.Duration(days) * 24 * time.Hour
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
