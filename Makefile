.PHONY: dev web build test check gen sqlc image

SQLC := go run github.com/sqlc-dev/sqlc/cmd/sqlc@v1.31.1

# Backend on :8484 with local data in .dev/ (run `make web` alongside for the UI)
dev:
	DOCKARR_CONFIG_DIR=$(CURDIR)/.dev DOCKARR_URL=http://localhost:5173 go run ./cmd/dockarr

# Vite dev server on :5173, proxying /api to :8484
web:
	cd web && npm run dev

# Single binary with the UI embedded
build:
	cd web && npm ci && npm run build
	CGO_ENABLED=0 go build -trimpath -o bin/dockarr ./cmd/dockarr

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

image:
	docker build -t dockarr:local .
