BINARY  := bin/cairn
VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
LDFLAGS := -X github.com/ksoichiro/cairn/internal/version.Version=$(VERSION)

.PHONY: build test lint ci clean

build:
	go build -ldflags "$(LDFLAGS)" -o $(BINARY) ./cmd/cairn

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
