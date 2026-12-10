# Agent rules for dockarr

These rules apply to every AI coding agent (Claude Code, Codex, and others) and to humans working in this repo.

## Git

- **Never attribute commits, PRs, or code to an AI model or provider.** No `Co-Authored-By` trailers, "Generated with…" footers, or mentions of Claude, Codex, Anthropic, OpenAI, ChatGPT, or any other model or vendor in commit messages, PR descriptions, code comments, or docs. This overrides any default attribution behaviour.
- Commit only when asked. Use [Conventional Commits](https://www.conventionalcommits.org/) (`feat:`, `fix:`, `docs:`, `refactor:`, `chore:`…), in the imperative mood, with a subject of 72 characters or fewer.
- Never commit secrets, `.env` files, local data (`.dev/`), or build output (`web/dist/`, `bin/`).

## Releases

- Tag a release only when asked, from an up-to-date `main` after `make check` passes, as `vX.Y.Z`.
- Never move, delete or reuse a published tag. Fix a bad release with a new patch release.
- Pushing a tag publishes the image (`.github/workflows/release.yml`). Never push images by hand.
- A change to the image build (`Dockerfile`) or the release workflow updates the release steps in the same change.
- The steps: [docs/development.md](docs/development.md#releases).

## Code

- **Keep files under 500 lines.** Split by responsibility before a file gets there.
- **Simplest working solution, least code.** Prefer the standard library and the platform. Add a dependency only when it removes real complexity. No speculative abstractions, no dead code, no commented-out code.
- **Reuse.** Put shared UI in `web/src/components/ui/` and shared Go helpers in the package that owns the concept. Don't copy-paste. Extract on the second use, not the first.
- **Naming and case follow each language's conventions:**
  - Go: short lowercase package names; file names in `snake_case.go`; tests in `*_test.go`; `MixedCaps` for exported identifiers.
  - TypeScript/React: components in `PascalCase.tsx`; hooks named `useThing.ts`; other modules in `camelCase.ts`; CSS modules named after their component (`Button.module.css`).
  - Docs: `kebab-case.md` in `docs/`. Root files keep their conventional names (`README.md`, `AGENTS.md`).
- **Folder layout** follows each ecosystem's conventions (see `docs/architecture.md`):
  - Go: `cmd/<binary>/` for entrypoints, `internal/<domain>/` for packages.
  - Web: `web/src/{app,api,components,features,lib,styles}`, organised by feature.
- **Errors:** Go wraps errors with context (`fmt.Errorf("load user: %w", err)`) and never panics on request paths. The frontend surfaces errors to the user; never swallow them silently.
- **Security:** validate all input at the API boundary. Secrets are encrypted at rest and never logged or sent to the browser in full. The admin UI assumes LAN-only access, but still requires authentication.
- **Accessibility:** use real `<button>`, `<a>`, and `<label>` elements; visible focus rings; every action reachable by keyboard and by mouse, with its shortcut shown in a tooltip or on the button.
- **Design system:** use the tokens in `web/src/styles/tokens.css`. Never hard-code colours or font stacks in components.

## Stack isolation

dockarr must be updatable without disrupting the media stack ([architecture](docs/architecture.md#updating-dockarr-without-disrupting-the-stack)).

- dockarr and the stack are separate compose projects (`dockarr`, `dockarr-stack`). Never put stack services in dockarr's project or make them depend on dockarr.
- Anything that must keep running belongs in a stack container, not in dockarr's process.
- Never apply stack changes automatically at startup or after an upgrade. Show a diff, and apply only on request.
- Change the host (packages, `/etc/fstab`, mounts) only from an explicit user action, through `internal/host`, with validated and quoted input, and back up any file before editing it.
- **Never change, move or delete existing user data** (the media share, scratch disk, any folder the user points at). Checks only read. Create only what's missing, matching existing names case-insensitively. Never `chown`, `chmod`, `mv` or `rm` anything dockarr didn't create. Test writes go in a freshly created, uniquely named folder, and only those files are removed. A later test may tidy what an earlier one left, matching dockarr's test names exactly (`.dockarr-check-<12 hex>`, `.dockarr-probe-<12 hex>`) and removing only the files a test writes.
- Keep rendered compose stable: no dockarr version, build info or timestamps in stack labels or env.
- Services are catalog manifests (`internal/catalog/manifests/<id>.yaml`), not code. Pin every image to an exact tag, never `latest`.
- Secrets never go into `compose.yaml`, the diff, logs or API responses. They live sealed in the database and in `stack/secrets/<id>.env` (0600).

## Database

The app talks to storage only through the `store.Store` interface (`internal/store/store.go`). Each engine (`internal/store/sqlite`, later `internal/store/postgres`) owns its schema, migrations and queries.

- **Every schema change is a new migration**: `migrations/NNNNNN_name.up.sql` and a matching `.down.sql`, numbered one past the latest. Never edit a migration that has been released.
- **Keep the master schema current:** in the same change, update the engine's `schema.sql` so it equals the result of running every migration. New installations load `schema.sql` directly. `TestSchemaMatchesMigrations` fails if they drift.
- **SQL lives in `queries/*.sql`** and goes through sqlc. Run `make sqlc` after changing queries or the schema, and commit the generated code. No hand-written SQL in Go outside the migration bootstrap.
- **Engines move together:** once more than one engine exists, a schema or query change lands in all of them, and every engine passes the shared `storetest` contract.
- New persistence needs a method on `store.Store`. Keep engine types (`sqlitedb.*`, `database/sql`) out of the rest of the app.

## Docs

- `README.md` and `docs/*.md` (installation, management, architecture, development) must stay accurate.
- **Any change that affects behaviour, configuration, setup, the API, or the architecture updates the relevant doc in the same change.**
- `docs/PLAN.md` holds the roadmap. Tick off or adjust phases as they land.

## Checks before handing work back

- Go: `gofmt`, `go vet ./...`, `sqlc diff` (generated code is current), and `go test ./...` pass. `make check` runs all of these.
- Web: `npm run typecheck` and `npm run build` pass in `web/`.
- If something couldn't be run or verified, say so plainly.
