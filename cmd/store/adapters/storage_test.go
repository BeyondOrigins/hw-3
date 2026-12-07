package adapters

import (
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/iotest"
	"time"

	"hw-3/cmd/store/ports"
)

func TestStorageRepositoryPersistsArtifact(t *testing.T) {
	directory := t.TempDir()
	repo, err := NewSimpleStorageRepository(directory)
	if err != nil {
		t.Fatal(err)
	}
	metadata := ports.FileMetadata{
		ArtifactID:   "artifact-1",
		AssignmentID: "hw-3",
		StudentID:    "student-1",
		Filename:     "work.go",
		SubmittedAt:  time.Date(2026, time.December, 7, 12, 0, 0, 0, time.UTC),
	}
	const content = "package main\n"
	if err := repo.Save(strings.NewReader(content), metadata); err != nil {
		t.Fatal(err)
	}

	reopened, err := NewSimpleStorageRepository(directory)
	if err != nil {
		t.Fatal(err)
	}
	file, err := reopened.Open(metadata.ArtifactID)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	data, err := io.ReadAll(file)
	if err != nil || string(data) != content {
		t.Fatalf("artifact content = %q, error = %v", data, err)
	}

	data, err = os.ReadFile(filepath.Join(directory, metadata.ArtifactID, "metadata.json"))
	if err != nil {
		t.Fatal(err)
	}
	var saved ports.FileMetadata
	if err := json.Unmarshal(data, &saved); err != nil {
		t.Fatal(err)
	}
	if saved != metadata {
		t.Fatalf("metadata = %+v, want %+v", saved, metadata)
	}
}

func TestStorageRepositoryDiscardsPartialArtifact(t *testing.T) {
	directory := t.TempDir()
	repo, err := NewSimpleStorageRepository(directory)
	if err != nil {
		t.Fatal(err)
	}
	file := io.MultiReader(strings.NewReader("partial data"), iotest.ErrReader(io.ErrUnexpectedEOF))
	if err := repo.Save(file, ports.FileMetadata{ArtifactID: "partial"}); !errors.Is(err, io.ErrUnexpectedEOF) {
		t.Fatalf("Save() error = %v, want %v", err, io.ErrUnexpectedEOF)
	}
	entries, err := os.ReadDir(directory)
	if err != nil || len(entries) != 0 {
		t.Fatalf("storage directory after failed save = %v, error = %v", entries, err)
	}
}
