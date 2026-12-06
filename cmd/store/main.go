package main

import (
	"log"
	"net/http"
	"os"
	"time"

	"hw-3/cmd/store/adapters"
	"hw-3/cmd/store/domain"
)

func main() {
	directory := os.Getenv("STORE_DIR")
	if directory == "" {
		directory = "./data/store"
	}
	repository, err := adapters.NewSimpleStorageRepository(directory)
	if err != nil {
		log.Fatal(err)
	}

	submissions := domain.NewSubmissionService(repository)
	mux := http.NewServeMux()
	mux.Handle("POST /submissions", adapters.NewFileUploader(submissions))
	mux.HandleFunc("GET /artifacts/{artifact_id}", adapters.ArtifactDownloadHandler(repository))

	port := os.Getenv("STORE_PORT")
	if port == "" {
		port = os.Getenv("PORT")
	}
	if port == "" {
		port = "8082"
	}
	server := &http.Server{
		Addr:              ":" + port,
		Handler:           mux,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      60 * time.Second,
		IdleTimeout:       60 * time.Second,
	}
	log.Printf("store listening on %s", server.Addr)
	log.Fatal(server.ListenAndServe())
}
