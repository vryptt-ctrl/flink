# FLink

**A self-hosted web file manager for S3-compatible storage, built for Cloudflare R2.**

FLink gives you a clean browser UI for any S3-compatible bucket: upload and download files, organize folders, share links, and manage users and trash, all from a single Go binary.

![Go](https://img.shields.io/badge/Go-1.27+-00ADD8?logo=go&logoColor=white)
![React](https://img.shields.io/badge/React-19-61DAFB?logo=react&logoColor=black)
![Vite](https://img.shields.io/badge/Vite-8-646CFF?logo=vite&logoColor=white)
![Cloudflare R2](https://img.shields.io/badge/Cloudflare-R2-F38020?logo=cloudflare&logoColor=white)
![Docker](https://img.shields.io/badge/Docker-ready-2496ED?logo=docker&logoColor=white)
[![CI](https://github.com/vryptt-ctrl/flink/actions/workflows/ci.yml/badge.svg)](https://github.com/vryptt-ctrl/flink/actions/workflows/ci.yml)

## Highlights

- **Works with any S3-compatible storage** - Cloudflare R2, MinIO, AWS S3, Backblaze B2, Wasabi, …
- **Single binary** - the React frontend is embedded; metadata lives in SQLite
- **Fast transfers** - streaming uploads with progress, automatic multipart for large files, presigned downloads that bypass the server
- **Complete file management** - search, rename, copy, move folders recursively, drag and drop, ZIP download
- **Safe by default** - everything deleted goes to trash first, with restore and permanent purge
- **Rich previews** - images, video, audio, PDF, and text inline
- **Sharing** - public links with expiry and revocation
- **Multi-user** - shared file access, admin user management, audit log
- **Installable** - PWA manifest and offline app shell, light and dark theme

## Tech stack

| Layer | Technology |
|---|---|
| Backend | Go, `net/http`, SQLite (`modernc.org/sqlite`), AWS SDK for Go v2 |
| Frontend | React 19, TypeScript, Vite, Tailwind CSS 4, Radix primitives, TanStack Query |
| Auth | Argon2id password hashing, database-backed sessions, CSRF header tokens |
| Storage | S3-compatible API (presigned URLs, multipart upload) |

## Quick start

Requirements: **Go 1.27+**, **Node 24+**, and **pnpm** (`corepack enable pnpm`).

```sh
git clone https://github.com/vryptt-ctrl/flink.git
cd flink

cp .env.example .env    # fill in the R2_* values
make run
```

Open <http://localhost:8080>. On a fresh database you are redirected to `/setup` to create the first admin account.

> The app also starts without storage credentials - the file browser just stays disabled until `R2_*` is configured.

## Configuration

All configuration is done through environment variables (or a `.env` file).

| Variable | Default | Description |
|---|---|---|
| `ADDR` | `:8080` | HTTP listen address |
| `DB_PATH` | `./data/flink.db` | SQLite database file |
| `COOKIE_SECURE` | `false` | Set to `true` when serving over HTTPS |
| `MAX_UPLOAD_MB` | `0` | Upload size cap in MB (`0` = unlimited) |
| `AUDIT_RETENTION_DAYS` | `90` | How long audit entries are kept |
| `R2_ACCOUNT_ID` | — | Cloudflare account ID (endpoint derived automatically) |
| `R2_ENDPOINT` | — | Explicit S3 endpoint, e.g. `http://localhost:9000` for MinIO |
| `R2_ACCESS_KEY_ID` | — | S3 access key |
| `R2_SECRET_ACCESS_KEY` | — | S3 secret key |
| `R2_BUCKET` | — | Bucket name |
| `ROOT_PREFIX` | — | Optional prefix that confines FLink inside the bucket |

## Local S3 for development

```sh
docker compose up -d minio   # MinIO on :9000, console on :9001
```

Create a bucket, then use:

```env
R2_ENDPOINT=http://localhost:9000
R2_ACCESS_KEY_ID=minioadmin
R2_SECRET_ACCESS_KEY=minioadmin
R2_BUCKET=flink
```

## Development

```sh
make run        # backend on :8080
make web-dev    # Vite dev server with /api proxy
make test       # Go tests
make web-build  # build the React app into internal/webapp/dist
```

Frontend checks:

```sh
cd web
corepack pnpm test
corepack pnpm build
```

Because the frontend is embedded into the Go binary, commit the rebuilt `internal/webapp/dist` whenever the UI changes.

## Production

```sh
make web-build
go build -o bin/flink ./cmd/server

# or containerized
docker build -t flink .
docker run -p 8080:8080 -v flink-data:/data --env-file .env flink
```

Deployment checklist:

- Serve behind HTTPS and set `COOKIE_SECURE=true`
- Keep the SQLite file (`DB_PATH`) backed up - users, sessions, shares, and trash metadata live there
- Use `ROOT_PREFIX` if the bucket holds other data
- Scope the R2 API token to the bucket FLink uses

## Project structure

```
cmd/server/          entrypoint and wiring
internal/auth/       password hashing, sessions, users, rate limiting
internal/config/     environment configuration
internal/db/         SQLite connection and migrations
internal/handler/    JSON API, SPA serving, security middleware
internal/storage/    S3-compatible storage layer
internal/webapp/     embedded frontend build
web/                 React application (Vite)
```

## Contributing

See [CONTRIBUTING.md](CONTRIBUTING.md). Security issues: please follow [SECURITY.md](SECURITY.md) instead of opening a public issue.

## Changelog

See [CHANGELOG.md](CHANGELOG.md).
