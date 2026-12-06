# syntax=docker/dockerfile:1

# 1. Web UI
FROM node:26-alpine AS web
WORKDIR /src/web
COPY web/package.json web/package-lock.json ./
RUN npm ci
COPY web/ ./
RUN npm run build

# 2. Go binary with the UI embedded
FROM golang:1.27-alpine AS server
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY cmd ./cmd
COPY internal ./internal
COPY web/embed.go ./web/
COPY --from=web /src/web/dist ./web/dist
ARG VERSION=dev
RUN CGO_ENABLED=0 go build -trimpath -ldflags "-s -w -X main.version=${VERSION}" -o /dockarr ./cmd/dockarr

# 3. Docker CLI and compose plugin (static binaries) to apply the media stack
FROM docker:29.10.1-cli AS docker

# 4. Minimal runtime. dockarr needs the Docker socket, which is root-equivalent
#    anyway, so the image runs as root rather than juggling the socket's GID.
FROM gcr.io/distroless/static-debian12
COPY --from=server /dockarr /dockarr
COPY --from=docker /usr/local/bin/docker /usr/local/bin/docker
COPY --from=docker /usr/local/libexec/docker/cli-plugins/docker-compose /usr/local/libexec/docker/cli-plugins/docker-compose
ENV DOCKARR_CONFIG_DIR=/config
VOLUME /config
EXPOSE 8484
ENTRYPOINT ["/dockarr"]
