.PHONY: all build install test vet fmt lint check cover cover-html cover-check tools clean

all: build

GO ?= go
PREFIX ?= $(HOME)/.local/bin
VERSION ?= $(shell v=$$(git describe --tags --always --dirty 2>/dev/null | sed 's/^v//'); echo $${v:-dev})
GOLANGCI_LINT_VERSION ?= v2.16.0
GO_TEST_COVERAGE_VERSION ?= v2.23.1
COVERPROFILE ?= cover.out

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

cover: ## Run the tests with a coverage profile (statements, functions)
	$(GO) test -count=1 -covermode=atomic -coverprofile=$(COVERPROFILE) -coverpkg=./... ./...
	$(GO) tool cover -func=$(COVERPROFILE) | tail -1

cover-html: cover ## Write coverage.html from the coverage profile
	$(GO) tool cover -html=$(COVERPROFILE) -o coverage.html
	@echo "wrote coverage.html"

cover-check: ## Run the tests and enforce the thresholds in .testcoverage.yml
	$(GO) test -count=1 -covermode=atomic -coverprofile=$(COVERPROFILE) -coverpkg=./... ./...
	go-test-coverage --config=.testcoverage.yml

vet: ## Run go vet
	$(GO) vet ./...

fmt: ## Format the tree
	gofmt -s -w .

lint: ## Run golangci-lint
	golangci-lint run ./...

check: vet lint cover-check ## Run the CI gate locally (vet, lint, tests + coverage)

tools: ## Install the development tools into $(PREFIX)
	GOBIN=$(PREFIX) $(GO) install github.com/golangci/golangci-lint/v2/cmd/golangci-lint@$(GOLANGCI_LINT_VERSION)
	GOBIN=$(PREFIX) $(GO) install github.com/vladopajic/go-test-coverage/v2@$(GO_TEST_COVERAGE_VERSION)
	GOBIN=$(PREFIX) $(GO) install golang.org/x/vuln/cmd/govulncheck@latest

##@ Clean

clean: ## Remove build output
	rm -rf bin $(COVERPROFILE) coverage.html
