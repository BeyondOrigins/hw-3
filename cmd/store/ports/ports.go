package ports

import (
	"io"
	"time"
)

type FileMetadata struct {
	StudentID    string    `json:"student_id"`
	AssignmentID string    `json:"assignment_id"`
	ArtifactID   string    `json:"artifact_id"`
	SubmissionID string    `json:"submission_id"`
	Filename     string    `json:"filename"`
	SubmittedAt  time.Time `json:"submitted_at"`
}

type StorageRepository interface {
	Save(file io.Reader, metadata FileMetadata) error
	Open(artifactId string) (io.ReadCloser, error)
}
