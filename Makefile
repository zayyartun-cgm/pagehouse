.PHONY: help dev dev-d prod down logs ps migrate migration test lint scrape shell psql clean go-test go-build

COMPOSE := docker compose
PROD := docker compose -f compose.yml
MIGRATIONS := backend/internal/db/migrations
# Runs a command in the dev backend image (has the Go toolchain), from the repo root.
GO_RUN := $(COMPOSE) run --rm --no-deps --entrypoint sh api -c

help: ## Show this help
	@grep -E '^[a-zA-Z_-]+:.*?## ' $(MAKEFILE_LIST) | awk 'BEGIN {FS = ":.*?## "}; {printf "  \033[36m%-10s\033[0m %s\n", $$1, $$2}'

dev: ## Start the dev stack (hot reload) in the foreground
	$(COMPOSE) up --build

dev-d: ## Start the dev stack in the background
	$(COMPOSE) up --build -d

prod: ## Start the production stack in the background
	$(PROD) up --build -d

down: ## Stop all containers
	$(COMPOSE) down

logs: ## Follow logs (make logs s=worker)
	$(COMPOSE) logs -f $(s)

ps: ## List running services
	$(COMPOSE) ps

migrate: ## Apply database migrations
	$(COMPOSE) run --rm migrate

migration: ## Create a new SQL migration (make migration n=add_users)
	@test -n "$(n)" || (echo 'usage: make migration n=name' && exit 1)
	@next=$$(printf "%05d" $$(( $$(ls $(MIGRATIONS)/*.sql | wc -l) + 1 ))); \
	file=$(MIGRATIONS)/$${next}_$(n).sql; \
	printf -- '-- +goose Up\n\n-- +goose Down\n' > $$file; \
	echo "created $$file"

test: ## Run all Go tests in Docker, including Postgres/Redis integration tests
	$(COMPOSE) run --rm --entrypoint sh api -c "cd /app/packages/scraper && go test ./... && cd /app/backend && TEST_DATABASE_URL=\$$DATABASE_URL TEST_REDIS_URL=redis://redis:6379/15 go test -p 1 ./..."

lint: ## go vet both modules in Docker
	$(GO_RUN) "cd /app/packages/scraper && go vet ./... && cd /app/backend && go vet ./..."

scrape: ## Try a source from the CLI (make scrape url=https://...)
	$(GO_RUN) 'cd /app/packages/scraper && go run ./cmd/scrape info "$(url)"'

go-test: ## Run all Go tests with your local Go toolchain
	cd packages/scraper && go test ./...
	cd backend && go test ./...

go-build: ## Build the pagehouse and scrape binaries into ./bin with your local Go
	cd backend && go build -o ../bin/pagehouse ./cmd/pagehouse
	cd packages/scraper && go build -o ../../bin/scrape ./cmd/scrape

shell: ## Open a shell in the API container
	$(COMPOSE) exec api sh

psql: ## Open psql in the database container
	$(COMPOSE) exec postgres sh -c 'psql -U $$POSTGRES_USER $$POSTGRES_DB'

clean: ## Stop containers and DELETE all volumes (database, downloads, Go caches)
	$(COMPOSE) down -v
