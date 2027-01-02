package data

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/edulink/auth/internal/feature/auth/biz"
)

// FileAuditSink appends audit events as JSON lines to a file. The file is
// intended to be tailed by Fluent Bit and shipped to OpenObserve.
type FileAuditSink struct {
	mu   sync.Mutex
	file *os.File
}

type fileAuditRecord struct {
	ID             string         `json:"id"`
	Action         string         `json:"action"`
	ActorUserID    string         `json:"actor_user_id,omitempty"`
	TargetUserID   string         `json:"target_user_id,omitempty"`
	OrganizationID string         `json:"organization_id,omitempty"`
	Tenant         string         `json:"tenant,omitempty"`
	SchoolID       string         `json:"school_id,omitempty"`
	IP             string         `json:"ip,omitempty"`
	UserAgent      string         `json:"user_agent,omitempty"`
	Before         map[string]any `json:"before,omitempty"`
	After          map[string]any `json:"after,omitempty"`
	Meta           map[string]any `json:"meta,omitempty"`
	CreatedAt      string         `json:"created_at"`
}

// NewFileAuditSink opens (or creates) path in append mode for audit JSONL.
func NewFileAuditSink(path string) (*FileAuditSink, error) {
	if dir := filepath.Dir(path); dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o750); err != nil {
			return nil, fmt.Errorf("create audit log directory: %w", err)
		}
	}
	file, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o640)
	if err != nil {
		return nil, fmt.Errorf("open audit log %s: %w", path, err)
	}
	return &FileAuditSink{file: file}, nil
}

// WriteAudit appends one JSON object line carrying top-level action and IP.
func (s *FileAuditSink) WriteAudit(_ context.Context, event *biz.AuditEvent) error {
	if s == nil || s.file == nil || event == nil {
		return nil
	}
	createdAt := event.CreatedAt
	if createdAt.IsZero() {
		createdAt = time.Now().UTC()
	}
	record := fileAuditRecord{
		ID:             event.ID,
		Action:         event.Action,
		ActorUserID:    event.ActorUserID,
		TargetUserID:   event.TargetUserID,
		OrganizationID: event.OrganizationID,
		Tenant:         event.Tenant,
		SchoolID:       event.SchoolID,
		IP:             event.IP,
		UserAgent:      event.UserAgent,
		Before:         event.Before,
		After:          event.After,
		Meta:           event.Meta,
		CreatedAt:      createdAt.UTC().Format(time.RFC3339Nano),
	}
	raw, err := json.Marshal(record)
	if err != nil {
		return fmt.Errorf("marshal audit event: %w", err)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, err := s.file.Write(append(raw, '\n')); err != nil {
		return fmt.Errorf("write audit event: %w", err)
	}
	return nil
}

// Close closes the underlying audit file.
func (s *FileAuditSink) Close() error {
	if s == nil || s.file == nil {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	err := s.file.Close()
	s.file = nil
	return err
}
