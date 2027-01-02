package biz

import (
	"context"
	"time"
)

// Repository persists assignments-owned data and exposes the minimal read-only
// directory lookups needed by the feature.
type Repository interface {
	// Directory reads (classes/memberships derived from academic records).
	GetClass(ctx context.Context, orgID, id string) (*ClassRef, error)
	StudentClassIDs(ctx context.Context, orgID, studentID string) ([]string, error)
	// ClassTeacherAssigned reports homeroom/teaching-load/timetable assignment.
	ClassTeacherAssigned(ctx context.Context, orgID, classID, userID string) (bool, error)
	// ClassRosterStudents returns roster rows (student + user id) for a class.
	ClassRosterStudents(ctx context.Context, orgID, classID string) ([]*RosterStudentRef, error)

	// Assignments
	ListAssignments(ctx context.Context, orgID string, in ListAssignmentsInput) ([]*Assignment, error)
	GetAssignment(ctx context.Context, orgID, id string) (*Assignment, error)
	CreateAssignment(ctx context.Context, assignment *Assignment) error
	ListStudentAssignments(ctx context.Context, orgID, studentID string, classIDs []string) ([]*StudentAssignment, error)

	// Submissions
	ListSubmissions(ctx context.Context, orgID, assignmentID, studentID string) ([]*Submission, error)
	GetSubmission(ctx context.Context, orgID, id string) (*Submission, error)
	GetSubmissionByAssignmentStudent(ctx context.Context, orgID, assignmentID, studentID string) (*Submission, error)
	CreateSubmission(ctx context.Context, submission *Submission) error
	UpdateSubmission(ctx context.Context, orgID, id, content, attachmentURL string, submittedAt time.Time) error
	GradeSubmission(ctx context.Context, orgID, id string, score float64, feedback string, gradedAt time.Time, gradedBy string) (*Submission, error)
	ListMySubmissions(ctx context.Context, orgID, studentID, assignmentID string) ([]*Submission, error)

	// Materials and attachments
	ListMaterials(ctx context.Context, orgID, classID string) ([]*Material, error)
	GetMaterial(ctx context.Context, orgID, id string) (*Material, error)
	ListAttachments(ctx context.Context, orgID string, materialIDs []string) ([]*MaterialAttachment, error)
	CreateMaterial(ctx context.Context, material *Material, attachments []*MaterialAttachment) error
	DeleteMaterial(ctx context.Context, orgID, id string) ([]string, error)

	// Learning videos
	ListVideos(ctx context.Context, orgID string, in ListVideosInput) ([]*LearningVideo, error)
	GetVideo(ctx context.Context, orgID, id string) (*LearningVideo, error)
	UpdateVideo(ctx context.Context, orgID, id, title, description string, updatedAt time.Time) (*LearningVideo, error)
	DeleteVideo(ctx context.Context, orgID, id string) (bool, error)
}
