ROOT := $(abspath ../..)
GO ?= go
RP_RUN := $(ROOT)/scripts/reportportal/run-go-tests.sh

.PHONY: test test-unit test-feature test-integration test-e2e test-report test-report-unit test-report-feature test-report-integration test-report-e2e build

test: test-unit test-feature

test-unit:
	$(GO) test -count=1 ./tests/unit/...

test-feature:
	$(GO) test -count=1 ./tests/feature/...

test-integration:
	$(GO) test -tags integration -count=1 -v ./tests/integration/...

test-e2e: test-integration

build:
	$(GO) build ./cmd/messaging

test-report-unit:
	RP_SERVICE=messaging RP_LAYER=unit $(RP_RUN) apps/messaging edulink-messaging-unit ./tests/unit/...

test-report-feature:
	RP_SERVICE=messaging RP_LAYER=feature $(RP_RUN) apps/messaging edulink-messaging-feature ./tests/feature/...

test-report-integration:
	RP_SERVICE=messaging RP_LAYER=integration $(RP_RUN) apps/messaging edulink-messaging-integration -tags integration ./tests/integration/...

test-report-e2e: test-report-integration
