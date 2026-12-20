# aprofile build and check targets.
GO ?= go
BINDIR ?= bin

# Build information for `aprofile --version`; empty values fall back to "dev"/"unknown".
PKG := github.com/rhuss/aprofile/internal/buildinfo
VERSION = $(shell git describe --tags --always --dirty 2>/dev/null)
COMMIT = $(shell git rev-parse --short=7 HEAD 2>/dev/null)
DATE = $(shell date -u +%Y-%m-%dT%H:%M:%SZ)
LDFLAGS = -X $(PKG).Version=$(VERSION) -X $(PKG).Commit=$(COMMIT) -X $(PKG).Date=$(DATE)

# The repo's own Go files: tracked or new, never ignored paths such as
# docs/guide/node_modules or other sessions' .claude/worktrees.
GOFILES = $(shell git ls-files --cached --others --exclude-standard '*.go' 2>/dev/null || \
	find . -name '*.go' -not -path '*/node_modules/*' -not -path './.claude/*')

.PHONY: all build test vet fmt fmt-check tidy clean check

all: check build

build:
	$(GO) build -ldflags "$(LDFLAGS)" -o $(BINDIR)/aprofile ./cmd/aprofile

test:
	$(GO) test ./...

vet:
	$(GO) vet ./...

fmt:
	gofmt -w $(GOFILES)

fmt-check:
	@unformatted=$$(gofmt -l $(GOFILES)); \
	if [ -n "$$unformatted" ]; then \
		echo "Not gofmt-clean:"; echo "$$unformatted"; exit 1; \
	fi

tidy:
	$(GO) mod tidy

# The gate every change must pass before merge (constitution Development Workflow).
check: fmt-check vet test

clean:
	rm -rf $(BINDIR) dist
