package main

import (
	"log"
	"net/http"
	"os"
	"time"

	"hw-3/cmd/analyze/adapters"
	"hw-3/cmd/analyze/domain"
)

func main() {
	storeURL := os.Getenv("STORE_URL")
	if storeURL == "" {
		storeURL = "http://localhost:8082"
	}
	client := &http.Client{
		Timeout: 5 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
	downloader, err := adapters.NewArtifactDownloader(storeURL, client)
	if err != nil {
		log.Fatal(err)
	}

	mux := http.NewServeMux()
	mux.Handle("POST /reports", adapters.NewAnalysisHandler(downloader, domain.AnalyzeFile))

	port := os.Getenv("ANALYZE_PORT")
	if port == "" {
		port = os.Getenv("PORT")
	}
	if port == "" {
		port = "8081"
	}
	server := &http.Server{
		Addr:              ":" + port,
		Handler:           mux,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      60 * time.Second,
		IdleTimeout:       60 * time.Second,
	}
	log.Printf("analyze listening on %s", server.Addr)
	log.Fatal(server.ListenAndServe())
}
