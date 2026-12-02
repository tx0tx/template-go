SHELL := /usr/bin/env bash
# GNU make 3.81, which macOS ships, ignores .SHELLFLAGS in some builds, so
# multi-command recipes exit explicitly on failure instead of relying on -e.
.SHELLFLAGS := -euo pipefail -c
.DEFAULT_GOAL := help

# The Go module path (not the MODULE variable of make init).
MODULE_PATH := github.com/tx0tx/template-go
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
LDFLAGS := -X $(MODULE_PATH)/internal/version.version=$(VERSION) -X $(MODULE_PATH)/internal/version.commit=$(COMMIT)

# Packages to test, lint or cover: `make test PKG=./internal/slug/...`.
PKG ?= $(PKG_DEFAULT)

# What the layout adds, found by looking at the tree: the packages to test,
# generators run by make generate, checks for the checks job of ci.yml and
# make ci, and tools. They are defined before the targets that list them as
# prerequisites.
PKG_DEFAULT := ./...
GENERATE_DEPS :=
CI_EXTRA :=
TOOLS_EXTRA =
# Exported packages under pkg/ get an API compatibility check against the last release.
ifneq ($(wildcard pkg),)
CI_EXTRA += apidiff
TOOLS_EXTRA += $(APIDIFF)
endif
# A buf.yaml means protobuf: generate, lint and break-check it. The generated
# code in gen/ has no tests and is not ours to cover, so leave it out of the default packages.
ifneq ($(wildcard buf.yaml),)
PKG_DEFAULT := $(foreach dir,cmd internal pkg,$(if $(wildcard $(dir)),./$(dir)/...))
GENERATE_DEPS += buf-generate
CI_EXTRA += proto-lint proto-breaking
TOOLS_EXTRA += $(BUF)
endif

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
init: ## Rename the template: make init NAME=<repo> [MODULE=...] [VISIBILITY=private] [KIND=service] [CONNECT=1] [FUZZ=1].
	go run ./cmd/newrepo init --name "$(NAME)" $(if $(MODULE),--module "$(MODULE)") $(if $(VISIBILITY),--visibility "$(VISIBILITY)") $(if $(KIND),--kind "$(KIND)") $(if $(CONNECT),--connect) $(if $(FUZZ),--fuzz)
# template-only:end

##@ Development

.PHONY: build
build: ## Compile every package, and every binary in cmd/ to bin/.
	go build ./...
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
generate: $(GENERATE_DEPS) ## Run go generate and the code generators of the kind.
	go generate ./...

.PHONY: generate-check
generate-check: ## Fail if go generate changes any file (uncommitted work is fine).
	@state() { { git status --porcelain; git diff; } | cksum; }; \
	before=$$(state); $(MAKE) --no-print-directory generate; after=$$(state); \
	[ "$$before" = "$$after" ] || { echo "generating changed files; run make generate and commit"; git status --short; exit 1; }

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

# What the checks job of ci.yml runs; the go job runs lint, cover and vuln
# through the shared go-ci workflow. They are the same targets as make ci, so
# green here is green there.
.PHONY: checks
checks: tidy-check generate-check build $(CI_EXTRA) ## The checks job of CI: tidy, generate, build and the kind's extras.

# Everything the CI workflow runs.
.PHONY: ci
ci: checks lint cover vuln ## Run everything CI runs.

# apidiff compares the exported API with the latest release tag and fails on an
# incompatible change that no breaking commit declares.
# renovate: datasource=go depName=golang.org/x/exp
COMPAT_VERSION ?= v0.0.0-20261128033645-f63ec7c7eed0
APIDIFF ?= $(LOCALBIN)/apidiff-$(COMPAT_VERSION)

.PHONY: apidiff
apidiff: $(APIDIFF) ## Fail on incompatible API changes since the latest release tag.
	@base=$$(git describe --tags --abbrev=0 --match 'v[0-9]*' 2>/dev/null || true); \
	if [ -z "$$base" ]; then echo "apidiff: no release tag yet; nothing to compare"; exit 0; fi; \
	work=$$(mktemp -d); \
	git worktree add --quiet --detach "$$work/base" "$$base" || exit 1; \
	( cd "$$work/base" && GOWORK=off $(APIDIFF) -m -w "$$work/old.export" "$$(GOWORK=off go list -m)" ) || exit 1; \
	$(APIDIFF) -m -w "$$work/new.export" $(MODULE_PATH) || exit 1; \
	changes=$$($(APIDIFF) -m -incompatible "$$work/old.export" "$$work/new.export"); \
	git worktree remove --force "$$work/base"; \
	if [ -n "$$changes" ]; then \
		echo "$$changes"; \
		if git log --format=%B "$$base..HEAD" | grep -qE '^[a-z]+(\([^)]*\))?!:|^BREAKING CHANGE:'; then \
			echo "apidiff: incompatible changes since $$base, declared by a breaking commit"; exit 0; \
		fi; \
		echo "apidiff: incompatible changes since $$base; mark the commit breaking (type!: or a BREAKING CHANGE: footer) if intended"; exit 1; \
	fi; \
	echo "apidiff: no incompatible changes since $$base"

$(APIDIFF): | $(LOCALBIN)
	$(call go-install-tool,$(APIDIFF),golang.org/x/exp/cmd/apidiff,$(COMPAT_VERSION))

# renovate: datasource=go depName=github.com/bufbuild/buf
BUF_VERSION ?= v1.75.0
BUF ?= $(LOCALBIN)/buf-$(BUF_VERSION)
# The branch protobuf changes are compared with: origin/main in CI, main locally.
PROTO_BASE ?= $(shell for ref in origin/main main; do git rev-parse --verify -q "$$ref" >/dev/null && echo "$$ref" && break; done)

.PHONY: buf-generate
buf-generate: $(BUF) ## Generate Go code from proto/ with buf.
	$(BUF) generate

.PHONY: proto-lint
proto-lint: $(BUF) ## Lint the protobuf files with buf.
	$(BUF) lint

.PHONY: proto-breaking
proto-breaking: $(BUF) ## Fail on a breaking protobuf change against the main branch.
	@if [ -z "$(PROTO_BASE)" ] || ! git ls-tree -r --name-only "$(PROTO_BASE)" -- proto | grep -q .; then \
		echo "proto-breaking: nothing on the base branch to compare with"; exit 0; fi; \
	$(BUF) breaking --against ".git#ref=$(PROTO_BASE)"

$(BUF): | $(LOCALBIN)
	$(call go-install-tool,$(BUF),github.com/bufbuild/buf/cmd/buf,$(BUF_VERSION))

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
tools: $(GOLANGCI_LINT) $(GOVULNCHECK) $(BENCHSTAT) $(TOOLS_EXTRA) ## Install all pinned tools into LOCALBIN.

.PHONY: clean
clean: ## Remove built binaries, installed tools and coverage output.
	rm -rf $(LOCALBIN) $(COVER_DIR)
