# Development tasks. `make` or `make help` lists them.

.DEFAULT_GOAL := help

COMPOSE := docker compose -f deployment/compose.yml

.PHONY: help run run-fakepay test test-integration lint generate generate-check openapi openapi-check \
	migrate-up migrate-down migrate-status migrate-create seed replay-dead docker-up docker-down tidy

help: ## List the targets
	@grep -hE '^[a-z-]+:.*## ' $(MAKEFILE_LIST) | awk 'BEGIN {FS = ":.*## "} {printf "  %-18s %s\n", $$1, $$2}'

run: ## Run the API; it reads .env when present
	go run ./cmd/server

run-fakepay: ## Run the fake payment provider; it reads .env when present
	go run ./cmd/fakepay

test: ## Run the unit and architecture tests
	go test ./...

test-integration: ## Run every test, including those against Postgres and Redis in Docker, one package at a time
	go test -p 1 -tags=integration ./...

lint: ## Run golangci-lint
	golangci-lint run ./...

generate: ## Regenerate the gomock mocks
	go generate ./...

generate-check: generate ## Fail when fresh mocks differ from the committed ones, a new file included
	@! git status --porcelain --untracked-files=all -- '*_mock_test.go' | grep .

openapi: ## Regenerate api/openapi from the handler annotations
	go tool swag init -g cmd/server/main.go -o api/openapi --parseInternal --outputTypes go,json,yaml

openapi-check: openapi ## Fail when fresh OpenAPI files differ from the committed ones, a new file included
	@! git status --porcelain --untracked-files=all -- api/openapi | grep .

migrate-up: ## Apply every pending migration
	go run ./cmd/migrate up

migrate-down: ## Roll back the latest migration
	go run ./cmd/migrate down

migrate-status: ## List the migrations and whether each is applied
	go run ./cmd/migrate status

migrate-create: ## Create a migration: make migrate-create name=<module>_<action>
	@test -n "$(name)" || { echo "usage: make migrate-create name=<module>_<action>"; exit 1; }
	go run ./cmd/migrate create $(name)

seed: ## Fill the development database with a small store; safe to run twice
	go run ./cmd/seed

replay-dead: ## Move a dead stream entry back to its stream: make replay-dead stream=<stream> id=<id>
	@test -n "$(stream)" && test -n "$(id)" || { echo "usage: make replay-dead stream=<stream> id=<id>"; exit 1; }
	go run ./cmd/streams replay-dead -stream "$(stream)" -id "$(id)"

docker-up: ## Build and start the local stack: the API with everything it uses
	$(COMPOSE) up --build -d

docker-down: ## Stop the stack and delete its volumes
	$(COMPOSE) down -v

tidy: ## Tidy go.mod and go.sum
	go mod tidy
