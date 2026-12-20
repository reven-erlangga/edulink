<?php

return [
    // URL admin postgres (owner/🗿 superuser dev) — menjalankan CREATE DATABASE dll
    'provisioning_admin_url' => env('PORTAL_DB_ADMIN_URL', 'postgresql://postgres:postgres@127.0.0.1:5432/postgres'),

    // Base URL koneksi runtime role `edulink_api` per tenant db
    'tenant_db_base_url' => env('PORTAL_TENANT_DB_BASE_URL', 'postgresql://edulink_api:edulink-api@127.0.0.1:5432'),

    // Nama DB template (schemas = alembic head; tanpa data operasional)
    'provisioning_template_db' => env('PROVISIONING_TEMPLATE_DB', 'edulink_tenant_template'),

    // FastAPI (backend) — PC-5: invalidasi cache tenant saat suspend/activate
    'fastapi_url' => env('PORTAL_PLATFORM_API_URL', 'http://localhost:8100'),
    'fastapi_admin_email' => env('PORTAL_PLATFORM_API_EMAIL', 'super@edulink.id'),
    'fastapi_admin_password' => env('PORTAL_PLATFORM_API_PASSWORD', 'platform-password'),

    // Alamat Temporal Server (gRPC frontend) untuk workflow registrasi client
    'temporal_address' => env('TEMPORAL_ADDRESS', 'localhost:7233'),
];
