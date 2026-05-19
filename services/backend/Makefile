SHELL := /usr/bin/env bash

MODULE      := github.com/vietanhrs/flodraw/services/backend
BINARY      := backend
CMD_PKG     := ./cmd/backend
BIN_DIR     := ./bin

VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
COMMIT  ?= $(shell git rev-parse --short HEAD 2>/dev/null || echo none)
DATE    ?= $(shell date -u +%Y-%m-%dT%H:%M:%SZ)

LDFLAGS := -s -w \
	-X 'main.version=$(VERSION)' \
	-X 'main.commit=$(COMMIT)' \
	-X 'main.date=$(DATE)'

.PHONY: build run test test-race lint lint-fix fmt tidy vet clean

build:
	@mkdir -p $(BIN_DIR)
	go build -ldflags="$(LDFLAGS)" -o $(BIN_DIR)/$(BINARY) $(CMD_PKG)

run:
	go run $(CMD_PKG) serve

test:
	go test -shuffle=on ./...

test-race:
	go test -race -shuffle=on -count=1 ./...

lint:
	golangci-lint run ./...

lint-fix:
	golangci-lint run --fix ./...

fmt:
	golangci-lint fmt ./... || gofmt -s -w .

vet:
	go vet ./...

tidy:
	go mod tidy

clean:
	rm -rf $(BIN_DIR)
