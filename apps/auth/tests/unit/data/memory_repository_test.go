package data_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/edulink/auth/internal/feature/auth/biz"
	"github.com/edulink/auth/internal/feature/auth/data"
)

func testResetRepo() (*data.MemoryUserRepository, time.Time) {
	now := time.Date(2027, 1, 1, 8, 0, 0, 0, time.UTC)
	users := []biz.User{
		{ID: "u-1", Tenant: "demo", Email: "active@demo.sch.id", PasswordHash: "old", Roles: []string{"teacher"}, IsActive: true},
		{ID: "u-2", Tenant: "demo", Email: "inactive@demo.sch.id", PasswordHash: "old", Roles: []string{"teacher"}, IsActive: false},
	}
	return data.NewMemoryUserRepository(users), now
}

func TestMemoryIssueResetTokenCooldownAndExpiry(t *testing.T) {
	repo, now := testResetRepo()
	ctx := context.Background()
	ok, err := repo.IssueResetToken(ctx, "u-1", "hash-1", now, now.Add(30*time.Minute), time.Minute)
	if err != nil || !ok {
		t.Fatalf("first issue = ok %v err %v", ok, err)
	}
	ok, err = repo.IssueResetToken(ctx, "u-1", "hash-2", now.Add(59*time.Second), now.Add(31*time.Minute), time.Minute)
	if err != nil || ok {
		t.Fatalf("issue inside cooldown = ok %v err %v, want suppressed", ok, err)
	}
	ok, err = repo.IssueResetToken(ctx, "u-1", "hash-2", now.Add(61*time.Second), now.Add(32*time.Minute), time.Minute)
	if err != nil || !ok {
		t.Fatalf("issue after cooldown = ok %v err %v", ok, err)
	}
	ok, err = repo.IssueResetToken(ctx, "missing", "hash-x", now, now.Add(time.Minute), time.Minute)
	if err != nil || ok {
		t.Fatalf("issue missing user = ok %v err %v", ok, err)
	}
}

func TestMemoryConsumeResetTokenSingleUseAndInvalidatesSiblings(t *testing.T) {
	repo, now := testResetRepo()
	ctx := context.Background()
	for _, token := range []string{"hash-1", "hash-2"} {
		ok, err := repo.IssueResetToken(ctx, "u-1", token, now, now.Add(30*time.Minute), 0)
		if err != nil || !ok {
			t.Fatalf("issue %s = ok %v err %v", token, ok, err)
		}
		now = now.Add(time.Second)
	}
	u, err := repo.ConsumeResetToken(ctx, "hash-2", now, "new-hash")
	if err != nil {
		t.Fatalf("consume: %v", err)
	}
	if u.ID != "u-1" || u.PasswordHash != "new-hash" {
		t.Fatalf("unexpected user after consume: %+v", u)
	}
	if _, err := repo.ConsumeResetToken(ctx, "hash-2", now, "other-hash"); !errors.Is(err, biz.ErrResetTokenInvalid) {
		t.Fatalf("reuse error = %v, want ErrResetTokenInvalid", err)
	}
	if _, err := repo.ConsumeResetToken(ctx, "hash-1", now, "other-hash"); !errors.Is(err, biz.ErrResetTokenInvalid) {
		t.Fatalf("sibling token error = %v, want ErrResetTokenInvalid", err)
	}
	found, err := repo.FindByIdentifier(ctx, "demo", "active@demo.sch.id")
	if err != nil || found == nil || found.PasswordHash != "new-hash" {
		t.Fatalf("stored password hash not updated: user=%+v err=%v", found, err)
	}
}

func TestMemoryConsumeResetTokenRejectsExpiredAndInactive(t *testing.T) {
	repo, now := testResetRepo()
	ctx := context.Background()
	if ok, err := repo.IssueResetToken(ctx, "u-1", "expired", now, now.Add(time.Minute), 0); err != nil || !ok {
		t.Fatalf("issue expired: ok=%v err=%v", ok, err)
	}
	if _, err := repo.ConsumeResetToken(ctx, "expired", now.Add(time.Minute), "new-hash"); !errors.Is(err, biz.ErrResetTokenInvalid) {
		t.Fatalf("expired token error = %v", err)
	}
	if _, err := repo.ConsumeResetToken(ctx, "unknown", now, "new-hash"); !errors.Is(err, biz.ErrResetTokenInvalid) {
		t.Fatalf("unknown token error = %v", err)
	}
	if ok, err := repo.IssueResetToken(ctx, "u-2", "inactive", now, now.Add(time.Minute), 0); err != nil || !ok {
		t.Fatalf("issue inactive: ok=%v err=%v", ok, err)
	}
	if _, err := repo.ConsumeResetToken(ctx, "inactive", now, "new-hash"); !errors.Is(err, biz.ErrResetTokenInvalid) {
		t.Fatalf("inactive user token error = %v", err)
	}
}

func TestMemoryFindByIdentifierNormalizes(t *testing.T) {
	repo, _ := testResetRepo()
	u, err := repo.FindByIdentifier(context.Background(), " DEMO ", " Active@Demo.Sch.ID ")
	if err != nil || u == nil || u.ID != "u-1" {
		t.Fatalf("FindByIdentifier = %+v err=%v", u, err)
	}
	if u, err := repo.FindByIdentifier(context.Background(), "other", "active@demo.sch.id"); err != nil || u != nil {
		t.Fatalf("unknown tenant = %+v err=%v", u, err)
	}
}

func TestMemoryTokenVersionBumpsOnScopeChangesAndResets(t *testing.T) {
	repo, now := testResetRepo()
	ctx := context.Background()
	user, err := repo.FindByID(ctx, "u-1")
	if err != nil {
		t.Fatalf("FindByID: %v", err)
	}
	if user.TokenVersion != 0 {
		t.Fatalf("initial token version = %d, want 0", user.TokenVersion)
	}
	if err := repo.UpdateRoles(ctx, "u-1", []string{"teacher", "staff"}, []string{"school-1"}, []string{"class-1"}, now); err != nil {
		t.Fatalf("UpdateRoles: %v", err)
	}
	user, _ = repo.FindByID(ctx, "u-1")
	if user.TokenVersion != 1 {
		t.Fatalf("after UpdateRoles token version = %d, want 1", user.TokenVersion)
	}
	if err := repo.UpdateRoles(ctx, "u-1", []string{"teacher", "staff"}, []string{"school-1"}, []string{"class-1"}, now); err != nil {
		t.Fatalf("UpdateRoles no-op: %v", err)
	}
	user, _ = repo.FindByID(ctx, "u-1")
	if user.TokenVersion != 1 {
		t.Fatalf("no-op UpdateRoles token version = %d, want 1", user.TokenVersion)
	}
	// UpdateUser with unchanged scope keeps the version.
	user.FullName = "Renamed"
	if err := repo.UpdateUser(ctx, user); err != nil {
		t.Fatalf("UpdateUser profile: %v", err)
	}
	user, _ = repo.FindByID(ctx, "u-1")
	if user.TokenVersion != 1 {
		t.Fatalf("profile-only UpdateUser version = %d, want 1", user.TokenVersion)
	}
	// UpdateUser with changed roles bumps the version.
	user.Roles = []string{"admin"}
	if err := repo.UpdateUser(ctx, user); err != nil {
		t.Fatalf("UpdateUser roles: %v", err)
	}
	user, _ = repo.FindByID(ctx, "u-1")
	if user.TokenVersion != 2 {
		t.Fatalf("scope-changing UpdateUser version = %d, want 2", user.TokenVersion)
	}
	if err := repo.SetActive(ctx, "u-1", false, now); err != nil {
		t.Fatalf("SetActive: %v", err)
	}
	if err := repo.SetActive(ctx, "u-1", true, now); err != nil {
		t.Fatalf("SetActive reactivate: %v", err)
	}
	user, _ = repo.FindByID(ctx, "u-1")
	if user.TokenVersion != 4 {
		t.Fatalf("after SetActive x2 version = %d, want 4", user.TokenVersion)
	}
	ok, err := repo.IssueResetToken(ctx, "u-1", "hash", now, now.Add(time.Hour), 0)
	if err != nil || !ok {
		t.Fatalf("IssueResetToken = %v %v", ok, err)
	}
	if _, err := repo.ConsumeResetToken(ctx, "hash", now, "new-hash"); err != nil {
		t.Fatalf("ConsumeResetToken: %v", err)
	}
	user, _ = repo.FindByID(ctx, "u-1")
	if user.TokenVersion != 5 {
		t.Fatalf("after ConsumeResetToken version = %d, want 5", user.TokenVersion)
	}
}
