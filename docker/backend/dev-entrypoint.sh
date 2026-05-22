#!/bin/sh
set -eu

if [ ! -f /workspace/services/backend/.env ]; then
  echo "Missing services/backend/.env. Copy .env.example to .env and fill required values before starting Docker stack."
  exit 1
fi

until pg_isready -h postgres -U flodraw -d flodraw >/dev/null 2>&1; do
  echo "Waiting for postgres..."
  sleep 2
done

migrate -path ./migrations -database "$FLODRAW_DATABASE_DSN" up || true
go run ./cmd/backend serve
