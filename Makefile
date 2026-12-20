BINARY  := bin/cairn
PREFIX  ?= $(HOME)/.local
VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
LDFLAGS := -X github.com/ksoichiro/cairn/internal/version.Version=$(VERSION)

.PHONY: build install test lint ci clean

build:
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

ci: lint test build

clean:
	rm -rf bin
