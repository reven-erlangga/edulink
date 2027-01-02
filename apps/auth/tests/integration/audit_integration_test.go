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

func TestIntegrationAuditPersistsMaskedPayload(t *testing.T) {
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
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatalf("connect cleanup pool: %v", err)
	}
	defer pool.Close()

	tenant := "audit" + strconvTimestamp()
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), `DELETE FROM auth_audit_logs WHERE tenant=$1`, tenant)
	})

	event := biz.MaskAuditEvent(biz.AuditEvent{
		ID:        "cccccccc-cccc-4ccc-8ccc-" + padSuffix(tenant),
		Action:    biz.AuditActivationIssue,
		Tenant:    tenant,
		IP:        "10.40.0.1",
		After:     map[string]any{"code": "EDU-SECRET-CODE", "email": "siswa@demo.sch.id", "role": "student"},
		Meta:      map[string]any{"password": "secret-password", "request_id": "req-1"},
		CreatedAt: time.Now().UTC().Truncate(time.Microsecond),
	})
	if err := repo.WriteAudit(ctx, &event); err != nil {
		t.Fatalf("WriteAudit: %v", err)
	}

	var (
		action       string
		afterCode    string
		afterEmail   string
		metaPassword string
	)
	err = pool.QueryRow(ctx, `
		SELECT action, COALESCE(after->>'code',''), COALESCE(after->>'email',''),
		       COALESCE(meta->>'password','')
		FROM auth_audit_logs WHERE id=$1::uuid`, event.ID,
	).Scan(&action, &afterCode, &afterEmail, &metaPassword)
	if err != nil {
		t.Fatalf("read audit row: %v", err)
	}
	if action != biz.AuditActivationIssue {
		t.Fatalf("action = %q", action)
	}
	if afterCode != biz.RedactedAuditValue || metaPassword != biz.RedactedAuditValue {
		t.Fatalf("secrets not masked: code=%q password=%q", afterCode, metaPassword)
	}
	if afterEmail != "s***@***.id" {
		t.Fatalf("email not masked: %q", afterEmail)
	}
}

func strconvTimestamp() string {
	return strings.ReplaceAll(time.Now().Format("20060102150405.000000"), ".", "")
}
