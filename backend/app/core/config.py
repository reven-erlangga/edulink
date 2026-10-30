"""Central settings (pydantic-settings). Env prefix: EDULINK_.

2 databases: tenant (client app data, RLS) + platform (internal team data).
Migration URLs connect as the `edulink` superuser; app runtime connects as
`edulink_api` (tenant, RLS-bound) / `edulink_portal` (platform).
"""
from functools import lru_cache

from pydantic_settings import BaseSettings, SettingsConfigDict


class Settings(BaseSettings):
    model_config = SettingsConfigDict(env_prefix="EDULINK_", env_file=".env", extra="ignore")

    env: str = "dev"

    # DEV default → layanan EnvKit di mesin ini:
    #   postgres  127.0.0.1:5432 (container `postgres`, postgres/postgres)
    #   redis     127.0.0.1:6379
    #   mailpit   127.0.0.1:8025
    # Kalau pakai docker-compose sendiri (production ke depan), override lewat env var.
    database_url_tenant: str = "postgresql+psycopg://edulink_api:edulink-api@127.0.0.1:5432/edulink_tenant"
    database_url_platform: str = "postgresql+psycopg://edulink_portal:edulink-portal@127.0.0.1:5432/edulink_platform"

    # Migrasi jalan sebagai owner (postgres) — bypass role utk platform staff path saja
    migration_url_tenant: str = "postgresql+psycopg://postgres:postgres@127.0.0.1:5432/edulink_tenant"
    migration_url_platform: str = "postgresql+psycopg://postgres:postgres@127.0.0.1:5432/edulink_platform"

    redis_url: str = "redis://127.0.0.1:6379/0"
    jwt_secret: str = "dev-only-change-me"
    jwt_access_ttl_min: int = 15
    jwt_refresh_ttl_days: int = 30


@lru_cache
def settings() -> Settings:
    return Settings()
