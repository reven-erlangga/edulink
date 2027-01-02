//go:build integration

package integration_test

import (
	"context"
	"errors"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/edulink/auth/internal/feature/auth/biz"
	"github.com/edulink/auth/internal/feature/auth/data"
)

func TestIntegrationPostgresRepositoryIdentityCore(t *testing.T) {
	dsn := strings.TrimSpace(os.Getenv("AUTH_E2E_DATABASE_URL"))
	if dsn == "" {
		t.Skip("AUTH_E2E_DATABASE_URL is required")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	repo, err := data.NewPostgresUserRepository(ctx, dsn)
	if err != nil {
		t.Fatalf("connect auth db: %v", err)
	}
	defer repo.Close()
	cleanupPool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatalf("connect auth cleanup pool: %v", err)
	}
	defer cleanupPool.Close()

	suffix := time.Now().Format("20060102150405.000000")
	tenant := "pg" + strings.ReplaceAll(suffix, ".", "")
	userID := "aaaaaaaa-aaaa-4aaa-8aaa-" + padSuffix(suffix)
	orgID := "bbbbbbbb-bbbb-4bbb-8bbb-" + padSuffix(suffix)
	email := "repo-" + tenant + "@demo.sch.id"
	schoolID := "12121212-1212-4212-8212-" + padSuffix(suffix)
	now := time.Now().UTC().Truncate(time.Microsecond)
	t.Cleanup(func() {
		_, _ = cleanupPool.Exec(context.Background(), `DELETE FROM auth_users WHERE tenant=$1`, tenant)
	})

	user := &biz.User{
		ID: userID, OrganizationID: orgID, Tenant: tenant, Email: email,
		FullName: "Repo Teacher", Phone: "0812", PhotoURL: "",
		PasswordHash: "hash-1", Roles: []string{"teacher"},
		Schools: []string{schoolID}, Classes: []string{"class-1"},
		IsActive: true, CreatedAt: now, UpdatedAt: now,
	}
	if err := repo.CreateUser(ctx, user); err != nil {
		t.Fatalf("CreateUser: %v", err)
	}
	if err := repo.CreateUser(ctx, user); !errors.Is(err, biz.ErrEmailTaken) {
		t.Fatalf("duplicate CreateUser = %v, want ErrEmailTaken", err)
	}
	found, err := repo.FindByIdentifier(ctx, tenant, strings.ToUpper(email))
	if err != nil || found == nil || found.ID != userID || len(found.Schools) != 1 || len(found.Classes) != 1 {
		t.Fatalf("FindByIdentifier = %+v err=%v", found, err)
	}
	if found.TokenVersion != 0 {
		t.Fatalf("initial token_version = %d, want 0", found.TokenVersion)
	}

	failed, locked, err := repo.RecordFailedLogin(ctx, userID, now, 2, 15*time.Minute)
	if err != nil || failed != 1 || locked != nil {
		t.Fatalf("RecordFailedLogin #1 = %d %v %v", failed, locked, err)
	}
	failed, locked, err = repo.RecordFailedLogin(ctx, userID, now, 2, 15*time.Minute)
	if err != nil || failed != 2 || locked == nil || !locked.After(now) {
		t.Fatalf("RecordFailedLogin #2 = %d %v %v", failed, locked, err)
	}
	if err := repo.ResetLoginState(ctx, userID, now); err != nil {
		t.Fatalf("ResetLoginState: %v", err)
	}
	if err := repo.UpdatePassword(ctx, userID, "hash-2", now); err != nil {
		t.Fatalf("UpdatePassword: %v", err)
	}
	if err := repo.UpdateRoles(ctx, userID, []string{"owner", "teacher"}, []string{"school-2"}, nil, now); err != nil {
		t.Fatalf("UpdateRoles: %v", err)
	}
	afterRoles, err := repo.FindByID(ctx, userID)
	if err != nil || afterRoles.TokenVersion != 1 {
		t.Fatalf("token_version after UpdateRoles = %+v err=%v, want 1", afterRoles, err)
	}
	if err := repo.UpdateRoles(ctx, userID, []string{"owner", "teacher"}, []string{"school-2"}, nil, now); err != nil {
		t.Fatalf("UpdateRoles no-op: %v", err)
	}
	afterNoopRoles, err := repo.FindByID(ctx, userID)
	if err != nil || afterNoopRoles.TokenVersion != 1 {
		t.Fatalf("token_version after no-op UpdateRoles = %+v err=%v, want 1", afterNoopRoles, err)
	}
	user.FullName = "Repo Updated"
	user.Roles = []string{"owner", "teacher"}
	user.Schools = []string{"school-2"}
	user.Classes = []string{}
	user.UpdatedAt = now
	if err := repo.UpdateUser(ctx, user); err != nil {
		t.Fatalf("UpdateUser: %v", err)
	}
	if user.TokenVersion != 1 {
		t.Fatalf("token_version after profile-only UpdateUser = %d, want 1", user.TokenVersion)
	}
	user.Roles = []string{"owner", "teacher", "staff"}
	user.UpdatedAt = now.Add(time.Second)
	if err := repo.UpdateUser(ctx, user); err != nil {
		t.Fatalf("UpdateUser roles: %v", err)
	}
	if user.TokenVersion != 2 {
		t.Fatalf("token_version after scope-changing UpdateUser = %d, want 2", user.TokenVersion)
	}
	list, err := repo.ListUsers(ctx, tenant, "repo", 10, 0)
	if err != nil || len(list) != 1 || list[0].FullName != "Repo Updated" {
		t.Fatalf("ListUsers = %+v err=%v", list, err)
	}

	// Sessions.
	session1 := &biz.Session{
		ID: "cccccccc-cccc-4ccc-8ccc-" + padSuffix(suffix), UserID: userID,
		OrganizationID: orgID, Tenant: tenant, Device: "laptop", IP: "127.0.0.1",
		UserAgent: "agent", Source: biz.SessionSourceLegacy,
		CreatedAt: now, LastSeenAt: now, ExpiresAt: now.Add(time.Hour),
	}
	session2 := &biz.Session{
		ID: "dddddddd-dddd-4ddd-8ddd-" + padSuffix(suffix), UserID: userID,
		OrganizationID: orgID, Tenant: tenant, Device: "phone", IP: "127.0.0.2",
		UserAgent: "agent2", Source: biz.SessionSourceHydra, HydraSessionID: "hydra-sid-" + padSuffix(suffix),
		CreatedAt: now, LastSeenAt: now, ExpiresAt: now.Add(time.Hour),
	}
	if err := repo.CreateSession(ctx, session1); err != nil {
		t.Fatalf("CreateSession 1: %v", err)
	}
	if err := repo.CreateSession(ctx, session2); err != nil {
		t.Fatalf("CreateSession 2: %v", err)
	}
	sessions, err := repo.ListSessions(ctx, userID)
	if err != nil || len(sessions) != 2 {
		t.Fatalf("ListSessions = %v err=%v", sessions, err)
	}
	bySessionID := map[string]biz.Session{}
	for _, item := range sessions {
		bySessionID[item.ID] = item
	}
	if bySessionID[session1.ID].Source != biz.SessionSourceLegacy || bySessionID[session1.ID].HydraSessionID != "" {
		t.Fatalf("session1 source/hydra = %+v", bySessionID[session1.ID])
	}
	if bySessionID[session2.ID].Source != biz.SessionSourceHydra ||
		bySessionID[session2.ID].HydraSessionID != "hydra-sid-"+padSuffix(suffix) {
		t.Fatalf("session2 source/hydra = %+v", bySessionID[session2.ID])
	}
	ok, err := repo.RevokeSession(ctx, userID, session2.ID, now)
	if err != nil || !ok {
		t.Fatalf("RevokeSession = %v err=%v", ok, err)
	}
	revoked, err := repo.GetSession(ctx, session2.ID)
	if err != nil || revoked.RevokedAt == nil {
		t.Fatalf("revoked session = %+v err=%v", revoked, err)
	}
	if err := repo.TouchSession(ctx, session1.ID, now.Add(time.Minute)); err != nil {
		t.Fatalf("TouchSession: %v", err)
	}
	n, err := repo.RevokeAllSessions(ctx, userID, "", now)
	if err != nil || n != 1 {
		t.Fatalf("RevokeAllSessions = %d err=%v", n, err)
	}

	// Invitations.
	inv := &biz.Invitation{
		ID:             "eeeeeeee-eeee-4eee-8eee-" + padSuffix(suffix),
		OrganizationID: orgID, Tenant: tenant, SchoolID: schoolID,
		FullName: "Invited User", Email: "inv-" + email, Role: "teacher",
		TokenHash: "invhash-" + tenant, Status: "pending",
		ExpiresAt: now.Add(24 * time.Hour), InvitedBy: userID, CreatedAt: now,
	}
	if err := repo.CreateInvitation(ctx, inv); err != nil {
		t.Fatalf("CreateInvitation: %v", err)
	}
	invitedUser := &biz.User{
		ID:             "ffffffff-ffff-4fff-8fff-" + padSuffix(suffix),
		OrganizationID: orgID, Tenant: tenant, Email: inv.Email, FullName: inv.FullName,
		PasswordHash: "hash-invited", Roles: []string{"teacher"}, Schools: []string{schoolID},
		IsActive: true, CreatedAt: now, UpdatedAt: now,
	}
	accepted, acceptedInv, err := repo.AcceptInvitation(ctx, inv.TokenHash, now, invitedUser, "hash-invited")
	if err != nil || accepted.ID != invitedUser.ID || acceptedInv.Status != "used" {
		t.Fatalf("AcceptInvitation = %+v %+v err=%v", accepted, acceptedInv, err)
	}
	if _, _, err := repo.AcceptInvitation(ctx, inv.TokenHash, now, invitedUser, "hash-invited"); !errors.Is(err, biz.ErrInvitationNotPending) {
		t.Fatalf("reuse AcceptInvitation = %v, want ErrInvitationNotPending", err)
	}

	// Activation code.
	expires := now.Add(24 * time.Hour)
	codeSuffix := padSuffix(suffix)
	code := &biz.ActivationCode{
		ID:             "11111111-2222-4333-8444-" + padSuffix(suffix),
		OrganizationID: orgID, Tenant: tenant, SchoolID: schoolID,
		Code: "EDU" + codeSuffix[len(codeSuffix)-6:], Role: "student",
		FullName: "Activated Student", Email: "act-" + email, Status: "unused",
		ExpiresAt: &expires, CreatedAt: now,
	}
	if err := repo.IssueActivationCode(ctx, code); err != nil {
		t.Fatalf("IssueActivationCode: %v", err)
	}
	foundCode, err := repo.FindActivationCode(ctx, strings.ToLower(code.Code))
	if err != nil || foundCode.Code != code.Code {
		t.Fatalf("FindActivationCode = %+v err=%v", foundCode, err)
	}
	activatedUser := &biz.User{
		ID:             "22222222-3333-4444-8555-" + padSuffix(suffix),
		OrganizationID: orgID, Tenant: tenant, Email: code.Email, FullName: code.FullName,
		PasswordHash: "hash-activated", Roles: []string{"student"}, Schools: []string{schoolID},
		IsActive: true, CreatedAt: now, UpdatedAt: now,
	}
	activated, consumed, err := repo.ConsumeActivationCode(ctx, code.Code, now, activatedUser, "hash-activated")
	if err != nil || activated.ID != activatedUser.ID || consumed.Status != "used" {
		t.Fatalf("ConsumeActivationCode = %+v %+v err=%v", activated, consumed, err)
	}
	if _, _, err := repo.ConsumeActivationCode(ctx, code.Code, now, activatedUser, "hash-activated"); !errors.Is(err, biz.ErrActivationUsed) {
		t.Fatalf("reuse ConsumeActivationCode = %v, want ErrActivationUsed", err)
	}

	// Password reset consumes tokens and bumps token_version.
	if ok, err := repo.IssueResetToken(ctx, userID, "reset-"+tenant, now, now.Add(time.Hour), 0); err != nil || !ok {
		t.Fatalf("IssueResetToken = %v err=%v", ok, err)
	}
	resetUser, err := repo.ConsumeResetToken(ctx, "reset-"+tenant, now, "hash-3")
	if err != nil || resetUser.TokenVersion != 3 {
		t.Fatalf("ConsumeResetToken = %+v err=%v, want token_version 3", resetUser, err)
	}

	// Audit.
	if err := repo.WriteAudit(ctx, &biz.AuditEvent{
		ID: "33333333-4444-4555-8666-" + padSuffix(suffix), Action: "test.event",
		ActorUserID: userID, TargetUserID: userID, OrganizationID: orgID, Tenant: tenant,
		Before: map[string]any{"a": 1}, After: map[string]any{"b": true},
		Meta: map[string]any{"ip": "127.0.0.1"}, CreatedAt: now,
	}); err != nil {
		t.Fatalf("WriteAudit: %v", err)
	}
	if err := repo.SetActive(ctx, userID, false, now); err != nil {
		t.Fatalf("SetActive: %v", err)
	}
	deactivated, err := repo.FindByID(ctx, userID)
	if err != nil || deactivated.IsActive {
		t.Fatalf("FindByID after deactivate = %+v err=%v", deactivated, err)
	}
	if deactivated.TokenVersion != 4 {
		t.Fatalf("token_version after SetActive = %d, want 4", deactivated.TokenVersion)
	}
}

func padSuffix(suffix string) string {
	clean := strings.ReplaceAll(suffix, ".", "")
	for len(clean) < 12 {
		clean += "0"
	}
	return clean[len(clean)-12:]
}
