package biz_test

import (
	"testing"
	"time"

	academicsbiz "github.com/edulink/academic/internal/feature/academics/biz"
)

func date(y int, m time.Month, d int) time.Time {
	return time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
}

func TestValidatePeriodBoundaries(t *testing.T) {
	rules := academicsbiz.PeriodRules{MinDays: 60, MaxDays: 400, AutoMin: 1, AutoMax: 10}
	if err := academicsbiz.ValidatePeriod(date(2027, 1, 1), date(2027, 3, 2), rules); err != nil {
		t.Fatalf("60-day period should be valid: %v", err)
	}
	if err := academicsbiz.ValidatePeriod(date(2027, 1, 1), date(2027, 3, 1), rules); err == nil {
		t.Fatal("59-day period should be rejected")
	}
	if err := academicsbiz.ValidatePeriod(date(2027, 1, 1), date(2028, 2, 6), rules); err == nil {
		t.Fatal("401-day period should be rejected")
	}
	if err := academicsbiz.ValidatePeriod(date(2027, 1, 2), date(2027, 1, 1), rules); err == nil {
		t.Fatal("end before start must be rejected")
	}
}

func TestYearNameSemesterBoundsAndShifts(t *testing.T) {
	if got := academicsbiz.YearName(date(2027, 1, 1), date(2027, 6, 1)); got != "2027/2028" {
		t.Fatalf("same-year name = %s", got)
	}
	if got := academicsbiz.YearName(date(2026, 7, 1), date(2027, 6, 30)); got != "2026/2027" {
		t.Fatalf("cross-year name = %s", got)
	}
	bounds := academicsbiz.SemesterBounds(date(2026, 7, 1), date(2027, 6, 30))
	if len(bounds) != 2 || bounds[0].Name != "Ganjil" || bounds[1].Name != "Genap" {
		t.Fatalf("bounds = %#v", bounds)
	}
	if bounds[0].Start != date(2026, 7, 1) || bounds[0].End != date(2026, 12, 30) {
		t.Fatalf("ganjil bounds = %v..%v", bounds[0].Start, bounds[0].End)
	}
	if bounds[1].Start != date(2026, 12, 31) || bounds[1].End != date(2027, 6, 30) {
		t.Fatalf("genap bounds = %v..%v", bounds[1].Start, bounds[1].End)
	}

	rules := academicsbiz.PeriodRules{MinDays: 60, MaxDays: 400, AutoMin: 1, AutoMax: 10}
	periods, err := academicsbiz.ShiftedPeriods(date(2028, 2, 29), date(2028, 6, 30), 2, rules)
	if err != nil {
		t.Fatalf("leap shifted periods: %v", err)
	}
	if len(periods) != 2 {
		t.Fatalf("period count = %d", len(periods))
	}
	if periods[0].Name != "2028/2029" || periods[1].Name != "2029/2030" {
		t.Fatalf("names = %s, %s", periods[0].Name, periods[1].Name)
	}
	if periods[1].Start != date(2029, 2, 28) {
		t.Fatalf("leap shift start = %v", periods[1].Start)
	}
	if _, err := academicsbiz.ShiftedPeriods(date(2026, 7, 1), date(2027, 6, 30), 0, rules); err == nil {
		t.Fatal("auto years below min should fail")
	}
	if _, err := academicsbiz.ShiftedPeriods(date(2026, 7, 1), date(2027, 6, 30), 11, rules); err == nil {
		t.Fatal("auto years above max should fail")
	}
}
