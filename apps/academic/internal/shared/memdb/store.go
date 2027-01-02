// Package memdb provides a shared in-memory table store used by the memory
// repositories of the academic features (dev/tests).
package memdb

import (
	"sync"

	academicsbiz "github.com/edulink/academic/internal/feature/academics/biz"
	assessmentsbiz "github.com/edulink/academic/internal/feature/assessments/biz"
	assignmentsbiz "github.com/edulink/academic/internal/feature/assignments/biz"
	attendancebiz "github.com/edulink/academic/internal/feature/attendance/biz"
)

// Store holds all tables shared across academic feature repositories.
type Store struct {
	Mu sync.RWMutex

	Curricula     map[string]*academicsbiz.Curriculum
	Years         map[string]*academicsbiz.AcademicYear
	Semesters     map[string]*academicsbiz.Semester
	Subjects      map[string]*academicsbiz.Subject
	Classes       map[string]*academicsbiz.Class
	ClassSubjects map[string]*academicsbiz.ClassSubject
	Slots         map[string]*academicsbiz.TimetableSlot

	Assessments map[string]*assessmentsbiz.Assessment
	Grades      map[string]*assessmentsbiz.Grade
	ReportCards map[string]*assessmentsbiz.ReportCard

	Assignments map[string]*assignmentsbiz.Assignment
	Submissions map[string]*assignmentsbiz.Submission
	Materials   map[string]*assignmentsbiz.Material
	Attachments map[string]*assignmentsbiz.MaterialAttachment
	Videos      map[string]*assignmentsbiz.LearningVideo

	AttendanceSessions    map[string]*attendancebiz.Session
	AttendanceRecords     map[string]*attendancebiz.Record
	AttendanceCheckins    map[string]*attendancebiz.Checkin
	AttendanceAttachments map[string]*attendancebiz.Attachment
	AttendanceHistories   map[string]*attendancebiz.History
	AttendanceSync        map[string]*attendancebiz.SyncLog
	Roster                map[string]*attendancebiz.RosterStudent
	ClassGeo              map[string]*attendancebiz.ClassGeo
	Excuses               map[string]*attendancebiz.Excuse
}

// NewStore creates a new empty shared store.
func NewStore() *Store {
	return &Store{
		Curricula:     map[string]*academicsbiz.Curriculum{},
		Years:         map[string]*academicsbiz.AcademicYear{},
		Semesters:     map[string]*academicsbiz.Semester{},
		Subjects:      map[string]*academicsbiz.Subject{},
		Classes:       map[string]*academicsbiz.Class{},
		ClassSubjects: map[string]*academicsbiz.ClassSubject{},
		Slots:         map[string]*academicsbiz.TimetableSlot{},
		Assessments:   map[string]*assessmentsbiz.Assessment{},
		Grades:        map[string]*assessmentsbiz.Grade{},
		ReportCards:   map[string]*assessmentsbiz.ReportCard{},
		Assignments:   map[string]*assignmentsbiz.Assignment{},
		Submissions:   map[string]*assignmentsbiz.Submission{},
		Materials:     map[string]*assignmentsbiz.Material{},
		Attachments:   map[string]*assignmentsbiz.MaterialAttachment{},
		Videos:        map[string]*assignmentsbiz.LearningVideo{},

		AttendanceSessions:    map[string]*attendancebiz.Session{},
		AttendanceRecords:     map[string]*attendancebiz.Record{},
		AttendanceCheckins:    map[string]*attendancebiz.Checkin{},
		AttendanceAttachments: map[string]*attendancebiz.Attachment{},
		AttendanceHistories:   map[string]*attendancebiz.History{},
		AttendanceSync:        map[string]*attendancebiz.SyncLog{},
		Roster:                map[string]*attendancebiz.RosterStudent{},
		ClassGeo:              map[string]*attendancebiz.ClassGeo{},
		Excuses:               map[string]*attendancebiz.Excuse{},
	}
}
