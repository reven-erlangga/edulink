CREATE TABLE IF NOT EXISTS assets (
    id UUID PRIMARY KEY,
    code TEXT NOT NULL UNIQUE,
    filename TEXT NOT NULL,
    media_kind TEXT NOT NULL CHECK (media_kind IN ('image', 'video', 'other')),
    content_type TEXT NOT NULL,
    storage_key TEXT NOT NULL,
    original_size_bytes BIGINT NOT NULL,
    size_bytes BIGINT NOT NULL,
    width INTEGER,
    height INTEGER,
    duration_seconds DOUBLE PRECISION,
    compressed BOOLEAN NOT NULL DEFAULT FALSE,
    created_at TIMESTAMPTZ NOT NULL,
    updated_at TIMESTAMPTZ NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_assets_created_at ON assets (created_at DESC);
