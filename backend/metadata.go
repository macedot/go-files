package main

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

type FileRecord struct {
	ID            string    `json:"id"`
	OriginalName  string    `json:"original_name"`
	Size          int64     `json:"size"`
	MIMEType      string    `json:"mime_type"`
	CreatedAt     time.Time `json:"created_at"`
	ExpiresAt     time.Time `json:"expires_at"`
	MaxDownloads  int       `json:"max_downloads"`
	DownloadsUsed int       `json:"downloads_used"`
	StoragePath   string    `json:"storage_path"`
}

type MetadataStore struct {
	mu     sync.RWMutex
	records map[string]*FileRecord
	dir     string
}

func newMetadataStore(dir string) (*MetadataStore, error) {
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return nil, fmt.Errorf("create meta dir: %w", err)
	}
	s := &MetadataStore{
		records: make(map[string]*FileRecord),
		dir:     dir,
	}
	if err := s.loadAll(); err != nil {
		return nil, err
	}
	return s, nil
}

func (s *MetadataStore) loadAll() error {
	entries, err := os.ReadDir(s.dir)
	if err != nil {
		return fmt.Errorf("read meta dir: %w", err)
	}
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".json") {
			continue
		}
		path := filepath.Join(s.dir, entry.Name())
		data, err := os.ReadFile(path)
		if err != nil {
			return fmt.Errorf("read %s: %w", path, err)
		}
		var r FileRecord
		if err := json.Unmarshal(data, &r); err != nil {
			return fmt.Errorf("parse %s: %w", path, err)
		}
		s.records[r.ID] = &r
	}
	return nil
}

func (s *MetadataStore) Get(id string) (*FileRecord, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	r, ok := s.records[id]
	return r, ok
}

func (s *MetadataStore) Save(r *FileRecord) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	data, err := json.MarshalIndent(r, "", "  ")
	if err != nil {
		return err
	}
	path := filepath.Join(s.dir, r.ID+".json")
	if err := os.WriteFile(path, data, 0o640); err != nil {
		return fmt.Errorf("write meta: %w", err)
	}
	s.records[r.ID] = r
	return nil
}

func (s *MetadataStore) IncrementDownloads(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	r, ok := s.records[id]
	if !ok {
		return fmt.Errorf("not found")
	}
	r.DownloadsUsed++
	data, err := json.MarshalIndent(r, "", "  ")
	if err != nil {
		return err
	}
	path := filepath.Join(s.dir, r.ID+".json")
	if err := os.WriteFile(path, data, 0o640); err != nil {
		return fmt.Errorf("write meta: %w", err)
	}
	return nil
}

func (s *MetadataStore) Delete(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.records, id)
	path := filepath.Join(s.dir, id+".json")
	return os.Remove(path)
}

func (s *MetadataStore) All() []*FileRecord {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]*FileRecord, 0, len(s.records))
	for _, r := range s.records {
		out = append(out, r)
	}
	return out
}

func generateID() (string, error) {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

func sanitizeFilename(name string) string {
	name = filepath.Base(name)
	name = strings.Map(func(r rune) rune {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '.' || r == '-' || r == '_' {
			return r
		}
		return '_'
	}, name)
	if name == "" || name == "." || name == ".." {
		name = "file.bin"
	}
	reserved := map[string]bool{
		"CON": true, "PRN": true, "AUX": true, "NUL": true,
		"COM1": true, "COM2": true, "COM3": true, "COM4": true, "COM5": true, "COM6": true, "COM7": true, "COM8": true, "COM9": true,
		"LPT1": true, "LPT2": true, "LPT3": true, "LPT4": true, "LPT5": true, "LPT6": true, "LPT7": true, "LPT8": true, "LPT9": true,
	}
	upper := strings.ToUpper(strings.TrimSuffix(name, filepath.Ext(name)))
	if reserved[upper] {
		name = "_" + name
	}
	if len(name) > 200 {
		name = name[:200]
	}
	return name
}
