# Tests and checks for the Go proof of concept. Run from the repository root.
#
# Go doesn't need to be installed: everything runs in the Go image, with the
# build and module caches kept in .cache/ so repeated runs are fast.
#
#   make test               unit tests (integration tests are skipped)
#   make test-all           unit + integration tests against PostgreSQL
#   make check              formatting, vet and all tests (what CI should run)
#   make test-all RUN=Session V=1
#                           only tests whose names match, listing each one

GO_IMAGE ?= golang:1.27.4
COMPOSE  ?= docker compose
# Compose names the network after the project ("name:" in compose.yaml).
NETWORK  ?= blm-go_default
TEST_DATABASE_URL ?= postgres://app:app@db:5432/postgres?sslmode=disable

# Optional: RUN=<test name pattern>, V=1 for verbose output.
RUN ?=
V   ?=
TEST_FLAGS := -count=1 $(if $(RUN),-run '$(RUN)') $(if $(V),-v)

# Go in a container, as the current user, with the project mounted at /src.
GO = docker run --rm -u "$$(id -u):$$(id -g)" \
	-e HOME=/tmp -e GOCACHE=/src/.cache/go-build -e GOMODCACHE=/src/.cache/go-mod -e GOFLAGS=-modcacherw \
	-v "$(CURDIR)":/src -w /src

.DEFAULT_GOAL := help
.PHONY: help test test-all db fmt fmt-fix vet check clean-cache

help: ## Show the targets
	@grep -E '^[a-z-]+:.*## ' $(MAKEFILE_LIST) | awk -F ':.*## ' '{printf "  make %-12s %s\n", $$1, $$2}'

test: ## Unit tests (no database needed; integration tests are skipped)
	$(GO) $(GO_IMAGE) go test $(TEST_FLAGS) ./...

test-all: db ## Unit and integration tests against PostgreSQL (starts the db service)
	$(GO) --network $(NETWORK) -e TEST_DATABASE_URL='$(TEST_DATABASE_URL)' $(GO_IMAGE) go test $(TEST_FLAGS) ./...

db: ## Start only the database service and wait until it's ready
	$(COMPOSE) up -d --wait db

fmt: ## Fail if any Go file isn't gofmt-formatted
	@out="$$($(GO) $(GO_IMAGE) gofmt -l cmd internal)"; \
	if [ -n "$$out" ]; then echo "Not formatted (run 'make fmt-fix'):"; echo "$$out"; exit 1; fi

fmt-fix: ## Format all Go files
	$(GO) $(GO_IMAGE) gofmt -w cmd internal

vet: ## Run go vet
	$(GO) $(GO_IMAGE) go vet ./...

check: fmt vet test-all ## Formatting, vet and all tests

clean-cache: ## Delete the Go build and module caches in .cache/
	rm -rf .cache
