package integration_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/edulink/academic/internal/conf"
	"github.com/edulink/academic/internal/integration"
	"github.com/edulink/academic/internal/shared/authctx"
	"github.com/edulink/academic/tests/testutil"
)

func TestHTTPPlatformClient(t *testing.T) {
	var gotAuth string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuth = r.Header.Get("Authorization")
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/api/v1/users/" + testutil.TeacherID:
			_ = json.NewEncoder(w).Encode(map[string]any{"user": map[string]any{
				"id": testutil.TeacherID, "full_name": "Ibu Guru", "roles": []string{"teacher"},
			}})
		case "/api/v1/students/" + testutil.StudentID:
			_ = json.NewEncoder(w).Encode(map[string]any{"student": map[string]any{
				"id": testutil.StudentID, "user_id": testutil.StudentUserID, "nis": "123",
			}})
		case "/api/v1/students/by-user/" + testutil.StudentUserID:
			_ = json.NewEncoder(w).Encode(map[string]any{"student": map[string]any{
				"id": testutil.StudentID, "user_id": testutil.StudentUserID,
			}})
		case "/api/v1/settings/assessment.default_passing_grade":
			_ = json.NewEncoder(w).Encode(map[string]any{"setting": map[string]any{"value": 78}})
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	client := integration.NewHTTPPlatformClient(srv.URL, time.Second)
	ctx := authctx.WithIdentity(context.Background(), authctx.Identity{UserID: testutil.OwnerID, RawToken: "token-abc"})
	user, err := client.GetUser(ctx, testutil.TeacherID)
	if err != nil {
		t.Fatalf("get user: %v", err)
	}
	if user.FullName != "Ibu Guru" || gotAuth != "Bearer token-abc" {
		t.Fatalf("user=%+v auth=%q", user, gotAuth)
	}
	st, err := client.GetStudent(ctx, testutil.StudentID)
	if err != nil || st.UserID != testutil.StudentUserID {
		t.Fatalf("student=%+v err=%v", st, err)
	}
	byUser, err := client.GetStudentByUser(ctx, testutil.StudentUserID)
	if err != nil || byUser.ID != testutil.StudentID {
		t.Fatalf("by user=%+v err=%v", byUser, err)
	}
	val, ok, err := client.GetSetting(ctx, "assessment.default_passing_grade")
	if err != nil || !ok || val.(float64) != 78 {
		t.Fatalf("setting=%v ok=%v err=%v", val, ok, err)
	}
	if _, ok, err := client.GetSetting(ctx, "missing"); err != nil || ok {
		t.Fatalf("missing setting ok=%v err=%v", ok, err)
	}
	if _, err := client.GetStudent(ctx, "missing"); err != integration.ErrNotFound {
		t.Fatalf("expected ErrNotFound, got %v", err)
	}
	if _, err := client.ListChildren(ctx, testutil.ParentID); err != integration.ErrUnavailable {
		t.Fatalf("expected ErrUnavailable, got %v", err)
	}
}

func TestUnavailablePlatformClient(t *testing.T) {
	client := integration.NewHTTPPlatformClient("", time.Second)
	ctx := context.Background()
	if _, err := client.GetUser(ctx, testutil.TeacherID); err != integration.ErrUnavailable {
		t.Fatalf("expected unavailable, got %v", err)
	}
	if _, err := client.GetStudent(ctx, testutil.StudentID); err != integration.ErrUnavailable {
		t.Fatalf("expected unavailable, got %v", err)
	}
	if _, ok, err := client.GetSetting(ctx, "k"); err != integration.ErrUnavailable || ok {
		t.Fatalf("expected unavailable, got ok=%v err=%v", ok, err)
	}
}

func TestThresholdResolverUsesSettingsThenConfig(t *testing.T) {
	fake := testutil.NewFakePlatform()
	fake.Settings = map[string]any{
		"assessment.default_passing_grade":    76.0,
		"assessment.weight_daily":             "0.5",
		"assessment.completeness_min":         0.6,
		"assessment.max_remedial_per_subject": 3,
		"storage.material_max_upload_mb":      8,
	}
	cfg := conf.Default().Academic
	resolver := integration.NewResolver(cfg, fake)
	ctx := context.Background()
	if got := resolver.DefaultPassingGrade(ctx, testutil.OrgID); got != 76 {
		t.Fatalf("kkm = %v", got)
	}
	weights := resolver.Weights(ctx, testutil.OrgID)
	if weights.Daily != 0.5 || weights.Midterm != cfg.WeightMidterm || weights.Final != cfg.WeightFinal {
		t.Fatalf("weights = %+v", weights)
	}
	if got := resolver.CompletenessMin(ctx, testutil.OrgID); got != 0.6 {
		t.Fatalf("completeness = %v", got)
	}
	if got := resolver.MaxRemedialPerSubject(ctx, testutil.OrgID); got != 3 {
		t.Fatalf("remedial = %v", got)
	}
	if got := resolver.MaterialMaxUploadMB(ctx, testutil.OrgID); got != 8 {
		t.Fatalf("upload = %v", got)
	}
	if got := resolver.VideoSegmentSeconds(ctx, testutil.OrgID); got != cfg.VideoSegmentSeconds {
		t.Fatalf("segment = %v", got)
	}
}

func TestStorageDrivers(t *testing.T) {
	ctx := context.Background()
	for _, tc := range []struct {
		name string
		new  func(t *testing.T) integration.Storage
	}{
		{"memory", func(t *testing.T) integration.Storage { return integration.NewMemoryStorage() }},
		{"fs", func(t *testing.T) integration.Storage {
			s, err := integration.NewFSStorage(t.TempDir())
			if err != nil {
				t.Fatal(err)
			}
			return s
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := tc.new(t)
			if err := s.Put(ctx, "materials/abc.pdf", []byte("hello"), "application/pdf"); err != nil {
				t.Fatal(err)
			}
			ok, err := s.Exists(ctx, "materials/abc.pdf")
			if err != nil || !ok {
				t.Fatalf("exists=%v err=%v", ok, err)
			}
			data, err := s.Get(ctx, "materials/abc.pdf")
			if err != nil || string(data) != "hello" {
				t.Fatalf("data=%q err=%v", data, err)
			}
			if err := s.Put(ctx, "videos/org/vid/seg0.ts", []byte("x"), "video/mp2t"); err != nil {
				t.Fatal(err)
			}
			if err := s.DeletePrefix(ctx, "videos/org/vid/"); err != nil {
				t.Fatal(err)
			}
			ok, _ = s.Exists(ctx, "videos/org/vid/seg0.ts")
			if ok {
				t.Fatal("prefix delete failed")
			}
			if err := s.Delete(ctx, "materials/abc.pdf"); err != nil {
				t.Fatal(err)
			}
			if err := s.Delete(ctx, "materials/abc.pdf"); err != nil {
				t.Fatalf("delete missing should be idempotent: %v", err)
			}
		})
	}
	if _, err := integration.NewStorage("bogus", ""); err == nil {
		t.Fatal("expected unsupported storage error")
	}
	if _, err := integration.NewFSStorage(filepath.Join(t.TempDir(), "sub")); err != nil {
		t.Fatalf("fs storage create: %v", err)
	}
}

func TestRenderReportPDF(t *testing.T) {
	pdf := integration.RenderReportPDF("SMA Demo", "Budi", "2026/2027", map[string]any{
		"overall_average": 81.5,
		"subjects": []any{
			map[string]any{"subject_name": "Matematika", "final_score": 82, "predicate": "B", "passing_grade": 75},
		},
	})
	text := string(pdf)
	if !strings.HasPrefix(text, "%PDF-1.4") || !strings.HasSuffix(text, "%%EOF\n") {
		t.Fatal("invalid PDF envelope")
	}
	if !strings.Contains(text, "Budi") || !strings.Contains(text, "Matematika") {
		t.Fatal("PDF missing content")
	}
	if _, err := os.Stat(filepath.Join(t.TempDir(), "none")); err == nil {
		t.Fatal("unexpected file")
	}
}
