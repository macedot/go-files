# go-share

A self-hosted, single-file sharing service.

- Upload from the web (drag-and-drop, chunked progress bar).
- Upload from the command line with `curl`.
- Share a time-limited link.
- Files are stored **as-is** — no zip, no encryption.
- Built with **Go stdlib**, **Svelte**, and **Caddy**, deployed via **Docker Compose**.
- Works behind a **Cloudflare Tunnel** using chunked uploads to stay under Cloudflare's request-body limits.

## Quick start

```bash
cp .env.example .env
# Edit BASE_URL in .env, then:
docker compose up -d
```

Visit `http://localhost:8080` (or your `BASE_URL`).

## Upload with curl

### Small files (≤ 10 MiB by default)

```bash
curl -F "file=@report.pdf" https://share.example.com/api/upload/simple
```

### Large files (works behind Cloudflare Tunnel)

```bash
BASE_URL=https://share.example.com ./scripts/upload.sh bigfile.iso
```

The script splits the file into chunks, uploads them, and prints the shareable link.

## Cloudflare Tunnel

1. Create a tunnel in the Cloudflare Zero Trust dashboard.
2. Add a public hostname pointing to `http://caddy:80`.
3. Copy the tunnel token into `.env` as `TUNNEL_TOKEN`.
4. Run:

```bash
docker compose --profile tunnel up -d
```

## Configuration

See `.env.example` for available options:

| Variable | Default | Description |
|----------|---------|-------------|
| `BASE_URL` | `http://localhost:8080` | Public URL used in generated links |
| `HTTP_PORT` | `8080` | Local port for Caddy |
| `MAX_FILE_SIZE` | `1073741824` (1 GiB) | Maximum size of a single upload |
| `CHUNK_SIZE` | `10485760` (10 MiB) | Chunk size for large uploads |
| `DEFAULT_TTL` | `24h` | Link lifetime |
| `DEFAULT_MAX_DOWNLOADS` | `0` | `0` = unlimited downloads |

## Development

Use the dev compose file to expose the backend directly and store data locally:

```bash
docker compose -f docker-compose.dev.yml up -d --build
```

The frontend is served by Caddy at `http://localhost:8080`; the backend is also exposed at `http://localhost:8081` for direct testing.

## Project structure

```
.
├── backend/        # Go stdlib HTTP server
├── frontend/       # Svelte + Vite SPA
├── caddy/          # Caddy reverse-proxy config
├── scripts/        # curl upload helper
├── docker-compose.yml
├── docker-compose.dev.yml
├── Dockerfile.backend
├── Dockerfile.frontend
└── .env.example
```

## License

MIT
