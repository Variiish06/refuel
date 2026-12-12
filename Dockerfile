# syntax=docker/dockerfile:1
# ── web: Svelte → static files ──
FROM node:22-alpine AS web
WORKDIR /web
COPY web/package.json web/package-lock.json ./
RUN npm ci --no-audit --no-fund
COPY web/ ./
RUN npm run build

# ── server: Go binary with the web build embedded; unit tests gate the build ──
FROM golang:1.26-alpine AS server
ENV CGO_ENABLED=0 GOTOOLCHAIN=local
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY cmd cmd
COPY internal internal
COPY testdata testdata
COPY web/embed.go web/embed.go
COPY --from=web /web/dist web/dist
RUN go vet ./... && go test ./... && go build -trimpath -ldflags="-s -w" -o /refuel ./cmd/refuel

# ── runtime: binary + tesseract (eng); OCR runs per request, nothing idles ──
FROM alpine:3.24
RUN apk add --no-cache tesseract-ocr tesseract-ocr-data-eng tzdata ca-certificates \
 && addgroup -g 1000 refuel && adduser -D -u 1000 -G refuel refuel \
 && mkdir -p /data && chown refuel:refuel /data
ENV TZ=Asia/Kolkata REFUEL_DATA=/data REFUEL_LISTEN=127.0.0.1:8097 \
    GOMEMLIMIT=96MiB GOGC=50 OMP_THREAD_LIMIT=1
COPY --from=server /refuel /usr/local/bin/refuel
USER refuel
VOLUME /data
HEALTHCHECK --interval=30s --timeout=5s --start-period=10s --retries=3 CMD ["refuel", "healthcheck"]
CMD ["refuel"]
