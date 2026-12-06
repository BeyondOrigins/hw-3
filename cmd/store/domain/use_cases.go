package domain

import (
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"strings"
	"time"

	"hw-3/cmd/store/ports"
)

var ErrInvalidSubmission = errors.New("file, student_id and assignment_id are required")

type SubmissionService struct {
	repository ports.StorageRepository
}

func NewSubmissionService(repository ports.StorageRepository) *SubmissionService {
	return &SubmissionService{repository: repository}
}

func (service *SubmissionService) SaveSubmission(reader io.Reader, metadata ports.FileMetadata) (ports.FileMetadata, error) {
	metadata.StudentID = strings.TrimSpace(metadata.StudentID)
	metadata.AssignmentID = strings.TrimSpace(metadata.AssignmentID)
	if reader == nil || metadata.StudentID == "" || metadata.AssignmentID == "" {
		return ports.FileMetadata{}, ErrInvalidSubmission
	}

	metadata.ArtifactID = rand.Text()
	metadata.SubmissionID = rand.Text()
	metadata.SubmittedAt = time.Now().UTC()
	if err := service.repository.Save(reader, metadata); err != nil {
		return ports.FileMetadata{}, fmt.Errorf("save submission: %w", err)
	}
	return metadata, nil
}
