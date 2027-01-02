package data_test

import (
	"context"
	"net/http"
	"os"
	"regexp"
	"sort"
	"testing"

	"github.com/edulink/auth/internal/feature/auth/biz"
	"github.com/edulink/auth/internal/feature/auth/data"
)

var templatePlaceholder = regexp.MustCompile(`\{\{\s*([a-zA-Z0-9_]+)\s*\}\}`)

// TestPasswordResetTemplateContract guards the link between the Plunk email
// template shipped in infra/plunk/templates/password-reset.html and the
// transient variables sent by the auth service. Every template placeholder
// must be supplied by SendPasswordReset.
func TestPasswordResetTemplateContract(t *testing.T) {
	raw, err := os.ReadFile("../../../../../infra/plunk/templates/password-reset.html")
	if err != nil {
		t.Fatalf("read password reset template: %v", err)
	}
	matches := templatePlaceholder.FindAllStringSubmatch(string(raw), -1)
	if len(matches) == 0 {
		t.Fatalf("template has no placeholders")
	}
	placeholders := map[string]bool{}
	for _, m := range matches {
		placeholders[m[1]] = true
	}

	srv, requests := newFakePlunkServer(t, func(w http.ResponseWriter, _ *http.Request, _ map[string]any) {
		_, _ = w.Write([]byte(`{"success":true}`))
	})
	client := data.NewPlunkClient(testPlunkConfig(srv.URL))
	if err := client.SendPasswordReset(context.Background(), biz.PasswordResetEmail{
		ToEmail:        "teacher@demo.sch.id",
		ToName:         "Demo teacher",
		Tenant:         "demo",
		ResetURL:       "http://demo.localhost:4321/auth/forgot-password?token=T1",
		LoginURL:       "http://demo.localhost:4321/auth/login",
		ExpiresMinutes: 30,
	}); err != nil {
		t.Fatalf("SendPasswordReset: %v", err)
	}
	if len(*requests) != 1 {
		t.Fatalf("requests = %d, want 1", len(*requests))
	}
	data := (*requests)[0].Body["data"].(map[string]any)

	var missing []string
	for placeholder := range placeholders {
		if _, ok := data[placeholder]; !ok {
			missing = append(missing, placeholder)
		}
	}
	if len(missing) > 0 {
		sort.Strings(missing)
		t.Fatalf("password-reset.html placeholders missing from auth payload: %v", missing)
	}
}
