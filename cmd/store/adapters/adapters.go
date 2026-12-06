package adapters

import (
	"encoding/json"
	"errors"
	"log"
	"mime/multipart"
	"net/http"

	"hw-3/cmd/store/domain"
	"hw-3/cmd/store/ports"
)

const (
	maxSubmissionSize = 21 << 20
	multipartMemory   = 1 << 20
)

type FileUploader struct {
	submissions *domain.SubmissionService
}

var _ http.Handler = (*FileUploader)(nil)

func NewFileUploader(submissions *domain.SubmissionService) *FileUploader {
	return &FileUploader{submissions: submissions}
}

func (fu *FileUploader) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, maxSubmissionSize)
	err := r.ParseMultipartForm(multipartMemory)
	if r.MultipartForm != nil {
		defer r.MultipartForm.RemoveAll()
	}
	if err != nil {
		var tooLarge *http.MaxBytesError
		switch {
		case errors.As(err, &tooLarge), errors.Is(err, multipart.ErrMessageTooLarge):
			http.Error(w, "submission is too large", http.StatusRequestEntityTooLarge)
		case errors.Is(err, http.ErrNotMultipart):
			http.Error(w, "expected multipart/form-data", http.StatusUnsupportedMediaType)
		default:
			http.Error(w, "invalid multipart form", http.StatusBadRequest)
		}
		return
	}

	file, header, err := r.FormFile("file")
	if errors.Is(err, http.ErrMissingFile) {
		http.Error(w, "file is required", http.StatusBadRequest)
		return
	}
	if err != nil {
		log.Printf("open uploaded file: %v", err)
		http.Error(w, "could not open uploaded file", http.StatusInternalServerError)
		return
	}
	defer file.Close()

	saved, err := fu.submissions.SaveSubmission(file, ports.FileMetadata{
		StudentID:    r.PostForm.Get("student_id"),
		AssignmentID: r.PostForm.Get("assignment_id"),
		Filename:     header.Filename,
	})
	if errors.Is(err, domain.ErrInvalidSubmission) {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	if err != nil {
		log.Print(err)
		http.Error(w, "could not save submission", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	reply := struct {
		SubmissionID string `json:"submission_id"`
		ArtifactID   string `json:"artifact_id"`
	}{SubmissionID: saved.SubmissionID, ArtifactID: saved.ArtifactID}
	if err := json.NewEncoder(w).Encode(reply); err != nil {
		log.Printf("write submission response: %v", err)
	}
}
