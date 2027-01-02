ROOT := $(abspath ../..)
GO ?= go
RP_RUN := $(ROOT)/scripts/reportportal/run-go-tests.sh

.PHONY: test test-unit test-feature test-integration test-e2e test-report test-report-unit test-report-feature test-report-integration test-report-e2e build

test: test-unit test-feature

test-unit:
	$(GO) test -count=1 ./tests/unit/...

test-feature:
	$(GO) test -count=1 ./tests/feature/...

# Requires real Hydra (:4444/:4445), Plunk (:8092) + Mailpit (:8026), and auth Postgres (:5437).
# Start them with: COMPOSE_PROFILES=sso,email docker compose up -d
test-integration:
	$(GO) test -tags integration -count=1 -v ./tests/integration

build:
	$(GO) build ./cmd/auth ./cmd/hydra-register ./cmd/backfill

test-report:
	RP_SERVICE=auth RP_LAYER=all $(RP_RUN) apps/auth edulink-auth-all ./...

test-report-unit:
	RP_SERVICE=auth RP_LAYER=unit $(RP_RUN) apps/auth edulink-auth-unit ./tests/unit/...

test-report-feature:
	RP_SERVICE=auth RP_LAYER=feature $(RP_RUN) apps/auth edulink-auth-feature ./tests/feature/...

test-report-integration:
	RP_SERVICE=auth RP_LAYER=integration $(RP_RUN) apps/auth edulink-auth-integration -tags integration ./tests/integration

# Backwards-compatible alias
test-e2e: test-integration
test-report-integration test-report-e2e: test-report-integration
