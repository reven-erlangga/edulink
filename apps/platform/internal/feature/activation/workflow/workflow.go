// Package workflow defines the durable activation-code workflow executed by
// Temporal: send the activation email/link, wait until the student or parent
// completes activation in the app, then send a confirmation email. If the
// code expires first, the workflow marks it expired.
//
// The workflow function itself is deterministic: all side effects (email,
// persistence) happen in activities registered by the service layer.
package workflow

import (
	"time"

	"go.temporal.io/sdk/temporal"
	"go.temporal.io/sdk/workflow"
)

// TaskQueue is the Temporal task queue served by the platform service worker.
const TaskQueue = "platform-activation"

// Signal names sent to a running activation workflow.
const (
	SignalCompleted = "completed"
	SignalRevoked   = "revoked"
)

// Activity type names registered by the platform service.
const (
	ActivitySendActivationEmail   = "SendActivationEmail"
	ActivitySendConfirmationEmail = "SendConfirmationEmail"
	ActivityExpireActivationCode  = "ExpireActivationCode"
)

// Workflow statuses returned in Result.
const (
	StatusCompleted = "completed"
	StatusExpired   = "expired"
	StatusRevoked   = "revoked"
)

// Input carries everything the workflow needs; it is persisted by Temporal,
// so it must never contain secrets beyond the activation code itself.
type Input struct {
	CodeID         string    `json:"codeID"`
	Code           string    `json:"code"`
	Role           string    `json:"role"`
	StudentID      string    `json:"studentID,omitempty"`
	GuardianID     string    `json:"guardianID,omitempty"`
	RecipientEmail string    `json:"recipientEmail,omitempty"`
	RecipientName  string    `json:"recipientName,omitempty"`
	Subdomain      string    `json:"subdomain,omitempty"`
	ActivationURL  string    `json:"activationURL"`
	ExpiresAt      time.Time `json:"expiresAt"`
}

// Completion is the payload of the SignalCompleted signal, sent when the
// student/parent finishes activation in the app.
type Completion struct {
	Email    string `json:"email,omitempty"`
	FullName string `json:"fullName,omitempty"`
}

// Result is the terminal outcome of the workflow.
type Result struct {
	Status      string     `json:"status"`
	CodeID      string     `json:"codeID"`
	CompletedAt *time.Time `json:"completedAt,omitempty"`
}

// ActivationWorkflow sends the activation email, then waits for completion,
// revocation, or expiry.
func ActivationWorkflow(ctx workflow.Context, in Input) (Result, error) {
	options := workflow.ActivityOptions{
		StartToCloseTimeout: time.Minute,
		RetryPolicy:         &temporal.RetryPolicy{MaximumAttempts: 3},
	}
	ctx = workflow.WithActivityOptions(ctx, options)

	if in.RecipientEmail != "" {
		if err := workflow.ExecuteActivity(ctx, ActivitySendActivationEmail, in).Get(ctx, nil); err != nil {
			return Result{}, err
		}
	}

	completedCh := workflow.GetSignalChannel(ctx, SignalCompleted)
	revokedCh := workflow.GetSignalChannel(ctx, SignalRevoked)

	var timer workflow.Future
	now := workflow.Now(ctx)
	if !in.ExpiresAt.IsZero() {
		remaining := in.ExpiresAt.Sub(now)
		if remaining <= 0 {
			return expire(ctx, in)
		}
		timer = workflow.NewTimer(ctx, remaining)
	}

	var (
		completion Completion
		done       bool
		revoked    bool
	)
	selector := workflow.NewSelector(ctx)
	selector.AddReceive(completedCh, func(c workflow.ReceiveChannel, _ bool) {
		c.Receive(ctx, &completion)
		done = true
	})
	selector.AddReceive(revokedCh, func(c workflow.ReceiveChannel, _ bool) {
		var ignored any
		c.Receive(ctx, &ignored)
		revoked = true
	})
	if timer != nil {
		selector.AddFuture(timer, func(workflow.Future) {})
	}
	selector.Select(ctx)

	if revoked {
		return Result{Status: StatusRevoked, CodeID: in.CodeID}, nil
	}
	if !done {
		return expire(ctx, in)
	}

	confirmTo := completion.Email
	if confirmTo == "" {
		confirmTo = in.RecipientEmail
	}
	if confirmTo != "" {
		confirmInput := in
		confirmInput.RecipientEmail = confirmTo
		if completion.FullName != "" {
			confirmInput.RecipientName = completion.FullName
		}
		if err := workflow.ExecuteActivity(ctx, ActivitySendConfirmationEmail, confirmInput).Get(ctx, nil); err != nil {
			return Result{}, err
		}
	}

	completedAt := workflow.Now(ctx)
	return Result{Status: StatusCompleted, CodeID: in.CodeID, CompletedAt: &completedAt}, nil
}

func expire(ctx workflow.Context, in Input) (Result, error) {
	if err := workflow.ExecuteActivity(ctx, ActivityExpireActivationCode, in).Get(ctx, nil); err != nil {
		return Result{}, err
	}
	return Result{Status: StatusExpired, CodeID: in.CodeID}, nil
}

// WorkflowID is the deterministic Temporal workflow ID for an activation code.
func WorkflowID(codeID string) string {
	return "activation-" + codeID
}
