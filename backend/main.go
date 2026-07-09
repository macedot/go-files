package main

import (
	"fmt"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

func main() {
	cfg := loadConfig()

	if err := os.MkdirAll(cfg.StorageDir, 0o750); err != nil {
		log.Fatalf("create storage dir: %v", err)
	}
	if err := os.MkdirAll(cfg.TempDir, 0o750); err != nil {
		log.Fatalf("create temp dir: %v", err)
	}

	store, err := newMetadataStore(cfg.MetaDir)
	if err != nil {
		log.Fatalf("metadata store: %v", err)
	}
	sessions, err := newSessionStore(cfg.TempDir, cfg.SessionTTL)
	if err != nil {
		log.Fatalf("session store: %v", err)
	}

	// Cleanup expired records and orphaned files on startup, then periodically.
	cleanup(cfg, store)
	go func() {
		for range time.Tick(15 * time.Minute) {
			cleanup(cfg, store)
		}
	}()

	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/health", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `{"status":"ok"}`)
	})
	mux.HandleFunc("POST /api/upload/init", handleUploadInit(cfg, sessions))
	mux.HandleFunc("POST /api/upload/chunk", handleUploadChunk(cfg, sessions))
	mux.HandleFunc("POST /api/upload/finalize", handleUploadFinalize(cfg, sessions, store))
	mux.HandleFunc("POST /api/upload/simple", handleSimpleUpload(cfg, store))
	mux.HandleFunc("GET /api/files/", handleFileInfo(cfg, store))
	mux.HandleFunc("GET /api/download/", handleDownload(cfg, store))

	srv := &http.Server{
		Addr:         cfg.ListenAddr,
		Handler:      mux,
		ReadTimeout:  2 * time.Minute,
		WriteTimeout: 0, // allow long downloads
		IdleTimeout:  120 * time.Second,
	}

	log.Printf("go-share listening on %s (base-url=%s, max-size=%d, chunk-size=%d)", cfg.ListenAddr, cfg.BaseURL, cfg.MaxFileSize, cfg.ChunkSize)
	log.Fatal(srv.ListenAndServe())
}

func cleanup(cfg Config, store *MetadataStore) {
	records := store.All()
	now := time.Now()
	for _, r := range records {
		if now.After(r.ExpiresAt) {
			storagePath := filepath.Join(cfg.StorageDir, r.StoragePath)
			_ = os.Remove(storagePath)
			if err := store.Delete(r.ID); err != nil {
				log.Printf("cleanup: failed to delete record %s: %v", r.ID, err)
			}
		}
	}

	// Remove orphaned files in storage dir that have no metadata.
	entries, err := os.ReadDir(cfg.StorageDir)
	if err != nil {
		log.Printf("cleanup: cannot read storage dir: %v", err)
		return
	}
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		name := entry.Name()
		if strings.HasSuffix(name, ".json") {
			continue
		}
		if _, ok := store.Get(name); !ok {
			_ = os.Remove(filepath.Join(cfg.StorageDir, name))
		}
	}
}
