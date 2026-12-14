# syntax=docker/dockerfile:1
FROM golang:1.27.5-alpine AS builder

WORKDIR /src
RUN apk add --no-cache ca-certificates tzdata

COPY go.mod go.sum ./
RUN go mod download

COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/server ./cmd/server && \
    CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/migrate ./cmd/migrate

FROM alpine:3.25 AS runtime

RUN apk upgrade --no-cache && \
    apk add --no-cache ca-certificates tzdata wget && \
    addgroup -S -g 10001 appgroup && \
    adduser -S -D -u 10001 -G appgroup appuser

WORKDIR /app
COPY --from=builder /out/server /app/server
COPY --from=builder /out/migrate /app/migrate

USER appuser:appgroup
EXPOSE 8086

HEALTHCHECK --interval=30s --timeout=5s --start-period=10s --retries=3 \
  CMD wget -qO- "http://127.0.0.1:${BACKEND_PORT:-8086}/healthz" >/dev/null || exit 1

ENTRYPOINT ["/app/server"]
