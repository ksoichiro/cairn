# Cairn

Cairn is a small tool to list and operate [Prism Launcher](https://prismlauncher.org/)
instances. It offers three front ends built on one core:

- CLI (`cairn`), with a terminal UI (`cairn tui`)
- Local Web UI served by the same binary
- MCP server, so AI agents can work with your instances

Status: early development. The CLI can list instances and installed mods, create instances, add and remove mods, and launch and stop instances.
The Web UI and the terminal UI list, filter, launch and stop instances. The MCP server lists instances and mods, adds and removes mods, and launches and stops instances.

## Usage

```sh
cairn list                      # all instances, last launched first
cairn list --loader fabric      # filter by loader (vanilla, fabric, forge, neoforge, quilt, liteloader)
cairn list --mc 1.20            # Minecraft 1.20 and 1.20.x
cairn list --group Mods sky     # group and part of the name or ID
cairn list --sort mc            # order by last-launch (default), name or mc; --reverse flips it
cairn list --json               # machine-readable output
```

Columns: ID, group, Minecraft version, loader and its version, number of
enabled mods, last launch, and whether the instance is running.

Cairn reads `~/Library/Application Support/PrismLauncher` by default. Use
`--prism-dir` or `CAIRN_PRISM_DIR` to point it at another data directory.

## Launch and stop an instance

```sh
cairn launch "My Instance"
cairn stop "My Instance"
```

Launch requests an instance from Prism Launcher without the `--show-window`
flag, then waits up to 30 seconds for a new game process of that instance.
`cairn launch` exits 0 once the process appears, which does not mean the game
finished loading. If none appears, it prints an error to stderr and exits 1,
because Prism does not report launch failures to the CLI. The Web UI, TUI and
MCP launch do not wait. Stop sends SIGTERM to
the matching game process and sends SIGKILL if it is still running after ten
seconds. Forced termination may leave world data unsaved. Running detection
uses the Prism Java launcher arguments and can miss other launch methods.

## List installed mods

```sh
./bin/cairn mods 'My Instance'
./bin/cairn mods 'My Instance' --json
```

Use the instance folder name as the ID (not its display name).

The listing is read-only. It shows each archive's filename, mod ID, version,
and whether it is enabled. Files ending in `.disabled` are listed as disabled.
An archive with multiple mod declarations can have several rows; if metadata is
unavailable, the filename and enabled state are still listed. JSON output is an
array with `filename`, `modId`, `version`, and `enabled` fields.

## Create an instance and change its mods

```sh
cairn create --mc 1.21.1 --loader fabric --loader-version 0.16.5 "My Pack"
cairn mods add "My Pack" ./example.jar        # a local archive
cairn mods add "My Pack" modrinth:sodium      # newest release from Modrinth
cairn mods add "My Pack" curseforge:jei       # newest release from CurseForge
cairn mods remove "My Pack" example.jar       # file name as `cairn mods` shows it
```

`create` writes the instance folder directly (`instance.cfg`, `mmc-pack.json`,
an empty `minecraft/mods`, and `.cairn.json`, which marks the instance as made
by cairn). Without `--loader` the instance is vanilla.
`--loader-version` is required with a loader, and cairn does not look it up.
Prism picks up a new instance and changed mods while it runs, and on its next
start otherwise. An existing instance is never overwritten.

`mods add` and `mods remove` work only on instances made by `cairn create`,
that is, those with a `.cairn.json` file in the instance folder. For any other
instance they print an error and change nothing. This includes instances that
an older cairn created without the file: create them again with `cairn create`
to change their mods with cairn.

Modrinth and CurseForge pick the newest release that matches the instance's
Minecraft version and loader (a pre-release if there is no release), verify the
file hash (SHA-512 on Modrinth, SHA-1 on CurseForge), and also install the
mod's required dependencies. An existing file of the same name is never
replaced, and an already installed dependency is skipped. Optional
dependencies are not installed.

`curseforge:` takes a slug or a numeric mod ID and needs an API key from the
[CurseForge console](https://console.curseforge.com/) in the
`CAIRN_CURSEFORGE_API_KEY` environment variable. An Upload API token does not
work. Put the key in single quotes when you set it in a shell, because it
contains `$`. A mod whose author disallows
downloads through the API cannot be fetched: download it from the CurseForge
site and add the local file.

## Web UI

```sh
cairn serve              # http://127.0.0.1:3840/
cairn serve --port 4000  # another port (0 picks a free one)
```

Open the printed URL in a browser. The page shows every instance in one
table: name, group, Minecraft version, loader, number of enabled mods, last
launch and whether it is running, last launched first. Click a column header
to sort by it, and click it again to reverse. Filter by part of the name or
ID, loader, Minecraft version (`1.20` also matches 1.20.x), group, or running
instances only. Each row has a Launch or Stop button that does the same as
`cairn launch` and `cairn stop`. The running state refreshes every five
seconds.

The server listens on 127.0.0.1 only and refuses requests whose `Host` is
not a loopback name, so other machines and other web sites cannot reach it.
`--prism-dir` and `CAIRN_PRISM_DIR` work as for the other commands.

## Terminal UI

```sh
cairn tui
```

Shows the same table as the Web UI in the terminal (last launched first) and
reloads it every three seconds. Keys:

| Key | Action |
| --- | --- |
| `↑` `↓` / `j` `k`, `PgUp` `PgDn`, `g` `G` | move |
| `Enter` | launch the selected instance |
| `x` | stop the selected instance (the screen stays usable while it stops) |
| `/` | filter by part of the name or ID (`Enter` keeps, `Esc` cancels) |
| `m` | filter by Minecraft version (`1.20` also matches 1.20.x) |
| `l` / `f` | cycle the loader / group filter |
| `r` | show running instances only |
| `s` / `v` | cycle the sort key (last launch, name, Minecraft version) / reverse it |
| `c` | clear all filters |
| `q` | quit |

It needs an interactive terminal. `--prism-dir` and `CAIRN_PRISM_DIR` work as
for the other commands.

## MCP server

```sh
cairn mcp                          # speaks MCP over stdin and stdout
claude mcp add cairn -- cairn mcp  # example: register it in Claude Code
```

Tools:

| Tool | What it does |
| --- | --- |
| `list_instances` | Same as `cairn list`: filter by `name`, `loader`, `mc`, `group`, and `sort`. |
| `list_mods` | Same as `cairn mods` for one `instance`. |
| `add_mod` | Same as `cairn mods add`: installs `source` (`modrinth:<slug>`, `curseforge:<slug>`, or the absolute path of a local archive) in one `instance`. |
| `remove_mod` | Same as `cairn mods remove`: deletes `filename` (as `list_mods` shows it) from one `instance`. |
| `launch_instance` | Same as `cairn launch`. |
| `stop_instance` | Same as `cairn stop`. |

Only stdio is supported, so the server runs as a child of the client and no
port is opened. `--prism-dir` and `CAIRN_PRISM_DIR` work as for the other
commands.

`add_mod` and `remove_mod` are the only tools that write to an instance
folder, and like the CLI they work only on instances made by `cairn create`.
There is no tool to create an instance, so agents can change mods only in
instances you created with cairn. cairn asks for no confirmation of its own:
use your MCP client's permission settings for that. For `curseforge:`
sources, set `CAIRN_CURSEFORGE_API_KEY` in the environment of the server.

## Requirements

- macOS
- Prism Launcher 12.x
- Go (version in `go.mod`), Node.js 22 or later and pnpm to build from source

## Build

```sh
make build
./bin/cairn --version
```

## Install

```sh
make install
cairn --version
```

This installs `cairn` to `~/.local/bin`. Add that directory to your `PATH`
if it is not already there. To install elsewhere, set `PREFIX`, for example:

```sh
make install PREFIX=/usr/local
```

## Development

```sh
make ci   # gofmt check, go vet, web UI lint, tests, build
```

The web UI source is in `web/` (React, TypeScript, Vite). `make build`
builds it into `internal/webui/dist`, which the binary embeds. To work on it
with live reload, run `cairn serve` and, in another terminal,
`cd web && pnpm dev`. The dev server on http://127.0.0.1:5173/ forwards API
calls to `cairn serve`.

## License

[MIT](LICENSE)
