package adapters

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"hw-3/cmd/analyze/domain"
	"hw-3/cmd/analyze/ports"
)

type SimpleReportRepository struct {
	directory string
}

type storedReport struct {
	Metadata ports.ReportMetadata `json:"metadata"`
	Report   domain.BuildReport   `json:"report"`
}

var _ ports.ReportRepository = (*SimpleReportRepository)(nil)

func NewSimpleReportRepository(directory string) (*SimpleReportRepository, error) {
	if directory == "" {
		return nil, errors.New("reports directory is required")
	}
	root, err := filepath.Abs(directory)
	if err != nil {
		return nil, fmt.Errorf("resolve reports directory: %w", err)
	}
	if err := os.MkdirAll(root, 0o700); err != nil {
		return nil, fmt.Errorf("create reports directory: %w", err)
	}
	return &SimpleReportRepository{directory: root}, nil
}

func (repo *SimpleReportRepository) Save(
	metadata ports.ReportMetadata, report domain.BuildReport) error {
	if repo.directory == "" {
		return errors.New("reports directory is required")
	}
	if metadata.ArtifactID == "" || strings.IndexFunc(metadata.ArtifactID, func(char rune) bool {
		return !(char >= 'a' && char <= 'z' || char >= 'A' && char <= 'Z' ||
			char >= '0' && char <= '9' || char == '-' || char == '_')
	}) >= 0 {
		return fmt.Errorf("invalid artifact ID %q: %w", metadata.ArtifactID, os.ErrInvalid)
	}
	metadata.AssignmentID = strings.TrimSpace(metadata.AssignmentID)
	if metadata.AssignmentID == "" {
		return fmt.Errorf("assignment ID is required: %w", os.ErrInvalid)
	}

	file, err := os.CreateTemp(repo.directory, ".report-")
	if err != nil {
		return fmt.Errorf("create temporary report: %w", err)
	}
	defer os.Remove(file.Name())

	encodeErr := json.NewEncoder(file).Encode(storedReport{Metadata: metadata, Report: report})
	if err := errors.Join(encodeErr, file.Close()); err != nil {
		return fmt.Errorf("write report: %w", err)
	}
	filename := filepath.Join(repo.directory, metadata.ArtifactID+".json")
	if err := os.Rename(file.Name(), filename); err != nil {
		return fmt.Errorf("publish report for artifact %q: %w", metadata.ArtifactID, err)
	}
	return nil
}

func (repo *SimpleReportRepository) AssigmentReportsList(assignmentID string) ([]ports.AssignmentReport, error) {
	assignmentID = strings.TrimSpace(assignmentID)
	if assignmentID == "" {
		return nil, fmt.Errorf("assignment ID is required: %w", os.ErrInvalid)
	}
	entries, err := os.ReadDir(repo.directory)
	if err != nil {
		return nil, fmt.Errorf("list report files: %w", err)
	}

	reports := make([]ports.AssignmentReport, 0)
	for _, entry := range entries {
		if !entry.Type().IsRegular() || filepath.Ext(entry.Name()) != ".json" {
			continue
		}
		data, err := os.ReadFile(filepath.Join(repo.directory, entry.Name()))
		if err != nil {
			return nil, fmt.Errorf("read report %q: %w", entry.Name(), err)
		}
		var stored storedReport
		if err := json.Unmarshal(data, &stored); err != nil {
			return nil, fmt.Errorf("decode report %q: %w", entry.Name(), err)
		}
		if stored.Metadata.AssignmentID == assignmentID {
			reports = append(reports, ports.AssignmentReport{
				ArtifactID: stored.Metadata.ArtifactID,
				StudentID:  stored.Metadata.StudentID,
				Report:     stored.Report,
			})
		}
	}
	return reports, nil
}
