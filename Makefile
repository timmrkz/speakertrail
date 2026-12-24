# One command does everything:
#
#   make run        install what is missing, build the app and open it
#
# That is the whole of it for everyday work. On a Mac make installs Go and
# Node.js with Homebrew when they are missing, builds the interface and the
# app, puts them together as "Speaker Trail.app" and starts it. No Docker,
# no database: the app keeps what it knows in one file in
# ~/Library/Application Support/Speaker Trail.
#
# The rest, for when you want one part of it:
#
#   make            build the app, bin/Speaker Trail.app on a Mac
#   make llama      the llama-server the app carries, built from llama.cpp.
#                   make does it once by itself, on a Mac
#   make install    the same, copied to /Applications, to start it like
#                   any other app. Once is enough: from then on it updates
#                   itself, see docs/UPDATES.md
#   make update-key make the key builds are signed with, once, see
#                   docs/UPDATES.md
#   make test       all tests: lint, unit, interface and bridge-walks
#   make lint       gofmt, go vet and golangci-lint, see .golangci.yml
#   make unit       the Go tests, under the race detector
#   make interface  the interface type check
#   make bridge-walks  the walks: the interface driven in Chromium
#                   against the real Go side, with invented data
#   make check      what this machine has and still needs
#   make clean      remove what make built
#
# Details are in docs/BUILD.md.

SHELL := /bin/sh
.DEFAULT_GOAL := all

GO ?= go
NPM ?= npm
BIN := bin
APP := $(BIN)/Speaker Trail.app
EXE := $(BIN)/speakertrail-app
UNAME := $(shell uname -s)
# go.mod names Go to the patch. A Go here that is older fetches that one
# from Go's own server, checked against its public checksums, into the
# module cache. In CI the image brings it, and nothing is ever fetched.
GOTOOLCHAIN ?= $(if $(CI),local,auto)
export GOTOOLCHAIN

# What the build workflow says about a build of the app: its version, the
# channel it came from and the commit. A build made here leaves them empty,
# and follows no channel until one is picked on the Updates page. See
# docs/UPDATES.md.
BUILD_VERSION ?=
BUILD_CHANNEL ?=
BUILD_COMMIT ?=
# What the app is built with. -s -w leaves out the symbol table and the
# debug information, about 5 MB of what an update downloads. Nobody reads
# them from a build: a panic still names every function and line, from the
# table Go keeps to run. -buildvcs=false leaves out the commit Go stamps in
# by itself, so a build whose code did not change has the same bytes as
# the one before and an update can tell what it already has. A build still
# says its commit, in buildCommit. See docs/UPDATES.md.
SHIP_FLAGS := -trimpath -buildvcs=false
APP_LDFLAGS := -s -w -X main.buildVersion=$(BUILD_VERSION) -X main.buildChannel=$(BUILD_CHANNEL) -X main.buildCommit=$(BUILD_COMMIT)
# On a Mac every part of the app is built for the same oldest macOS, the
# one the bundle's Info.plist names. Without it clang builds the window's
# C for the macOS it runs on and Go links for 11.0, and the linker warns
# about every object file, as FrameFairy's build once did too.
MACOS_MIN := 13.0
ifeq ($(UNAME),Darwin)
export MACOSX_DEPLOYMENT_TARGET := $(MACOS_MIN)
export CGO_CFLAGS := -O2 -g -mmacosx-version-min=$(MACOS_MIN)
# -headerpad_max_install_names leaves room in the program's header for the
# paths carry-libs adds, where it looks for the speech library. Go
# leaves that room by itself only while it keeps the debug information,
# which the app no longer has, see APP_LDFLAGS. Without it
# install_name_tool has no room and the app cannot find its library, as
# FrameFairy found.
export CGO_LDFLAGS := -O2 -g -mmacosx-version-min=$(MACOS_MIN) -Wl,-headerpad_max_install_names
APP_LDFLAGS += -extldflags=-mmacosx-version-min=$(MACOS_MIN)
# The app is for Apple silicon, wherever it is built. The build workflow
# makes it on GitHub's Intel Mac, which comes in seconds, while its Apple
# silicon Macs kept a build waiting 5 to 15 minutes from 30 November 2026.
# Go builds for it with cgo on, which a build for a processor other than
# the Mac's own would turn off by itself, and CMake reads the processor
# for llama-server from the environment. On an Apple silicon Mac, Tim's,
# both are what they would be anyway. See docs/BUILD.md.
MAC_ARCH := arm64
APP_GOENV := GOARCH=$(MAC_ARCH) CGO_ENABLED=1
export CMAKE_OSX_ARCHITECTURES := $(MAC_ARCH)
endif
# The app's version, in its Info.plist. The build's own, with its channel
# and commit, is BUILD_VERSION.
VERSION := $(shell awk -F'"' '/^const appVersion = /{ print $$2; exit }' cmd/speakertrail-app/appfiles.go)

UI_SOURCES := $(shell find web/src web/public web/bindings -type f 2>/dev/null) web/index.html web/package.json \
	web/vite.config.ts web/tsconfig.json
UI_BUILT := web/dist/index.html
# The .txt is the update key's public half, built into the app, so a new
# key builds the app again.
GO_SOURCES := $(shell find cmd internal web -name '*.go' -o -name '*.csv' -o -name '*.txt' 2>/dev/null) go.mod go.sum

.PHONY: all app run install update-key tools toolchain llama test lint golangci-lint unit interface bridge-walks check clean help

help:
	@sed -n '1,30p' Makefile | sed 's/^# \{0,1\}//'

all: app

# What this machine is missing, installed. On a Mac that is Homebrew doing
# Go and Node.js. A build runner never installs: CI in the environment
# turns it off. Costs nothing when nothing is missing.
tools:
ifeq ($(CI),)
	@sh scripts/tools.sh
endif

toolchain: tools
	@$(GO) run ./cmd/speakertrail-release toolchain

# The interface's packages, exactly as locked.
web/node_modules/.package-lock.json: web/package-lock.json
	@echo "Installing the interface packages"
	@out=$$(cd web && $(NPM) ci --no-audit --no-fund --loglevel=error 2>&1) || { echo "$$out"; exit 1; }

# The interface, built into web/dist/, which Go embeds. Not in the
# repository, only web/dist/.keep is.
$(UI_BUILT): $(UI_SOURCES) web/node_modules/.package-lock.json
	@echo "Building the interface"
	@cd web && $(NPM) run --silent build -- --logLevel warn

# On a Mac the speech library goes beside the program, and the program is
# pointed at it rather than at the Go module cache, which is where cgo
# points it and which exists on no Mac but the one that built it. A build
# from GitHub's Mac, picked on the Updates page, would not start without
# it. See carry.go in cmd/speakertrail-release and docs/BUILD.md.
$(EXE): $(GO_SOURCES) $(UI_BUILT)
	@echo "Building the app"
	@$(APP_GOENV) $(GO) build $(SHIP_FLAGS) -ldflags "$(APP_LDFLAGS)" -o $@ ./cmd/speakertrail-app
ifeq ($(UNAME),Darwin)
	@$(GO) run ./cmd/speakertrail-release carry-libs $@ $(BIN)/lib
endif

# The llama-server that runs the language model, built from llama.cpp at
# the version scripts/build-llama.sh pins. It takes a few minutes, so it
# is built once into .build/llama and again only when that script
# changed, which the stamp beside it says by the script's checksum. A
# date would not do: a fresh checkout makes the script newer than the
# server the build workflow keeps in its cache. The sources it was built
# from go once it is built, about a gigabyte.
LLAMA_DIR := .build/llama
LLAMA := $(LLAMA_DIR)/bin/llama-server
llama:
	@want=$$(cksum scripts/build-llama.sh | cut -d' ' -f1); \
	if [ -x $(LLAMA) ] && [ "$$(cat $(LLAMA_DIR)/built 2>/dev/null)" = "$$want" ]; then exit 0; fi; \
	echo "Building llama-server from llama.cpp. Once, and it takes a few minutes"; \
	rm -rf .build/llama && sh scripts/build-llama.sh .build/llama && rm -rf .build/llama/work && \
	echo "$$want" >$(LLAMA_DIR)/built

# The app as the folder Finder draws as one icon. Only on a Mac: elsewhere
# the program in bin/ is the app. llama-server and its licence go beside
# the program, where the app looks for it, see internal/language.
ifeq ($(UNAME),Darwin)
app: toolchain llama $(EXE)
	@cp $(LLAMA) $(LLAMA_DIR)/bin/LICENSE-llama.cpp $(BIN)/
	@$(GO) run ./cmd/speakertrail-release bundle $(BIN) "$(VERSION)"
else
app: toolchain $(EXE)
	@echo "Ready: $(EXE)"
endif

# Started from inside the bundle rather than with open, so what the app
# says before its log is open stays in this terminal. macOS still reads the bundle's Info.plist, because it finds
# the bundle by walking up from the program.
run: app
ifeq ($(UNAME),Darwin)
	@"$(APP)/Contents/MacOS/speakertrail-app"
else
	@$(EXE)
endif

install: app
ifeq ($(UNAME),Darwin)
	@rm -rf "/Applications/Speaker Trail.app"
	@ditto "$(APP)" "/Applications/Speaker Trail.app"
	@echo "Installed /Applications/Speaker Trail.app"
else
	@echo "make install puts the Mac app in /Applications, and this is not a Mac."
endif

# The key builds are signed with, made once. It puts the private half on
# the clipboard, for GitHub's secrets and a password manager, and writes
# the public half into cmd/speakertrail-app/update-key.txt. See
# docs/UPDATES.md.
update-key: toolchain
	@$(GO) run ./cmd/speakertrail-release key

test: lint unit interface bridge-walks

# Everything that reads the Go code without running it, the same here and
# in CI: gofmt, go vet and the rules in .golangci.yml.
GOLANGCI_LINT_VERSION := 2.14.0
# In the CI image golangci-lint is there already, see docker/ci/Dockerfile
# and SPEAKERTRAIL_CI_TOOLS there. CI fetches none and fails on a version
# the image lacks, or on a job that runs outside the image, rather than
# fetch it. As in FrameFairy.
CITOOLS := $(SPEAKERTRAIL_CI_TOOLS)
GOLANGCI_LINT := $(or $(CITOOLS),$(BIN)/tools)/golangci-lint-$(GOLANGCI_LINT_VERSION)/golangci-lint
lint: toolchain golangci-lint
	@out=$$(gofmt -l $$(git ls-files '*.go')); [ -z "$$out" ] || { echo "gofmt -w these:"; echo "$$out"; exit 1; }
	@printf 'ok  \tgofmt\n'
	@$(GO) vet ./...
	@printf 'ok  \tgo vet\n'
	@out=$$($(GOLANGCI_LINT) run ./... 2>&1) || { echo "$$out"; exit 1; }
	@printf 'ok  \tgolangci-lint: our code logs into the app log, and no test waits on the clock\n'

# The release golangci-lint builds, checked against the SHA-256 below,
# taken from its checksums file once and kept here, so a release swapped
# on github.com, checksums and all, is refused. Raise them with
# GOLANGCI_LINT_VERSION, the linux-amd64 one as in docker/ci/Dockerfile.
# Not install.sh, which asks github.com's release page for the tag, a page
# a cloud session cannot reach. Fetched into bin/, the way Go fetches a
# module: it installs nothing on the machine. As in FrameFairy, but for
# the pinned sums.
GOLANGCI_LINT_SUMS := \
	a5667c1c3536be1740133213e1e822bfb8f0d98ea12903174d6d5f635e4ed68d=golangci-lint-2.14.0-darwin-amd64.tar.gz \
	5ef5f36a7147e91dc58ef9ef4d11bb7bad5ead0c76eb6c01327a73c641d1dcc3=golangci-lint-2.14.0-darwin-arm64.tar.gz \
	ab90aeb7b066f92a33415b638a50fe5344bbb75a0d32ad30cc248d88f81032ab=golangci-lint-2.14.0-linux-amd64.tar.gz \
	ee7ec5f3453d15ddf106fae5a4d6c71737712348a979d1fe9cd52ec7ea299bae=golangci-lint-2.14.0-linux-arm64.tar.gz
golangci-lint: $(GOLANGCI_LINT)
$(GOLANGCI_LINT):
	@if [ -n '$(CITOOLS)$(CI)' ]; then echo "golangci-lint $(GOLANGCI_LINT_VERSION) is not in the CI image, raise it in docker/ci/Dockerfile"; exit 1; fi
	@echo "Fetching golangci-lint $(GOLANGCI_LINT_VERSION)"
	@name=golangci-lint-$(GOLANGCI_LINT_VERSION)-$$(uname -s | tr A-Z a-z)-$$(uname -m | sed 's/x86_64/amd64/; s/aarch64/arm64/'); \
		url=https://github.com/golangci/golangci-lint/releases/download/v$(GOLANGCI_LINT_VERSION); \
		tmp=$$(mktemp -d); \
		(cd $$tmp && curl -sSfLO $$url/$$name.tar.gz && \
			printf '%s\n' $(GOLANGCI_LINT_SUMS) | sed 's/=/  /' | grep "  $$name.tar.gz$$" | shasum -a 256 -c - >/dev/null && \
			tar -xzf $$name.tar.gz) && mkdir -p $(@D) && mv $$tmp/$$name/golangci-lint $@; \
		status=$$?; rm -rf $$tmp; exit $$status

# The race detector is always on: runs ask several searches side by side,
# and a race there only shows on someone else's machine. Go's test cache
# is on, so a package whose code, and the files and environment its tests
# read, did not change is not tested again, see the testing skill. A
# package whose tests take longer than two minutes is stopped with every
# goroutine's stack, well inside the limit of CI's go job.
unit:
	@$(GO) test -race -timeout 2m ./...

interface: web/node_modules/.package-lock.json
	@out=$$(cd web && $(NPM) run --silent check 2>&1) || { echo "$$out"; exit 1; }
	@printf 'ok  \tinterface types\n'
	@out=$$(cd web && $(NPM) run --silent test 2>&1) || { echo "$$out"; exit 1; }
	@printf 'ok  \tinterface tests\n'
	@out=$$(cd web && $(NPM) run --silent lint 2>&1) || { echo "$$out"; exit 1; }
	@printf 'ok  \tthe walks wait on no clock, web/eslint.config.mjs\n'

# The walks drive the interface in Chromium against the real Go side,
# web/walks/bridge/, ported from FrameFairy: the bridge, TestBridge in
# cmd/speakertrail-app/bridge_test.go, serves the app's own routes to
# Chromium, over a home folder of invented people, with the interface
# built for it by web/bridge/vite.config.ts into web/node_modules/.bridge,
# in development mode so Svelte's checks stay in. Both are built once
# here, the test program under the race detector. Every file in
# web/walks/bridge/ is one, a new one runs by being there. Node's own
# test runner runs them side by side, each file in a process of its own
# with its own bridge and Chromium, as many at once as the machine has
# cores but one, in the order of their names, see web/walks/lib/bridge.mjs.
# A file that takes longer than WALK_LIMIT is stopped and fails, early
# enough that CI's bridge job can still upload what it kept before its own
# limit. The slowest file took 51 s in CI. A walk that fails or is stopped
# keeps its trace in .build/walk-traces, see web/walks/lib/walk.mjs.
# make bridge-walks WALKS=walks/bridge/look.mjs runs one file, and
# WALK_SHARD=1/2 the first of two halves, every other file by name, as
# CI's two bridge jobs do.
WALK_LIMIT := 90000
WALKS := walks/bridge/*.mjs
WALK_SHARD :=
bridge-walks: toolchain web/node_modules/.package-lock.json
	@cd web && NODE_ENV=development $(NPM) exec -- vite build --config bridge/vite.config.ts --logLevel error
	@$(GO) test -c -race -o $(BIN)/bridge.test ./cmd/speakertrail-app
	@cd web && SPEAKERTRAIL_BRIDGE_TEST=../$(BIN)/bridge.test SPEAKERTRAIL_BRIDGE_DIST=node_modules/.bridge node --test --test-reporter=spec --test-timeout=$(WALK_LIMIT) $(if $(WALK_SHARD),--test-shard=$(WALK_SHARD)) $(WALKS)

check:
	@$(GO) run ./cmd/speakertrail-release toolchain -all

clean:
	@rm -rf $(BIN) web/node_modules
	@find web/dist -mindepth 1 ! -name .keep -exec rm -rf {} + 2>/dev/null || true
	@echo "Removed bin/, web/node_modules/ and the built interface. The app's file stays"
