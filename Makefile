.PHONY: help tidy build run test race integration vuln lint fmt check docker

VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
LDFLAGS := -s -w -X main.version=$(VERSION)

help: ## List available targets
	@grep -E '^[a-z-]+:.*##' $(MAKEFILE_LIST) | awk -F':.*## ' '{printf "  %-12s %s\n", $$1, $$2}'

tidy: ## Sync go.mod and go.sum
	go mod tidy

build: ## Build the binary into ./bin/heed
	CGO_ENABLED=0 go build -trimpath -ldflags "$(LDFLAGS)" -o bin/heed ./cmd/heed

run: build ## Run the bot with configuration from .env
	set -a; . ./.env; set +a; ./bin/heed serve

test: ## Run unit tests
	go test ./...

race: ## Run unit tests with the race detector
	go test -race ./...

integration: ## Run SQLite integration tests
	go test -race -tags integration ./internal/store/sqlite/

vuln: ## Scan for known vulnerabilities
	govulncheck ./...

lint: ## Run golangci-lint
	golangci-lint run ./...

fmt: ## Format the code
	golangci-lint fmt ./...

check: lint race ## Run lint and race-enabled tests

docker: ## Build the Docker image
	docker build --build-arg VERSION=$(VERSION) -t heed:$(VERSION) .
