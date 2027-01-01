ROOT := $(abspath ../..)
GO ?= go
RP_RUN := $(ROOT)/scripts/reportportal/run-go-tests.sh

.PHONY: test test-unit test-feature test-e2e test-report test-report-unit test-report-feature test-report-e2e build

test: test-unit test-feature

test-unit:
	$(GO) test -count=1 ./internal/conf/... ./internal/shared/... ./internal/feature/auth/biz/... ./internal/feature/auth/data/...

test-feature:
	$(GO) test -count=1 ./internal/feature/auth/service/...

# Requires real Hydra (:4444/:4445), Plunk (:8092) + Mailpit (:8026), and auth Postgres (:5437).
# Start them with: COMPOSE_PROFILES=sso,email docker compose up -d
test-e2e:
	$(GO) test -tags e2e -count=1 -v ./tests/e2e

build:
	$(GO) build ./cmd/auth ./cmd/hydra-register

test-report:
	RP_SERVICE=auth RP_LAYER=all $(RP_RUN) apps/auth edulink-auth-all ./...

test-report-unit:
	RP_SERVICE=auth RP_LAYER=unit $(RP_RUN) apps/auth edulink-auth-unit ./internal/conf/... ./internal/shared/... ./internal/feature/auth/biz/... ./internal/feature/auth/data/...

test-report-feature:
	RP_SERVICE=auth RP_LAYER=feature $(RP_RUN) apps/auth edulink-auth-feature ./internal/feature/auth/service/...

test-report-e2e:
	RP_SERVICE=auth RP_LAYER=e2e $(RP_RUN) apps/auth edulink-auth-e2e -tags e2e ./tests/e2e
