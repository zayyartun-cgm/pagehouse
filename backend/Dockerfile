# Build context is the repo root (the backend module replaces pagehouse/scraper
# with ../packages/scraper).
FROM golang:1.27-alpine AS base
WORKDIR /app
# Download modules first so they are cached between source changes.
COPY packages/scraper/go.mod packages/scraper/go.sum packages/scraper/
COPY backend/go.mod backend/go.sum backend/
RUN cd backend && go mod download

# --- development: hot reload with air (used by compose.override.yml) ---
FROM base AS dev
RUN go install github.com/air-verse/air@latest
COPY packages/scraper packages/scraper
COPY backend backend
CMD ["air", "-c", "backend/.air.api.toml"]

# --- production build ---
FROM base AS build
COPY packages/scraper packages/scraper
COPY backend backend
ENV CGO_ENABLED=0
RUN cd backend && go build -trimpath -ldflags="-s -w" -o /out/pagehouse ./cmd/pagehouse
RUN cd packages/scraper && go build -trimpath -ldflags="-s -w" -o /out/scrape ./cmd/scrape
RUN mkdir -p /out/data

# Static binaries on a minimal image: no shell, runs as an unprivileged user.
FROM gcr.io/distroless/static-debian12:nonroot AS prod
COPY --from=build /out/pagehouse /out/scrape /usr/local/bin/
COPY --from=build --chown=nonroot:nonroot /out/data /data
ENV DATA_DIR=/data HTTP_ADDR=:8000
EXPOSE 8000
ENTRYPOINT ["pagehouse"]
CMD ["api"]
