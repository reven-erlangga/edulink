ROOT := $(abspath ../..)
GO ?= go
RP_RUN := $(ROOT)/scripts/reportportal/run-go-tests.sh

.PHONY: test test-unit test-feature test-integration test-e2e test-report build

test: test-unit test-feature

test-unit:
	$(GO) test -count=1 ./tests/unit/...

test-feature:
	$(GO) test -count=1 ./tests/feature/...

test-integration:
	$(GO) test -tags integration -count=1 -v ./tests/integration/...

test-e2e:
	$(GO) test -tags e2e -count=1 -v ./tests/e2e/...

build:
	$(GO) build ./cmd/messaging

test-report-unit:
	RP_SERVICE=messaging RP_LAYER=unit $(RP_RUN) apps/messaging edulink-messaging-unit ./tests/unit/...

test-report-feature:
	RP_SERVICE=messaging RP_LAYER=feature $(RP_RUN) apps/messaging edulink-messaging-feature ./tests/feature/...

test-report-e2e:
	RP_SERVICE=messaging RP_LAYER=e2e $(RP_RUN) apps/messaging edulink-messaging-e2e -tags e2e ./tests/e2e
