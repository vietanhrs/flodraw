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

# Postgres + migrations
PG_CONTAINER ?= flodraw-pg
PG_IMAGE     ?= docker.io/postgres:18-alpine
PG_USER      ?= flodraw
PG_PASS      ?= flodraw
PG_DB        ?= flodraw
PG_PORT      ?= 5432
DATABASE_URL ?= postgres://$(PG_USER):$(PG_PASS)@127.0.0.1:$(PG_PORT)/$(PG_DB)?sslmode=disable
MIGRATE      ?= migrate
MIGRATIONS   := ./migrations

.PHONY: build run test test-race test-integration lint lint-fix fmt tidy vet clean \
	db-up db-down db-shell db-wait \
	migrate-up migrate-down migrate-reset migrate-new migrate-version migrate-force

build:
	@mkdir -p $(BIN_DIR)
	go build -ldflags="$(LDFLAGS)" -o $(BIN_DIR)/$(BINARY) $(CMD_PKG)

run:
	go run $(CMD_PKG) serve

test:
	go test -shuffle=on ./...

test-race:
	go test -race -shuffle=on -count=1 ./...

# Requires a running Postgres reachable at $(DATABASE_URL) (or FLODRAW_TEST_DSN
# for tests). `make db-up && make migrate-up` boots a local container.
#
# -p 1 serializes packages: repository and server tests both TRUNCATE the
# shared dev DB, so concurrent packages race and intermittently wipe each
# other's seed state. Per-test schemas would be cleaner but heavier.
test-integration:
	FLODRAW_TEST_DSN="$(DATABASE_URL)" go test -tags=integration -count=1 -p 1 ./...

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

# ----- Postgres dev container -----

db-up:
	@podman ps --format '{{.Names}}' | grep -q '^$(PG_CONTAINER)$$' || \
	podman run -d --rm --name $(PG_CONTAINER) \
		-e POSTGRES_USER=$(PG_USER) \
		-e POSTGRES_PASSWORD=$(PG_PASS) \
		-e POSTGRES_DB=$(PG_DB) \
		-p 127.0.0.1:$(PG_PORT):5432 \
		$(PG_IMAGE)
	@$(MAKE) -s db-wait

db-wait:
	@until podman exec $(PG_CONTAINER) pg_isready -U $(PG_USER) -d $(PG_DB) >/dev/null 2>&1; do sleep 0.5; done
	@echo "postgres ready on 127.0.0.1:$(PG_PORT)"

db-down:
	@podman ps --format '{{.Names}}' | grep -q '^$(PG_CONTAINER)$$' && podman stop $(PG_CONTAINER) || true

db-shell:
	podman exec -it $(PG_CONTAINER) psql -U $(PG_USER) -d $(PG_DB)

# ----- golang-migrate -----

migrate-up:
	$(MIGRATE) -path $(MIGRATIONS) -database "$(DATABASE_URL)" up

migrate-down:
	$(MIGRATE) -path $(MIGRATIONS) -database "$(DATABASE_URL)" down 1

migrate-reset:
	$(MIGRATE) -path $(MIGRATIONS) -database "$(DATABASE_URL)" down -all
	$(MIGRATE) -path $(MIGRATIONS) -database "$(DATABASE_URL)" up

migrate-version:
	$(MIGRATE) -path $(MIGRATIONS) -database "$(DATABASE_URL)" version

# Create empty migration pair: make migrate-new NAME=add_foo
migrate-new:
	@test -n "$(NAME)" || (echo "NAME=<snake_case_name> is required"; exit 2)
	$(MIGRATE) create -ext sql -dir $(MIGRATIONS) -seq $(NAME)

# Recover from a dirty state: make migrate-force V=1
migrate-force:
	@test -n "$(V)" || (echo "V=<version> is required"; exit 2)
	$(MIGRATE) -path $(MIGRATIONS) -database "$(DATABASE_URL)" force $(V)
