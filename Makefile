.PHONY: help tidy build run test race integration vet fmt check docker

VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
LDFLAGS := -s -w -X main.version=$(VERSION)

help: ## Tampilkan target yang tersedia
	@grep -E '^[a-z-]+:.*##' $(MAKEFILE_LIST) | awk -F':.*## ' '{printf "  %-12s %s\n", $$1, $$2}'

tidy: ## Unduh dependensi dan rapikan go.mod/go.sum (wajib saat pertama kali)
	go mod tidy

build: ## Build binary ke ./bin/heed
	CGO_ENABLED=0 go build -trimpath -ldflags "$(LDFLAGS)" -o bin/heed ./cmd/heed

run: build ## Jalankan bot (baca konfigurasi dari .env)
	set -a; . ./.env; set +a; ./bin/heed serve

test: ## Jalankan unit test
	go test ./...

race: ## Unit test dengan race detector
	go test -race ./...

integration: ## Test SQLite sungguhan (butuh driver terunduh)
	go test -race -tags integration ./internal/store/sqlite/

vet: ## go vet
	go vet ./...

fmt: ## Format kode
	gofmt -w .

check: ## Semua pemeriksaan yang dijalankan CI
	test -z "$$(gofmt -l .)"
	go vet ./...
	go test -race ./...

docker: ## Build image Docker
	docker build --build-arg VERSION=$(VERSION) -t heed:$(VERSION) .
