FROM golang:1.27-alpine AS build

WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/flink ./cmd/server

FROM alpine:3

RUN addgroup -S flink && adduser -S -G flink flink \
    && mkdir -p /data && chown flink:flink /data

COPY --from=build /out/flink /usr/local/bin/flink

USER flink
WORKDIR /app

ENV ADDR=:8080 \
    DB_PATH=/data/flink.db

EXPOSE 8080
VOLUME ["/data"]

HEALTHCHECK --interval=30s --timeout=3s CMD wget -q -O /dev/null http://127.0.0.1:8080/healthz || exit 1

ENTRYPOINT ["flink"]
