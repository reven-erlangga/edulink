package data_test

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/edulink/auth/internal/feature/auth/biz"
	"github.com/edulink/auth/internal/feature/auth/data"
)

func TestFileAuditSinkWritesJSONLinesWithTopLevelIP(t *testing.T) {
	path := filepath.Join(t.TempDir(), "nested", "auth-audit.log")
	sink, err := data.NewFileAuditSink(path)
	if err != nil {
		t.Fatalf("NewFileAuditSink: %v", err)
	}
	now := time.Date(2027, 1, 2, 3, 4, 5, 123456000, time.UTC)
	var wg sync.WaitGroup
	for i := 0; i < 10; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			err := sink.WriteAudit(context.Background(), &biz.AuditEvent{
				ID:        "evt",
				Action:    "login.success",
				IP:        "203.0.113.7",
				Meta:      map[string]any{"i": i},
				CreatedAt: now,
			})
			if err != nil {
				t.Errorf("WriteAudit: %v", err)
			}
		}(i)
	}
	wg.Wait()
	if err := sink.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	if err := sink.Close(); err != nil {
		t.Fatalf("second Close: %v", err)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("ReadFile: %v", err)
	}
	lines := strings.Split(strings.TrimSpace(string(raw)), "\n")
	if len(lines) != 10 {
		t.Fatalf("lines = %d, want 10", len(lines))
	}
	for _, line := range lines {
		var record map[string]any
		if err := json.Unmarshal([]byte(line), &record); err != nil {
			t.Fatalf("invalid JSON line %q: %v", line, err)
		}
		if record["action"] != "login.success" || record["ip"] != "203.0.113.7" {
			t.Fatalf("top-level fields missing: %v", record)
		}
		if record["created_at"] != "2027-01-02T03:04:05.123456Z" {
			t.Fatalf("created_at = %v", record["created_at"])
		}
		if _, ok := record["meta"].(map[string]any); !ok {
			t.Fatalf("meta missing: %v", record)
		}
	}
}
