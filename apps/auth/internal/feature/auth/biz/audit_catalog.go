package biz

// Auth audit event catalog. Every event written by the usecase must exist in
// this catalog; tests assert the required authentication lifecycle events are
// present. Actions are stable identifiers consumed by Fluent Bit, OpenObserve,
// and dashboards.

// Audit categories.
const (
	AuditCategoryAuthentication = "authentication"
	AuditCategorySession        = "session"
	AuditCategoryPassword       = "password"
	AuditCategoryActivation     = "activation"
	AuditCategoryInvitation     = "invitation"
	AuditCategoryUserAdmin      = "user_admin"
)

// Audit severities.
const (
	AuditSeverityInfo     = "info"
	AuditSeverityNotice   = "notice"
	AuditSeverityWarning  = "warning"
	AuditSeverityCritical = "critical"
)

// Canonical auth audit action names.
const (
	AuditLoginSuccess = "login.success"
	AuditLoginFailed  = "login.failed"
	AuditLockout      = "account.lockout"
	AuditLogout       = "logout"

	AuditPasswordResetRequested   = "password.reset.requested"
	AuditPasswordResetCompleted   = "password.reset.completed"
	AuditPasswordResetRateLimited = "password.reset.rate_limited"
	AuditPasswordChange           = "password.change"
	AuditPasswordChangeFailed     = "password.change.failed"

	AuditActivationIssue  = "activation.issue"
	AuditActivationAccept = "activation.accept"

	AuditInvitationCreate = "invitation.create"
	AuditInvitationResend = "invitation.resend"
	AuditInvitationCancel = "invitation.cancel"
	AuditInvitationAccept = "invitation.accept"

	AuditSessionRevoke    = "session.revoke"
	AuditSessionRevokeAll = "session.revoke_all"

	AuditUserUpdate     = "user.update"
	AuditUserDeactivate = "user.deactivate"
	AuditUserReactivate = "user.reactivate"
	AuditUserImport     = "user.import"

	AuditRoleSync = "role.sync"

	AuditMfaChallengeCreated = "mfa.challenge.created"
	AuditMfaVerifyFailed     = "mfa.verify.failed"
	AuditMfaEnrollStarted    = "mfa.enroll.started"
	AuditMfaEnrollConfirmed  = "mfa.enroll.confirmed"
	AuditMfaDisabled         = "mfa.disabled"

	AuditEmailVerifyRequested = "email.verify.requested"
	AuditEmailVerifyCompleted = "email.verify.completed"
	AuditEmailVerifyFailed    = "email.verify.failed"

	AuditNotificationSent   = "notification.sent"
	AuditNotificationFailed = "notification.failed"
)

// AuditDefinition documents one catalog event.
type AuditDefinition struct {
	Action      string
	Category    string
	Severity    string
	Description string
}

// AuditCatalog is the authoritative list of auth audit events.
var AuditCatalog = []AuditDefinition{
	{AuditLoginSuccess, AuditCategoryAuthentication, AuditSeverityInfo, "Credentials accepted and a session established."},
	{AuditLoginFailed, AuditCategoryAuthentication, AuditSeverityWarning, "Login rejected: bad credentials, disabled/locked account, role not allowed, rate limit, or Hydra unavailable."},
	{AuditLockout, AuditCategoryAuthentication, AuditSeverityCritical, "Account locked after reaching the failed-login threshold."},
	{AuditLogout, AuditCategoryAuthentication, AuditSeverityInfo, "Session/tokens revoked and logout completed."},

	{AuditPasswordResetRequested, AuditCategoryPassword, AuditSeverityNotice, "Password reset link issued for an existing active account."},
	{AuditPasswordResetCompleted, AuditCategoryPassword, AuditSeverityNotice, "Password reset token consumed and password replaced."},
	{AuditPasswordResetRateLimited, AuditCategoryPassword, AuditSeverityWarning, "Password reset request rejected by an IP or account rate limit."},
	{AuditPasswordChange, AuditCategoryPassword, AuditSeverityNotice, "Authenticated user changed their password; other sessions revoked."},
	{AuditPasswordChangeFailed, AuditCategoryPassword, AuditSeverityWarning, "Password change rejected because the current password did not match."},

	{AuditActivationIssue, AuditCategoryActivation, AuditSeverityNotice, "Student or guardian activation code issued."},
	{AuditActivationAccept, AuditCategoryActivation, AuditSeverityNotice, "Activation code consumed and the account created."},

	{AuditInvitationCreate, AuditCategoryInvitation, AuditSeverityNotice, "User invitation created."},
	{AuditInvitationResend, AuditCategoryInvitation, AuditSeverityNotice, "User invitation email resent."},
	{AuditInvitationCancel, AuditCategoryInvitation, AuditSeverityNotice, "User invitation cancelled."},
	{AuditInvitationAccept, AuditCategoryInvitation, AuditSeverityNotice, "User invitation accepted and the account created."},

	{AuditSessionRevoke, AuditCategorySession, AuditSeverityNotice, "One session revoked by the owner."},
	{AuditSessionRevokeAll, AuditCategorySession, AuditSeverityNotice, "All sessions revoked by the owner."},

	{AuditUserUpdate, AuditCategoryUserAdmin, AuditSeverityNotice, "Admin updated a user identity or scope."},
	{AuditUserDeactivate, AuditCategoryUserAdmin, AuditSeverityNotice, "Admin deactivated a user and revoked sessions."},
	{AuditUserReactivate, AuditCategoryUserAdmin, AuditSeverityNotice, "Admin reactivated a user and cleared lockout."},
	{AuditUserImport, AuditCategoryUserAdmin, AuditSeverityNotice, "Admin imported users in bulk."},

	{AuditRoleSync, AuditCategoryUserAdmin, AuditSeverityNotice, "Internal role/school/class claims synchronized from the identity owner."},

	{AuditMfaChallengeCreated, AuditCategoryAuthentication, AuditSeverityNotice, "Second-step MFA login challenge issued after password verification."},
	{AuditMfaVerifyFailed, AuditCategoryAuthentication, AuditSeverityWarning, "MFA code verification rejected (wrong code, expired or exhausted challenge)."},
	{AuditMfaEnrollStarted, AuditCategoryAuthentication, AuditSeverityNotice, "TOTP enrollment started; secret not yet confirmed."},
	{AuditMfaEnrollConfirmed, AuditCategoryAuthentication, AuditSeverityNotice, "TOTP enrollment confirmed with a valid code; MFA is active."},
	{AuditMfaDisabled, AuditCategoryAuthentication, AuditSeverityWarning, "MFA disabled by the account owner after password re-authentication."},

	{AuditEmailVerifyRequested, AuditCategoryAuthentication, AuditSeverityNotice, "Email verification OTP issued for the account email."},
	{AuditEmailVerifyCompleted, AuditCategoryAuthentication, AuditSeverityNotice, "Email verification OTP consumed; account email marked verified."},
	{AuditEmailVerifyFailed, AuditCategoryAuthentication, AuditSeverityWarning, "Email verification rejected (wrong or expired code)."},

	{AuditNotificationSent, AuditCategoryAuthentication, AuditSeverityInfo, "Security notification email handed to the mail provider."},
	{AuditNotificationFailed, AuditCategoryAuthentication, AuditSeverityWarning, "Security notification email failed; the triggering security event still stands."},
}

var auditCatalogIndex = func() map[string]AuditDefinition {
	index := make(map[string]AuditDefinition, len(AuditCatalog))
	for _, definition := range AuditCatalog {
		index[definition.Action] = definition
	}
	return index
}()

// AuditDefinitionFor returns catalog metadata for an action.
func AuditDefinitionFor(action string) (AuditDefinition, bool) {
	definition, ok := auditCatalogIndex[action]
	return definition, ok
}

// IsCataloguedAuditAction reports whether action is part of the catalog.
func IsCataloguedAuditAction(action string) bool {
	_, ok := auditCatalogIndex[action]
	return ok
}
