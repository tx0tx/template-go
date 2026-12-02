SHELL := /usr/bin/env bash
# GNU make 3.81, which macOS ships, ignores .SHELLFLAGS in some builds, so
# multi-command recipes exit explicitly on failure instead of relying on -e.
.SHELLFLAGS := -euo pipefail -c
.DEFAULT_GOAL := help

MODULE := github.com/tx0tx/template-go
# The binaries `make build` produces: one per directory under cmd/.
CMDS := $(notdir $(wildcard cmd/*))

# Tools are installed here at pinned versions and never taken from PATH.
LOCALBIN ?= $(CURDIR)/bin
COVER_DIR ?= $(CURDIR)/.cover

# Build and test with the toolchain go.mod pins, whatever `go` is on PATH.
export GOTOOLCHAIN := $(shell awk '$$1 == "toolchain" { print $$2 }' go.mod)

# Keep these versions in step with the matching inputs of the go job in
# .github/workflows/ci.yml; Renovate bumps them together (see renovate.json).
# renovate: datasource=github-releases depName=golangci/golangci-lint
GOLANGCI_LINT_VERSION ?= v2.15.0
# renovate: datasource=go depName=golang.org/x/vuln
GOVULNCHECK_VERSION ?= v1.10.0

# renovate: datasource=go depName=golang.org/x/perf
BENCHSTAT_VERSION ?= v0.0.0-20261117185222-4febdb082b2c

GOLANGCI_LINT ?= $(LOCALBIN)/golangci-lint-$(GOLANGCI_LINT_VERSION)
BENCHSTAT ?= $(LOCALBIN)/benchstat-$(BENCHSTAT_VERSION)
# Editors find the same file at the root.
GOLANGCI_CONFIG := $(CURDIR)/.golangci.yaml
GOVULNCHECK ?= $(LOCALBIN)/govulncheck-$(GOVULNCHECK_VERSION)

# Minimum statement coverage, in percent, for the whole module. The go job in
# ci.yml passes the same number as coverage-min.
COVER_MIN ?= 85

# Reported by the version command; the release workflow injects the release tag.
VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
COMMIT ?= $(shell git rev-parse --short HEAD 2>/dev/null || echo unknown)
LDFLAGS := -X $(MODULE)/internal/version.version=$(VERSION) -X $(MODULE)/internal/version.commit=$(COMMIT)

# Packages to test, lint or cover: `make test PKG=./internal/slug/...`.
PKG ?= ./...

FUZZ_TIME ?= 10s
# -shuffle and -count=1 turn off Go's test cache.
TEST_FLAGS ?= -race -shuffle=on -count=1

# go-install-tool installs a Go tool into LOCALBIN under a versioned name, so a
# version bump reinstalls and an unchanged version is a no-op.
# $(1) = versioned binary path, $(2) = package, $(3) = version
define go-install-tool
@[ -x "$(1)" ] || { \
	echo "installing $(2)@$(3)"; \
	GOBIN="$(LOCALBIN)" go install "$(2)@$(3)"; \
	mv "$(LOCALBIN)/$$(basename "$(2)")" "$(1)"; \
}
endef

##@ General

.PHONY: help
help: ## Show this help.
	@awk 'BEGIN { FS = ":.*##"; printf "Usage:\n  make \033[36m<target>\033[0m\n" } \
		/^[a-zA-Z0-9_-]+:.*##/ { printf "  \033[36m%-14s\033[0m %s\n", $$1, $$2 } \
		/^##@/ { printf "\n\033[1m%s\033[0m\n", substr($$0, 5) }' $(MAKEFILE_LIST)

# template-only:begin
# init renames this template into a new repository, then deletes itself, this
# target and the template-only parts of the CI workflows. See README.md.
.PHONY: init
init: ## Rename the template: make init NAME=<repo> [MODULE=...] [VISIBILITY=private] [FUZZ=1].
	go run ./cmd/newrepo init --name "$(NAME)" $(if $(MODULE),--module "$(MODULE)") $(if $(VISIBILITY),--visibility "$(VISIBILITY)") $(if $(FUZZ),--fuzz)
# template-only:end

##@ Development

.PHONY: build
build: ## Compile every binary in cmd/ to bin/.
	@for cmd in $(CMDS); do \
		echo "go build -o bin/$$cmd ./cmd/$$cmd"; \
		go build -trimpath -ldflags "$(LDFLAGS)" -o "$(LOCALBIN)/$$cmd" "./cmd/$$cmd"; \
	done

.PHONY: fmt
fmt: $(GOLANGCI_LINT) ## Format all Go code.
	$(GOLANGCI_LINT) fmt --config $(GOLANGCI_CONFIG) $(PKG)

.PHONY: lint
lint: $(GOLANGCI_LINT) ## Run golangci-lint.
	$(GOLANGCI_LINT) run --config $(GOLANGCI_CONFIG) $(PKG)

.PHONY: tidy
tidy: ## Tidy go.mod and go.sum.
	go mod tidy

.PHONY: tidy-check
tidy-check: ## Fail if go.mod or go.sum is not tidy.
	go mod tidy -diff

.PHONY: generate
generate: ## Run go generate.
	go generate ./...

.PHONY: generate-check
generate-check: ## Fail if go generate changes any file (uncommitted work is fine).
	@state() { { git status --porcelain; git diff; } | cksum; }; \
	before=$$(state); go generate ./...; after=$$(state); \
	[ "$$before" = "$$after" ] || { echo "go generate changed files; run make generate and commit"; git status --short; exit 1; }

##@ Testing

.PHONY: test
test: ## Run all tests, fuzz seed corpora included, with the race detector.
	go test $(TEST_FLAGS) $(PKG)

.PHONY: cover
cover: | $(COVER_DIR) ## Run tests with coverage and enforce COVER_MIN.
	go test $(TEST_FLAGS) -covermode=atomic -coverprofile="$(COVER_DIR)/cover.out" $(PKG)
	@go tool cover -html="$(COVER_DIR)/cover.out" -o "$(COVER_DIR)/cover.html"
	@total=$$(go tool cover -func="$(COVER_DIR)/cover.out" | awk '/^total:/ { sub(/%/, "", $$3); print $$3 }'); \
	echo "coverage: $${total}% (minimum $(COVER_MIN)%)"; \
	awk -v total="$${total}" -v min="$(COVER_MIN)" 'BEGIN { exit (total + 0 >= min + 0) ? 0 : 1 }' \
		|| { echo "coverage is below $(COVER_MIN)%"; exit 1; }

.PHONY: test-integration
test-integration: ## Run the tests tagged integration (the service kind needs Docker).
	go test -tags integration -race -count=1 $(PKG)

# Benchmarks write to $(BENCH_DIR)/new.txt. bench-compare runs the same
# benchmarks on the main branch in a throwaway worktree and prints the
# difference with benchstat.
BENCH_DIR ?= $(CURDIR)/.bench
BENCH_COUNT ?= 6
BENCH_BASE ?= main

.PHONY: bench
bench: | $(BENCH_DIR) ## Run the benchmarks BENCH_COUNT times into .bench/new.txt.
	go test -run '^$$' -bench . -benchmem -count $(BENCH_COUNT) $(PKG) | tee "$(BENCH_DIR)/new.txt"

.PHONY: bench-compare
bench-compare: bench $(BENCHSTAT) ## Compare the benchmarks with those of BENCH_BASE (main) using benchstat.
	@work=$$(mktemp -d); \
	git worktree add --quiet --detach "$$work/base" "$(BENCH_BASE)" || exit 1; \
	( cd "$$work/base" && go test -run '^$$' -bench . -benchmem -count $(BENCH_COUNT) $(PKG) > "$(BENCH_DIR)/base.txt" ); status=$$?; \
	git worktree remove --force "$$work/base"; \
	[ $$status -eq 0 ] || exit $$status; \
	$(BENCHSTAT) "$(BENCH_DIR)/base.txt" "$(BENCH_DIR)/new.txt"

.PHONY: fuzz
fuzz: ## Run every fuzz target for FUZZ_TIME each.
	@for pkg in $$(go list ./...); do \
		for target in $$(go test -list '^Fuzz' "$$pkg" | grep '^Fuzz' || true); do \
			echo "==> $$pkg $$target"; \
			go test -run '^$$' -fuzz "^$$target\$$" -fuzztime $(FUZZ_TIME) "$$pkg" || exit 1; \
		done; \
	done

##@ Release checks

.PHONY: vuln
vuln: $(GOVULNCHECK) ## Scan dependencies for known vulnerabilities.
	$(GOVULNCHECK) ./...

# The fast pre-push subset: no race detector, coverage gate or vulnerability scan.
.PHONY: check
check: tidy-check lint ## Fast checks before a push: tidy, lint, tests.
	go test -count=1 $(PKG)

.PHONY: hooks
hooks: ## Install the git pre-push hook that runs make check.
	git config core.hooksPath .githooks

# Everything the CI workflow runs. The go job of ci.yml runs lint, cover and
# vuln through the shared go-ci workflow; its checks job runs tidy-check,
# generate-check and build. They are the same targets, so green here is green there.
.PHONY: ci
ci: tidy-check generate-check lint cover vuln build ## Run everything CI runs.

##@ Tools

$(LOCALBIN) $(COVER_DIR) $(BENCH_DIR):
	mkdir -p "$@"

$(GOLANGCI_LINT): | $(LOCALBIN)
	$(call go-install-tool,$(GOLANGCI_LINT),github.com/golangci/golangci-lint/v2/cmd/golangci-lint,$(GOLANGCI_LINT_VERSION))

$(BENCHSTAT): | $(LOCALBIN)
	$(call go-install-tool,$(BENCHSTAT),golang.org/x/perf/cmd/benchstat,$(BENCHSTAT_VERSION))

$(GOVULNCHECK): | $(LOCALBIN)
	$(call go-install-tool,$(GOVULNCHECK),golang.org/x/vuln/cmd/govulncheck,$(GOVULNCHECK_VERSION))

.PHONY: tools
tools: $(GOLANGCI_LINT) $(GOVULNCHECK) $(BENCHSTAT) ## Install all pinned tools into LOCALBIN.

.PHONY: clean
clean: ## Remove built binaries, installed tools and coverage output.
	rm -rf $(LOCALBIN) $(COVER_DIR)
