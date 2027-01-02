package service_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/edulink/auth/internal/conf"
	"github.com/edulink/auth/internal/feature/auth/biz"
	"github.com/edulink/auth/internal/feature/auth/data"
)

func doJSON(t *testing.T, method, endpoint, token string, headers map[string]string, body any) (int, map[string]any) {
	t.Helper()
	var reader io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			t.Fatalf("marshal: %v", err)
		}
		reader = bytes.NewReader(raw)
	}
	req, err := http.NewRequest(method, endpoint, reader)
	if err != nil {
		t.Fatalf("new request: %v", err)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("%s %s: %v", method, endpoint, err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	out := map[string]any{}
	if len(raw) > 0 {
		_ = json.Unmarshal(raw, &out)
	}
	return resp.StatusCode, out
}

func loginFeature(t *testing.T, baseURL, identifier, password, device, ip string) map[string]any {
	t.Helper()
	headers := map[string]string{}
	if ip != "" {
		headers["X-Forwarded-For"] = ip
	}
	status, body := doJSON(t, http.MethodPost, baseURL+"/api/v1/auth/login", "", headers, map[string]any{
		"tenant": "demo", "identifier": identifier, "password": password, "device": device,
	})
	if status != http.StatusOK {
		t.Fatalf("login %s = %d %v", identifier, status, body)
	}
	return body
}

func introspectFeature(t *testing.T, baseURL, token string) map[string]any {
	t.Helper()
	status, body := doJSON(t, http.MethodPost, baseURL+"/api/v1/auth/introspect", "", nil, map[string]any{"token": token})
	if status != http.StatusOK {
		t.Fatalf("introspect = %d %v", status, body)
	}
	return body
}

func asStrings(raw any) []string {
	items, _ := raw.([]any)
	out := make([]string, 0, len(items))
	for _, item := range items {
		out = append(out, fmt.Sprint(item))
	}
	return out
}

func containsValue(items []string, want string) bool {
	for _, item := range items {
		if item == want {
			return true
		}
	}
	return false
}

func TestFeatureIntrospectContractNormalizesCompleteClaims(t *testing.T) {
	users := data.DemoUsers()
	for i := range users {
		if users[i].Email == "teacher@demo.sch.id" {
			users[i].Schools = []string{"school-1", "school-2"}
			users[i].Classes = []string{"class-1"}
		}
	}
	stack := startFeatureStackWithUsers(t, users, nil)
	login := loginFeature(t, stack.baseURL, "teacher@demo.sch.id", "demo-password", "laptop", "10.1.1.1")
	token := fmt.Sprint(login["access_token"])
	claims := introspectFeature(t, stack.baseURL, token)
	if claims["active"] != true {
		t.Fatalf("active = %v: %v", claims["active"], claims)
	}
	if claims["sub"] != login["subject"] || claims["user_id"] != login["subject"] {
		t.Fatalf("subject mismatch: %v", claims)
	}
	if claims["org"] != login["organization_id"] || claims["org_id"] != login["organization_id"] || claims["organization_id"] != login["organization_id"] {
		t.Fatalf("org aliases missing: %v", claims)
	}
	if claims["tenant"] != "demo" || claims["email"] != "teacher@demo.sch.id" || claims["name"] != "Demo teacher" {
		t.Fatalf("identity claims: %v", claims)
	}
	if claims["role"] != "teacher" || !containsValue(asStrings(claims["roles"]), "teacher") {
		t.Fatalf("roles claims: %v", claims)
	}
	if got := asStrings(claims["schools"]); len(got) != 2 || !containsValue(got, "school-1") || !containsValue(got, "school-2") {
		t.Fatalf("schools = %v", claims["schools"])
	}
	if got := asStrings(claims["accessible_schools"]); len(got) != 2 || !containsValue(got, "school-1") {
		t.Fatalf("accessible_schools = %v", claims["accessible_schools"])
	}
	if got := asStrings(claims["classes"]); len(got) != 1 || got[0] != "class-1" {
		t.Fatalf("classes = %v", claims["classes"])
	}
	if claims["sid"] == "" || claims["exp"] == nil {
		t.Fatalf("sid/exp missing: %v", claims)
	}

	// Form-encoded introspection (Hydra client style) works too.
	status, formResp := doFormIntrospect(t, stack.baseURL, token)
	if status != http.StatusOK || formResp["active"] != true {
		t.Fatalf("form introspect = %d %v", status, formResp)
	}
	// Inactive/garbage token returns active=false, not an error.
	inactive := introspectFeature(t, stack.baseURL, "not-a-valid-token")
	if inactive["active"] != false {
		t.Fatalf("garbage token active = %v", inactive["active"])
	}
}

func doFormIntrospect(t *testing.T, baseURL, token string) (int, map[string]any) {
	t.Helper()
	resp, err := http.Post(baseURL+"/api/v1/auth/introspect", "application/x-www-form-urlencoded",
		strings.NewReader("token="+token))
	if err != nil {
		t.Fatalf("form introspect: %v", err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	out := map[string]any{}
	_ = json.Unmarshal(raw, &out)
	return resp.StatusCode, out
}

func TestFeatureMeReturnsProfilePermissionsAndSchools(t *testing.T) {
	users := data.DemoUsers()
	for i := range users {
		if users[i].Email == "owner@demo.sch.id" {
			users[i].Schools = []string{"school-1"}
		}
	}
	stack := startFeatureStackWithUsers(t, users, nil)
	login := loginFeature(t, stack.baseURL, "owner@demo.sch.id", "demo-password", "", "10.1.1.2")
	token := fmt.Sprint(login["access_token"])
	status, me := doJSON(t, http.MethodGet, stack.baseURL+"/api/v1/auth/me", token, nil, nil)
	if status != http.StatusOK {
		t.Fatalf("me = %d %v", status, me)
	}
	if me["user_id"] != login["subject"] || me["organization_id"] != login["organization_id"] {
		t.Fatalf("me identity: %v", me)
	}
	if me["full_name"] != "Demo owner" || me["email"] != "owner@demo.sch.id" || me["tenant"] != "demo" {
		t.Fatalf("me profile: %v", me)
	}
	if !containsValue(asStrings(me["roles"]), "owner") || me["role"] != "owner" {
		t.Fatalf("me roles: %v", me)
	}
	if !containsValue(asStrings(me["permissions"]), "org.read") || !containsValue(asStrings(me["permissions"]), "user.create") {
		t.Fatalf("me permissions: %v", me)
	}
	if got := asStrings(me["accessible_schools"]); len(got) != 1 || got[0] != "school-1" {
		t.Fatalf("me accessible_schools: %v", me)
	}
	if got := asStrings(me["accessible_school_ids"]); len(got) != 1 || got[0] != "school-1" {
		t.Fatalf("me accessible_school_ids: %v", me)
	}
	if status, _ := doJSON(t, http.MethodGet, stack.baseURL+"/api/v1/auth/me", "", nil, nil); status != http.StatusUnauthorized {
		t.Fatalf("me without token = %d", status)
	}
}

func TestFeatureChangePasswordRevokesOtherSessions(t *testing.T) {
	stack := startFeatureStack(t)
	first := loginFeature(t, stack.baseURL, "teacher@demo.sch.id", "demo-password", "laptop", "10.1.1.3")
	second := loginFeature(t, stack.baseURL, "teacher@demo.sch.id", "demo-password", "phone", "10.1.1.4")
	token1 := fmt.Sprint(first["access_token"])
	token2 := fmt.Sprint(second["access_token"])
	session1 := fmt.Sprint(first["session_id"])
	session2 := fmt.Sprint(second["session_id"])
	if session1 == "" || session2 == "" || session1 == session2 {
		t.Fatalf("expected distinct sessions: %v / %v", first, second)
	}

	status, body := doJSON(t, http.MethodPost, stack.baseURL+"/api/v1/auth/change-password", token1, nil, map[string]any{
		"old_password": "demo-password", "new_password": "new-password-123",
	})
	if status != http.StatusOK {
		t.Fatalf("change-password = %d %v", status, body)
	}
	if introspectFeature(t, stack.baseURL, token2)["active"] != false {
		t.Fatalf("other session token should be inactive after password change")
	}
	if introspectFeature(t, stack.baseURL, token1)["active"] != true {
		t.Fatalf("current session token should remain active after password change")
	}
	status, sessionsResp := doJSON(t, http.MethodGet, stack.baseURL+"/api/v1/auth/sessions", token1, nil, nil)
	if status != http.StatusOK {
		t.Fatalf("sessions = %d %v", status, sessionsResp)
	}
	list, _ := sessionsResp["sessions"].([]any)
	foundCurrent := false
	for _, item := range list {
		row, _ := item.(map[string]any)
		if row["id"] == session1 && row["current"] == true {
			foundCurrent = true
		}
		if row["id"] == session2 {
			t.Fatalf("revoked session still listed: %v", row)
		}
	}
	if !foundCurrent {
		t.Fatalf("current session missing: %v", sessionsResp)
	}
	// Old password rejected, new password accepted.
	status, wrong := doJSON(t, http.MethodPost, stack.baseURL+"/api/v1/auth/login", "", nil, map[string]any{
		"tenant": "demo", "identifier": "teacher@demo.sch.id", "password": "demo-password",
	})
	if status != http.StatusUnauthorized || wrong["reason"] != "BAD_CREDENTIALS" {
		t.Fatalf("old password login = %d %v", status, wrong)
	}
	loginFeature(t, stack.baseURL, "teacher@demo.sch.id", "new-password-123", "tablet", "10.1.1.5")
}

func TestFeatureSessionRevokeAndRevokeAll(t *testing.T) {
	stack := startFeatureStack(t)
	first := loginFeature(t, stack.baseURL, "admin@demo.sch.id", "demo-password", "laptop", "10.2.0.1")
	second := loginFeature(t, stack.baseURL, "admin@demo.sch.id", "demo-password", "phone", "10.2.0.2")
	token1 := fmt.Sprint(first["access_token"])
	token2 := fmt.Sprint(second["access_token"])
	session2 := fmt.Sprint(second["session_id"])

	status, body := doJSON(t, http.MethodPost, stack.baseURL+"/api/v1/auth/sessions/"+session2+"/revoke", token1, nil, nil)
	if status != http.StatusOK || body["revoked"] != true {
		t.Fatalf("revoke session = %d %v", status, body)
	}
	if introspectFeature(t, stack.baseURL, token2)["active"] != false {
		t.Fatalf("revoked session token should be inactive")
	}
	if introspectFeature(t, stack.baseURL, token1)["active"] != true {
		t.Fatalf("other session should stay active")
	}

	third := loginFeature(t, stack.baseURL, "admin@demo.sch.id", "demo-password", "tablet", "10.2.0.3")
	token3 := fmt.Sprint(third["access_token"])
	status, body = doJSON(t, http.MethodPost, stack.baseURL+"/api/v1/auth/sessions/revoke-all", token1, nil, map[string]any{
		"keep_current": true,
	})
	if status != http.StatusOK {
		t.Fatalf("revoke-all keep current = %d %v", status, body)
	}
	if introspectFeature(t, stack.baseURL, token1)["active"] != true {
		t.Fatalf("kept current session should stay active")
	}
	if introspectFeature(t, stack.baseURL, token3)["active"] != false {
		t.Fatalf("other session should be revoked by revoke-all")
	}
	status, body = doJSON(t, http.MethodPost, stack.baseURL+"/api/v1/auth/sessions/revoke-all", token1, nil, map[string]any{})
	if status != http.StatusOK {
		t.Fatalf("revoke-all = %d %v", status, body)
	}
	if introspectFeature(t, stack.baseURL, token1)["active"] != false {
		t.Fatalf("all sessions including current should be inactive")
	}
	if status, _ := doJSON(t, http.MethodGet, stack.baseURL+"/api/v1/auth/sessions", token1, nil, nil); status != http.StatusUnauthorized {
		t.Fatalf("sessions after revoke-all = %d", status)
	}
}

func TestFeatureSessionLifecycleHydraSourceRevokeCacheAndLogoutSSO(t *testing.T) {
	stack := startFeatureStack(t)
	first := loginFeature(t, stack.baseURL, "teacher@demo.sch.id", "demo-password", "laptop", "10.9.0.1")
	second := loginFeature(t, stack.baseURL, "teacher@demo.sch.id", "demo-password", "phone", "10.9.0.2")
	token1 := fmt.Sprint(first["access_token"])
	refresh1 := fmt.Sprint(first["refresh_token"])
	idToken1 := fmt.Sprint(first["id_token"])
	token2 := fmt.Sprint(second["access_token"])
	session1 := fmt.Sprint(first["session_id"])
	session2 := fmt.Sprint(second["session_id"])

	status, sessionsResp := doJSON(t, http.MethodGet, stack.baseURL+"/api/v1/auth/sessions", token1, nil, nil)
	if status != http.StatusOK {
		t.Fatalf("sessions = %d %v", status, sessionsResp)
	}
	list, _ := sessionsResp["sessions"].([]any)
	var hydraSID2 string
	seen := 0
	for _, raw := range list {
		row, _ := raw.(map[string]any)
		id := fmt.Sprint(row["id"])
		if id != session1 && id != session2 {
			continue
		}
		seen++
		if row["source"] != "hydra" {
			t.Fatalf("session %s source = %v, want hydra", id, row["source"])
		}
		sid := fmt.Sprint(row["hydra_session_id"])
		if sid == "" || sid == "<nil>" {
			t.Fatalf("session %s missing hydra_session_id: %v", id, row)
		}
		if id == session1 && row["current"] != true {
			t.Fatalf("session1 should be current: %v", row)
		}
		if id == session2 {
			hydraSID2 = sid
		}
	}
	if seen != 2 || hydraSID2 == "" {
		t.Fatalf("expected both Hydra sessions with mapping, got %v", sessionsResp)
	}

	// Warm the introspection cache for session2, then revoke it: cache must be
	// invalidated and Hydra must receive DELETE ?sid=<mapped id>.
	if active := introspectFeature(t, stack.baseURL, token2)["active"]; active != true {
		t.Fatalf("session2 token should start active")
	}
	status, rev := doJSON(t, http.MethodPost, stack.baseURL+"/api/v1/auth/sessions/"+session2+"/revoke", token1, nil, nil)
	if status != http.StatusOK || rev["revoked"] != true {
		t.Fatalf("revoke hydra session = %d %v", status, rev)
	}
	if !stack.hydra.deletedSID(hydraSID2) {
		t.Fatalf("Hydra delete by sid %q not called; sids=%v", hydraSID2, stack.hydra.deletedSIDs)
	}
	if active := introspectFeature(t, stack.baseURL, token2)["active"]; active == true {
		t.Fatalf("session2 token must be inactive immediately after revoke (cache invalidated)")
	}
	if active := introspectFeature(t, stack.baseURL, token1)["active"]; active != true {
		t.Fatalf("session1 token should remain active")
	}

	// Logout SSO returns the RP-initiated logout URL for Hydra.
	status, logout := doJSON(t, http.MethodPost, stack.baseURL+"/api/v1/auth/logout", "", nil, map[string]any{
		"access_token": token1, "refresh_token": refresh1,
		"id_token_hint": idToken1, "post_logout_redirect_uri": "http://localhost:4321/auth/login",
	})
	if status != http.StatusOK || logout["status"] != "ok" {
		t.Fatalf("logout SSO = %d %v", status, logout)
	}
	logoutURL := fmt.Sprint(logout["logout_url"])
	if !strings.Contains(logoutURL, "/oauth2/sessions/logout?") ||
		!strings.Contains(logoutURL, "id_token_hint=") ||
		!strings.Contains(logoutURL, "post_logout_redirect_uri=") {
		t.Fatalf("logout_url is not RP-initiated: %q", logoutURL)
	}
	if active := introspectFeature(t, stack.baseURL, token1)["active"]; active == true {
		t.Fatalf("token1 must be inactive after logout")
	}
}

func TestFeatureLegacySessionRevoke(t *testing.T) {
	stack := startFeatureStack(t)
	current := loginFeature(t, stack.baseURL, "teacher@demo.sch.id", "demo-password", "laptop", "10.9.1.1")
	token := fmt.Sprint(current["access_token"])
	now := time.Now().UTC()
	legacyID := "44444444-4444-4444-8444-444444444444"
	if err := stack.repo.CreateSession(context.Background(), &biz.Session{
		ID: legacyID, UserID: "00000000-0000-0000-0000-000000000109",
		OrganizationID: "00000000-0000-0000-0000-000000000001", Tenant: "demo",
		Device: "legacy-device", IP: "10.9.1.9", Source: biz.SessionSourceLegacy,
		CreatedAt: now, LastSeenAt: now, ExpiresAt: now.Add(24 * time.Hour),
	}); err != nil {
		t.Fatalf("create legacy session: %v", err)
	}
	stack.hydra.registerAccessToken("legacy-access", "00000000-0000-0000-0000-000000000109", map[string]string{
		"tenant": "demo", "org_id": "00000000-0000-0000-0000-000000000001",
		"email": "teacher@demo.sch.id", "role": "teacher", "roles": "teacher",
		"user_id": "00000000-0000-0000-0000-000000000109", "sid": legacyID,
	})
	if active := introspectFeature(t, stack.baseURL, "legacy-access")["active"]; active != true {
		t.Fatalf("legacy token should be active before revoke")
	}
	status, body := doJSON(t, http.MethodPost, stack.baseURL+"/api/v1/auth/sessions/"+legacyID+"/revoke", token, nil, nil)
	if status != http.StatusOK || body["revoked"] != true {
		t.Fatalf("revoke legacy session = %d %v", status, body)
	}
	if active := introspectFeature(t, stack.baseURL, "legacy-access")["active"]; active == true {
		t.Fatalf("legacy token must be inactive after revoke")
	}
	if len(stack.hydra.deletedSIDs) != 0 {
		t.Fatalf("legacy revoke must not delete Hydra sid: %v", stack.hydra.deletedSIDs)
	}
}

func TestFeatureInvitationLifecycleAndAccept(t *testing.T) {
	stack := startFeatureStack(t)
	owner := loginFeature(t, stack.baseURL, "owner@demo.sch.id", "demo-password", "", "10.3.0.1")
	token := fmt.Sprint(owner["access_token"])

	status, inv := doJSON(t, http.MethodPost, stack.baseURL+"/api/v1/auth/invitations", token, nil, map[string]any{
		"full_name": "Guru Baru", "email": "new.teacher@demo.sch.id",
		"role": "teacher", "school_id": "school-1",
	})
	if status != http.StatusOK {
		t.Fatalf("create invitation = %d %v", status, inv)
	}
	invID := fmt.Sprint(inv["id"])
	rawToken := fmt.Sprint(inv["token"])
	if invID == "" || rawToken == "" || inv["status"] != "pending" {
		t.Fatalf("unexpected invitation response: %v", inv)
	}
	if stack.plunk.count() != 1 {
		t.Fatalf("expected invitation email, plunk count=%d", stack.plunk.count())
	}
	plunkReq := stack.plunk.last(t)
	if plunkReq.Data["invitation_url"] == nil || plunkReq.Data["role"]["value"] != "teacher" {
		t.Fatalf("invitation email data: %+v", plunkReq.Data)
	}

	status, listed := doJSON(t, http.MethodGet, stack.baseURL+"/api/v1/auth/invitations", token, nil, nil)
	if status != http.StatusOK {
		t.Fatalf("list invitations = %d %v", status, listed)
	}
	items, _ := listed["invitations"].([]any)
	if len(items) != 1 {
		t.Fatalf("invitations = %v", listed)
	}
	// Resend rotates the token.
	status, resent := doJSON(t, http.MethodPost, stack.baseURL+"/api/v1/auth/invitations/"+invID+"/resend", token, nil, nil)
	if status != http.StatusOK || resent["token"] == rawToken || resent["token"] == "" {
		t.Fatalf("resend = %d %v", status, resent)
	}
	rawToken = fmt.Sprint(resent["token"])
	// Cancel + resend of a cancelled invitation is rejected.
	status, _ = doJSON(t, http.MethodPost, stack.baseURL+"/api/v1/auth/invitations/"+invID+"/cancel", token, nil, nil)
	if status != http.StatusOK {
		t.Fatalf("cancel = %d", status)
	}
	if status, _ := doJSON(t, http.MethodPost, stack.baseURL+"/api/v1/auth/invitations/"+invID+"/resend", token, nil, nil); status != http.StatusConflict {
		t.Fatalf("resend cancelled = %d", status)
	}

	// Create a fresh invitation and accept it.
	status, inv2 := doJSON(t, http.MethodPost, stack.baseURL+"/api/v1/auth/invitations", token, nil, map[string]any{
		"full_name": "Guru Dua", "email": "teacher2@demo.sch.id", "role": "teacher", "school_id": "school-1",
	})
	if status != http.StatusOK {
		t.Fatalf("create second invitation = %d %v", status, inv2)
	}
	acceptToken := fmt.Sprint(inv2["token"])
	status, accepted := doJSON(t, http.MethodPost, stack.baseURL+"/api/v1/auth/invitations/accept", "", nil, map[string]any{
		"token": acceptToken, "password": "invited-password-1",
	})
	if status != http.StatusOK || accepted["status"] != "ok" || accepted["role"] != "teacher" || accepted["email"] != "teacher2@demo.sch.id" {
		t.Fatalf("accept invitation = %d %v", status, accepted)
	}
	// Reuse rejected.
	if status, _ := doJSON(t, http.MethodPost, stack.baseURL+"/api/v1/auth/invitations/accept", "", nil, map[string]any{
		"token": acceptToken, "password": "invited-password-1",
	}); status != http.StatusConflict {
		t.Fatalf("reuse invitation = %d", status)
	}
	login := loginFeature(t, stack.baseURL, "teacher2@demo.sch.id", "invited-password-1", "", "10.3.0.2")
	if login["role"] != "teacher" {
		t.Fatalf("invited login = %v", login)
	}
	// Non-admin cannot create invitations.
	teacherLogin := loginFeature(t, stack.baseURL, "teacher@demo.sch.id", "demo-password", "", "10.3.0.3")
	teacherToken := fmt.Sprint(teacherLogin["access_token"])
	if status, body := doJSON(t, http.MethodPost, stack.baseURL+"/api/v1/auth/invitations", teacherToken, nil, map[string]any{
		"full_name": "No", "email": "no@demo.sch.id", "role": "teacher", "school_id": "school-1",
	}); status != http.StatusForbidden || body["reason"] != "PERMISSION_DENIED" {
		t.Fatalf("teacher invite = %d %v", status, body)
	}
}

func TestFeatureActivationCodeFlow(t *testing.T) {
	stack := startFeatureStack(t)
	owner := loginFeature(t, stack.baseURL, "owner@demo.sch.id", "demo-password", "", "10.4.0.1")
	token := fmt.Sprint(owner["access_token"])
	status, code := doJSON(t, http.MethodPost, stack.baseURL+"/api/v1/auth/activation/issue", token, nil, map[string]any{
		"role": "student", "school_id": "school-1", "target_nis": "20260001",
		"full_name": "Siswa Baru", "email": "student.new@demo.sch.id",
	})
	if status != http.StatusOK {
		t.Fatalf("issue activation = %d %v", status, code)
	}
	codeValue := fmt.Sprint(code["code"])
	if !strings.HasPrefix(codeValue, "EDU") {
		t.Fatalf("unexpected code: %v", code)
	}
	status, accepted := doJSON(t, http.MethodPost, stack.baseURL+"/api/v1/auth/activate", "", nil, map[string]any{
		"code": codeValue, "password": "student-password-1",
	})
	if status != http.StatusOK || accepted["status"] != "ok" || accepted["role"] != "student" {
		t.Fatalf("accept activation = %d %v", status, accepted)
	}
	if status, _ := doJSON(t, http.MethodPost, stack.baseURL+"/api/v1/auth/activation/accept", "", nil, map[string]any{
		"code": codeValue, "password": "student-password-1",
	}); status != http.StatusConflict {
		t.Fatalf("reuse activation = %d", status)
	}
	if status, body := doJSON(t, http.MethodPost, stack.baseURL+"/api/v1/auth/activation/accept", "", nil, map[string]any{
		"code": "EDUNOPE", "password": "student-password-1",
	}); status != http.StatusBadRequest || body["reason"] != "ACTIVATION_INVALID" {
		t.Fatalf("invalid activation = %d %v", status, body)
	}
	login := loginFeature(t, stack.baseURL, "student.new@demo.sch.id", "student-password-1", "", "10.4.0.2")
	if login["role"] != "student" {
		t.Fatalf("activated login = %v", login)
	}
}

func TestFeatureAdminUserOpsAndImport(t *testing.T) {
	stack := startFeatureStack(t)
	owner := loginFeature(t, stack.baseURL, "owner@demo.sch.id", "demo-password", "", "10.5.0.1")
	token := fmt.Sprint(owner["access_token"])

	status, imported := doJSON(t, http.MethodPost, stack.baseURL+"/api/v1/auth/users/import", token, nil, map[string]any{
		"users": []map[string]any{
			{"email": "import1@demo.sch.id", "full_name": "Import One", "role": "teacher"},
			{"email": "import2@demo.sch.id", "full_name": "Import Two", "roles": []string{"staff"}},
			{"email": "bad", "full_name": "Bad", "role": "teacher"},
		},
	})
	if status != http.StatusOK || imported["created"] != float64(2) || imported["failed"] != float64(1) {
		t.Fatalf("import = %d %v", status, imported)
	}
	rows, _ := imported["rows"].([]any)
	userID := ""
	for _, row := range rows {
		r, _ := row.(map[string]any)
		if r["status"] == "created" && r["email"] == "import1@demo.sch.id" {
			userID = fmt.Sprint(r["user_id"])
		}
	}
	if userID == "" {
		t.Fatalf("missing created user id: %v", imported)
	}
	// Duplicate import skipped.
	status, again := doJSON(t, http.MethodPost, stack.baseURL+"/api/v1/auth/users/import", token, nil, []map[string]any{
		{"email": "import1@demo.sch.id", "full_name": "Import One", "role": "teacher"},
	})
	if status != http.StatusOK || again["failed"] != float64(1) {
		t.Fatalf("duplicate import = %d %v", status, again)
	}
	// List users.
	status, listed := doJSON(t, http.MethodGet, stack.baseURL+"/api/v1/auth/users?search=import1", token, nil, nil)
	if status != http.StatusOK {
		t.Fatalf("list users = %d %v", status, listed)
	}
	users, _ := listed["users"].([]any)
	if len(users) != 1 {
		t.Fatalf("filtered users = %v", listed)
	}
	// Update user.
	status, updated := doJSON(t, http.MethodPatch, stack.baseURL+"/api/v1/auth/users/"+userID, token, nil, map[string]any{
		"full_name": "Import One Updated", "roles": []string{"teacher", "staff"},
	})
	if status != http.StatusOK || updated["full_name"] != "Import One Updated" {
		t.Fatalf("update user = %d %v", status, updated)
	}
	if roles := asStrings(updated["roles"]); len(roles) != 2 || !containsValue(roles, "staff") {
		t.Fatalf("updated roles = %v", updated["roles"])
	}
	// Request password reset + reset + login.
	status, resetReq := doJSON(t, http.MethodPost, stack.baseURL+"/api/v1/auth/users/"+userID+"/request-password-reset", token, nil, nil)
	if status != http.StatusOK || resetReq["token"] == "" {
		t.Fatalf("request password reset = %d %v", status, resetReq)
	}
	resetToken := fmt.Sprint(resetReq["token"])
	status, resetResp := doJSON(t, http.MethodPost, stack.baseURL+"/api/v1/auth/reset-password", "", nil, map[string]any{
		"token": resetToken, "password": "reset-password-1",
	})
	if status != http.StatusOK || resetResp["status"] != "ok" {
		t.Fatalf("reset password = %d %v", status, resetResp)
	}
	login := loginFeature(t, stack.baseURL, "import1@demo.sch.id", "reset-password-1", "", "10.5.0.2")
	if login["subject"] != userID {
		t.Fatalf("reset user login = %v", login)
	}
	// Deactivate -> login disabled; reactivate -> login works.
	status, _ = doJSON(t, http.MethodPost, stack.baseURL+"/api/v1/auth/users/"+userID+"/deactivate", token, nil, nil)
	if status != http.StatusOK {
		t.Fatalf("deactivate = %d", status)
	}
	status, disabled := doJSON(t, http.MethodPost, stack.baseURL+"/api/v1/auth/login", "", nil, map[string]any{
		"tenant": "demo", "identifier": "import1@demo.sch.id", "password": "reset-password-1",
	})
	if status != http.StatusForbidden || disabled["reason"] != "ACCOUNT_DISABLED" {
		t.Fatalf("disabled login = %d %v", status, disabled)
	}
	status, reactivated := doJSON(t, http.MethodPost, stack.baseURL+"/api/v1/auth/users/"+userID+"/reactivate", token, nil, nil)
	if status != http.StatusOK || reactivated["is_active"] != true {
		t.Fatalf("reactivate = %d %v", status, reactivated)
	}
	loginFeature(t, stack.baseURL, "import1@demo.sch.id", "reset-password-1", "", "10.5.0.3")
	// Cannot deactivate self.
	if status, _ := doJSON(t, http.MethodPost, stack.baseURL+"/api/v1/auth/users/"+fmt.Sprint(owner["subject"])+"/deactivate", token, nil, nil); status != http.StatusBadRequest {
		t.Fatalf("self deactivate = %d", status)
	}
}

func TestFeatureRoleSyncContract(t *testing.T) {
	stack := startFeatureStack(t)
	teacher := loginFeature(t, stack.baseURL, "teacher@demo.sch.id", "demo-password", "", "10.6.0.1")
	token := fmt.Sprint(teacher["access_token"])
	teacherID := fmt.Sprint(teacher["subject"])
	if !containsValue(asStrings(introspectFeature(t, stack.baseURL, token)["roles"]), "teacher") {
		t.Fatalf("initial roles expected teacher")
	}
	status, body := doJSON(t, http.MethodPost, stack.baseURL+"/api/v1/auth/internal/roles/sync", "", map[string]string{
		"X-Internal-Secret": "wrong",
	}, map[string]any{"user_id": teacherID, "roles": []string{"owner", "teacher"}})
	if status != http.StatusForbidden {
		t.Fatalf("sync without secret = %d %v", status, body)
	}
	status, synced := doJSON(t, http.MethodPost, stack.baseURL+"/api/v1/auth/internal/roles/sync", "", map[string]string{
		"X-Internal-Secret": "dev-only-auth-internal-secret-change-me",
	}, map[string]any{
		"user_id": teacherID, "organization_id": teacher["organization_id"],
		"roles": []string{"owner", "teacher"}, "schools": []string{"school-1"}, "classes": []string{"class-1"},
	})
	if status != http.StatusOK || synced["status"] != "ok" {
		t.Fatalf("sync roles = %d %v", status, synced)
	}
	roles := asStrings(synced["roles"])
	if len(roles) != 2 || !containsValue(roles, "owner") || !containsValue(roles, "teacher") {
		t.Fatalf("synced roles = %v", synced["roles"])
	}
	// Existing tokens are invalidated by the role/scope change.
	claims := introspectFeature(t, stack.baseURL, token)
	if claims["active"] != false {
		t.Fatalf("stale token after role sync must be inactive, got %v", claims)
	}
	// New login token carries the updated claims.
	relogin := loginFeature(t, stack.baseURL, "teacher@demo.sch.id", "demo-password", "", "10.6.0.2")
	reloginToken := fmt.Sprint(relogin["access_token"])
	reloginClaims := introspectFeature(t, stack.baseURL, reloginToken)
	if reloginClaims["active"] != true {
		t.Fatalf("new login token should be active: %v", reloginClaims)
	}
	if !containsValue(asStrings(reloginClaims["roles"]), "owner") {
		t.Fatalf("new login claims roles = %v", reloginClaims["roles"])
	}
	if got := asStrings(reloginClaims["accessible_schools"]); len(got) != 1 || got[0] != "school-1" {
		t.Fatalf("new login claims schools = %v", reloginClaims["accessible_schools"])
	}
	if got := asStrings(reloginClaims["classes"]); len(got) != 1 || got[0] != "class-1" {
		t.Fatalf("new login claims classes = %v", reloginClaims["classes"])
	}
}

func TestFeatureStaleTokensRejectedAfterRoleSyncForAllRoles(t *testing.T) {
	stack := startFeatureStack(t)
	for _, role := range biz.SupportedRoles {
		role := role
		t.Run(role, func(t *testing.T) {
			login := loginFeature(t, stack.baseURL, role+"@demo.sch.id", "demo-password", "", "10.6.1.1")
			token := fmt.Sprint(login["access_token"])
			refresh := fmt.Sprint(login["refresh_token"])
			userID := fmt.Sprint(login["subject"])
			if claims := introspectFeature(t, stack.baseURL, token); claims["active"] != true {
				t.Fatalf("initial token inactive: %v", claims)
			}
			status, synced := doJSON(t, http.MethodPost, stack.baseURL+"/api/v1/auth/internal/roles/sync", "", map[string]string{
				"X-Internal-Secret": "dev-only-auth-internal-secret-change-me",
			}, map[string]any{
				"user_id": userID, "organization_id": login["organization_id"],
				"roles": []string{role, "staff"}, "schools": []string{"school-9"}, "classes": []string{"class-9"},
			})
			if status != http.StatusOK || synced["status"] != "ok" {
				t.Fatalf("sync roles = %d %v", status, synced)
			}
			if claims := introspectFeature(t, stack.baseURL, token); claims["active"] != false {
				t.Fatalf("old access token must be rejected after role change: %v", claims)
			}
			// Refresh tokens are also stale after the role change: either the
			// refresh fails, or the newly issued access token is rejected.
			if status, refreshed := postJSON(t, stack.baseURL+"/api/v1/auth/refresh", map[string]any{"refresh_token": refresh}); status == http.StatusOK {
				refreshedToken := fmt.Sprint(refreshed["access_token"])
				if claims := introspectFeature(t, stack.baseURL, refreshedToken); claims["active"] != false {
					t.Fatalf("refresh token from old role scope must not yield an active token: %v", claims)
				}
			}
			relogin := loginFeature(t, stack.baseURL, role+"@demo.sch.id", "demo-password", "", "10.6.1.2")
			claims := introspectFeature(t, stack.baseURL, fmt.Sprint(relogin["access_token"]))
			if claims["active"] != true || !containsValue(asStrings(claims["roles"]), "staff") || !containsValue(asStrings(claims["roles"]), role) {
				t.Fatalf("new login should see updated roles: %v", claims)
			}
		})
	}
}

func TestFeatureAuditFileSinkLoginFailedSuccessLogoutWithIP(t *testing.T) {
	auditPath := filepath.Join(t.TempDir(), "logs", "auth-audit.log")
	stack := startFeatureStackWithUsers(t, data.DemoUsers(), func(cfg *conf.Config) {
		cfg.Audit.LogPath = auditPath
	})
	failedIP := "203.0.113.10"
	status, body := doJSON(t, http.MethodPost, stack.baseURL+"/api/v1/auth/login", "", map[string]string{
		"X-Forwarded-For": failedIP,
	}, map[string]any{"tenant": "demo", "identifier": "owner@demo.sch.id", "password": "wrong"})
	if status != http.StatusUnauthorized || body["reason"] != "BAD_CREDENTIALS" {
		t.Fatalf("failed login = %d %v", status, body)
	}
	successIP := "203.0.113.11"
	login := loginFeature(t, stack.baseURL, "owner@demo.sch.id", "demo-password", "", successIP)
	logoutIP := "203.0.113.12"
	status, logout := doJSON(t, http.MethodPost, stack.baseURL+"/api/v1/auth/logout", "", map[string]string{
		"X-Forwarded-For": logoutIP,
	}, map[string]any{
		"access_token": login["access_token"], "refresh_token": login["refresh_token"],
	})
	if status != http.StatusOK || logout["status"] != "ok" {
		t.Fatalf("logout = %d %v", status, logout)
	}

	raw, err := os.ReadFile(auditPath)
	if err != nil {
		t.Fatalf("read audit file: %v", err)
	}
	records := map[string]map[string]any{}
	for _, line := range strings.Split(strings.TrimSpace(string(raw)), "\n") {
		if strings.TrimSpace(line) == "" {
			continue
		}
		var record map[string]any
		if err := json.Unmarshal([]byte(line), &record); err != nil {
			t.Fatalf("decode audit line %q: %v", line, err)
		}
		action := fmt.Sprint(record["action"])
		records[action] = record
	}
	for action, wantIP := range map[string]string{
		"login.failed":  failedIP,
		"login.success": successIP,
		"logout":        logoutIP,
	} {
		record, ok := records[action]
		if !ok {
			t.Fatalf("audit file missing action %q; got %v", action, records)
		}
		if record["ip"] != wantIP {
			t.Fatalf("audit %q ip = %v, want %q (record=%v)", action, record["ip"], wantIP, record)
		}
	}
	// Repository audit events must also carry top-level IP.
	foundSuccess := false
	for _, ev := range stack.repo.AuditEvents() {
		if ev.Action == "login.success" {
			foundSuccess = true
			if ev.IP != successIP {
				t.Fatalf("repo login.success IP = %q, want %q", ev.IP, successIP)
			}
		}
	}
	if !foundSuccess {
		t.Fatalf("expected login.success audit event in repository")
	}
}

func TestFeatureTokenVersionBumpsOnAdminRoleUpdate(t *testing.T) {
	stack := startFeatureStack(t)
	owner := loginFeature(t, stack.baseURL, "owner@demo.sch.id", "demo-password", "", "10.6.2.1")
	ownerToken := fmt.Sprint(owner["access_token"])
	teacher := loginFeature(t, stack.baseURL, "teacher@demo.sch.id", "demo-password", "", "10.6.2.2")
	teacherToken := fmt.Sprint(teacher["access_token"])
	teacherID := fmt.Sprint(teacher["subject"])
	status, updated := doJSON(t, http.MethodPatch, stack.baseURL+"/api/v1/auth/users/"+teacherID, ownerToken, nil, map[string]any{
		"roles": []string{"teacher", "admin"},
	})
	if status != http.StatusOK {
		t.Fatalf("update user roles = %d %v", status, updated)
	}
	if claims := introspectFeature(t, stack.baseURL, teacherToken); claims["active"] != false {
		t.Fatalf("old token must be inactive after admin role update: %v", claims)
	}
	relogin := loginFeature(t, stack.baseURL, "teacher@demo.sch.id", "demo-password", "", "10.6.2.3")
	claims := introspectFeature(t, stack.baseURL, fmt.Sprint(relogin["access_token"]))
	if claims["active"] != true || !containsValue(asStrings(claims["roles"]), "admin") {
		t.Fatalf("new token after role update = %v", claims)
	}
}

func TestFeatureLockoutRateLimitAndAudit(t *testing.T) {
	stack := startFeatureStack(t)
	// Account lockout: 5 failures from distinct IPs, 6th attempt gets ACCOUNT_LOCKED.
	for i := 1; i <= 5; i++ {
		status, body := doJSON(t, http.MethodPost, stack.baseURL+"/api/v1/auth/login", "", map[string]string{
			"X-Forwarded-For": fmt.Sprintf("10.7.0.%d", i),
		}, map[string]any{"tenant": "demo", "identifier": "teacher@demo.sch.id", "password": "wrong"})
		if status != http.StatusUnauthorized || body["reason"] != "BAD_CREDENTIALS" {
			t.Fatalf("failure %d = %d %v", i, status, body)
		}
	}
	status, locked := doJSON(t, http.MethodPost, stack.baseURL+"/api/v1/auth/login", "", map[string]string{
		"X-Forwarded-For": "10.7.0.6",
	}, map[string]any{"tenant": "demo", "identifier": "teacher@demo.sch.id", "password": "demo-password"})
	if status != http.StatusLocked || locked["reason"] != "ACCOUNT_LOCKED" {
		t.Fatalf("locked login = %d %v", status, locked)
	}

	// IP throttle: repeated failures from same IP return RATE_LIMITED.
	for i := 1; i <= 5; i++ {
		status, _ := doJSON(t, http.MethodPost, stack.baseURL+"/api/v1/auth/login", "", map[string]string{
			"X-Forwarded-For": "10.8.0.1",
		}, map[string]any{"tenant": "demo", "identifier": "admin@demo.sch.id", "password": "wrong"})
		if i < 5 && status != http.StatusUnauthorized {
			t.Fatalf("throttle setup %d = %d", i, status)
		}
	}
	status, limited := doJSON(t, http.MethodPost, stack.baseURL+"/api/v1/auth/login", "", map[string]string{
		"X-Forwarded-For": "10.8.0.1",
	}, map[string]any{"tenant": "demo", "identifier": "admin@demo.sch.id", "password": "demo-password"})
	if status != http.StatusTooManyRequests || limited["reason"] != "RATE_LIMITED" {
		t.Fatalf("rate limited login = %d %v", status, limited)
	}

	// Audit events were persisted for failures with top-level client IP.
	events := stack.repo.AuditEvents()
	foundFailed := false
	foundRateLimited := false
	foundLocked := false
	for _, ev := range events {
		if ev.Action == "login.failed" {
			foundFailed = true
			if ev.IP == "" {
				t.Fatalf("login.failed audit event missing IP: %+v", ev)
			}
			if ev.Meta["reason"] == "rate_limited" && ev.IP == "10.8.0.1" {
				foundRateLimited = true
			}
			if ev.Meta["reason"] == "account_locked" && ev.IP == "10.7.0.6" {
				foundLocked = true
			}
		}
	}
	if !foundFailed || !foundRateLimited || !foundLocked {
		t.Fatalf("expected IP-bearing login.failed audit events (failed=%v rateLimited=%v locked=%v), got %d", foundFailed, foundRateLimited, foundLocked, len(events))
	}
	// Successful login writes login.success audit with IP.
	login := loginFeature(t, stack.baseURL, "owner@demo.sch.id", "demo-password", "", "10.9.0.1")
	_ = login
	events = stack.repo.AuditEvents()
	foundSuccess := false
	for _, ev := range events {
		if ev.Action == "login.success" {
			foundSuccess = true
			if ev.IP != "10.9.0.1" {
				t.Fatalf("login.success audit IP = %q, want 10.9.0.1", ev.IP)
			}
		}
	}
	if !foundSuccess {
		t.Fatalf("expected login.success audit event")
	}
}

func TestFeatureConfigSecurityDefaults(t *testing.T) {
	cfg := conf.Default()
	cfg.Security.LoginMaxAttempts = 0
	if err := cfg.Validate(); err == nil {
		t.Fatalf("expected invalid login max attempts")
	}
	cfg = conf.Default()
	cfg.Internal.Secret = ""
	if err := cfg.Validate(); err == nil {
		t.Fatalf("expected invalid internal secret")
	}
}
