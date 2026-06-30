# Plan: go-share — Single-File Sharing Service (Go + Svelte + Caddy)

## 1. Goal
Build a self-hosted, single-file sharing service that combines:
- The **curl-friendly upload** experience from `macedot/go-temp` (`curl -F file=@...`).
- The **web upload + shareable download link** experience from `akitaonrails/FrankMega`.

Constraints and decisions from the user:
- **Single file sharing only** — one upload yields one link to one file.
- **Files stored as-is** — no zip, no encryption (for now).
- **1 GB max per file**.
- **Works behind Cloudflare Tunnels** — requires a chunked/resumable upload protocol (Cloudflare free/pro plans cap single request bodies at ~100 MB).
- **Frontend/backend separated** — Svelte SPA on the frontend, standard-library Go HTTP server on the backend.
- **Caddy** is the public web server / reverse proxy.
- **Docker Compose** is the primary deployment target from day one.
- **`.gitignore` denies everything by default** and only explicitly allows tracked files.

## 2. What we borrow from each reference project

### From `macedot/go-temp`
- Simple `curl -F "file=@..."` upload flow.
- Caddy as the public entrypoint (static files + reverse proxy).
- Docker Compose as the runtime contract.
- Environment-driven configuration (`BASE_URL`, `MAX_SIZE`, etc.).
- Opaque GUID-based download URL.

### From `akitaonrails/FrankMega`
- A polished web upload page as the primary UX.
- Single-file share link with metadata (filename, size, expiration, remaining downloads).
- Two-step download: landing page shows file info, then click to consume a download.
- Cloudflare Tunnel-friendly deployment model (compose + optional `cloudflared` sidecar).

### Deliberate deviations
- **No encryption/zip** — user explicitly wants the raw file stored.
- **No user accounts / invites / auth** — user did not request it; keeping the trusted surface small.
- **No S3/MinIO dependency** — files live on a local Docker volume, served by Go streaming.
- **No Rails** — backend is stdlib Go; frontend is Svelte.

## 3. High-level architecture

```
┌─────────────────┐     Cloudflare Tunnel (optional)      ┌─────────────────┐
│   End user      │ ◄──────────────────────────────────► │   Caddy :80/:443│
│  (browser/curl) │                                     └────────┬────────┘
└─────────────────┘                                              │
                                                                 ▼
                                          ┌──────────────────────────────┐
                                          │  Caddy routes:               │
                                          │  /  ──► static Svelte build  │
                                          │  /api/* ──► Go backend       │
                                          │  /d/<token> ──► static app   │
                                          │  /download/<token> ──► Go     │
                                          └──────────────────────────────┘
                                                                 │
                                     ┌─────────────┐             │
                                     │  Svelte SPA │◄────────────┘
                                     │  (upload    │     / (static)
                                     │   + landing)│
                                     └─────────────┘
                                           │
                                           │ chunked upload API
                                           ▼
                                     ┌─────────────┐
                                     │  Go backend │  :8080
                                     │  stdlib     │
                                     │  net/http   │
                                     └──────┬──────┘
                                            │
                            ┌───────────────┼───────────────┐
                            ▼               ▼               ▼
                     ┌────────────┐  ┌────────────┐  ┌────────────┐
                     │ uploads/   │  │  meta/     │  │  temp/     │
                     │ raw files  │  │ JSON index │  │ chunks     │
                     └────────────┘  └────────────┘  └────────────┘
```

## 4. Tech stack

| Layer | Technology | Rationale |
|-------|------------|-----------|
| Reverse proxy / static server | Caddy 2 | Handles TLS, compression, range requests, simple config |
| Backend | Go 1.23+ stdlib (`net/http`, `encoding/json`, `crypto/rand`) | User requested std Go; avoids framework lock-in |
| Frontend | Svelte 5 + Vite | Lightweight, compiled, minimal runtime |
| UI styling | Tailwind CSS (optional) or plain CSS | Keeps bundle small; user did not specify |
| Container runtime | Docker + Docker Compose | Required from the start |
| Storage | Local bind/volume mounts (`uploads/`, `meta/`, `temp/`) | Simple, no external DB or object store |
| Cloudflare Tunnel | Optional `cloudflared` service in compose | Same pattern as FrankMega |

## 5. Directory layout

```
go-files/
├── .gitignore              # deny all, allow only tracked files
├── README.md               # quick start & usage
├── PLAN.md                 # this plan, copied into the repo
├── .env.example            # environment template
├── docker-compose.yml      # production/local stack
├── docker-compose.dev.yml  # dev stack with live reload
├── Dockerfile.backend      # Go backend builder + runtime
├── Dockerfile.frontend     # Svelte builder (multi-stage, outputs static/)
├── backend/
│   ├── go.mod
│   ├── main.go
│   ├── handlers.go
│   ├── storage.go
│   ├── upload.go
│   ├── download.go
│   └── metadata.go
├── frontend/
│   ├── package.json
│   ├── vite.config.js
│   ├── svelte.config.js
│   ├── index.html
│   ├── src/
│   │   ├── main.js
│   │   ├── App.svelte
│   │   ├── components/
│   │   │   ├── UploadForm.svelte
│   │   │   └── DownloadLanding.svelte
│   │   └── lib/
│   │       └── api.js
│   └── public/
├── caddy/
│   ├── Caddyfile           # production Caddy config
│   └── Caddyfile.dev
└── scripts/
    └── upload.sh           # curl helper for chunked uploads
```

## 6. Backend design (Go stdlib)

### 6.1 Configuration (env vars)
- `BASE_URL` — public URL used in generated links (`https://share.example.com`).
- `LISTEN_ADDR` — internal bind address (default `:8080`).
- `MAX_FILE_SIZE` — bytes (default `1073741824`, 1 GB).
- `CHUNK_SIZE` — bytes (default `10 MB`, must be ≤ Cloudflare limit).
- `STORAGE_DIR` — raw file storage (default `/data/uploads`).
- `META_DIR` — metadata JSON files (default `/data/meta`).
- `TEMP_DIR` — in-progress chunk assembly (default `/data/temp`).
- `DEFAULT_TTL` — link lifetime (default `24h`).
- `DEFAULT_MAX_DOWNLOADS` — `0` = unlimited.

### 6.2 Data model
A single metadata record per upload:

```go
type FileRecord struct {
    ID              string    `json:"id"`              // opaque token (32 hex chars)
    OriginalName    string    `json:"original_name"`   // sanitized filename
    Size            int64     `json:"size"`
    MIMEType        string    `json:"mime_type"`
    CreatedAt       time.Time `json:"created_at"`
    ExpiresAt       time.Time `json:"expires_at"`
    MaxDownloads    int       `json:"max_downloads"`   // 0 = unlimited
    DownloadsUsed   int       `json:"downloads_used"`
    StoragePath     string    `json:"storage_path"`    // relative path inside STORAGE_DIR
}
```

Persistence: one JSON file per record (`meta/<id>.json`) plus an in-memory map rebuilt on startup. Protected by a `sync.RWMutex`.

### 6.3 HTTP API

| Method | Path | Description |
|--------|------|-------------|
| `GET` | `/api/health` | Health check |
| `POST` | `/api/upload/init` | Begin chunked upload |
| `POST` | `/api/upload/chunk` | Upload one chunk |
| `POST` | `/api/upload/finalize` | Finish upload, get link |
| `POST` | `/api/upload/simple` | Non-chunked single-shot upload (curl-friendly, limited by `CHUNK_SIZE`) |
| `GET` | `/api/files/<id>` | Public metadata for landing page |
| `GET` | `/api/download/<id>` | Stream raw file, increment counter |
| `DELETE` | `/api/files/<id>` | Optional: delete own upload (out of scope v1) |

### 6.4 Chunked upload protocol
1. **Init**: `POST /api/upload/init`
   - Body JSON: `{ "filename": "movie.mkv", "size": 1073741824, "mime_type": "video/x-matroska" }`
   - Response: `{ "session_id": "uuid", "chunk_size": 10485760, "total_chunks": 103 }`
2. **Chunk**: `POST /api/upload/chunk`
   - Multipart: `session_id`, `index`, and raw bytes in `data`.
   - Server writes chunk to `temp/<session_id>/<index>` and tracks received indexes.
3. **Finalize**: `POST /api/upload/finalize`
   - Body JSON: `{ "session_id": "uuid" }`
   - Server assembles chunks in order to `uploads/<id>`, writes metadata, returns `{ "download_url": ".../d/<id>" }`

If a chunk upload fails, the client can retry the same `index`; the server overwrites/verifies.

### 6.5 Simple upload endpoint (`/api/upload/simple`)
- Accepts `multipart/form-data` with a single `file` field.
- Max size = `CHUNK_SIZE` (default 10 MB).
- Returns the same JSON as finalize.
- This is the endpoint used by the curl one-liner for small files and by any client that does not need Cloudflare Tunnel chunking.

### 6.6 Download endpoint
- `GET /api/download/<id>` validates:
  - Record exists.
  - Not expired.
  - `DownloadsUsed < MaxDownloads` (unless unlimited).
- Sets headers:
  - `Content-Type: <mime>` (fallback `application/octet-stream`).
  - `Content-Disposition: attachment; filename="<original_name>"`
  - `Content-Length` from file size.
- Uses `http.ServeContent` to support range requests and resume.
- After headers succeed, increments `DownloadsUsed`.

### 6.7 Cleanup
- A background goroutine runs every 15 minutes, deletes expired records and their storage files.
- On startup, the same routine prunes orphans.

## 7. Frontend design (Svelte)

### 7.1 Routes (hash or path)
Caddy will route all non-API paths to `index.html` so Svelte can handle routing.

| Route | Purpose |
|-------|---------|
| `/` | Upload page (drag-and-drop + progress) |
| `/d/<id>` | Download landing page (file info + download button) |
| `/done` | Post-upload screen showing the shareable link |

### 7.2 Upload flow
1. User selects a file.
2. UI calls `POST /api/upload/init`.
3. UI splits the file into chunks and uploads each with retry/backoff, showing progress.
4. UI calls `POST /api/upload/finalize`.
5. UI displays the shareable `/d/<id>` link and a copy button.

### 7.3 Download landing flow
1. User visits `/d/<id>`.
2. UI calls `GET /api/files/<id>` and displays filename, size, expiration, remaining downloads.
3. Clicking "Download" navigates to `/api/download/<id>` (full-page load to allow the browser to handle the streamed file).

### 7.4 Build output
- Vite builds to `frontend/dist/`.
- Caddy serves `dist/` as static files.

## 8. Caddy configuration

### Production `caddy/Caddyfile`

```caddy
{
    auto_https off  # handled by Cloudflare Tunnel
}

:80 {
    # API and downloads go to the Go backend
    handle /api/* {
        reverse_proxy backend:8080
    }

    # Download stream endpoint
    handle_path /download/* {
        reverse_proxy backend:8080
    }

    # Everything else is the Svelte SPA
    handle {
        root * /srv
        try_files {path} /index.html
        file_server
    }
}
```

Notes:
- Caddy does not terminate TLS; Cloudflare Tunnel provides TLS at the edge.
- For local dev without a tunnel, `Caddyfile.dev` enables Caddy's automatic HTTPS on `localhost` or a custom domain.

## 9. Docker Compose design

### `docker-compose.yml`

Services:
1. `backend`
   - Build from `Dockerfile.backend`.
   - Exposes port `8080` internally only.
   - Volumes: `./data/uploads`, `./data/meta`, `./data/temp`.
   - Env from `.env`.
2. `frontend`
   - Build from `Dockerfile.frontend` (multi-stage: build → copy static files to named volume).
   - Not running in production; just produces `/app/dist`.
3. `caddy`
   - Image `caddy:2`.
   - Port `80:80` (or `8080:80` for local).
   - Mounts `caddy/Caddyfile` and the `frontend` build output.
   - Depends on `backend`.
4. `cloudflared` (optional)
   - Image `cloudflare/cloudflared:latest`.
   - Command `tunnel run`.
   - Env `TUNNEL_TOKEN` from `.env`.

Volumes:
- `uploads`, `meta`, `temp` as named volumes or bind mounts.

### `docker-compose.dev.yml`

- Builds backend from local source with `air` or a simple `go run` watcher.
- Runs Vite dev server with HMR.
- Uses `Caddyfile.dev` to proxy to both dev servers.

## 10. `.gitignore` strategy

Deny-all pattern, then allow only what is tracked:

```gitignore
# Deny everything
*

# Allow root config/docs
!/.gitignore
!/README.md
!/PLAN.md
!/.env.example
!/docker-compose.yml
!/docker-compose.dev.yml
!/Dockerfile.backend
!/Dockerfile.frontend
!/Makefile

# Allow backend source
!/backend/
!/backend/**

# Allow frontend source
!/frontend/
!/frontend/**

# Allow Caddy config
!/caddy/
!/caddy/**

# Allow helper scripts
!/scripts/
!/scripts/**

# Re-deny build artifacts and secrets that live inside allowed dirs
**/node_modules
**/dist
**/.env
**/data
```

## 11. curl usage

### Small files (≤ chunk size, default 10 MB)
```bash
curl -F "file=@report.pdf" https://share.example.com/api/upload/simple
```

### Large files behind Cloudflare Tunnel
Use the provided helper script:
```bash
./scripts/upload.sh bigfile.iso
```

The script internally calls:
1. `curl -X POST /api/upload/init`
2. `curl -F` for each chunk
3. `curl -X POST /api/upload/finalize`

## 12. Security & operational notes

- **Filename sanitization**: strip path separators, control chars, and Windows reserved names.
- **MIME type sniffing**: trust the client-supplied MIME only for the `Content-Type` header; do not execute uploaded files.
- **Rate limiting**: defer to Cloudflare or Caddy; backend keeps minimal in-memory IP throttling (optional v2).
- **Resource limits**: `MaxBytesReader` on every endpoint; chunk temp dir disk quota monitored.
- **Trusted proxies**: backend reads `X-Forwarded-For` only when behind Caddy/Cloudflare; in direct mode, use the connection IP.
- **No auth**: anyone with the link can download until expiry/download limit.

## 13. Implementation phases

### Phase 1 — Backend core
- Go module, config parsing, metadata store.
- Simple upload endpoint.
- Chunked upload init/chunk/finalize.
- Download endpoint with streaming.
- Background cleanup.

### Phase 2 — Frontend
- Svelte project scaffold.
- Upload form with chunking progress.
- Download landing page.
- Build to `dist/`.

### Phase 3 — Caddy + Compose
- Caddyfile for static + proxy.
- Docker Compose production stack.
- Docker Compose dev stack.
- Backend/frontend Dockerfiles.

### Phase 4 — Polish
- `README.md`, `PLAN.md`, `.env.example`.
- curl helper script.
- Optional `cloudflared` service.
- End-to-end test: upload via web, download via curl, upload via curl.

## 14. Success criteria

- [ ] `docker compose up` starts Caddy + Go backend + built frontend.
- [ ] Uploading a 1 GB file via the Svelte UI succeeds behind a simulated chunked path.
- [ ] `curl -F file=@small.txt /api/upload/simple` returns a working download link.
- [ ] The download link shows file info on `/d/<id>` and streams the raw file unchanged.
- [ ] `.gitignore` blocks everything except explicitly allowed source/config files.
- [ ] Optional Cloudflare Tunnel sidecar starts and routes traffic correctly.
