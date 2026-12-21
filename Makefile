# Everything runs in Docker; no local Go toolchain is needed.
GO_IMAGE     := golang:1.27
SQLC_IMAGE   := sqlc/sqlc:1.31.1
OAPI_CODEGEN := github.com/oapi-codegen/oapi-codegen/v2/cmd/oapi-codegen@v2.9.0
IMAGE        ?= projects-and-tasks-api:latest
PROJECTS     ?= 20000

DOCKER_RUN := docker run --rm -u $(shell id -u):$(shell id -g) -v "$(CURDIR)":/src -w /src
GO_RUN     := $(DOCKER_RUN) -v projects-tasks-go:/go -e HOME=/tmp -e GOCACHE=/go/cache $(GO_IMAGE)
TEST_COMPOSE := docker compose -f compose.test.yaml

.PHONY: help generate tidy fmt lint test test-unit test-integration dev seed down image

help: ## Show this help
	@grep -hE '^[a-z-]+:.*## ' $(MAKEFILE_LIST) | awk -F ':.*## ' '{printf "%-18s %s\n", $$1, $$2}'

generate: ## Regenerate the API server (OpenAPI, GraphQL) and database code (sqlc)
	$(GO_RUN) go run $(OAPI_CODEGEN) -config api/oapi-codegen.yaml api/openapi.yaml
	$(DOCKER_RUN) $(SQLC_IMAGE) generate
	$(GO_RUN) go tool gqlgen generate --config api/gqlgen.yaml

tidy: ## Tidy go.mod
	$(GO_RUN) go mod tidy

fmt: ## Format Go code
	$(GO_RUN) gofmt -w api cmd internal db test

lint: ## Check formatting and run go vet
	$(GO_RUN) sh -c 'test -z "$$(gofmt -l api cmd internal db test | tee /dev/stderr)" && go vet -tags integration ./...'

test: ## Run unit and integration tests in parallel
	@$(MAKE) --no-print-directory -j2 test-unit test-integration

test-unit: ## Run tests that need no database
	$(GO_RUN) go test ./...

test-integration: ## Run tests against a throwaway Postgres
	@docker volume create projects-tasks-go >/dev/null
	@$(TEST_COMPOSE) run --rm -u $(shell id -u):$(shell id -g) test; status=$$?; \
		$(TEST_COMPOSE) down --volumes; exit $$status

# Created once from the example, then left alone.
.env:
	cp .env.example .env

dev: .env ## Start Postgres and the API with hot reload and a debugger
	docker compose up --build

seed: .env ## Fill the dev database with sample data (PROJECTS=20000)
	docker compose up --wait -d postgres
	docker compose run --rm --no-deps api go run -buildvcs=false ./cmd/migrate
	docker compose exec -T postgres psql -q -U app -d app -v projects=$(PROJECTS) < db/fixtures/dev.sql

down: .env ## Stop the dev setup (keeps its data)
	docker compose down

image: ## Build the production image
	docker build -t $(IMAGE) .
