# syntax=docker/dockerfile:1
# Base images are pinned by multi-arch index digest; bump them deliberately
# (see docs/development.md). The node and go stages run on the build machine
# and Go cross-compiles, so a multi-platform build needs no emulation.

# 1. Web UI
FROM --platform=$BUILDPLATFORM node:26-alpine@sha256:454d0b047f8c94058fee4e5c4c05c6ff84eb61989321c334cbb6f343f295a9eb AS web
WORKDIR /src/web
COPY web/package.json web/package-lock.json ./
RUN npm ci
COPY web/ ./
RUN npm run build

# 2. Go binary with the UI embedded
FROM --platform=$BUILDPLATFORM golang:1.27.5-alpine@sha256:373193bcdbf03ded14f4fce730caddd5fd877bebf719d7829c50a75589e45c8d AS server
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY cmd ./cmd
COPY internal ./internal
COPY web/embed.go ./web/
COPY --from=web /src/web/dist ./web/dist
ARG VERSION=dev
ARG COMMIT=
ARG COMMITTED=
ARG TARGETOS TARGETARCH
RUN CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH go build -trimpath \
    -ldflags "-s -w -X main.version=${VERSION} -X main.commit=${COMMIT} -X main.committed=${COMMITTED}" -o /dockarr ./cmd/dockarr

# 3. Docker CLI and compose plugin (static binaries) to apply the media stack,
#    for the target platform
FROM docker:29.10.1-cli@sha256:4e60c31615e83523afbb59773b25d055c0da9edcd5f80a4c6a6eebad49de1a25 AS docker

# 4. Minimal runtime. dockarr needs the Docker socket, which is root-equivalent
#    anyway, so the image runs as root rather than juggling the socket's GID.
FROM gcr.io/distroless/static-debian12@sha256:d75cdd72874d4790092fcb1b058493ecf6bb5bf2b2b897045b00ff01d91843f2
COPY --from=server /dockarr /dockarr
COPY --from=docker /usr/local/bin/docker /usr/local/bin/docker
COPY --from=docker /usr/local/libexec/docker/cli-plugins/docker-compose /usr/local/libexec/docker/cli-plugins/docker-compose
ENV DOCKARR_CONFIG_DIR=/config
VOLUME /config
EXPOSE 8484
ENTRYPOINT ["/dockarr"]
