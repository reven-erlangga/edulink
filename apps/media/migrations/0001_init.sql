-- Media service schema: learning video metadata + processing/HLS state.
-- Object binaries live in object storage (MinIO/S3 or dev memory/fs).
CREATE TABLE IF NOT EXISTS vid (
    id UUID PRIMARY KEY,
    org_id UUID NOT NULL,
    school_id UUID NOT NULL,
    class_id UUID NOT NULL,
    subject_id UUID,
    teacher_id UUID,
    subdomain TEXT NOT NULL DEFAULT 'demo',
    title VARCHAR(200) NOT NULL,
    description TEXT,
    original_filename VARCHAR(255),
    source_mime VARCHAR(100),
    source_key TEXT NOT NULL,
    status VARCHAR(20) NOT NULL DEFAULT 'processing'
        CHECK (status IN ('processing', 'ready', 'failed')),
    error_message TEXT,
    duration_seconds NUMERIC(10, 3),
    width INTEGER,
    height INTEGER,
    size_bytes BIGINT NOT NULL DEFAULT 0,
    hls_prefix TEXT,
    thumbnail_key TEXT,
    renditions JSONB NOT NULL DEFAULT '[]'::jsonb,
    segments_count INTEGER NOT NULL DEFAULT 0,
    segment_seconds INTEGER NOT NULL DEFAULT 6,
    processing_ms INTEGER,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS ix_vid_org_class ON vid (org_id, class_id, created_at DESC);
CREATE INDEX IF NOT EXISTS ix_vid_org_status ON vid (org_id, status);
CREATE INDEX IF NOT EXISTS ix_vid_public ON vid (subdomain, id);
