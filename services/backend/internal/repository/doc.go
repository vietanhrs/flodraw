// Package repository owns PostgreSQL access. It exposes interfaces consumed by
// internal/service and pgx-backed implementations registered with the DI
// container. Schema migrations live alongside the service in a future
// migrations/ directory (action plan step 5).
//
// Queries use parameterized placeholders and pass context to every call. No
// ORM. Hand-rolled SQL is the canonical representation of the data layer.
package repository
