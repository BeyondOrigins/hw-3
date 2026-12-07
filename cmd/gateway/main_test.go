package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"hw-3/api"
	analyzeAdapters "hw-3/cmd/analyze/adapters"
	"hw-3/cmd/analyze/application"
	analyzeDomain "hw-3/cmd/analyze/domain"
	storeAdapters "hw-3/cmd/store/adapters"
	storeDomain "hw-3/cmd/store/domain"
)

const (
	testStoreHost   = "store:8082"
	testAnalyzeHost = "analyze:8081"
)

func TestSubmissionFlow(t *testing.T) {
	handler := newTestGateway(t, nil)
	type listedReport struct {
		ArtifactID string                    `json:"artifact_id"`
		StudentID  string                    `json:"student_id"`
		Report     analyzeDomain.BuildReport `json:"report"`
	}
	expected := make(map[string]listedReport)
	for _, sample := range []struct {
		studentID    string
		assignmentID string
		content      string
		status       string
	}{
		{"student-1", "hw-3", "package main\n", "passed"},
		{"student-2", "hw-3", "", "failed"},
		{"student-3", "hw-4", "package other\n", "passed"},
	} {
		reply := recordResponse(handler, submissionRequest(t, sample.studentID, sample.assignmentID, sample.content))
		var submitted struct {
			ArtifactID string                    `json:"artifact_id"`
			Report     analyzeDomain.BuildReport `json:"report"`
		}
		decodeResponse(t, reply, http.StatusCreated, &submitted)
		if submitted.ArtifactID == "" || submitted.Report.Status != sample.status ||
			submitted.Report.Successful != (sample.status == "passed") {
			t.Fatalf("submission for %s = %+v, want status %s and an artifact ID", sample.studentID, submitted, sample.status)
		}
		checkDownload(t, handler, submitted.ArtifactID, sample.content)
		if sample.assignmentID == "hw-3" {
			expected[submitted.ArtifactID] = listedReport{
				ArtifactID: submitted.ArtifactID,
				StudentID:  sample.studentID,
				Report:     submitted.Report,
			}
		}
	}

	var reports []listedReport
	reply := recordResponse(handler, httptest.NewRequest(http.MethodGet, "/assignments/hw-3/reports", nil))
	decodeResponse(t, reply, http.StatusOK, &reports)
	if len(reports) != 2 {
		t.Fatalf("reports for hw-3 = %+v, want two entries", reports)
	}
	for _, report := range reports {
		want, ok := expected[report.ArtifactID]
		if !ok || report != want {
			t.Fatalf("report = %+v, want %+v", report, want)
		}
		delete(expected, report.ArtifactID)
	}

	reply = recordResponse(handler, httptest.NewRequest(http.MethodGet, "/assignments/unknown/reports", nil))
	if reply.Code != http.StatusOK || strings.TrimSpace(reply.Body.String()) != "[]" {
		t.Fatalf("reports for unknown assignment = %d %s, want 200 []", reply.Code, reply.Body)
	}

	reply = recordResponse(handler, httptest.NewRequest(http.MethodGet, "/artifacts/unknown", nil))
	if reply.Code != http.StatusNotFound {
		t.Fatalf("download of unknown artifact = %d %s, want 404", reply.Code, reply.Body)
	}
}

func TestSubmissionDependencyFailure(t *testing.T) {
	tests := []struct {
		name       string
		host       string
		failure    error
		wantStatus int
		wantError  string
		wantSaved  bool
	}{
		{"Store unavailable", testStoreHost, errors.New("connection refused"), http.StatusBadGateway, "Store request failed", false},
		{"Analyze unavailable", testAnalyzeHost, errors.New("connection refused"), http.StatusBadGateway, "Analyze request failed", true},
		{"Analyze timeout", testAnalyzeHost, context.DeadlineExceeded, http.StatusGatewayTimeout, "Analyze timed out", true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			handler := newTestGateway(t, map[string]error{tt.host: tt.failure})
			const content = "package main\n"
			reply := recordResponse(handler, submissionRequest(t, "student-1", "hw-3", content))
			var result errorResponse
			decodeResponse(t, reply, tt.wantStatus, &result)
			if result.Error != tt.wantError || (result.ArtifactID != "") != tt.wantSaved {
				t.Fatalf("error response = %+v, want error %q and saved artifact = %t", result, tt.wantError, tt.wantSaved)
			}
			if tt.wantSaved {
				checkDownload(t, handler, result.ArtifactID, content)
			}
		})
	}
}

func TestDocumentationRoutes(t *testing.T) {
	handler := (&gateway{client: &http.Client{}}).routes()
	page := recordResponse(handler, httptest.NewRequest(http.MethodGet, "/docs", nil))
	if page.Code != http.StatusOK || !strings.Contains(page.Body.String(), `url: "/openapi.yml"`) {
		t.Fatalf("Swagger page = %d %s", page.Code, page.Body)
	}
	spec := recordResponse(handler, httptest.NewRequest(http.MethodGet, "/openapi.yml", nil))
	if spec.Code != http.StatusOK || spec.Body.String() != api.OpenAPI {
		t.Fatalf("OpenAPI response = %d %s", spec.Code, spec.Body)
	}
}

type handlerTransport func(*http.Request) (*http.Response, error)

func (transport handlerTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	return transport(r)
}

func newTestGateway(t *testing.T, failures map[string]error) http.Handler {
	t.Helper()
	storeRepo, err := storeAdapters.NewSimpleStorageRepository(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	store := http.NewServeMux()
	store.Handle("POST /submissions", storeAdapters.NewFileUploader(storeDomain.NewSubmissionService(storeRepo)))
	store.HandleFunc("GET /artifacts/{artifact_id}", storeAdapters.ArtifactDownloadHandler(storeRepo))
	analyze := http.NewServeMux()
	upstreams := map[string]http.Handler{testStoreHost: store, testAnalyzeHost: analyze}

	client := &http.Client{Transport: handlerTransport(func(r *http.Request) (*http.Response, error) {
		if r.Body != nil {
			defer r.Body.Close()
		}
		if err := failures[r.URL.Host]; err != nil {
			return nil, err
		}
		handler := upstreams[r.URL.Host]
		if handler == nil {
			return nil, fmt.Errorf("unexpected upstream %s", r.URL.Host)
		}
		return recordResponse(handler, r).Result(), nil
	})}
	downloader, err := analyzeAdapters.NewArtifactDownloader("http://"+testStoreHost, client)
	if err != nil {
		t.Fatal(err)
	}
	reportRepo, err := analyzeAdapters.NewSimpleReportRepository(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	analysis := analyzeAdapters.NewAnalysisHandler(application.NewAnalysisService(downloader, reportRepo))
	analyze.Handle("POST /reports", analysis.CreateReport())
	analyze.Handle("GET /assignments/{assignment_id}/reports", analysis.ListAssignmentReports())

	return (&gateway{
		storeURL:   &url.URL{Scheme: "http", Host: testStoreHost},
		analyzeURL: &url.URL{Scheme: "http", Host: testAnalyzeHost},
		client:     client,
	}).routes()
}

func submissionRequest(t *testing.T, studentID, assignmentID, content string) *http.Request {
	t.Helper()
	var body bytes.Buffer
	form := multipart.NewWriter(&body)
	if err := form.WriteField("student_id", studentID); err != nil {
		t.Fatal(err)
	}
	if err := form.WriteField("assignment_id", assignmentID); err != nil {
		t.Fatal(err)
	}
	file, err := form.CreateFormFile("file", "work.go")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := io.WriteString(file, content); err != nil {
		t.Fatal(err)
	}
	if err := form.Close(); err != nil {
		t.Fatal(err)
	}
	request := httptest.NewRequest(http.MethodPost, "/submissions", &body)
	request.Header.Set("Content-Type", form.FormDataContentType())
	return request
}

func recordResponse(handler http.Handler, request *http.Request) *httptest.ResponseRecorder {
	reply := httptest.NewRecorder()
	handler.ServeHTTP(reply, request)
	return reply
}

func decodeResponse(t *testing.T, reply *httptest.ResponseRecorder, status int, result any) {
	t.Helper()
	if reply.Code != status {
		t.Fatalf("status = %d, want %d; response: %s", reply.Code, status, reply.Body)
	}
	if err := json.Unmarshal(reply.Body.Bytes(), result); err != nil {
		t.Fatalf("decode response %q: %v", reply.Body, err)
	}
}

func checkDownload(t *testing.T, handler http.Handler, artifactID, content string) {
	t.Helper()
	reply := recordResponse(handler, httptest.NewRequest(http.MethodGet, "/artifacts/"+artifactID, nil))
	if reply.Code != http.StatusOK || reply.Header().Get("Content-Type") != "application/octet-stream" ||
		reply.Body.String() != content {
		t.Fatalf("download %s = %d %v %q, want %q", artifactID, reply.Code, reply.Header(), reply.Body.String(), content)
	}
}
