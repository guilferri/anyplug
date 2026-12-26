.PHONY: all build install test vet fmt lint clean

all: build

GO ?= go
PREFIX ?= $(HOME)/.local/bin
VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)

##@ Build

build: ## Build both binaries into bin/
	$(GO) build -ldflags "-X anyplug/internal/manager.Version=$(VERSION)" -o bin/anyplug .
	$(GO) build -o bin/anytype-recur ./cmd/anytype-recur

install: build ## Install both binaries into $(PREFIX)
	install -m 0755 bin/anyplug $(PREFIX)/anyplug
	install -m 0755 bin/anytype-recur $(PREFIX)/anytype-recur

##@ Development

test: ## Run the unit tests
	$(GO) test ./...

vet: ## Run go vet
	$(GO) vet ./...

fmt: ## Format the tree
	gofmt -s -w .

lint: ## Run golangci-lint
	golangci-lint run ./...

##@ Clean

clean: ## Remove build output
	rm -rf bin
