.DEFAULT_GOAL := help

# =============================================================================
# Variables
# =============================================================================

PLATFORM := $(shell uname)

ifeq ($(PLATFORM), Darwin)
	BUILD_ENVPARMS := GOOS=darwin GOARCH=arm64 CGO_ENABLED=0
endif
ifeq ($(PLATFORM), Linux)
	BUILD_ENVPARMS := GOOS=linux GOARCH=amd64 CGO_ENABLED=0
endif

BUILD_TS    := $(shell date +%FT%T%z)
GIT_BRANCH  := $(shell git rev-parse --abbrev-ref HEAD 2>/dev/null || echo "unknown")
GIT_COMMIT  := $(shell git rev-parse --short HEAD 2>/dev/null || echo "unknown")
HEAD_COMMIT := $(shell git rev-parse HEAD 2>/dev/null || echo "unknown")
APP_VERSION ?= $(shell git name-rev --tags --name-only $(HEAD_COMMIT) 2>/dev/null | sed 's|^\(.*\)~.*|\1|' || echo "dev")

BINARY_NAME := billing-service
BUILD_DIR   := .build
MAIN_PATH   := cmd/billing/main.go
GO_PACKAGE  := billing-service

LDFLAGS := -X '$(GO_PACKAGE)/info.ReleaseDate=$(BUILD_TS)' \
           -X '$(GO_PACKAGE)/info.GitCommit=$(GIT_COMMIT)' \
           -X '$(GO_PACKAGE)/info.GitBranch=$(GIT_BRANCH)' \
           -X '$(GO_PACKAGE)/info.AppVersion=$(APP_VERSION)'

# =============================================================================
# Targets
# =============================================================================

.PHONY: help
help: ## Show available commands
	@grep -E '^[a-zA-Z_-]+:.*?## .*$$' $(MAKEFILE_LIST) | sort | \
		awk 'BEGIN {FS = ":.*?## "}; {printf "  \033[36m%-15s\033[0m %s\n", $$1, $$2}'

.PHONY: build
build: ## Build binary
	@echo "Building $(BINARY_NAME)..."
	@mkdir -p $(BUILD_DIR)
	@$(BUILD_ENVPARMS) go build -ldflags "-s -w $(LDFLAGS)" -o $(BUILD_DIR)/$(BINARY_NAME) $(MAIN_PATH)
	@echo "Done: $(BUILD_DIR)/$(BINARY_NAME)"

.PHONY: run
run: ## Start service via docker compose
	@docker compose up --build

.PHONY: down
down: ## Stop docker compose
	@docker compose down

.PHONY: fmt
fmt: ## Format Go code
	@go fmt ./...

.PHONY: lint
lint: ## Run linter
	@if command -v golangci-lint >/dev/null 2>&1; then \
		golangci-lint run ./...; \
	else \
		echo "golangci-lint not found. Install: go install github.com/golangci/golangci-lint/cmd/golangci-lint@latest"; \
	fi

.PHONY: test
test: ## Run tests
	@go test -v -race ./...

.PHONY: clean
clean: ## Remove build artifacts
	@rm -rf $(BUILD_DIR)

.PHONY: deps
deps: ## Download and tidy dependencies
	@go mod download
	@go mod tidy
