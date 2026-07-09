package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

type fileInfoResponse struct {
	ID              string `json:"id"`
	OriginalName    string `json:"original_name"`
	Size            int64  `json:"size"`
	MIMEType        string `json:"mime_type"`
	CreatedAt       string `json:"created_at"`
	ExpiresAt       string `json:"expires_at"`
	MaxDownloads    int    `json:"max_downloads"`
	DownloadsUsed   int    `json:"downloads_used"`
	DownloadsLeft   int    `json:"downloads_left"`
	DownloadURL     string `json:"download_url"`
	LandingURL      string `json:"landing_url"`
}

func handleFileInfo(cfg Config, store *MetadataStore) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id := strings.TrimPrefix(r.URL.Path, "/api/files/")
		id = strings.TrimSpace(id)
		if id == "" {
			http.Error(w, "missing id", http.StatusBadRequest)
			return
		}
		record, ok := store.Get(id)
		if !ok {
			http.Error(w, "not found", http.StatusNotFound)
			return
		}
		if time.Now().After(record.ExpiresAt) {
			http.Error(w, "expired", http.StatusGone)
			return
		}
		left := -1
		if record.MaxDownloads > 0 {
			left = record.MaxDownloads - record.DownloadsUsed
			if left < 0 {
				left = 0
			}
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(fileInfoResponse{
			ID:            record.ID,
			OriginalName:  record.OriginalName,
			Size:          record.Size,
			MIMEType:      record.MIMEType,
			CreatedAt:     record.CreatedAt.Format(time.RFC3339),
			ExpiresAt:     record.ExpiresAt.Format(time.RFC3339),
			MaxDownloads:  record.MaxDownloads,
			DownloadsUsed: record.DownloadsUsed,
			DownloadsLeft: left,
			DownloadURL:   cfg.BaseURL + "/api/download/" + record.ID,
			LandingURL:    cfg.BaseURL + "/d/" + record.ID,
		})
	}
}

func handleDownload(cfg Config, store *MetadataStore) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id := strings.TrimPrefix(r.URL.Path, "/api/download/")
		id = strings.TrimSpace(id)
		if id == "" {
			http.Error(w, "missing id", http.StatusBadRequest)
			return
		}
		record, ok := store.Get(id)
		if !ok {
			http.Error(w, "not found", http.StatusNotFound)
			return
		}
		if time.Now().After(record.ExpiresAt) {
			http.Error(w, "expired", http.StatusGone)
			return
		}
		if record.MaxDownloads > 0 && record.DownloadsUsed >= record.MaxDownloads {
			http.Error(w, "download limit reached", http.StatusGone)
			return
		}

		storagePath := filepath.Join(cfg.StorageDir, record.StoragePath)
		f, err := os.Open(storagePath)
		if err != nil {
			http.Error(w, "file unavailable", http.StatusInternalServerError)
			return
		}
		defer f.Close()

		// Consume one download attempt before streaming.
		if record.MaxDownloads > 0 {
			if err := store.IncrementDownloads(id); err != nil {
				http.Error(w, "internal error", http.StatusInternalServerError)
				return
			}
		}

		w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, record.OriginalName))
		w.Header().Set("X-Content-Type-Options", "nosniff")
		// ServeContent sets Content-Length and supports Range requests.
		http.ServeContent(w, r, record.OriginalName, record.CreatedAt, f)
	}
}
