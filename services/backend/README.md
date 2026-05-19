# Backend Service

Placeholder for the Go backend service.

Suggested service layout:

- `cmd/main.go`
- `config` owns environment parsing
- `serve` owns HTTP server, recovery, health, and version routes
- `server` owns REST route registration and WebSocket upgrade
- `internal/service` owns business use cases
- `internal/repository` owns PostgreSQL access
- `internal/auth` owns OAuth, password hashing, sessions, CSRF, and middleware
- `internal/realtime` owns collaboration rooms and presence

Primary responsibilities:

- authentication and session management
- categories and templates APIs
- page, folder, and team management APIs
- realtime collaboration WebSocket endpoint
- admin-only template/category management
