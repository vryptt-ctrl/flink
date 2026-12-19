BIN := bin/flink
WEB := web

.PHONY: run build test vet fmt tidy dev-s3 web-dev web-build

run:
	go run ./cmd/server

build:
	go build -o $(BIN) ./cmd/server

test:
	go test ./...

vet:
	go vet ./...

fmt:
	gofmt -w .

tidy:
	go mod tidy

dev-s3:
	docker compose up -d minio

web-dev:
	cd $(WEB) && corepack pnpm dev

web-build:
	cd $(WEB) && corepack pnpm build
