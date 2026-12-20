# Cairn

Cairn is a small tool to list and operate [Prism Launcher](https://prismlauncher.org/)
instances. It offers three front ends built on one core:

- CLI (`cairn`)
- Local Web UI served by the same binary
- MCP server, so AI agents can work with your instances

Status: early development. Only `cairn --version` works so far.

## Requirements

- macOS
- Prism Launcher 12.x
- Go (version in `go.mod`) to build from source

## Build

```sh
make build
./bin/cairn --version
```

## Development

```sh
make ci   # gofmt check, go vet, tests, build
```

## License

[MIT](LICENSE)
