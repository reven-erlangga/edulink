// Package biz contains the attendance feature entities, pure rules (QR,
// geofence, phase/reason, offline reconciliation), repository contract, and
// usecases adapted from backend/app/features/attendance.
package biz

import "time"

// Session is an attendance session for a class/date/subject/slot.
type Session struct {
	ID                 string     `json:"id"`
	OrgID              string     `json:"org_id"`
	SchoolID           string     `json:"school_id"`
	ClassID            string     `json:"class_id"`
	SubjectID          string     `json:"subject_id"`
	SessionDate        string     `json:"session_date"`
	Status             string     `json:"status"`
	CheckinEnabled     bool       `json:"checkin_enabled"`
	CheckinMode        string     `json:"checkin_mode"`
	CheckinDeadline    *time.Time `json:"checkin_deadline"`
	OpenedAt           *time.Time `json:"opened_at"`
	OpenedBy           string     `json:"opened_by,omitempty"`
	ClosedAt           *time.Time `json:"closed_at"`
	QRSecret           string     `json:"-"`
	QRRotationSeconds  *int       `json:"qr_rotation_seconds,omitempty"`
	GeoLat             *float64   `json:"geo_lat"`
	GeoLng             *float64   `json:"geo_lng"`
	GeoRadiusM         *int       `json:"geo_radius_m"`
	TimetableSlotID    string     `json:"timetable_slot_id"`
	PeriodStartAt      *time.Time `json:"period_start_at"`
	PeriodEndAt        *time.Time `json:"period_end_at"`
	SubmittedAt        *time.Time `json:"submitted_at"`
	RecordedBy         string     `json:"recorded_by,omitempty"`
	CreatedAt          time.Time  `json:"created_at"`
	UpdatedAt          time.Time  `json:"updated_at"`
	CheckinCount       int        `json:"checkin_count"`
	ClassName          string     `json:"class_name"`
	SubjectName        string     `json:"subject_name"`
	Phase              string     `json:"phase"`
	EditRequiresReason bool       `json:"edit_requires_reason"`
}

// Record is one student's attendance in a session.
type Record struct {
	ID          string        `json:"id"`
	OrgID       string        `json:"org_id"`
	SchoolID    string        `json:"school_id"`
	SessionID   string        `json:"session_id"`
	StudentID   string        `json:"student_id"`
	Status      string        `json:"status"`
	Note        string        `json:"note"`
	Source      string        `json:"source"`
	ArrivedAt   *time.Time    `json:"arrived_at"`
	EditedBy    string        `json:"edited_by,omitempty"`
	EditedAt    *time.Time    `json:"edited_at"`
	CreatedAt   time.Time     `json:"created_at"`
	UpdatedAt   time.Time     `json:"updated_at"`
	Attachments []*Attachment `json:"attachments"`
	History     []*History    `json:"history"`
}

// Checkin is a student QR/push check-in record.
type Checkin struct {
	ID          string    `json:"id"`
	OrgID       string    `json:"org_id"`
	SchoolID    string    `json:"school_id"`
	SessionID   string    `json:"session_id"`
	StudentID   string    `json:"student_id"`
	Method      string    `json:"method"`
	Status      string    `json:"status"`
	GeoOK       bool      `json:"geo_ok"`
	DistanceM   *int      `json:"distance_m"`
	AccuracyM   *int      `json:"accuracy_m"`
	CheckedInAt time.Time `json:"checked_in_at"`
}

// Attachment is an evidence file attached to an attendance record.
type Attachment struct {
	ID         string    `json:"id"`
	OrgID      string    `json:"org_id"`
	SchoolID   string    `json:"school_id"`
	RecordID   string    `json:"record_id"`
	StorageKey string    `json:"storage_key"`
	URL        string    `json:"url"`
	FileName   string    `json:"file_name"`
	MimeType   string    `json:"mime_type"`
	SizeBytes  *int64    `json:"size_bytes"`
	UploadedBy string    `json:"uploaded_by,omitempty"`
	CreatedAt  time.Time `json:"created_at"`
	DeletedAt  *time.Time
}

// History is a generic model history row.
type History struct {
	ID          string    `json:"id"`
	OrgID       string    `json:"org_id"`
	SchoolID    string    `json:"school_id"`
	ModelType   string    `json:"model_type"`
	ModelID     string    `json:"model_id"`
	Action      string    `json:"action"`
	ChangesJSON string    `json:"changes_json"`
	MetaJSON    string    `json:"meta_json"`
	Reason      string    `json:"reason"`
	ActorUserID string    `json:"actor_user_id,omitempty"`
	CreatedAt   time.Time `json:"created_at"`
	ChangesRaw  string    `json:"-"`
	MetaRaw     string    `json:"-"`
}

// SyncLog is the idempotency log for offline attendance sync.
type SyncLog struct {
	ID             string
	OrgID          string
	SchoolID       string
	IdempotencyKey string
	UserID         string
	Status         string
	SyncedCount    int
	ConflictCount  int
	CreatedAt      time.Time
}

// RosterStudent is the class roster read-model (platform student summary).
type RosterStudent struct {
	ID        string    `json:"id"`
	OrgID     string    `json:"org_id"`
	SchoolID  string    `json:"school_id"`
	ClassID   string    `json:"class_id"`
	StudentID string    `json:"student_id"`
	NIS       string    `json:"nis"`
	FullName  string    `json:"full_name"`
	UserID    string    `json:"user_id"`
	UpdatedAt time.Time `json:"updated_at"`
}

// Excuse is a student/parent absence request (izin/sakit) awaiting teacher decision.
type Excuse struct {
	ID          string     `json:"id"`
	OrgID       string     `json:"org_id"`
	SchoolID    string     `json:"school_id"`
	SessionID   string     `json:"session_id"`
	ClassID     string     `json:"class_id"`
	StudentID   string     `json:"student_id"`
	Status      string     `json:"status"`
	Note        string     `json:"note"`
	State       string     `json:"state"`
	SubmittedBy string     `json:"submitted_by,omitempty"`
	DecidedBy   string     `json:"decided_by,omitempty"`
	DecidedAt   *time.Time `json:"decided_at"`
	CreatedAt   time.Time  `json:"created_at"`
	UpdatedAt   time.Time  `json:"updated_at"`
}

// ClassGeo is the attendance class geofence override stored on cls.
type ClassGeo struct {
	ClassID   string   `json:"class_id"`
	OrgID     string   `json:"org_id"`
	SchoolID  string   `json:"school_id"`
	RoomName  string   `json:"room_name"`
	Latitude  *float64 `json:"latitude"`
	Longitude *float64 `json:"longitude"`
	RadiusM   *int     `json:"radius_m"`
}

// ClassInfo is minimal class metadata needed by attendance.
type ClassInfo struct {
	ID                string
	OrgID             string
	SchoolID          string
	Name              string
	RoomName          string
	Latitude          *float64
	Longitude         *float64
	RadiusM           *int
	HomeroomTeacherID string
}

// SlotInfo is a timetable slot summary.
type SlotInfo struct {
	ID        string
	SchoolID  string
	ClassID   string
	SubjectID string
	TeacherID string
	DayOfWeek int
	StartTime string
	EndTime   string
	Room      string
}

// StudentAttendanceSession is per-lesson attendance for a student/parent.
type StudentAttendanceSession struct {
	SessionID     string        `json:"session_id"`
	RecordID      string        `json:"record_id,omitempty"`
	SessionDate   string        `json:"session_date"`
	ClassID       string        `json:"class_id"`
	ClassName     string        `json:"class_name"`
	SubjectID     string        `json:"subject_id,omitempty"`
	SubjectName   string        `json:"subject_name"`
	StartTime     string        `json:"start_time"`
	EndTime       string        `json:"end_time"`
	Room          string        `json:"room"`
	TeacherName   string        `json:"teacher_name"`
	PeriodStartAt *time.Time    `json:"period_start_at"`
	PeriodEndAt   *time.Time    `json:"period_end_at"`
	Status        string        `json:"status"`
	Note          string        `json:"note"`
	Source        string        `json:"source"`
	ArrivedAt     *time.Time    `json:"arrived_at"`
	CheckedInAt   *time.Time    `json:"checked_in_at"`
	CheckinMethod string        `json:"checkin_method"`
	Attachments   []*Attachment `json:"attachments"`
	History       []*History    `json:"history"`
}

// QrToken is a dynamic QR token response.
type QrToken struct {
	Token           string `json:"token"`
	ExpiresAt       string `json:"expires_at"`
	RotationSeconds int    `json:"rotation_seconds"`
	CheckinDeadline string `json:"checkin_deadline"`
}

// CheckinInfo is the student check-in screen payload.
type CheckinInfo struct {
	SessionID        string `json:"session_id"`
	ClassName        string `json:"class_name"`
	StudentName      string `json:"student_name"`
	SessionDate      string `json:"session_date"`
	CheckinMode      string `json:"checkin_mode"`
	CheckinActive    bool   `json:"checkin_active"`
	CheckinDeadline  string `json:"checkin_deadline"`
	AlreadyCheckedIn bool   `json:"already_checked_in"`
	MyStatus         string `json:"my_status"`
	MyCheckedInAt    string `json:"my_checked_in_at"`
}

// CheckinResult is the result of a student check-in.
type CheckinResult struct {
	Status           string `json:"status"`
	Message          string `json:"message"`
	StudentID        string `json:"student_id"`
	StudentName      string `json:"student_name"`
	CheckedInAt      string `json:"checked_in_at"`
	DistanceM        *int   `json:"distance_m"`
	AlreadyCheckedIn bool   `json:"already_checked_in"`
}

// LiveStudent is a roster student with live check-in/record state.
type LiveStudent struct {
	StudentID     string  `json:"student_id"`
	StudentName   string  `json:"student_name"`
	NIS           string  `json:"nis"`
	Status        string  `json:"status"`
	Note          string  `json:"note"`
	Source        string  `json:"source"`
	CheckedInAt   *string `json:"checked_in_at"`
	CheckinMethod string  `json:"checkin_method"`
}

// Live is the teacher monitoring payload.
type Live struct {
	Session      *Session      `json:"session"`
	Students     []LiveStudent `json:"students"`
	CheckinCount int           `json:"checkin_count"`
}

// RecapRow is a monthly attendance recap row per student.
type RecapRow struct {
	StudentID string `json:"-"`
	ClassID   string `json:"-"`
	NIS       string `json:"nis"`
	Name      string `json:"name"`
	Hadir     int    `json:"hadir"`
	Terlambat int    `json:"terlambat"`
	Sakit     int    `json:"sakit"`
	Izin      int    `json:"izin"`
	Alpa      int    `json:"alpa"`
}

// SyncResult is the offline attendance sync response.
type SyncResult struct {
	IdempotencyKey string `json:"idempotency_key"`
	Status         string `json:"status"`
	SyncedCount    int    `json:"synced_count"`
	ConflictCount  int    `json:"conflict_count"`
	ConflictsJSON  string `json:"conflicts_json"`
}

// OfflineItem is one offline attendance item.
type OfflineItem struct {
	StudentID  string
	Status     string
	RecordedAt time.Time
	Notes      string
}

// OfflineConflict describes a rejected offline item.
type OfflineConflict struct {
	StudentID      string `json:"student_id"`
	IncomingStatus string `json:"incoming_status"`
	ServerStatus   string `json:"server_status"`
	Reason         string `json:"reason"`
}

// AttendanceItemInput is a bulk/submit attendance item.
type AttendanceItemInput struct {
	StudentID string
	Status    string
	Note      string
	Source    string
	ArrivedAt string
}

// CreateSessionInput creates/fetches an attendance session.
type CreateSessionInput struct {
	ClassID         string
	SessionDate     string
	SubjectID       string
	CheckinEnabled  bool
	CheckinMode     string
	TimetableSlotID string
}

// RosterInput is one roster student input.
type RosterInput struct {
	StudentID string `json:"student_id"`
	NIS       string `json:"nis"`
	FullName  string `json:"full_name"`
	UserID    string `json:"user_id"`
}

// AttachmentInput attaches an uploaded file to a record.
type AttachmentInput struct {
	StorageKey string
	FileName   string
	MimeType   string
	SizeBytes  *int64
}

// UploadResult is returned by attachment upload.
type UploadResult struct {
	StorageKey string `json:"storage_key"`
	URL        string `json:"url"`
	FileName   string `json:"file_name"`
	MimeType   string `json:"mime_type"`
	SizeBytes  int64  `json:"size_bytes"`
}

// StudentAttendanceRow is a joined attendance session + record row for a student.
type StudentAttendanceRow struct {
	SchoolID      string
	SessionID     string
	RecordID      string
	SessionDate   string
	ClassID       string
	ClassName     string
	SubjectID     string
	SubjectName   string
	StartTime     string
	EndTime       string
	Room          string
	TeacherName   string
	PeriodStartAt *time.Time
	PeriodEndAt   *time.Time
	Status        string
	Note          string
	Source        string
	ArrivedAt     *time.Time
	CheckedInAt   *time.Time
	CheckinMethod string
}
