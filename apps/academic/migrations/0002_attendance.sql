-- Attendance feature (migrated from backend/app/features/attendance).
-- One-syllable tables: ses (sessions), att (records), chk (check-ins),
-- afile (attachments), ahist (history), sync (offline sync logs),
-- roll (class roster read-model synced from SIS/platform).

ALTER TABLE cls ADD COLUMN IF NOT EXISTS room_name TEXT;
ALTER TABLE cls ADD COLUMN IF NOT EXISTS latitude DOUBLE PRECISION;
ALTER TABLE cls ADD COLUMN IF NOT EXISTS longitude DOUBLE PRECISION;
ALTER TABLE cls ADD COLUMN IF NOT EXISTS geofence_radius_m INTEGER;

CREATE TABLE IF NOT EXISTS roll (
    id UUID PRIMARY KEY,
    org_id UUID NOT NULL,
    school_id UUID NOT NULL,
    class_id UUID NOT NULL REFERENCES cls(id) ON DELETE CASCADE,
    student_id UUID NOT NULL,
    nis TEXT NOT NULL DEFAULT '',
    full_name TEXT NOT NULL DEFAULT 'Siswa',
    user_id UUID,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (class_id, student_id)
);
CREATE INDEX IF NOT EXISTS ix_roll_class ON roll (org_id, class_id);
CREATE INDEX IF NOT EXISTS ix_roll_student ON roll (org_id, student_id);

CREATE TABLE IF NOT EXISTS ses (
    id UUID PRIMARY KEY,
    org_id UUID NOT NULL,
    school_id UUID NOT NULL,
    class_id UUID NOT NULL REFERENCES cls(id) ON DELETE CASCADE,
    subject_id UUID REFERENCES subj(id) ON DELETE SET NULL,
    session_date DATE NOT NULL,
    recorded_by UUID,
    status TEXT NOT NULL DEFAULT 'draft' CHECK (status IN ('draft', 'submitted', 'closed')),
    checkin_enabled BOOLEAN NOT NULL DEFAULT FALSE,
    checkin_mode TEXT NOT NULL DEFAULT 'manual' CHECK (checkin_mode IN ('manual', 'qr', 'push', 'both')),
    checkin_deadline TIMESTAMPTZ,
    opened_at TIMESTAMPTZ,
    opened_by UUID,
    closed_at TIMESTAMPTZ,
    qr_secret TEXT,
    qr_rotation_seconds INTEGER,
    geo_lat DOUBLE PRECISION,
    geo_lng DOUBLE PRECISION,
    geo_radius_m INTEGER,
    timetable_slot_id UUID REFERENCES slot(id) ON DELETE SET NULL,
    period_start_at TIMESTAMPTZ,
    period_end_at TIMESTAMPTZ,
    submitted_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX IF NOT EXISTS uq_ses_identity ON ses (
    org_id, class_id, session_date,
    COALESCE(subject_id, '00000000-0000-0000-0000-000000000000'::uuid),
    COALESCE(timetable_slot_id, '00000000-0000-0000-0000-000000000000'::uuid)
);
CREATE INDEX IF NOT EXISTS ix_ses_class_date ON ses (class_id, session_date DESC);
CREATE INDEX IF NOT EXISTS ix_ses_school ON ses (org_id, school_id, session_date DESC);
CREATE INDEX IF NOT EXISTS ix_ses_slot ON ses (timetable_slot_id);

CREATE TABLE IF NOT EXISTS att (
    id UUID PRIMARY KEY,
    org_id UUID NOT NULL,
    school_id UUID NOT NULL,
    session_id UUID NOT NULL REFERENCES ses(id) ON DELETE CASCADE,
    student_id UUID NOT NULL,
    status TEXT NOT NULL CHECK (status IN ('hadir', 'terlambat', 'sakit', 'izin', 'alpa')),
    note TEXT,
    source TEXT NOT NULL DEFAULT 'manual' CHECK (source IN ('manual', 'qr', 'push', 'voice', 'system')),
    arrived_at TIMESTAMPTZ,
    edited_by UUID,
    edited_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (session_id, student_id)
);
CREATE INDEX IF NOT EXISTS ix_att_session ON att (org_id, session_id, created_at);
CREATE INDEX IF NOT EXISTS ix_att_student ON att (org_id, student_id, created_at DESC);

CREATE TABLE IF NOT EXISTS chk (
    id UUID PRIMARY KEY,
    org_id UUID NOT NULL,
    school_id UUID NOT NULL,
    session_id UUID NOT NULL REFERENCES ses(id) ON DELETE CASCADE,
    student_id UUID NOT NULL,
    method TEXT NOT NULL DEFAULT 'qr' CHECK (method IN ('qr', 'push')),
    status TEXT NOT NULL CHECK (status IN ('hadir', 'terlambat')),
    geo_ok BOOLEAN NOT NULL DEFAULT TRUE,
    distance_m INTEGER,
    accuracy_m INTEGER,
    checked_in_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (session_id, student_id)
);
CREATE INDEX IF NOT EXISTS ix_chk_session ON chk (org_id, session_id);
CREATE INDEX IF NOT EXISTS ix_chk_student ON chk (org_id, student_id);

CREATE TABLE IF NOT EXISTS afile (
    id UUID PRIMARY KEY,
    org_id UUID NOT NULL,
    school_id UUID NOT NULL,
    record_id UUID NOT NULL REFERENCES att(id) ON DELETE CASCADE,
    storage_key TEXT NOT NULL,
    file_name TEXT NOT NULL DEFAULT 'lampiran',
    mime_type TEXT NOT NULL DEFAULT 'application/octet-stream',
    size_bytes BIGINT,
    uploaded_by UUID,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    deleted_at TIMESTAMPTZ
);
CREATE INDEX IF NOT EXISTS ix_afile_record ON afile (org_id, record_id) WHERE deleted_at IS NULL;

CREATE TABLE IF NOT EXISTS ahist (
    id UUID PRIMARY KEY,
    org_id UUID NOT NULL,
    school_id UUID NOT NULL,
    model_type TEXT NOT NULL,
    model_id UUID NOT NULL,
    action TEXT NOT NULL CHECK (action IN ('created', 'updated', 'deleted')),
    changes JSONB NOT NULL DEFAULT '{}'::jsonb,
    meta JSONB NOT NULL DEFAULT '{}'::jsonb,
    actor_user_id UUID,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS ix_ahist_model ON ahist (org_id, model_type, model_id, created_at);

CREATE TABLE IF NOT EXISTS sync (
    id UUID PRIMARY KEY,
    org_id UUID NOT NULL,
    school_id UUID NOT NULL,
    idempotency_key TEXT NOT NULL UNIQUE,
    user_id UUID,
    status TEXT NOT NULL DEFAULT 'applied',
    synced_count INTEGER NOT NULL DEFAULT 0,
    conflict_count INTEGER NOT NULL DEFAULT 0,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS ix_sync_org ON sync (org_id, school_id, created_at DESC);
