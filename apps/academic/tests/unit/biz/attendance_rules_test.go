package biz_test

import (
	"strings"
	"testing"
	"time"

	attendancebiz "github.com/edulink/academic/internal/feature/attendance/biz"
)

func TestAttendanceQRRules(t *testing.T) {
	now := time.Date(2027, 1, 1, 8, 0, 30, 0, time.UTC)
	secret, err := attendancebiz.NewQRSecret()
	if err != nil || len(secret) < 32 {
		t.Fatalf("secret = %q, %v", secret, err)
	}
	bucket, err := attendancebiz.BucketFor(now, 20)
	if err != nil {
		t.Fatalf("bucket: %v", err)
	}
	token := attendancebiz.MakeQRToken("session-1", secret, bucket)
	if !strings.HasPrefix(token, "v1|session-1|"+itoa(bucket)+"|") {
		t.Fatalf("token = %q", token)
	}
	if ok, reason := attendancebiz.VerifyQRToken(token, "session-1", secret, now, 20, 1); !ok || reason != "OK" {
		t.Fatalf("verify current = %v %s", ok, reason)
	}
	// One grace bucket back is accepted, two buckets back is expired.
	back := attendancebiz.MakeQRToken("session-1", secret, bucket-1)
	if ok, reason := attendancebiz.VerifyQRToken(back, "session-1", secret, now, 20, 1); !ok || reason != "OK" {
		t.Fatalf("verify grace = %v %s", ok, reason)
	}
	expired := attendancebiz.MakeQRToken("session-1", secret, bucket-2)
	if ok, reason := attendancebiz.VerifyQRToken(expired, "session-1", secret, now, 20, 1); ok || reason != "QR_EXPIRED" {
		t.Fatalf("verify expired = %v %s", ok, reason)
	}
	if ok, reason := attendancebiz.VerifyQRToken(token, "session-2", secret, now, 20, 1); ok || reason != "QR_INVALID" {
		t.Fatalf("wrong session = %v %s", ok, reason)
	}
	if ok, reason := attendancebiz.VerifyQRToken(token, "session-1", "other", now, 20, 1); ok || reason != "QR_INVALID" {
		t.Fatalf("wrong secret = %v %s", ok, reason)
	}
	if ok, reason := attendancebiz.VerifyQRToken("", "session-1", secret, now, 20, 1); ok || reason != "QR_INVALID" {
		t.Fatalf("empty token = %v %s", ok, reason)
	}
	expires := attendancebiz.TokenExpiresAt(now, 20, 1)
	if !expires.After(now) {
		t.Fatalf("expires = %v", expires)
	}
}

func TestAttendanceGeofenceRules(t *testing.T) {
	centerLat, centerLng := -6.2, 106.8
	lat, lng := -6.2001, 106.8001
	radius := 100
	acc := 10.0
	gc := attendancebiz.CheckGeofence(&centerLat, &centerLng, &radius, &lat, &lng, &acc, 100)
	if !gc.OK || gc.DistanceM == nil || *gc.DistanceM > 100 || gc.Reason != "" {
		t.Fatalf("inside geofence = %+v", gc)
	}
	farLat, farLng := -6.3, 106.9
	gc = attendancebiz.CheckGeofence(&centerLat, &centerLng, &radius, &farLat, &farLng, &acc, 100)
	if gc.OK || gc.Reason != "OUTSIDE_GEOFENCE" || gc.DistanceM == nil {
		t.Fatalf("outside geofence = %+v", gc)
	}
	badAcc := 500.0
	gc = attendancebiz.CheckGeofence(&centerLat, &centerLng, &radius, &lat, &lng, &badAcc, 100)
	if gc.OK || gc.Reason != "LOCATION_INACCURATE" {
		t.Fatalf("inaccurate = %+v", gc)
	}
	gc = attendancebiz.CheckGeofence(&centerLat, &centerLng, &radius, nil, nil, &acc, 100)
	if gc.OK || gc.Reason != "LOCATION_REQUIRED" {
		t.Fatalf("missing location = %+v", gc)
	}
	gc = attendancebiz.CheckGeofence(nil, nil, &radius, &lat, &lng, &acc, 100)
	if gc.OK || gc.Reason != "LOCATION_REQUIRED" {
		t.Fatalf("missing center = %+v", gc)
	}
	if attendancebiz.ValidCoordinates(&centerLat, &centerLng) != true {
		t.Fatal("valid coordinates rejected")
	}
	badLat := 100.0
	if attendancebiz.ValidCoordinates(&badLat, &centerLng) {
		t.Fatal("invalid latitude accepted")
	}
}

func TestAttendanceRulesAndOfflineReconciliation(t *testing.T) {
	start, end, err := attendancebiz.LessonPeriodBounds("2027-01-01", "07:00", "08:00", "Asia/Jakarta")
	if err != nil {
		t.Fatalf("bounds: %v", err)
	}
	if start.UTC().Format(time.RFC3339) != "2027-01-01T00:00:00Z" || end.UTC().Format(time.RFC3339) != "2027-01-01T01:00:00Z" {
		t.Fatalf("bounds = %v .. %v", start, end)
	}
	if _, _, err := attendancebiz.LessonPeriodBounds("2027-01-01", "08:00", "07:00", "Asia/Jakarta"); err == nil {
		t.Fatal("expected invalid time range error")
	}
	before := start.Add(-time.Minute)
	during := start.Add(10 * time.Minute)
	after := end.Add(time.Minute)
	if got := attendancebiz.SessionPhase(before, &start, &end); got != "before" {
		t.Fatalf("phase before = %s", got)
	}
	if got := attendancebiz.SessionPhase(during, &start, &end); got != "during" {
		t.Fatalf("phase during = %s", got)
	}
	if got := attendancebiz.SessionPhase(after, &start, &end); got != "after" {
		t.Fatalf("phase after = %s", got)
	}
	if got := attendancebiz.SessionPhase(after, nil, nil); got != "unscheduled" {
		t.Fatalf("phase unscheduled = %s", got)
	}
	if attendancebiz.EditRequiresReason(during, &end, nil) {
		t.Fatal("during lesson should not require reason")
	}
	if !attendancebiz.EditRequiresReason(after, &end, nil) {
		t.Fatal("after lesson should require reason")
	}
	if _, err := attendancebiz.ResolveEditReason(true, "  "); err == nil {
		t.Fatal("expected REASON_REQUIRED")
	} else if re, ok := err.(*attendancebiz.RuleError); !ok || re.Code != "REASON_REQUIRED" {
		t.Fatalf("reason error = %v", err)
	}
	if reason, err := attendancebiz.ResolveEditReason(true, " koreksi "); err != nil || reason != "koreksi" {
		t.Fatalf("reason = %q %v", reason, err)
	}
	arrived, err := attendancebiz.ParseArrivedAt("2027-01-01T08:00:00Z")
	if err != nil || arrived == nil {
		t.Fatalf("parse arrived: %v", err)
	}
	resolved := attendancebiz.ResolveArrivedAt("hadir", arrived, time.Now())
	if resolved == nil || !resolved.Equal(*arrived) {
		t.Fatalf("resolved arrived = %v", resolved)
	}
	if got := attendancebiz.ResolveArrivedAt("sakit", arrived, time.Now()); got != nil {
		t.Fatalf("sick arrived = %v", got)
	}
	if _, err := attendancebiz.ParseArrivedAt("bad-date"); err == nil {
		t.Fatal("expected bad arrived error")
	}
	if err := attendancebiz.ValidateStatusAndNote("izin", ""); err == nil {
		t.Fatal("expected note required for izin")
	}
	if err := attendancebiz.ValidateStatusAndNote("hadir", ""); err != nil {
		t.Fatalf("hadir note optional: %v", err)
	}

	now := time.Date(2027, 1, 2, 8, 0, 0, 0, time.UTC)
	existing := map[string]attendancebiz.ExistingState{
		"stu-1": {Status: "hadir", At: now},
		"stu-2": {Status: "sakit", At: now},
	}
	incoming := []attendancebiz.OfflineItem{
		{StudentID: "stu-1", Status: "hadir", RecordedAt: now},                // same status -> skip
		{StudentID: "stu-2", Status: "sakit", RecordedAt: now},                // same -> skip
		{StudentID: "stu-3", Status: "izin", RecordedAt: now.Add(-time.Hour)}, // new -> apply
	}
	applied, conflicts := attendancebiz.ReconcileOffline(incoming, existing)
	if len(applied) != 1 || applied[0].StudentID != "stu-3" || len(conflicts) != 0 {
		t.Fatalf("applied=%+v conflicts=%+v", applied, conflicts)
	}
	incoming2 := []attendancebiz.OfflineItem{
		{StudentID: "stu-1", Status: "alpa", RecordedAt: now.Add(-time.Second)}, // older conflict
		{StudentID: "stu-2", Status: "izin", RecordedAt: now.Add(time.Second)},  // newer wins
	}
	applied, conflicts = attendancebiz.ReconcileOffline(incoming2, existing)
	if len(applied) != 1 || applied[0].StudentID != "stu-2" || len(conflicts) != 1 ||
		conflicts[0].StudentID != "stu-1" || conflicts[0].Reason != "server_newer" {
		t.Fatalf("applied=%+v conflicts=%+v", applied, conflicts)
	}
}

func itoa(v int64) string {
	if v == 0 {
		return "0"
	}
	neg := v < 0
	if neg {
		v = -v
	}
	var digits []byte
	for v > 0 {
		digits = append([]byte{byte('0' + v%10)}, digits...)
		v /= 10
	}
	if neg {
		return "-" + string(digits)
	}
	return string(digits)
}
