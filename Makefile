GO ?= go
STATICCHECK_VERSION ?= 2026.2.2
GOSEC_VERSION ?= v2.30.0
BIN_DIR := bin
BIN := $(BIN_DIR)/ttybeam
VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null | sed 's/^v//')
ifeq ($(strip $(VERSION)),)
VERSION := dev
endif
LDFLAGS := -s -w -X github.com/tigerroarm/ttybeam/internal/cli.Version=$(VERSION)

.PHONY: build test test-race vet staticcheck vuln gosec check install release release-verify

build:
	mkdir -p $(BIN_DIR)
	$(GO) build -buildvcs=false -trimpath -ldflags "$(LDFLAGS)" -o $(BIN) ./cmd/ttybeam

test:
	$(GO) test -count=1 ./...

test-race:
	$(GO) test -count=1 -race ./...

vet:
	$(GO) vet ./...

staticcheck:
	$(GO) run honnef.co/go/tools/cmd/staticcheck@$(STATICCHECK_VERSION) ./...

vuln:
	$(GO) run golang.org/x/vuln/cmd/govulncheck@v1.10.0 ./...

gosec:
	$(GO) run github.com/securego/gosec/v2/cmd/gosec@$(GOSEC_VERSION) -quiet ./...

check: test test-race vet staticcheck vuln gosec

install:
	$(GO) install -buildvcs=false -trimpath -ldflags "$(LDFLAGS)" ./cmd/ttybeam

release:
	./release/build.sh "$(VERSION)" dist

release-verify:
	./release/verify.sh "$(VERSION)" dist
