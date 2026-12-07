package ports

import "hw-3/cmd/analyze/domain"

type ReportMetadata struct {
	ArtifactID   string `json:"artifact_id"`
	AssignmentID string `json:"assignment_id"`
	StudentID    string `json:"student_id"`
}

type AssignmentReport struct {
	ArtifactID string             `json:"artifact_id"`
	StudentID  string             `json:"student_id"`
	Report     domain.BuildReport `json:"report"`
}

type ReportRepository interface {
	Save(metadata ReportMetadata, report domain.BuildReport) error
	AssigmentReportsList(assignmentID string) ([]AssignmentReport, error)
}
