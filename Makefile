.DEFAULT_GOAL := build

GO ?= go
BINARY := bin/toncenter-action-type

.PHONY: build run fmt test test-live test-saved test-traces test-traces-saved vet check clean

build:
	$(GO) build -o $(BINARY) .

run:
	$(GO) run .

fmt:
	$(GO) fmt ./...

test:
	$(GO) test ./...

test-live:
	$(GO) run ./cmd/check-actions -known-blocks -limit 100 -timeout 8s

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
