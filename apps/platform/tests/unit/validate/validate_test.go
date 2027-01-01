package validate_test

import (
	"testing"

	"github.com/edulink/platform/internal/shared/validate"
)

func TestEmail(t *testing.T) {
	if got, ok := validate.Email("  Admin@Example.COM "); !ok || got != "admin@example.com" {
		t.Fatalf("Email valid = %q, %v", got, ok)
	}
	for _, raw := range []string{"", "not-an-email", "a b@example.com", "admin@example.com extra"} {
		if _, ok := validate.Email(raw); ok {
			t.Fatalf("Email(%q) accepted invalid input", raw)
		}
	}
}

func TestTextValidation(t *testing.T) {
	if got, ok := validate.RequiredText("  hello  ", 10); !ok || got != "hello" {
		t.Fatalf("RequiredText = %q, %v", got, ok)
	}
	if _, ok := validate.RequiredText("   ", 10); ok {
		t.Fatal("RequiredText accepted blank input")
	}
	if _, ok := validate.RequiredText("abcdefghijk", 10); ok {
		t.Fatal("RequiredText accepted too long input")
	}
	if got, ok := validate.OptionalText("  ", 10); !ok || got != "" {
		t.Fatalf("OptionalText blank = %q, %v", got, ok)
	}
	if _, ok := validate.OptionalText("abcdefghijk", 10); ok {
		t.Fatal("OptionalText accepted too long input")
	}
}

func TestDateYearOneOfUUID(t *testing.T) {
	if got, ok := validate.Date(" 2026-08-17 "); !ok || got != "2026-08-17" {
		t.Fatalf("Date = %q, %v", got, ok)
	}
	if _, ok := validate.Date("2026-02-30"); ok {
		t.Fatal("Date accepted invalid calendar date")
	}
	if got, ok := validate.Year("2026"); !ok || got != "2026" {
		t.Fatalf("Year = %q, %v", got, ok)
	}
	if _, ok := validate.Year("26"); ok {
		t.Fatal("Year accepted 2 digits")
	}
	if got, ok := validate.OneOf(" TECHNICAL ", "technical", "billing"); !ok || got != "technical" {
		t.Fatalf("OneOf = %q, %v", got, ok)
	}
	if _, ok := validate.OneOf("other", "technical", "billing"); ok {
		t.Fatal("OneOf accepted invalid value")
	}
	if !validate.IsUUID("11111111-1111-4111-8111-111111111111") {
		t.Fatal("IsUUID rejected canonical uuid")
	}
	if validate.IsUUID("not-a-uuid") {
		t.Fatal("IsUUID accepted invalid uuid")
	}
}
