//go:build integration

package integration_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/go-kratos/kratos/v2/log"
	kgrpc "github.com/go-kratos/kratos/v2/transport/grpc"
	khttp "github.com/go-kratos/kratos/v2/transport/http"
	"github.com/jackc/pgx/v5/pgxpool"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/metadata"
	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/structpb"

	platformv1 "github.com/edulink/platform/gen/platform/v1"
	"github.com/edulink/platform/internal/conf"
	activationbiz "github.com/edulink/platform/internal/feature/activation/biz"
	activationdata "github.com/edulink/platform/internal/feature/activation/data"
	activationservice "github.com/edulink/platform/internal/feature/activation/service"
	guardiansbiz "github.com/edulink/platform/internal/feature/guardians/biz"
	guardiansdata "github.com/edulink/platform/internal/feature/guardians/data"
	guardiansservice "github.com/edulink/platform/internal/feature/guardians/service"
	operationsbiz "github.com/edulink/platform/internal/feature/operations/biz"
	operationsdata "github.com/edulink/platform/internal/feature/operations/data"
	operationsservice "github.com/edulink/platform/internal/feature/operations/service"
	parentsbiz "github.com/edulink/platform/internal/feature/parents/biz"
	parentsdata "github.com/edulink/platform/internal/feature/parents/data"
	parentsservice "github.com/edulink/platform/internal/feature/parents/service"
	profilebiz "github.com/edulink/platform/internal/feature/profile/biz"
	profileservice "github.com/edulink/platform/internal/feature/profile/service"
	schoolsettingsbiz "github.com/edulink/platform/internal/feature/schoolsettings/biz"
	schoolsettingsdata "github.com/edulink/platform/internal/feature/schoolsettings/data"
	schoolsettingsservice "github.com/edulink/platform/internal/feature/schoolsettings/service"
	settingsbiz "github.com/edulink/platform/internal/feature/settings/biz"
	settingsdata "github.com/edulink/platform/internal/feature/settings/data"
	settingsservice "github.com/edulink/platform/internal/feature/settings/service"
	staffbiz "github.com/edulink/platform/internal/feature/staff/biz"
	staffdata "github.com/edulink/platform/internal/feature/staff/data"
	staffservice "github.com/edulink/platform/internal/feature/staff/service"
	studentimportsbiz "github.com/edulink/platform/internal/feature/studentimports/biz"
	studentimportsservice "github.com/edulink/platform/internal/feature/studentimports/service"
	studentsbiz "github.com/edulink/platform/internal/feature/students/biz"
	studentsdata "github.com/edulink/platform/internal/feature/students/data"
	studentsservice "github.com/edulink/platform/internal/feature/students/service"
	teachersbiz "github.com/edulink/platform/internal/feature/teachers/biz"
	teachersdata "github.com/edulink/platform/internal/feature/teachers/data"
	teachersservice "github.com/edulink/platform/internal/feature/teachers/service"
	ticketsbiz "github.com/edulink/platform/internal/feature/tickets/biz"
	ticketsdata "github.com/edulink/platform/internal/feature/tickets/data"
	ticketsservice "github.com/edulink/platform/internal/feature/tickets/service"
	usersbiz "github.com/edulink/platform/internal/feature/users/biz"
	usersdata "github.com/edulink/platform/internal/feature/users/data"
	usersservice "github.com/edulink/platform/internal/feature/users/service"
	"github.com/edulink/platform/internal/server"
	"github.com/edulink/platform/internal/shared/authctx"
	"github.com/edulink/platform/tests/testutil"
)

const operatorID = "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa"

func databaseURL() string {
	if v := strings.TrimSpace(os.Getenv("PLATFORM_E2E_DATABASE_URL")); v != "" {
		return v
	}
	return "postgres://platform:platform@127.0.0.1:5438/edulink_platform?sslmode=disable"
}

func migrationSQL(t *testing.T) string {
	t.Helper()
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("resolve test file path")
	}
	dir := filepath.Join(filepath.Dir(file), "..", "..", "migrations")
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("read migrations dir %s: %v", dir, err)
	}
	var combined strings.Builder
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".sql") {
			continue
		}
		raw, err := os.ReadFile(filepath.Join(dir, entry.Name()))
		if err != nil {
			t.Fatalf("read migration %s: %v", entry.Name(), err)
		}
		combined.Write(raw)
		combined.WriteString("\n")
	}
	return combined.String()
}

type integrationStack struct {
	t         *testing.T
	pool      *pgxpool.Pool
	apiURL    string
	healthURL string
	conn      *grpc.ClientConn
	client    *http.Client
}

func newIntegrationStack(t *testing.T) *integrationStack {
	t.Helper()
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, databaseURL())
	if err != nil {
		t.Fatalf("connect postgres: %v", err)
	}
	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		t.Fatalf("ping postgres (%s): %v", databaseURL(), err)
	}

	// Apply the platform schema (idempotent) then start from clean tables.
	conn, err := pool.Acquire(ctx)
	if err != nil {
		pool.Close()
		t.Fatalf("acquire conn: %v", err)
	}
	if _, err := conn.Conn().PgConn().Exec(ctx, migrationSQL(t)).ReadAll(); err != nil {
		conn.Release()
		pool.Close()
		t.Fatalf("apply migration: %v", err)
	}
	conn.Release()
	if _, err := pool.Exec(ctx, `TRUNCATE guardians, teachers, codes, admissions, attendances, leaves,
		extracurriculars, tasks, consent, class, school, tickets, settings,
		parents, students, staff, users CASCADE`); err != nil {
		pool.Close()
		t.Fatalf("truncate tables: %v", err)
	}
	// Re-apply migrations after truncate so the config registry rows in
	// `settings` (scope=registry) are restored.
	conn, err = pool.Acquire(ctx)
	if err != nil {
		pool.Close()
		t.Fatalf("acquire conn after truncate: %v", err)
	}
	if _, err := conn.Conn().PgConn().Exec(ctx, migrationSQL(t)).ReadAll(); err != nil {
		conn.Release()
		pool.Close()
		t.Fatalf("re-seed migrations: %v", err)
	}
	conn.Release()

	cfg := conf.Default()
	cfg.Server.Timeout = conf.Duration{Duration: 10 * time.Second}
	cfg.Auth.InternalSecret = "test-internal-secret"

	verifier, err := authctx.NewVerifier(authctx.Config{
		Secret: testutil.Secret,
		Issuer: "edulink",
		Leeway: 5 * time.Second,
	})
	if err != nil {
		pool.Close()
		t.Fatalf("new verifier: %v", err)
	}
	logger := log.NewStdLogger(io.Discard)

	usersRepo := usersdata.NewPostgresRepository(pool)
	staffRepo := staffdata.NewPostgresRepository(pool)
	studentsRepo := studentsdata.NewPostgresRepository(pool)
	parentsRepo := parentsdata.NewPostgresRepository(pool)
	ticketsRepo := ticketsdata.NewPostgresRepository(pool)
	settingsRepo := settingsdata.NewPostgresRepository(pool)
	schoolsRepo := schoolsettingsdata.NewPostgresRepository(pool)
	guardiansRepo := guardiansdata.NewPostgresRepository(pool)
	teachersRepo := teachersdata.NewPostgresRepository(pool)
	activationRepo := activationdata.NewPostgresRepository(pool)
	operationsRepo := operationsdata.NewPostgresRepository(pool)

	usersUC := usersbiz.NewUsecase(usersRepo)
	staffUC := staffbiz.NewUsecase(staffRepo, usersUC)
	studentsUC := studentsbiz.NewUsecase(studentsRepo, usersUC)
	parentsUC := parentsbiz.NewUsecase(parentsRepo, usersUC)
	ticketsUC := ticketsbiz.NewUsecase(ticketsRepo, usersUC)
	settingsUC := settingsbiz.NewUsecase(settingsRepo)
	schoolSettingsUC := schoolsettingsbiz.NewUsecase(schoolsRepo)
	profileUC := profilebiz.NewUsecase(usersUC, staffUC, studentsUC, parentsUC)
	guardiansUC := guardiansbiz.NewUsecase(guardiansRepo, studentsUC, parentsUC)
	teachersUC := teachersbiz.NewUsecase(teachersRepo, usersUC)
	activationUC := activationbiz.NewUsecase(activationRepo, studentsUC, parentsUC)
	studentImportsUC := studentimportsbiz.NewUsecase(studentsRepo, usersUC)
	operationsUC := operationsbiz.NewUsecase(operationsRepo, usersUC, studentsUC)

	usersSvc := usersservice.New(usersUC, logger)
	staffSvc := staffservice.New(staffUC, logger)
	studentsSvc := studentsservice.New(studentsUC, logger)
	parentsSvc := parentsservice.New(parentsUC, logger)
	ticketsSvc := ticketsservice.New(ticketsUC, logger)
	settingsSvc := settingsservice.New(settingsUC, logger)
	schoolSettingsSvc := schoolsettingsservice.New(schoolSettingsUC, logger)
	profileSvc := profileservice.New(profileUC, logger)
	guardiansSvc := guardiansservice.New(guardiansUC, logger)
	teachersSvc := teachersservice.New(teachersUC, logger)
	activationSvc := activationservice.New(activationUC, logger)
	studentImportsSvc := studentimportsservice.New(studentImportsUC, logger)
	operationsSvc := operationsservice.New(operationsUC, logger)

	registerHTTP := func(r *khttp.Router) {
		usersSvc.RegisterHTTP(r)
		staffSvc.RegisterHTTP(r)
		studentsSvc.RegisterHTTP(r)
		parentsSvc.RegisterHTTP(r)
		ticketsSvc.RegisterHTTP(r)
		settingsSvc.RegisterHTTP(r)
		schoolSettingsSvc.RegisterHTTP(r)
		profileSvc.RegisterHTTP(r)
		guardiansSvc.RegisterHTTP(r)
		teachersSvc.RegisterHTTP(r)
		activationSvc.RegisterHTTP(r)
		studentImportsSvc.RegisterHTTP(r)
		operationsSvc.RegisterHTTP(r)
	}
	registerGRPC := func(s *kgrpc.Server) {
		usersSvc.RegisterGRPC(s)
		staffSvc.RegisterGRPC(s)
		studentsSvc.RegisterGRPC(s)
		parentsSvc.RegisterGRPC(s)
		ticketsSvc.RegisterGRPC(s)
		settingsSvc.RegisterGRPC(s)
		profileSvc.RegisterGRPC(s)
	}

	httpLn, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		pool.Close()
		t.Fatalf("listen http: %v", err)
	}
	grpcLn, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		httpLn.Close()
		pool.Close()
		t.Fatalf("listen grpc: %v", err)
	}

	httpSrv := server.NewHTTPServer(cfg, verifier, logger, registerHTTP, khttp.Listener(httpLn))
	grpcSrv := server.NewGRPCServer(cfg, verifier, logger, registerGRPC, kgrpc.Listener(grpcLn))
	go func() { _ = httpSrv.Start(ctx) }()
	go func() { _ = grpcSrv.Start(ctx) }()

	dialCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	grpcConn, err := grpc.DialContext(dialCtx, grpcLn.Addr().String(),
		grpc.WithTransportCredentials(insecure.NewCredentials()),
		grpc.WithBlock(),
	)
	if err != nil {
		_ = httpSrv.Stop(ctx)
		_ = grpcSrv.Stop(ctx)
		pool.Close()
		t.Fatalf("dial grpc: %v", err)
	}

	s := &integrationStack{
		t:         t,
		pool:      pool,
		apiURL:    "http://" + httpLn.Addr().String() + "/api/v1",
		healthURL: "http://" + httpLn.Addr().String() + "/healthz",
		conn:      grpcConn,
		client:    &http.Client{Timeout: 10 * time.Second},
	}
	t.Cleanup(func() {
		_ = grpcConn.Close()
		stopCtx, stopCancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer stopCancel()
		_ = httpSrv.Stop(stopCtx)
		_ = grpcSrv.Stop(stopCtx)
		pool.Close()
	})
	return s
}

type httpResp struct {
	status int
	body   []byte
}

func (s *integrationStack) do(method, path, token string, body any) httpResp {
	s.t.Helper()
	var reader io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			s.t.Fatalf("marshal body: %v", err)
		}
		reader = bytes.NewReader(raw)
	}
	req, err := http.NewRequest(method, s.apiURL+path, reader)
	if err != nil {
		s.t.Fatalf("new request: %v", err)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := s.client.Do(req)
	if err != nil {
		s.t.Fatalf("%s %s: %v", method, path, err)
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		s.t.Fatalf("read body: %v", err)
	}
	return httpResp{status: resp.StatusCode, body: raw}
}

func (r httpResp) expect(t *testing.T, status int) httpResp {
	t.Helper()
	if r.status != status {
		t.Fatalf("status = %d, want %d\nbody: %s", r.status, status, r.body)
	}
	return r
}

func (r httpResp) into(t *testing.T, msg proto.Message) {
	t.Helper()
	if err := protojson.Unmarshal(r.body, msg); err != nil {
		t.Fatalf("decode %T: %v\nbody: %s", msg, err, r.body)
	}
}

func (s *integrationStack) grpcCall(token, service, method string, req, resp proto.Message) error {
	s.t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if token != "" {
		ctx = metadata.AppendToOutgoingContext(ctx, "authorization", "Bearer "+token)
	}
	full := fmt.Sprintf("/edulink.platform.v1.%s/%s", service, method)
	return s.conn.Invoke(ctx, full, req, resp)
}

func (s *integrationStack) count(query string, args ...any) int {
	s.t.Helper()
	var n int
	if err := s.pool.QueryRow(context.Background(), query, args...).Scan(&n); err != nil {
		s.t.Fatalf("query %q: %v", query, err)
	}
	return n
}

func (s *integrationStack) createUserViaHTTP(token, email string, roles ...string) *platformv1.User {
	s.t.Helper()
	resp := s.do(http.MethodPost, "/users", token, map[string]any{
		"email": email, "full_name": "Pengguna " + email, "roles": roles,
	})
	resp.expect(s.t, http.StatusCreated)
	var out platformv1.CreateUserResponse
	resp.into(s.t, &out)
	return out.User
}

func TestPlatformPostgresHTTPPersistenceAndCascade(t *testing.T) {
	s := newIntegrationStack(t)
	operator := testutil.AccessToken(operatorID)

	// Health endpoint and auth gate against the real database.
	healthResp, err := s.client.Get(s.healthURL)
	if err != nil {
		t.Fatalf("GET healthz: %v", err)
	}
	healthResp.Body.Close()
	if healthResp.StatusCode != http.StatusOK {
		t.Fatalf("healthz = %d", healthResp.StatusCode)
	}
	s.do(http.MethodGet, "/users", "", nil).expect(t, http.StatusUnauthorized)

	// Users: create, duplicate, update, pagination.
	staffUser := s.createUserViaHTTP(operator, "Staff@Example.com", "staff")
	if staffUser.Email != "staff@example.com" || s.count(`SELECT count(*) FROM users WHERE id = $1::uuid`, staffUser.Id) != 1 {
		t.Fatalf("user not persisted: %+v", staffUser)
	}
	s.do(http.MethodPost, "/users", operator, map[string]any{
		"email": "staff@example.com", "full_name": "Dup",
	}).expect(t, http.StatusConflict)

	studentUser := s.createUserViaHTTP(operator, "student@example.com", "student")
	parentUser := s.createUserViaHTTP(operator, "parent@example.com", "parent")

	var list platformv1.ListUsersResponse
	s.do(http.MethodGet, "/users?search=example&page=1&page_size=2", operator, nil).
		expect(t, http.StatusOK).into(t, &list)
	if list.Total != 3 || len(list.Items) != 2 {
		t.Fatalf("ListUsers = %+v", &list)
	}

	// 1:1 relations persisted across HTTP and guarded by DB constraints.
	var staffCreated platformv1.CreateStaffResponse
	s.do(http.MethodPost, "/staff", operator, map[string]any{
		"user_id": staffUser.Id, "nip": "19800101", "position": "Guru", "joined_at": "2026-01-02",
	}).expect(t, http.StatusCreated).into(t, &staffCreated)
	s.do(http.MethodPost, "/staff", operator, map[string]any{
		"user_id": staffUser.Id, "nip": "OTHER",
	}).expect(t, http.StatusConflict)
	if n := s.count(`SELECT count(*) FROM staff WHERE id = $1::uuid AND user_id = $2::uuid`, staffCreated.Staff.Id, staffUser.Id); n != 1 {
		t.Fatalf("staff row count = %d", n)
	}

	var studentCreated platformv1.CreateStudentResponse
	s.do(http.MethodPost, "/students", operator, map[string]any{
		"user_id": studentUser.Id, "nis": "20260001", "nisn": "0011223344",
		"gender": "l", "birth_date": "2010-05-12", "entry_year": "2026",
	}).expect(t, http.StatusCreated).into(t, &studentCreated)
	if studentCreated.Student.Gender != "L" {
		t.Fatalf("student gender = %q", studentCreated.Student.Gender)
	}
	s.do(http.MethodPost, "/students", operator, map[string]any{
		"user_id": studentUser.Id, "nis": "20260002",
	}).expect(t, http.StatusConflict)

	var parentCreated platformv1.CreateParentResponse
	s.do(http.MethodPost, "/parents", operator, map[string]any{
		"user_id": parentUser.Id, "relationship": "mother", "occupation": "Dokter",
	}).expect(t, http.StatusCreated).into(t, &parentCreated)
	if n := s.count(`SELECT count(*) FROM parents WHERE id = $1::uuid AND relationship = 'mother'`, parentCreated.Parent.Id); n != 1 {
		t.Fatalf("parent row count = %d", n)
	}

	// Profile aggregation reads relations from Postgres.
	studentToken := testutil.AccessToken(studentUser.Id)
	var me platformv1.GetMeResponse
	s.do(http.MethodGet, "/me", studentToken, nil).expect(t, http.StatusOK).into(t, &me)
	if me.Profile.Student == nil || me.Profile.Student.Id != studentCreated.Student.Id {
		t.Fatalf("profile student = %+v", me.Profile)
	}
	var patched platformv1.UpdateProfileResponse
	s.do(http.MethodPatch, "/me", studentToken, map[string]any{
		"full_name": "Pelajar Baru", "phone": "08120000",
	}).expect(t, http.StatusOK).into(t, &patched)
	if patched.Profile.User.FullName != "Pelajar Baru" || patched.Profile.Student == nil {
		t.Fatalf("patched profile = %+v", patched.Profile)
	}
	if s.count(`SELECT count(*) FROM users WHERE id = $1::uuid AND full_name = 'Pelajar Baru' AND phone = '08120000'`, studentUser.Id) != 1 {
		t.Fatal("profile update not persisted")
	}

	// Tickets: create with identity, update timestamps, filters.
	var ticketResp platformv1.CreateTicketResponse
	s.do(http.MethodPost, "/tickets", testutil.AccessToken(staffUser.Id), map[string]any{
		"subject": "Tagihan ganda", "description": "Dua tagihan bulan ini",
		"category": "TICKET_CATEGORY_BILLING", "priority": "TICKET_PRIORITY_HIGH",
		"assigned_to": staffUser.Id,
	}).expect(t, http.StatusCreated).into(t, &ticketResp)
	ticket := ticketResp.Ticket
	if ticket.CreatedBy != staffUser.Id || ticket.TicketNumber == "" {
		t.Fatalf("ticket = %+v", ticket)
	}

	var resolved platformv1.UpdateTicketResponse
	s.do(http.MethodPut, "/tickets/"+ticket.Id, operator, map[string]any{
		"subject": ticket.Subject, "description": ticket.Description, "status": "TICKET_STATUS_RESOLVED",
	}).expect(t, http.StatusOK).into(t, &resolved)
	if resolved.Ticket.ResolvedAt == nil {
		t.Fatal("ticket resolved_at not set")
	}
	var storedStatus string
	var storedResolved *time.Time
	if err := s.pool.QueryRow(context.Background(),
		`SELECT status, resolved_at FROM tickets WHERE id = $1::uuid`, ticket.Id).Scan(&storedStatus, &storedResolved); err != nil {
		t.Fatalf("query ticket: %v", err)
	}
	if storedStatus != "resolved" || storedResolved == nil {
		t.Fatalf("stored ticket status=%q resolved_at=%v", storedStatus, storedResolved)
	}

	// Settings: typed value persisted as JSONB + enum.
	var settingResp platformv1.CreateSettingResponse
	s.do(http.MethodPost, "/settings", operator, map[string]any{
		"key": "portal.max_operators", "name": "Batas Operator",
		"description": map[string]string{"id": "Batas operator", "en": "Operator limit"},
		"value":       25, "type": "SETTING_TYPE_INT",
	}).expect(t, http.StatusCreated).into(t, &settingResp)
	if settingResp.Setting.Value.GetNumberValue() != 25 {
		t.Fatalf("setting value = %+v", settingResp.Setting.Value)
	}
	var storedType, storedValue, storedDescription string
	if err := s.pool.QueryRow(context.Background(),
		`SELECT type::text, value::text, description::text FROM settings WHERE key = 'portal.max_operators'`).
		Scan(&storedType, &storedValue, &storedDescription); err != nil {
		t.Fatalf("query setting: %v", err)
	}
	if storedType != "int" || storedValue != "25" || !strings.Contains(storedDescription, "Operator limit") {
		t.Fatalf("stored setting type=%q value=%q desc=%q", storedType, storedValue, storedDescription)
	}
	s.do(http.MethodPost, "/settings", operator, map[string]any{
		"key": "portal.max_operators", "name": "Dup", "value": 1, "type": "SETTING_TYPE_INT",
	}).expect(t, http.StatusConflict)
	var updatedSetting platformv1.UpdateSettingResponse
	s.do(http.MethodPut, "/settings/portal.max_operators", operator, map[string]any{
		"name": "Batas Operator Baru", "value": 50, "type": "SETTING_TYPE_INT",
	}).expect(t, http.StatusOK).into(t, &updatedSetting)
	if updatedSetting.Setting.Value.GetNumberValue() != 50 {
		t.Fatalf("updated setting = %+v", updatedSetting.Setting)
	}

	// Deleting a user cascades staff/student/parent and nulls ticket FKs.
	s.do(http.MethodDelete, "/users/"+staffUser.Id, operator, nil).expect(t, http.StatusOK)
	if n := s.count(`SELECT count(*) FROM staff WHERE id = $1::uuid`, staffCreated.Staff.Id); n != 0 {
		t.Fatalf("staff not cascade-deleted: %d", n)
	}
	var createdBy, assignedTo *string
	if err := s.pool.QueryRow(context.Background(),
		`SELECT created_by::text, assigned_to::text FROM tickets WHERE id = $1::uuid`, ticket.Id).
		Scan(&createdBy, &assignedTo); err != nil {
		t.Fatalf("query ticket after user delete: %v", err)
	}
	if createdBy != nil || assignedTo != nil {
		t.Fatalf("ticket FKs not set null: created_by=%v assigned_to=%v", createdBy, assignedTo)
	}

	s.do(http.MethodDelete, "/users/"+studentUser.Id, operator, nil).expect(t, http.StatusOK)
	if n := s.count(`SELECT count(*) FROM students WHERE id = $1::uuid`, studentCreated.Student.Id); n != 0 {
		t.Fatalf("student not cascade-deleted: %d", n)
	}
	s.do(http.MethodDelete, "/users/"+parentUser.Id, operator, nil).expect(t, http.StatusOK)
	if n := s.count(`SELECT count(*) FROM parents WHERE id = $1::uuid`, parentCreated.Parent.Id); n != 0 {
		t.Fatalf("parent not cascade-deleted: %d", n)
	}
	s.do(http.MethodGet, "/settings/portal.max_operators", operator, nil).expect(t, http.StatusOK)
	s.do(http.MethodDelete, "/settings/portal.max_operators", operator, nil).expect(t, http.StatusOK)
	if s.count(`SELECT count(*) FROM settings WHERE scope='platform' AND key='portal.max_operators'`) != 0 {
		t.Fatal("setting not deleted from postgres")
	}
}

func TestPlatformPostgresGRPCFlows(t *testing.T) {
	s := newIntegrationStack(t)
	operator := testutil.AccessToken(operatorID)

	// Auth required on gRPC.
	err := s.grpcCall("", "UserService", "ListUsers", &platformv1.ListUsersRequest{}, &platformv1.ListUsersResponse{})
	if err == nil || err.Error() == "" {
		t.Fatal("expected gRPC auth error")
	}

	// Create a user via gRPC and read it back.
	var created platformv1.CreateUserResponse
	if err := s.grpcCall(operator, "UserService", "CreateUser", &platformv1.CreateUserRequest{
		Email: "grpc@example.com", FullName: "GRPC User", Roles: []string{"admin"},
	}, &created); err != nil {
		t.Fatalf("CreateUser gRPC: %v", err)
	}
	user := created.User
	if s.count(`SELECT count(*) FROM users WHERE id = $1::uuid AND email = 'grpc@example.com'`, user.Id) != 1 {
		t.Fatal("gRPC created user not persisted")
	}

	var dup platformv1.CreateUserResponse
	dupErr := s.grpcCall(operator, "UserService", "CreateUser", &platformv1.CreateUserRequest{
		Email: "GRPC@example.com", FullName: "Dup",
	}, &dup)
	if dupErr == nil || !strings.Contains(dupErr.Error(), "AlreadyExists") {
		t.Fatalf("duplicate email gRPC err = %v", dupErr)
	}

	// Create staff, student, parent through gRPC.
	var staff platformv1.CreateStaffResponse
	if err := s.grpcCall(operator, "StaffService", "CreateStaff", &platformv1.CreateStaffRequest{
		UserId: user.Id, Nip: "GRPC-001", Position: "Guru",
	}, &staff); err != nil {
		t.Fatalf("CreateStaff gRPC: %v", err)
	}
	var student platformv1.CreateStudentResponse
	if err := s.grpcCall(operator, "StudentService", "CreateStudent", &platformv1.CreateStudentRequest{
		UserId: user.Id, Nis: "GRPC-NIS", EntryYear: "2026",
	}, &student); err != nil {
		t.Fatalf("CreateStudent gRPC: %v", err)
	}
	var parent platformv1.CreateParentResponse
	if err := s.grpcCall(operator, "ParentService", "CreateParent", &platformv1.CreateParentRequest{
		UserId: user.Id, Relationship: "father",
	}, &parent); err != nil {
		t.Fatalf("CreateParent gRPC: %v", err)
	}
	if s.count(`SELECT count(*) FROM staff WHERE id = $1::uuid`, staff.Staff.Id) != 1 ||
		s.count(`SELECT count(*) FROM students WHERE id = $1::uuid`, student.Student.Id) != 1 ||
		s.count(`SELECT count(*) FROM parents WHERE id = $1::uuid`, parent.Parent.Id) != 1 {
		t.Fatal("gRPC relation rows not persisted")
	}

	// Fetch each relation via gRPC by-user lookup.
	var gotStaff platformv1.GetStaffByUserResponse
	if err := s.grpcCall(operator, "StaffService", "GetStaffByUser",
		&platformv1.GetStaffByUserRequest{UserId: user.Id}, &gotStaff); err != nil {
		t.Fatalf("GetStaffByUser gRPC: %v", err)
	}
	var gotStudent platformv1.GetStudentByUserResponse
	if err := s.grpcCall(operator, "StudentService", "GetStudentByUser",
		&platformv1.GetStudentByUserRequest{UserId: user.Id}, &gotStudent); err != nil {
		t.Fatalf("GetStudentByUser gRPC: %v", err)
	}
	var gotParent platformv1.GetParentByUserResponse
	if err := s.grpcCall(operator, "ParentService", "GetParentByUser",
		&platformv1.GetParentByUserRequest{UserId: user.Id}, &gotParent); err != nil {
		t.Fatalf("GetParentByUser gRPC: %v", err)
	}
	if gotStaff.Staff.Id != staff.Staff.Id || gotStudent.Student.Id != student.Student.Id ||
		gotParent.Parent.Id != parent.Parent.Id {
		t.Fatal("gRPC by-user lookup mismatch")
	}

	// Profile via gRPC with the created user token.
	userToken := testutil.AccessToken(user.Id)
	var profile platformv1.GetMeResponse
	if err := s.grpcCall(userToken, "ProfileService", "GetMe",
		&platformv1.GetMeRequest{}, &profile); err != nil {
		t.Fatalf("GetMe gRPC: %v", err)
	}
	if profile.Profile.User.Id != user.Id || profile.Profile.Staff == nil ||
		profile.Profile.Student == nil || profile.Profile.Parent == nil {
		t.Fatalf("profile gRPC = %+v", profile.Profile)
	}
	var profileUpdated platformv1.UpdateProfileResponse
	if err := s.grpcCall(userToken, "ProfileService", "UpdateProfile",
		&platformv1.UpdateProfileRequest{FullName: "Nama GRPC", Phone: "0899"}, &profileUpdated); err != nil {
		t.Fatalf("UpdateProfile gRPC: %v", err)
	}
	if profileUpdated.Profile.User.FullName != "Nama GRPC" ||
		s.count(`SELECT count(*) FROM users WHERE id = $1::uuid AND full_name = 'Nama GRPC'`, user.Id) != 1 {
		t.Fatal("gRPC profile update not persisted")
	}

	// Ticket via gRPC + verify relationship to postgres row.
	var ticket platformv1.CreateTicketResponse
	if err := s.grpcCall(userToken, "TicketService", "CreateTicket", &platformv1.CreateTicketRequest{
		Subject: "Kendala GRPC", Description: "Deskripsi",
		Category:   platformv1.TicketCategory_TICKET_CATEGORY_ACCOUNT,
		Priority:   platformv1.TicketPriority_TICKET_PRIORITY_URGENT,
		AssignedTo: user.Id,
	}, &ticket); err != nil {
		t.Fatalf("CreateTicket gRPC: %v", err)
	}
	if s.count(`SELECT count(*) FROM tickets WHERE id = $1::uuid AND created_by = $2::uuid AND category = 'account'`,
		ticket.Ticket.Id, user.Id) != 1 {
		t.Fatal("gRPC ticket not persisted")
	}

	// Setting via gRPC + verify jsonb round trip.
	var setting platformv1.CreateSettingResponse
	if err := s.grpcCall(operator, "SettingService", "CreateSetting", &platformv1.CreateSettingRequest{
		Key:   "platform.features",
		Name:  "Fitur",
		Value: mustValue(t, map[string]any{"cbt": true}),
		Type:  platformv1.SettingType_SETTING_TYPE_JSON,
	}, &setting); err != nil {
		t.Fatalf("CreateSetting gRPC: %v", err)
	}
	var gotSetting platformv1.GetSettingResponse
	if err := s.grpcCall(operator, "SettingService", "GetSetting",
		&platformv1.GetSettingRequest{Key: "platform.features"}, &gotSetting); err != nil {
		t.Fatalf("GetSetting gRPC: %v", err)
	}
	if gotSetting.Setting.Value.GetStructValue().Fields["cbt"].GetBoolValue() != true {
		t.Fatalf("GetSetting value = %+v", gotSetting.Setting.Value)
	}

	// Delete user via gRPC cascades relations.
	if err := s.grpcCall(operator, "UserService", "DeleteUser",
		&platformv1.DeleteUserRequest{Id: user.Id}, &platformv1.DeleteUserResponse{}); err != nil {
		t.Fatalf("DeleteUser gRPC: %v", err)
	}
	if s.count(`SELECT count(*) FROM staff WHERE user_id = $1::uuid`, user.Id) != 0 ||
		s.count(`SELECT count(*) FROM students WHERE user_id = $1::uuid`, user.Id) != 0 ||
		s.count(`SELECT count(*) FROM parents WHERE user_id = $1::uuid`, user.Id) != 0 {
		t.Fatal("gRPC delete user did not cascade")
	}
	getErr := s.grpcCall(operator, "UserService", "GetUser",
		&platformv1.GetUserRequest{Id: user.Id}, &platformv1.GetUserResponse{})
	if getErr == nil {
		t.Fatal("expected NotFound after delete")
	}
}

func mustValue(t *testing.T, v any) *structpb.Value {
	t.Helper()
	value, err := structpb.NewValue(v)
	if err != nil {
		t.Fatalf("structpb value: %v", err)
	}
	return value
}

func TestSchoolSettingsIntegrationPostgres(t *testing.T) {
	s := newIntegrationStack(t)
	operator := testutil.AccessToken(operatorID)
	orgID := "11111111-1111-4111-8111-111111111111"

	// Create actor users so consent joins resolve names.
	ownerUser := s.createUserViaHTTP(operator, "ss-owner@example.com", "owner")
	studentUser := s.createUserViaHTTP(operator, "ss-student@example.com", "student")
	ownerToken := testutil.AccessTokenWithClaims(ownerUser.Id, map[string]any{
		"org": orgID, "roles": []string{"owner"}, "role": "owner",
	})
	outsiderToken := testutil.AccessTokenWithClaims(ownerUser.Id, map[string]any{
		"org": "22222222-2222-4222-8222-222222222222", "roles": []string{"owner"}, "role": "owner",
	})

	var school map[string]any
	resp := s.do(http.MethodPost, "/schools", ownerToken, map[string]any{"name": "SMA Persist", "code": "SP1"})
	resp.expect(t, http.StatusCreated)
	if err := json.Unmarshal(resp.body, &school); err != nil {
		t.Fatalf("decode school: %v", err)
	}
	schoolID := school["id"].(string)
	if s.count(`SELECT count(*) FROM school WHERE id = $1::uuid AND org_id = $2::uuid AND name = 'SMA Persist'`, schoolID, orgID) != 1 {
		t.Fatal("school not persisted")
	}
	// Org-scoped actor can now be restricted to this school.
	ownerToken = testutil.AccessTokenWithClaims(ownerUser.Id, map[string]any{
		"org": orgID, "roles": []string{"owner"}, "role": "owner", "schools": []string{schoolID},
	})
	s.do(http.MethodGet, "/schools/"+schoolID, outsiderToken, nil).expect(t, http.StatusNotFound)

	var cls map[string]any
	resp = s.do(http.MethodPost, "/classes", ownerToken, map[string]any{
		"school_id": schoolID, "name": "7A", "homeroom_teacher_id": ownerUser.Id,
	})
	resp.expect(t, http.StatusCreated)
	if err := json.Unmarshal(resp.body, &cls); err != nil {
		t.Fatalf("decode class: %v", err)
	}
	classID := cls["id"].(string)

	// Config registry seeded by migration + school override persisted.
	var configResp struct {
		Items []map[string]any `json:"items"`
	}
	resp = s.do(http.MethodGet, "/school-settings/config?school_id="+schoolID, ownerToken, nil)
	resp.expect(t, http.StatusOK)
	if err := json.Unmarshal(resp.body, &configResp); err != nil {
		t.Fatalf("decode config: %v", err)
	}
	foundVoice := false
	for _, item := range configResp.Items {
		if item["key"] == "attendance.voice_enabled" {
			foundVoice = true
			if item["value"] != false || item["scope"] != "default" {
				t.Fatalf("voice default = %v", item)
			}
		}
	}
	if !foundVoice {
		t.Fatal("seeded attendance.voice_enabled missing in postgres registry")
	}
	resp = s.do(http.MethodPut, "/school-settings/config/attendance.voice_enabled", ownerToken, map[string]any{
		"value": true, "scope": "school", "school_id": schoolID,
	})
	resp.expect(t, http.StatusOK)
	if s.count(`SELECT count(*) FROM settings WHERE key='attendance.voice_enabled' AND scope='school' AND school_id=$1::uuid AND value = 'true'::jsonb`, schoolID) != 1 {
		t.Fatal("school config override not persisted")
	}

	// Geofence school + class persisted.
	resp = s.do(http.MethodPut, "/school-settings/geofence/"+schoolID, ownerToken, map[string]any{
		"latitude": -6.2, "longitude": 106.8, "radius_m": 200,
	})
	resp.expect(t, http.StatusOK)
	resp = s.do(http.MethodPut, "/school-settings/classes/"+classID+"/geofence", ownerToken, map[string]any{
		"room_name": "Lab", "latitude": -6.21, "longitude": 106.81, "radius_m": 100,
	})
	resp.expect(t, http.StatusOK)
	if s.count(`SELECT count(*) FROM school WHERE id=$1::uuid AND latitude=-6.2 AND longitude=106.8 AND geofence_radius_m=200`, schoolID) != 1 {
		t.Fatal("school geofence not persisted")
	}
	if s.count(`SELECT count(*) FROM class WHERE id=$1::uuid AND room_name='Lab' AND geofence_radius_m=100`, classID) != 1 {
		t.Fatal("class geofence not persisted")
	}
	resp = s.do(http.MethodGet, "/school-settings/geofence/"+schoolID, ownerToken, nil)
	resp.expect(t, http.StatusOK)
	var geo struct {
		SchoolID string           `json:"school_id"`
		RadiusM  int              `json:"radius_m"`
		Classes  []map[string]any `json:"classes"`
	}
	if err := json.Unmarshal(resp.body, &geo); err != nil {
		t.Fatalf("decode geofence: %v", err)
	}
	if geo.SchoolID != schoolID || geo.RadiusM != 200 || len(geo.Classes) != 1 || geo.Classes[0]["room_name"] != "Lab" {
		t.Fatalf("geofence response = %+v", geo)
	}

	// Voice consent + guardian consent linked to a student's school.
	var vc map[string]any
	resp = s.do(http.MethodPost, "/school-settings/voice-consent/"+schoolID, ownerToken, map[string]any{"policy_version": "v1"})
	resp.expect(t, http.StatusCreated)
	if err := json.Unmarshal(resp.body, &vc); err != nil {
		t.Fatalf("decode voice consent: %v", err)
	}
	if vc["consented"] != true || vc["policy_version"] != "v1" {
		t.Fatalf("voice consent = %v", vc)
	}
	var studentResp platformv1.CreateStudentResponse
	s.do(http.MethodPost, "/students", operator, map[string]any{
		"user_id": studentUser.Id, "nis": "SS2027",
	}).expect(t, http.StatusCreated).into(t, &studentResp)
	if _, err := s.pool.Exec(context.Background(),
		`UPDATE students SET school_id=$1::uuid WHERE id=$2::uuid`, schoolID, studentResp.Student.Id); err != nil {
		t.Fatalf("link student school: %v", err)
	}
	resp = s.do(http.MethodPost, "/school-settings/consents", ownerToken, map[string]any{
		"consent_type": "parental_consent", "policy_version": "v2", "student_id": studentResp.Student.Id,
	})
	resp.expect(t, http.StatusOK)

	var overview struct {
		TotalRecords   int              `json:"total_records"`
		Records        []map[string]any `json:"records"`
		ActivePolicies []map[string]any `json:"active_policies"`
		Schools        []map[string]any `json:"schools"`
	}
	resp = s.do(http.MethodGet, "/school-settings/consent-overview?school_id="+schoolID, ownerToken, nil)
	resp.expect(t, http.StatusOK)
	if err := json.Unmarshal(resp.body, &overview); err != nil {
		t.Fatalf("decode consent overview: %v", err)
	}
	if overview.TotalRecords != 2 || len(overview.ActivePolicies) != 2 || len(overview.Schools) != 1 {
		t.Fatalf("consent overview = %+v", overview)
	}
	status := overview.Schools[0]
	if status["consented"] != true || status["policy_version"] != "v1" || status["record_count"].(float64) != 2 {
		t.Fatalf("consent school status = %v", status)
	}
	if s.count(`SELECT count(*) FROM consent WHERE org_id=$1::uuid AND school_id=$2::uuid AND consent_type='attendance_voice_policy'`, orgID, schoolID) != 1 {
		t.Fatal("voice consent not persisted")
	}
	if s.count(`SELECT count(*) FROM consent c JOIN students st ON st.id=c.student_id WHERE c.org_id=$1::uuid AND c.school_id IS NULL AND st.school_id=$2::uuid AND c.consent_type='parental_consent'`, orgID, schoolID) != 1 {
		t.Fatal("guardian consent not persisted/linked")
	}
}
