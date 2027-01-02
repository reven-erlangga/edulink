package integration

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/edulink/academic/internal/shared/authctx"
)

// Academic domain event types forwarded to the messaging service as
// notification categories (messaging caps category at 40 chars).
const (
	EventAssignmentCreated      = "assignment.created"
	EventAssignmentGraded       = "assignment.graded"
	EventAttendanceLate         = "attendance.late"
	EventAttendanceAbsent       = "attendance.alpa"
	EventAttendanceExcuseSubmit = "attendance.excuse.submitted"
)

// Event is one notification to deliver to one recipient user.
type Event struct {
	Type     string
	UserID   string
	SchoolID string
	Title    string
	Body     string
	Link     string
}

// Notifier delivers academic events to the messaging service. Delivery is
// best-effort: callers must not fail the originating write when Notify errors.
type Notifier interface {
	Notify(ctx context.Context, event Event) error
}

type noopNotifier struct{}

// NoopNotifier discards every event (messaging not configured).
var NoopNotifier Notifier = noopNotifier{}

func (noopNotifier) Notify(context.Context, Event) error { return nil }

// NotifyUsers fans one event out to deduped recipients, best-effort:
// delivery errors are ignored so they never fail the originating write.
func NotifyUsers(ctx context.Context, n Notifier, event Event, userIDs []string) {
	if n == nil {
		return
	}
	seen := map[string]bool{}
	for _, uid := range userIDs {
		uid = strings.TrimSpace(uid)
		if uid == "" || seen[uid] {
			continue
		}
		seen[uid] = true
		e := event
		e.UserID = uid
		_ = n.Notify(ctx, e)
	}
}

// HTTPNotifier forwards events to messaging POST /api/v1/notifications with
// the caller's Bearer token, mirroring the platform client. When an internal
// secret is configured it also sends X-Internal-Secret + X-Org-Id/X-School-Id
// so student/parent-originated events pass messaging's service auth path.
type HTTPNotifier struct {
	baseURL        string
	client         *http.Client
	internalSecret string
}

// NewHTTPNotifier builds a notifier. An empty baseURL yields a noop notifier.
func NewHTTPNotifier(baseURL string, timeout time.Duration, internalSecret string) Notifier {
	baseURL = strings.TrimRight(strings.TrimSpace(baseURL), "/")
	if baseURL == "" {
		return NoopNotifier
	}
	if timeout <= 0 {
		timeout = 3 * time.Second
	}
	return &HTTPNotifier{baseURL: baseURL, client: &http.Client{Timeout: timeout}, internalSecret: strings.TrimSpace(internalSecret)}
}

type notifyRequest struct {
	UserID   string `json:"user_id"`
	Title    string `json:"title"`
	Body     string `json:"body"`
	Category string `json:"category"`
	Link     string `json:"link,omitempty"`
	SchoolID string `json:"school_id,omitempty"`
}

// Notify creates one notification in the messaging service.
func (n *HTTPNotifier) Notify(ctx context.Context, event Event) error {
	if strings.TrimSpace(event.UserID) == "" {
		return nil
	}
	payload, err := json.Marshal(notifyRequest{
		UserID: event.UserID, Title: event.Title, Body: event.Body,
		Category: event.Type, Link: event.Link, SchoolID: event.SchoolID,
	})
	if err != nil {
		return fmt.Errorf("marshal notification: %w", err)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, n.baseURL+"/api/v1/notifications", bytes.NewReader(payload))
	if err != nil {
		return fmt.Errorf("build notification request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	if identity, ok := authctx.FromContext(ctx); ok && identity.RawToken != "" {
		req.Header.Set("Authorization", "Bearer "+identity.RawToken)
	}
	if n.internalSecret != "" {
		req.Header.Set("X-Internal-Secret", n.internalSecret)
		if identity, ok := authctx.FromContext(ctx); ok && identity.OrganizationID != "" {
			req.Header.Set("X-Org-Id", identity.OrganizationID)
		}
		if event.SchoolID != "" {
			req.Header.Set("X-School-Id", event.SchoolID)
		}
	}
	resp, err := n.client.Do(req)
	if err != nil {
		return fmt.Errorf("messaging request: %w", err)
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("messaging returned %d", resp.StatusCode)
	}
	return nil
}
