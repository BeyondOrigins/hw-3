package adapters

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net"
	"net/http"

	"hw-3/cmd/analyze/domain"
)

const maxAnalysisRequestSize = 1 << 20

type AnalysisHandler struct {
	downloader *ArtifactDownloader
	analyze    func(io.ReadCloser) (domain.BuildReport, error)
	sender     ReportSender
}

type ReportSender struct{}

var _ http.Handler = (*AnalysisHandler)(nil)

func NewAnalysisHandler(
	downloader *ArtifactDownloader,
	analyze func(io.ReadCloser) (domain.BuildReport, error),
) *AnalysisHandler {
	return &AnalysisHandler{downloader: downloader, analyze: analyze}
}

func (handler *AnalysisHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, maxAnalysisRequestSize)
	body, err := io.ReadAll(r.Body)
	if err != nil {
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			http.Error(w, "analysis request is too large", http.StatusRequestEntityTooLarge)
			return
		}
		http.Error(w, "could not read analysis request", http.StatusBadRequest)
		return
	}

	var input struct {
		ArtifactID string `json:"artifact_id"`
	}
	if err := json.Unmarshal(body, &input); err != nil {
		http.Error(w, "expected a JSON object with artifact_id", http.StatusBadRequest)
		return
	}

	file, err := handler.downloader.Open(r.Context(), input.ArtifactID)
	if err != nil {
		writeDownloadError(w, err)
		return
	}
	defer file.Close()

	report, err := handler.analyze(file)
	if err != nil {
		log.Printf("analyze artifact: %v", err)
		http.Error(w, "could not analyze artifact", http.StatusInternalServerError)
		return
	}
	if err := handler.sender.SendReport(report, w); err != nil {
		log.Printf("send report: %v", err)
	}
}

func (ReportSender) SendReport(report domain.BuildReport, w http.ResponseWriter) error {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	return json.NewEncoder(w).Encode(report)
}

func writeDownloadError(w http.ResponseWriter, err error) {
	var networkError net.Error
	switch {
	case errors.Is(err, errInvalidArtifactID):
		http.Error(w, "invalid artifact_id", http.StatusBadRequest)
	case errors.Is(err, errArtifactNotFound):
		http.Error(w, "artifact not found", http.StatusNotFound)
	case errors.Is(err, context.DeadlineExceeded), errors.As(err, &networkError) && networkError.Timeout():
		log.Printf("download from Store: %v", err)
		http.Error(w, "Store timed out", http.StatusGatewayTimeout)
	default:
		log.Printf("download from Store: %v", err)
		http.Error(w, "Store request failed", http.StatusBadGateway)
	}
}
