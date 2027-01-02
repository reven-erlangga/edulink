// Package temporalclient wraps the Temporal Go SDK client/worker used by
// the platform service (activation workflow).
package temporalclient

import (
	"context"
	"fmt"

	temporalclient "go.temporal.io/sdk/client"
	"go.temporal.io/sdk/worker"

	activationworkflow "github.com/edulink/platform/internal/feature/activation/workflow"
)

// Client is a thin wrapper around the Temporal client and worker.
type Client struct {
	client temporalclient.Client
	worker worker.Worker
}

// New dials Temporal and prepares a worker for the activation task queue.
// Dialing is lazy in the SDK; connection problems surface on first use.
func New(address, namespace string) (*Client, error) {
	if address == "" {
		return nil, fmt.Errorf("temporal address is required")
	}
	if namespace == "" {
		namespace = "default"
	}
	c, err := temporalclient.Dial(temporalclient.Options{
		HostPort:  address,
		Namespace: namespace,
	})
	if err != nil {
		return nil, fmt.Errorf("dial temporal: %w", err)
	}
	w := worker.New(c, activationworkflow.TaskQueue, worker.Options{})
	w.RegisterWorkflow(activationworkflow.ActivationWorkflow)
	return &Client{client: c, worker: w}, nil
}

// RegisterActivities registers the activity implementation (a struct whose
// methods are named SendActivationEmail/SendConfirmationEmail/
// ExpireActivationCode) with the worker.
func (c *Client) RegisterActivities(activities any) {
	c.worker.RegisterActivity(activities)
}

// Start starts polling in the background.
func (c *Client) Start() error {
	if err := c.worker.Start(); err != nil {
		return fmt.Errorf("start temporal worker: %w", err)
	}
	return nil
}

// StopWorker stops polling (workflow executions already started keep their
// history; the worker resumes them after restart).
func (c *Client) StopWorker() {
	if c.worker != nil {
		c.worker.Stop()
	}
}

// Close stops the worker and closes the client connection.
func (c *Client) Close() {
	c.StopWorker()
	if c.client != nil {
		c.client.Close()
	}
}

// StartActivation starts the activation workflow for one code. The workflow
// ID is deterministic per code, so a repeated start is idempotent.
func (c *Client) StartActivation(ctx context.Context, in activationworkflow.Input) error {
	options := temporalclient.StartWorkflowOptions{
		ID:        activationworkflow.WorkflowID(in.CodeID),
		TaskQueue: activationworkflow.TaskQueue,
	}
	_, err := c.client.ExecuteWorkflow(ctx, options, activationworkflow.ActivationWorkflow, in)
	if err != nil {
		return fmt.Errorf("start activation workflow: %w", err)
	}
	return nil
}

// SignalCompleted notifies the workflow that the recipient finished
// activation in the app.
func (c *Client) SignalCompleted(ctx context.Context, codeID string, completion activationworkflow.Completion) error {
	return c.signal(ctx, codeID, activationworkflow.SignalCompleted, completion)
}

// SignalRevoked notifies the workflow that an admin revoked the code.
func (c *Client) SignalRevoked(ctx context.Context, codeID string) error {
	return c.signal(ctx, codeID, activationworkflow.SignalRevoked, nil)
}

func (c *Client) signal(ctx context.Context, codeID, name string, payload any) error {
	err := c.client.SignalWorkflow(ctx, activationworkflow.WorkflowID(codeID), "", name, payload)
	if err != nil {
		return fmt.Errorf("signal activation workflow %s: %w", name, err)
	}
	return nil
}
