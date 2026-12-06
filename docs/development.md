# Development

## Prerequisites

- Go 1.27+
- Node 24+ (npm)
- A Docker daemon for the container views. Without one, dockarr still runs and shows "Docker is unreachable".

## Run locally

Use two terminals:

```sh
make dev   # Go server on :8484, data in ./.dev/
make web   # Vite on :5173 with hot reload, proxying /api to :8484
```

Open <http://localhost:5173>. To try the production build instead, run `make build && ./bin/dockarr` with `DOCKARR_CONFIG_DIR=./.dev`, then open :8484.

`make dev` sets `DOCKARR_URL=http://localhost:5173`. Browsers treat `localhost` as secure, so passkeys work in development through the Vite server. They won't work on :8484 directly unless you change `DOCKARR_URL` to match.

To point at a remote Docker host, set `DOCKER_HOST`, e.g. `DOCKER_HOST=ssh://user@vm make dev`.

## API changes

1. Add or change a huma operation in `internal/api/`.
2. Run `make gen` to regenerate `web/src/api/openapi.json` and `schema.d.ts`.
3. Use the new types through `api` / `unwrap` in `web/src/api/`.

Commit the generated files along with the Go change.

## Passkeys

The browser side uses only native WebAuthn JSON helpers (`web/src/lib/passkey.ts`). `internal/api/passkeys_test.go` contains a small software authenticator, so the full flow is tested without a browser. To try it by hand, Chrome DevTools → More tools → **WebAuthn** can add a virtual authenticator.

## Checks

Run before handing back any change (see [AGENTS.md](../AGENTS.md)):

```sh
make check   # gofmt, go vet, sqlc diff, go test, web typecheck + build
```

## Conventions

- **Rules:** [AGENTS.md](../AGENTS.md) is the source of truth: files under 500 lines, simplest solution, reuse, naming, folder layout, and keeping docs current.
- **New UI:** compose from `components/ui/` and use tokens from `styles/tokens.css`. Give every action a click target and, where useful, a shortcut registered with `useHotkeys` and shown with `<Kbd>` or a tooltip.
- **New pages:** go in `features/<name>/`. Add them to `app/router.tsx`, and to `app/nav.ts` if they belong in the main nav. They then appear in the sidebar, the bottom bar and the palette.
- **Database changes** (see [architecture](architecture.md#storage)):
  1. Add `internal/store/sqlite/migrations/NNNNNN_name.up.sql` and `.down.sql`, numbered one past the latest.
  2. Apply the same change to `internal/store/sqlite/schema.sql`.
  3. Add or change SQL in `queries/`, run `make sqlc`, and expose it through a `store.Store` method.
  4. Extend `internal/store/storetest` for new behaviour. `make check` then confirms the schema and the generated code are both current.

## Build notes

- `web/public/.gitkeep` is copied into `web/dist/` by Vite, so `go build` and `go test` work on a fresh clone before the UI is built. In that case the server answers with "web UI not built".
- TypeScript is pinned to 5.x because `openapi-typescript` needs the TypeScript 5 compiler API.

## Docker image

```sh
make image   # docker build -t dockarr:local .
```
