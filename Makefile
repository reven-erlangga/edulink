# EduLink — perintah dev (plans/06)
# Backend FastAPI monolith dihapus (migrasi penuh ke apps/* microservices).
# DEV memakai layanan EnvKit (postgres 5432 · redis 6379 · mailpit 8025) — bukan compose.
PY = python3
# Optional Docker Compose profiles (comma-separated):
# observability,sso,gateway,workflow,translation
PROFILES ?=

.PHONY: build build-prod report report-prod docker-up docker-down clean

build:
	docker compose build client portal
	COMPOSE_PROFILES=$(PROFILES) docker compose up -d
	@$(PY) scripts/infra_report.py --env dev

build-prod:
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

clean:
	rm -rf .venv
