package domain

import (
	"io"
)

type BuildReport struct {
	Successful bool   `json:"successful"`
	Status     string `json:"status"`
	Details    string `json:"details"`
}

func AnalyzeFile(file io.ReadCloser) (BuildReport, error) {
	var buf = make([]byte, 1)
	_, err := io.ReadFull(file, buf)
	var report BuildReport
	switch err {
	case io.EOF:
		report = BuildReport{
			Successful: false,
			Status:     "failed",
			Details:    "empty file",
		}
		err = nil
	case nil:
		report = BuildReport{
			Successful: true,
			Status:     "passed",
			Details:    "file is not empty",
		}
	default:
		return BuildReport{}, err
	}
	return report, err
}
