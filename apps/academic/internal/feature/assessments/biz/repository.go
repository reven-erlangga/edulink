package biz

import "context"

// Repository persists assessment-owned data and exposes the minimal read-only
// directory lookups needed by the feature.
type Repository interface {
	// Directory reads (classes/subjects/years are owned by academics)
	GetYear(ctx context.Context, orgID, id string) (*AcademicYearRef, error)
	GetClass(ctx context.Context, orgID, id string) (*ClassRef, error)
	SubjectExists(ctx context.Context, orgID, id string) (bool, error)
	StudentClassIDs(ctx context.Context, orgID, studentID, academicYearID string) ([]string, error)
	SubjectCountForStudent(ctx context.Context, orgID, studentID, academicYearID string) (int, error)
	PeerAverages(ctx context.Context, orgID, classID string) ([]PeerAverage, error)
	ExportClasses(ctx context.Context, orgID, schoolID string) ([]ExportClass, error)

	// Assessments
	ListAssessments(ctx context.Context, orgID string, in ListAssessmentsInput) ([]*Assessment, error)
	GetAssessment(ctx context.Context, orgID, id string) (*Assessment, error)
	RemedialExists(ctx context.Context, orgID, assessmentID string) (bool, error)
	CountSubjectRemedials(ctx context.Context, orgID, classID, subjectID string) (int, error)
	CreateAssessment(ctx context.Context, assessment *Assessment) error

	// Grades
	ListGrades(ctx context.Context, orgID, assessmentID string) ([]*Grade, error)
	UpsertGrade(ctx context.Context, grade *Grade) error
	StudentGradeRows(ctx context.Context, orgID, studentID string) ([]GradeRow, error)
	StudentGradeAverages(ctx context.Context, orgID, studentID string) ([]GradeAverage, error)

	// Report cards
	ListReportCards(ctx context.Context, orgID, studentID, academicYearID string) ([]*ReportCard, error)
	GetReportCard(ctx context.Context, orgID, id string) (*ReportCard, error)
	CreateReportCard(ctx context.Context, reportCard *ReportCard) error
	PublishReportCard(ctx context.Context, orgID, id, userID, publishedAt string, updatedAt string) (*ReportCard, error)
}
