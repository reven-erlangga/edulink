//go:build integration

package integration_test

import (
	"context"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/go-kratos/kratos/v2/log"
	"github.com/stretchr/testify/require"
	"go.temporal.io/sdk/testsuite"

	activationbiz "github.com/edulink/platform/internal/feature/activation/biz"
	activationdata "github.com/edulink/platform/internal/feature/activation/data"
	activationservice "github.com/edulink/platform/internal/feature/activation/service"
	activationworkflow "github.com/edulink/platform/internal/feature/activation/workflow"
	parentsbiz "github.com/edulink/platform/internal/feature/parents/biz"
	parentsdata "github.com/edulink/platform/internal/feature/parents/data"
	studentsbiz "github.com/edulink/platform/internal/feature/students/biz"
	studentsdata "github.com/edulink/platform/internal/feature/students/data"
	usersbiz "github.com/edulink/platform/internal/feature/users/biz"
	usersdata "github.com/edulink/platform/internal/feature/users/data"
)

type sentMail struct {
	to      string
	subject string
	body    string
}

type recordingMailer struct {
	mu   sync.Mutex
	sent []sentMail
}

func (m *recordingMailer) Send(_ context.Context, to, subject, body string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.sent = append(m.sent, sentMail{to: to, subject: subject, body: body})
	return nil
}

type userEmailResolver struct{ users *usersbiz.Usecase }

func (r userEmailResolver) EmailByID(ctx context.Context, id string) (string, error) {
	user, err := r.users.Get(ctx, id)
	if err != nil {
		return "", err
	}
	return user.Email, nil
}

// TestActivationWorkflowE2E runs the whole flow against real activities:
// admin issues a code for a student -> workflow emails the activation link ->
// the student completes activation (biz Activate + workflow signal) -> the
// confirmation email is sent and the code is used.
func TestActivationWorkflowIntegration(t *testing.T) {
	ctx := context.Background()
	usersUC := usersbiz.NewUsecase(usersdata.NewMemoryRepository())
	studentsUC := studentsbiz.NewUsecase(studentsdata.NewMemoryRepository(), usersUC)
	parentsUC := parentsbiz.NewUsecase(parentsdata.NewMemoryRepository(), usersUC)
	activationRepo := activationdata.NewMemoryRepository()
	activationUC := activationbiz.NewUsecase(activationRepo, studentsUC, parentsUC)
	activationUC.SetUserGetter(userEmailResolver{users: usersUC})
	mail := &recordingMailer{}

	user, err := usersUC.Create(ctx, usersbiz.CreateInput{Email: "siswa@example.com", FullName: "Siswa Satu", Roles: []string{"student"}})
	require.NoError(t, err)
	student, err := studentsUC.Create(ctx, studentsbiz.CreateInput{UserID: user.ID, NIS: "E2E-ACT-001"})
	require.NoError(t, err)

	code, err := activationUC.Issue(ctx, activationbiz.IssueInput{
		Role:           "student",
		StudentID:      student.ID,
		RecipientName:  "Siswa Satu",
		Subdomain:      "demo",
		ExpiresInHours: 168,
		CreatedBy:      user.ID,
	})
	require.NoError(t, err)
	require.Equal(t, "siswa@example.com", code.RecipientEmail, "recipient email resolved from linked user")

	activationURL := "http://localhost:4321/auth/activate-student?code=" + code.Code + "&subdomain=demo"
	input := activationworkflow.Input{
		CodeID:         code.ID,
		Code:           code.Code,
		Role:           code.Role,
		StudentID:      code.StudentID,
		RecipientEmail: code.RecipientEmail,
		RecipientName:  code.RecipientName,
		Subdomain:      code.Subdomain,
		ActivationURL:  activationURL,
		ExpiresAt:      *code.ExpiresAt,
	}

	acts := activationservice.NewActivities(activationUC, mail, log.NewStdLogger(testDiscardWriter{}))
	suite := testsuite.WorkflowTestSuite{}
	env := suite.NewTestWorkflowEnvironment()
	env.RegisterWorkflow(activationworkflow.ActivationWorkflow)
	env.RegisterActivity(acts.SendActivationEmail)
	env.RegisterActivity(acts.SendConfirmationEmail)
	env.RegisterActivity(acts.ExpireActivationCode)

	env.SetStartTime(time.Now().UTC().Add(-time.Minute))
	env.RegisterDelayedCallback(func() {
		// Student completes activation in the app (platform activate path).
		_, err := activationUC.Activate(ctx, code.Code)
		if err != nil {
			t.Errorf("activate code: %v", err)
			return
		}
		env.SignalWorkflow(activationworkflow.SignalCompleted, activationworkflow.Completion{
			Email:    "siswa@example.com",
			FullName: "Siswa Satu",
		})
	}, time.Minute)

	env.ExecuteWorkflow(activationworkflow.ActivationWorkflow, input)
	require.True(t, env.IsWorkflowCompleted())
	var result activationworkflow.Result
	require.NoError(t, env.GetWorkflowResult(&result))
	require.Equal(t, activationworkflow.StatusCompleted, result.Status)

	require.Len(t, mail.sent, 2)
	require.Equal(t, "siswa@example.com", mail.sent[0].to)
	require.Contains(t, mail.sent[0].subject, "Kode aktivasi")
	require.Contains(t, mail.sent[0].body, activationURL)
	require.Contains(t, mail.sent[0].body, code.Code)
	require.Equal(t, "siswa@example.com", mail.sent[1].to)
	require.Contains(t, mail.sent[1].subject, "berhasil diaktifkan")

	stored, err := activationRepo.GetByID(ctx, code.ID)
	require.NoError(t, err)
	require.Equal(t, activationbiz.StatusUsed, stored.Status)
}

// TestActivationWorkflowE2EExpiry: without completion the workflow timer
// expires the code through the real Expire activity.
func TestActivationWorkflowE2EExpiry(t *testing.T) {
	ctx := context.Background()
	usersUC := usersbiz.NewUsecase(usersdata.NewMemoryRepository())
	studentsUC := studentsbiz.NewUsecase(studentsdata.NewMemoryRepository(), usersUC)
	parentsUC := parentsbiz.NewUsecase(parentsdata.NewMemoryRepository(), usersUC)
	activationRepo := activationdata.NewMemoryRepository()
	activationUC := activationbiz.NewUsecase(activationRepo, studentsUC, parentsUC)
	mail := &recordingMailer{}

	user, err := usersUC.Create(ctx, usersbiz.CreateInput{Email: "wali@example.com", FullName: "Wali Satu", Roles: []string{"parent"}})
	require.NoError(t, err)
	parent, err := parentsUC.Create(ctx, parentsbiz.CreateInput{UserID: user.ID, Relationship: "mother"})
	require.NoError(t, err)

	code, err := activationUC.Issue(ctx, activationbiz.IssueInput{
		Role:           "parent",
		GuardianID:     parent.ID,
		RecipientEmail: "wali@example.com",
		ExpiresInHours: 168,
		CreatedBy:      user.ID,
	})
	require.NoError(t, err)

	start := time.Date(2027, 1, 2, 0, 0, 0, 0, time.UTC)
	acts := activationservice.NewActivities(activationUC, mail, log.NewStdLogger(testDiscardWriter{}))
	suite := testsuite.WorkflowTestSuite{}
	env := suite.NewTestWorkflowEnvironment()
	env.RegisterWorkflow(activationworkflow.ActivationWorkflow)
	env.RegisterActivity(acts.SendActivationEmail)
	env.RegisterActivity(acts.SendConfirmationEmail)
	env.RegisterActivity(acts.ExpireActivationCode)
	env.SetStartTime(start)

	env.ExecuteWorkflow(activationworkflow.ActivationWorkflow, activationworkflow.Input{
		CodeID:         code.ID,
		Code:           code.Code,
		Role:           code.Role,
		GuardianID:     code.GuardianID,
		RecipientEmail: code.RecipientEmail,
		ActivationURL:  "http://localhost:4321/auth/activate-guardian?code=" + code.Code,
		ExpiresAt:      start.Add(time.Hour),
	})
	require.True(t, env.IsWorkflowCompleted())
	var result activationworkflow.Result
	require.NoError(t, env.GetWorkflowResult(&result))
	require.Equal(t, activationworkflow.StatusExpired, result.Status)

	require.Len(t, mail.sent, 1, "only the activation email is sent on expiry")
	stored, err := activationRepo.GetByID(ctx, code.ID)
	require.NoError(t, err)
	require.Equal(t, activationbiz.StatusExpired, stored.Status)
	require.True(t, strings.Contains(mail.sent[0].body, "/auth/activate-guardian?"))
}

type testDiscardWriter struct{}

func (testDiscardWriter) Write(p []byte) (int, error) { return len(p), nil }
