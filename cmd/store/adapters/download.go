package adapters

import (
	"errors"
	"io"
	"log"
	"net/http"
	"os"

	"hw-3/cmd/store/ports"
)

func ArtifactDownloadHandler(repository ports.StorageRepository) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		file, err := repository.Open(r.PathValue("artifact_id"))
		if err != nil {
			switch {
			case errors.Is(err, os.ErrInvalid):
				http.Error(w, "invalid artifact_id", http.StatusBadRequest)
			case errors.Is(err, os.ErrNotExist):
				http.Error(w, "artifact not found", http.StatusNotFound)
			default:
				log.Printf("open artifact: %v", err)
				http.Error(w, "could not open artifact", http.StatusInternalServerError)
			}
			return
		}
		defer file.Close()

		w.Header().Set("Content-Type", "application/octet-stream")
		if _, err := io.Copy(w, file); err != nil {
			log.Printf("stream artifact: %v", err)
			panic(http.ErrAbortHandler)
		}
	}
}
