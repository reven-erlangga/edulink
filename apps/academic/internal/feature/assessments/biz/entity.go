// Package biz contains the assessments feature entity, repository contract, and
// usecases (assessments, grades, report cards, analytics, export).
package biz

import "time"

// Assessment is an exam/assessment header.
type Assessment struct {
	ID                 string
	OrgID              string
	SchoolID           string
	ClassID            string
	SubjectID          string
	AcademicYearID     string
	Title              string
	AssessmentType     string
	Category           string
	MaxScore           float64
	AssessmentDate     string
	ParentAssessmentID string
	CreatedBy          string
	CreatedAt          time.Time
	UpdatedAt          time.Time
}

// Grade is a student's score for an assessment.
type Grade struct {
	ID           string
	OrgID        string
	AssessmentID string
	StudentID    string
	Score        float64
	Comment      string
	GradedBy     string
	CreatedAt    time.Time
	UpdatedAt    time.Time
}

// ReportCard is an immutable report-card snapshot.
type ReportCard struct {
	ID             string
	OrgID          string
	SchoolID       string
	StudentID      string
	AcademicYearID string
	Status         string
	FinalAverage   *float64
	PayloadJSON    string
	PublishedAt    string
	PublishedBy    string
	CreatedAt      time.Time
	UpdatedAt      time.Time
}

// AcademicYearRef is a directory view of an academic year.
type AcademicYearRef struct {
	ID        string
	OrgID     string
	SchoolID  string
	Name      string
	StartDate string
	EndDate   string
	IsActive  bool
}

// ClassRef is a directory view of a class.
type ClassRef struct {
	ID             string
	OrgID          string
	SchoolID       string
	AcademicYearID string
	Name           string
}

// SubjectRef is a directory view of a subject.
type SubjectRef struct {
	ID    string
	OrgID string
	Name  string
	Code  string
}

// GradeRow is a grade joined with subject and category for report cards.
type GradeRow struct {
	SubjectID   string
	SubjectName string
	Category    string
	Score       float64
}

// GradeAverage is a subject average for student analytics.
type GradeAverage struct {
	Label string
	Value float64
}

// PeerAverage is a class peer's average score.
type PeerAverage struct {
	StudentID string
	Average   float64
}

// ExportClass is a class row included in school export.
type ExportClass struct {
	ID   string
	Name string
}

// ListAssessmentsInput filters assessments.
type ListAssessmentsInput struct {
	ClassID        string
	AcademicYearID string
}

// CreateAssessmentInput creates an assessment.
type CreateAssessmentInput struct {
	ClassID        string
	SubjectID      string
	Title          string
	AssessmentType string
	AssessmentDate string
	Category       string
	MaxScore       float64
}

// CreateRemedialInput creates a remedial assessment.
type CreateRemedialInput struct {
	AssessmentID string
	Title        *string
}

// GradeEntryInput is a single bulk grade entry.
type GradeEntryInput struct {
	StudentID string
	Score     float64
	Comment   string
}

// RecordGradeInput records a single grade.
type RecordGradeInput struct {
	AssessmentID string
	StudentID    string
	Score        float64
	Comment      string
}

// ListReportCardsInput filters report cards.
type ListReportCardsInput struct {
	StudentID      string
	AcademicYearID string
}

// GenerateReportCardInput generates a report card snapshot.
type GenerateReportCardInput struct {
	SchoolID       string
	StudentID      string
	AcademicYearID string
	PassingGrade   *float64
}

// SubjectReport is one subject row of a report card payload.
type SubjectReport struct {
	SubjectID    string  `json:"subject_id"`
	SubjectName  string  `json:"subject_name"`
	FinalScore   float64 `json:"final_score"`
	PassingGrade float64 `json:"passing_grade"`
	Passed       bool    `json:"passed"`
	Predicate    string  `json:"predicate"`
}

// ReportPayload is the stored report card snapshot JSON.
type ReportPayload struct {
	SchemaVersion  int             `json:"schema_version"`
	GeneratedAt    string          `json:"generated_at"`
	StudentID      string          `json:"student_id"`
	StudentName    string          `json:"student_name"`
	AcademicYear   string          `json:"academic_year"`
	OverallAverage float64         `json:"overall_average"`
	Subjects       []SubjectReport `json:"subjects"`
	Coverage       float64         `json:"coverage"`
	Blocked        bool            `json:"blocked"`
	Rank           *int            `json:"rank"`
	ClassSize      *int            `json:"class_size"`
}
