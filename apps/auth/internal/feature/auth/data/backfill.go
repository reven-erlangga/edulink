package data

import (
	"context"
	"fmt"
	"sort"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/edulink/auth/internal/feature/auth/biz"
)

// BackfillSourceUser is a row from the tenant backend users table.
type BackfillSourceUser struct {
	ID             string
	OrganizationID string
	Tenant         string
	Email          string
	FullName       string
	Phone          string
	PasswordHash   string
	IsActive       bool
}

// BackfillRoleRow is an active row from backend user_roles.
type BackfillRoleRow struct {
	UserID         string
	OrganizationID string
	SchoolID       string
	Role           string
	Active         bool
}

// BackfillStats summarizes a backfill run.
type BackfillStats struct {
	SourceUsers int  `json:"source_users"`
	Upserted    int  `json:"upserted"`
	DryRun      bool `json:"dry_run"`
}

// MergeBackfillUser maps backend user + user_roles + school/class relations
// into the auth identity snapshot. School scope follows backend Access:
// org-level roles see all org schools; school-level roles see their assigned
// schools; parent/student without school rows see all org schools.
func MergeBackfillUser(src BackfillSourceUser, roles []BackfillRoleRow, orgSchools, classes []string) biz.User {
	activeRoles := make([]string, 0, len(roles))
	schools := make([]string, 0)
	for _, row := range roles {
		if !row.Active || row.UserID != src.ID {
			continue
		}
		role := biz.NormalizeRoles([]string{row.Role})
		if len(role) == 1 {
			activeRoles = append(activeRoles, role[0])
		}
		if row.SchoolID != "" {
			schools = append(schools, row.SchoolID)
		}
	}
	activeRoles = sortedUnique(activeRoles)
	schools = sortedUnique(schools)
	allOrgSchools := sortedUnique(orgSchools)
	isOrgLevel := false
	hasParentOrStudent := false
	for _, role := range activeRoles {
		if biz.IsOrgLevelRole(role) {
			isOrgLevel = true
		}
		if role == "parent" || role == "student" {
			hasParentOrStudent = true
		}
	}
	if isOrgLevel || (hasParentOrStudent && len(schools) == 0) {
		schools = append([]string(nil), allOrgSchools...)
	}
	// Restrict school-level schools to active org schools when provided.
	if len(allOrgSchools) > 0 && !isOrgLevel {
		allowed := make(map[string]bool, len(allOrgSchools))
		for _, id := range allOrgSchools {
			allowed[id] = true
		}
		filtered := schools[:0]
		for _, id := range schools {
			if allowed[id] {
				filtered = append(filtered, id)
			}
		}
		schools = filtered
	}
	return biz.User{
		ID:             src.ID,
		OrganizationID: src.OrganizationID,
		Tenant:         src.Tenant,
		Email:          biz.NormalizeEmail(src.Email),
		FullName:       src.FullName,
		Phone:          src.Phone,
		PasswordHash:   src.PasswordHash,
		Roles:          activeRoles,
		Schools:        schools,
		Classes:        sortedUnique(classes),
		IsActive:       src.IsActive,
	}
}

func sortedUnique(items []string) []string {
	seen := make(map[string]bool, len(items))
	out := make([]string, 0, len(items))
	for _, item := range items {
		if item == "" || seen[item] {
			continue
		}
		seen[item] = true
		out = append(out, item)
	}
	sort.Strings(out)
	return out
}

// RunBackfill copies backend users + user_roles (+ derived schools/classes)
// into the auth service database. It is idempotent on (tenant, email).
func RunBackfill(ctx context.Context, authPool, sourcePool *pgxpool.Pool, dryRun bool) (BackfillStats, error) {
	stats := BackfillStats{DryRun: dryRun}
	users, err := loadBackfillSourceUsers(ctx, sourcePool)
	if err != nil {
		return stats, err
	}
	rolesByUser, err := loadBackfillRoles(ctx, sourcePool)
	if err != nil {
		return stats, err
	}
	orgSchools, err := loadBackfillOrgSchools(ctx, sourcePool)
	if err != nil {
		return stats, err
	}
	classesByUser, err := loadBackfillClasses(ctx, sourcePool)
	if err != nil {
		return stats, err
	}
	stats.SourceUsers = len(users)
	now := time.Now().UTC()
	for _, src := range users {
		merged := MergeBackfillUser(src, rolesByUser[src.ID], orgSchools[src.OrganizationID], classesByUser[src.ID])
		merged.CreatedAt = now
		merged.UpdatedAt = now
		if dryRun {
			stats.Upserted++
			continue
		}
		if err := upsertAuthUser(ctx, authPool, &merged); err != nil {
			return stats, fmt.Errorf("upsert %s: %w", merged.Email, err)
		}
		stats.Upserted++
	}
	return stats, nil
}

func upsertAuthUser(ctx context.Context, pool *pgxpool.Pool, user *biz.User) error {
	_, err := pool.Exec(ctx, `
		INSERT INTO auth_users
			(id, organization_id, tenant, email, full_name, phone, photo_url, password_hash,
			 roles, schools, classes, is_active, failed_attempts, created_at, updated_at)
		VALUES ($1::uuid, $2::uuid, $3, $4, $5, NULLIF($6,''), NULLIF($7,''), $8,
		        $9, $10, $11, $12, 0, $13, $14)
		ON CONFLICT (tenant, email) DO UPDATE SET
			organization_id = EXCLUDED.organization_id,
			full_name = EXCLUDED.full_name,
			phone = EXCLUDED.phone,
			photo_url = EXCLUDED.photo_url,
			password_hash = EXCLUDED.password_hash,
			roles = EXCLUDED.roles,
			schools = EXCLUDED.schools,
			classes = EXCLUDED.classes,
			is_active = EXCLUDED.is_active,
			updated_at = EXCLUDED.updated_at`,
		user.ID, user.OrganizationID, user.Tenant, biz.NormalizeEmail(user.Email),
		user.FullName, user.Phone, user.PhotoURL, user.PasswordHash,
		nonNil(user.Roles), nonNil(user.Schools), nonNil(user.Classes),
		user.IsActive, user.CreatedAt, user.UpdatedAt,
	)
	return err
}

func loadBackfillSourceUsers(ctx context.Context, pool *pgxpool.Pool) ([]BackfillSourceUser, error) {
	rows, err := pool.Query(ctx, `
		SELECT u.id::text, u.organization_id::text,
		       COALESCE(NULLIF(o.subdomain,''), o.slug, '') AS tenant,
		       u.email, u.full_name, COALESCE(u.phone,''),
		       COALESCE(u.password_hash,''), u.is_active
		FROM users u
		JOIN organizations o ON o.id = u.organization_id
		ORDER BY u.id`)
	if err != nil {
		return nil, fmt.Errorf("query backend users: %w", err)
	}
	defer rows.Close()
	out := make([]BackfillSourceUser, 0)
	for rows.Next() {
		var u BackfillSourceUser
		if err := rows.Scan(&u.ID, &u.OrganizationID, &u.Tenant, &u.Email, &u.FullName,
			&u.Phone, &u.PasswordHash, &u.IsActive); err != nil {
			return nil, fmt.Errorf("scan backend user: %w", err)
		}
		if u.Tenant == "" {
			continue
		}
		out = append(out, u)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate backend users: %w", err)
	}
	return out, nil
}

func loadBackfillRoles(ctx context.Context, pool *pgxpool.Pool) (map[string][]BackfillRoleRow, error) {
	rows, err := pool.Query(ctx, `
		SELECT user_id::text, organization_id::text, COALESCE(school_id::text,''), role, is_active
		FROM user_roles`)
	if err != nil {
		return nil, fmt.Errorf("query backend user_roles: %w", err)
	}
	defer rows.Close()
	out := map[string][]BackfillRoleRow{}
	for rows.Next() {
		var r BackfillRoleRow
		if err := rows.Scan(&r.UserID, &r.OrganizationID, &r.SchoolID, &r.Role, &r.Active); err != nil {
			return nil, fmt.Errorf("scan backend role: %w", err)
		}
		if !r.Active {
			continue
		}
		out[r.UserID] = append(out[r.UserID], r)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate backend roles: %w", err)
	}
	return out, nil
}

func loadBackfillOrgSchools(ctx context.Context, pool *pgxpool.Pool) (map[string][]string, error) {
	rows, err := pool.Query(ctx, `SELECT organization_id::text, id::text FROM schools WHERE is_active`)
	if err != nil {
		return nil, fmt.Errorf("query backend schools: %w", err)
	}
	defer rows.Close()
	out := map[string][]string{}
	for rows.Next() {
		var orgID, schoolID string
		if err := rows.Scan(&orgID, &schoolID); err != nil {
			return nil, fmt.Errorf("scan backend school: %w", err)
		}
		out[orgID] = append(out[orgID], schoolID)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate backend schools: %w", err)
	}
	return out, nil
}

func loadBackfillClasses(ctx context.Context, pool *pgxpool.Pool) (map[string][]string, error) {
	out := map[string][]string{}
	add := func(userID, classID string) {
		if userID != "" && classID != "" {
			out[userID] = append(out[userID], classID)
		}
	}
	queries := []string{
		`SELECT teacher_id::text, class_id::text FROM class_subjects WHERE teacher_id IS NOT NULL`,
		`SELECT homeroom_teacher_id::text, id::text FROM classes WHERE homeroom_teacher_id IS NOT NULL`,
		`SELECT s.user_id::text, e.class_id::text FROM students s
		 JOIN enrollments e ON e.student_id = s.id
		 WHERE s.user_id IS NOT NULL AND e.status = 'active'`,
		`SELECT g.user_id::text, e.class_id::text FROM guardians g
		 JOIN student_guardians sg ON sg.guardian_id = g.id
		 JOIN enrollments e ON e.student_id = sg.student_id
		 WHERE g.user_id IS NOT NULL AND e.status = 'active'`,
	}
	for _, query := range queries {
		rows, err := pool.Query(ctx, query)
		if err != nil {
			// Optional relation tables may not exist in older tenant DBs.
			continue
		}
		for rows.Next() {
			var userID, classID string
			if err := rows.Scan(&userID, &classID); err != nil {
				rows.Close()
				return nil, fmt.Errorf("scan backend class: %w", err)
			}
			add(userID, classID)
		}
		err = rows.Err()
		rows.Close()
		if err != nil {
			return nil, fmt.Errorf("iterate backend classes: %w", err)
		}
	}
	return out, nil
}
