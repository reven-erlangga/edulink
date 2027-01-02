package feature_test

import (
	"net/http"
	"strings"
	"testing"
	"time"

	"google.golang.org/grpc/codes"

	platformv1 "github.com/edulink/platform/gen/platform/v1"
	"github.com/edulink/platform/tests/testutil"
)

const operatorID = "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa"

func TestHTTPHealthIsPublicAndAPIRoutesRequireAuth(t *testing.T) {
	s := newStack(t)

	resp, err := s.client.Get(s.healthURL)
	if err != nil {
		t.Fatalf("GET healthz: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("healthz status = %d, want 200", resp.StatusCode)
	}

	noToken := s.do(http.MethodGet, "/users", "", nil)
	s.requireError(noToken, http.StatusUnauthorized, "UNAUTHORIZED")

	badHeader := s.do(http.MethodGet, "/users", "", nil)
	if badHeader.status != http.StatusUnauthorized {
		t.Fatalf("no-token status = %d", badHeader.status)
	}

	invalid := s.do(http.MethodGet, "/users", "not-a-jwt", nil)
	s.requireError(invalid, http.StatusUnauthorized, "UNAUTHORIZED")

	expiredToken := testutil.AccessTokenWithClaims(operatorID, map[string]any{
		"exp": time.Now().Add(-time.Minute).Unix(),
	})
	expired := s.do(http.MethodGet, "/users", expiredToken, nil)
	s.requireError(expired, http.StatusUnauthorized, "UNAUTHORIZED")

	// A valid token passes the filter and reaches the usecase.
	valid := s.do(http.MethodGet, "/users", testutil.AccessToken(operatorID), nil)
	s.requireStatus(valid, http.StatusOK)
}

func TestHTTPAuthRejectsMalformedAuthorizationHeader(t *testing.T) {
	s := newStack(t)
	req, err := http.NewRequest(http.MethodGet, s.apiURL+"/users", nil)
	if err != nil {
		t.Fatalf("new request: %v", err)
	}
	req.Header.Set("Authorization", "Basic dXNlcjpwYXNz")
	resp, err := s.client.Do(req)
	if err != nil {
		t.Fatalf("do request: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("status = %d, want 401", resp.StatusCode)
	}
}

func TestHTTPRejectsMalformedAndUnknownBodyFields(t *testing.T) {
	s := newStack(t)
	token := testutil.AccessToken(operatorID)

	malformed := s.do(http.MethodPost, "/users", token, "{not-json")
	s.requireError(malformed, http.StatusBadRequest, "VALIDATION_FAILED")

	unknownField := s.do(http.MethodPost, "/users", token, map[string]any{
		"email":         "a@example.com",
		"full_name":     "A",
		"unexpected":    true,
		"unknown_field": "x",
	})
	s.requireError(unknownField, http.StatusBadRequest, "VALIDATION_FAILED")

	emptyBody := s.do(http.MethodPost, "/users", token, nil)
	s.requireError(emptyBody, http.StatusBadRequest, "VALIDATION_FAILED")

	// Wrong JSON type for a string field is rejected at the transport boundary.
	wrongType := s.do(http.MethodPost, "/tickets", token, map[string]any{
		"subject":     12345,
		"description": "y",
	})
	s.requireError(wrongType, http.StatusBadRequest, "VALIDATION_FAILED")
}

func TestGRPCAuthInterceptor(t *testing.T) {
	s := newStack(t)
	token := testutil.AccessToken(operatorID)

	// No token -> Unauthenticated.
	noToken := s.grpcCall("", grpcMethod("UserService", "ListUsers"),
		&platformv1.ListUsersRequest{}, &platformv1.ListUsersResponse{})
	s.requireGRPCCode(noToken, codes.Unauthenticated)

	// Invalid token -> Unauthenticated.
	invalid := s.grpcCall("bad-token", grpcMethod("UserService", "ListUsers"),
		&platformv1.ListUsersRequest{}, &platformv1.ListUsersResponse{})
	s.requireGRPCCode(invalid, codes.Unauthenticated)

	// Expired token -> Unauthenticated.
	expiredToken := testutil.AccessTokenWithClaims(operatorID, map[string]any{
		"exp": time.Now().Add(-time.Minute).Unix(),
	})
	expired := s.grpcCall(expiredToken, grpcMethod("ProfileService", "GetMe"),
		&platformv1.GetMeRequest{}, &platformv1.GetMeResponse{})
	s.requireGRPCCode(expired, codes.Unauthenticated)

	// Valid token reaches the handler.
	var list platformv1.ListUsersResponse
	if err := s.grpcCall(token, grpcMethod("UserService", "ListUsers"),
		&platformv1.ListUsersRequest{}, &list); err != nil {
		t.Fatalf("ListUsers with valid token: %v", err)
	}
	if len(list.Items) != 0 || list.Total != 0 {
		t.Fatalf("unexpected seeded users: %+v", &list)
	}
}

func TestHTTPAuthErrorBodyNeverLeaksSecretsOrToken(t *testing.T) {
	s := newStack(t)
	secretToken := testutil.AccessTokenWithClaims(operatorID, map[string]any{
		"exp": time.Now().Add(-time.Minute).Unix(),
	})
	resp := s.do(http.MethodGet, "/me", secretToken, nil)
	s.requireError(resp, http.StatusUnauthorized, "UNAUTHORIZED")
	if strings.Contains(string(resp.body), testutil.Secret) || strings.Contains(string(resp.body), secretToken) {
		t.Fatalf("auth error leaked secret/token: %s", resp.body)
	}
}
