# Development tasks for every Go module of this repository.
#
# A module is the root or any directory holding a go.mod. They are discovered
# at each run, so a module that is added or removed needs no change here.
# Every target visits all the modules and fails at the end if any of them
# failed, so one run shows everything that is wrong.
#
# strictly is the exception: it walks the directory it is given, nested
# modules included, so it runs once, from the root.
#
# Written for GNU make 3.81, the version macOS ships.

GO            ?= go
GOLANGCI_LINT ?= golangci-lint
# strictly has no released version yet, so the default is a build of its
# repository checked out beside this one. It becomes an installed command once
# a version is available.
STRICTLY      ?= ../strictly/bin/strictly

# Output of strictly: human for a person, agent for a coding agent.
STRICTLY_FORMAT ?= human

ROOT    := $(CURDIR)
CONFIG  := $(ROOT)/.golangci.yml
MODULES := $(shell find . -name .git -prune -o -name testdata -prune -o -name go.mod -print | sed -e 's|/go\.mod$$||' | sort)

.DEFAULT_GOAL := help

.PHONY: help lint strictly fmt vet build test check install-githooks require-golangci-lint require-strictly

help: ## List the targets
	@awk -F ':.*## ' '/^[a-zA-Z_-]+:.*## / { printf "  %-18s %s\n", $$1, $$2 }' $(MAKEFILE_LIST)

lint: require-golangci-lint ## Run the linters and the formatting check in every module, then strictly; rewrites nothing
	@status=0; \
	for module in $(MODULES); do \
		echo "==> lint $$module"; \
		( cd "$$module" && $(GOLANGCI_LINT) run --config "$(CONFIG)" --allow-serial-runners ./... ) || status=1; \
		echo "==> format check $$module"; \
		( cd "$$module" && $(GOLANGCI_LINT) fmt --diff --config "$(CONFIG)" ) || status=1; \
	done; \
	$(MAKE) --no-print-directory strictly || status=1; \
	if [ $$status -ne 0 ]; then echo "lint: failed (a formatting difference is fixed by 'make fmt')" >&2; fi; \
	exit $$status

strictly: require-strictly ## Run the strictly design checker over the repository
	@echo "==> strictly ."
	@cd "$(ROOT)" && $(STRICTLY) check . --format=$(STRICTLY_FORMAT)

fmt: require-golangci-lint ## Rewrite the formatting of every module
	@status=0; \
	for module in $(MODULES); do \
		echo "==> fmt $$module"; \
		( cd "$$module" && $(GOLANGCI_LINT) fmt --config "$(CONFIG)" ) || status=1; \
	done; \
	exit $$status

vet: ## Run go vet in every module
	@status=0; \
	for module in $(MODULES); do \
		echo "==> vet $$module"; \
		( cd "$$module" && $(GO) vet ./... ) || status=1; \
	done; \
	exit $$status

build: ## Build every module
	@status=0; \
	for module in $(MODULES); do \
		echo "==> build $$module"; \
		( cd "$$module" && $(GO) build ./... ) || status=1; \
	done; \
	exit $$status

test: ## Run the tests of every module with the race detector
	@status=0; \
	for module in $(MODULES); do \
		echo "==> test $$module"; \
		( cd "$$module" && $(GO) test -race ./... ) || status=1; \
	done; \
	exit $$status

check: lint build test ## Run lint, build and test

install-githooks: ## Make git run the hooks of .githooks in this clone
	git config core.hooksPath .githooks

require-golangci-lint:
	@command -v $(GOLANGCI_LINT) >/dev/null 2>&1 || { \
		echo "$(GOLANGCI_LINT) not found: install golangci-lint v2 (https://golangci-lint.run/docs/welcome/install/) or set GOLANGCI_LINT" >&2; \
		exit 1; \
	}
	@$(GOLANGCI_LINT) version 2>/dev/null | grep -Eq 'version v?2\.' || { \
		echo "$(GOLANGCI_LINT) is not version 2: .golangci.yml needs golangci-lint v2" >&2; \
		exit 1; \
	}

require-strictly:
	@command -v $(STRICTLY) >/dev/null 2>&1 || { \
		echo "$(STRICTLY) not found: build strictly (https://github.com/diurnel/strictly) beside this repository or set STRICTLY" >&2; \
		exit 1; \
	}
