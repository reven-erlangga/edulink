package feature_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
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

	"github.com/edulink/platform/internal/conf"
	activationbiz "github.com/edulink/platform/internal/feature/activation/biz"
	activationdata "github.com/edulink/platform/internal/feature/activation/data"
	activationservice "github.com/edulink/platform/internal/feature/activation/service"
	activationworkflow "github.com/edulink/platform/internal/feature/activation/workflow"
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

// stack runs the real Kratos HTTP + gRPC servers over in-memory repositories.
type stack struct {
	t         *testing.T
	apiURL    string
	healthURL string
	grpcConn  *grpc.ClientConn
	client    *http.Client
	workflow  *recordingWorkflowStarter
}

// recordingWorkflowStarter fakes the Temporal client boundary for HTTP tests.
type recordingWorkflowStarter struct {
	starts      []activationworkflow.Input
	completions []struct {
		codeID     string
		completion activationworkflow.Completion
	}
	revoked []string
}

func (f *recordingWorkflowStarter) StartActivation(_ context.Context, in activationworkflow.Input) error {
	f.starts = append(f.starts, in)
	return nil
}

func (f *recordingWorkflowStarter) SignalCompleted(_ context.Context, codeID string, completion activationworkflow.Completion) error {
	f.completions = append(f.completions, struct {
		codeID     string
		completion activationworkflow.Completion
	}{codeID: codeID, completion: completion})
	return nil
}

func (f *recordingWorkflowStarter) SignalRevoked(_ context.Context, codeID string) error {
	f.revoked = append(f.revoked, codeID)
	return nil
}

func newStack(t *testing.T) *stack {
	t.Helper()
	cfg := conf.Default()
	cfg.Server.Timeout = conf.Duration{Duration: 10 * time.Second}
	cfg.Auth.InternalSecret = "test-internal-secret"

	verifier, err := authctx.NewVerifier(authctx.Config{
		Secret: testutil.Secret,
		Issuer: "edulink",
		Leeway: 5 * time.Second,
	})
	if err != nil {
		t.Fatalf("new verifier: %v", err)
	}
	logger := log.NewStdLogger(io.Discard)

	usersRepo := usersdata.NewMemoryRepository()
	staffRepo := staffdata.NewMemoryRepository()
	studentsRepo := studentsdata.NewMemoryRepository()
	parentsRepo := parentsdata.NewMemoryRepository()
	ticketsRepo := ticketsdata.NewMemoryRepository()
	settingsRepo := settingsdata.NewMemoryRepository()
	schoolsRepo := schoolsettingsdata.NewMemoryRepository()
	guardiansRepo := guardiansdata.NewMemoryRepository()
	teachersRepo := teachersdata.NewMemoryRepository()
	activationRepo := activationdata.NewMemoryRepository()
	operationsRepo := operationsdata.NewMemoryRepository()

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
	workflowFake := &recordingWorkflowStarter{}
	activationSvc := activationservice.NewWithOptions(activationUC, logger, activationservice.Options{
		Workflow:          workflowFake,
		ActivationBaseURL: "http://localhost:4321",
	})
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
		workflow:  workflowFake,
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
	return fmt.Sprintf("/edulink.platform.v1.%s/%s", service, method)
}
