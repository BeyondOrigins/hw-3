package adapters

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
)

var (
	errInvalidArtifactID = errors.New("invalid artifact ID")
	errArtifactNotFound  = errors.New("artifact not found")
)

type ArtifactDownloader struct {
	storeURL *url.URL
	client   *http.Client
}

func NewArtifactDownloader(storeAddress string, client *http.Client) (*ArtifactDownloader, error) {
	storeURL, err := url.Parse(storeAddress)
	if err != nil || storeURL.Hostname() == "" || (storeURL.Scheme != "http" && storeURL.Scheme != "https") {
		return nil, errors.New("STORE_URL must be an absolute HTTP or HTTPS URL")
	}
	return &ArtifactDownloader{storeURL: storeURL, client: client}, nil
}

func (downloader *ArtifactDownloader) Open(ctx context.Context, artifactID string) (io.ReadCloser, error) {
	artifactID = strings.TrimSpace(artifactID)
	if artifactID == "" || artifactID == "." || artifactID == ".." || strings.ContainsAny(artifactID, "/\\") {
		return nil, errInvalidArtifactID
	}
	target := downloader.storeURL.JoinPath("artifacts", url.PathEscape(artifactID))
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, target.String(), nil)
	if err != nil {
		return nil, err
	}
	response, err := downloader.client.Do(request)
	if err != nil {
		return nil, err
	}
	if response.StatusCode == http.StatusOK {
		return response.Body, nil
	}
	response.Body.Close()

	switch response.StatusCode {
	case http.StatusBadRequest:
		return nil, errInvalidArtifactID
	case http.StatusNotFound:
		return nil, errArtifactNotFound
	default:
		return nil, fmt.Errorf("unexpected Store HTTP status %d", response.StatusCode)
	}
}
