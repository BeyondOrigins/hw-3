package adapters

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"hw-3/cmd/store/ports"
)

const (
	contentFile  = "content"
	metadataFile = "metadata.json"
)

type SimpleStorageRepository struct {
	directory string
}

var _ ports.StorageRepository = (*SimpleStorageRepository)(nil)

func NewSimpleStorageRepository(directory string) (*SimpleStorageRepository, error) {
	if directory == "" {
		return nil, errors.New("storage directory is required")
	}

	root, err := filepath.Abs(directory)
	if err != nil {
		return nil, fmt.Errorf("resolve storage directory: %w", err)
	}
	if err := os.MkdirAll(root, 0o700); err != nil {
		return nil, fmt.Errorf("create storage directory: %w", err)
	}
	return &SimpleStorageRepository{directory: root}, nil
}

func (repo *SimpleStorageRepository) Save(file io.Reader, metadata ports.FileMetadata) error {
	if repo.directory == "" {
		return errors.New("storage directory is required")
	}
	if file == nil {
		return errors.New("file is required")
	}
	if !validArtifactID(metadata.ArtifactID) {
		return fmt.Errorf("invalid artifact ID %q: %w", metadata.ArtifactID, os.ErrInvalid)
	}

	// Stage both files in the same directory tree so a rename can publish them together.
	stagingDir, err := os.MkdirTemp(repo.directory, ".upload-")
	if err != nil {
		return fmt.Errorf("create staging directory: %w", err)
	}
	defer os.RemoveAll(stagingDir)

	content, err := os.OpenFile(filepath.Join(stagingDir, contentFile), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return fmt.Errorf("create artifact content: %w", err)
	}
	_, copyErr := io.Copy(content, file)
	if err := errors.Join(copyErr, content.Close()); err != nil {
		return fmt.Errorf("write artifact content: %w", err)
	}

	data, err := json.Marshal(metadata)
	if err != nil {
		return fmt.Errorf("encode artifact metadata: %w", err)
	}
	if err := os.WriteFile(filepath.Join(stagingDir, metadataFile), data, 0o600); err != nil {
		return fmt.Errorf("write artifact metadata: %w", err)
	}

	if err := os.Rename(stagingDir, filepath.Join(repo.directory, metadata.ArtifactID)); err != nil {
		return fmt.Errorf("publish artifact %q: %w", metadata.ArtifactID, err)
	}
	return nil
}

func (repo *SimpleStorageRepository) Open(artifactID string) (io.ReadCloser, error) {
	if !validArtifactID(artifactID) {
		return nil, fmt.Errorf("invalid artifact ID %q: %w", artifactID, os.ErrInvalid)
	}
	file, err := os.OpenInRoot(repo.directory, filepath.Join(artifactID, contentFile))
	if err != nil {
		return nil, fmt.Errorf("open artifact %q: %w", artifactID, err)
	}
	return file, nil
}

func validArtifactID(id string) bool {
	if id == "" {
		return false
	}
	return strings.IndexFunc(id, func(char rune) bool {
		return !(char >= 'a' && char <= 'z' || char >= 'A' && char <= 'Z' ||
			char >= '0' && char <= '9' || char == '-' || char == '_')
	}) == -1
}
