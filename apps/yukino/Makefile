.DEFAULT_GOAL := build

GO ?= go
GOFMT ?= gofmt
NODE ?= node
PNPM ?= pnpm
BUILD_DIR ?= dist
BUILD_FLAGS ?= -trimpath
LDFLAGS ?= -s -w
TEST_FLAGS ?=
BINARY = $(BUILD_DIR)/yukino$(if $(filter windows,$(shell $(GO) env GOOS)),.exe)
PLATFORMS := $(foreach os,darwin linux windows,$(os)-amd64 $(os)-arm64)
CROSS_TARGETS := $(addprefix build-,$(PLATFORMS))
BROWSER_SOURCE := ../../packages/yukino/src/remote/browser/dist
BROWSER_TARGET := remote/browser/dist
AIR := $(GO) run github.com/air-verse/air@v1.68.0 -c .air.toml

.PHONY: help sync-browser dev dev-android build build-all $(CROSS_TARGETS)
.PHONY: fmt fmt-check format-check race lint
.PHONY: test test-race test-scripts vet format check-format check check-scripts
.PHONY: check-terminal check-tools check-storage check-rpc generate-host-failures

help: ## List available targets
	@awk 'BEGIN {FS = ":.*## "} /^[a-z-]+:.*## / {printf "  %-25s %s\n", $$1, $$2}' $(MAKEFILE_LIST)
	@printf '\nIndividual builds: %s\n' "$(CROSS_TARGETS)"

sync-browser: ## Rebuild the shared browser and replace the embedded bundle
	$(PNPM) --dir ../.. build:browser
	@test -s "$(BROWSER_SOURCE)/index.html" || { echo "Missing browser build" >&2; exit 1; }
	@mkdir -p remote/browser
	@set -e; \
		stage="$$(mktemp -d remote/browser/.dist.XXXXXX)"; \
		trap 'rm -rf "$$stage"' EXIT HUP INT TERM; \
		cp -R "$(BROWSER_SOURCE)" "$$stage/dist"; \
		rm -rf "$(BROWSER_TARGET)"; \
		mv "$$stage/dist" "$(BROWSER_TARGET)"

BROWSER_DEP := $(filter sync-browser,$(MAKECMDGOALS))
ifeq ($(wildcard $(BROWSER_TARGET)/index.html),)
BROWSER_DEP := sync-browser
endif
dev dev-android build $(CROSS_TARGETS) test test-race vet: | $(BROWSER_DEP)

dev: ## Watch Go changes and restart the Remote server
	$(AIR)

dev-android: ## Watch Go changes and reinstall the Android debug app
	$(AIR) --tmp_dir=tmp/air-android \
		--build.cmd="$(PNPM) --dir ../../packages/mobile android --variant debug --no-bundler" \
		--build.full_bin="echo Android build installed. Select Start on this device."

build: ## Build the CLI for the current Go target
	@mkdir -p "$(BUILD_DIR)"
	$(GO) build $(BUILD_FLAGS) -ldflags "$(LDFLAGS)" -o "$(BINARY)" ./cmd/yukino

build-all: $(CROSS_TARGETS) ## Build all six OS and architecture combinations

$(CROSS_TARGETS): build-%:
	@mkdir -p "$(BUILD_DIR)/$*"
	GOOS=$(word 1,$(subst -, ,$*)) GOARCH=$(word 2,$(subst -, ,$*)) \
		$(GO) build $(BUILD_FLAGS) -ldflags "$(LDFLAGS)" -o "$(BUILD_DIR)/$*/yukino$(if $(filter windows-%,$*),.exe)" ./cmd/yukino

test: ## Run Go unit tests
	$(GO) test $(TEST_FLAGS) ./...

race: test-race
test-race: ## Run Go tests with the race detector (race)
	$(GO) test -race $(TEST_FLAGS) ./...

vet: ## Run go vet
	$(GO) vet ./...

fmt: format
format: ## Format Go sources (fmt)
	$(GO) fmt ./...

fmt-check format-check: check-format
check-format: ## Fail on unformatted Go files (format-check, fmt-check)
	@unformatted="$$( $(GOFMT) -l .)" || exit 1; \
	if [ -n "$$unformatted" ]; then printf '%s\n' "$$unformatted"; exit 1; fi

lint: check-format vet ## Check formatting and run go vet

check: export YUKINO_TS_INTEROP := 1
check: lint test-race check-scripts ## Run formatting, vet, race, interop and script checks

generate-host-failures: ## Refresh Remote failure fixtures
	TSX_TSCONFIG_PATH=../../packages/yukino/tsconfig.json $(NODE) --import tsx scripts/generate-host-failures.ts

test-scripts: ## Run TypeScript script tests in temporary repositories
	$(NODE) --test tests/*.test.ts

check-scripts: test-scripts ## Verify generated files, types and lint rules
	$(NODE) scripts/sync-generated.ts --check
	$(NODE) ../../node_modules/typescript/bin/tsc --project tsconfig.json
	$(NODE) ../../node_modules/eslint/bin/eslint.js --quiet scripts/*.ts tests/*.ts

check-terminal: build ## Exercise terminal contracts and the compiled CLI
	YUKINO_TS_INTEROP=1 $(GO) test -count=1 -v -run '^(TestTerminalContracts|TestDialogContracts)$$' ./internal/ui
	$(NODE) scripts/check-terminal.ts "$(BINARY)"

check-tools: ## Compare the tool contracts
	YUKINO_TS_INTEROP=1 $(GO) test -count=1 -v -run '^TestToolContracts$$' ./bootstrap ./internal/ui .

check-storage: ## Verify storage interoperability
	YUKINO_TS_INTEROP=1 $(GO) test -count=1 -run '^TestStorageInterop$$' ./tests

check-rpc: ## Verify RPC interoperability
	YUKINO_TS_INTEROP=1 $(GO) test -count=1 -v -run '^TestRPCInterop$$' ./tests
