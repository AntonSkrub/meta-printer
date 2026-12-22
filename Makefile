# Meta-Printer Makefile
#
# Targets:
#   make build    – compile metad and metafilter into ./bin/
#   make test     – run all unit tests
#   make test-race   – run all unit tests with the race detector (needs a C compiler)
#   make test-linux  – run the tests with the race detector in a Linux container
#   make install  – build + run install/cups/install.sh
#   make clean    – remove ./bin/

.PHONY: all build test test-race test-linux install clean

GOFLAGS  ?=
GO_IMAGE ?= golang:1.26
BIN_DIR   = bin
METAD     = $(BIN_DIR)/metad
METAFILTER = $(BIN_DIR)/metafilter
METATARGET = $(BIN_DIR)/metatarget

all: build

build: $(METAD) $(METAFILTER) $(METATARGET)

$(BIN_DIR):
	mkdir -p $(BIN_DIR)

$(METAD): $(BIN_DIR) $(shell find cmd/metad pkg -name '*.go')
	go build $(GOFLAGS) -o $@ ./cmd/metad

$(METAFILTER): $(BIN_DIR) $(shell find cmd/metafilter pkg -name '*.go')
	go build $(GOFLAGS) -o $@ ./cmd/metafilter

$(METATARGET): $(BIN_DIR) $(shell find cmd/metatarget pkg -name '*.go')
	go build $(GOFLAGS) -o $@ ./cmd/metatarget

test:
	go test $(GOFLAGS) ./...

test-race:
	go test -race $(GOFLAGS) ./...

# Runs the Linux-only tests (inotify, CUPS spool, uninstall script) on any host.
# The named volumes keep the module and build cache between runs; remove them
# with: docker volume rm meta-printer-gomod meta-printer-gocache
# MSYS_NO_PATHCONV stops Git Bash on Windows from rewriting the container paths.
test-linux:
	MSYS_NO_PATHCONV=1 docker run --rm -v "$(CURDIR)":/src -w /src \
		-v meta-printer-gomod:/go/pkg/mod -v meta-printer-gocache:/root/.cache/go-build \
		$(GO_IMAGE) go test -race $(GOFLAGS) ./...

install: build
	bash install/cups/install.sh

clean:
	rm -rf $(BIN_DIR)
