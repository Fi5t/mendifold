SHELL := bash
.DEFAULT_GOAL := build
# Vite replaces frontend/dist while Go embeds it.
.NOTPARALLEL:

WAILS ?= wails
WAILS_VERSION := $(shell awk '$$2 == "github.com/wailsapp/wails/v2" {print $$3}' go.mod)
LINT_VERSION := v2.15.0
HOST := $(shell go env GOHOSTOS)
ARCH := $(shell go env GOHOSTARCH)
EXE := $(shell go env GOEXE)
ifneq ($(HOST),windows)
# Also find tools installed by "go install" outside the login shell's PATH.
GO_BIN := $(or $(shell go env GOBIN),$(shell go env GOPATH)/bin)
export PATH := $(PATH):$(GO_BIN)
endif
CLI := build/bin/cli/mendifold$(EXE)
ifeq ($(origin VERSION),undefined)
VERSION := $(shell git describe --tags --exact-match --match 'v[0-9]*' 2>/dev/null || echo dev)
endif
export VERSION
LDFLAGS := -s -w -X github.com/Fi5t/mendifold/internal/version.Version=$$VERSION

ifeq ($(HOST),linux)
WAILS_TAGS ?= -tags webkit2_41
endif
ifeq ($(HOST),darwin)
# Match the minimum for the Go toolchain used to publish macOS binaries.
desktop debug dev: export CGO_CFLAGS += -mmacosx-version-min=13.0
desktop debug dev: export CGO_LDFLAGS += -mmacosx-version-min=13.0
endif

.PHONY: help tools install-wails install-lint deps dev debug build desktop cli release package
.PHONY: frontend lint test race check clean version prepare-release release-notes

help:
	@printf '%s\n' \
	  'make tools       Install Wails and golangci-lint' \
	  'make dev         Start the Wails development server' \
	  'make debug       Build a debug desktop application' \
	  'make build       Build the desktop app and standalone CLI' \
	  'make desktop     Build only the desktop app' \
	  'make cli         Build only the CLI (Go only)' \
	  'make frontend    Build the production web assets' \
	  'make lint        Check Go lint, formatting and TypeScript' \
	  'make test        Run Go, frontend and release tooling tests' \
	  'make race        Run the Go race detector' \
	  'make check       Check modules, vet, lint, test and build web assets' \
	  'make release     Build optimized binaries (universal on macOS)' \
	  'make package     Archive release binaries in dist/' \
	  'make version     Print the build version' \
	  'make prepare-release VERSION=vX.Y.Z   Update changelog and native metadata' \
	  'make release-notes VERSION=vX.Y.Z     Validate and print release notes' \
	  'make clean       Remove generated binaries, archives and web assets'

tools: install-wails install-lint

install-wails:
	go install github.com/wailsapp/wails/v2/cmd/wails@$(WAILS_VERSION)

install-lint:
	go install github.com/golangci/golangci-lint/v2/cmd/golangci-lint@$(LINT_VERSION)

deps: frontend/node_modules/.installed

frontend/node_modules/.installed: frontend/package.json frontend/package-lock.json
	npm ci --prefix frontend
	touch $@

dev:
	$(WAILS) dev $(WAILS_TAGS)

debug:
	$(WAILS) build -debug -m -nosyncgomod $(WAILS_TAGS)

frontend: deps
	npm run build --prefix frontend

build: desktop cli

desktop:
	$(WAILS) build -m -nosyncgomod -trimpath $(WAILS_TAGS) $(PLATFORM) -ldflags "$(LDFLAGS)"

cli:
	mkdir -p build/bin/cli
	CGO_ENABLED=0 go build -trimpath -ldflags "$(LDFLAGS)" -o $(CLI) ./cmd/mendifold

ifeq ($(HOST),darwin)
release: PLATFORM := -platform darwin/universal
release: desktop
	mkdir -p build/bin/cli
	CGO_ENABLED=0 GOARCH=amd64 go build -trimpath -ldflags "$(LDFLAGS)" -o $(CLI)-amd64 ./cmd/mendifold
	CGO_ENABLED=0 GOARCH=arm64 go build -trimpath -ldflags "$(LDFLAGS)" -o $(CLI)-arm64 ./cmd/mendifold
	lipo -create $(CLI)-amd64 $(CLI)-arm64 -output $(CLI)
	for bin in $(CLI) build/bin/Mendifold.app/Contents/MacOS/Mendifold; do \
		archs=$$(lipo -archs "$$bin"); \
		[[ "$$archs" == *x86_64* && "$$archs" == *arm64* ]] || exit 1; \
	done
else
release: build
endif

package: release
	test "$$($(CLI) --version)" = "mendifold $$VERSION"
	mkdir -p dist
ifeq ($(HOST),darwin)
	ditto -c -k --keepParent build/bin/Mendifold.app "dist/Mendifold-$$VERSION-macos-universal.zip"
	zip -q "dist/Mendifold-$$VERSION-macos-universal.zip" LICENSE
	tar -czf "dist/mendifold-cli-$$VERSION-macos-universal.tar.gz" LICENSE -C build/bin/cli mendifold
else ifeq ($(HOST),windows)
	"$$WINDIR/System32/tar.exe" -acf "dist/Mendifold-$$VERSION-windows-$(ARCH).zip" LICENSE -C build/bin Mendifold.exe
	"$$WINDIR/System32/tar.exe" -acf "dist/mendifold-cli-$$VERSION-windows-$(ARCH).zip" LICENSE -C build/bin/cli mendifold.exe
else
	tar -czf "dist/Mendifold-$$VERSION-$(HOST)-$(ARCH).tar.gz" LICENSE -C build/bin Mendifold
	tar -czf "dist/mendifold-cli-$$VERSION-$(HOST)-$(ARCH).tar.gz" LICENSE -C build/bin/cli mendifold
endif

lint: deps
	golangci-lint run ./...
	npm run typecheck --prefix frontend

test: deps
	go test -count=1 ./...
	npm test --prefix frontend
	node --test scripts/release.test.mjs

race:
	go test -race -count=1 ./...

check: lint test frontend
	go mod tidy -diff
	go vet ./...

version:
	@echo "$$VERSION"

prepare-release:
	node scripts/release.mjs prepare "$$VERSION"

release-notes:
	@node scripts/release.mjs notes "$$VERSION"

clean:
	rm -rf build/bin dist frontend/dist
	mkdir -p frontend/dist
	touch frontend/dist/.gitkeep
