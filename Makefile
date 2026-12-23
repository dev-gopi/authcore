SHELL := /bin/sh

GO ?= go
DOCKER_COMPOSE ?= docker compose
COMPOSE_FILE := deployments/compose/docker-compose.yml
ENV_FILE := .env

COMPOSE := $(DOCKER_COMPOSE) --env-file $(ENV_FILE) -f $(COMPOSE_FILE)

GO_FILES = find . -type f -name '*.go' \
	-not -path './.git/*' \
	-not -path './vendor/*'

.PHONY: help
.PHONY: fmt fmt-check
.PHONY: test test-race test-integration
.PHONY: test-integration-redis test-integration-database test-integration-health
.PHONY: test-integration-migrations
.PHONY: vet build mod-verify diff-check verify
.PHONY: check-env compose-config
.PHONY: infra-up infra-down infra-status infra-logs
.PHONY: db-provision run-api
.PHONY: migrate-up migrate-status migrate-version
.PHONY: web-install web-dev web-typecheck web-build web-verify
.PHONY: security-go sbom reproducible-build

help:
	@echo ""
	@echo "AuthCore development commands"
	@echo ""
	@echo "Code quality:"
	@echo "  make fmt                       Format all Go files"
	@echo "  make fmt-check                 Check Go formatting"
	@echo "  make test                      Run all unit tests"
	@echo "  make test-race                 Run tests with race detection"
	@echo "  make vet                       Run Go static analysis"
	@echo "  make build                     Build all Go packages"
	@echo "  make mod-verify                Verify Go dependencies"
	@echo "  make diff-check                Check Git diff whitespace"
	@echo "  make verify                    Run complete local verification"
	@echo "  make web-install               Install locked frontend dependencies"
	@echo "  make web-dev                   Run the Admin Console development server"
	@echo "  make web-verify                Typecheck and build frontend workspaces"
	@echo "  make security-go               Run govulncheck against Go dependencies"
	@echo "  make sbom                      Generate a source dependency SBOM (requires Syft)"
	@echo "  make reproducible-build        Build the API with pinned reproducibility flags"
	@echo ""
	@echo "Integration tests:"
	@echo "  make test-integration          Run all integration tests"
	@echo "  make test-integration-redis    Run Redis integration tests"
	@echo "  make test-integration-database Run PostgreSQL integration test"
	@echo "  make test-integration-health   Run HTTP readiness against PostgreSQL and Redis"
	@echo "  make test-integration-migrations Run migration integration tests"
	@echo ""
	@echo "Infrastructure:"
	@echo "  make compose-config            Validate Docker Compose"
	@echo "  make infra-up                  Start PostgreSQL and Redis"
	@echo "  make infra-down                Stop infrastructure (preserve volumes)"
	@echo "  make infra-status              Show container status"
	@echo "  make infra-logs                Follow infrastructure logs"
	@echo "  make db-provision              Provision database roles and schemas"
	@echo ""
	@echo "Application:"
	@echo "  make run-api                   Run AuthCore API using .env"
	@echo ""
	@echo "Database migrations:"
	@echo "  make migrate-up                Apply pending database migrations"
	@echo "  make migrate-status            Show applied and pending migrations"
	@echo "  make migrate-version           Show the latest applied migration"
	@echo ""

fmt:
	@$(GO_FILES) -print0 | xargs -0 -r $(GO)fmt -w

fmt-check:
	@unformatted="$$( $(GO_FILES) -print0 | xargs -0 -r gofmt -l )"; \
	if [ -n "$$unformatted" ]; then \
		echo "ERROR: Go files need formatting:"; \
		printf '%s\n' "$$unformatted"; \
		exit 1; \
	fi
	@echo "PASS: All Go files are formatted."

test:
	$(GO) test -count=1 ./...

test-race:
	$(GO) test -race ./...

test-integration-redis: check-env
	@set -a; . ./.env; set +a; \
	AUTHCORE_RUN_REDIS_INTEGRATION=1 \
	$(GO) test -count=1 -v \
	-run '^(TestRedisConnectionIntegration|TestRedisDataOperationsIntegration|TestRedisRateLimitIntegration)$$' \
	./internal/platform/cache

test-integration-database: check-env
	@set -a; . ./.env; set +a; \
	AUTHCORE_RUN_DATABASE_INTEGRATION=1 \
	$(GO) test -count=1 -v \
	-run '^TestPostgresConnectionIntegration$$' \
	./internal/platform/database

test-integration-health: check-env
	@set -a; . ./.env; set +a; \
	AUTHCORE_RUN_HEALTH_INTEGRATION=1 \
	$(GO) test -count=1 -v \
	-run '^TestHealthEndpointsIntegration$$' \
	./internal/modules/system/transport/http

test-integration-migrations: check-env
	@set -a; . ./.env; set +a; \
	AUTHCORE_RUN_MIGRATION_INTEGRATION=1 \
	$(GO) test -count=1 -v \
	-run '^(TestMigrationHistoryIntegration|TestMigrationStatusIntegration|TestRunnerIntegration|TestRunnerRollbackIntegration)$$' \
	./migrations

test-integration:
	$(MAKE) test-integration-redis
	$(MAKE) test-integration-database
	$(MAKE) test-integration-health
	$(MAKE) test-integration-migrations

vet:
	$(GO) vet ./...

build:
	$(GO) build ./...

mod-verify:
	$(GO) mod verify

diff-check:
	git diff --check

web-install:
	pnpm install --frozen-lockfile

web-dev:
	pnpm --filter @authcore/admin-console dev

web-typecheck:
	pnpm --recursive --if-present run typecheck

web-build:
	pnpm --recursive --if-present run build

web-verify: web-typecheck web-build

security-go:
	$(GO) run golang.org/x/vuln/cmd/govulncheck@v1.11.0 ./...

sbom:
	./scripts/generate-sbom.sh

reproducible-build:
	./scripts/build-reproducible.sh

verify:
	$(MAKE) fmt-check
	$(MAKE) test
	$(MAKE) test-race
	$(MAKE) vet
	$(MAKE) build
	$(MAKE) mod-verify
	$(MAKE) web-verify
	$(MAKE) diff-check
	@echo ""
	@echo "PASS: AuthCore verification completed."

check-env:
	@test -f "$(ENV_FILE)" || { \
		echo "ERROR: $(ENV_FILE) not found."; \
		exit 1; \
	}

compose-config: check-env
	$(COMPOSE) config --quiet
	@echo "PASS: Docker Compose configuration is valid."

infra-up: check-env
	$(COMPOSE) up -d

infra-down: check-env
	$(COMPOSE) down

infra-status: check-env
	$(COMPOSE) ps

infra-logs: check-env
	$(COMPOSE) logs --tail=100 -f

db-provision:
	./scripts/provision-database.sh

run-api: check-env
	@set -a; . ./.env; set +a; \
	$(GO) run ./cmd/authcore-api

# Migration commands use dedicated migrator credentials from .env.
migrate-up: check-env
	@set -a; . ./.env; set +a; \
	$(GO) run ./cmd/authcore-migrate up

migrate-status: check-env
	@set -a; . ./.env; set +a; \
	$(GO) run ./cmd/authcore-migrate status

migrate-version: check-env
	@set -a; . ./.env; set +a; \
	$(GO) run ./cmd/authcore-migrate version
