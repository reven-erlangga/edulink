package biz

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"fmt"
	"math/big"
	"strings"
	"time"

	"github.com/edulink/auth/internal/shared/apperr"
	"github.com/edulink/auth/internal/shared/password"
)

// MFA error codes (stable machine codes for clients).
const (
	CodeMfaInvalidCode      = "MFA_INVALID_CODE"
	CodeMfaChallengeInvalid = "MFA_CHALLENGE_INVALID"
	CodeMfaDisabled         = "MFA_DISABLED"
	CodeMfaAlreadyEnabled   = "MFA_ALREADY_ENABLED"
	CodeMfaNotEnrolled      = "MFA_NOT_ENROLLED"
	CodeEmailCodeInvalid    = "EMAIL_CODE_INVALID"
)

func hashOpaqueToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

func mfaUnavailable() error {
	return apperr.New(503, "MFA_UNAVAILABLE", "MFA tidak tersedia di layanan ini")
}

func roleRequired(policy effectiveAuthPolicy, role string) bool {
	role = strings.ToLower(strings.TrimSpace(role))
	for _, required := range policy.mfaRequiredRoles {
		if strings.ToLower(strings.TrimSpace(required)) == role {
			return true
		}
	}
	return false
}

// mfaLoginGate implements the second login step. It runs after password and
// role checks, before any Hydra session exists. handled=true means Login
// must return the pending output (or its error) instead of tokens.
func (uc *Usecase) mfaLoginGate(ctx context.Context, user *User, role string, in LoginInput, now time.Time, policy effectiveAuthPolicy) (*LoginOutput, bool, error) {
	if !policy.mfaEnabled || uc.mfaRepo == nil {
		return nil, false, nil
	}
	rec, err := uc.mfaRepo.GetUserMfa(ctx, user.ID)
	if err != nil {
		return nil, true, err
	}
	active := rec != nil && rec.Status == MfaStatusActive
	if active {
		return uc.issueMfaChallenge(ctx, user, role, MfaPurposeVerify, in, now, policy, false)
	}
	if roleRequired(policy, role) {
		return uc.issueMfaChallenge(ctx, user, role, MfaPurposeEnroll, in, now, policy, true)
	}
	return nil, false, nil
}

func (uc *Usecase) issueMfaChallenge(ctx context.Context, user *User, role, purpose string, in LoginInput, now time.Time, policy effectiveAuthPolicy, enrollmentRequired bool) (*LoginOutput, bool, error) {
	rawToken, err := uc.newToken()
	if err != nil {
		return nil, true, fmt.Errorf("generate mfa token: %w", err)
	}
	challenge := &MfaLoginChallenge{
		ID:        newUUID(),
		TokenHash: hashOpaqueToken(rawToken),
		UserID:    user.ID,
		Role:      role,
		Purpose:   purpose,
		Tenant:    user.Tenant,
		IP:        in.IP,
		UserAgent: in.UserAgent,
		Device:    in.Device,
		ExpiresAt: now.Add(policy.mfaPendingTTL),
		CreatedAt: now,
	}
	if err := uc.mfaRepo.CreateMfaChallenge(ctx, challenge); err != nil {
		return nil, true, fmt.Errorf("create mfa challenge: %w", err)
	}
	uc.writeAudit(ctx, AuditEvent{
		Action: AuditMfaChallengeCreated, ActorUserID: user.ID, TargetUserID: user.ID,
		OrganizationID: user.OrganizationID, Tenant: user.Tenant, IP: in.IP, UserAgent: in.UserAgent,
		Meta: map[string]any{"purpose": purpose, "enrollment_required": enrollmentRequired},
	})
	return &LoginOutput{
		User: *user, Role: role,
		MfaRequired: true, MfaToken: rawToken, EnrollmentRequired: enrollmentRequired,
		MfaExpiresIn: int(policy.mfaPendingTTL / time.Second),
	}, true, nil
}

func (uc *Usecase) loadMfaChallenge(ctx context.Context, rawToken string, now time.Time) (*MfaLoginChallenge, error) {
	if uc.mfaRepo == nil {
		return nil, mfaUnavailable()
	}
	rawToken = strings.TrimSpace(rawToken)
	if rawToken == "" {
		return nil, apperr.New(401, CodeMfaChallengeInvalid, "token MFA tidak valid atau kedaluwarsa")
	}
	challenge, err := uc.mfaRepo.GetMfaChallengeByTokenHash(ctx, hashOpaqueToken(rawToken))
	if err != nil {
		return nil, err
	}
	if challenge == nil || challenge.ConsumedAt != nil || !challenge.ExpiresAt.After(now) {
		return nil, apperr.New(401, CodeMfaChallengeInvalid, "token MFA tidak valid atau kedaluwarsa")
	}
	return challenge, nil
}

func (uc *Usecase) failMfaChallenge(ctx context.Context, challenge *MfaLoginChallenge, user *User, policy effectiveAuthPolicy, ip, ua, stage string) error {
	attempts, err := uc.mfaRepo.RecordMfaChallengeAttempt(ctx, challenge.TokenHash, uc.now().UTC())
	if err == nil && attempts >= policy.mfaMaxAttempts {
		_ = uc.mfaRepo.ConsumeMfaChallenge(ctx, challenge.TokenHash, uc.now().UTC())
	}
	uc.writeAudit(ctx, AuditEvent{
		Action: AuditMfaVerifyFailed, ActorUserID: user.ID, TargetUserID: user.ID,
		OrganizationID: user.OrganizationID, Tenant: user.Tenant, IP: ip, UserAgent: ua,
		Meta: map[string]any{"stage": stage, "attempts": attempts, "purpose": challenge.Purpose},
	})
	return apperr.New(401, CodeMfaInvalidCode, "kode MFA salah atau tantangan sudah habis percobaannya")
}

// VerifyMfaInput completes a pending second-step login with a TOTP code.
type VerifyMfaInput struct {
	Token     string
	Code      string
	IP        string
	UserAgent string
}

// VerifyMFA exchanges a valid pending challenge + TOTP code for a full
// login (the Hydra session is only created here, on success).
func (uc *Usecase) VerifyMFA(ctx context.Context, in VerifyMfaInput) (*LoginOutput, error) {
	now := uc.now().UTC()
	challenge, err := uc.loadMfaChallenge(ctx, in.Token, now)
	if err != nil {
		return nil, err
	}
	if challenge.Purpose != MfaPurposeVerify {
		return nil, apperr.New(401, CodeMfaChallengeInvalid, "token MFA tidak valid untuk tahap verifikasi")
	}
	user, err := uc.users.FindByID(ctx, challenge.UserID)
	if err != nil || user == nil {
		return nil, apperr.New(401, CodeMfaChallengeInvalid, "token MFA tidak valid atau kedaluwarsa")
	}
	policy := uc.effectivePolicy(ctx, user.OrganizationID)
	rec, err := uc.mfaRepo.GetUserMfa(ctx, user.ID)
	if err != nil {
		return nil, err
	}
	if rec == nil || rec.Status != MfaStatusActive {
		return nil, apperr.New(403, CodeMfaNotEnrolled, "MFA belum diaktifkan untuk akun ini")
	}
	if !VerifyTotp(rec.Secret, in.Code, policy.mfaTotpPeriod, policy.mfaTotpDigits, now) {
		return nil, uc.failMfaChallenge(ctx, challenge, user, policy, in.IP, in.UserAgent, "verify")
	}
	if err := uc.mfaRepo.ConsumeMfaChallenge(ctx, challenge.TokenHash, now); err != nil {
		return nil, err
	}
	loginIn := LoginInput{
		Tenant: challenge.Tenant, IP: challenge.IP, UserAgent: challenge.UserAgent, Device: challenge.Device,
	}
	return uc.finishLogin(ctx, user, challenge.Role, loginIn, ipRateKey(challenge.IP, user.Email), now, policy)
}

// MfaEnrollStartOutput is returned once at enrollment start.
type MfaEnrollStartOutput struct {
	Secret      string
	OtpAuthURI  string
	AccountName string
}

// resolveMfaActor authenticates enrollment calls either with a full access
// token (normal session) or with a pending enroll challenge token
// (required-role login that must enroll before any session exists).
func (uc *Usecase) resolveMfaActor(ctx context.Context, accessToken, pendingToken string, now time.Time) (*User, *MfaLoginChallenge, error) {
	if strings.TrimSpace(pendingToken) != "" {
		challenge, err := uc.loadMfaChallenge(ctx, pendingToken, now)
		if err != nil {
			return nil, nil, err
		}
		if challenge.Purpose != MfaPurposeEnroll {
			return nil, nil, apperr.New(401, CodeMfaChallengeInvalid, "token MFA tidak valid untuk enrollment")
		}
		user, err := uc.users.FindByID(ctx, challenge.UserID)
		if err != nil || user == nil {
			return nil, nil, apperr.New(401, CodeMfaChallengeInvalid, "token MFA tidak valid atau kedaluwarsa")
		}
		return user, challenge, nil
	}
	if uc.mfaRepo == nil {
		return nil, nil, mfaUnavailable()
	}
	principal, _, err := uc.Authenticate(ctx, accessToken)
	if err != nil {
		return nil, nil, err
	}
	user, err := uc.users.FindByID(ctx, principal.UserID)
	if err != nil {
		if errors.Is(err, ErrUserNotFound) {
			return nil, nil, apperr.NotFound("pengguna tidak ditemukan")
		}
		return nil, nil, err
	}
	if user == nil {
		return nil, nil, apperr.NotFound("pengguna tidak ditemukan")
	}
	return user, nil, nil
}

// StartMfaEnrollment creates (or replaces) a pending TOTP secret.
func (uc *Usecase) StartMfaEnrollment(ctx context.Context, accessToken, pendingToken, ip, ua string) (*MfaEnrollStartOutput, error) {
	now := uc.now().UTC()
	user, _, err := uc.resolveMfaActor(ctx, accessToken, pendingToken, now)
	if err != nil {
		return nil, err
	}
	policy := uc.effectivePolicy(ctx, user.OrganizationID)
	if !policy.mfaEnabled {
		return nil, apperr.New(403, CodeMfaDisabled, "MFA tidak aktif untuk organisasi ini")
	}
	rec, err := uc.mfaRepo.GetUserMfa(ctx, user.ID)
	if err != nil {
		return nil, err
	}
	if rec != nil && rec.Status == MfaStatusActive {
		return nil, apperr.New(409, CodeMfaAlreadyEnabled, "MFA sudah aktif untuk akun ini")
	}
	secret, err := GenerateTotpSecret()
	if err != nil {
		return nil, fmt.Errorf("generate totp secret: %w", err)
	}
	pending := &UserMfa{
		UserID: user.ID, Secret: secret, Status: MfaStatusPending, CreatedAt: now, UpdatedAt: now,
	}
	if rec != nil {
		pending.CreatedAt = rec.CreatedAt
	}
	if err := uc.mfaRepo.UpsertUserMfa(ctx, pending); err != nil {
		return nil, err
	}
	uc.writeAudit(ctx, AuditEvent{
		Action: AuditMfaEnrollStarted, ActorUserID: user.ID, TargetUserID: user.ID,
		OrganizationID: user.OrganizationID, Tenant: user.Tenant, IP: ip, UserAgent: ua,
	})
	account := user.Email
	return &MfaEnrollStartOutput{
		Secret: secret, AccountName: account,
		OtpAuthURI: TotpOtpAuthURI("EduLink", account, secret, policy.mfaTotpDigits, policy.mfaTotpPeriod),
	}, nil
}

// ConfirmMfaEnrollmentInput confirms enrollment with a TOTP code. When
// PendingToken carries a required-role login challenge, success completes
// that login and returns full tokens.
type ConfirmMfaEnrollmentInput struct {
	AccessToken  string
	PendingToken string
	Code         string
	IP           string
	UserAgent    string
}

func (uc *Usecase) ConfirmMfaEnrollment(ctx context.Context, in ConfirmMfaEnrollmentInput) (*LoginOutput, error) {
	now := uc.now().UTC()
	user, challenge, err := uc.resolveMfaActor(ctx, in.AccessToken, in.PendingToken, now)
	if err != nil {
		return nil, err
	}
	policy := uc.effectivePolicy(ctx, user.OrganizationID)
	rec, err := uc.mfaRepo.GetUserMfa(ctx, user.ID)
	if err != nil {
		return nil, err
	}
	if rec == nil || rec.Status != MfaStatusPending {
		return nil, apperr.New(400, CodeMfaNotEnrolled, "enrollment MFA belum dimulai")
	}
	if !VerifyTotp(rec.Secret, in.Code, policy.mfaTotpPeriod, policy.mfaTotpDigits, now) {
		uc.writeAudit(ctx, AuditEvent{
			Action: AuditMfaVerifyFailed, ActorUserID: user.ID, TargetUserID: user.ID,
			OrganizationID: user.OrganizationID, Tenant: user.Tenant, IP: in.IP, UserAgent: in.UserAgent,
			Meta: map[string]any{"stage": "enroll_confirm"},
		})
		return nil, apperr.New(401, CodeMfaInvalidCode, "kode MFA salah")
	}
	rec.Status = MfaStatusActive
	rec.EnrolledAt = &now
	rec.UpdatedAt = now
	if err := uc.mfaRepo.UpsertUserMfa(ctx, rec); err != nil {
		return nil, err
	}
	uc.writeAudit(ctx, AuditEvent{
		Action: AuditMfaEnrollConfirmed, ActorUserID: user.ID, TargetUserID: user.ID,
		OrganizationID: user.OrganizationID, Tenant: user.Tenant, IP: in.IP, UserAgent: in.UserAgent,
	})
	uc.notifySecurity(ctx, user, NotificationMfaEnabled, "", in.IP, "")
	if challenge != nil {
		if err := uc.mfaRepo.ConsumeMfaChallenge(ctx, challenge.TokenHash, now); err != nil {
			return nil, err
		}
		loginIn := LoginInput{Tenant: challenge.Tenant, IP: challenge.IP, UserAgent: challenge.UserAgent, Device: challenge.Device}
		return uc.finishLogin(ctx, user, challenge.Role, loginIn, ipRateKey(challenge.IP, user.Email), now, policy)
	}
	return &LoginOutput{User: *user}, nil
}

// DisableMfaInput disables MFA after password re-authentication.
type DisableMfaInput struct {
	Password  string
	IP        string
	UserAgent string
}

func (uc *Usecase) DisableMfa(ctx context.Context, accessToken string, in DisableMfaInput) error {
	if uc.mfaRepo == nil {
		return mfaUnavailable()
	}
	principal, _, err := uc.Authenticate(ctx, accessToken)
	if err != nil {
		return err
	}
	user, err := uc.users.FindByID(ctx, principal.UserID)
	if err != nil || user == nil {
		return apperr.NotFound("pengguna tidak ditemukan")
	}
	ok, err := password.Compare(in.Password, user.PasswordHash)
	if err != nil || !ok {
		uc.writeAudit(ctx, AuditEvent{
			Action: AuditMfaVerifyFailed, ActorUserID: user.ID, TargetUserID: user.ID,
			OrganizationID: user.OrganizationID, Tenant: user.Tenant, IP: in.IP, UserAgent: in.UserAgent,
			Meta: map[string]any{"stage": "disable_bad_password"},
		})
		return apperr.New(401, "BAD_CREDENTIALS", "password salah")
	}
	if err := uc.mfaRepo.DeleteUserMfa(ctx, user.ID); err != nil {
		return err
	}
	uc.writeAudit(ctx, AuditEvent{
		Action: AuditMfaDisabled, ActorUserID: user.ID, TargetUserID: user.ID,
		OrganizationID: user.OrganizationID, Tenant: user.Tenant, IP: in.IP, UserAgent: in.UserAgent,
	})
	uc.notifySecurity(ctx, user, NotificationMfaDisabled, "", in.IP, "")
	return nil
}

// MfaStatusOutput reports MFA enrollment state for the profile page.
type MfaStatusOutput struct {
	Enabled    bool       `json:"enabled"`
	EnrolledAt *time.Time `json:"enrolled_at,omitempty"`
}

func (uc *Usecase) GetMfaStatus(ctx context.Context, accessToken string) (*MfaStatusOutput, error) {
	if uc.mfaRepo == nil {
		return nil, mfaUnavailable()
	}
	principal, _, err := uc.Authenticate(ctx, accessToken)
	if err != nil {
		return nil, err
	}
	rec, err := uc.mfaRepo.GetUserMfa(ctx, principal.UserID)
	if err != nil {
		return nil, err
	}
	if rec == nil || rec.Status != MfaStatusActive {
		return &MfaStatusOutput{}, nil
	}
	return &MfaStatusOutput{Enabled: true, EnrolledAt: rec.EnrolledAt}, nil
}

// --- Email verification OTP ---

func generateOtpCode() (string, error) {
	n, err := rand.Int(rand.Reader, big.NewInt(1_000_000))
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("%06d", n.Int64()), nil
}

// RequestEmailVerification issues a fresh OTP for the authenticated user's
// email and sends it through the security notifier.
func (uc *Usecase) RequestEmailVerification(ctx context.Context, accessToken, ip, ua string) error {
	if uc.mfaRepo == nil {
		return mfaUnavailable()
	}
	principal, _, err := uc.Authenticate(ctx, accessToken)
	if err != nil {
		return err
	}
	user, err := uc.users.FindByID(ctx, principal.UserID)
	if err != nil || user == nil {
		return apperr.NotFound("pengguna tidak ditemukan")
	}
	policy := uc.effectivePolicy(ctx, user.OrganizationID)
	code, err := generateOtpCode()
	if err != nil {
		return fmt.Errorf("generate email code: %w", err)
	}
	now := uc.now().UTC()
	rec := &EmailVerification{
		UserID: user.ID, CodeHash: hashOpaqueToken(code), ExpiresAt: now.Add(policy.emailVerifyTTL), CreatedAt: now,
	}
	if err := uc.mfaRepo.IssueEmailVerification(ctx, rec); err != nil {
		return err
	}
	if err := uc.sendSecurityNotification(ctx, user, SecurityNotification{
		ToEmail: user.Email, Kind: NotificationEmailVerificationCode, IP: ip, At: now, Code: code,
	}); err != nil {
		return err
	}
	uc.writeAudit(ctx, AuditEvent{
		Action: AuditEmailVerifyRequested, ActorUserID: user.ID, TargetUserID: user.ID,
		OrganizationID: user.OrganizationID, Tenant: user.Tenant, IP: ip, UserAgent: ua,
	})
	return nil
}

// VerifyEmail consumes an OTP and marks the account email verified.
func (uc *Usecase) VerifyEmail(ctx context.Context, accessToken, code, ip, ua string) error {
	if uc.mfaRepo == nil {
		return mfaUnavailable()
	}
	principal, _, err := uc.Authenticate(ctx, accessToken)
	if err != nil {
		return err
	}
	user, err := uc.users.FindByID(ctx, principal.UserID)
	if err != nil || user == nil {
		return apperr.NotFound("pengguna tidak ditemukan")
	}
	policy := uc.effectivePolicy(ctx, user.OrganizationID)
	now := uc.now().UTC()
	rec, err := uc.mfaRepo.GetEmailVerification(ctx, user.ID)
	if err != nil {
		return err
	}
	invalid := apperr.New(400, CodeEmailCodeInvalid, "kode verifikasi tidak valid atau sudah kedaluwarsa")
	if rec == nil || rec.ConsumedAt != nil || !rec.ExpiresAt.After(now) {
		uc.writeAudit(ctx, AuditEvent{
			Action: AuditEmailVerifyFailed, ActorUserID: user.ID, TargetUserID: user.ID,
			OrganizationID: user.OrganizationID, Tenant: user.Tenant, IP: ip, UserAgent: ua,
			Meta: map[string]any{"reason": "no_active_code"},
		})
		return invalid
	}
	if subtle.ConstantTimeCompare([]byte(rec.CodeHash), []byte(hashOpaqueToken(strings.TrimSpace(code)))) != 1 {
		attempts, _ := uc.mfaRepo.RecordEmailVerificationAttempt(ctx, user.ID, now)
		if attempts >= policy.mfaMaxAttempts {
			_ = uc.mfaRepo.ConsumeEmailVerification(ctx, user.ID, now)
		}
		uc.writeAudit(ctx, AuditEvent{
			Action: AuditEmailVerifyFailed, ActorUserID: user.ID, TargetUserID: user.ID,
			OrganizationID: user.OrganizationID, Tenant: user.Tenant, IP: ip, UserAgent: ua,
			Meta: map[string]any{"reason": "wrong_code", "attempts": attempts},
		})
		return invalid
	}
	if err := uc.mfaRepo.ConsumeEmailVerification(ctx, user.ID, now); err != nil {
		return err
	}
	if err := uc.mfaRepo.SetEmailVerified(ctx, user.ID, now); err != nil {
		return err
	}
	uc.writeAudit(ctx, AuditEvent{
		Action: AuditEmailVerifyCompleted, ActorUserID: user.ID, TargetUserID: user.ID,
		OrganizationID: user.OrganizationID, Tenant: user.Tenant, IP: ip, UserAgent: ua,
	})
	uc.notifySecurity(ctx, user, NotificationEmailVerified, "", ip, "")
	return nil
}

// --- Security notifications (best-effort) ---

func (uc *Usecase) notifySecurity(ctx context.Context, user *User, kind, device, ip, code string) {
	if user == nil || uc.notifier == nil {
		return
	}
	_ = uc.sendSecurityNotification(ctx, user, SecurityNotification{
		ToEmail: user.Email, Kind: kind, Device: device, IP: ip, At: uc.now().UTC(), Code: code,
	})
}

func (uc *Usecase) sendSecurityNotification(ctx context.Context, user *User, notification SecurityNotification) error {
	if uc.notifier == nil {
		return apperr.New(503, "NOTIFICATION_UNAVAILABLE", "notifikasi email tidak tersedia")
	}
	err := uc.notifier.SendSecurityNotification(ctx, notification)
	action := AuditNotificationSent
	if err != nil {
		action = AuditNotificationFailed
	}
	uc.writeAudit(ctx, AuditEvent{
		Action: action, ActorUserID: user.ID, TargetUserID: user.ID,
		OrganizationID: user.OrganizationID, Tenant: user.Tenant, IP: notification.IP,
		Meta: map[string]any{"kind": notification.Kind},
	})
	return err
}
