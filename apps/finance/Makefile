MVN ?= mvn
E2E_ENV := FINANCE_E2E_DB_URL="jdbc:postgresql://127.0.0.1:5441/edulink_finance" \
	FINANCE_E2E_DB_USER=finance FINANCE_E2E_DB_PASSWORD=finance

.PHONY: test test-unit test-feature test-integration test-e2e build

test:
	$(MVN) -q test

test-unit:
	$(MVN) -q test -Dtest='com.edulink.finance.unit.*Test'

test-feature:
	$(MVN) -q test -Dtest='com.edulink.finance.feature.*Test'

test-integration:
	$(E2E_ENV) $(MVN) -q test -Dtest='com.edulink.finance.integration.*Test'

test-e2e:
	$(E2E_ENV) $(MVN) -q test -Dtest='com.edulink.finance.e2e.*Test'

build:
	$(MVN) -q -DskipTests package
