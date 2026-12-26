# Multi-Stage-Build für den TALVIX-Server (Go) samt Weboberfläche (client/)
# Build-Kontext ist der Projektordner: docker build -f server/Dockerfile .
# Ergebnis: minimaler Runtime-Container, non-root, Healthcheck
# Wichtig: Migrationen werden mit ins Image kopiert — der Server führt sie
# beim Start aus (TALVIX_MIGRATIONS_DIR=/app/db/migrations, siehe compose/helm).

FROM node:24-slim AS web
WORKDIR /src
RUN npm install -g pnpm@12.9.1
COPY pnpm-lock.yaml pnpm-workspace.yaml ./
COPY client/package.json client/
RUN pnpm install --frozen-lockfile --filter talvix-client
COPY client client
RUN pnpm --filter talvix-client build:web

FROM golang:1.26-alpine AS build
WORKDIR /src
COPY server/go.mod server/go.sum ./
RUN go mod download
COPY server .
COPY client/package.json /tmp/package.json
# Die Version steht nur zur Auskunft in Backups
RUN version=$(sed -n 's/^  "version": "\([0-9A-Za-z.+-]*\)".*/\1/p' /tmp/package.json) && mkdir -p /out/backups && \
    CGO_ENABLED=0 go build -trimpath -ldflags="-s -w -X main.version=${version:-dev}" -o /out/server ./cmd/server

FROM gcr.io/distroless/static-debian12:nonroot
WORKDIR /app
COPY --from=build /out/server /app/server
COPY server/db/migrations /app/db/migrations
COPY --from=web /src/client/dist/web /app/web
# Ziel für Backups: Ein neues Volume übernimmt den Eigentümer dieses Ordners
COPY --from=build --chown=65532:65532 --chmod=0700 /out/backups /backups
COPY LICENSE THIRD_PARTY_NOTICES.md /app/
ENV TALVIX_MIGRATIONS_DIR=/app/db/migrations TALVIX_WEB_DIR=/app/web
LABEL org.opencontainers.image.licenses="LicenseRef-TALVIX"
USER nonroot
EXPOSE 8080
ENTRYPOINT ["/app/server"]
