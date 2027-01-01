package biz

import (
	"fmt"
	"strconv"
	"strings"
	"time"
)

// RuleError carries a stable error code for attendance rule failures.
type RuleError struct {
	Code    string
	Message string
}

func (e *RuleError) Error() string { return e.Message }

var validStatuses = map[string]bool{
	"hadir": true, "terlambat": true, "sakit": true, "izin": true, "alpa": true,
}

var validSources = map[string]bool{"manual": true, "voice": true}

// ValidStatus reports whether status is one of the attendance statuses.
func ValidStatus(status string) bool { return validStatuses[status] }

// ValidSource reports whether source is accepted for manual submits.
func ValidSource(source string) bool { return validSources[source] }

func parseHHMM(value string) (int, bool) {
	v := strings.TrimSpace(value)
	for _, layout := range []string{"15:04", "15:04:05"} {
		if t, err := time.Parse(layout, v); err == nil {
			return t.Hour()*60 + t.Minute(), true
		}
	}
	return 0, false
}

// LessonPeriodBounds converts date + HH:MM ranges in a timezone to UTC bounds.
func LessonPeriodBounds(sessionDate, startHHMM, endHHMM, tzName string) (time.Time, time.Time, error) {
	day, err := time.Parse("2006-01-02", sessionDate)
	if err != nil {
		return time.Time{}, time.Time{}, &RuleError{Code: "BAD_REQUEST", Message: "session_date harus YYYY-MM-DD"}
	}
	startMin, okStart := parseHHMM(startHHMM)
	endMin, okEnd := parseHHMM(endHHMM)
	if !okStart || !okEnd || endMin <= startMin {
		return time.Time{}, time.Time{}, &RuleError{Code: "PRECONDITION_FAILED", Message: "jam jadwal pelajaran tidak valid"}
	}
	loc, err := time.LoadLocation(strings.TrimSpace(tzName))
	if err != nil || strings.TrimSpace(tzName) == "" {
		loc = time.UTC
	}
	start := time.Date(day.Year(), day.Month(), day.Day(), startMin/60, startMin%60, 0, 0, loc).UTC()
	end := time.Date(day.Year(), day.Month(), day.Day(), endMin/60, endMin%60, 0, 0, loc).UTC()
	return start, end, nil
}

// SessionPhase returns before/during/after/unscheduled relative to now.
func SessionPhase(now time.Time, periodStart, periodEnd *time.Time) string {
	if periodEnd == nil {
		return "unscheduled"
	}
	if periodStart != nil && now.Before(*periodStart) {
		return "before"
	}
	if !now.After(*periodEnd) {
		return "during"
	}
	return "after"
}

// EditRequiresReason is true after the lesson end (or after submit for legacy).
func EditRequiresReason(now time.Time, periodEnd, submittedAt *time.Time) bool {
	if periodEnd != nil {
		return now.After(*periodEnd)
	}
	return submittedAt != nil
}

// ResolveEditReason validates the edit reason.
func ResolveEditReason(requiresReason bool, reason string) (string, error) {
	cleaned := strings.TrimSpace(reason)
	if requiresReason && cleaned == "" {
		return "", &RuleError{
			Code:    "REASON_REQUIRED",
			Message: "Alasan wajib diisi untuk mengubah presensi di luar jam pelajaran",
		}
	}
	return cleaned, nil
}

// ParseArrivedAt parses optional ISO-8601/RFC3339 event time.
func ParseArrivedAt(value string) (*time.Time, error) {
	v := strings.TrimSpace(value)
	if v == "" {
		return nil, nil
	}
	for _, layout := range []string{time.RFC3339Nano, time.RFC3339, "2006-01-02T15:04:05"} {
		if t, err := time.Parse(layout, v); err == nil {
			utc := t.UTC()
			return &utc, nil
		}
	}
	return nil, &RuleError{Code: "BAD_REQUEST", Message: "arrived_at harus ISO-8601"}
}

// ResolveArrivedAt sets arrived_at only for present/late statuses.
func ResolveArrivedAt(status string, provided *time.Time, now time.Time) *time.Time {
	if status != "hadir" && status != "terlambat" {
		return nil
	}
	if provided != nil {
		utc := provided.UTC()
		return &utc
	}
	utc := now.UTC()
	return &utc
}

// ExistingState is the server state for offline reconciliation.
type ExistingState struct {
	Status string
	At     time.Time
}

// ReconcileOffline applies last-write-wins with explicit conflicts.
func ReconcileOffline(incoming []OfflineItem, existing map[string]ExistingState) ([]OfflineItem, []OfflineConflict) {
	applied := make([]OfflineItem, 0)
	conflicts := make([]OfflineConflict, 0)
	for _, item := range incoming {
		current, ok := existing[item.StudentID]
		if !ok {
			applied = append(applied, item)
			continue
		}
		if current.Status == item.Status {
			continue
		}
		if !item.RecordedAt.Before(current.At) {
			applied = append(applied, item)
		} else {
			conflicts = append(conflicts, OfflineConflict{
				StudentID: item.StudentID, IncomingStatus: item.Status,
				ServerStatus: current.Status, Reason: "server_newer",
			})
		}
	}
	return applied, conflicts
}

// FormatFloat formats a coordinate consistently for history/audit JSON.
func FormatFloat(v *float64) string {
	if v == nil {
		return ""
	}
	return strconv.FormatFloat(*v, 'f', -1, 64)
}

// ValidateStatusAndNote validates submit item status/note rules.
func ValidateStatusAndNote(status, note string) error {
	if !ValidStatus(status) {
		return fmt.Errorf("invalid status %q", status)
	}
	if (status == "izin" || status == "alpa") && strings.TrimSpace(note) == "" {
		return fmt.Errorf("note required for %s", status)
	}
	return nil
}
