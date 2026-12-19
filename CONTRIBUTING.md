# Contributing

Thanks for your interest in FLink.

## Development setup

Requirements:

- Go 1.27+
- Node 24+ and pnpm (`corepack enable pnpm`)
- Optional: Docker for MinIO (`docker compose up -d minio`)

```sh
cp .env.example .env
make run        # backend on :8080
make web-dev    # frontend dev server with proxy
```

## Workflow

1. Fork the repository and create a topic branch.
2. Keep changes focused; one concern per pull request.
3. Add or update tests for behavior changes.
4. Make sure everything passes before opening a PR:

```sh
gofmt -l .
go vet ./...
go test ./...
cd web && corepack pnpm test && corepack pnpm build
```

Note: `internal/webapp/dist` is committed because the Go binary embeds it. If you change the frontend, run `make web-build` and commit the result.

## Style

- Code, identifiers, and UI strings are in English.
- Go: standard formatting (`gofmt`), no dead code.
- TypeScript: strict mode, no `any` unless unavoidable.
- Keep the project comment-free: code should be self-explanatory.

## Commit messages

Use short imperative subjects, e.g.:

```
files: support recursive folder move
auth: expire sessions on password reset
```

## Reporting bugs

Open an issue with reproduction steps, expected vs. actual behavior, and the environment (OS, Go/Node versions, storage provider). For security issues, see [SECURITY.md](SECURITY.md).
