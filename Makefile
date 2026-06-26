.PHONY: help dev-web dev-server dev install build-web build-server build test test-integration clean deploy compose-up compose-down compose-build compose-logs

help: ## Show available targets
	@echo "Available targets:"
	@echo "  help              Show this help"
	@echo "  install           Install web dependencies (npm install in web/)"
	@echo "  dev-web           Run Vite dev server with --host (web/)"
	@echo "  dev-server        Run Go backend (server/), env loaded from ../.env"
	@echo "  dev               Run dev-web and dev-server in parallel"
	@echo "  build-web         Production build of the SPA (npm ci && npm run build)"
	@echo "  build-server      Compile the Go server binary to server/server"
	@echo "  build             build-web then build-server"
	@echo "  test              Run unit tests (go test ./...)"
	@echo "  test-integration  Run integration tests (build-tag integration)"
	@echo "  clean             Remove build artifacts and node_modules"
	@echo "  deploy            Run scripts/deploy.sh (owned by Track I)"
	@echo "  compose-up        docker compose up --build (production-like local run)"
	@echo "  compose-down      docker compose down"
	@echo "  compose-build     docker compose build (rebuild after VITE_* / source changes)"
	@echo "  compose-logs      docker compose logs -f app"

install: ## Install web dependencies
	@cd web && npm install

dev-web: ## Vite dev server bound to LAN
	@cd web && npm run dev -- --host

dev-server: ## Go server: simple vars from .env, SA JSON from service-account.json
	@cd server && set -f && \
		export GOOGLE_APPLICATION_CREDENTIALS_JSON="$$(cat ../service-account.json)" && \
		env $$(grep -v '^#' ../.env | grep -v '^GOOGLE_APPLICATION_CREDENTIALS_JSON=' | grep -v '^[[:space:]]*$$' | xargs) go run .

dev: ## Run web + server in parallel
	@$(MAKE) -j2 dev-web dev-server

build-web: ## Production SPA build
	@cd web && npm ci && npm run build

build-server: ## Compile Go binary
	@cd server && go build -o server .

build: build-web build-server ## Full build

test: ## Unit tests
	@cd server && go test ./...

test-integration: ## Integration tests
	@cd server && go test -tags=integration ./...

clean: ## Remove build artifacts
	@rm -rf web/dist web/node_modules server/server server/static/*

deploy: ## Deploy to Cloud Run (Track I owns scripts/deploy.sh)
	@bash scripts/deploy.sh

compose-up: ## Build and run the production-like image on localhost:8080
	@docker compose up --build

compose-down: ## Stop the compose stack
	@docker compose down

compose-build: ## Rebuild the compose image (force after VITE_* or source changes)
	@docker compose build

compose-logs: ## Follow logs from the running compose service
	@docker compose logs -f app
