<?php

return [
    // URL admin postgres (owner/🗿 superuser dev) — menjalankan CREATE DATABASE dll
    'provisioning_admin_url' => env('PORTAL_DB_ADMIN_URL', 'postgresql://postgres:postgres@127.0.0.1:5432/postgres'),

    // Base URL koneksi runtime role `edulink_api` per tenant db
    'tenant_db_base_url' => env('PORTAL_TENANT_DB_BASE_URL', 'postgresql://edulink_api:edulink-api@127.0.0.1:5432'),

    // Nama DB template (schemas = alembic head; tanpa data operasional)
    'provisioning_template_db' => env('PROVISIONING_TEMPLATE_DB', 'edulink_tenant_template'),
];
