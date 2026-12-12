FROM golang:1.26.12-alpine AS builder
RUN apk add --no-cache build-base
WORKDIR /build
COPY go.mod go.sum ./
RUN go mod download
COPY . .
# Build identity shown in the admin DevOps console (internal/api/admin_console.go).
ARG GIT_SHA=""
ARG BUILD_TIME=""
ARG RELEASE_VERSION=""
RUN CGO_ENABLED=1 GOOS=linux go build -trimpath \
      -ldflags="-s -w -X github.com/Teamthy/i-confess/internal/api.buildCommit=${GIT_SHA} -X github.com/Teamthy/i-confess/internal/api.buildTime=${BUILD_TIME} -X github.com/Teamthy/i-confess/internal/api.buildVersion=${RELEASE_VERSION}" \
      -o /out/iconfess-server ./cmd/server \
 && CGO_ENABLED=1 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/iconfess-bible-import ./cmd/bible-import

FROM alpine:3.20
# ffmpeg/ffprobe: the media upload pipeline probes uploads and makes
# loudness-normalised playback copies (internal/mediaupload). Without them the
# server still accepts uploads and records those steps as skipped.
RUN apk add --no-cache ca-certificates tzdata ffmpeg \
 && addgroup -g 10001 -S iconfess \
 && adduser -u 10001 -S -D -H -G iconfess iconfess \
 && mkdir -p /app/data/media /tmp/iconfess \
 && chown -R 10001:10001 /app /tmp/iconfess
WORKDIR /app
COPY --from=builder --chown=10001:10001 /out/iconfess-server ./iconfess-server
# Loads the public-domain Bible text into an environment (deploy operation
# "load-bible"); not run by the server itself.
COPY --from=builder --chown=10001:10001 /out/iconfess-bible-import ./iconfess-bible-import
USER 10001:10001
EXPOSE 8080
HEALTHCHECK --interval=30s --timeout=3s --start-period=5s --retries=3 \
  CMD wget --no-verbose --tries=1 --spider http://localhost:8080/health/live || exit 1
ENTRYPOINT ["./iconfess-server"]
