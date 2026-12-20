# Cairn

Cairn lists and operates Prism Launcher instances with a small surface.
One core serves three front ends: a CLI, a local Web UI served by the same
binary, and an MCP server.

## Scope

- Platform: macOS only.
- Target: Prism Launcher 12.x.
- Prism data directory (default): `~/Library/Application Support/PrismLauncher`.
  Instances live under `instances/` there unless `InstanceDir` in
  `prismlauncher.cfg` points elsewhere.

## Layout

- `cmd/cairn/`: entry point of the `cairn` binary. Keep it thin.
- `internal/`: the core (instance discovery, reading, operations) shared by
  every front end. Front ends must not read Prism files directly.
  - `internal/server`: HTTP API behind `cairn serve`.
  - `internal/webui`: embeds the built Web UI (`dist/`, generated, not
    committed).
- `web/`: Web UI source (pnpm + Vite + React).

## Commands

- `make build`: build the Web UI, then `bin/cairn` (version from
  `git describe`). Needs Node.js 22 or later and pnpm.
- `make test`: run Go tests.
- `make lint`: `gofmt` check and `go vet`.
- `make web`: build the Web UI into `internal/webui/dist` (runs `web-deps`).
- `make web-deps`: `pnpm install --frozen-lockfile` in `web/`.
- `make web-test`: run Web UI tests.
- `make web-lint`: lint the Web UI.
- `make ci`: lint, web-lint, test, web-test and build. Run before every
  commit.

## Testing policy

- Never read from or write to the real Prism data directory in tests.
  Tests must take the data directory as a parameter and use a temporary
  directory (`t.TempDir()`).
- Build test fixtures as minimal dummy files (only the keys a test needs).
  Never copy real instance data into the repository.
