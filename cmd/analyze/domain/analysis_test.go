package domain

import (
	"errors"
	"io"
	"strings"
	"testing"
	"testing/iotest"
)

func TestAnalyzeFile(t *testing.T) {
	readError := errors.New("read failed")
	tests := []struct {
		name       string
		source     io.Reader
		wantReport BuildReport
		wantError  error
	}{
		{
			name:       "nonempty file",
			source:     strings.NewReader("package main"),
			wantReport: BuildReport{Successful: true, Status: "passed", Details: "file is not empty"},
		},
		{
			name:       "empty file",
			source:     strings.NewReader(""),
			wantReport: BuildReport{Status: "failed", Details: "empty file"},
		},
		{
			name:      "read error",
			source:    iotest.ErrReader(readError),
			wantError: readError,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			report, err := AnalyzeFile(io.NopCloser(tt.source))
			if !errors.Is(err, tt.wantError) || report != tt.wantReport {
				t.Fatalf("AnalyzeFile() = (%+v, %v), want (%+v, %v)", report, err, tt.wantReport, tt.wantError)
			}
		})
	}
}
