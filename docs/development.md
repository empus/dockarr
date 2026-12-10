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

Run both, each in its own terminal: `make web` serves only the UI. While `make dev` isn't running (or is still compiling after a restart), Vite logs `http proxy error … ECONNREFUSED` and the browser gets *Bad Gateway*.

Open <http://localhost:5173>. To try the production build instead, run `make build && ./bin/dockarr` with `DOCKARR_CONFIG_DIR=./.dev`, then open :8484.

`make dev` sets `DOCKARR_URL=http://localhost:5173`. Browsers treat `localhost` as secure, so passkeys work in development through the Vite server. They won't work on :8484 directly unless you change `DOCKARR_URL` to match.

To point at a remote Docker host, set `DOCKER_HOST`, e.g. `DOCKER_HOST=ssh://user@vm make dev`.

The Stack page runs `docker compose` from your `PATH` against `./.dev/stack`. **Applying in development really deploys containers** on whichever daemon you point at, with app data under `./.dev/appdata`. Without the compose plugin the page still works but applying is disabled.

**Docker Desktop on macOS** may keep its socket at `~/.docker/run/docker.sock` and its CLI in `~/.docker/bin`. dockarr uses them automatically (`host.UseDockerDesktop`) when `DOCKER_HOST` is unset and `/var/run/docker.sock` doesn't exist. Before applying on a Mac:

- Set the data and scratch paths (**Settings → Media share** and **Settings → Scratch disk**) to folders under your home directory (e.g. `.dev/data`), since Docker Desktop only shares `/Users` and a few others by default.
- Expect a warning that app data couldn't be chowned to PUID:PGID; Docker Desktop maps file ownership itself, so it's harmless there.
- gluetun needs a real WireGuard key, so apply other apps one at a time (e.g. Sonarr) to try things out.
- Settings treats the Mac itself as the host (`host.Local`): it checks ports with `lsof`, and **Mount** mounts the NAS into `/Volumes` and points the data share there. Nothing touches `/etc/fstab`. Only the free-space check for Docker's images looks inside Docker Desktop's VM. See [installation](installation.md#install-on-a-mac).

### IRC Bots

`make irc-dev` starts a local [ergo](https://ergo.chat) IRC server on 127.0.0.1:6667 (no TLS). Add a bot on the IRC Bots page with **Other network**, server `127.0.0.1`, port 6667, TLS off. Connect with any IRC client and register with `/msg NickServ REGISTER <password>`, so the bot can recognise your account. `make irc-test` runs the IRC client's live test against it, and `docker rm -f dockarr-ergo` stops it. The page needs Seerr running before it offers setup. **Through the VPN** works in `make dev` too: off the stack's network, dockarr reaches Gluetun's proxy with `nc` inside the gluetun container, through `docker exec`.

## Settings steps

The steps and their order are listed in `New` in `internal/setup/setup.go`. Each step's check function and named actions live in `internal/setup/<step>_step.go` (Indexers shares `apps_step.go`); `Service.Prepare` runs an action and then the step's checks as one task. Host access goes through `internal/host`: a `host.Machine` for the host's own shell (`DockerHost` on Linux, `Local` on a Mac, picked in `cmd/dockarr`), `host.As` (an unprivileged container as PUID:PGID with bind mounts) and `host.Exec`. Mac-specific parsing lives in `internal/setup/macos.go`. Tests use a fake `host.Docker` that scripts the answers to each kind of call, and a fake Mac machine, so no Docker is needed (`internal/setup/setup_test.go`). The UI text and controls per step are in `web/src/features/setup/steps.ts`. A new step also goes under a heading in `web/src/features/setup/sections.ts`, or it lands under *Other*.

App wiring lives in `internal/wiring`: the API client (`conn.go`), a file per app (`servarr.go` for Sonarr, Radarr and Prowlarr, `bazarr.go`, `sabnzbd.go`, `seerr.go`…), how dockarr reaches an app (`endpoint.go`), and what the last pass sent (`fingerprint.go`). Its test runs every reconciler twice against small in-memory fakes of their APIs, then checks the result and that the second pass changed nothing (`wiring_test.go`). Field and endpoint names come from the pinned app versions; when a pin moves, check them against the app's schema: `/api/v3/<thing>/schema` on Sonarr and Radarr, `/api/v1/<thing>/schema` on Prowlarr.

## API changes

1. Add or change a huma operation in `internal/api/`, registered with `register(s, <role>, …)`: the least role that may call it (`public`, `viewer`, `operator` or `admin`). A test fails if an operation has none. In the UI, hide or disable its button and shortcut for roles below it with `useRole()`.
2. Run `make gen` to regenerate `web/src/api/openapi.json` and `schema.d.ts`.
3. Use the new types through `api` / `unwrap` in `web/src/api/`.

Commit the generated files along with the Go change.

## Adding a service to the catalog

Services are data, not code. To add one:

1. Create `internal/catalog/manifests/<id>.yaml`. The file name must match `id`. Copy a similar manifest as a starting point; the fields are documented on `Manifest` in `internal/catalog/catalog.go`.
2. **Pin the tag** to an exact version, never `latest`. Updates then happen only when the manifest changes, and they show up as a pending change.
3. Give host ports that don't clash with other services (a test checks). Use `network: gluetun` for apps that must go through the VPN; their ports are then published on gluetun.
4. Put secrets in `type: secret` settings and reference them with `{{ secret "key" }}`, or another service's with `{{ secretOf "sonarr" "api_key" }}`. They are written to `secrets/<id>.env`, not `compose.yaml`. List shared settings an app can't start without, such as `app_password`, in `needs_global`.
5. Run `go test ./internal/catalog ./internal/stack`. `go test ./internal/stack -run TestRealCatalogRenders -v` prints the full rendered compose file.

## Passkeys

The browser side uses only native WebAuthn JSON helpers (`web/src/lib/passkey.ts`). `internal/api/passkeys_test.go` contains a small software authenticator, so the full flow is tested without a browser. To try it by hand, Chrome DevTools → More tools → **WebAuthn** can add a virtual authenticator.

## Checks

Run before handing back any change (see [AGENTS.md](../AGENTS.md)):

```sh
make check   # gofmt, go vet, sqlc diff, go test, web typecheck + build
make vuln    # govulncheck: known vulnerabilities the code reaches (needs the internet)
```

### CI and dependencies

- **CI** (`.github/workflows/ci.yml`) runs `make check`, `make vuln`, `shellcheck` and a single-platform image build on every push to `main` and every pull request, and weekly so a new Go vulnerability shows up without a push.
- **Dependabot** (`.github/dependabot.yml`) opens weekly PRs for Go modules, npm packages, the GitHub Actions and the Dockerfile's base images, with minor and patch updates grouped. Merge one once CI passes. Actions and base images stay pinned to a commit or digest; Dependabot updates the pin and its version comment.
- **On GitHub:** Dependabot alerts and security updates, secret scanning with push protection, CodeQL (default setup, for Go, TypeScript and the workflows) and private vulnerability reporting ([SECURITY.md](../SECURITY.md)) are on. A ruleset stops force-pushes to `main` and deleting it, and moving or deleting a `v*` tag.

## Screenshots

```sh
make screenshots              # every PNG in docs/images/
cd web && node screenshots/screenshots.ts downloads settings-phone   # just these
```

`make screenshots` builds the UI, installs Playwright's Chromium (once, into Playwright's own cache) and runs `web/screenshots/screenshots.ts`. No backend runs: Playwright serves `web/dist/` and answers every `/api/**` request from the fixtures in `web/screenshots/fixtures/`, including the live streams (sent as one batch of server-sent events). The clock is frozen at a fixed moment, the theme is set through the same browser storage the Account page uses, and service workers are off.

- **Shots** are listed at the top of `screenshots.ts`: the page, the viewport (desktop 1440×900, phone 390×844 at 2×), light or dark, any clicks before the capture, and `full` for the whole page (Settings and Account), taken in a window as tall as the page so the sidebar reaches the bottom.
- **Fixtures** are typed against `web/src/api/schema.d.ts`, so `npm run typecheck` (which covers `web/screenshots/`) fails when the API changes shape. After `make gen`, fix what it reports. `fixtures/index.ts` maps each GET path to its fixture; a GET with no fixture gets a 404 and is listed when the run ends; other methods get `{}`.
- **The stack** (`fixtures/stack.ts`) is a real `/api/stack` response, from a throwaway dockarr with demo settings. When the catalog changes, regenerate it the same way: run dockarr against an empty config folder, set the demo values, and paste the response in.
- **Demo data is fictional:** the users are alex, sam, jordan, riley and casey; names are on `example.com`; addresses are in `192.0.2.0/24` and `198.51.100.0/24`. Films are the Blender open movies and public-domain titles, TV shows are made up, and there are no posters. Keep it that way: no real people, domains, addresses or keys.
- **Mobile check:** `node screenshots/audit.ts [folder]` (in `web/`, after a build) opens every page and dialog at 390 and 360 pixels wide, reports sideways scrolling, elements wider than the screen, tap targets under 40 pixels and content under the bottom bar, and saves a full-page capture of each.

## Conventions

- **Rules:** [AGENTS.md](../AGENTS.md) is the source of truth: files under 500 lines, simplest solution, reuse, naming, folder layout, and keeping docs current.
- **New UI:** compose from `components/ui/` and use the colour tokens from the themes and the rest from `styles/tokens.css`. Check new screens in light and dark mode (`L`). Give every action a click target and, where useful, a shortcut registered with `useHotkeys` and shown with `<Kbd>` or a tooltip.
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
make image   # docker build, tagged dockarr:local, with the version from git describe
docker buildx build --platform linux/amd64,linux/arm64 .   # both release platforms, no push
```

The `Dockerfile` cross-builds: the Node and Go stages run on the build machine (`--platform=$BUILDPLATFORM`) and Go compiles for `TARGETOS`/`TARGETARCH`, so building arm64 on an amd64 runner needs no emulation. Only the Docker CLI stage and the final distroless stage are the target platform.

Base images are pinned by the digest of their multi-arch index, so one pin covers both platforms. To bump one, change the tag, then pin the index digest that `docker buildx imagetools inspect <image>:<tag>` prints at the top (`MediaType: …image.index…`), not a single platform's manifest digest.

## Testing the installer

`install.sh` must pass `shellcheck` (`make lint-install`, also in CI) and run on macOS's bash 3.2. Never run it on a machine you care about: on a Mac it adds a login item. A privileged `debian:13` container running systemd, with volumes for `/var/lib/docker` and `/var/lib/containerd`, works as a throwaway Linux host. These variables point it at test copies:

| Variable | Default | |
|---|---|---|
| `DOCKARR_REPO` | `https://github.com/empus/dockarr.git` | Git remote to clone, e.g. a local bare clone with test tags |
| `DOCKARR_IMAGE_REPO` | `ghcr.io/empus/dockarr` | Image repository, e.g. `localhost:5000/dockarr` with a `registry:2` |
| `DOCKARR_REF`, `DOCKARR_SRC`, `DOCKARR_HOME` | | Same as `--ref`, `--dir` and `--data` |

Run it under `script` to see the terminal output, and without a terminal (or with `NO_COLOR=1`) for the plain output.

## Releases

A release is a `vX.Y.Z` tag on `main`. Pushing it runs `.github/workflows/release.yml`, which builds `ghcr.io/empus/dockarr:vX.Y.Z` for linux/amd64 and linux/arm64 with `VERSION=vX.Y.Z`, `COMMIT` (the tag's commit) and `COMMITTED` (that commit's date, from git), pushes it, and pushes a build provenance attestation next to it. There is no `latest` tag: `install.sh` installs the newest `vX.Y.Z` tag and pins it in `deploy/.env`.

1. Check that `main` is up to date and `make check` and `make vuln` pass:
   ```sh
   git switch main && git pull --ff-only && make check && make vuln
   ```
2. Tag and push the tag:
   ```sh
   git tag -a vX.Y.Z -m vX.Y.Z
   git push origin vX.Y.Z
   ```
3. Watch the **Release** workflow (`gh run watch`, or the Actions tab) until it's green.
4. Publish the GitHub release, with notes on what's new, what's fixed and how to upgrade. The workflow only publishes the image, and the repository's **Releases** page lists only releases made here, so without this step it keeps showing the previous one as the latest:
   ```sh
   gh release create vX.Y.Z --title vX.Y.Z --notes-file notes.md --verify-tag --latest
   ```
5. After the first release only: on GitHub, open the `dockarr` package (the repository's **Packages**), then **Package settings → Change visibility → Public**. Until then, pulls fail and the installer falls back to building from source.
6. Check the image, then upgrade a test machine:
   ```sh
   docker pull ghcr.io/empus/dockarr:vX.Y.Z
   gh attestation verify oci://ghcr.io/empus/dockarr:vX.Y.Z --repo empus/dockarr
   curl -fsSL https://raw.githubusercontent.com/empus/dockarr/main/install.sh | bash
   ```
   The summary should show the old and new versions.

Never move, delete or reuse a published tag: fix a bad release with a new patch release. `make build`, `make dev` and source builds embed `git describe` as the version, with the commit and its date; the IRC bots' `version` command shows them. CI is described [above](#ci-and-dependencies).
