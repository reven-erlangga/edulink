# EduLink — perintah dev (plans/06 Fase 0)
# DEV memakai layanan EnvKit (postgres 5432 · redis 6379 · mailpit 8025) — bukan compose.
# docker-compose.yml tetap ada untuk dockerization di kemudian hari.
PY = python3
VENV = .venv
PGCONTAINER = postgres   # nama container postgres milik EnvKit

.PHONY: venv up db-init seed seed-config migrate migrate-tenant migrate-platform test dev clean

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
