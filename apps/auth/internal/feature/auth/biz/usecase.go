package biz

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"strings"

	"github.com/edulink/auth/internal/shared/apperr"
	"github.com/edulink/auth/internal/shared/password"
)

// Usecase implements login, refresh, and logout orchestration.
type Usecase struct {
	users     UserRepository
	hydra     HydraClient
	publicURL string
}

// NewUsecase builds an auth usecase. publicURL is the browser-facing Hydra URL.
func NewUsecase(users UserRepository, hydra HydraClient, publicURL string) *Usecase {
	return &Usecase{
		users:     users,
		hydra:     hydra,
		publicURL: strings.TrimRight(publicURL, "/"),
	}
}

// Login verifies credentials and completes a Hydra authorization-code + PKCE
// flow on behalf of the authenticated identity.
func (uc *Usecase) Login(ctx context.Context, in LoginInput) (*LoginOutput, error) {
	tenant := strings.ToLower(strings.TrimSpace(in.Tenant))
	identifier := NormalizeEmail(in.Identifier)
	if tenant == "" || identifier == "" || in.Password == "" {
		return nil, apperr.Validation("tenant, identifier, dan password wajib diisi")
	}

	user, err := uc.users.FindByIdentifier(ctx, tenant, identifier)
	if err != nil {
		var appErr *apperr.Error
		if errors.As(err, &appErr) {
			return nil, err
		}
		// Do not leak whether the account exists.
		return nil, apperr.BadCredentials()
	}
	if user == nil {
		return nil, apperr.BadCredentials()
	}
	if !user.IsActive {
		return nil, apperr.AccountDisabled()
	}
	ok, err := password.Compare(in.Password, user.PasswordHash)
	if err != nil || !ok {
		return nil, apperr.BadCredentials()
	}
	role, ok := user.SelectRole(in.Role)
	if !ok || role == "" {
		return nil, apperr.RoleNotAllowed()
	}

	start, err := uc.hydra.BeginAuthorization(ctx, tenant)
	if err != nil {
		return nil, mapHydraError(err, "gagal memulai alur SSO Hydra")
	}
	claims := BuildSessionClaims(user, role)
	redirectTo, err := uc.hydra.AcceptLogin(ctx, start, user.ID, claims)
	if err != nil {
		return nil, mapHydraError(err, "gagal menerima login challenge Hydra")
	}
	redirectTo, err = uc.hydra.AcceptConsentIfNeeded(ctx, start, redirectTo, claims)
	if err != nil {
		return nil, mapHydraError(err, "gagal menerima consent Hydra")
	}
	code, state, err := extractCallback(redirectTo)
	if err != nil {
		return nil, apperr.HydraUnavailable("Hydra tidak mengembalikan authorization code yang valid")
	}
	if state != start.State {
		return nil, apperr.HydraUnavailable("state OAuth2 tidak cocok")
	}
	tokens, err := uc.hydra.ExchangeCode(ctx, start, code)
	if err != nil {
		return nil, mapHydraError(err, "gagal menukar authorization code dengan token Hydra")
	}
	if tokens.AccessToken == "" {
		return nil, apperr.HydraUnavailable("Hydra tidak mengembalikan access token")
	}
	if tokens.TokenType == "" {
		tokens.TokenType = "bearer"
	}
	return &LoginOutput{Tokens: tokens, User: *user, Role: role}, nil
}

// Refresh exchanges a refresh token for a fresh token set via Hydra.
func (uc *Usecase) Refresh(ctx context.Context, in RefreshInput) (TokenSet, error) {
	refresh := strings.TrimSpace(in.RefreshToken)
	if refresh == "" {
		return TokenSet{}, apperr.Validation("refresh_token wajib diisi")
	}
	tokens, err := uc.hydra.RefreshToken(ctx, refresh)
	if err != nil {
		return TokenSet{}, mapHydraError(err, "gagal memperbarui token di Hydra")
	}
	if tokens.AccessToken == "" {
		return TokenSet{}, apperr.HydraUnavailable("Hydra tidak mengembalikan access token")
	}
	if tokens.RefreshToken == "" {
		tokens.RefreshToken = refresh
	}
	if tokens.TokenType == "" {
		tokens.TokenType = "bearer"
	}
	return tokens, nil
}

// Logout revokes refresh/access tokens and removes the Hydra login session.
func (uc *Usecase) Logout(ctx context.Context, in LogoutInput) (*LogoutOutput, error) {
	access := strings.TrimSpace(in.AccessToken)
	refresh := strings.TrimSpace(in.RefreshToken)
	subject := strings.TrimSpace(in.Subject)
	if access == "" && refresh == "" && subject == "" {
		return nil, apperr.Validation("access_token, refresh_token, atau subject wajib diisi")
	}

	if subject == "" && access != "" {
		if intro, err := uc.hydra.Introspect(ctx, access); err == nil && intro.Active && intro.Sub != "" {
			subject = intro.Sub
		}
	}

	var errs []string
	if refresh != "" {
		if err := uc.hydra.RevokeToken(ctx, refresh, "refresh_token"); err != nil {
			errs = append(errs, "refresh_token")
		}
	}
	if access != "" {
		if err := uc.hydra.RevokeToken(ctx, access, "access_token"); err != nil {
			errs = append(errs, "access_token")
		}
	}
	if subject != "" {
		if err := uc.hydra.DeleteLoginSessions(ctx, subject); err != nil {
			errs = append(errs, "login_session")
		}
	}
	if len(errs) > 0 {
		return nil, apperr.LogoutFailed("gagal logout pada: " + strings.Join(errs, ", "))
	}
	out := &LogoutOutput{Subject: subject}
	if strings.TrimSpace(in.IDTokenHint) != "" && strings.TrimSpace(in.PostLogoutRedirectURI) != "" {
		q := url.Values{}
		q.Set("id_token_hint", in.IDTokenHint)
		q.Set("post_logout_redirect_uri", in.PostLogoutRedirectURI)
		out.LogoutURL = uc.publicURL + "/oauth2/sessions/logout?" + q.Encode()
	}
	return out, nil
}

// BuildSessionClaims returns the flattened claims persisted in Hydra session.
func BuildSessionClaims(user *User, role string) map[string]string {
	return map[string]string{
		"tenant":  user.Tenant,
		"org_id":  user.OrganizationID,
		"email":   user.Email,
		"role":    role,
		"roles":   strings.Join(user.Roles, ","),
		"name":    user.FullName,
		"user_id": user.ID,
	}
}

func extractCallback(raw string) (code, state string, err error) {
	u, err := url.Parse(raw)
	if err != nil {
		return "", "", err
	}
	code = u.Query().Get("code")
	state = u.Query().Get("state")
	if code == "" {
		return "", "", fmt.Errorf("missing code in %q", raw)
	}
	return code, state, nil
}

func mapHydraError(err error, fallback string) error {
	var appErr *apperr.Error
	if errors.As(err, &appErr) {
		return appErr
	}
	return apperr.HydraUnavailable(fallback)
}
