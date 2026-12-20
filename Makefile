BINARY  := bin/cairn
PREFIX  ?= $(HOME)/.local
VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
LDFLAGS := -X github.com/ksoichiro/cairn/internal/version.Version=$(VERSION)

.PHONY: build install test lint ci clean web web-deps web-test web-lint

# The web UI is embedded at build time, so build (and install, through it)
# rebuilds it first or the binary serves whatever internal/webui/dist held.
build: web
	go build -ldflags "$(LDFLAGS)" -o $(BINARY) ./cmd/cairn

install: build
	@mkdir -p "$(PREFIX)/bin"
	install -m 755 "$(BINARY)" "$(PREFIX)/bin/cairn"
	@case ":$$PATH:" in \
		*:"$(PREFIX)/bin":*) ;; \
		*) echo "Warning: $(PREFIX)/bin is not in PATH" >&2 ;; \
	esac

test:
	go test ./...

lint:
	@unformatted=$$(gofmt -l .); \
	if [ -n "$$unformatted" ]; then \
		echo "gofmt needed:"; echo "$$unformatted"; exit 1; \
	fi
	go vet ./...

web-deps:
	cd web && pnpm install --frozen-lockfile

web: web-deps
	cd web && pnpm build

web-test: web-deps
	cd web && pnpm test

web-lint: web-deps
	cd web && pnpm lint

ci: lint web-lint test web-test build

clean:
	rm -rf bin
	find internal/webui/dist -mindepth 1 ! -name .gitkeep -delete
