package service

import (
	stdhttp "net/http"
	"strings"

	khttp "github.com/go-kratos/kratos/v2/transport/http"

	"github.com/edulink/auth/internal/feature/auth/biz"
	"github.com/edulink/auth/internal/shared/apperr"
)

// Optional bearer token: enrollment endpoints accept either a full access
// token (authenticated session) or a pending MFA challenge token in the
// body (required-role login that must enroll before any session exists).
func optionalBearerToken(r *stdhttp.Request) string {
	token, err := bearerToken(r)
	if err != nil {
		return ""
	}
	return token
}

type verifyMfaRequest struct {
	MfaToken string `json:"mfa_token"`
	Token    string `json:"token"`
	Code     string `json:"code"`
}

// VerifyMFA completes a pending two-step login with a TOTP code.
func (s *HTTPService) VerifyMFA(ctx khttp.Context) error {
	var req verifyMfaRequest
	if err := ctx.Bind(&req); err != nil {
		return toKratosError(apperr.Validation("body JSON tidak valid"))
	}
	token := req.MfaToken
	if token == "" {
		token = req.Token
	}
	out, err := s.uc.VerifyMFA(ctx.Request().Context(), biz.VerifyMfaInput{
		Token: token, Code: req.Code,
		IP: clientIP(ctx.Request()), UserAgent: userAgent(ctx.Request()),
	})
	if err != nil {
		return s.handleError(err)
	}
	return ctx.JSON(stdhttp.StatusOK, toLoginResponse(out))
}

type mfaEnrollRequest struct {
	MfaToken string `json:"mfa_token,omitempty"`
	Token    string `json:"token,omitempty"`
	Code     string `json:"code,omitempty"`
	Password string `json:"password,omitempty"`
}

func (r mfaEnrollRequest) pendingToken() string {
	if strings.TrimSpace(r.MfaToken) != "" {
		return r.MfaToken
	}
	return r.Token
}

// MfaEnrollStart begins (or restarts) TOTP enrollment and returns the
// secret + otpauth URI exactly once.
func (s *HTTPService) MfaEnrollStart(ctx khttp.Context) error {
	var req mfaEnrollRequest
	_ = ctx.Bind(&req)
	out, err := s.uc.StartMfaEnrollment(ctx.Request().Context(),
		optionalBearerToken(ctx.Request()), req.pendingToken(),
		clientIP(ctx.Request()), userAgent(ctx.Request()))
	if err != nil {
		return s.handleError(err)
	}
	return ctx.JSON(stdhttp.StatusOK, map[string]any{
		"secret":       out.Secret,
		"otpauth_uri":  out.OtpAuthURI,
		"account_name": out.AccountName,
	})
}

// MfaEnrollConfirm activates enrollment after a valid TOTP code. With a
// pending enroll token it also completes that login (full tokens returned).
func (s *HTTPService) MfaEnrollConfirm(ctx khttp.Context) error {
	var req mfaEnrollRequest
	if err := ctx.Bind(&req); err != nil {
		return toKratosError(apperr.Validation("body JSON tidak valid"))
	}
	out, err := s.uc.ConfirmMfaEnrollment(ctx.Request().Context(), biz.ConfirmMfaEnrollmentInput{
		AccessToken: optionalBearerToken(ctx.Request()), PendingToken: req.pendingToken(),
		Code: req.Code, IP: clientIP(ctx.Request()), UserAgent: userAgent(ctx.Request()),
	})
	if err != nil {
		return s.handleError(err)
	}
	if out.Tokens.AccessToken != "" {
		return ctx.JSON(stdhttp.StatusOK, toLoginResponse(out))
	}
	return ctx.JSON(stdhttp.StatusOK, map[string]any{"status": "active", "mfa_enabled": true})
}

// MfaDisable disables MFA after password re-authentication.
func (s *HTTPService) MfaDisable(ctx khttp.Context) error {
	token, err := bearerToken(ctx.Request())
	if err != nil {
		return s.handleError(err)
	}
	var req mfaEnrollRequest
	if err := ctx.Bind(&req); err != nil {
		return toKratosError(apperr.Validation("body JSON tidak valid"))
	}
	if err := s.uc.DisableMfa(ctx.Request().Context(), token, biz.DisableMfaInput{
		Password: req.Password, IP: clientIP(ctx.Request()), UserAgent: userAgent(ctx.Request()),
	}); err != nil {
		return s.handleError(err)
	}
	return ctx.JSON(stdhttp.StatusOK, map[string]any{"status": "ok", "mfa_enabled": false})
}

// MfaStatus reports enrollment state for the authenticated caller.
func (s *HTTPService) MfaStatus(ctx khttp.Context) error {
	token, err := bearerToken(ctx.Request())
	if err != nil {
		return s.handleError(err)
	}
	out, err := s.uc.GetMfaStatus(ctx.Request().Context(), token)
	if err != nil {
		return s.handleError(err)
	}
	body := map[string]any{"enabled": out.Enabled}
	if out.EnrolledAt != nil {
		body["enrolled_at"] = out.EnrolledAt.UTC()
	}
	return ctx.JSON(stdhttp.StatusOK, body)
}

// EmailRequestVerification sends a fresh OTP to the account email.
func (s *HTTPService) EmailRequestVerification(ctx khttp.Context) error {
	token, err := bearerToken(ctx.Request())
	if err != nil {
		return s.handleError(err)
	}
	if err := s.uc.RequestEmailVerification(ctx.Request().Context(), token,
		clientIP(ctx.Request()), userAgent(ctx.Request())); err != nil {
		return s.handleError(err)
	}
	return ctx.JSON(stdhttp.StatusOK, map[string]any{"status": "ok"})
}

type emailVerifyRequest struct {
	Code string `json:"code"`
}

// EmailVerify marks the account email verified after a valid OTP.
func (s *HTTPService) EmailVerify(ctx khttp.Context) error {
	token, err := bearerToken(ctx.Request())
	if err != nil {
		return s.handleError(err)
	}
	var req emailVerifyRequest
	if err := ctx.Bind(&req); err != nil {
		return toKratosError(apperr.Validation("body JSON tidak valid"))
	}
	if err := s.uc.VerifyEmail(ctx.Request().Context(), token, req.Code,
		clientIP(ctx.Request()), userAgent(ctx.Request())); err != nil {
		return s.handleError(err)
	}
	return ctx.JSON(stdhttp.StatusOK, map[string]any{"status": "ok", "email_verified": true})
}
