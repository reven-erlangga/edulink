// Package biz contains the assignments feature entities, repository contract,
// and usecases (assignments, submissions, materials, learning videos).
package biz

import "time"
import "encoding/json"

// Assignment is a class assignment header.
type Assignment struct {
	ID            string
	OrgID         string
	SchoolID      string
	ClassID       string
	SubjectID     string
	TeacherID     string
	Title         string
	Description   string
	DueAt         string
	MaxScore      float64
	Status        string
	AttachmentURL string
	CreatedAt     time.Time
	UpdatedAt     time.Time
}

// StudentAssignment is an assignment joined with one student's submission.
type StudentAssignment struct {
	ID          string
	ClassID     string
	Title       string
	Description string
	DueAt       string
	MaxScore    float64
	Status      string
	Submitted   bool
	Score       *float64
	Feedback    string
	SubmittedAt string
	CreatedAt   time.Time
}

// Submission is a student's work for an assignment.
type Submission struct {
	ID                 string
	OrgID              string
	SchoolID           string
	AssignmentID       string
	StudentID          string
	StudentName        string
	Content            string
	AttachmentURL      string
	Score              *float64
	Feedback           string
	SubmittedAt        time.Time
	GradedAt           *time.Time
	GradedBy           string
	DueAt              *time.Time
	AssignmentMaxScore float64
	CreatedAt          time.Time
	UpdatedAt          time.Time
}

// Material is a class learning material.
type Material struct {
	ID          string
	OrgID       string
	SchoolID    string
	ClassID     string
	SubjectID   string
	TeacherID   string
	Title       string
	Description string
	URL         string
	VideoID     string
	Attachments []*MaterialAttachment
	CreatedAt   time.Time
	UpdatedAt   time.Time
}

// MaterialAttachment is a stored file attached to a material.
type MaterialAttachment struct {
	ID         string
	OrgID      string
	SchoolID   string
	MaterialID string
	Key        string
	Name       string
	Mime       string
	SizeBytes  int64
	URL        string
	CreatedAt  time.Time
}

// LearningVideo is a processed learning video metadata row.
type LearningVideo struct {
	ID               string
	OrgID            string
	SchoolID         string
	ClassID          string
	SubjectID        string
	TeacherID        string
	Title            string
	Description      string
	OriginalFilename string
	SourceMime       string
	SourceKey        string
	Status           string
	ErrorMessage     string
	DurationSeconds  *float64
	Width            *int
	Height           *int
	SizeBytes        int64
	HLSPrefix        string
	ThumbnailKey     string
	RenditionsJSON   string
	SegmentsCount    int
	SegmentSeconds   int
	ProcessingMs     *int
	CreatedAt        time.Time
	UpdatedAt        time.Time
}

// VideoRendition is the serialized rendition entry of a learning video.
type VideoRendition struct {
	Name        string
	Width       int
	Height      int
	Bandwidth   int
	PlaylistURL string
}

// LearningVideoView is a LearningVideo with computed streaming/embed URLs.
type LearningVideoView struct {
	LearningVideo
	HLSURL            string
	MasterPlaylistURL string
	MP4URL            string
	ThumbnailURL      string
	EmbedURL          string
	WatchURL          string
	EmbedCode         string
	Renditions        []VideoRendition
}

type storedRendition struct {
	Name      string `json:"name"`
	Width     int    `json:"width"`
	Height    int    `json:"height"`
	Bandwidth int    `json:"bandwidth"`
	Playlist  string `json:"playlist"`
}

// RosterStudentRef is one roster row (student + linked user id, may be empty).
type RosterStudentRef struct {
	StudentID string
	UserID    string
}

// ClassRef is the minimal class lookup needed by this feature.
type ClassRef struct {
	ID             string
	OrgID          string
	SchoolID       string
	AcademicYearID string
	Name           string
}

// ListAssignmentsInput filters assignments.
type ListAssignmentsInput struct {
	ClassID string
	Limit   int32
	Offset  int32
}

// CreateAssignmentInput creates an assignment.
type CreateAssignmentInput struct {
	SchoolID      string
	ClassID       string
	SubjectID     string
	Title         string
	Description   string
	DueAt         string
	MaxScore      float64
	AttachmentURL string
}

// SubmitAssignmentInput holds a student's submission payload.
type SubmitAssignmentInput struct {
	AssignmentID  string
	Content       string
	AttachmentURL string
}

// GradeSubmissionInput grades a submission.
type GradeSubmissionInput struct {
	SubmissionID string
	Score        float64
	Feedback     string
}

// MaterialAttachmentInput is an attachment uploaded before material creation.
type MaterialAttachmentInput struct {
	Key  string
	Name string
	Mime string
	Size int64
}

// CreateMaterialInput creates a material with optional attachments/video link.
type CreateMaterialInput struct {
	ClassID     string
	SubjectID   string
	Title       string
	Description string
	URL         string
	VideoID     string
	Attachments []MaterialAttachmentInput
}

// ListVideosInput filters learning videos.
type ListVideosInput struct {
	ClassID string
	Status  string
}

// UpdateVideoInput updates video title/description.
type UpdateVideoInput struct {
	ID          string
	Title       *string
	Description *string
}

// ParseRenditions decodes stored rendition JSON into serialized entries.
func ParseRenditions(raw, streamBase string) []VideoRendition {
	if raw == "" {
		return []VideoRendition{}
	}
	var stored []storedRendition
	if err := json.Unmarshal([]byte(raw), &stored); err != nil {
		return []VideoRendition{}
	}
	out := make([]VideoRendition, 0, len(stored))
	for _, r := range stored {
		playlist := ""
		if r.Playlist != "" {
			playlist = streamBase + "/" + r.Playlist
		}
		out = append(out, VideoRendition{
			Name:        r.Name,
			Width:       r.Width,
			Height:      r.Height,
			Bandwidth:   r.Bandwidth,
			PlaylistURL: playlist,
		})
	}
	return out
}
