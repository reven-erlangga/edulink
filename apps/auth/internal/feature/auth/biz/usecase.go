package biz

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"net/mail"
	"net/url"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/edulink/auth/internal/shared/apperr"
	"github.com/edulink/auth/internal/shared/password"
)

// ErrResetTokenInvalid is returned by PasswordResetRepository when a token is
// unknown, expired, already consumed, or belongs to an inactive user.
var ErrResetTokenInvalid = errors.New("password reset token invalid")

// ForgotPasswordMessage is the enumeration-safe response message.
const ForgotPasswordMessage = "Jika email terdaftar, tautan reset password telah dikirim"

// UsecaseOption customizes auth usecase dependencies.
type UsecaseOption func(*Usecase)

// WithPasswordReset enables forgot/reset password orchestration.
func WithPasswordReset(repo PasswordResetRepository, mailer PasswordResetMailer, policy PasswordResetPolicy) UsecaseOption {
	return func(uc *Usecase) {
		uc.resets = repo
		uc.mailer = mailer
		uc.resetPolicy = policy
	}
}

// WithClock overrides the clock used for password reset timestamps (tests).
func WithClock(now func() time.Time) UsecaseOption {
	return func(uc *Usecase) {
		if now != nil {
			uc.now = now
		}
	}
}

// WithTokenGenerator overrides reset token generation (tests).
func WithTokenGenerator(gen func() (string, error)) UsecaseOption {
	return func(uc *Usecase) {
		if gen != nil {
			uc.newToken = gen
		}
	}
}

// Usecase implements login, refresh, logout, and password reset orchestration.
type Usecase struct {
	users       UserRepository
	hydra       HydraClient
	publicURL   string
	resets      PasswordResetRepository
	mailer      PasswordResetMailer
	resetPolicy PasswordResetPolicy
	now         func() time.Time
	newToken    func() (string, error)
}

// NewUsecase builds an auth usecase. publicURL is the browser-facing Hydra URL.
func NewUsecase(users UserRepository, hydra HydraClient, publicURL string, opts ...UsecaseOption) *Usecase {
	uc := &Usecase{
		users:     users,
		hydra:     hydra,
		publicURL: strings.TrimRight(publicURL, "/"),
		now:       time.Now,
		newToken:  generateResetToken,
	}
	for _, opt := range opts {
		opt(uc)
	}
	return uc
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

// ForgotPassword issues a single-use reset token and sends the reset link when
// the account exists and is active. Unknown/inactive accounts and cooldown
// suppression are silent no-ops so the HTTP response cannot enumerate users.
func (uc *Usecase) ForgotPassword(ctx context.Context, in ForgotPasswordInput) error {
	tenant := strings.ToLower(strings.TrimSpace(in.Tenant))
	email := NormalizeEmail(in.Email)
	if tenant == "" || email == "" {
		return apperr.Validation("tenant dan email wajib diisi")
	}
	if !plausibleEmail(email) {
		return apperr.Validation("format email tidak valid")
	}
	if uc.resets == nil || uc.mailer == nil {
		return apperr.PasswordResetUnavailable("layanan reset password belum dikonfigurasi")
	}

	user, err := uc.users.FindByIdentifier(ctx, tenant, email)
	if err != nil {
		var appErr *apperr.Error
		if errors.As(err, &appErr) {
			return err
		}
		return err
	}
	if user == nil || !user.IsActive {
		return nil
	}

	token, err := uc.newToken()
	if err != nil {
		return fmt.Errorf("generate password reset token: %w", err)
	}
	now := uc.now().UTC()
	ttl := uc.resetPolicy.TokenTTL
	if ttl <= 0 {
		ttl = 30 * time.Minute
	}
	issued, err := uc.resets.IssueResetToken(ctx, user.ID, hashResetToken(token), now, now.Add(ttl), uc.resetPolicy.Cooldown)
	if err != nil {
		return err
	}
	if !issued {
		return nil
	}

	resetURL, err := buildResetURL(uc.resetPolicy.ResetURL, token)
	if err != nil {
		return err
	}
	expiresMinutes := int(ttl / time.Minute)
	if expiresMinutes < 1 {
		expiresMinutes = 1
	}
	if err := uc.mailer.SendPasswordReset(ctx, PasswordResetEmail{
		ToEmail:        user.Email,
		ToName:         user.FullName,
		Tenant:         user.Tenant,
		ResetURL:       resetURL,
		ExpiresMinutes: expiresMinutes,
	}); err != nil {
		return err
	}
	return nil
}

// ResetPassword validates a single-use reset token, replaces the password hash,
// consumes every outstanding token for the user, and best-effort invalidates
// Hydra login sessions.
func (uc *Usecase) ResetPassword(ctx context.Context, in ResetPasswordInput) error {
	token := strings.TrimSpace(in.Token)
	if token == "" {
		return apperr.Validation("token reset password wajib diisi")
	}
	if uc.resets == nil {
		return apperr.PasswordResetUnavailable("layanan reset password belum dikonfigurasi")
	}
	minLen := uc.resetPolicy.MinPasswordLength
	if minLen <= 0 {
		minLen = 8
	}
	if utf8.RuneCountInString(in.Password) < minLen {
		return apperr.Validation(fmt.Sprintf("password minimal %d karakter", minLen))
	}

	hash, err := password.Hash(in.Password, password.DefaultParams)
	if err != nil {
		return fmt.Errorf("hash new password: %w", err)
	}
	user, err := uc.resets.ConsumeResetToken(ctx, hashResetToken(token), uc.now().UTC(), hash)
	if err != nil {
		if errors.Is(err, ErrResetTokenInvalid) {
			return apperr.ResetTokenInvalid()
		}
		return err
	}
	if uc.hydra != nil && user != nil && user.ID != "" {
		// Best-effort: password is already changed, so session cleanup must not
		// turn a successful reset into an error.
		_ = uc.hydra.DeleteLoginSessions(ctx, user.ID)
	}
	return nil
}

func plausibleEmail(email string) bool {
	addr, err := mail.ParseAddress(email)
	return err == nil && addr.Address == email && strings.Contains(email, "@")
}

func generateResetToken() (string, error) {
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(buf), nil
}

func hashResetToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

func buildResetURL(base, token string) (string, error) {
	if strings.TrimSpace(base) == "" {
		return "", fmt.Errorf("password reset URL is not configured")
	}
	u, err := url.Parse(base)
	if err != nil || u.Scheme == "" || u.Host == "" {
		return "", fmt.Errorf("password reset URL is invalid")
	}
	q := u.Query()
	q.Set("token", token)
	u.RawQuery = q.Encode()
	return u.String(), nil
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
