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
migrations/              # golang-migrate SQL files (.up.sql / .down.sql)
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
make build              # produces ./bin/backend with version/commit/date embedded
make test               # go test ./... (unit only)
make test-race          # with -race -shuffle=on (CI default)
make test-integration   # build-tagged integration tests; needs Postgres up
make lint               # golangci-lint run ./...
```

## Auth & sessions

The backend implements `/v1/auth/{csrf,signup,login,logout,email/verification,email/verification/confirm,google/start,google/callback}` and `/v1/me`. See [`docs/technical-design.md`](../../docs/technical-design.md#auth-and-authorization) for the model and [`docs/api/openapi.yaml`](../../docs/api/openapi.yaml) for the wire contracts.

- **Passwords**: argon2id, PHC format, OWASP-recommended parameters. Tunable via `FLODRAW_AUTH_ARGON2_*`.
- **Sessions**: 32-byte token from `crypto/rand` in an `HttpOnly + Secure + SameSite` cookie; only the SHA-256 hash lives in Postgres.
- **CSRF**: stateless `HMAC-SHA256(secret, session.id)`. Required on session-authenticated mutating endpoints via the `X-CSRF-Token` header (issued by `GET /v1/auth/csrf`). Public mutators (signup, login, OAuth, verification confirm) do not require it.
- **Email enumeration**: login always returns `invalid_credentials` and runs a dummy argon2 verify when the email is unknown, so response time is uniform.
- **Personal team**: signup creates a personal owner team in the same transaction (honors the deferred constraint trigger from migration 0001).

Required env (see [`.env.example`](.env.example)):

```bash
FLODRAW_DATABASE_DSN=postgres://flodraw:flodraw@localhost:5432/flodraw?sslmode=disable
FLODRAW_AUTH_CSRF_SECRET=<at least 32 bytes>
FLODRAW_AUTH_GOOGLE_CLIENT_ID=<Google OAuth client id>
FLODRAW_AUTH_GOOGLE_CLIENT_SECRET=<Google OAuth client secret>
FLODRAW_AUTH_GOOGLE_REDIRECT_URL=http://localhost:8080/v1/auth/google/callback
FLODRAW_AUTH_GOOGLE_ALLOWED_RETURN_ORIGINS=http://localhost:5173,http://localhost:5174
```

## Database & migrations

PostgreSQL is the only datastore. Schema is documented in
[`docs/database-schema.md`](../../docs/database-schema.md) and applied via
[`golang-migrate`](https://github.com/golang-migrate/migrate) files under
[`migrations/`](migrations/).

```bash
make db-up              # podman: start postgres:18-alpine on 127.0.0.1:5432
make migrate-up         # apply all pending migrations
make migrate-version    # show the current applied version
make db-shell           # psql REPL into the dev container
make migrate-down       # roll back exactly one migration
make migrate-reset      # down -all then up (destructive; dev only)
make migrate-new NAME=add_foo  # create empty 0000NN_add_foo.{up,down}.sql pair
make db-down            # stop the dev container (data is in-memory, lost on stop)
```

Tooling installs (one-time, both go to `~/go/bin`):

```bash
go install -tags 'postgres' github.com/golang-migrate/migrate/v4/cmd/migrate@latest
# optional: lint
go install github.com/golangci/golangci-lint/v2/cmd/golangci-lint@latest
```

If `migrate` isn't on `PATH`, override per call: `MIGRATE=~/go/bin/migrate make migrate-up`.

Override the DB target with `DATABASE_URL=...`:

```bash
DATABASE_URL=postgres://user:pass@host:5432/db?sslmode=require make migrate-up
```

**Recovering a dirty state.** If a migration crashes mid-apply, `migrate` marks
the version dirty. Inspect manually, then `make migrate-force V=<version>` to
clear the dirty flag once the schema is consistent.
