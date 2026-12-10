.PHONY: compile dev web build test check vuln gen sqlc image lint-install screenshots irc-dev irc-test

# Plain `make` only compiles the Go code: CodeQL's Go scan runs it to build
# the project, so it must finish (not start dockarr, as `make dev` does).
compile:
	go build ./...

SQLC := go run github.com/sqlc-dev/sqlc/cmd/sqlc@v1.31.1
VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
COMMIT ?= $(shell git rev-parse HEAD 2>/dev/null)
COMMITTED ?= $(shell git log -1 --format=%cI 2>/dev/null)
# The version, commit and its date, for the IRC bots' version command and the logs
LDVARS = -X main.version=$(VERSION) -X main.commit=$(COMMIT) -X main.committed=$(COMMITTED)

# Backend on :8484 with local data in .dev/ (run `make web` alongside for the UI)
dev:
	DOCKARR_CONFIG_DIR=$(CURDIR)/.dev DOCKARR_URL=http://localhost:5173 go run -ldflags "$(LDVARS)" ./cmd/dockarr

# Vite dev server on :5173, proxying /api to :8484
web:
	cd web && npm run dev

# A local IRC server (ergo) for trying the IRC bots, at 127.0.0.1 port 6667
# without TLS. Accounts register with /msg NickServ REGISTER <password>.
# Stop it with `docker rm -f dockarr-ergo`.
ERGO := ghcr.io/ergochat/ergo:v2.19.0
irc-dev:
	docker run --rm -d --name dockarr-ergo -p 127.0.0.1:6667:6667 $(ERGO)

# The IRC client against that server
irc-test:
	DOCKARR_IRC_TEST=127.0.0.1:6667 go test -count=1 -run TestLiveServer ./internal/irc

# Single binary with the UI embedded
build:
	cd web && npm ci && npm run build
	CGO_ENABLED=0 go build -trimpath -ldflags "-s -w $(LDVARS)" -o bin/dockarr ./cmd/dockarr

test:
	go test ./...

# Everything AGENTS.md requires before handing work back
check:
	test -z "$$(gofmt -l .)"
	go vet ./...
	$(SQLC) diff
	go test ./...
	cd web && npm run typecheck && npm run build

# Regenerate web/src/api types from the Go API
gen:
	cd web && npm run gen:api

# Regenerate Go query code from internal/store/*/queries and schema.sql
sqlc:
	$(SQLC) generate

# PNGs of the UI with fictional demo data into docs/images (no backend needed)
screenshots:
	cd web && npm ci && npm run build && npx playwright install chromium && node screenshots/screenshots.ts

image:
	docker build --build-arg VERSION=$(VERSION) -t dockarr:local .

# Known vulnerabilities the code actually reaches, in Go and its modules
vuln:
	go run golang.org/x/vuln/cmd/govulncheck@v1.10.0 ./...

# The installer must stay portable and safe
lint-install:
	shellcheck install.sh
