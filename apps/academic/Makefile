ROOT := $(abspath ../..)
GO ?= go
RP_RUN := $(ROOT)/scripts/reportportal/run-go-tests.sh

.PHONY: test test-unit test-feature test-e2e test-report test-report-unit test-report-feature test-report-e2e build

test: test-unit test-feature

test-unit:
	$(GO) test -count=1 ./tests/unit/...

test-feature:
	$(GO) test -count=1 ./tests/feature/...

# Requires academic Postgres (:5439).
# Start it with: COMPOSE_PROFILES=academic docker compose up -d academic-postgres
test-e2e:
	$(GO) test -tags e2e -count=1 -v ./tests/e2e

build:
	$(GO) build ./cmd/academic

test-report:
	RP_SERVICE=academic RP_LAYER=all $(RP_RUN) apps/academic edulink-academic-all ./...

test-report-unit:
	RP_SERVICE=academic RP_LAYER=unit $(RP_RUN) apps/academic edulink-academic-unit ./tests/unit/...

test-report-feature:
	RP_SERVICE=academic RP_LAYER=feature $(RP_RUN) apps/academic edulink-academic-feature ./tests/feature/...

test-report-e2e:
	RP_SERVICE=academic RP_LAYER=e2e $(RP_RUN) apps/academic edulink-academic-e2e -tags e2e ./tests/e2e
