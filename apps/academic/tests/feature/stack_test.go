package feature_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"sync"
	"testing"
	"time"

	"github.com/go-kratos/kratos/v2/log"
	kgrpc "github.com/go-kratos/kratos/v2/transport/grpc"
	khttp "github.com/go-kratos/kratos/v2/transport/http"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"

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
	"github.com/edulink/academic/internal/shared/memdb"
	"github.com/edulink/academic/tests/testutil"
)

type stack struct {
	t         *testing.T
	apiURL    string
	healthURL string
	grpcConn  *grpc.ClientConn
	client    *http.Client
	store     *memdb.Store
	storage   integration.Storage
	platform  *testutil.FakePlatform
	notifier  *recordingNotifier
}

type recordingNotifier struct {
	mu     sync.Mutex
	events []integration.Event
}

func (r *recordingNotifier) Notify(_ context.Context, event integration.Event) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.events = append(r.events, event)
	return nil
}

func (r *recordingNotifier) has(eventType, userID string) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, e := range r.events {
		if e.Type == eventType && e.UserID == userID {
			return true
		}
	}
	return false
}

func newStack(t *testing.T) *stack {
	t.Helper()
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

	store := memdb.NewStore()
	acadRepo := academicsdata.NewMemoryRepositoryWithStore(store)
	asmRepo := assessmentsdata.NewMemoryRepositoryWithStore(store)
	asgRepo := assignmentsdata.NewMemoryRepositoryWithStore(store)
	attRepo := attendancedata.NewMemoryRepositoryWithStore(store)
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
	notifier := &recordingNotifier{}
	asgUC := assignmentsbiz.NewUsecase(asgRepo, cfg.Academic, assignmentsbiz.Settings{
		PublicBaseURL: cfg.Integration.PublicBaseURL,
		FrontendURL:   cfg.Integration.FrontendURL,
		Subdomain:     cfg.Integration.Subdomain,
	}, platform, thresholds, storage).WithNotifier(notifier)
	attUC := attendancebiz.NewUsecase(attRepo, cfg.Academic, attendancebiz.Settings{
		PublicBaseURL: cfg.Integration.PublicBaseURL,
		Timezone:      cfg.Integration.Timezone,
	}, platform, storage).WithNotifier(notifier)

	logger := log.NewStdLogger(io.Discard)
	acadSvc := academicsservice.New(acadUC, logger)
	asmSvc := assessmentsservice.New(asmUC, logger)
	asgSvc := assignmentsservice.New(asgUC, logger)
	attSvc := attendanceservice.New(attUC, logger)

	verifier, err := authctx.NewVerifier(authctx.Config{
		Secret: testutil.Secret,
		Issuer: "edulink",
		Leeway: 5 * time.Second,
	})
	if err != nil {
		t.Fatalf("new verifier: %v", err)
	}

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
		t.Fatalf("listen http: %v", err)
	}
	grpcLn, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		httpLn.Close()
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
	conn, err := grpc.DialContext(dialCtx, grpcLn.Addr().String(),
		grpc.WithTransportCredentials(insecure.NewCredentials()),
		grpc.WithBlock(),
	)
	if err != nil {
		_ = httpSrv.Stop(root)
		_ = grpcSrv.Stop(root)
		t.Fatalf("dial grpc: %v", err)
	}

	s := &stack{
		t:         t,
		apiURL:    "http://" + httpLn.Addr().String() + "/api/v1",
		healthURL: "http://" + httpLn.Addr().String() + "/healthz",
		grpcConn:  conn,
		client:    &http.Client{Timeout: 10 * time.Second},
		store:     store,
		storage:   storage,
		platform:  platform,
		notifier:  notifier,
	}

	t.Cleanup(func() {
		_ = conn.Close()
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
	})
	return s
}

type response struct {
	status int
	body   []byte
	header http.Header
}

func (s *stack) do(method, path, token string, body any) response {
	s.t.Helper()
	var reader io.Reader
	switch raw := body.(type) {
	case nil:
	case string:
		reader = bytes.NewBufferString(raw)
	case []byte:
		reader = bytes.NewReader(raw)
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
	return response{status: resp.StatusCode, body: raw, header: resp.Header}
}

func (s *stack) health() (int, string) {
	s.t.Helper()
	resp, err := s.client.Get(s.healthURL)
	if err != nil {
		s.t.Fatalf("get health: %v", err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, string(raw)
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

func (r response) asMap(t *testing.T) map[string]any {
	t.Helper()
	var out map[string]any
	if err := json.Unmarshal(r.body, &out); err != nil {
		t.Fatalf("decode json map (status %d): %v\nbody: %s", r.status, err, r.body)
	}
	return out
}

func (s *stack) requireStatus(r response, want int) response {
	s.t.Helper()
	if r.status != want {
		s.t.Fatalf("status = %d, want %d\nbody: %s", r.status, want, r.body)
	}
	return r
}

func (s *stack) requireError(r response, wantStatus int, wantReason string) {
	s.t.Helper()
	if r.status != wantStatus {
		s.t.Fatalf("status = %d, want %d\nbody: %s", r.status, wantStatus, r.body)
	}
	body := r.asMap(s.t)
	if code, ok := body["code"].(float64); !ok || int(code) != wantStatus {
		s.t.Fatalf("error code = %v, want %d\nbody: %s", body["code"], wantStatus, r.body)
	}
	if wantReason != "" && body["reason"] != wantReason {
		s.t.Fatalf("error reason = %v, want %q\nbody: %s", body["reason"], wantReason, r.body)
	}
	if msg, ok := body["message"].(string); !ok || msg == "" {
		s.t.Fatalf("error message missing\nbody: %s", r.body)
	}
}

func (s *stack) grpcCall(token, method string, req, resp proto.Message) error {
	s.t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if token != "" {
		ctx = metadata.AppendToOutgoingContext(ctx, "authorization", "Bearer "+token)
	}
	return s.grpcConn.Invoke(ctx, method, req, resp)
}

func (s *stack) requireGRPCCode(err error, want codes.Code) {
	s.t.Helper()
	if err == nil {
		s.t.Fatalf("expected gRPC %s error, got nil", want)
	}
	if got := status.Code(err); got != want {
		s.t.Fatalf("gRPC code = %s (%v), want %s", got, err, want)
	}
}

func grpcMethod(service, method string) string {
	return fmt.Sprintf("/edulink.academic.v1.%s/%s", service, method)
}

func mustTime(t *testing.T, raw string) time.Time {
	t.Helper()
	parsed, err := time.Parse(time.RFC3339, raw)
	if err != nil {
		t.Fatalf("parse time %q: %v", raw, err)
	}
	return parsed
}
