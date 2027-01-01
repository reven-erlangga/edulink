# EduLink — perintah dev (plans/06 Fase 0)
# DEV memakai layanan EnvKit (postgres 5432 · redis 6379 · mailpit 8025) — bukan compose.
# docker-compose.yml tetap ada untuk dockerization di kemudian hari.
PY = python3
VENV = .venv
PGCONTAINER = postgres   # nama container postgres milik EnvKit
# Optional Docker Compose profiles (comma-separated):
# observability,sso,gateway,workflow,translation
PROFILES ?=

.PHONY: venv up db-init seed seed-config migrate migrate-tenant migrate-platform seed-tolgee test dev clean \
	build build-prod report report-prod docker-up docker-down

venv: backend/bin/marker
backend/bin/marker: backend/pyproject.toml
	$(PY) -m venv $(VENV)
	$(VENV)/bin/pip install -q --upgrade pip
	$(VENV)/bin/pip install -q -e "backend[dev]"
	@touch $@

up: venv db-init migrate seed-config seed seed-platform
	@echo "OK — make dev (:8100), URL API /graphql · /admin/graphql"

db-init:
	$(VENV)/bin/python backend/scripts/db_init.py

migrate: migrate-tenant migrate-platform

migrate-tenant:
	$(VENV)/bin/python -m alembic -c backend/migrations/alembic-tenant.ini upgrade head

migrate-platform:
	$(VENV)/bin/python -m alembic -c backend/migrations/alembic-platform.ini upgrade head

template:
	cd backend && ../$(VENV)/bin/python scripts/create_template.py

migrate-t-db:  # usage: make migrate-t-db db=edulink_org_yadika
	cd backend && EDULINK_MIGRATION_URL_TENANT_BELEK=1 ../$(VENV)/bin/python scripts/migrate_tenant_db.py $(db)

seed:
	cd backend && ../$(VENV)/bin/python scripts/seed.py

seed-config:
	cd backend && ../$(VENV)/bin/python scripts/seed_config.py

seed-platform:
	cd backend && ../$(VENV)/bin/python scripts/seed_platform.py

test:
	cd backend && ../$(VENV)/bin/python -m pytest -q

db-test:
	cd backend && EDULINK_DB_TESTS=1 ../$(VENV)/bin/python -m pytest -q

dev:
	cd backend && ../$(VENV)/bin/uvicorn app.main:app --reload --port 8100

clean:
	rm -rf $(VENV)

# ── Docker stack (DopBase + observability + dashboard) ──────────────────────

build:
	docker compose build backend client portal
	COMPOSE_PROFILES=$(PROFILES) docker compose up -d
	@$(PY) scripts/infra_report.py --env dev

build-prod:
	docker build -f backend/Dockerfile -t edulink-backend:prod .
	docker build -f frontend/client/Dockerfile -t edulink-client:prod .
	docker build -f portal/Dockerfile -t edulink-portal:prod .
	@$(PY) scripts/infra_report.py --env prod

report:
	@$(PY) scripts/infra_report.py --env dev

report-prod:
	@$(PY) scripts/infra_report.py --env prod

docker-up:
	COMPOSE_PROFILES=$(PROFILES) docker compose up -d

docker-down:
	COMPOSE_PROFILES=$(PROFILES) docker compose down --remove-orphans

# Seed project Tolgee edulink-teacher (jalankan saat layanan Tolgee :8085 menyala)
seed-tolgee:
	$(VENV)/bin/python backend/scripts/seed_tolgee.py
