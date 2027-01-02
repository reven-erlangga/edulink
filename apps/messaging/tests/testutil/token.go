package testutil

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"time"

	"github.com/edulink/messaging/internal/shared/authctx"
)

const Secret = "test-messaging-jwt-secret"

const (
	OrgID         = "11111111-1111-4111-8111-111111111111"
	OtherOrgID    = "11111111-1111-4111-8111-111111111112"
	SchoolID      = "22222222-2222-4222-8222-222222222222"
	OtherSchoolID = "22222222-2222-4222-8222-222222222223"
	ClassID       = "33333333-3333-4333-8333-333333333331"
	OtherClassID  = "33333333-3333-4333-8333-333333333332"
	OwnerID       = "44444444-4444-4444-8444-444444444441"
	PrincipalID   = "44444444-4444-4444-8444-444444444442"
	TeacherID     = "44444444-4444-4444-8444-444444444443"
	StudentID     = "44444444-4444-4444-8444-444444444444"
	ParentID      = "44444444-4444-4444-8444-444444444445"
	StudentBID    = "44444444-4444-4444-8444-444444444446"
	FinanceID     = "44444444-4444-4444-8444-444444444447"
	RecipientID   = "44444444-4444-4444-8444-444444444448"
)

func SignToken(secret string, claims map[string]any) string {
	header := map[string]any{"alg": "HS256", "typ": "JWT"}
	headerJSON, _ := json.Marshal(header)
	payloadJSON, _ := json.Marshal(claims)
	unsigned := base64.RawURLEncoding.EncodeToString(headerJSON) + "." +
		base64.RawURLEncoding.EncodeToString(payloadJSON)
	mac := hmac.New(sha256.New, []byte(secret))
	_, _ = mac.Write([]byte(unsigned))
	return unsigned + "." + base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
}

func Token(userID string, extra map[string]any) string {
	now := time.Now().UTC()
	claims := map[string]any{
		"sub":     userID,
		"iss":     "edulink",
		"typ":     "access",
		"email":   "user@edulink.id",
		"org":     OrgID,
		"roles":   []string{"owner"},
		"schools": []string{SchoolID},
		"iat":     now.Add(-time.Minute).Unix(),
		"exp":     now.Add(time.Hour).Unix(),
	}
	for k, v := range extra {
		if v == nil {
			delete(claims, k)
			continue
		}
		claims[k] = v
	}
	return SignToken(Secret, claims)
}

func OwnerToken() string {
	return Token(OwnerID, map[string]any{"roles": []string{"owner"}})
}
func PrincipalToken() string {
	return Token(PrincipalID, map[string]any{"roles": []string{"principal"}, "schools": []string{SchoolID}})
}
func TeacherToken() string {
	return Token(TeacherID, map[string]any{
		"roles": []string{"teacher"}, "schools": []string{SchoolID}, "classes": []string{ClassID},
	})
}
func StudentToken() string {
	return Token(StudentID, map[string]any{
		"roles": []string{"student"}, "schools": []string{SchoolID}, "classes": []string{ClassID},
	})
}
func StudentBToken() string {
	return Token(StudentBID, map[string]any{
		"roles": []string{"student"}, "schools": []string{SchoolID}, "classes": []string{OtherClassID},
	})
}
func ParentToken() string {
	return Token(ParentID, map[string]any{
		"roles": []string{"parent"}, "schools": []string{SchoolID}, "classes": []string{ClassID},
	})
}
func FinanceToken() string {
	return Token(FinanceID, map[string]any{"roles": []string{"finance"}, "schools": []string{SchoolID}})
}

func IdentityContext(id authctx.Identity) context.Context {
	return authctx.WithIdentity(context.Background(), id)
}

func Identity(userID string, roles []string, schools, classes []string) authctx.Identity {
	return authctx.Identity{
		UserID: userID, OrganizationID: OrgID, Email: "user@edulink.id", Name: "Test User",
		Role: roles[0], Roles: roles, Schools: schools, Classes: classes,
	}
}
