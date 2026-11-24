.DEFAULT_GOAL := build

GO ?= go
BINARY := bin/toncenter-action-type

.PHONY: build run fmt test vet check clean

build:
	$(GO) build -o $(BINARY) .

run:
	$(GO) run .

fmt:
	$(GO) fmt ./...

test:
	$(GO) test ./...

vet:
	$(GO) vet ./...

check: test vet

clean:
	rm -f $(BINARY)
