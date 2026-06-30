package main

import (
	"os"
	"strconv"
	"strings"
	"time"
)

type Config struct {
	BaseURL             string
	ListenAddr          string
	MaxFileSize         int64
	ChunkSize           int64
	StorageDir          string
	MetaDir             string
	TempDir             string
	DefaultTTL          time.Duration
	DefaultMaxDownloads int
	SessionTTL          time.Duration
}

func loadConfig() Config {
	cfg := Config{
		BaseURL:             envString("BASE_URL", "http://localhost:8080"),
		ListenAddr:          envString("LISTEN_ADDR", ":8080"),
		MaxFileSize:         envInt64("MAX_FILE_SIZE", 1<<30), // 1 GiB
		ChunkSize:           envInt64("CHUNK_SIZE", 10<<20),   // 10 MiB
		StorageDir:          envString("STORAGE_DIR", "/data/uploads"),
		MetaDir:             envString("META_DIR", "/data/meta"),
		TempDir:             envString("TEMP_DIR", "/data/temp"),
		DefaultTTL:          envDuration("DEFAULT_TTL", 24*time.Hour),
		DefaultMaxDownloads: envInt("DEFAULT_MAX_DOWNLOADS", 0), // 0 = unlimited
		SessionTTL:          envDuration("SESSION_TTL", 24*time.Hour),
	}
	cfg.BaseURL = strings.TrimRight(cfg.BaseURL, "/")
	return cfg
}

func envString(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func envInt(key string, fallback int) int {
	if v := os.Getenv(key); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			return n
		}
	}
	return fallback
}

func envInt64(key string, fallback int64) int64 {
	if v := os.Getenv(key); v != "" {
		if n, err := strconv.ParseInt(v, 10, 64); err == nil {
			return n
		}
	}
	return fallback
}

func envDuration(key string, fallback time.Duration) time.Duration {
	if v := os.Getenv(key); v != "" {
		if d, err := time.ParseDuration(v); err == nil {
			return d
		}
	}
	return fallback
}
