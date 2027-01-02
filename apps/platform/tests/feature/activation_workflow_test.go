package feature_test

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/edulink/platform/tests/testutil"
)

// Issue starts the Temporal activation workflow (fake starter captures it),
// the response carries a copyable activation_url, and completing activation
// signals the workflow so it can send the confirmation email.
func TestActivationCodeStartsWorkflowAndSignalsCompletion(t *testing.T) {
	s := newStack(t)
	operatorToken := testutil.AccessToken(operatorID)
	studentUser := createUserHTTP(t, s, operatorToken, "workflow-student@example.com", "student")
	studentID := createStudentHTTP(t, s, operatorToken, studentUser.Id, "WF-001")

	r := s.requireStatus(s.do(http.MethodPost, "/activation-codes", operatorToken, map[string]any{
		"role":            "student",
		"student_id":      studentID,
		"recipient_email": "siswa@example.com",
		"recipient_name":  "Siswa Satu",
		"subdomain":       "demo",
	}), http.StatusCreated)
	code := decodeMap(t, r)
	codeValue := code["code"].(string)
	codeID := code["id"].(string)

	activationURL, _ := code["activation_url"].(string)
	if !strings.Contains(activationURL, "/auth/activate-student?") ||
		!strings.Contains(activationURL, "code="+codeValue) ||
		!strings.Contains(activationURL, "subdomain=demo") {
		t.Fatalf("activation_url = %q, want student activation link with code+subdomain", activationURL)
	}
	if code["recipient_email"] != "siswa@example.com" {
		t.Fatalf("recipient_email = %v", code["recipient_email"])
	}

	if len(s.workflow.starts) != 1 {
		t.Fatalf("workflow starts = %d, want 1", len(s.workflow.starts))
	}
	started := s.workflow.starts[0]
	if started.CodeID != codeID || started.Code != codeValue ||
		started.RecipientEmail != "siswa@example.com" ||
		started.Role != "student" || started.StudentID != studentID ||
		started.ActivationURL != activationURL || started.ExpiresAt.IsZero() {
		t.Fatalf("workflow input = %+v", started)
	}

	// List also exposes the copyable link.
	r = s.requireStatus(s.do(http.MethodGet, "/activation-codes?status=active", operatorToken, nil), http.StatusOK)
	items := itemsList(t, decodeMap(t, r))
	if len(items) != 1 {
		t.Fatalf("active codes = %v", items)
	}
	first := items[0].(map[string]any)
	if first["activation_url"] != activationURL {
		t.Fatalf("listed activation_url = %v, want %q", first["activation_url"], activationURL)
	}

	// Completion in the app signals the workflow (confirmation email path).
	r = s.requireStatus(s.do(http.MethodPost, "/activation-codes/activate", operatorToken, map[string]any{
		"code": codeValue, "email": "siswa@example.com", "full_name": "Siswa Satu",
	}), http.StatusOK)
	if decodeMap(t, r)["status"] != "used" {
		t.Fatalf("activated = %v", decodeMap(t, r))
	}
	if len(s.workflow.completions) != 1 || s.workflow.completions[0].codeID != codeID ||
		s.workflow.completions[0].completion.Email != "siswa@example.com" {
		t.Fatalf("workflow completions = %+v", s.workflow.completions)
	}
}

// The tenant backend (no user JWT at activation time) bridges completion
// through POST /activation-codes/signal-completed with X-Internal-Secret.
func TestActivationSignalCompletedWithInternalSecret(t *testing.T) {
	s := newStack(t)
	operatorToken := testutil.AccessToken(operatorID)
	studentUser := createUserHTTP(t, s, operatorToken, "signal-student@example.com", "student")
	studentID := createStudentHTTP(t, s, operatorToken, studentUser.Id, "WF-SIG-001")

	r := s.requireStatus(s.do(http.MethodPost, "/activation-codes", operatorToken, map[string]any{
		"role": "student", "student_id": studentID, "recipient_email": "siswa@example.com",
	}), http.StatusCreated)
	code := decodeMap(t, r)
	codeValue := code["code"].(string)
	codeID := code["id"].(string)

	post := func(secret string) *http.Response {
		body, _ := json.Marshal(map[string]any{"code": codeValue, "email": "siswa@example.com"})
		req, err := http.NewRequest(http.MethodPost, s.apiURL+"/activation-codes/signal-completed", bytes.NewReader(body))
		if err != nil {
			t.Fatalf("new request: %v", err)
		}
		req.Header.Set("Content-Type", "application/json")
		if secret != "" {
			req.Header.Set("X-Internal-Secret", secret)
		}
		resp, err := s.client.Do(req)
		if err != nil {
			t.Fatalf("post signal: %v", err)
		}
		return resp
	}

	// Wrong secret and no bearer token -> unauthorized.
	resp := post("wrong-secret")
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("wrong secret status = %d, want 401", resp.StatusCode)
	}
	if len(s.workflow.completions) != 0 {
		t.Fatalf("completions after rejected signal = %+v", s.workflow.completions)
	}

	// Correct internal secret -> code marked used + workflow signaled.
	resp = post("test-internal-secret")
	body, _ := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("signal status = %d body=%s", resp.StatusCode, body)
	}
	var out map[string]any
	if err := json.Unmarshal(body, &out); err != nil {
		t.Fatalf("decode signal response: %v", err)
	}
	if out["signaled"] != true || out["status"] != "used" || out["code_id"] != codeID {
		t.Fatalf("signal response = %v", out)
	}
	if len(s.workflow.completions) != 1 || s.workflow.completions[0].codeID != codeID {
		t.Fatalf("workflow completions = %+v", s.workflow.completions)
	}
}

func TestActivationCodeRevokeSignalsWorkflow(t *testing.T) {
	s := newStack(t)
	operatorToken := testutil.AccessToken(operatorID)

	r := s.requireStatus(s.do(http.MethodPost, "/activation-codes", operatorToken, map[string]any{
		"role": "parent",
	}), http.StatusCreated)
	codeID := decodeMap(t, r)["id"].(string)
	if len(s.workflow.starts) != 1 || s.workflow.starts[0].Role != "parent" {
		t.Fatalf("workflow starts = %+v", s.workflow.starts)
	}
	if got := s.workflow.starts[0].ActivationURL; !strings.Contains(got, "/auth/activate-guardian?") {
		t.Fatalf("parent activation_url = %q", got)
	}

	s.requireStatus(s.do(http.MethodDelete, "/activation-codes/"+codeID, operatorToken, nil), http.StatusOK)
	if len(s.workflow.revoked) != 1 || s.workflow.revoked[0] != codeID {
		t.Fatalf("workflow revoked = %v", s.workflow.revoked)
	}
}
