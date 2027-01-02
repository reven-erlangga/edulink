package biz_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/edulink/auth/internal/feature/auth/biz"
	"github.com/edulink/auth/internal/feature/auth/data"
	"github.com/edulink/auth/internal/shared/apperr"
)

const (
	testTeacherID  = "00000000-0000-0000-0000-000000000109"
	sessionLegacy  = "11111111-1111-4111-8111-111111111111"
	sessionHydraA  = "22222222-2222-4222-8222-222222222222"
	sessionHydraB  = "33333333-3333-4333-8333-333333333333"
	hydraSIDLegacy = ""
	hydraSIDA      = "hydra-sid-a"
	hydraSIDB      = "hydra-sid-b"
)

func newSessionLifecycleFixture(t *testing.T, opts ...biz.UsecaseOption) (*biz.Usecase, *data.MemoryUserRepository, *fakeHydra, time.Time) {
	t.Helper()
	repo := data.NewMemoryUserRepository(data.DemoUsers())
	hydra := &fakeHydra{}
	now := time.Date(2027, 1, 2, 8, 0, 0, 0, time.UTC)
	base := []biz.UsecaseOption{
		biz.WithClock(func() time.Time { return now }),
	}
	base = append(base, opts...)
	uc := biz.NewUsecase(repo, hydra, "http://localhost:4444/", base...)
	return uc, repo, hydra, now
}

func addSession(t *testing.T, repo *data.MemoryUserRepository, now time.Time, id, source, hydraSID, device string) {
	t.Helper()
	err := repo.CreateSession(context.Background(), &biz.Session{
		ID: id, UserID: testTeacherID, OrganizationID: "00000000-0000-0000-0000-000000000001",
		Tenant: "demo", Device: device, IP: "10.0.0.1", UserAgent: "UA",
		Source: source, HydraSessionID: hydraSID,
		CreatedAt: now, LastSeenAt: now, ExpiresAt: now.Add(24 * time.Hour),
	})
	if err != nil {
		t.Fatalf("CreateSession(%s): %v", id, err)
	}
}

func tokenIntrospection(sessionID string) biz.Introspection {
	return biz.Introspection{
		Active: true,
		Sub:    testTeacherID,
		Scope:  "openid offline_access",
		Exp:    time.Now().Add(15 * time.Minute).Unix(),
		Ext: map[string]any{
			"tenant":  "demo",
			"org_id":  "00000000-0000-0000-0000-000000000001",
			"email":   "teacher@demo.sch.id",
			"role":    "teacher",
			"roles":   "teacher",
			"sid":     sessionID,
			"user_id": testTeacherID,
		},
	}
}

func TestSessionListSeparatesLegacyAndHydraSources(t *testing.T) {
	uc, repo, hydra, now := newSessionLifecycleFixture(t)
	addSession(t, repo, now, sessionLegacy, biz.SessionSourceLegacy, hydraSIDLegacy, "legacy-phone")
	addSession(t, repo, now.Add(time.Minute), sessionHydraA, biz.SessionSourceHydra, hydraSIDA, "hydra-laptop")
	hydra.introspection = tokenIntrospection(sessionHydraA)

	items, err := uc.ListSessions(context.Background(), "token-current")
	if err != nil {
		t.Fatalf("ListSessions: %v", err)
	}
	if len(items) != 2 {
		t.Fatalf("sessions = %d, want 2", len(items))
	}
	byID := map[string]biz.Session{}
	for _, item := range items {
		byID[item.ID] = item
	}
	if byID[sessionLegacy].Source != biz.SessionSourceLegacy || byID[sessionLegacy].HydraSessionID != "" {
		t.Fatalf("legacy session = %+v", byID[sessionLegacy])
	}
	if byID[sessionHydraA].Source != biz.SessionSourceHydra || byID[sessionHydraA].HydraSessionID != hydraSIDA {
		t.Fatalf("hydra session = %+v", byID[sessionHydraA])
	}
	if !byID[sessionHydraA].Current || byID[sessionLegacy].Current {
		t.Fatalf("current marker mismatch: %+v", items)
	}
}

func TestRevokeLegacySessionLocalOnlyAndInvalidatesCache(t *testing.T) {
	uc, repo, hydra, now := newSessionLifecycleFixture(t)
	addSession(t, repo, now, sessionLegacy, biz.SessionSourceLegacy, "", "legacy-phone")
	hydra.introspection = tokenIntrospection(sessionLegacy)

	if claims, err := uc.Introspect(context.Background(), "tok-legacy"); err != nil || !claims.Active {
		t.Fatalf("warm introspect: %+v %v", claims, err)
	}
	if hydra.introspectCalls != 1 {
		t.Fatalf("introspect calls = %d, want 1", hydra.introspectCalls)
	}
	// Revoke using a different current session token so the legacy session is the target.
	hydra.introspection = tokenIntrospection(sessionHydraA)
	addSession(t, repo, now, sessionHydraA, biz.SessionSourceHydra, hydraSIDA, "hydra-laptop")
	revoked, err := uc.RevokeSession(context.Background(), "tok-current", sessionLegacy)
	if err != nil || !revoked {
		t.Fatalf("RevokeSession legacy = %v %v", revoked, err)
	}
	if len(hydra.deletedSIDs) != 0 || len(hydra.deletedSubjects) != 0 {
		t.Fatalf("legacy revoke must not call Hydra: sids=%v subjects=%v", hydra.deletedSIDs, hydra.deletedSubjects)
	}
	hydra.introspection = tokenIntrospection(sessionLegacy)
	before := hydra.introspectCalls
	claims, err := uc.Introspect(context.Background(), "tok-legacy")
	if err != nil || claims.Active {
		t.Fatalf("legacy token after revoke = %+v err=%v, want inactive", claims, err)
	}
	if hydra.introspectCalls == before {
		t.Fatalf("cache entry for revoked session was not invalidated")
	}
}

func TestRevokeHydraSessionDeletesHydraSIDAndInvalidatesCache(t *testing.T) {
	uc, repo, hydra, now := newSessionLifecycleFixture(t)
	addSession(t, repo, now, sessionHydraA, biz.SessionSourceHydra, hydraSIDA, "hydra-laptop")
	addSession(t, repo, now, sessionHydraB, biz.SessionSourceHydra, hydraSIDB, "hydra-phone")
	hydra.introspection = tokenIntrospection(sessionHydraB)
	if claims, err := uc.Introspect(context.Background(), "tok-b"); err != nil || !claims.Active {
		t.Fatalf("warm introspect: %+v %v", claims, err)
	}
	hydra.introspection = tokenIntrospection(sessionHydraA)
	revoked, err := uc.RevokeSession(context.Background(), "tok-a", sessionHydraB)
	if err != nil || !revoked {
		t.Fatalf("RevokeSession hydra = %v %v", revoked, err)
	}
	if len(hydra.deletedSIDs) != 1 || hydra.deletedSIDs[0] != hydraSIDB {
		t.Fatalf("hydra deleted sids = %v, want [%s]", hydra.deletedSIDs, hydraSIDB)
	}
	hydra.introspection = tokenIntrospection(sessionHydraB)
	before := hydra.introspectCalls
	if claims, err := uc.Introspect(context.Background(), "tok-b"); err != nil || claims.Active {
		t.Fatalf("hydra token after revoke = %+v err=%v, want inactive", claims, err)
	}
	if hydra.introspectCalls == before {
		t.Fatalf("cache entry for revoked Hydra session was not invalidated")
	}
	// Current session remains active.
	hydra.introspection = tokenIntrospection(sessionHydraA)
	if claims, err := uc.Introspect(context.Background(), "tok-a"); err != nil || !claims.Active {
		t.Fatalf("current session should remain active: %+v %v", claims, err)
	}
}

func TestRevokeAllSessionsKeepsCurrentHydraAndRevokesOthersBySID(t *testing.T) {
	uc, repo, hydra, now := newSessionLifecycleFixture(t)
	addSession(t, repo, now, sessionHydraA, biz.SessionSourceHydra, hydraSIDA, "hydra-laptop")
	addSession(t, repo, now, sessionHydraB, biz.SessionSourceHydra, hydraSIDB, "hydra-phone")
	addSession(t, repo, now, sessionLegacy, biz.SessionSourceLegacy, "", "legacy-tablet")
	hydra.introspection = tokenIntrospection(sessionHydraA)

	count, err := uc.RevokeAllSessions(context.Background(), "tok-a", true)
	if err != nil || count != 2 {
		t.Fatalf("RevokeAll keep current = %d %v, want 2", count, err)
	}
	if len(hydra.deletedSubjects) != 0 {
		t.Fatalf("keep-current must not revoke all Hydra sessions by subject: %v", hydra.deletedSubjects)
	}
	if len(hydra.deletedSIDs) != 1 || hydra.deletedSIDs[0] != hydraSIDB {
		t.Fatalf("hydra deleted sids = %v, want [%s] (current %s kept)", hydra.deletedSIDs, hydraSIDB, hydraSIDA)
	}
	for _, id := range []string{sessionHydraB, sessionLegacy} {
		s, err := repo.GetSession(context.Background(), id)
		if err != nil || s == nil || s.RevokedAt == nil {
			t.Fatalf("session %s should be revoked: %+v %v", id, s, err)
		}
	}
	s, err := repo.GetSession(context.Background(), sessionHydraA)
	if err != nil || s == nil || s.RevokedAt != nil {
		t.Fatalf("current session should be active: %+v %v", s, err)
	}
}

func TestRevokeAllSessionsWithoutKeepRevokesHydraSubject(t *testing.T) {
	uc, repo, hydra, now := newSessionLifecycleFixture(t)
	addSession(t, repo, now, sessionHydraA, biz.SessionSourceHydra, hydraSIDA, "hydra-laptop")
	addSession(t, repo, now, sessionHydraB, biz.SessionSourceHydra, hydraSIDB, "hydra-phone")
	hydra.introspection = tokenIntrospection(sessionHydraA)

	count, err := uc.RevokeAllSessions(context.Background(), "tok-a", false)
	if err != nil || count != 2 {
		t.Fatalf("RevokeAll = %d %v, want 2", count, err)
	}
	if len(hydra.deletedSubjects) != 1 || hydra.deletedSubjects[0] != testTeacherID {
		t.Fatalf("hydra deleted subjects = %v, want [%s]", hydra.deletedSubjects, testTeacherID)
	}
	if claims, err := uc.Introspect(context.Background(), "tok-a"); err != nil || claims.Active {
		t.Fatalf("token after revoke-all = %+v err=%v, want inactive", claims, err)
	}
}

func TestChangePasswordRevokesOtherLegacyAndHydraSessions(t *testing.T) {
	uc, repo, hydra, now := newSessionLifecycleFixture(t)
	addSession(t, repo, now, sessionHydraA, biz.SessionSourceHydra, hydraSIDA, "hydra-laptop")
	addSession(t, repo, now, sessionHydraB, biz.SessionSourceHydra, hydraSIDB, "hydra-phone")
	addSession(t, repo, now, sessionLegacy, biz.SessionSourceLegacy, "", "legacy-tablet")
	hydra.introspection = tokenIntrospection(sessionHydraA)

	err := uc.ChangePassword(context.Background(), "tok-a", biz.ChangePasswordInput{
		OldPassword: "demo-password", NewPassword: "new-password-123",
	})
	if err != nil {
		t.Fatalf("ChangePassword: %v", err)
	}
	if len(hydra.deletedSIDs) != 1 || hydra.deletedSIDs[0] != hydraSIDB {
		t.Fatalf("hydra deleted sids = %v, want [%s]", hydra.deletedSIDs, hydraSIDB)
	}
	current, _ := repo.GetSession(context.Background(), sessionHydraA)
	if current == nil || current.RevokedAt != nil {
		t.Fatalf("current session should stay active: %+v", current)
	}
	for _, id := range []string{sessionHydraB, sessionLegacy} {
		s, _ := repo.GetSession(context.Background(), id)
		if s == nil || s.RevokedAt == nil {
			t.Fatalf("other session %s should be revoked: %+v", id, s)
		}
	}
	if claims, err := uc.Introspect(context.Background(), "tok-a"); err != nil || !claims.Active {
		t.Fatalf("current token after change-password = %+v err=%v", claims, err)
	}
}

func TestIntrospectionCacheBoundedByMaxEntries(t *testing.T) {
	uc, repo, hydra, now := newSessionLifecycleFixture(t, biz.WithPolicy(biz.SecurityPolicy{
		IntrospectionTTL:      time.Minute,
		IntrospectionCacheMax: 2,
	}))
	addSession(t, repo, now, sessionHydraA, biz.SessionSourceHydra, hydraSIDA, "hydra-laptop")
	hydra.introspection = tokenIntrospection(sessionHydraA)
	ctx := context.Background()

	for _, tok := range []string{"tok-a", "tok-b", "tok-c"} {
		if claims, err := uc.Introspect(ctx, tok); err != nil || !claims.Active {
			t.Fatalf("Introspect(%s): %+v %v", tok, claims, err)
		}
	}
	if hydra.introspectCalls != 3 {
		t.Fatalf("introspect calls = %d, want 3", hydra.introspectCalls)
	}
	// tok-c remains cached, tok-a was evicted when tok-c was inserted.
	before := hydra.introspectCalls
	if _, err := uc.Introspect(ctx, "tok-c"); err != nil {
		t.Fatalf("Introspect cached tok-c: %v", err)
	}
	if hydra.introspectCalls != before {
		t.Fatalf("tok-c should still be cached; calls %d -> %d", before, hydra.introspectCalls)
	}
	if _, err := uc.Introspect(ctx, "tok-a"); err != nil {
		t.Fatalf("Introspect evicted tok-a: %v", err)
	}
	if hydra.introspectCalls != before+1 {
		t.Fatalf("tok-a should have been evicted; calls %d -> %d", before, hydra.introspectCalls)
	}
}

func TestLogoutReturnsRPInitiatedURLAndClearsSessions(t *testing.T) {
	uc, repo, hydra, now := newSessionLifecycleFixture(t)
	addSession(t, repo, now, sessionHydraA, biz.SessionSourceHydra, hydraSIDA, "hydra-laptop")
	hydra.introspection = tokenIntrospection(sessionHydraA)
	ctx := context.Background()

	out, err := uc.Logout(ctx, biz.LogoutInput{
		AccessToken: "access-1", RefreshToken: "refresh-1", Subject: testTeacherID,
		IDTokenHint: "id-token-1", PostLogoutRedirectURI: "http://localhost:4321/auth/login",
	})
	if err != nil {
		t.Fatalf("Logout: %v", err)
	}
	if !strings.HasPrefix(out.LogoutURL, "http://localhost:4444/oauth2/sessions/logout?") ||
		!strings.Contains(out.LogoutURL, "id_token_hint=id-token-1") ||
		!strings.Contains(out.LogoutURL, "post_logout_redirect_uri=") {
		t.Fatalf("unexpected RP-initiated logout URL: %q", out.LogoutURL)
	}
	s, _ := repo.GetSession(ctx, sessionHydraA)
	if s == nil || s.RevokedAt == nil {
		t.Fatalf("logout should revoke tracked sessions: %+v", s)
	}
	if claims, err := uc.Introspect(ctx, "tok-hydra"); err != nil || claims.Active {
		t.Fatalf("token after logout should be inactive: %+v %v", claims, err)
	}
}

func TestRevokeSessionMissingReturnsNotFound(t *testing.T) {
	uc, repo, hydra, now := newSessionLifecycleFixture(t)
	addSession(t, repo, now, sessionHydraA, biz.SessionSourceHydra, hydraSIDA, "hydra-laptop")
	hydra.introspection = tokenIntrospection(sessionHydraA)
	_, err := uc.RevokeSession(context.Background(), "tok-a", sessionHydraB)
	var appErr *apperr.Error
	if !errors.As(err, &appErr) || appErr.Code != "NOT_FOUND" {
		t.Fatalf("missing session error = %v, want NOT_FOUND", err)
	}
}
