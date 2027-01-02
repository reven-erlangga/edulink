package biz

import (
	"context"
	"time"
)

// Repository persists attendance data and exposes the minimal reads needed
// from academic tables (classes, teaching assignments, timetable slots) plus
// the class roster read-model.
type Repository interface {
	// Roster read-model
	ReplaceRoster(ctx context.Context, orgID, schoolID, classID string, students []*RosterStudent) error
	ListRoster(ctx context.Context, orgID, classID string) ([]*RosterStudent, error)
	FindRosterStudent(ctx context.Context, orgID, classID, studentID string) (*RosterStudent, error)

	// Academic directory lookups
	GetClassInfo(ctx context.Context, orgID, classID string) (*ClassInfo, error)
	ClassTeacherAssigned(ctx context.Context, orgID, classID, userID string) (bool, error)
	TeacherClassIDs(ctx context.Context, orgID, userID string) ([]string, error)
	ClassTeacherUserIDs(ctx context.Context, orgID, classID string) ([]string, error)
	UpdateClassGeofence(ctx context.Context, orgID, classID, roomName string, lat, lng *float64, radius *int) error
	GetSlot(ctx context.Context, orgID, slotID string) (*SlotInfo, error)
	ListClassDaySlots(ctx context.Context, orgID, classID string, day int) ([]*SlotInfo, error)
	GetSubjectName(ctx context.Context, orgID, subjectID string) (string, error)

	// Sessions
	FindSessionByIdentity(ctx context.Context, orgID, classID, sessionDate, subjectID, slotID string) (*Session, error)
	GetSession(ctx context.Context, orgID, id string) (*Session, error)
	ListSessions(ctx context.Context, orgID, classID string) ([]*Session, error)
	CreateSession(ctx context.Context, session *Session) error
	UpdateSessionSchedule(ctx context.Context, orgID, sessionID, slotID string, periodStart, periodEnd *time.Time) error
	UpdateSessionCheckin(ctx context.Context, sessionID string, now time.Time, userID string, deadline time.Time, secret string, rotation int, geoLat, geoLng *float64, geoRadiusM *int, mode string) error
	MarkSessionSubmitted(ctx context.Context, orgID, sessionID string, now time.Time) error

	// Records
	ListRecords(ctx context.Context, orgID, sessionID string, allowedStudentIDs []string) ([]*Record, error)
	GetRecord(ctx context.Context, orgID, recordID string) (*Record, error)
	GetRecordBySessionStudent(ctx context.Context, orgID, sessionID, studentID string) (*Record, error)
	UpsertRecord(ctx context.Context, record *Record) error

	// Check-ins
	CreateCheckinIfAbsent(ctx context.Context, checkin *Checkin) (bool, error)
	GetCheckin(ctx context.Context, orgID, sessionID, studentID string) (*Checkin, error)
	ListCheckins(ctx context.Context, orgID, sessionID string) ([]*Checkin, error)

	// Attachments
	CreateAttachment(ctx context.Context, attachment *Attachment) error
	GetAttachment(ctx context.Context, orgID, id string) (*Attachment, error)
	ListAttachments(ctx context.Context, orgID string, recordIDs []string) ([]*Attachment, error)
	SoftDeleteAttachment(ctx context.Context, orgID, id string, at time.Time) error

	// Histories
	AddHistory(ctx context.Context, history *History) error
	ListHistories(ctx context.Context, orgID, modelType string, modelIDs []string) ([]*History, error)

	// Offline sync
	GetSyncLog(ctx context.Context, idempotencyKey string) (*SyncLog, error)
	CreateSyncLog(ctx context.Context, log *SyncLog) error

	// Student/parent and recap views
	ListStudentAttendanceRows(ctx context.Context, orgID, studentID, fromDate, toDate, sessionID string) ([]*StudentAttendanceRow, error)
	RecapRows(ctx context.Context, orgID string, year, month int, classID string, schoolIDs []string) ([]*RecapRow, error)

	// Absence excuses (student/parent submitted, teacher decided)
	CreateExcuse(ctx context.Context, excuse *Excuse) error
	UpdateExcuse(ctx context.Context, excuse *Excuse) error
	GetExcuse(ctx context.Context, orgID, id string) (*Excuse, error)
	FindPendingExcuse(ctx context.Context, orgID, sessionID, studentID string) (*Excuse, error)
	ListExcuses(ctx context.Context, orgID, classID, state string) ([]*Excuse, error)
}
