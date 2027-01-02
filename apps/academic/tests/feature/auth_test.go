package feature_test

import (
	"bytes"
	"io"
	"net/http"
	"testing"
	"time"

	"google.golang.org/grpc/codes"

	academicv1 "github.com/edulink/academic/gen/academic/v1"
	"github.com/edulink/academic/tests/testutil"
)

func TestHealthAndAuthenticationEnforcement(t *testing.T) {
	s := newStack(t)

	// Health is public.
	status, body := s.health()
	if status != http.StatusOK || body == "" {
		t.Fatalf("health = %d %q", status, body)
	}

	// Missing token on HTTP is rejected with a structured unauthorized error.
	s.requireError(s.do(http.MethodGet, "/curricula", "", nil), http.StatusUnauthorized, "UNAUTHORIZED")

	// Malformed Authorization header.
	req, err := http.NewRequest(http.MethodGet, s.apiURL+"/curricula", nil)
	if err != nil {
		t.Fatalf("new request: %v", err)
	}
	req.Header.Set("Authorization", "Token not-bearer")
	resp, err := s.client.Do(req)
	if err != nil {
		t.Fatalf("malformed request: %v", err)
	}
	raw, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("malformed auth status = %d body=%s", resp.StatusCode, raw)
	}

	// Invalid signature.
	badToken := testutil.SignToken("wrong-secret", map[string]any{
		"sub": testutil.OwnerID, "iss": "edulink", "typ": "access",
		"org": testutil.OrgID, "roles": []string{"owner"},
		"exp": time.Now().Add(time.Hour).Unix(),
	})
	s.requireError(s.do(http.MethodGet, "/curricula", badToken, nil), http.StatusUnauthorized, "UNAUTHORIZED")

	// Expired token.
	expired := testutil.Token(testutil.OwnerID, map[string]any{
		"exp": time.Now().Add(-time.Hour).Unix(),
	})
	s.requireError(s.do(http.MethodGet, "/curricula", expired, nil), http.StatusUnauthorized, "UNAUTHORIZED")

	// Valid token succeeds on HTTP.
	okResp := s.requireStatus(s.do(http.MethodGet, "/curricula", testutil.OwnerToken(), nil), http.StatusOK)
	var curricula academicv1.ListCurriculaResponse
	okResp.decode(t, &curricula)
	if len(curricula.GetItems()) == 0 {
		t.Fatal("expected seeded curricula")
	}

	// gRPC requires a valid token on academic services.
	var out academicv1.ListCurriculaResponse
	s.requireGRPCCode(
		s.grpcCall("", grpcMethod("AcademicsService", "ListCurricula"), &academicv1.ListCurriculaRequest{}, &out),
		codes.Unauthenticated,
	)
	s.requireGRPCCode(
		s.grpcCall(testutil.SignToken("wrong-secret", map[string]any{
			"sub": testutil.OwnerID, "iss": "edulink", "typ": "access",
			"org": testutil.OrgID, "exp": time.Now().Add(time.Hour).Unix(),
		}), grpcMethod("AcademicsService", "ListCurricula"), &academicv1.ListCurriculaRequest{}, &out),
		codes.Unauthenticated,
	)
	if err := s.grpcCall(testutil.TeacherToken(), grpcMethod("AcademicsService", "ListCurricula"), &academicv1.ListCurriculaRequest{}, &out); err != nil {
		t.Fatalf("grpc ListCurricula: %v", err)
	}
	if len(out.GetItems()) == 0 {
		t.Fatal("grpc curricula empty")
	}

	// Malformed JSON body fails validation with the documented error shape.
	bad := s.do(http.MethodPost, "/subjects", testutil.OwnerToken(), `{"code":`)
	s.requireError(bad, http.StatusBadRequest, "VALIDATION_FAILED")

	// Unknown protobuf JSON fields are rejected.
	unknown := s.do(http.MethodPost, "/subjects", testutil.OwnerToken(), `{"code":"MTK","name":"Matematika","bogus":true}`)
	s.requireError(unknown, http.StatusBadRequest, "VALIDATION_FAILED")

	// Non-JSON content is rejected as validation failure.
	req, _ = http.NewRequest(http.MethodPost, s.apiURL+"/subjects", bytes.NewBufferString("code=MTK"))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Authorization", "Bearer "+testutil.OwnerToken())
	resp, err = s.client.Do(req)
	if err != nil {
		t.Fatalf("form request: %v", err)
	}
	raw, _ = io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("form body status = %d body=%s", resp.StatusCode, raw)
	}
}
