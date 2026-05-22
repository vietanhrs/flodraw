FROM docker.io/library/golang:1.24-alpine

RUN apk add --no-cache bash curl git build-base postgresql-client && \
    curl -L https://github.com/golang-migrate/migrate/releases/download/v4.18.3/migrate.linux-amd64.tar.gz \
    | tar -xz -C /usr/local/bin && \
    mv /usr/local/bin/migrate.linux-amd64 /usr/local/bin/migrate && \
    chmod +x /usr/local/bin/migrate

WORKDIR /workspace/services/backend
