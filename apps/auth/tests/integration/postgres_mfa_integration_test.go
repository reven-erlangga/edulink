//go:build integration

package integration_test

import (
	"context"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/edulink/auth/internal/feature/auth/biz"
	"github.com/edulink/auth/internal/feature/auth/data"
)

func TestIntegrationPostgresRepositoryMfa(t *testing.T) {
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
	tenant := "pgmfa" + strings.ReplaceAll(suffix, ".", "")
	userID := "cccccccc-cccc-4ccc-8ccc-" + padSuffix(suffix)
	orgID := "dddddddd-dddd-4ddd-8ddd-" + padSuffix(suffix)
	email := "mfa-" + tenant + "@demo.sch.id"
	now := time.Now().UTC().Truncate(time.Microsecond)
	t.Cleanup(func() {
		_, _ = cleanupPool.Exec(context.Background(), `DELETE FROM auth_users WHERE tenant=$1`, tenant)
	})

	user := &biz.User{
		ID: userID, OrganizationID: orgID, Tenant: tenant, Email: email,
		FullName: "MFA Teacher", PasswordHash: "hash-1", Roles: []string{"teacher"},
		Schools: []string{"12121212-1212-4212-8212-" + padSuffix(suffix)}, Classes: []string{},
		IsActive: true, CreatedAt: now, UpdatedAt: now,
	}
	if err := repo.CreateUser(ctx, user); err != nil {
		t.Fatalf("CreateUser: %v", err)
	}

	// MFA enrollment round-trip: pending -> active -> delete.
	pending := &biz.UserMfa{UserID: userID, Secret: "JBSWY3DPEHPK3PXP", Status: biz.MfaStatusPending, CreatedAt: now, UpdatedAt: now}
	if err := repo.UpsertUserMfa(ctx, pending); err != nil {
		t.Fatalf("UpsertUserMfa pending: %v", err)
	}
	active := *pending
	active.Status = biz.MfaStatusActive
	active.EnrolledAt = &now
	if err := repo.UpsertUserMfa(ctx, &active); err != nil {
		t.Fatalf("UpsertUserMfa active: %v", err)
	}
	got, err := repo.GetUserMfa(ctx, userID)
	if err != nil || got == nil || got.Status != biz.MfaStatusActive || got.Secret != "JBSWY3DPEHPK3PXP" || got.EnrolledAt == nil {
		t.Fatalf("GetUserMfa = %+v err=%v", got, err)
	}

	// Login challenge round-trip: create -> attempts -> consume.
	challenge := &biz.MfaLoginChallenge{
		ID: "eeeeeeee-eeee-4eee-8eee-" + padSuffix(suffix), TokenHash: "hash-" + suffix,
		UserID: userID, Role: "teacher", Purpose: biz.MfaPurposeVerify, Tenant: tenant,
		IP: "10.0.0.1", ExpiresAt: now.Add(10 * time.Minute), CreatedAt: now,
	}
	if err := repo.CreateMfaChallenge(ctx, challenge); err != nil {
		t.Fatalf("CreateMfaChallenge: %v", err)
	}
	gotChallenge, err := repo.GetMfaChallengeByTokenHash(ctx, challenge.TokenHash)
	if err != nil || gotChallenge == nil || gotChallenge.UserID != userID {
		t.Fatalf("GetMfaChallengeByTokenHash = %+v err=%v", gotChallenge, err)
	}
	if attempts, err := repo.RecordMfaChallengeAttempt(ctx, challenge.TokenHash, now); err != nil || attempts != 1 {
		t.Fatalf("RecordMfaChallengeAttempt = %d err=%v", attempts, err)
	}
	if err := repo.ConsumeMfaChallenge(ctx, challenge.TokenHash, now); err != nil {
		t.Fatalf("ConsumeMfaChallenge: %v", err)
	}
	consumed, _ := repo.GetMfaChallengeByTokenHash(ctx, challenge.TokenHash)
	if consumed == nil || consumed.ConsumedAt == nil {
		t.Fatalf("challenge must be consumed: %+v", consumed)
	}

	// Email verification round-trip + verified marker on the user row.
	ev := &biz.EmailVerification{
		UserID: userID, CodeHash: "codehash-" + suffix, ExpiresAt: now.Add(15 * time.Minute), CreatedAt: now,
	}
	if err := repo.IssueEmailVerification(ctx, ev); err != nil {
		t.Fatalf("IssueEmailVerification: %v", err)
	}
	if attempts, err := repo.RecordEmailVerificationAttempt(ctx, userID, now); err != nil || attempts != 1 {
		t.Fatalf("RecordEmailVerificationAttempt = %d err=%v", attempts, err)
	}
	if err := repo.ConsumeEmailVerification(ctx, userID, now); err != nil {
		t.Fatalf("ConsumeEmailVerification: %v", err)
	}
	if err := repo.SetEmailVerified(ctx, userID, now); err != nil {
		t.Fatalf("SetEmailVerified: %v", err)
	}
	reloaded, err := repo.FindByID(ctx, userID)
	if err != nil || reloaded == nil || reloaded.EmailVerifiedAt == nil {
		t.Fatalf("FindByID after SetEmailVerified = %+v err=%v", reloaded, err)
	}

	if err := repo.DeleteUserMfa(ctx, userID); err != nil {
		t.Fatalf("DeleteUserMfa: %v", err)
	}
	got, _ = repo.GetUserMfa(ctx, userID)
	if got != nil {
		t.Fatalf("GetUserMfa after delete = %+v, want nil", got)
	}
}
