# I CONFESS — developer entry points.
#
# The Go module lives in server/, not at the repository root, which is the
# single most common way a new contributor's first command fails. Every target
# here handles that, so `make test` works from a fresh clone with no setup.
#
# Tests require a live PostgreSQL. TEST_DATABASE_URL below is the default for a
# local container; override it on the command line for anything else. There is
# deliberately no fallback that skips the tests — see internal/db/dbtest.
#
# Redis is optional locally and provided by CI: with REDIS_ADDR set, the
# live pub/sub assertions in internal/cache run, and without it they skip with
# a message saying so. `docker compose -f server/docker-compose.yml up -d redis`
# gives you the same server CI uses.

SHELL := /bin/bash
GO    ?= go

export TEST_DATABASE_URL ?= host=127.0.0.1 port=5432 user=iconfess password=iconfess dbname=postgres sslmode=disable

SERVER  := server
LINT    := golangci-lint

.PHONY: help build test race vet lint lint-fix fmt fmt-check tidy verify clean \
	design design-check design-contrast routes mobile-check dart-symbols \
	bible-structure bible-registry bible-corpus bible-load r2-staging-check seed-users

PY ?= python3
DESIGN := design
MOBILE := apps/mobile
FLUTTER ?= flutter

help: ## Show this help
	@grep -hE '^[a-zA-Z0-9_-]+:.*?## ' $(MAKEFILE_LIST) | \
	  awk 'BEGIN {FS = ":.*?## "}; {printf "  \033[36m%-12s\033[0m %s\n", $$1, $$2}'

build: ## Compile every package
	cd $(SERVER) && $(GO) build ./...

test: ## Run the suite against PostgreSQL
	cd $(SERVER) && $(GO) test ./... -count=1

race: ## Run the suite with the race detector
	cd $(SERVER) && $(GO) test -race ./... -count=1

# Never a dependency of verify/test or a deploy step. See docs/R2-STAGING-PLAYBACK.md.
r2-staging-check: ## Check one synthetic object in an explicitly approved private R2 staging bucket
	cd $(SERVER) && $(GO) test -tags=r2staging -count=1 -timeout=2m -v -run '^TestPrivateR2StagingDelivery$$' ./internal/storage

vet: ## Run go vet
	cd $(SERVER) && $(GO) vet ./...

lint: ## Run golangci-lint
	cd $(SERVER) && $(LINT) run ./...

lint-fix: ## Run golangci-lint and apply fixes
	cd $(SERVER) && $(LINT) run --fix ./...

fmt: ## Format the Go source
	cd $(SERVER) && gofmt -w .

# `gofmt` missing is a failure, not an empty list. Without this, a shell that
# cannot find gofmt yields an empty `files`, the `-n` test is false, and the
# gate passes on a tree that is not formatted at all — which is how a
# contributor without Go on PATH gets a green `make verify` and CI goes red
# on their pull request.
fmt-check: ## Fail if anything is unformatted
	@command -v gofmt >/dev/null 2>&1 || { \
	  echo "fmt-check: gofmt is not on PATH; install the Go toolchain (go1.26+)."; exit 1; }
	@cd $(SERVER) && files=$$(gofmt -l .); \
	  if [ -n "$$files" ]; then echo "not gofmt-formatted:"; echo "$$files"; exit 1; fi

tidy: ## Tidy go.mod and go.sum
	cd $(SERVER) && $(GO) mod tidy

# The full local gate. This is what CI runs, so passing it here means the
# pull request will not fail there.
design: ## Regenerate Dart/CSS/TS from design/tokens.json
	$(PY) $(DESIGN)/generate.py

design-check: ## Fail if generated design code is stale, section 12 or the IA is violated
	$(PY) $(DESIGN)/generate.py --check
	$(PY) $(DESIGN)/test_design.py
	$(PY) $(DESIGN)/test_ia.py

design-contrast: ## Report WCAG contrast for every text pairing
	$(PY) $(DESIGN)/check_contrast.py

bible-structure: ## Regenerate web/lib/canon.json from the Go canon
	cd $(SERVER) && $(GO) run ./cmd/bible-structure ../web/lib/canon.json

bible-registry: ## Regenerate web/lib/versions.json from the Go translation registry
	cd $(SERVER) && $(GO) run ./cmd/bible-registry ../web/lib/versions.json

bible-corpus: ## Fetch the public-domain Bible corpus the dev fixture serves (writes /tmp, never committed)
	$(PY) scripts/dev-bible-corpus.py

# The Bible reader shows nothing until at least one translation is loaded: the
# repository ships the registry (which edition, licence, checksum), never the
# text. Run this once per environment, against that environment's database.
# Needs outbound HTTPS to api.github.com or raw.githubusercontent.com (open-bibles)
# and ebible.org (Yoruba, Igbo, Hausa, Kiswahili, French); refuses any file whose
# checksum differs. Empty BIBLE_ONLY loads all twenty registered versions.
BIBLE_SOURCES ?= /tmp/iconfess-bible
BIBLE_ONLY    ?=
bible-load: ## Fetch, verify and load the Bible translations (needs BIBLE_DSN)
	@test -n "$(BIBLE_DSN)" || { echo "bible-load: set BIBLE_DSN to the target database (migration role)"; exit 1; }
	cd $(SERVER) && $(GO) run ./cmd/bible-import fetch  -sources $(BIBLE_SOURCES) -only $(BIBLE_ONLY)
	cd $(SERVER) && $(GO) run ./cmd/bible-import verify -sources $(BIBLE_SOURCES) -only $(BIBLE_ONLY)
	cd $(SERVER) && $(GO) run ./cmd/bible-import load   -sources $(BIBLE_SOURCES) -only $(BIBLE_ONLY) -dsn "$(BIBLE_DSN)"

# Development and test only: the command refuses any other ENV. Passwords are
# generated per run (or taken from SEED_PASSWORD) and printed, never committed.
# Uses the API's own DATABASE_URL / JWT_SECRET, so run it with the same values.
# ARGS=-with-2fa also enrols an authenticator for every seeded admin;
# ARGS="-out .seed-logins.txt" saves the table to a git-ignored file.
SEED_ENV ?= development
seed-users: ## Create or reset dev logins: free, premium and one per admin role
	cd $(SERVER) && ENV="$(or $(ENV),$(SEED_ENV))" $(GO) run ./cmd/seed-users $(ARGS)

routes: ## Re-export the live route table to design/routes.json
	cd $(SERVER) && EXPORT_ROUTES=1 EXPORT_ROUTES_PATH=$(CURDIR)/$(DESIGN)/routes.json \
	  $(GO) test ./internal/api/ -run TestExportRouteTable -count=1

dart-symbols: ## Static symbol check for the Dart sources; runs without an SDK
	$(PY) scripts/check_dart_symbols.py

mobile-check: dart-symbols ## Analyse and test the Flutter app
	@if command -v $(FLUTTER) >/dev/null 2>&1; then \
		cd $(MOBILE) && $(FLUTTER) pub get && $(FLUTTER) analyze && $(FLUTTER) test; \
	else \
		echo "mobile-check: $(FLUTTER) is not on PATH; analyze/test are owed to CI."; \
		echo "mobile-check: the dart-symbols check above still ran and is not a skip."; \
	fi

verify: fmt-check design-check build vet lint test mobile-check ## Run everything CI runs
	@echo "verify: all checks passed"

clean: ## Remove build artifacts
	cd $(SERVER) && $(GO) clean ./...
