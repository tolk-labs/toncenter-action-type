.DEFAULT_GOAL := build

GO ?= go
BINARY := bin/toncenter-action-type
GENERATOR := ./cmd/generate-actions

TON_INDEXER := .deps/ton-indexer
TON_INDEXER_BRANCH := v1.3

.PHONY: deps build run fmt fmt-check test test-live test-saved test-traces test-traces-saved vet check clean

deps: $(TON_INDEXER)/ton-index-go/go.mod

$(TON_INDEXER)/ton-index-go/go.mod:
	gh repo clone https://github.com/toncenter/ton-indexer.git $(TON_INDEXER) -- \
		--branch $(TON_INDEXER_BRANCH) --single-branch --depth 1 \
		--no-recurse-submodules

build:
	$(GO) build -o $(BINARY) $(GENERATOR)

run:
	$(GO) run $(GENERATOR)

fmt:
	$(GO) fmt ./...

fmt-check: fmt
	git diff --exit-code -- '*.go'

test:
	$(GO) test ./...

test-live:
	$(GO) run ./cmd/check-actions -known-blocks -limit 100 -timeout 8s -attempts 3

test-saved:
	$(GO) run ./cmd/check-actions -known-blocks -offline

test-traces:
	$(GO) run ./cmd/check-action-traces

test-traces-saved:
	$(GO) run ./cmd/check-action-traces -offline

vet:
	$(GO) vet ./...

check: test vet

clean:
	rm -f $(BINARY)
