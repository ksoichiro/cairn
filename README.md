# Cairn

Cairn is a small tool to list and operate [Prism Launcher](https://prismlauncher.org/)
instances. It offers three front ends built on one core:

- CLI (`cairn`)
- Local Web UI served by the same binary
- MCP server, so AI agents can work with your instances

Status: early development. The CLI can report its version and list installed mods.

## Requirements

- macOS
- Prism Launcher 12.x
- Go (version in `go.mod`) to build from source

## Build

```sh
make build
./bin/cairn --version
```

## List installed mods

```sh
./bin/cairn mods 'My Instance'
./bin/cairn mods 'My Instance' --json
```

Use the instance folder name as the ID (not its display name). Cairn reads Prism's
default data directory, or the directory set in `CAIRN_PRISM_DIR`.

The listing is read-only. It shows each archive's filename, mod ID, version,
and whether it is enabled. Files ending in `.disabled` are listed as disabled.
An archive with multiple mod declarations can have several rows; if metadata is
unavailable, the filename and enabled state are still listed. JSON output is an
array with `filename`, `modId`, `version`, and `enabled` fields.

## Development

```sh
make ci   # gofmt check, go vet, tests, build
```

## License

[MIT](LICENSE)
