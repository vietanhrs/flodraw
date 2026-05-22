# flodraw

`flodraw` is a full-stack page builder platform inspired by the original `flodesk-draw` frontend assignment and extended into a collaborative product.

It includes:

- a customer-facing web editor with authentication and realtime collaboration
- an admin app for managing catalog/content metadata
- a Go backend serving REST APIs and WebSocket collaboration
- PostgreSQL persistence for users, teams, pages, templates, versions, and collaboration state

## Features

### Web editor (`apps/web`)

- template browsing and page creation
- visual page editing with live preview
- export and draft file flows
- authenticated user experience
- realtime collaboration over WebSocket + CRDT state sync

### Admin app (`apps/admin`)

- manage categories and templates
- curate catalog data used by the editor
- internal tooling for content operations

### Backend (`services/backend`)

- REST API for product features
- realtime collaboration transport
- migrations and seed data for initial catalog bootstrap
- persistence for teams, users, pages, versions, and collaboration state

## Prerequisites

Choose one of the following ways to run the project:

### Option A: Docker / Podman Compose (recommended for onboarding)

- Docker Compose or Podman Compose
- a backend env file at `services/backend/.env` copied from `services/backend/.env.example`

### Option B: Native local toolchain

- Bun
- Go
- PostgreSQL
- `migrate` CLI

## Quick start with Docker Compose

### 1. Create backend env file

```bash
cd services/backend
cp .env.example .env
```

Update the values in `.env` as needed for local development, especially secrets such as:

- `FLODRAW_AUTH_CSRF_SECRET`
- any OAuth or auth-related settings you need locally

### 2. Start the full stack

From the monorepo root:

```bash
docker compose -f docker/compose.yaml up --build
```

If you use Podman:

```bash
podman compose -f docker/compose.yaml up --build
```

### 3. Available services

- web editor: <http://localhost:5173>
- admin app: <http://localhost:5174>
- backend: <http://localhost:8080>
- postgres: `localhost:5432`

## What the Docker stack does

The `docker/` setup is intended to make first-run onboarding easy for other developers.

It will:

- start PostgreSQL
- run backend migrations from `services/backend/migrations`
- boot the Go backend on port `8080`
- boot the Vite web app on port `5173`
- boot the Vite admin app on port `5174`

Ports are forwarded 1:1 with local development defaults:

- `5173 -> 5173`
- `5174 -> 5174`
- `8080 -> 8080`
- `5432 -> 5432`

## Native local development

### Backend

```bash
cd services/backend
cp .env.example .env
make migrate-up
make run
```

### Web app

```bash
cd apps/web
bun install
bun run dev --host 0.0.0.0 --port 5173
```

### Admin app

```bash
cd apps/admin
bun install
bun run dev --host 0.0.0.0 --port 5174
```

## Notes

- The backend `.env` file is expected to exist before running the Docker stack.
- The Docker setup uses the repo source directly as a mounted workspace for fast iteration.
- Catalog seed data is applied through the backend migration set.
