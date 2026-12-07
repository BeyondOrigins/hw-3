package ports

import "hw-3/cmd/analyze/domain"

type ReportMetadata struct {
	ArtifactID   string `json:"artifact_id"`
	AssignmentID string `json:"assignment_id"`
}

type ReportRepository interface {
	Save(metadata ReportMetadata, report domain.BuildReport) error
	AssigmentReportsList(assignmentId string) ([]domain.BuildReport, error)
}
