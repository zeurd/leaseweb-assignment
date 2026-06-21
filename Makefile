.PHONY: help run demo test race check build vet import

BASE_URL ?= http://localhost:8080
CSV ?= servers_filters_assignment.csv

help: ## List available commands
	@awk 'BEGIN {FS = ":.*##"} /^[a-zA-Z_-]+:.*##/ {printf "  %-10s %s\n", $$1, $$2}' $(MAKEFILE_LIST)

run: ## Start an empty API and UI on localhost:8080
	SEED_CSV=- go run ./cmd/server

demo: check ## Verify the project, then start the seeded demonstration
	@printf 'Open http://localhost:8080\n'
	go run ./cmd/server

test: ## Run unit and HTTP tests
	go test ./...

race: ## Run tests with the race detector
	go test -race ./...

vet: ## Run static analysis
	go vet ./...

build: ## Build every package
	go build ./...

check: test race vet build ## Run all submission checks

import: ## Replace catalogue data using the bundled CSV
	curl -sS -X POST "$(BASE_URL)/api/v1/servers/import" \
		-H "Content-Type: text/csv" \
		--data-binary @"$(CSV)"
