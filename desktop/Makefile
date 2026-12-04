# Makefile for the ChargeMonitor PC receiver (Go module in this directory).

GO ?= go
DIST := dist

.PHONY: all test vet build build-linux build-windows clean

all: build-linux build-windows

test:
	$(GO) test ./...

vet:
	$(GO) vet ./...

build: build-linux build-windows

build-linux:
	GOOS=linux GOARCH=amd64 $(GO) build -o $(DIST)/chargemonitor-linux-amd64 ./cmd/chargemonitor

build-windows:
	GOOS=windows GOARCH=amd64 $(GO) build -o $(DIST)/chargemonitor-windows-amd64.exe ./cmd/chargemonitor

clean:
	rm -rf $(DIST)
