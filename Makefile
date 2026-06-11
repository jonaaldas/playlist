BINARY := playlist
PKG    := github.com/jonaaldas/playlist/cmd

VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
COMMIT  ?= $(shell git rev-parse --short HEAD 2>/dev/null || echo none)
DATE    ?= $(shell date -u +%Y-%m-%dT%H:%M:%SZ)

LDFLAGS := -s -w \
	-X $(PKG).version=$(VERSION) \
	-X $(PKG).commit=$(COMMIT) \
	-X $(PKG).date=$(DATE)

.PHONY: build install test vet fmt fmt-check lint tidy clean snapshot release-check

build: ## Build the binary with version info
	go build -ldflags "$(LDFLAGS)" -o $(BINARY) .

install: ## Install to $GOBIN with version info
	go install -ldflags "$(LDFLAGS)" .

test: ## Run tests
	go test ./...

vet: ## Run go vet
	go vet ./...

fmt: ## Format the code
	gofmt -w .

fmt-check: ## Fail if any file is not gofmt-clean
	@test -z "$$(gofmt -l .)" || (echo "gofmt needed:"; gofmt -l .; exit 1)

lint: fmt-check vet ## Quick lint (fmt + vet)

tidy: ## Tidy go.mod/go.sum
	go mod tidy

clean: ## Remove build artifacts
	rm -f $(BINARY)
	rm -rf dist

snapshot: ## Build a local snapshot release (no publish)
	goreleaser release --snapshot --clean

release-check: ## Validate the goreleaser config
	goreleaser check
