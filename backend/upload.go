package main

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"sync"
	"time"
)

type UploadSession struct {
	ID          string
	Filename    string
	Size        int64
	MIMEType    string
	ChunkSize   int64
	TotalChunks int64
	Received    map[int]bool
	CreatedAt   time.Time
	mu          sync.Mutex
}

type SessionStore struct {
	mu       sync.RWMutex
	sessions map[string]*UploadSession
	tempDir  string
	ttl      time.Duration
}

func newSessionStore(tempDir string, ttl time.Duration) (*SessionStore, error) {
	if err := os.MkdirAll(tempDir, 0o750); err != nil {
		return nil, fmt.Errorf("create temp dir: %w", err)
	}
	s := &SessionStore{
		sessions: make(map[string]*UploadSession),
		tempDir:  tempDir,
		ttl:      ttl,
	}
	go s.cleanupLoop()
	return s, nil
}

func (ss *SessionStore) cleanupLoop() {
	ticker := time.NewTicker(5 * time.Minute)
	defer ticker.Stop()
	for range ticker.C {
		ss.purgeExpired()
	}
}

func (ss *SessionStore) purgeExpired() {
	ss.mu.Lock()
	defer ss.mu.Unlock()
	now := time.Now()
	for id, sess := range ss.sessions {
		if now.Sub(sess.CreatedAt) > ss.ttl {
			_ = os.RemoveAll(filepath.Join(ss.tempDir, id))
			delete(ss.sessions, id)
		}
	}
}

func (ss *SessionStore) Create(filename string, size int64, mimeType string, chunkSize int64) (*UploadSession, error) {
	if size <= 0 {
		return nil, fmt.Errorf("size must be positive")
	}
	if chunkSize <= 0 {
		chunkSize = 10 << 20
	}
	totalChunks := size / chunkSize
	if size%chunkSize != 0 {
		totalChunks++
	}
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return nil, err
	}
	id := hex.EncodeToString(b)
	sess := &UploadSession{
		ID:          id,
		Filename:    filename,
		Size:        size,
		MIMEType:    mimeType,
		ChunkSize:   chunkSize,
		TotalChunks: totalChunks,
		Received:    make(map[int]bool),
		CreatedAt:   time.Now(),
	}
	if err := os.MkdirAll(filepath.Join(ss.tempDir, id), 0o750); err != nil {
		return nil, err
	}
	ss.mu.Lock()
	defer ss.mu.Unlock()
	ss.sessions[id] = sess
	return sess, nil
}

func (ss *SessionStore) Get(id string) (*UploadSession, bool) {
	ss.mu.RLock()
	defer ss.mu.RUnlock()
	sess, ok := ss.sessions[id]
	return sess, ok
}

func (ss *SessionStore) Delete(id string) {
	ss.mu.Lock()
	defer ss.mu.Unlock()
	_ = os.RemoveAll(filepath.Join(ss.tempDir, id))
	delete(ss.sessions, id)
}

type initRequest struct {
	Filename string `json:"filename"`
	Size     int64  `json:"size"`
	MIMEType string `json:"mime_type"`
}

type initResponse struct {
	SessionID   string `json:"session_id"`
	ChunkSize   int64  `json:"chunk_size"`
	TotalChunks int64  `json:"total_chunks"`
}

type finalizeResponse struct {
	ID          string `json:"id"`
	DownloadURL string `json:"download_url"`
	LandingURL  string `json:"landing_url"`
	ExpiresAt   string `json:"expires_at"`
}

func handleUploadInit(cfg Config, sessions *SessionStore) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req initRequest
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&req); err != nil {
			http.Error(w, "invalid json", http.StatusBadRequest)
			return
		}
		if req.Size > cfg.MaxFileSize {
			http.Error(w, fmt.Sprintf("file too large (max %d bytes)", cfg.MaxFileSize), http.StatusRequestEntityTooLarge)
			return
		}
		if req.Size == 0 {
			http.Error(w, "size must be positive", http.StatusBadRequest)
			return
		}
		sess, err := sessions.Create(sanitizeFilename(req.Filename), req.Size, req.MIMEType, cfg.ChunkSize)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(initResponse{
			SessionID:   sess.ID,
			ChunkSize:   sess.ChunkSize,
			TotalChunks: sess.TotalChunks,
		})
	}
}

func handleUploadChunk(cfg Config, sessions *SessionStore) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if err := r.ParseMultipartForm(cfg.ChunkSize + 1024); err != nil {
			http.Error(w, "bad multipart form", http.StatusBadRequest)
			return
		}
		sessionID := r.FormValue("session_id")
		indexStr := r.FormValue("index")
		if sessionID == "" || indexStr == "" {
			http.Error(w, "missing session_id or index", http.StatusBadRequest)
			return
		}
		index, err := strconv.Atoi(indexStr)
		if err != nil || index < 0 {
			http.Error(w, "invalid index", http.StatusBadRequest)
			return
		}
		sess, ok := sessions.Get(sessionID)
		if !ok {
			http.Error(w, "session not found", http.StatusNotFound)
			return
		}
		if int64(index) >= sess.TotalChunks {
			http.Error(w, "index out of range", http.StatusBadRequest)
			return
		}

		file, _, err := r.FormFile("data")
		if err != nil {
			http.Error(w, "missing data field", http.StatusBadRequest)
			return
		}
		defer file.Close()

		chunkPath := filepath.Join(cfg.TempDir, sess.ID, strconv.Itoa(index))
		out, err := os.Create(chunkPath)
		if err != nil {
			http.Error(w, "storage error", http.StatusInternalServerError)
			return
		}
		defer out.Close()

		limit := sess.ChunkSize + 1024
		_, err = io.Copy(out, io.LimitReader(file, limit))
		if err != nil {
			http.Error(w, "write error", http.StatusInternalServerError)
			return
		}

		sess.mu.Lock()
		sess.Received[index] = true
		sess.mu.Unlock()

		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]bool{"ok": true})
	}
}

func handleUploadFinalize(cfg Config, sessions *SessionStore, store *MetadataStore) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			SessionID string `json:"session_id"`
		}
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&req); err != nil {
			http.Error(w, "invalid json", http.StatusBadRequest)
			return
		}
		sess, ok := sessions.Get(req.SessionID)
		if !ok {
			http.Error(w, "session not found", http.StatusNotFound)
			return
		}
		sess.mu.Lock()
		missing := []int{}
		for i := 0; int64(i) < sess.TotalChunks; i++ {
			if !sess.Received[i] {
				missing = append(missing, i)
			}
		}
		sess.mu.Unlock()
		if len(missing) > 0 {
			http.Error(w, fmt.Sprintf("missing chunks: %v", missing), http.StatusBadRequest)
			return
		}

		id, err := generateID()
		if err != nil {
			http.Error(w, "internal error", http.StatusInternalServerError)
			return
		}
		if err := os.MkdirAll(cfg.StorageDir, 0o750); err != nil {
			http.Error(w, "storage error", http.StatusInternalServerError)
			return
		}
		storagePath := filepath.Join(cfg.StorageDir, id)
		finalFile, err := os.Create(storagePath)
		if err != nil {
			http.Error(w, "storage error", http.StatusInternalServerError)
			return
		}

		var written int64
		for i := 0; int64(i) < sess.TotalChunks; i++ {
			chunkPath := filepath.Join(cfg.TempDir, sess.ID, strconv.Itoa(i))
			cf, err := os.Open(chunkPath)
			if err != nil {
				finalFile.Close()
				http.Error(w, "chunk read error", http.StatusInternalServerError)
				return
			}
			n, err := io.Copy(finalFile, cf)
			cf.Close()
			if err != nil {
				finalFile.Close()
				http.Error(w, "assemble error", http.StatusInternalServerError)
				return
			}
			written += n
		}
		finalFile.Close()

		if written != sess.Size {
			_ = os.Remove(storagePath)
			http.Error(w, fmt.Sprintf("size mismatch: expected %d, got %d", sess.Size, written), http.StatusBadRequest)
			return
		}

		record := &FileRecord{
			ID:           id,
			OriginalName: sess.Filename,
			Size:         sess.Size,
			MIMEType:     sess.MIMEType,
			CreatedAt:    time.Now(),
			ExpiresAt:    time.Now().Add(cfg.DefaultTTL),
			MaxDownloads: cfg.DefaultMaxDownloads,
			StoragePath:  id,
		}
		if err := store.Save(record); err != nil {
			_ = os.Remove(storagePath)
			http.Error(w, "metadata error", http.StatusInternalServerError)
			return
		}

		sessions.Delete(sess.ID)

		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(finalizeResponse{
			ID:          id,
			DownloadURL: cfg.BaseURL + "/api/download/" + id,
			LandingURL:  cfg.BaseURL + "/d/" + id,
			ExpiresAt:   record.ExpiresAt.Format(time.RFC3339),
		})
	}
}

func handleSimpleUpload(cfg Config, store *MetadataStore) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		limit := cfg.ChunkSize + 1024
		r.Body = http.MaxBytesReader(w, r.Body, limit)
		if err := r.ParseMultipartForm(limit); err != nil {
			http.Error(w, "bad multipart form", http.StatusBadRequest)
			return
		}
		file, header, err := r.FormFile("file")
		if err != nil {
			http.Error(w, "missing file field", http.StatusBadRequest)
			return
		}
		defer file.Close()

		if header.Size > cfg.ChunkSize {
			http.Error(w, fmt.Sprintf("file too large for simple upload (max %d bytes); use chunked upload", cfg.ChunkSize), http.StatusRequestEntityTooLarge)
			return
		}

		id, err := generateID()
		if err != nil {
			http.Error(w, "internal error", http.StatusInternalServerError)
			return
		}
		if err := os.MkdirAll(cfg.StorageDir, 0o750); err != nil {
			http.Error(w, "storage error", http.StatusInternalServerError)
			return
		}
		storagePath := filepath.Join(cfg.StorageDir, id)
		out, err := os.Create(storagePath)
		if err != nil {
			http.Error(w, "storage error", http.StatusInternalServerError)
			return
		}
		n, err := io.Copy(out, io.LimitReader(file, cfg.ChunkSize+1))
		out.Close()
		if err != nil {
			_ = os.Remove(storagePath)
			http.Error(w, "write error", http.StatusInternalServerError)
			return
		}
		if n > cfg.ChunkSize {
			_ = os.Remove(storagePath)
			http.Error(w, "file too large", http.StatusRequestEntityTooLarge)
			return
		}

		record := &FileRecord{
			ID:           id,
			OriginalName: sanitizeFilename(header.Filename),
			Size:         n,
			MIMEType:     header.Header.Get("Content-Type"),
			CreatedAt:    time.Now(),
			ExpiresAt:    time.Now().Add(cfg.DefaultTTL),
			MaxDownloads: cfg.DefaultMaxDownloads,
			StoragePath:  id,
		}
		if record.MIMEType == "" {
			record.MIMEType = "application/octet-stream"
		}
		if err := store.Save(record); err != nil {
			_ = os.Remove(storagePath)
			http.Error(w, "metadata error", http.StatusInternalServerError)
			return
		}

		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(finalizeResponse{
			ID:          id,
			DownloadURL: cfg.BaseURL + "/api/download/" + id,
			LandingURL:  cfg.BaseURL + "/d/" + id,
			ExpiresAt:   record.ExpiresAt.Format(time.RFC3339),
		})
	}
}
