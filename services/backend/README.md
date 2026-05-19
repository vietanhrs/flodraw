# flodraw backend

Go service for the flodraw page builder platform — REST API and realtime
collaboration WebSocket. Implements the contract in
[`docs/technical-design.md`](../../docs/technical-design.md) and
[`docs/api/openapi.yaml`](../../docs/api/openapi.yaml).

This is the scaffold from action plan step 4. Routes return `501 Not Implemented`
until later steps fill in auth (step 6), category/template reads (step 7), pages
and folders (step 9), and realtime collaboration (step 11).

## Layout

```
cmd/backend/             # binary entry, cobra command tree
internal/
  config/                # viper-backed config (FLODRAW_* env vars)
  observability/         # slog logger; tracer/metrics land here later
  serve/                 # HTTP server: recovery, healthz, version, request logs
  server/                # REST route registration + WebSocket upgrade
  service/               # business use cases (placeholder)
  repository/            # PostgreSQL via pgx + sqlc (placeholder)
  auth/                  # OAuth, sessions, CSRF, middleware (placeholder)
  realtime/              # CRDT rooms, presence, snapshot lifecycle (placeholder)
```

## Stack

| Concern    | Choice                              |
| ---------- | ----------------------------------- |
| CLI/config | spf13/cobra + spf13/viper           |
| Router     | go-chi/chi                          |
| DI         | samber/do v2                        |
| Logging    | log/slog (JSON by default)          |
| Errors     | stdlib `errors` + samber/oops later |
| DB driver  | pgx/v5 + sqlc (added in step 5)     |

## Run

```bash
make run                      # serve with defaults
go run ./cmd/backend version  # version info
go run ./cmd/backend --help   # all commands
```

The server defaults to `:8080`. Override with a flag, env var, or config file:

```bash
go run ./cmd/backend serve --http.addr=:9090
FLODRAW_HTTP_ADDR=:9090 go run ./cmd/backend serve
```

Health probes: `GET /healthz`, `GET /readyz`, `GET /version`.

## Configuration

Precedence (highest first): CLI flag → `FLODRAW_*` env var → config file →
default. See [`.env.example`](.env.example) for env vars; config file is
searched at `./flodraw.yaml`, `$HOME/.flodraw/config.yaml`, `/etc/flodraw/`.

## Build

```bash
make build         # produces ./bin/backend with version/commit/date embedded
make test          # go test ./...
make test-race     # with -race -shuffle=on (CI default)
make lint          # golangci-lint run ./...
```
