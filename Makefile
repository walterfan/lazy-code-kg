# Makefile for lazy-rabbit-coder.
#
# All targets are thin wrappers around the `go` toolchain so they stay in
# lock-step with AGENTS.md. Run `make help` for a one-screen overview.

SHELL       := /bin/bash
.SHELLFLAGS := -eu -o pipefail -c

# --- Configurable knobs ---------------------------------------------------

# Output binary path. Override with: make build BIN=./out/codekg
BIN        ?= codekg
PKG        ?= ./cmd/codekg

# Pass extra build tags via TAGS="codekg_no_java codekg_no_cpp" to drop
# tree-sitter grammars from the binary (see AGENTS.md).
TAGS       ?=

# -buildvcs=false works both inside and outside a git checkout. Drop with
# BUILDVCS= when you want VCS info stamped in.
BUILDVCS   ?= -buildvcs=false

# Go test args. Override e.g. RUN=TestEmbedDryRun: make test RUN=TestEmbed
RUN        ?=
TESTFLAGS  ?=

GO         ?= go

# --- Internal -------------------------------------------------------------

ifneq ($(strip $(TAGS)),)
TAGFLAGS := -tags "$(TAGS)"
else
TAGFLAGS :=
endif

ifneq ($(strip $(RUN)),)
RUNFLAG := -run $(RUN)
else
RUNFLAG :=
endif

.DEFAULT_GOAL := help

# --- Phony declarations ---------------------------------------------------

.PHONY: help fmt vet build build-all install \
        test test-race test-cover \
        run-index run-query run-parsers run-embed run-embed-dry \
        clean tidy openspec-status

# --- Top-level targets ----------------------------------------------------

help: ## Show this help.
	@awk 'BEGIN {FS = ":.*?## "} /^[a-zA-Z0-9_-]+:.*?## / {printf "  \033[36m%-20s\033[0m %s\n", $$1, $$2}' $(MAKEFILE_LIST) | sort

fmt: ## Run `go fmt ./...` (matches AGENTS.md).
	$(GO) fmt ./...

vet: ## Run `go vet ./...`.
	$(GO) vet ./...

tidy: ## Run `go mod tidy`.
	$(GO) mod tidy

# --- Build ----------------------------------------------------------------

build: ## Build the codekg CLI to ./$(BIN). Use TAGS="..." to omit grammars.
	$(GO) build $(BUILDVCS) $(TAGFLAGS) -o $(BIN) $(PKG)

build-all: ## Build every package (matches AGENTS.md `go build ./...`).
	$(GO) build $(BUILDVCS) $(TAGFLAGS) ./...

install: ## Install the codekg binary into $$GOBIN.
	$(GO) install $(BUILDVCS) $(TAGFLAGS) $(PKG)

# --- Test -----------------------------------------------------------------

test: ## Run all tests. Use RUN=TestX to filter.
	$(GO) test $(TAGFLAGS) $(TESTFLAGS) $(RUNFLAG) ./...

test-race: ## Run tests with -race (use whenever syncer/store/retriever change).
	$(GO) test -race $(TAGFLAGS) $(TESTFLAGS) $(RUNFLAG) ./...

test-cover: ## Run tests and write coverage.out + a summary.
	$(GO) test $(TAGFLAGS) -coverprofile=coverage.out -covermode=atomic ./...
	$(GO) tool cover -func=coverage.out | tail -n 20

# --- Smoke runs against the local CLI -------------------------------------
# These exist so contributors can sanity-check a fresh build without
# remembering the exact codekg subcommand surface. They assume `make build`
# has already produced ./$(BIN).

run-parsers: build ## Print the parser registry from the freshly-built binary.
	./$(BIN) parsers

run-index: build ## Index this repo into a temp DB. Override DB=/path.db to keep it.
	./$(BIN) --db $${DB:-/tmp/codekg-smoke.db} index .

run-query: build ## Run a keyword query. Override Q="text" and DB=/path.db.
	./$(BIN) --db $${DB:-/tmp/codekg-smoke.db} query "$${Q:-Authenticate}"

run-embed-dry: build ## Show the dry-run plan for codekg embed.
	./$(BIN) --db $${DB:-/tmp/codekg-smoke.db} embed --dry-run

run-embed: build ## Run codekg embed. Override DB=/path.db and LIMIT=N.
	./$(BIN) --db $${DB:-/tmp/codekg-smoke.db} embed $${LIMIT:+--limit $$LIMIT}

# --- Housekeeping ---------------------------------------------------------

openspec-status: ## Show OpenSpec change status (requires `openspec` on PATH).
	openspec status

clean: ## Remove build artifacts and the smoke DB.
	rm -f $(BIN) coverage.out
	rm -f /tmp/codekg-smoke.db
