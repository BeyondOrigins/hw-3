package application

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strings"

	"hw-3/cmd/analyze/domain"
	"hw-3/cmd/analyze/ports"
)

var (
	ErrInvalidReportMetadata = errors.New("artifact_id and assignment_id are required")
	ErrInvalidAssignmentID   = errors.New("assignment_id is required")
	ErrArtifactDownload      = errors.New("download artifact")
	ErrReportSave            = errors.New("save report")
)

type ArtifactSource interface {
	Open(ctx context.Context, artifactID string) (io.ReadCloser, error)
}

type AnalysisService struct {
	artifacts ArtifactSource
	repo      ports.ReportRepository
}

func NewAnalysisService(artifacts ArtifactSource, repo ports.ReportRepository) *AnalysisService {
	return &AnalysisService{artifacts: artifacts, repo: repo}
}

func (s *AnalysisService) AnalyzeSubmission(
	ctx context.Context,
	metadata ports.ReportMetadata,
) (domain.BuildReport, error) {
	metadata.ArtifactID = strings.TrimSpace(metadata.ArtifactID)
	metadata.AssignmentID = strings.TrimSpace(metadata.AssignmentID)
	metadata.StudentID = strings.TrimSpace(metadata.StudentID)
	if metadata.ArtifactID == "" || metadata.AssignmentID == "" {
		return domain.BuildReport{}, ErrInvalidReportMetadata
	}

	file, err := s.artifacts.Open(ctx, metadata.ArtifactID)
	if err != nil {
		return domain.BuildReport{}, fmt.Errorf("%w: %w", ErrArtifactDownload, err)
	}
	defer file.Close()

	report, err := domain.AnalyzeFile(file)
	if err != nil {
		return domain.BuildReport{}, fmt.Errorf("analyze artifact: %w", err)
	}
	if err := s.repo.Save(metadata, report); err != nil {
		return domain.BuildReport{}, fmt.Errorf("%w: %w", ErrReportSave, err)
	}

	return report, nil
}

func (s *AnalysisService) GetAssigmentReports(assignmentID string) ([]ports.AssignmentReport, error) {
	assignmentID = strings.TrimSpace(assignmentID)
	if assignmentID == "" {
		return nil, ErrInvalidAssignmentID
	}
	return s.repo.AssigmentReportsList(assignmentID)
}
