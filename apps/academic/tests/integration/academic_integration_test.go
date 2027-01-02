//go:build integration

package integration_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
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
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"

	academicv1 "github.com/edulink/academic/gen/academic/v1"
	"github.com/edulink/academic/internal/conf"
	academicsbiz "github.com/edulink/academic/internal/feature/academics/biz"
	academicsdata "github.com/edulink/academic/internal/feature/academics/data"
	academicsservice "github.com/edulink/academic/internal/feature/academics/service"
	assessmentsbiz "github.com/edulink/academic/internal/feature/assessments/biz"
	assessmentsdata "github.com/edulink/academic/internal/feature/assessments/data"
	assessmentsservice "github.com/edulink/academic/internal/feature/assessments/service"
	assignmentsbiz "github.com/edulink/academic/internal/feature/assignments/biz"
	assignmentsdata "github.com/edulink/academic/internal/feature/assignments/data"
	assignmentsservice "github.com/edulink/academic/internal/feature/assignments/service"
	attendancebiz "github.com/edulink/academic/internal/feature/attendance/biz"
	attendancedata "github.com/edulink/academic/internal/feature/attendance/data"
	attendanceservice "github.com/edulink/academic/internal/feature/attendance/service"
	"github.com/edulink/academic/internal/integration"
	"github.com/edulink/academic/internal/server"
	"github.com/edulink/academic/internal/shared/authctx"
	"github.com/edulink/academic/tests/testutil"
)

func databaseURL() string {
	if v := strings.TrimSpace(os.Getenv("ACADEMIC_E2E_DATABASE_URL")); v != "" {
		return v
	}
	return "postgres://academic:academic@127.0.0.1:5439/edulink_academic?sslmode=disable"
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
	storage   integration.Storage
	platform  *testutil.FakePlatform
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
	if _, err := pool.Exec(ctx, `TRUNCATE exc, sync, ahist, afile, chk, att, ses, roll, curr, year, term, subj, cls, teach, slot, exam, grade, card, task, work, mat, file, vid CASCADE`); err != nil {
		pool.Close()
		t.Fatalf("truncate tables: %v", err)
	}

	cfg := conf.Default()
	cfg.Auth.JWTSecret = testutil.Secret
	cfg.Auth.JWTIssuer = "edulink"
	cfg.Integration.DefaultSchoolID = testutil.SchoolID
	cfg.Integration.DefaultSchoolName = "SMA Demo"
	cfg.Integration.Timezone = "Asia/Jakarta"
	cfg.Integration.PublicBaseURL = "http://academic.test"
	cfg.Integration.FrontendURL = "http://app.test"
	cfg.Integration.Subdomain = "demo"
	cfg.Server.Timeout = conf.Duration{Duration: 10 * time.Second}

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

	acadRepo := academicsdata.NewPostgresRepository(pool)
	asmRepo := assessmentsdata.NewPostgresRepository(pool)
	asgRepo := assignmentsdata.NewPostgresRepository(pool)
	attRepo := attendancedata.NewPostgresRepository(pool)
	platform := testutil.NewFakePlatform()
	storage := integration.NewMemoryStorage()
	thresholds := integration.NewResolver(cfg.Academic, platform)

	acadUC := academicsbiz.NewUsecase(acadRepo, cfg.Academic, academicsbiz.Settings{
		DefaultSchoolID:   cfg.Integration.DefaultSchoolID,
		DefaultSchoolName: cfg.Integration.DefaultSchoolName,
		Timezone:          cfg.Integration.Timezone,
	}, platform, thresholds)
	asmUC := assessmentsbiz.NewUsecase(asmRepo, cfg.Academic, assessmentsbiz.Settings{
		DefaultSchoolID:   cfg.Integration.DefaultSchoolID,
		DefaultSchoolName: cfg.Integration.DefaultSchoolName,
		PublicBaseURL:     cfg.Integration.PublicBaseURL,
	}, platform, thresholds, storage)
	asgUC := assignmentsbiz.NewUsecase(asgRepo, cfg.Academic, assignmentsbiz.Settings{
		PublicBaseURL: cfg.Integration.PublicBaseURL,
		FrontendURL:   cfg.Integration.FrontendURL,
		Subdomain:     cfg.Integration.Subdomain,
	}, platform, thresholds, storage)
	attUC := attendancebiz.NewUsecase(attRepo, cfg.Academic, attendancebiz.Settings{
		PublicBaseURL: cfg.Integration.PublicBaseURL,
		Timezone:      cfg.Integration.Timezone,
	}, platform, storage)

	acadSvc := academicsservice.New(acadUC, logger)
	asmSvc := assessmentsservice.New(asmUC, logger)
	asgSvc := assignmentsservice.New(asgUC, logger)
	attSvc := attendanceservice.New(attUC, logger)

	registerHTTP := func(r *khttp.Router) {
		acadSvc.RegisterHTTP(r)
		asmSvc.RegisterHTTP(r)
		asgSvc.RegisterHTTP(r)
		attSvc.RegisterHTTP(r)
	}
	registerGRPC := func(s *kgrpc.Server) {
		acadSvc.RegisterGRPC(s)
		asmSvc.RegisterGRPC(s)
		asgSvc.RegisterGRPC(s)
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

	root := context.Background()
	httpDone := make(chan error, 1)
	grpcDone := make(chan error, 1)
	go func() { httpDone <- httpSrv.Start(root) }()
	go func() { grpcDone <- grpcSrv.Start(root) }()

	dialCtx, cancel := context.WithTimeout(root, 5*time.Second)
	defer cancel()
	grpcConn, err := grpc.DialContext(dialCtx, grpcLn.Addr().String(),
		grpc.WithTransportCredentials(insecure.NewCredentials()),
		grpc.WithBlock(),
	)
	if err != nil {
		_ = httpSrv.Stop(root)
		_ = grpcSrv.Stop(root)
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
		storage:   storage,
		platform:  platform,
	}

	t.Cleanup(func() {
		_ = grpcConn.Close()
		stopCtx, stopCancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer stopCancel()
		_ = httpSrv.Stop(stopCtx)
		_ = grpcSrv.Stop(stopCtx)
		select {
		case <-httpDone:
		case <-time.After(time.Second):
		}
		select {
		case <-grpcDone:
		case <-time.After(time.Second):
		}
		pool.Close()
	})
	return s
}

type response struct {
	status int
	body   []byte
}

func (s *integrationStack) do(method, path, token string, body any) response {
	s.t.Helper()
	var reader io.Reader
	switch raw := body.(type) {
	case nil:
	case string:
		reader = bytes.NewBufferString(raw)
	default:
		encoded, err := json.Marshal(raw)
		if err != nil {
			s.t.Fatalf("marshal request body: %v", err)
		}
		reader = bytes.NewReader(encoded)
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
		s.t.Fatalf("read response body: %v", err)
	}
	return response{status: resp.StatusCode, body: raw}
}

func (r response) decode(t *testing.T, msg proto.Message) {
	t.Helper()
	if len(r.body) == 0 {
		t.Fatalf("empty response body (status %d)", r.status)
	}
	if err := protojson.Unmarshal(r.body, msg); err != nil {
		t.Fatalf("decode protojson (status %d): %v\nbody: %s", r.status, err, r.body)
	}
}

func (s *integrationStack) requireStatus(r response, want int) response {
	s.t.Helper()
	if r.status != want {
		s.t.Fatalf("status = %d, want %d\nbody: %s", r.status, want, r.body)
	}
	return r
}

func (s *integrationStack) requireError(r response, wantStatus int, wantReason string) {
	s.t.Helper()
	if r.status != wantStatus {
		s.t.Fatalf("status = %d, want %d\nbody: %s", r.status, wantStatus, r.body)
	}
	var body map[string]any
	if err := json.Unmarshal(r.body, &body); err != nil {
		s.t.Fatalf("decode error body: %v\n%s", err, r.body)
	}
	if wantReason != "" && body["reason"] != wantReason {
		s.t.Fatalf("reason = %v, want %q\nbody: %s", body["reason"], wantReason, r.body)
	}
}

func (s *integrationStack) grpcCall(token, method string, req, resp proto.Message) error {
	s.t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if token != "" {
		ctx = metadata.AppendToOutgoingContext(ctx, "authorization", "Bearer "+token)
	}
	return s.conn.Invoke(ctx, method, req, resp)
}

func (s *integrationStack) count(query string, args ...any) int {
	s.t.Helper()
	var n int
	if err := s.pool.QueryRow(context.Background(), query, args...).Scan(&n); err != nil {
		s.t.Fatalf("count query %q: %v", query, err)
	}
	return n
}

func grpcMethod(service, method string) string {
	return fmt.Sprintf("/edulink.academic.v1.%s/%s", service, method)
}

func TestAcademicServiceIntegration(t *testing.T) {
	s := newIntegrationStack(t)
	ctx := context.Background()
	owner := testutil.OwnerToken()
	teacher := testutil.TeacherToken()
	student := testutil.StudentToken()

	// Health and auth gate.
	resp, err := s.client.Get(s.healthURL)
	if err != nil {
		t.Fatalf("health: %v", err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("health status = %d", resp.StatusCode)
	}
	s.requireError(s.do(http.MethodGet, "/curricula", "", nil), http.StatusUnauthorized, "UNAUTHORIZED")

	// Curricula are seeded by the usecase on first read.
	curResp := s.requireStatus(s.do(http.MethodGet, "/curricula", teacher, nil), http.StatusOK)
	var curricula academicv1.ListCurriculaResponse
	curResp.decode(t, &curricula)
	if len(curricula.GetItems()) < 8 {
		t.Fatalf("curricula = %d", len(curricula.GetItems()))
	}

	// Academic period creates years + terms.
	periodResp := s.requireStatus(s.do(http.MethodPost, "/academic-years/period", owner, map[string]any{
		"school_id":       testutil.SchoolID,
		"start_date":      "2026-07-01",
		"end_date":        "2027-06-30",
		"curriculum_code": "MERDEKA-SMA",
		"auto_years":      2,
		"make_active":     true,
	}), http.StatusCreated)
	var period academicv1.CreateAcademicYearPeriodResponse
	periodResp.decode(t, &period)
	if len(period.GetItems()) != 2 {
		t.Fatalf("period years = %d", len(period.GetItems()))
	}
	year := period.GetItems()[0]
	secondYear := period.GetItems()[1]

	semsResp := s.requireStatus(s.do(http.MethodGet, "/semesters?academic_year_id="+year.GetId(), teacher, nil), http.StatusOK)
	var sems academicv1.ListSemestersResponse
	semsResp.decode(t, &sems)
	if len(sems.GetItems()) != 2 {
		t.Fatalf("semesters = %d", len(sems.GetItems()))
	}

	// Context resolves active year.
	ctxResp := s.requireStatus(s.do(http.MethodGet, "/academic/context", teacher, nil), http.StatusOK)
	var actx academicv1.GetAcademicContextResponse
	ctxResp.decode(t, &actx)
	if actx.GetContext().GetAcademicYearId() != year.GetId() || actx.GetContext().GetAcademicYearName() != "2026/2027" {
		t.Fatalf("context = %+v", actx.GetContext())
	}

	// Subjects (HTTP + gRPC).
	subjResp := s.requireStatus(s.do(http.MethodPost, "/subjects", teacher, map[string]any{
		"code": "MTK", "name": "Matematika",
	}), http.StatusCreated)
	var mathSubj academicv1.CreateSubjectResponse
	subjResp.decode(t, &mathSubj)
	subj2Resp := s.requireStatus(s.do(http.MethodPost, "/subjects", owner, map[string]any{
		"code": "FIS", "name": "Fisika",
	}), http.StatusCreated)
	var physSubj academicv1.CreateSubjectResponse
	subj2Resp.decode(t, &physSubj)
	var gSubj academicv1.CreateSubjectResponse
	if err := s.grpcCall(owner, grpcMethod("AcademicsService", "CreateSubject"), &academicv1.CreateSubjectRequest{
		Code: "KIM", Name: "Kimia",
	}, &gSubj); err != nil {
		t.Fatalf("grpc create subject: %v", err)
	}
	s.requireError(s.do(http.MethodPost, "/subjects", owner, map[string]any{
		"code": "mtk", "name": "Duplikat",
	}), http.StatusConflict, "CONFLICT")

	// Classes, class-subject, copy structure, timetable.
	classResp := s.requireStatus(s.do(http.MethodPost, "/classes", owner, map[string]any{
		"school_id": testutil.SchoolID, "academic_year_id": year.GetId(),
		"name": "X IPA 1", "homeroom_teacher_id": testutil.TeacherID,
	}), http.StatusCreated)
	var classOut academicv1.CreateClassResponse
	classResp.decode(t, &classOut)
	classID := classOut.GetItem().GetId()

	for _, subjectID := range []string{mathSubj.GetItem().GetId(), physSubj.GetItem().GetId()} {
		s.requireStatus(s.do(http.MethodPost, "/classes/"+classID+"/subjects", owner, map[string]any{
			"subject_id": subjectID, "teacher_id": testutil.TeacherID, "weekly_hours": 4,
		}), http.StatusOK)
	}
	copyResp := s.requireStatus(s.do(http.MethodPost, "/classes/copy", owner, map[string]any{
		"school_id": testutil.SchoolID, "from_academic_year_id": year.GetId(), "to_academic_year_id": secondYear.GetId(),
	}), http.StatusCreated)
	var copied academicv1.CopyClassStructureResponse
	copyResp.decode(t, &copied)
	if copied.GetCopied() != 1 {
		t.Fatalf("copied classes = %d", copied.GetCopied())
	}

	slotResp := s.requireStatus(s.do(http.MethodPost, "/timetable-slots", owner, map[string]any{
		"class_id": classID, "subject_id": mathSubj.GetItem().GetId(), "teacher_id": testutil.TeacherID,
		"day_of_week": 0, "start_time": "07:00", "end_time": "08:00", "room": "R1",
		"semester_id": sems.GetItems()[0].GetId(),
	}), http.StatusCreated)
	var slot academicv1.CreateTimetableSlotResponse
	slotResp.decode(t, &slot)
	s.requireError(s.do(http.MethodPost, "/timetable-slots", owner, map[string]any{
		"class_id": classID, "subject_id": mathSubj.GetItem().GetId(),
		"day_of_week": 0, "start_time": "07:30", "end_time": "08:30",
	}), http.StatusConflict, "CONFLICT")

	if got := s.count(`SELECT count(*) FROM year WHERE org_id=$1::uuid`, testutil.OrgID); got != 2 {
		t.Fatalf("year rows = %d", got)
	}
	if got := s.count(`SELECT count(*) FROM term WHERE year_id=$1::uuid`, year.GetId()); got != 2 {
		t.Fatalf("term rows = %d", got)
	}
	if got := s.count(`SELECT count(*) FROM cls WHERE year_id=$1::uuid`, secondYear.GetId()); got != 1 {
		t.Fatalf("copied class rows = %d", got)
	}

	// Assessments, grades, remedial, report card, PDF, analytics, export.
	mathAssessResp := s.requireStatus(s.do(http.MethodPost, "/assessments", teacher, map[string]any{
		"class_id": classID, "subject_id": mathSubj.GetItem().GetId(), "title": "UH 1 Matematika", "category": "daily",
	}), http.StatusCreated)
	var mathAssess academicv1.CreateAssessmentResponse
	mathAssessResp.decode(t, &mathAssess)
	physAssessResp := s.requireStatus(s.do(http.MethodPost, "/assessments", teacher, map[string]any{
		"class_id": classID, "subject_id": physSubj.GetItem().GetId(), "title": "UH 1 Fisika", "category": "daily",
	}), http.StatusCreated)
	var physAssess academicv1.CreateAssessmentResponse
	physAssessResp.decode(t, &physAssess)

	mathID := mathAssess.GetItem().GetId()
	physID := physAssess.GetItem().GetId()
	batchResp := s.requireStatus(s.do(http.MethodPost, "/assessments/"+mathID+"/grades", teacher, map[string]any{
		"entries": []map[string]any{
			{"student_id": testutil.StudentID, "score": 85.04, "comment": "bagus"},
			{"student_id": testutil.OtherStudentID, "score": 90},
		},
	}), http.StatusOK)
	var batch academicv1.RecordGradesResponse
	batchResp.decode(t, &batch)
	if batch.GetSaved() != 2 {
		t.Fatalf("saved grades = %d", batch.GetSaved())
	}
	s.requireStatus(s.do(http.MethodPut, "/assessments/"+physID+"/grades/"+testutil.StudentID, teacher, map[string]any{
		"score": 70,
	}), http.StatusOK)

	remResp := s.requireStatus(s.do(http.MethodPost, "/assessments/"+mathID+"/remedial", owner, map[string]any{
		"title": "Remedial UH 1",
	}), http.StatusCreated)
	var rem academicv1.CreateRemedialResponse
	remResp.decode(t, &rem)
	if rem.GetItem().GetParentAssessmentId() != mathID {
		t.Fatalf("remedial = %+v", rem.GetItem())
	}
	s.requireError(s.do(http.MethodPost, "/assessments/"+mathID+"/remedial", owner, map[string]any{}), http.StatusConflict, "CONFLICT")

	genResp := s.requireStatus(s.do(http.MethodPost, "/report-cards/generate", owner, map[string]any{
		"school_id": testutil.SchoolID, "student_id": testutil.StudentID, "academic_year_id": year.GetId(),
	}), http.StatusCreated)
	var gen academicv1.GenerateReportCardResponse
	genResp.decode(t, &gen)
	rc := gen.GetItem()
	if rc.GetStatus() == "blocked" {
		t.Fatalf("report blocked: %s", rc.GetPayloadJson())
	}
	pubResp := s.requireStatus(s.do(http.MethodPost, "/report-cards/"+rc.GetId()+"/publish", owner, map[string]any{}), http.StatusOK)
	var pub academicv1.PublishReportCardResponse
	pubResp.decode(t, &pub)
	if pub.GetItem().GetStatus() != "published" || pub.GetItem().GetPublishedAt() == "" {
		t.Fatalf("published = %+v", pub.GetItem())
	}
	pdfResp := s.requireStatus(s.do(http.MethodPost, "/report-cards/"+rc.GetId()+"/pdf", teacher, map[string]any{}), http.StatusOK)
	var pdf academicv1.GenerateReportCardPdfResponse
	pdfResp.decode(t, &pdf)
	if pdf.GetUrl() == "" {
		t.Fatal("empty pdf url")
	}
	if ok, err := s.storage.Exists(ctx, "reports/"+rc.GetId()+".pdf"); err != nil || !ok {
		t.Fatalf("pdf storage ok=%v err=%v", ok, err)
	}
	// Student narrowed listing.
	ownResp := s.requireStatus(s.do(http.MethodGet, "/report-cards", student, nil), http.StatusOK)
	var ownCards academicv1.ListReportCardsResponse
	ownResp.decode(t, &ownCards)
	if len(ownCards.GetItems()) != 1 || ownCards.GetItems()[0].GetStudentId() != testutil.StudentID {
		t.Fatalf("student report cards = %+v", ownCards.GetItems())
	}
	anResp := s.requireStatus(s.do(http.MethodGet, "/students/"+testutil.StudentID+"/analytics", owner, nil), http.StatusOK)
	var an academicv1.StudentAnalyticsResponse
	anResp.decode(t, &an)
	if !strings.Contains(an.GetJson(), `"fullName":"Budi Santoso"`) && !strings.Contains(an.GetJson(), `"fullName": "Budi Santoso"`) {
		t.Fatalf("analytics json = %s", an.GetJson())
	}
	expResp := s.requireStatus(s.do(http.MethodGet, "/schools/"+testutil.SchoolID+"/export", owner, nil), http.StatusOK)
	var exp academicv1.ExportSchoolDataResponse
	expResp.decode(t, &exp)
	if !strings.Contains(exp.GetJson(), testutil.SchoolID) || !strings.Contains(exp.GetJson(), "X IPA 1") {
		t.Fatalf("export json = %s", exp.GetJson())
	}

	// Persistence checks for assessment tables.
	if got := s.count(`SELECT count(*) FROM exam WHERE class_id=$1::uuid`, classID); got != 3 {
		t.Fatalf("exam rows = %d", got)
	}
	if got := s.count(`SELECT count(*) FROM grade WHERE org_id=$1::uuid`, testutil.OrgID); got != 3 {
		t.Fatalf("grade rows = %d", got)
	}
	if got := s.count(`SELECT count(*) FROM card WHERE org_id=$1::uuid`, testutil.OrgID); got != 1 {
		t.Fatalf("card rows = %d", got)
	}

	// Assignments, submissions, grading.
	asgResp := s.requireStatus(s.do(http.MethodPost, "/assignments", teacher, map[string]any{
		"class_id": classID, "subject_id": mathSubj.GetItem().GetId(), "title": "Tugas 1",
		"description": "  kerjakan  ", "due_at": "2026-12-01T08:00:00+07:00", "max_score": 100,
	}), http.StatusCreated)
	var asg academicv1.CreateAssignmentResponse
	asgResp.decode(t, &asg)
	assignmentID := asg.GetItem().GetId()
	if asg.GetItem().GetDescription() != "kerjakan" || asg.GetItem().GetTeacherId() != testutil.TeacherID {
		t.Fatalf("assignment = %+v", asg.GetItem())
	}

	rowsResp := s.requireStatus(s.do(http.MethodGet, "/students/"+testutil.StudentID+"/assignments?class_id="+classID, student, nil), http.StatusOK)
	var rows academicv1.ListStudentAssignmentsResponse
	rowsResp.decode(t, &rows)
	if len(rows.GetItems()) != 1 {
		t.Fatalf("student assignment rows = %+v", rows.GetItems())
	}
	subResp := s.requireStatus(s.do(http.MethodPost, "/assignments/"+assignmentID+"/submit", student, map[string]any{
		"content": "jawaban pertama",
	}), http.StatusCreated)
	var sub academicv1.SubmitAssignmentResponse
	subResp.decode(t, &sub)
	if !sub.GetItem().GetLate() || sub.GetItem().GetStudentName() != "Budi Santoso" {
		t.Fatalf("submission = %+v", sub.GetItem())
	}
	gradeResp := s.requireStatus(s.do(http.MethodPut, "/submissions/"+sub.GetItem().GetId()+"/grade", teacher, map[string]any{
		"score": 89.96, "feedback": "  baik  ",
	}), http.StatusOK)
	var graded academicv1.GradeSubmissionResponse
	gradeResp.decode(t, &graded)
	if graded.GetItem().GetScore() != 90 || graded.GetItem().GetGradedAt() == "" {
		t.Fatalf("graded submission = %+v", graded.GetItem())
	}
	s.requireError(s.do(http.MethodPost, "/assignments/"+assignmentID+"/submit", student, map[string]any{
		"content": "ubah",
	}), http.StatusConflict, "CONFLICT")
	myResp := s.requireStatus(s.do(http.MethodGet, "/my-submissions?assignment_id="+assignmentID, student, nil), http.StatusOK)
	var mine academicv1.ListMySubmissionsResponse
	myResp.decode(t, &mine)
	if len(mine.GetItems()) != 1 || mine.GetItems()[0].GetScore() != 90 {
		t.Fatalf("my submissions = %+v", mine.GetItems())
	}

	// Materials with storage-backed attachments.
	materialKey := "materials/0123456789abcdef0123456789abcdef.pdf"
	if err := s.storage.Put(ctx, materialKey, []byte("isi"), "application/pdf"); err != nil {
		t.Fatalf("put storage: %v", err)
	}
	matResp := s.requireStatus(s.do(http.MethodPost, "/materials", teacher, map[string]any{
		"class_id": classID, "subject_id": mathSubj.GetItem().GetId(), "title": "Materi 1",
		"description": "  catatan  ",
		"attachments": []map[string]any{
			{"key": materialKey, "name": " modul.pdf ", "mime": " Application/PDF ", "size": 1024},
		},
	}), http.StatusCreated)
	var mat academicv1.CreateMaterialResponse
	matResp.decode(t, &mat)
	if mat.GetItem().GetDescription() != "catatan" || len(mat.GetItem().GetAttachments()) != 1 ||
		mat.GetItem().GetAttachments()[0].GetUrl() != "http://academic.test/media/object/"+materialKey {
		t.Fatalf("material = %+v", mat.GetItem())
	}
	// Second material without attachments, linked to a video seeded directly in SQL.
	videoID := "55555555-5555-4555-8555-555555555551"
	_, err = s.pool.Exec(ctx, `INSERT INTO vid
		(id, org_id, school_id, class_id, subject_id, teacher_id, title, description,
		 original_filename, source_mime, source_key, status, thumbnail_key, renditions, segment_seconds, created_at, updated_at)
		VALUES ($1::uuid,$2::uuid,$3::uuid,$4::uuid,$5::uuid,$6::uuid,'Video Siap','desk',
		 'video.mp4','video/mp4',$7,'ready',$8,
		 '[{"name":"720p","width":1280,"height":720,"bandwidth":2000000,"playlist":"720p/index.m3u8"}]'::jsonb,6,now(),now())`,
		videoID, testutil.OrgID, testutil.SchoolID, classID, mathSubj.GetItem().GetId(), testutil.TeacherID,
		"videos/"+testutil.OrgID+"/"+videoID+"/source.mp4", "videos/"+testutil.OrgID+"/"+videoID+"/thumb.jpg")
	if err != nil {
		t.Fatalf("insert video: %v", err)
	}
	vidMatResp := s.requireStatus(s.do(http.MethodPost, "/materials", teacher, map[string]any{
		"class_id": classID, "subject_id": mathSubj.GetItem().GetId(), "title": "Materi Video", "video_id": videoID,
	}), http.StatusCreated)
	var vidMat academicv1.CreateMaterialResponse
	vidMatResp.decode(t, &vidMat)

	videoResp := s.requireStatus(s.do(http.MethodGet, "/learning-videos/"+videoID, student, nil), http.StatusOK)
	var video academicv1.GetLearningVideoResponse
	videoResp.decode(t, &video)
	stream := "http://academic.test/media/t/demo/videos/" + videoID
	if video.GetVideo().GetHlsUrl() != stream+"/master.m3u8" ||
		video.GetVideo().GetMp4Url() != stream+"/source" ||
		video.GetVideo().GetThumbnailUrl() != stream+"/thumb.jpg" ||
		len(video.GetVideo().GetRenditions()) != 1 ||
		video.GetVideo().GetRenditions()[0].GetPlaylistUrl() != stream+"/720p/index.m3u8" {
		t.Fatalf("video = %+v", video.GetVideo())
	}
	videosResp := s.requireStatus(s.do(http.MethodGet, "/learning-videos?class_id="+classID+"&status=ready", teacher, nil), http.StatusOK)
	var videos academicv1.ListLearningVideosResponse
	videosResp.decode(t, &videos)
	if len(videos.GetItems()) != 1 {
		t.Fatalf("videos = %+v", videos.GetItems())
	}
	updVideoResp := s.requireStatus(s.do(http.MethodPut, "/learning-videos/"+videoID, teacher, map[string]any{
		"title": "  Video Baru  ", "description": "  baru  ",
	}), http.StatusOK)
	var updVideo academicv1.UpdateLearningVideoResponse
	updVideoResp.decode(t, &updVideo)
	if updVideo.GetVideo().GetTitle() != "Video Baru" || updVideo.GetVideo().GetDescription() != "baru" {
		t.Fatalf("updated video = %+v", updVideo.GetVideo())
	}

	// Deleting the video clears material references and removes the row.
	delVideoResp := s.requireStatus(s.do(http.MethodDelete, "/learning-videos/"+videoID, teacher, nil), http.StatusOK)
	var delVideo academicv1.DeleteLearningVideoResponse
	delVideoResp.decode(t, &delVideo)
	if !delVideo.GetOk() {
		t.Fatal("delete video returned false")
	}
	if got := s.count(`SELECT count(*) FROM vid WHERE id=$1::uuid`, videoID); got != 0 {
		t.Fatalf("vid rows after delete = %d", got)
	}
	var linkedVideoID string
	if err := s.pool.QueryRow(ctx, `SELECT COALESCE(video_id::text,'') FROM mat WHERE id=$1::uuid`, vidMat.GetItem().GetId()).Scan(&linkedVideoID); err != nil {
		t.Fatalf("query material video link: %v", err)
	}
	if linkedVideoID != "" {
		t.Fatalf("material video_id not cleared: %s", linkedVideoID)
	}

	// Deleting material removes its attachment rows and stored object.
	s.requireStatus(s.do(http.MethodDelete, "/materials/"+mat.GetItem().GetId(), teacher, nil), http.StatusOK)
	if ok, err := s.storage.Exists(ctx, materialKey); err != nil || ok {
		t.Fatalf("material storage not deleted ok=%v err=%v", ok, err)
	}
	if got := s.count(`SELECT count(*) FROM file WHERE org_id=$1::uuid`, testutil.OrgID); got != 0 {
		t.Fatalf("file rows = %d", got)
	}

	// Persistence checks for assignment tables.
	if got := s.count(`SELECT count(*) FROM task WHERE class_id=$1::uuid`, classID); got != 1 {
		t.Fatalf("task rows = %d", got)
	}
	if got := s.count(`SELECT count(*) FROM work WHERE org_id=$1::uuid`, testutil.OrgID); got != 1 {
		t.Fatalf("work rows = %d", got)
	}
	if got := s.count(`SELECT count(*) FROM mat WHERE class_id=$1::uuid`, classID); got != 1 {
		t.Fatalf("mat rows = %d", got)
	}

	// Deleting the class cascades through all dependent tables.
	s.requireStatus(s.do(http.MethodDelete, "/classes/"+classID, owner, nil), http.StatusOK)
	for _, q := range []struct {
		name string
		sql  string
		args []any
	}{
		{"cls", `SELECT count(*) FROM cls WHERE id=$1::uuid`, []any{classID}},
		{"teach", `SELECT count(*) FROM teach WHERE class_id=$1::uuid`, []any{classID}},
		{"slot", `SELECT count(*) FROM slot WHERE class_id=$1::uuid`, []any{classID}},
		{"exam", `SELECT count(*) FROM exam WHERE class_id=$1::uuid`, []any{classID}},
		{"grade", `SELECT count(*) FROM grade WHERE org_id=$1::uuid`, []any{testutil.OrgID}},
		{"task", `SELECT count(*) FROM task WHERE class_id=$1::uuid`, []any{classID}},
		{"work", `SELECT count(*) FROM work WHERE org_id=$1::uuid`, []any{testutil.OrgID}},
		{"mat", `SELECT count(*) FROM mat WHERE class_id=$1::uuid`, []any{classID}},
		{"vid", `SELECT count(*) FROM vid WHERE class_id=$1::uuid`, []any{classID}},
	} {
		got := s.count(q.sql, q.args...)
		if got != 0 {
			t.Fatalf("%s rows after class delete = %d", q.name, got)
		}
	}

	// gRPC parity against PostgreSQL-backed repositories.
	var gContext academicv1.GetAcademicContextResponse
	if err := s.grpcCall(teacher, grpcMethod("AcademicsService", "GetAcademicContext"), &academicv1.GetAcademicContextRequest{}, &gContext); err != nil {
		t.Fatalf("grpc context: %v", err)
	}
	if gContext.GetContext().GetSchoolId() != testutil.SchoolID {
		t.Fatalf("grpc context = %+v", gContext.GetContext())
	}
	var gSubjects academicv1.ListSubjectsResponse
	if err := s.grpcCall(teacher, grpcMethod("AcademicsService", "ListSubjects"), &academicv1.ListSubjectsRequest{}, &gSubjects); err != nil {
		t.Fatalf("grpc subjects: %v", err)
	}
	if len(gSubjects.GetItems()) != 3 {
		t.Fatalf("grpc subjects = %d", len(gSubjects.GetItems()))
	}
	var gCards academicv1.ListReportCardsResponse
	if err := s.grpcCall(student, grpcMethod("AssessmentsService", "ListReportCards"), &academicv1.ListReportCardsRequest{}, &gCards); err != nil {
		t.Fatalf("grpc report cards: %v", err)
	}
	if len(gCards.GetItems()) != 1 || gCards.GetItems()[0].GetStatus() != "published" {
		t.Fatalf("grpc report cards = %+v", gCards.GetItems())
	}
	err = s.grpcCall(teacher, grpcMethod("AcademicsService", "CreateSubject"), &academicv1.CreateSubjectRequest{
		Code: "MTK", Name: "Duplikat",
	}, &academicv1.CreateSubjectResponse{})
	if status.Code(err) != codes.AlreadyExists {
		t.Fatalf("grpc duplicate subject code = %s (%v)", status.Code(err), err)
	}
	var gAssignments academicv1.ListAssignmentsResponse
	if err := s.grpcCall(teacher, grpcMethod("AssignmentsService", "ListAssignments"), &academicv1.ListAssignmentsRequest{}, &gAssignments); err != nil {
		t.Fatalf("grpc assignments: %v", err)
	}
	if len(gAssignments.GetItems()) != 0 {
		t.Fatalf("grpc assignments after class delete = %d", len(gAssignments.GetItems()))
	}
}

func TestAcademicsCrudRoutesIntegration(t *testing.T) {
	s := newIntegrationStack(t)
	owner := testutil.OwnerToken()
	teacher := testutil.TeacherToken()
	student := testutil.StudentToken()

	// Period, period update, semesters, year listing and activation.
	periodResp := s.requireStatus(s.do(http.MethodPost, "/academic-years/period", owner, map[string]any{
		"school_id": testutil.SchoolID, "start_date": "2026-07-01", "end_date": "2027-06-30",
		"curriculum_code": "MERDEKA-SMA", "auto_years": 1, "make_active": true,
	}), http.StatusCreated)
	var period academicv1.CreateAcademicYearPeriodResponse
	periodResp.decode(t, &period)
	year := period.GetItems()[0]

	updPeriod := s.requireStatus(s.do(http.MethodPut, "/academic-years/"+year.GetId()+"/period", owner, map[string]any{
		"start_date": "2026-07-05", "end_date": "2027-06-25", "curriculum_code": "MERDEKA-SMA", "force": true,
	}), http.StatusOK)
	var upd academicv1.UpdateAcademicYearPeriodResponse
	updPeriod.decode(t, &upd)
	if upd.GetItem().GetStartDate() != "2026-07-05" || upd.GetItem().GetEndDate() != "2027-06-25" {
		t.Fatalf("updated period = %+v", upd.GetItem())
	}
	s.requireError(s.do(http.MethodPut, "/academic-years/"+year.GetId()+"/period", owner, map[string]any{
		"start_date": "2026-07-05", "end_date": "2027-06-25",
	}), http.StatusPreconditionFailed, "PRECONDITION_FAILED")

	extraSem := s.requireStatus(s.do(http.MethodPost, "/semesters", owner, map[string]any{
		"academic_year_id": year.GetId(), "name": "Pendek", "is_active": true,
	}), http.StatusCreated)
	var extra academicv1.CreateSemesterResponse
	extraSem.decode(t, &extra)
	if !extra.GetItem().GetIsActive() {
		t.Fatalf("created semester = %+v", extra.GetItem())
	}
	s.requireError(s.do(http.MethodPost, "/semesters", owner, map[string]any{
		"academic_year_id": year.GetId(), "name": "Pendek",
	}), http.StatusConflict, "CONFLICT")
	semsResp := s.requireStatus(s.do(http.MethodGet, "/semesters?academic_year_id="+year.GetId(), teacher, nil), http.StatusOK)
	var sems academicv1.ListSemestersResponse
	semsResp.decode(t, &sems)
	activeCount := 0
	for _, sem := range sems.GetItems() {
		if sem.GetIsActive() {
			activeCount++
		}
	}
	if len(sems.GetItems()) != 3 || activeCount != 1 {
		t.Fatalf("semesters = %+v", sems.GetItems())
	}

	otherYearResp := s.requireStatus(s.do(http.MethodPost, "/academic-years", owner, map[string]any{
		"school_id": testutil.SchoolID, "name": "2027/2028",
	}), http.StatusCreated)
	var otherYear academicv1.CreateAcademicYearResponse
	otherYearResp.decode(t, &otherYear)
	s.requireError(s.do(http.MethodPost, "/academic-years", owner, map[string]any{
		"school_id": testutil.SchoolID, "name": "2027/2028",
	}), http.StatusConflict, "CONFLICT")
	s.requireStatus(s.do(http.MethodPost, "/academic-years/"+otherYear.GetItem().GetId()+"/activate", owner, map[string]any{}), http.StatusOK)
	yearsResp := s.requireStatus(s.do(http.MethodGet, "/academic-years?school_id="+testutil.SchoolID, owner, nil), http.StatusOK)
	var years academicv1.ListAcademicYearsResponse
	yearsResp.decode(t, &years)
	if len(years.GetItems()) != 2 {
		t.Fatalf("years = %d", len(years.GetItems()))
	}

	// Subject create + update + list.
	subjResp := s.requireStatus(s.do(http.MethodPost, "/subjects", teacher, map[string]any{
		"code": "MTK", "name": "Matematika",
	}), http.StatusCreated)
	var subj academicv1.CreateSubjectResponse
	subjResp.decode(t, &subj)
	s.requireStatus(s.do(http.MethodPut, "/subjects/"+subj.GetItem().GetId(), teacher, map[string]any{
		"name": "Matematika Lanjut", "is_active": false,
	}), http.StatusOK)
	s.requireStatus(s.do(http.MethodPut, "/subjects/"+subj.GetItem().GetId(), owner, map[string]any{
		"name": "Matematika Lanjut", "is_active": true,
	}), http.StatusOK)
	subjectsResp := s.requireStatus(s.do(http.MethodGet, "/subjects", student, nil), http.StatusOK)
	var subjects academicv1.ListSubjectsResponse
	subjectsResp.decode(t, &subjects)
	if len(subjects.GetItems()) != 1 || subjects.GetItems()[0].GetName() != "Matematika Lanjut" || !subjects.GetItems()[0].GetIsActive() {
		t.Fatalf("subjects = %+v", subjects.GetItems())
	}

	// Classes create/detail/update/list/conflict.
	classResp := s.requireStatus(s.do(http.MethodPost, "/classes", owner, map[string]any{
		"school_id": testutil.SchoolID, "academic_year_id": year.GetId(), "name": "X IPA 1",
		"homeroom_teacher_id": testutil.TeacherID,
	}), http.StatusCreated)
	var classOut academicv1.CreateClassResponse
	classResp.decode(t, &classOut)
	classID := classOut.GetItem().GetId()
	s.requireError(s.do(http.MethodPost, "/classes", owner, map[string]any{
		"school_id": testutil.SchoolID, "academic_year_id": year.GetId(), "name": "X IPA 1",
	}), http.StatusConflict, "CONFLICT")
	s.requireStatus(s.do(http.MethodPut, "/classes/"+classID, owner, map[string]any{
		"name": "X IPA 1A", "capacity": 34, "homeroom_teacher_id": testutil.TeacherID,
	}), http.StatusOK)
	detailResp := s.requireStatus(s.do(http.MethodGet, "/classes/"+classID, teacher, nil), http.StatusOK)
	var detail academicv1.GetClassResponse
	detailResp.decode(t, &detail)
	if detail.GetDetail().GetName() != "X IPA 1A" || detail.GetDetail().GetCapacity() != 34 {
		t.Fatalf("class detail = %+v", detail.GetDetail())
	}
	classListResp := s.requireStatus(s.do(http.MethodGet, "/classes?academic_year_id="+year.GetId()+"&school_id="+testutil.SchoolID, teacher, nil), http.StatusOK)
	var classes academicv1.ListClassesResponse
	classListResp.decode(t, &classes)
	if len(classes.GetItems()) != 1 {
		t.Fatalf("classes = %+v", classes.GetItems())
	}

	// Class-subject upsert twice + update route.
	s.requireStatus(s.do(http.MethodPost, "/classes/"+classID+"/subjects", owner, map[string]any{
		"subject_id": subj.GetItem().GetId(), "teacher_id": testutil.TeacherID, "weekly_hours": 4,
	}), http.StatusOK)
	csResp := s.requireStatus(s.do(http.MethodPost, "/classes/"+classID+"/subjects", owner, map[string]any{
		"subject_id": subj.GetItem().GetId(), "teacher_id": testutil.TeacherID, "weekly_hours": 6, "passing_grade": 75.0,
	}), http.StatusOK)
	var cs academicv1.UpsertClassSubjectResponse
	csResp.decode(t, &cs)
	if cs.GetItem().GetWeeklyHours() != 6 || cs.GetItem().GetPassingGrade() != 75 {
		t.Fatalf("class subject upsert = %+v", cs.GetItem())
	}
	s.requireStatus(s.do(http.MethodPut, "/classes/"+classID+"/subjects/"+subj.GetItem().GetId(), teacher, map[string]any{
		"weekly_hours": 5, "passing_grade": 76.0,
	}), http.StatusOK)

	// Timetable create/list/delete.
	slotResp := s.requireStatus(s.do(http.MethodPost, "/timetable-slots", owner, map[string]any{
		"class_id": classID, "subject_id": subj.GetItem().GetId(), "teacher_id": testutil.TeacherID,
		"day_of_week": 1, "start_time": "08:00", "end_time": "09:00", "room": "R2",
		"semester_id": sems.GetItems()[0].GetId(),
	}), http.StatusCreated)
	var slot academicv1.CreateTimetableSlotResponse
	slotResp.decode(t, &slot)
	slotsResp := s.requireStatus(s.do(http.MethodGet, "/timetable-slots?class_id="+classID+"&academic_year_id="+year.GetId(), teacher, nil), http.StatusOK)
	var slots academicv1.ListTimetableSlotsResponse
	slotsResp.decode(t, &slots)
	if len(slots.GetItems()) != 1 || slots.GetItems()[0].GetDayOfWeek() != 1 {
		t.Fatalf("slots = %+v", slots.GetItems())
	}
	s.requireStatus(s.do(http.MethodDelete, "/timetable-slots/"+slot.GetItem().GetId(), owner, nil), http.StatusOK)
	deleteResp := s.do(http.MethodDelete, "/timetable-slots/"+slot.GetItem().GetId(), owner, nil)
	s.requireStatus(deleteResp, http.StatusOK)
	var deleted academicv1.DeleteTimetableSlotResponse
	deleteResp.decode(t, &deleted)
	if !deleted.GetOk() {
		t.Fatal("deleting missing slot should be idempotent")
	}

	// Assessments + grades listing, submissions list, materials list.
	assessResp := s.requireStatus(s.do(http.MethodPost, "/assessments", teacher, map[string]any{
		"class_id": classID, "subject_id": subj.GetItem().GetId(), "title": "UH 1", "category": "daily",
	}), http.StatusCreated)
	var assess academicv1.CreateAssessmentResponse
	assessResp.decode(t, &assess)
	assessmentID := assess.GetItem().GetId()
	s.requireStatus(s.do(http.MethodPut, "/assessments/"+assessmentID+"/grades/"+testutil.StudentID, teacher, map[string]any{
		"score": 88,
	}), http.StatusOK)
	assessListResp := s.requireStatus(s.do(http.MethodGet, "/assessments?class_id="+classID+"&academic_year_id="+year.GetId(), teacher, nil), http.StatusOK)
	var assessments academicv1.ListAssessmentsResponse
	assessListResp.decode(t, &assessments)
	if len(assessments.GetItems()) != 1 {
		t.Fatalf("assessments = %+v", assessments.GetItems())
	}
	gradesResp := s.requireStatus(s.do(http.MethodGet, "/assessments/"+assessmentID+"/grades", teacher, nil), http.StatusOK)
	var grades academicv1.ListGradesResponse
	gradesResp.decode(t, &grades)
	if len(grades.GetItems()) != 1 || grades.GetItems()[0].GetScore() != 88 {
		t.Fatalf("grades = %+v", grades.GetItems())
	}

	asgResp := s.requireStatus(s.do(http.MethodPost, "/assignments", teacher, map[string]any{
		"class_id": classID, "subject_id": subj.GetItem().GetId(), "title": "Tugas 1",
	}), http.StatusCreated)
	var asg academicv1.CreateAssignmentResponse
	asgResp.decode(t, &asg)
	subResp := s.requireStatus(s.do(http.MethodPost, "/assignments/"+asg.GetItem().GetId()+"/submit", student, map[string]any{
		"content": "jawaban",
	}), http.StatusCreated)
	var sub academicv1.SubmitAssignmentResponse
	subResp.decode(t, &sub)
	subsResp := s.requireStatus(s.do(http.MethodGet, "/assignments/"+asg.GetItem().GetId()+"/submissions", teacher, nil), http.StatusOK)
	var subs academicv1.ListAssignmentSubmissionsResponse
	subsResp.decode(t, &subs)
	if len(subs.GetItems()) != 1 || subs.GetItems()[0].Score != nil {
		t.Fatalf("submissions = %+v", subs.GetItems())
	}
	s.requireStatus(s.do(http.MethodPost, "/materials", teacher, map[string]any{
		"class_id": classID, "subject_id": subj.GetItem().GetId(), "title": "Materi",
	}), http.StatusCreated)
	matListResp := s.requireStatus(s.do(http.MethodGet, "/materials?class_id="+classID, student, nil), http.StatusOK)
	var mats academicv1.ListMaterialsResponse
	matListResp.decode(t, &mats)
	if len(mats.GetItems()) != 1 || mats.GetItems()[0].GetTitle() != "Materi" {
		t.Fatalf("materials = %+v", mats.GetItems())
	}
	_ = sub
}

func TestAttendanceIntegrationPostgres(t *testing.T) {
	s := newIntegrationStack(t)
	ctx := context.Background()
	teacher := testutil.TeacherToken()
	student := testutil.StudentToken()

	const (
		yearID    = "66666666-6666-4666-8666-666666666661"
		classID   = "66666666-6666-4666-8666-666666666662"
		subjectID = "66666666-6666-4666-8666-666666666663"
		teachID   = "66666666-6666-4666-8666-666666666664"
	)
	if _, err := s.pool.Exec(ctx, `INSERT INTO subj (id, org_id, code, name) VALUES ($1::uuid,$2::uuid,'MTK','Matematika')`, subjectID, testutil.OrgID); err != nil {
		t.Fatalf("insert subj: %v", err)
	}
	if _, err := s.pool.Exec(ctx, `INSERT INTO year (id, org_id, school_id, name, is_active, start_date, end_date)
		VALUES ($1::uuid,$2::uuid,$3::uuid,'2026/2027',TRUE,'2026-07-01','2027-06-30')`, yearID, testutil.OrgID, testutil.SchoolID); err != nil {
		t.Fatalf("insert year: %v", err)
	}
	if _, err := s.pool.Exec(ctx, `INSERT INTO cls (id, org_id, school_id, year_id, name, capacity, homeroom_teacher_id)
		VALUES ($1::uuid,$2::uuid,$3::uuid,$4::uuid,'X E2E',32,$5::uuid)`, classID, testutil.OrgID, testutil.SchoolID, yearID, testutil.TeacherID); err != nil {
		t.Fatalf("insert class: %v", err)
	}
	if _, err := s.pool.Exec(ctx, `INSERT INTO teach (id, org_id, school_id, class_id, subject_id, teacher_id, weekly_hours, passing_grade)
		VALUES ($1::uuid,$2::uuid,$3::uuid,$4::uuid,$5::uuid,$6::uuid,4,70)`, teachID, testutil.OrgID, testutil.SchoolID, classID, subjectID, testutil.TeacherID); err != nil {
		t.Fatalf("insert teach: %v", err)
	}
	s.platform.Settings["attendance.checkin_enabled"] = true

	// Roster persisted in roll.
	s.requireStatus(s.do(http.MethodPut, "/attendance/classes/"+classID+"/roster", teacher, map[string]any{
		"students": []map[string]any{
			{"student_id": testutil.StudentID, "nis": "12345", "full_name": "Budi Santoso", "user_id": testutil.StudentUserID},
			{"student_id": testutil.OtherStudentID, "nis": "12346", "full_name": "Ani Lestari"},
		},
	}), http.StatusOK)
	if got := s.count(`SELECT count(*) FROM roll WHERE org_id=$1::uuid AND class_id=$2::uuid`, testutil.OrgID, classID); got != 2 {
		t.Fatalf("roll rows = %d", got)
	}

	// Class geofence persisted on cls.
	s.requireStatus(s.do(http.MethodPut, "/attendance/classes/"+classID+"/geofence", teacher, map[string]any{
		"room_name": "Lab", "latitude": -6.21, "longitude": 106.81, "radius_m": 100,
	}), http.StatusOK)
	if got := s.count(`SELECT count(*) FROM cls WHERE id=$1::uuid AND room_name='Lab' AND geofence_radius_m=100`, classID); got != 1 {
		t.Fatal("class geofence not persisted")
	}

	// Session creation persisted, start check-in stores QR secret.
	createResp := s.do(http.MethodPost, "/attendance/sessions", teacher, map[string]any{
		"class_id": classID, "session_date": "2026-12-31", "subject_id": subjectID,
	})
	s.requireStatus(createResp, http.StatusCreated)
	var session map[string]any
	if err := json.Unmarshal(createResp.body, &session); err != nil {
		t.Fatalf("decode session: %v", err)
	}
	sessionID := session["id"].(string)
	if session["status"] != "draft" || session["subject_name"] != "Matematika" || session["class_name"] != "X E2E" {
		t.Fatalf("session = %v", session)
	}
	if got := s.count(`SELECT count(*) FROM ses WHERE id=$1::uuid AND org_id=$2::uuid AND status='draft'`, sessionID, testutil.OrgID); got != 1 {
		t.Fatal("session not persisted")
	}
	startResp := s.do(http.MethodPost, "/attendance/sessions/"+sessionID+"/start-checkin", teacher, map[string]any{"mode": "qr"})
	s.requireStatus(startResp, http.StatusOK)
	if got := s.count(`SELECT count(*) FROM ses WHERE id=$1::uuid AND checkin_enabled = TRUE AND qr_secret IS NOT NULL AND geo_radius_m=100 AND checkin_mode='qr'`, sessionID); got != 1 {
		t.Fatal("checkin window not persisted")
	}

	var qr map[string]any
	if err := json.Unmarshal(s.do(http.MethodGet, "/attendance/sessions/"+sessionID+"/qr-token", teacher, nil).body, &qr); err != nil {
		t.Fatalf("decode qr: %v", err)
	}
	token, _ := qr["token"].(string)
	if token == "" {
		t.Fatal("empty qr token")
	}
	checkinResp := s.do(http.MethodPost, "/attendance/sessions/"+sessionID+"/checkin", student, map[string]any{
		"method": "qr", "token": token, "latitude": -6.21, "longitude": 106.81, "accuracy_m": 10,
	})
	s.requireStatus(checkinResp, http.StatusOK)
	var checkin map[string]any
	_ = json.Unmarshal(checkinResp.body, &checkin)
	if checkin["status"] != "hadir" || checkin["already_checked_in"] != false {
		t.Fatalf("checkin = %v", checkin)
	}
	if got := s.count(`SELECT count(*) FROM chk WHERE session_id=$1::uuid AND student_id=$2::uuid AND method='qr' AND status='hadir'`, sessionID, testutil.StudentID); got != 1 {
		t.Fatal("checkin not persisted")
	}
	if got := s.count(`SELECT count(*) FROM att WHERE session_id=$1::uuid AND student_id=$2::uuid AND source='qr' AND status='hadir'`, sessionID, testutil.StudentID); got != 1 {
		t.Fatal("checkin record not persisted")
	}
	// Repeat check-in idempotent, no second row.
	repeat := s.do(http.MethodPost, "/attendance/sessions/"+sessionID+"/checkin", student, map[string]any{
		"method": "qr", "token": token, "latitude": -6.21, "longitude": 106.81, "accuracy_m": 10,
	})
	s.requireStatus(repeat, http.StatusOK)
	var repeatOut map[string]any
	_ = json.Unmarshal(repeat.body, &repeatOut)
	if repeatOut["already_checked_in"] != true {
		t.Fatalf("repeat checkin = %v", repeatOut)
	}
	if got := s.count(`SELECT count(*) FROM chk WHERE session_id=$1::uuid`, sessionID); got != 1 {
		t.Fatal("duplicate checkin row persisted")
	}

	// Live monitoring reads persisted rows.
	var live map[string]any
	if err := json.Unmarshal(s.do(http.MethodGet, "/attendance/sessions/"+sessionID+"/live", teacher, nil).body, &live); err != nil {
		t.Fatalf("decode live: %v", err)
	}
	if live["checkin_count"].(float64) != 1 || len(live["students"].([]any)) != 2 {
		t.Fatalf("live = %v", live)
	}

	// Submit + edit requires reason, persisted histories.
	s.requireStatus(s.do(http.MethodPost, "/attendance/sessions/"+sessionID+"/submit", teacher, map[string]any{
		"items":  []map[string]any{{"student_id": testutil.OtherStudentID, "status": "izin", "note": "Surat"}},
		"source": "manual",
	}), http.StatusOK)
	if got := s.count(`SELECT count(*) FROM ses WHERE id=$1::uuid AND status='submitted' AND submitted_at IS NOT NULL`, sessionID); got != 1 {
		t.Fatal("session not submitted")
	}
	if got := s.count(`SELECT count(*) FROM att WHERE session_id=$1::uuid AND student_id=$2::uuid AND status='izin'`, sessionID, testutil.OtherStudentID); got != 1 {
		t.Fatal("submit record not persisted")
	}
	s.requireError(s.do(http.MethodPost, "/attendance/sessions/"+sessionID+"/records", teacher, map[string]any{
		"student_id": testutil.OtherStudentID, "status": "sakit", "note": "Demam",
	}), http.StatusBadRequest, "REASON_REQUIRED")
	s.requireStatus(s.do(http.MethodPost, "/attendance/sessions/"+sessionID+"/records", teacher, map[string]any{
		"student_id": testutil.OtherStudentID, "status": "sakit", "note": "Demam", "reason": "Koreksi",
	}), http.StatusOK)
	if got := s.count(`SELECT count(*) FROM ahist WHERE org_id=$1::uuid AND model_type='attendance_record' AND meta->>'reason'='Koreksi'`, testutil.OrgID); got < 1 {
		t.Fatal("edit history reason not persisted")
	}

	// Attachment upload + attach persisted in afile.
	var mp bytes.Buffer
	writer := multipart.NewWriter(&mp)
	part, _ := writer.CreateFormFile("file", "surat.pdf")
	_, _ = io.WriteString(part, "bukti surat")
	_ = writer.Close()
	req, _ := http.NewRequest(http.MethodPost, s.apiURL+"/attendance/uploads", &mp)
	req.Header.Set("Authorization", "Bearer "+teacher)
	req.Header.Set("Content-Type", writer.FormDataContentType())
	upResp, err := s.client.Do(req)
	if err != nil {
		t.Fatalf("upload: %v", err)
	}
	upRaw, _ := io.ReadAll(upResp.Body)
	upResp.Body.Close()
	if upResp.StatusCode != http.StatusCreated {
		t.Fatalf("upload status=%d body=%s", upResp.StatusCode, upRaw)
	}
	var uploaded map[string]any
	_ = json.Unmarshal(upRaw, &uploaded)
	storageKey := uploaded["storage_key"].(string)
	var recordID string
	if err := s.pool.QueryRow(ctx, `SELECT id::text FROM att WHERE session_id=$1::uuid AND student_id=$2::uuid`,
		sessionID, testutil.OtherStudentID).Scan(&recordID); err != nil {
		t.Fatalf("query record id: %v", err)
	}
	respAtt := s.do(http.MethodPost, "/attendance/records/"+recordID+"/attachments", teacher, map[string]any{
		"storage_key": storageKey, "file_name": "surat.pdf", "mime_type": "application/pdf",
		"size_bytes": 11, "reason": "Bukti surat",
	})
	s.requireStatus(respAtt, http.StatusCreated)
	if got := s.count(`SELECT count(*) FROM afile WHERE org_id=$1::uuid AND record_id=$2::uuid AND storage_key=$3 AND deleted_at IS NULL`, testutil.OrgID, recordID, storageKey); got != 1 {
		t.Fatal("attachment not persisted")
	}

	// Student/parent view + recap from persisted rows.
	var studentList map[string]any
	if err := json.Unmarshal(s.do(http.MethodGet, "/attendance/students/"+testutil.StudentID, student, nil).body, &studentList); err != nil {
		t.Fatalf("decode student attendance: %v", err)
	}
	if len(studentList["items"].([]any)) != 1 {
		t.Fatalf("student attendance = %v", studentList)
	}
	var recap map[string]any
	if err := json.Unmarshal(s.do(http.MethodGet, "/attendance/recap?class_id="+classID+"&year=2026&month=12", teacher, nil).body, &recap); err != nil {
		t.Fatalf("decode recap: %v", err)
	}
	if len(recap["items"].([]any)) < 2 {
		t.Fatalf("recap = %v", recap)
	}

	// Offline sync persisted + idempotent.
	create2 := s.do(http.MethodPost, "/attendance/sessions", teacher, map[string]any{
		"class_id": classID, "session_date": "2026-12-30",
	})
	s.requireStatus(create2, http.StatusCreated)
	var session2 map[string]any
	_ = json.Unmarshal(create2.body, &session2)
	session2ID := session2["id"].(string)
	syncResp := s.do(http.MethodPost, "/attendance/sync", teacher, map[string]any{
		"school_id": testutil.SchoolID, "session_id": session2ID, "idempotency_key": "e2e-offline",
		"items": []map[string]any{{
			"student_id": testutil.StudentID, "status": "hadir",
			"recorded_at": time.Now().UTC().Format(time.RFC3339), "notes": "offline",
		}},
	})
	s.requireStatus(syncResp, http.StatusOK)
	var syncOut map[string]any
	_ = json.Unmarshal(syncResp.body, &syncOut)
	if syncOut["status"] != "applied" || syncOut["synced_count"].(float64) != 1 {
		t.Fatalf("sync = %v", syncOut)
	}
	if got := s.count(`SELECT count(*) FROM sync WHERE idempotency_key='e2e-offline' AND org_id=$1::uuid`, testutil.OrgID); got != 1 {
		t.Fatal("sync log not persisted")
	}
	dupSync := s.do(http.MethodPost, "/attendance/sync", teacher, map[string]any{
		"school_id": testutil.SchoolID, "session_id": session2ID, "idempotency_key": "e2e-offline",
		"items": []map[string]any{{
			"student_id": testutil.StudentID, "status": "hadir",
			"recorded_at": time.Now().UTC().Format(time.RFC3339),
		}},
	})
	s.requireStatus(dupSync, http.StatusOK)
	var dupOut map[string]any
	_ = json.Unmarshal(dupSync.body, &dupOut)
	if dupOut["status"] != "duplicate_ignored" {
		t.Fatalf("dup sync = %v", dupOut)
	}

	// Cross-school token denied.
	s.requireError(s.do(http.MethodGet, "/attendance/sessions/"+sessionID,
		testutil.Token(testutil.TeacherID, map[string]any{
			"roles": []string{"teacher"}, "schools": []string{testutil.OtherSchoolID},
		}), nil), http.StatusNotFound, "NOT_FOUND")
}

// TestIntegrationScopeDenyAndExcusePostgres proves the Postgres repositories
// enforce teacher-class narrowing and persist the excuse workflow.
func TestIntegrationScopeDenyAndExcusePostgres(t *testing.T) {
	s := newIntegrationStack(t)
	owner := testutil.OwnerToken()
	teacher := testutil.TeacherToken()
	student := testutil.StudentToken()
	otherTeacher := testutil.Token("33333333-3333-4333-8333-333333333399", map[string]any{
		"roles": []string{"teacher"}, "schools": []string{testutil.SchoolID},
	})

	periodResp := s.requireStatus(s.do(http.MethodPost, "/academic-years/period", owner, map[string]any{
		"school_id": testutil.SchoolID, "start_date": "2026-07-01", "end_date": "2027-06-30",
		"curriculum_code": "MERDEKA-SMA", "auto_years": 1, "make_active": true,
	}), http.StatusCreated)
	var period academicv1.CreateAcademicYearPeriodResponse
	periodResp.decode(t, &period)
	yearID := period.GetItems()[0].GetId()

	subjResp := s.requireStatus(s.do(http.MethodPost, "/subjects", teacher, map[string]any{
		"code": "MTK", "name": "Matematika",
	}), http.StatusCreated)
	var subj academicv1.CreateSubjectResponse
	subjResp.decode(t, &subj)

	classResp := s.requireStatus(s.do(http.MethodPost, "/classes", owner, map[string]any{
		"school_id": testutil.SchoolID, "academic_year_id": yearID, "name": "X IPA 1",
		"homeroom_teacher_id": testutil.TeacherID,
	}), http.StatusCreated)
	var class academicv1.CreateClassResponse
	classResp.decode(t, &class)
	classID := class.GetItem().GetId()
	s.requireStatus(s.do(http.MethodPost, "/classes/"+classID+"/subjects", owner, map[string]any{
		"subject_id": subj.GetItem().GetId(), "teacher_id": testutil.TeacherID, "weekly_hours": 4,
	}), http.StatusOK)

	// Cross-teacher create is denied by the Postgres EXISTS check.
	s.requireError(s.do(http.MethodPost, "/assignments", otherTeacher, map[string]any{
		"class_id": classID, "title": "Tugas Orang Lain",
	}), http.StatusForbidden, "PERMISSION_DENIED")
	s.requireStatus(s.do(http.MethodPost, "/assignments", teacher, map[string]any{
		"class_id": classID, "title": "Tugas Sendiri",
	}), http.StatusCreated)

	s.requireStatus(s.do(http.MethodPut, "/attendance/classes/"+classID+"/roster", teacher, map[string]any{
		"students": []map[string]any{
			{"student_id": testutil.StudentID, "nis": "12345", "full_name": "Budi Santoso", "user_id": testutil.StudentUserID},
		},
	}), http.StatusOK)

	sessionResp := s.requireStatus(s.do(http.MethodPost, "/attendance/sessions", teacher, map[string]any{
		"class_id": classID, "session_date": "2027-01-05",
	}), http.StatusCreated)
	var sessionOut map[string]any
	_ = json.Unmarshal(sessionResp.body, &sessionOut)
	sessionID, _ := sessionOut["id"].(string)
	if sessionID == "" {
		t.Fatalf("session id missing: %s", sessionResp.body)
	}

	excuseResp := s.requireStatus(s.do(http.MethodPost, "/attendance/sessions/"+sessionID+"/excuse", student, map[string]any{
		"status": "izin", "note": "demam",
	}), http.StatusCreated)
	var excuseOut map[string]any
	_ = json.Unmarshal(excuseResp.body, &excuseOut)
	excuseID, _ := excuseOut["id"].(string)
	if excuseID == "" || excuseOut["state"] != "pending" {
		t.Fatalf("excuse = %v", excuseOut)
	}
	if got := s.count(`SELECT count(*) FROM exc WHERE id=$1::uuid AND state='pending'`, excuseID); got != 1 {
		t.Fatal("excuse not persisted")
	}

	s.requireError(s.do(http.MethodPost, "/attendance/excuses/"+excuseID+"/decide", otherTeacher, map[string]any{
		"decision": "approved",
	}), http.StatusForbidden, "PERMISSION_DENIED")
	s.requireStatus(s.do(http.MethodPost, "/attendance/excuses/"+excuseID+"/decide", teacher, map[string]any{
		"decision": "approved",
	}), http.StatusOK)
	if got := s.count(`SELECT count(*) FROM att WHERE session_id=$1::uuid AND student_id=$2::uuid AND status='izin'`, sessionID, testutil.StudentID); got != 1 {
		t.Fatal("approved excuse attendance record not persisted")
	}
	if got := s.count(`SELECT count(*) FROM exc WHERE id=$1::uuid AND state='approved'`, excuseID); got != 1 {
		t.Fatal("excuse decision not persisted")
	}
}
