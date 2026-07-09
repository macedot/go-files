<h1 align="center">go-share</h1>

<p align="center"><strong>Self-hosted single-file sharing service</strong></p>

<p align="center">
  <img src="https://img.shields.io/github/license/macedot/go-files?color=blue" alt="License" />
  <img src="https://img.shields.io/badge/Go-1.23-00ADD8?logo=go&logoColor=white" alt="Go" />
  <img src="https://img.shields.io/badge/Svelte-5-FF3E00?logo=svelte&logoColor=white" alt="Svelte" />
  <img src="https://img.shields.io/badge/Caddy-2-1F7A8C?logo=caddy&logoColor=white" alt="Caddy" />
  <img src="https://img.shields.io/badge/Docker-Compose-2496ED?logo=docker&logoColor=white" alt="Docker" />
</p>

---

**go-share** is a minimal, self-hosted service for sharing a single file at a time. Upload from the web UI or straight from `curl`, get a time-limited link, and let the recipient download the file as-is — no zip, no encryption, no accounts.

Built with a **Go stdlib** backend, a **Svelte** frontend, and **Caddy** as the reverse proxy. Designed to work behind a **Cloudflare Tunnel** using chunked uploads to stay within Cloudflare's single-request body limits.

## Features

- **Single-file sharing** — one upload, one link, one file
- **Web upload** — drag-and-drop with a chunked progress bar
- **curl-friendly** — upload with `curl -F`, download with `curl -O -J`; helper script for large uploads
- **Chunked uploads** — splits files into 10 MiB chunks so 1 GB files work behind Cloudflare Tunnel
- **Time-limited links** — configurable TTL (default 24 h)
- **Download limits** — optional max download counter per link
- **Raw file storage** — files are stored as-is, not zipped or encrypted
- **Two-step download** — landing page shows file info, direct link, and wget/curl commands
- **Range request support** — resumes and streaming via `http.ServeContent`
- **Auto-cleanup** — background goroutine purges expired files and orphaned uploads
- **Multi-arch images** — `linux/amd64` and `linux/arm64` builds via GitHub Actions

## Quick Start

```bash
docker compose up --build
```

Open [http://localhost:8080](http://localhost:8080).

### Pre-built images (from GitHub release)

```bash
IMAGE_TAG=0.2.0 docker compose up
```

## Using curl

go-share is designed for shell workflows: upload a file, grab the link from the JSON response, and download it directly — no browser required.

### Upload (send)

**Small files** (up to `CHUNK_SIZE`, default 10 MiB):

```bash
curl -F "file=@report.pdf" https://share.example.com/api/upload/simple
```

**Large files** (chunked, required behind Cloudflare Tunnel):

```bash
BASE_URL=https://share.example.com ./scripts/upload.sh bigfile.iso
```

Both return JSON with `download_url` (direct file) and `landing_url` (share page):

```json
{
  "id": "a1b2c3d4e5f67890123456789abcdef0",
  "download_url": "https://share.example.com/api/download/a1b2c3d4e5f67890123456789abcdef0",
  "landing_url": "https://share.example.com/d/a1b2c3d4e5f67890123456789abcdef0",
  "expires_at": "2026-07-01T12:00:00Z"
}
```

Extract the direct link with `jq`:

```bash
DOWNLOAD_URL=$(curl -s -F "file=@report.pdf" https://share.example.com/api/upload/simple | jq -r .download_url)
```

### Download (receive)

Use `download_url` to fetch the raw file directly:

```bash
curl -O -J "https://share.example.com/api/download/a1b2c3d4e5f67890123456789abcdef0"
```

`-O` saves to the current directory; `-J` uses the original filename from the `Content-Disposition` header.

Or save to a specific path:

```bash
curl -L -o report.pdf "https://share.example.com/api/download/a1b2c3d4e5f67890123456789abcdef0"
```

End-to-end example (upload, then download to a new file):

```bash
RESPONSE=$(curl -s -F "file=@report.pdf" https://share.example.com/api/upload/simple)
DOWNLOAD_URL=$(echo "$RESPONSE" | jq -r .download_url)
curl -O -J "$DOWNLOAD_URL"
```

The share page at `landing_url` also shows the direct link and a ready-to-copy wget command for recipients who prefer that.

## Configuration

### Backend

| Variable | Default | Description |
|----------|---------|-------------|
| `BASE_URL` | `http://localhost:8080` | Public URL used in generated share links |
| `LISTEN_ADDR` | `:8080` | Internal HTTP listen address |
| `MAX_FILE_SIZE` | `1073741824` | Maximum upload size in bytes (default 1 GiB) |
| `CHUNK_SIZE` | `10485760` | Chunk size in bytes for chunked uploads (default 10 MiB) |
| `STORAGE_DIR` | `/data/uploads` | Raw file storage path |
| `META_DIR` | `/data/meta` | Metadata JSON storage path |
| `TEMP_DIR` | `/data/temp` | In-progress chunk storage path |
| `DEFAULT_TTL` | `24h` | Link lifetime (Go duration) |
| `DEFAULT_MAX_DOWNLOADS` | `0` | Max downloads per link; `0` = unlimited |
| `SESSION_TTL` | `24h` | How long unfinished upload sessions remain valid |

### Docker Compose

| Variable | Default | Description |
|----------|---------|-------------|
| `BASE_URL` | `http://localhost:8080` | Public URL used in generated links |
| `HTTP_PORT` | `8080` | Host port for Caddy |
| `MAX_FILE_SIZE` | `1073741824` | Maximum upload size in bytes |
| `CHUNK_SIZE` | `10485760` | Chunk size in bytes |
| `DEFAULT_TTL` | `24h` | Link lifetime |
| `DEFAULT_MAX_DOWNLOADS` | `0` | Max downloads per link |
| `TUNNEL_TOKEN` | _(unset)_ | Cloudflare Tunnel token; enable with `docker compose --profile tunnel up -d` |

## API

### `POST /api/upload/simple`

Single-shot upload for files up to `CHUNK_SIZE`.

```bash
curl -F "file=@report.pdf" https://share.example.com/api/upload/simple
```

**Response (200):**
```json
{
  "id": "a1b2c3d4e5f67890123456789abcdef0",
  "download_url": "https://share.example.com/api/download/a1b2c3d4e5f67890123456789abcdef0",
  "landing_url": "https://share.example.com/d/a1b2c3d4e5f67890123456789abcdef0",
  "expires_at": "2026-07-01T12:00:00Z"
}
```

### Chunked upload

For files larger than `CHUNK_SIZE` (required behind Cloudflare Tunnel):

1. `POST /api/upload/init` — start a session
2. `POST /api/upload/chunk` — upload each chunk
3. `POST /api/upload/finalize` — assemble and get the link

A helper script is provided:

```bash
BASE_URL=https://share.example.com ./scripts/upload.sh bigfile.iso
```

### `GET /api/files/<id>`

Returns public metadata for the landing page.

**Response (200):**
```json
{
  "id": "a1b2c3d4e5f67890123456789abcdef0",
  "original_name": "report.pdf",
  "size": 1048576,
  "mime_type": "application/pdf",
  "created_at": "2026-06-30T12:00:00Z",
  "expires_at": "2026-07-01T12:00:00Z",
  "max_downloads": 0,
  "downloads_used": 0,
  "downloads_left": -1,
  "download_url": "https://share.example.com/api/download/a1b2c3d4e5f67890123456789abcdef0",
  "landing_url": "https://share.example.com/d/a1b2c3d4e5f67890123456789abcdef0"
}
```

### `GET /api/download/<id>`

Streams the raw file with `Content-Disposition: attachment`. Supports range requests. This is the direct URL to use with `curl -O -J`, `wget --content-disposition`, or any HTTP client.

## Cloudflare Tunnel

1. Create a tunnel in the Cloudflare Zero Trust dashboard.
2. Add a public hostname pointing to `http://caddy:80`.
3. Copy the tunnel token into `.env` as `TUNNEL_TOKEN`.
4. Run:

```bash
docker compose --profile tunnel up -d
```

Set `BASE_URL` to your public domain so generated links point to the right place.

## Development

### Prerequisites

- Go 1.23+
- Node.js 20+
- npm

### Local development

```bash
# Terminal 1 — Backend (starts on :8080)
cd backend
go run .

# Terminal 2 — Frontend (starts on :5173, proxies /api → localhost:8080)
cd frontend
npm install
npm run dev
```

### Testing

```bash
# Backend
cd backend && go test ./...

# Frontend
cd frontend && npm test
```

## Architecture

```
┌──────────────────────────────────────────────────────────┐
│ Caddy :80                                                │
│  ├── /api/*        → backend:8080                        │
│  ├── /download/*   → backend:8080                        │
│  └── /*            → Svelte SPA (static files)           │
└──────────────────────────────────────────────────────────┘
                           │
        ┌──────────────────┴──────────────────┐
        ▼                                       ▼
┌───────────────┐                     ┌───────────────┐
│ Go Backend    │                     │ Svelte SPA    │
│ /data/uploads │                     │ (upload +     │
│ /data/meta    │                     │  download     │
│ /data/temp    │                     │  landing)     │
└───────────────┘                     └───────────────┘
```

**How it works:**

1. **Frontend** — Svelte SPA handles file selection, splits files into chunks, uploads them with retry/backoff, and shows the shareable link. The download landing page displays file info and triggers a full-page download.
2. **Backend** — stdlib `net/http` server. Stores raw files on disk, keeps metadata as JSON files, assembles chunks on finalize, streams downloads with `http.ServeContent`, and cleans up expired records every 15 minutes.
3. **Caddy** — serves the built frontend and reverse-proxies API/download requests to the Go backend. TLS is terminated by Cloudflare Tunnel in production.

## Deployment

The project ships as three services in Docker Compose:

| Service | Image | Notes |
|---------|-------|-------|
| `backend` | `ghcr.io/macedot/go-files-backend` | Go stdlib HTTP server |
| `frontend` | `ghcr.io/macedot/go-files-frontend` | One-shot builder that copies the Svelte build into a shared volume |
| `caddy` | `caddy:2-alpine` | Reverse proxy + static file server |

### Security

- **No authentication** — anyone with the link can download until expiry or download limit.
- **Filename sanitization** — strips path separators, control characters, and Windows reserved names.
- **Size limits** — enforced at the backend and via `MaxBytesReader`.
- **Non-root containers** — backend and frontend run as non-root in their build stages; Caddy image runs as its own unprivileged user.
- **TLS**: Caddy listens on plain HTTP internally. For production, run behind Cloudflare Tunnel or a TLS-terminating reverse proxy.

## CI/CD

GitHub Actions builds and pushes Docker images to GHCR on every published release. Images are tagged with the release version, major/minor aliases, and `latest`.

## License

This project is licensed under the [MIT License](LICENSE).
