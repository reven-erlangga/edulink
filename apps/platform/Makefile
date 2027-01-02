ROOT := $(abspath ../..)
GO ?= go
RP_RUN := $(ROOT)/scripts/reportportal/run-go-tests.sh

.PHONY: test test-unit test-feature test-integration test-e2e test-report test-report-unit test-report-feature test-report-integration test-report-e2e build

test: test-unit test-feature

test-unit:
	$(GO) test -count=1 ./tests/unit/...

test-feature:
	$(GO) test -count=1 ./tests/feature/...

# Requires platform Postgres (:5438).
# Start it with: COMPOSE_PROFILES=platform docker compose up -d platform-postgres
test-integration:
	$(GO) test -tags integration -count=1 -v ./tests/integration

build:
	$(GO) build ./cmd/platform

test-report:
	RP_SERVICE=platform RP_LAYER=all $(RP_RUN) apps/platform edulink-platform-all ./...

test-report-unit:
	RP_SERVICE=platform RP_LAYER=unit $(RP_RUN) apps/platform edulink-platform-unit ./tests/unit/...

test-report-feature:
	RP_SERVICE=platform RP_LAYER=feature $(RP_RUN) apps/platform edulink-platform-feature ./tests/feature/...

test-report-integration:
	RP_SERVICE=platform RP_LAYER=integration $(RP_RUN) apps/platform edulink-platform-integration -tags integration ./tests/integration

# Backwards-compatible alias
test-e2e: test-integration
test-report-integration test-report-e2e: test-report-integration
