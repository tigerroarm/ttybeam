GO ?= go
BIN_DIR := bin
BIN := $(BIN_DIR)/ttybeam

.PHONY: build test vet install

build:
	mkdir -p $(BIN_DIR)
	$(GO) build -trimpath -o $(BIN) ./cmd/ttybeam

test:
	$(GO) test ./...

vet:
	$(GO) vet ./...

install:
	$(GO) install ./cmd/ttybeam
