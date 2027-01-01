package biz

import (
	"fmt"
	"time"
)

// CurriculumSeed is the stable curriculum catalogue seeded idempotently.
var CurriculumSeed = []Curriculum{
	{Code: "K13-SD", Name: "Kurikulum 2013 — SD/MI", Description: "K13 jenjang SD/MI (kelas 1–6).", IsActive: true},
	{Code: "K13-SMP", Name: "Kurikulum 2013 — SMP/MTs", Description: "K13 jenjang SMP/MTs (kelas 7–9).", IsActive: true},
	{Code: "K13-SMA", Name: "Kurikulum 2013 — SMA/MA", Description: "K13 jenjang SMA/MA (kelas 10–12).", IsActive: true},
	{Code: "K13-SMK", Name: "Kurikulum 2013 — SMK/MAK", Description: "K13 jenjang SMK/MAK (kelas 10–12 + kejuruan).", IsActive: true},
	{Code: "MERDEKA-SD", Name: "Kurikulum Merdeka — SD/MI", Description: "Merdeka jenjang SD/MI (Fase A–C).", IsActive: true},
	{Code: "MERDEKA-SMP", Name: "Kurikulum Merdeka — SMP/MTs", Description: "Merdeka jenjang SMP/MTs (Fase D).", IsActive: true},
	{Code: "MERDEKA-SMA", Name: "Kurikulum Merdeka — SMA/MA", Description: "Merdeka jenjang SMA/MA (Fase E–F).", IsActive: true},
	{Code: "MERDEKA-SMK", Name: "Kurikulum Merdeka — SMK/MAK", Description: "Merdeka jenjang SMK/MAK (Fase E–F + kejuruan).", IsActive: true},
}

// PeriodRules carries period thresholds resolved from configuration.
type PeriodRules struct {
	MinDays int
	MaxDays int
	AutoMin int
	AutoMax int
}

// Period is a generated academic year period.
type Period struct {
	Name  string
	Start time.Time
	End   time.Time
}

// ValidatePeriod checks end > start and duration bounds.
func ValidatePeriod(start, end time.Time, rules PeriodRules) error {
	if !end.After(start) {
		return fmt.Errorf("tanggal selesai harus setelah tanggal mulai")
	}
	days := int(end.Sub(start).Hours() / 24)
	if days < rules.MinDays || days > rules.MaxDays {
		return fmt.Errorf("durasi periode %d hari di luar kewajaran (%d–%d hari)", days, rules.MinDays, rules.MaxDays)
	}
	return nil
}

// YearName derives the year label from the period dates.
func YearName(start, end time.Time) string {
	if end.Year() != start.Year() {
		return fmt.Sprintf("%d/%d", start.Year(), end.Year())
	}
	return fmt.Sprintf("%d/%d", start.Year(), start.Year()+1)
}

// SemesterBounds splits the period into Ganjil and Genap around the midpoint.
func SemesterBounds(start, end time.Time) []Period {
	mid := start.AddDate(0, 0, int(end.Sub(start).Hours()/24)/2)
	return []Period{
		{Name: "Ganjil", Start: start, End: mid},
		{Name: "Genap", Start: mid.AddDate(0, 0, 1), End: end},
	}
}

func plusOneYear(d time.Time) time.Time {
	next := d.AddDate(1, 0, 0)
	if d.Month() == time.February && d.Day() == 29 && next.Month() != time.February {
		return next.AddDate(0, 0, -1)
	}
	return next
}

// ShiftedPeriods generates count consecutive yearly periods starting at start/end.
func ShiftedPeriods(start, end time.Time, count int, rules PeriodRules) ([]Period, error) {
	if err := ValidatePeriod(start, end, rules); err != nil {
		return nil, err
	}
	if count < rules.AutoMin || count > rules.AutoMax {
		return nil, fmt.Errorf("jumlah tahun otomatis harus %d–%d", rules.AutoMin, rules.AutoMax)
	}
	out := make([]Period, 0, count)
	s, e := start, end
	for i := 0; i < count; i++ {
		out = append(out, Period{Name: YearName(s, e), Start: s, End: e})
		s, e = plusOneYear(s), plusOneYear(e)
	}
	return out, nil
}
