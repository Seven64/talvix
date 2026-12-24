# Multi-Stage-Build für den TALVIX-Server (Go)
# Stage 1: Build (golang), Stage 2: minimaler Runtime-Container, non-root, Healthcheck
# Wichtig: Migrationen werden mit ins Image kopiert — der Server führt sie
# beim Start aus (TALVIX_MIGRATIONS_DIR=/app/db/migrations, siehe compose/helm).

FROM golang:1.26-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/server ./cmd/server

FROM gcr.io/distroless/static-debian12:nonroot
WORKDIR /app
COPY --from=build /out/server /app/server
COPY db/migrations /app/db/migrations
ENV TALVIX_MIGRATIONS_DIR=/app/db/migrations
USER nonroot
EXPOSE 8080
ENTRYPOINT ["/app/server"]
