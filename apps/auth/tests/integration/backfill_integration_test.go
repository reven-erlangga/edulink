//go:build integration

package integration_test

import (
	"context"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/edulink/auth/internal/feature/auth/data"
)

// TestIntegrationBackfillFromBackendUsersAndRoles verifies the migration/backfill
// contract against real Postgres databases. Requires:
//
//	AUTH_E2E_DATABASE_URL (auth database, migrations 0001-0003 applied)
//	AUTH_E2E_SOURCE_DATABASE_URL (tenant backend database with users/user_roles)
func TestIntegrationBackfillFromBackendUsersAndRoles(t *testing.T) {
	authDSN := strings.TrimSpace(os.Getenv("AUTH_E2E_DATABASE_URL"))
	sourceDSN := strings.TrimSpace(os.Getenv("AUTH_E2E_SOURCE_DATABASE_URL"))
	if authDSN == "" || sourceDSN == "" {
		t.Skip("AUTH_E2E_DATABASE_URL and AUTH_E2E_SOURCE_DATABASE_URL are required")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	authPool, err := pgxpool.New(ctx, authDSN)
	if err != nil {
		t.Fatalf("connect auth db: %v", err)
	}
	defer authPool.Close()
	sourcePool, err := pgxpool.New(ctx, sourceDSN)
	if err != nil {
		t.Fatalf("connect source db: %v", err)
	}
	defer sourcePool.Close()

	suffix := time.Now().Format("150405000000")
	orgID := "11111111-1111-4111-8111-" + suffix
	userID := "22222222-2222-4222-8222-" + suffix
	schoolID := "33333333-3333-4333-8333-" + suffix
	classID := "44444444-4444-4444-8444-" + suffix
	tenant := "bf" + suffix
	email := "backfill-" + suffix + "@demo.sch.id"

	// Ensure minimal source tables exist (tenant DB normally has them).
	for _, stmt := range []string{
		`CREATE TABLE IF NOT EXISTS organizations (id UUID PRIMARY KEY, name TEXT NOT NULL DEFAULT 'Org', slug TEXT UNIQUE, subdomain TEXT)`,
		`CREATE TABLE IF NOT EXISTS users (id UUID PRIMARY KEY, organization_id UUID, email TEXT, full_name TEXT, phone TEXT, password_hash TEXT, is_active BOOLEAN DEFAULT TRUE)`,
		`CREATE TABLE IF NOT EXISTS user_roles (user_id UUID, organization_id UUID, school_id UUID, role TEXT, is_active BOOLEAN DEFAULT TRUE)`,
		`CREATE TABLE IF NOT EXISTS schools (id UUID PRIMARY KEY, organization_id UUID, code TEXT, name TEXT, is_active BOOLEAN DEFAULT TRUE)`,
		`CREATE TABLE IF NOT EXISTS classes (id UUID PRIMARY KEY, school_id UUID, name TEXT, homeroom_teacher_id UUID)`,
		`CREATE TABLE IF NOT EXISTS class_subjects (class_id UUID, teacher_id UUID)`,
		`CREATE TABLE IF NOT EXISTS students (id UUID PRIMARY KEY, user_id UUID, nis TEXT)`,
		`CREATE TABLE IF NOT EXISTS enrollments (student_id UUID, class_id UUID, status TEXT DEFAULT 'active')`,
		`CREATE TABLE IF NOT EXISTS guardians (id UUID PRIMARY KEY, user_id UUID)`,
		`CREATE TABLE IF NOT EXISTS student_guardians (student_id UUID, guardian_id UUID)`,
	} {
		if _, err := sourcePool.Exec(ctx, stmt); err != nil {
			t.Fatalf("ensure source schema: %v", err)
		}
	}
	t.Cleanup(func() {
		_, _ = authPool.Exec(context.Background(), `DELETE FROM auth_users WHERE tenant=$1 AND email=$2`, tenant, email)
		_, _ = sourcePool.Exec(context.Background(), `DELETE FROM user_roles WHERE user_id=$1`, userID)
		_, _ = sourcePool.Exec(context.Background(), `DELETE FROM class_subjects WHERE teacher_id=$1`, userID)
		_, _ = sourcePool.Exec(context.Background(), `DELETE FROM users WHERE id=$1`, userID)
		_, _ = sourcePool.Exec(context.Background(), `DELETE FROM schools WHERE id=$1`, schoolID)
		_, _ = sourcePool.Exec(context.Background(), `DELETE FROM classes WHERE id=$1`, classID)
		_, _ = sourcePool.Exec(context.Background(), `DELETE FROM organizations WHERE id=$1`, orgID)
	})

	if _, err := sourcePool.Exec(ctx, `INSERT INTO organizations (id, name, slug, subdomain) VALUES ($1::uuid, 'Backfill Org', $2, $2)
		ON CONFLICT (id) DO NOTHING`, orgID, tenant); err != nil {
		t.Fatalf("seed organization: %v", err)
	}
	if _, err := sourcePool.Exec(ctx, `INSERT INTO users (id, organization_id, email, full_name, phone, password_hash, is_active)
		VALUES ($1::uuid, $2::uuid, $3, 'Backfill Teacher', '0812', '$argon2id$v=19$m=1,t=1,p=1$x$y', TRUE)`,
		userID, orgID, email); err != nil {
		t.Fatalf("seed user: %v", err)
	}
	if _, err := sourcePool.Exec(ctx, `INSERT INTO schools (id, organization_id, code, name, is_active)
		VALUES ($1::uuid, $2::uuid, 'S1', 'School One', TRUE)`, schoolID, orgID); err != nil {
		t.Fatalf("seed school: %v", err)
	}
	if _, err := sourcePool.Exec(ctx, `INSERT INTO user_roles (user_id, organization_id, school_id, role, is_active)
		VALUES ($1::uuid, $2::uuid, $3::uuid, 'teacher', TRUE)`, userID, orgID, schoolID); err != nil {
		t.Fatalf("seed role: %v", err)
	}
	if _, err := sourcePool.Exec(ctx, `INSERT INTO classes (id, school_id, name, homeroom_teacher_id)
		VALUES ($1::uuid, $2::uuid, 'XII-1', $3::uuid)`, classID, schoolID, userID); err != nil {
		t.Fatalf("seed class: %v", err)
	}
	if _, err := sourcePool.Exec(ctx, `INSERT INTO class_subjects (class_id, teacher_id) VALUES ($1::uuid, $2::uuid)`, classID, userID); err != nil {
		t.Fatalf("seed class_subjects: %v", err)
	}

	stats, err := data.RunBackfill(ctx, authPool, sourcePool, false)
	if err != nil {
		t.Fatalf("backfill: %v", err)
	}
	if stats.SourceUsers < 1 || stats.Upserted < 1 {
		t.Fatalf("unexpected backfill stats: %+v", stats)
	}
	var roles, schools, classes []string
	var fullName string
	if err := authPool.QueryRow(ctx, `SELECT full_name, roles, schools, classes FROM auth_users WHERE tenant=$1 AND lower(email)=lower($2)`, tenant, email).
		Scan(&fullName, &roles, &schools, &classes); err != nil {
		t.Fatalf("read backfilled user: %v", err)
	}
	if fullName != "Backfill Teacher" || len(roles) != 1 || roles[0] != "teacher" {
		t.Fatalf("backfilled user = %q roles=%v", fullName, roles)
	}
	if len(schools) != 1 || schools[0] != schoolID {
		t.Fatalf("backfilled schools = %v", schools)
	}
	if len(classes) != 1 || classes[0] != classID {
		t.Fatalf("backfilled classes = %v", classes)
	}
	// Idempotent second run.
	if _, err := data.RunBackfill(ctx, authPool, sourcePool, false); err != nil {
		t.Fatalf("second backfill: %v", err)
	}
	var count int
	if err := authPool.QueryRow(ctx, `SELECT count(*) FROM auth_users WHERE tenant=$1 AND lower(email)=lower($2)`, tenant, email).Scan(&count); err != nil {
		t.Fatalf("count backfilled user: %v", err)
	}
	if count != 1 {
		t.Fatalf("backfill not idempotent: count=%d", count)
	}
}
