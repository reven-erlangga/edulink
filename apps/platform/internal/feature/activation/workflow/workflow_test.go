package workflow_test

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	"go.temporal.io/sdk/testsuite"

	activationworkflow "github.com/edulink/platform/internal/feature/activation/workflow"
)

// fakeActivities gives the test environment activity types with the same
// names the workflow calls; expectations are asserted via OnActivity mocks.
type fakeActivities struct{}

func (fakeActivities) SendActivationEmail(_ context.Context, _ activationworkflow.Input) error {
	return nil
}

func (fakeActivities) SendConfirmationEmail(_ context.Context, _ activationworkflow.Input) error {
	return nil
}

func (fakeActivities) ExpireActivationCode(_ context.Context, _ activationworkflow.Input) error {
	return nil
}

func testInput(start time.Time) activationworkflow.Input {
	return activationworkflow.Input{
		CodeID:         "code-1",
		Code:           "EDU-ABCD-EFGH",
		Role:           "student",
		StudentID:      "student-1",
		RecipientEmail: "siswa@example.com",
		RecipientName:  "Siswa Satu",
		Subdomain:      "demo",
		ActivationURL:  "http://localhost:4321/auth/activate-student?code=EDU-ABCD-EFGH&subdomain=demo",
		ExpiresAt:      start.Add(time.Hour),
	}
}

func TestActivationWorkflowCompletedSendsEmails(t *testing.T) {
	suite := testsuite.WorkflowTestSuite{}
	env := suite.NewTestWorkflowEnvironment()
	env.RegisterWorkflow(activationworkflow.ActivationWorkflow)
	fakes := fakeActivities{}
	env.RegisterActivity(fakes.SendActivationEmail)
	env.RegisterActivity(fakes.SendConfirmationEmail)
	env.RegisterActivity(fakes.ExpireActivationCode)

	start := time.Date(2027, 1, 2, 0, 0, 0, 0, time.UTC)
	env.SetStartTime(start)

	env.OnActivity(activationworkflow.ActivitySendActivationEmail, mock.Anything, mock.Anything).Return(nil)
	env.OnActivity(activationworkflow.ActivitySendConfirmationEmail, mock.Anything, mock.Anything).Return(nil)

	env.RegisterDelayedCallback(func() {
		env.SignalWorkflow(activationworkflow.SignalCompleted, activationworkflow.Completion{
			Email:    "siswa@example.com",
			FullName: "Siswa Satu",
		})
	}, time.Minute)

	env.ExecuteWorkflow(activationworkflow.ActivationWorkflow, testInput(start))
	require.True(t, env.IsWorkflowCompleted())
	var result activationworkflow.Result
	require.NoError(t, env.GetWorkflowResult(&result))
	require.Equal(t, activationworkflow.StatusCompleted, result.Status)
	require.Equal(t, "code-1", result.CodeID)
	require.NotNil(t, result.CompletedAt)
	env.AssertExpectations(t)
}

func TestActivationWorkflowExpiresWithoutSignal(t *testing.T) {
	suite := testsuite.WorkflowTestSuite{}
	env := suite.NewTestWorkflowEnvironment()
	env.RegisterWorkflow(activationworkflow.ActivationWorkflow)
	fakes := fakeActivities{}
	env.RegisterActivity(fakes.SendActivationEmail)
	env.RegisterActivity(fakes.ExpireActivationCode)

	start := time.Date(2027, 1, 2, 0, 0, 0, 0, time.UTC)
	env.SetStartTime(start)

	env.OnActivity(activationworkflow.ActivitySendActivationEmail, mock.Anything, mock.Anything).Return(nil)
	env.OnActivity(activationworkflow.ActivityExpireActivationCode, mock.Anything, mock.Anything).Return(nil)

	env.ExecuteWorkflow(activationworkflow.ActivationWorkflow, testInput(start))
	require.True(t, env.IsWorkflowCompleted())
	var result activationworkflow.Result
	require.NoError(t, env.GetWorkflowResult(&result))
	require.Equal(t, activationworkflow.StatusExpired, result.Status)
	env.AssertExpectations(t)
}

func TestActivationWorkflowSkipsEmailWhenNoRecipient(t *testing.T) {
	suite := testsuite.WorkflowTestSuite{}
	env := suite.NewTestWorkflowEnvironment()
	env.RegisterWorkflow(activationworkflow.ActivationWorkflow)

	start := time.Date(2027, 1, 2, 0, 0, 0, 0, time.UTC)
	env.SetStartTime(start)

	in := testInput(start)
	in.RecipientEmail = ""

	env.RegisterDelayedCallback(func() {
		env.SignalWorkflow(activationworkflow.SignalCompleted, activationworkflow.Completion{})
	}, time.Minute)

	env.ExecuteWorkflow(activationworkflow.ActivationWorkflow, in)
	require.True(t, env.IsWorkflowCompleted())
	var result activationworkflow.Result
	require.NoError(t, env.GetWorkflowResult(&result))
	require.Equal(t, activationworkflow.StatusCompleted, result.Status)
	env.AssertExpectations(t)
}
