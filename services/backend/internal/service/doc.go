// Package service owns business use cases — authentication flows, page
// lifecycle (create/update/publish), template/category reads, folder
// membership, team and invite management.
//
// Services accept repository interfaces and return domain types. HTTP handlers
// in internal/server are thin: parse input, call a service method, render the
// response. No package outside internal/service should depend on internal/repository.
package service
