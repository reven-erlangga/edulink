PY ?= python3
PYTEST ?= $(PY) -m pytest
E2E_ENV := CBT_E2E_DATABASE_URL="postgresql://cbt:cbt@127.0.0.1:5442/edulink_cbt"

.PHONY: test test-unit test-feature test-integration test-e2e run

test:
	$(PYTEST) -q tests/unit tests/feature

test-unit:
	$(PYTEST) -q tests/unit

test-feature:
	$(PYTEST) -q tests/feature

test-integration:
	$(E2E_ENV) $(PYTEST) -q tests/integration

test-e2e:
	$(E2E_ENV) $(PYTEST) -q tests/e2e

run:
	$(PY) run.py
