package adapters

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"hw-3/cmd/analyze/domain"
	"hw-3/cmd/analyze/ports"
)

func TestReportRepositoryListsReportsForAssignment(t *testing.T) {
	directory := t.TempDir()
	repo, err := NewSimpleReportRepository(directory)
	if err != nil {
		t.Fatal(err)
	}
	metadata := ports.ReportMetadata{AssignmentID: "hw-3", ArtifactID: "a-1", StudentID: "student-1"}
	passed := domain.BuildReport{Successful: true, Status: "passed"}
	failed := domain.BuildReport{Status: "failed", Details: "empty file"}
	if err := repo.Save(metadata, passed); err != nil {
		t.Fatal(err)
	}
	if err := repo.Save(metadata, failed); err != nil {
		t.Fatal(err)
	}
	other := ports.ReportMetadata{AssignmentID: "hw-4", ArtifactID: "a-2", StudentID: "student-2"}
	if err := repo.Save(other, passed); err != nil {
		t.Fatal(err)
	}
	legacy := `{"metadata":{"artifact_id":"legacy","assignment_id":"hw-3"},"report":{"successful":true,"status":"passed","details":""}}`
	if err := os.WriteFile(filepath.Join(directory, "legacy.json"), []byte(legacy), 0o600); err != nil {
		t.Fatal(err)
	}

	reopened, err := NewSimpleReportRepository(directory)
	if err != nil {
		t.Fatal(err)
	}
	got, err := reopened.AssigmentReportsList("hw-3")
	want := []ports.AssignmentReport{
		{ArtifactID: "a-1", StudentID: "student-1", Report: failed},
		{ArtifactID: "legacy", Report: passed},
	}
	if err != nil || !slices.Equal(got, want) {
		t.Fatalf("reports for hw-3 = %+v, error = %v, want %+v", got, err, want)
	}
	got, err = reopened.AssigmentReportsList("unknown")
	if err != nil || got == nil || len(got) != 0 {
		t.Fatalf("reports for unknown assignment = %#v, error = %v, want empty list", got, err)
	}
}
