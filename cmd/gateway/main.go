package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"mime/multipart"
	"net"
	"net/http"
	"net/http/httputil"
	"net/url"
	"os"
	"strings"
	"time"
)

const (
	maxSubmissionSize = 20 << 20
	multipartMemory   = 1 << 20
	maxServiceJSON    = 1 << 20
	maxDownloadJSON   = 4 << 10
	serviceTimeout    = 10 * time.Second
)

type gateway struct {
	storeURL   *url.URL
	analyzeURL *url.URL
	client     *http.Client
}

type savedSubmission struct {
	SubmissionID string `json:"submission_id"`
	ArtifactID   string `json:"artifact_id"`
}

type analysisRequest struct {
	savedSubmission
	StudentID    string `json:"student_id"`
	AssignmentID string `json:"assignment_id"`
}

type submissionResponse struct {
	savedSubmission
	Report json.RawMessage `json:"report"`
}

type errorResponse struct {
	Error        string `json:"error"`
	SubmissionID string `json:"submission_id,omitempty"`
}

func main() {
	// URL микросервисов
	storeURL := serviceURL("STORE_URL", "http://localhost:8082")
	analyzeURL := serviceURL("ANALYZE_URL", "http://localhost:8081")
	g := &gateway{
		storeURL:   storeURL,
		analyzeURL: analyzeURL,
		client: &http.Client{
			Timeout: serviceTimeout,
			CheckRedirect: func(*http.Request, []*http.Request) error {
				return http.ErrUseLastResponse
			},
		},
	}

	port := envOrDefault("GATEWAY_PORT", envOrDefault("PORT", "8080"))
	server := &http.Server{
		Addr:              ":" + port,
		Handler:           g.routes(),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      60 * time.Second,
		IdleTimeout:       60 * time.Second,
	}
	log.Printf("gateway listening on %s", server.Addr)
	log.Fatal(server.ListenAndServe())
}

func (g *gateway) routes() http.Handler {
	reportsProxy := &httputil.ReverseProxy{
		Transport: g.client.Transport,
		Rewrite: func(req *httputil.ProxyRequest) {
			req.SetURL(g.analyzeURL)
		},
		ErrorHandler: func(w http.ResponseWriter, _ *http.Request, err error) {
			writeServiceError(w, "Analyze", "", err)
		},
	}

	mux := http.NewServeMux()
	mux.HandleFunc("POST /submissions", g.submit)
	mux.HandleFunc("GET /submissions", g.downloadSubmission)
	mux.HandleFunc("GET /assignments/{assignment_id}/reports", func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), serviceTimeout)
		defer cancel()
		reportsProxy.ServeHTTP(w, r.WithContext(ctx))
	})
	return mux
}

func (g *gateway) downloadSubmission(w http.ResponseWriter, r *http.Request) {
	// Different artifact IDs use the same public URL, so do not cache these responses.
	w.Header().Set("Cache-Control", "no-store")
	r.Body = http.MaxBytesReader(w, r.Body, maxDownloadJSON)
	body, err := io.ReadAll(r.Body)
	if err != nil {
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			writeJSON(w, http.StatusRequestEntityTooLarge, errorResponse{Error: "download request is too large"})
			return
		}
		writeJSON(w, http.StatusBadRequest, errorResponse{Error: "could not read download request"})
		return
	}

	var input struct {
		ArtifactID string `json:"artifact_id"`
	}
	if err := json.Unmarshal(body, &input); err != nil {
		writeJSON(w, http.StatusBadRequest, errorResponse{Error: "expected a JSON object with artifact_id"})
		return
	}
	artifactID := strings.TrimSpace(input.ArtifactID)
	if artifactID == "" || artifactID == "." || artifactID == ".." || strings.ContainsAny(artifactID, "/\\") {
		writeJSON(w, http.StatusBadRequest, errorResponse{Error: "invalid artifact_id"})
		return
	}

	target := g.storeURL.JoinPath("artifacts", url.PathEscape(artifactID))
	req, err := http.NewRequestWithContext(r.Context(), http.MethodGet, target.String(), nil)
	if err != nil {
		writeServiceError(w, "Store", "", err)
		return
	}
	resp, err := g.client.Do(req)
	if err != nil {
		writeServiceError(w, "Store", "", err)
		return
	}
	defer resp.Body.Close()

	switch resp.StatusCode {
	case http.StatusOK:
		w.Header().Set("Content-Type", "application/octet-stream")
		w.Header().Set("Content-Disposition", "attachment")
		if length := resp.Header.Get("Content-Length"); length != "" {
			w.Header().Set("Content-Length", length)
		}
		w.WriteHeader(http.StatusOK)
		if _, err := io.Copy(w, resp.Body); err != nil {
			log.Printf("stream artifact from Store: %v", err)
			panic(http.ErrAbortHandler)
		}
	case http.StatusBadRequest:
		writeJSON(w, http.StatusBadRequest, errorResponse{Error: "invalid artifact_id"})
	case http.StatusNotFound:
		writeJSON(w, http.StatusNotFound, errorResponse{Error: "artifact not found"})
	default:
		writeServiceError(w, "Store", "", fmt.Errorf("unexpected HTTP status %d", resp.StatusCode))
	}
}

func (g *gateway) submit(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, maxSubmissionSize)
	err := r.ParseMultipartForm(multipartMemory)
	if r.MultipartForm != nil {
		defer r.MultipartForm.RemoveAll()
	}
	if err != nil {
		var tooLarge *http.MaxBytesError
		switch {
		case errors.As(err, &tooLarge), errors.Is(err, multipart.ErrMessageTooLarge):
			writeJSON(w, http.StatusRequestEntityTooLarge, errorResponse{Error: "submission is too large"})
		case errors.Is(err, http.ErrNotMultipart):
			writeJSON(w, http.StatusUnsupportedMediaType, errorResponse{Error: "expected multipart/form-data"})
		default:
			writeJSON(w, http.StatusBadRequest, errorResponse{Error: "invalid multipart form"})
		}
		return
	}

	studentID := strings.TrimSpace(r.PostForm.Get("student_id"))
	assignmentID := strings.TrimSpace(r.PostForm.Get("assignment_id"))
	if studentID == "" || assignmentID == "" {
		writeJSON(w, http.StatusBadRequest, errorResponse{Error: "student_id and assignment_id are required"})
		return
	}
	file, header, err := r.FormFile("file")
	if errors.Is(err, http.ErrMissingFile) {
		writeJSON(w, http.StatusBadRequest, errorResponse{Error: "file is required"})
		return
	}
	if err != nil {
		log.Printf("open uploaded file: %v", err)
		writeJSON(w, http.StatusInternalServerError, errorResponse{Error: "could not open uploaded file"})
		return
	}
	defer file.Close()

	var body bytes.Buffer
	form := multipart.NewWriter(&body)
	if err := writeSubmissionForm(form, studentID, assignmentID, header.Filename, file); err != nil {
		log.Printf("prepare upload for Store: %v", err)
		writeJSON(w, http.StatusInternalServerError, errorResponse{Error: "could not prepare upload"})
		return
	}
	storeReply, err := g.post(r.Context(), g.storeURL.JoinPath("submissions"), form.FormDataContentType(), &body)
	if err != nil {
		writeServiceError(w, "Store", "", err)
		return
	}

	var saved savedSubmission
	if err := json.Unmarshal(storeReply, &saved); err != nil || saved.SubmissionID == "" || saved.ArtifactID == "" {
		writeServiceError(w, "Store", "", errors.New("invalid submission receipt"))
		return
	}

	payload, err := json.Marshal(analysisRequest{
		savedSubmission: saved,
		StudentID:       studentID,
		AssignmentID:    assignmentID,
	})
	if err != nil {
		log.Printf("encode analysis request: %v", err)
		writeJSON(w, http.StatusInternalServerError, errorResponse{Error: "could not prepare analysis request", SubmissionID: saved.SubmissionID})
		return
	}
	report, err := g.post(r.Context(), g.analyzeURL.JoinPath("reports"), "application/json", bytes.NewReader(payload))
	if err != nil {
		writeServiceError(w, "Analyze", saved.SubmissionID, err)
		return
	}
	writeJSON(w, http.StatusCreated, submissionResponse{savedSubmission: saved, Report: report})
}

func writeSubmissionForm(form *multipart.Writer, studentID, assignmentID, filename string, file io.Reader) error {
	if err := form.WriteField("student_id", studentID); err != nil {
		return err
	}
	if err := form.WriteField("assignment_id", assignmentID); err != nil {
		return err
	}
	part, err := form.CreateFormFile("file", filename)
	if err != nil {
		return err
	}
	if _, err := io.Copy(part, file); err != nil {
		return err
	}
	return form.Close()
}

func (g *gateway) post(ctx context.Context, target *url.URL, contentType string, body io.Reader) (json.RawMessage, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, target.String(), body)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", contentType)
	req.Header.Set("Accept", "application/json")

	resp, err := g.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("unexpected HTTP status %d", resp.StatusCode)
	}

	data, err := io.ReadAll(io.LimitReader(resp.Body, maxServiceJSON+1))
	if err != nil {
		return nil, err
	}
	if len(data) > maxServiceJSON || !json.Valid(data) {
		return nil, errors.New("invalid or oversized JSON response")
	}
	return data, nil
}

func writeServiceError(w http.ResponseWriter, service, submissionID string, err error) {
	log.Printf("%s: %v", service, err)
	status := http.StatusBadGateway
	message := service + " request failed"
	var networkError net.Error
	if errors.Is(err, context.DeadlineExceeded) || (errors.As(err, &networkError) && networkError.Timeout()) {
		status = http.StatusGatewayTimeout
		message = service + " timed out"
	}
	writeJSON(w, status, errorResponse{Error: message, SubmissionID: submissionID})
}

func writeJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(body); err != nil {
		log.Printf("write JSON response: %v", err)
	}
}

func serviceURL(name, fallback string) *url.URL {
	value := envOrDefault(name, fallback)
	target, err := url.Parse(value)
	if err != nil || target.Hostname() == "" || (target.Scheme != "http" && target.Scheme != "https") {
		log.Fatalf("%s must be an absolute HTTP or HTTPS URL", name)
	}
	return target
}

func envOrDefault(name, fallback string) string {
	if value := os.Getenv(name); value != "" {
		return value
	}
	return fallback
}
