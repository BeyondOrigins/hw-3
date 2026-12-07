package adapters

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net"
	"net/http"

	"hw-3/cmd/analyze/application"
	"hw-3/cmd/analyze/domain"
	"hw-3/cmd/analyze/ports"
)

const maxAnalysisRequestSize = 1 << 20

type AnalysisHandler struct {
	service *application.AnalysisService
	sender  ReportSender
}

type ReportSender struct{}

func NewAnalysisHandler(service *application.AnalysisService) *AnalysisHandler {
	return &AnalysisHandler{service: service}
}

func (handler *AnalysisHandler) CreateReport() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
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

		var metadata ports.ReportMetadata
		if err := json.Unmarshal(body, &metadata); err != nil {
			http.Error(w, "expected a JSON object with artifact_id and assignment_id", http.StatusBadRequest)
			return
		}

		report, err := handler.service.AnalyzeSubmission(r.Context(), metadata)
		if err != nil {
			switch {
			case errors.Is(err, application.ErrInvalidReportMetadata):
				http.Error(w, err.Error(), http.StatusBadRequest)
			case errors.Is(err, application.ErrArtifactDownload):
				writeDownloadError(w, err)
			case errors.Is(err, application.ErrReportSave):
				log.Print(err)
				http.Error(w, "could not save report", http.StatusInternalServerError)
			default:
				log.Print(err)
				http.Error(w, "could not analyze artifact", http.StatusInternalServerError)
			}
			return
		}

		if err := handler.sender.SendReport(report, w); err != nil {
			log.Printf("send report: %v", err)
		}
	}
}

func (handler *AnalysisHandler) ListAssignmentReports() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		reports, err := handler.service.GetAssigmentReports(r.PathValue("assignment_id"))
		if err != nil {
			if errors.Is(err, application.ErrInvalidAssignmentID) {
				http.Error(w, err.Error(), http.StatusBadRequest)
				return
			}
			log.Printf("list assignment reports: %v", err)
			http.Error(w, "could not list assignment reports", http.StatusInternalServerError)
			return
		}

		w.Header().Set("Content-Type", "application/json")
		if err := json.NewEncoder(w).Encode(reports); err != nil {
			log.Printf("send assignment reports: %v", err)
		}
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
