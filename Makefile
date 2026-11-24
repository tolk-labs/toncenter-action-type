.DEFAULT_GOAL := build

GO ?= go
BINARY := bin/toncenter-action-type

.PHONY: build run fmt test test-live test-saved vet check clean

build:
	$(GO) build -o $(BINARY) .

run:
	$(GO) run .

fmt:
	$(GO) fmt ./...

test:
	$(GO) test ./...

test-live:
	$(GO) run ./cmd/check-actions -limit 100

test-saved:
	$(GO) run ./cmd/check-actions -offline

vet:
	$(GO) vet ./...

check: test vet

clean:
	rm -f $(BINARY)
