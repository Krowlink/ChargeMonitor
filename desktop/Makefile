# Makefile for the ChargeMonitor PC receiver (Go module in this directory).
#
# The binaries are static (CGO_ENABLED=0) and carry the version in the
# linker flags (docs/desktop.md §9).

GO ?= go
DIST := dist

# VERSION is the version stamped into the binary. It defaults to the
# description of the current git checkout and falls back to "dev" when
# git is not available or the directory is not a repository.
VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)

# The tray library needs no cgo, so the binaries are static and do not
# depend on the system libc.
CGO_ENABLED ?= 0

LDFLAGS := -s -w -X main.version=$(VERSION)

.PHONY: all test vet build build-linux build-windows clean

all: build-linux build-windows

test:
	$(GO) test ./...

vet:
	$(GO) vet ./...

build: build-linux build-windows

build-linux:
	CGO_ENABLED=$(CGO_ENABLED) GOOS=linux GOARCH=amd64 $(GO) build -ldflags "$(LDFLAGS)" -o $(DIST)/chargemonitor-linux-amd64 ./cmd/chargemonitor

build-windows:
	CGO_ENABLED=$(CGO_ENABLED) GOOS=windows GOARCH=amd64 $(GO) build -ldflags "$(LDFLAGS) -H=windowsgui" -o $(DIST)/chargemonitor-windows-amd64.exe ./cmd/chargemonitor

clean:
	rm -rf $(DIST)
