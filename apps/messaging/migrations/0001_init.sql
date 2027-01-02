-- Messaging service schema: notifications + announcements.
CREATE TABLE IF NOT EXISTS notif (
    id UUID PRIMARY KEY,
    org_id UUID NOT NULL,
    school_id UUID,
    user_id UUID NOT NULL,
    title VARCHAR(200) NOT NULL,
    body TEXT NOT NULL,
    category VARCHAR(40) NOT NULL DEFAULT 'general',
    link VARCHAR(400),
    is_read BOOLEAN NOT NULL DEFAULT FALSE,
    read_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS ix_notif_org_user_created ON notif (org_id, user_id, created_at DESC);
CREATE INDEX IF NOT EXISTS ix_notif_org_user_unread ON notif (org_id, user_id) WHERE is_read = FALSE;

CREATE TABLE IF NOT EXISTS ann (
    id UUID PRIMARY KEY,
    org_id UUID NOT NULL,
    school_id UUID,
    class_id UUID,
    author_id UUID NOT NULL,
    title VARCHAR(200) NOT NULL,
    body TEXT NOT NULL,
    audience VARCHAR(30) NOT NULL DEFAULT 'all',
    is_pinned BOOLEAN NOT NULL DEFAULT FALSE,
    published_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT ck_ann_audience CHECK (audience IN ('foundation','school_admin','staff','student','parent','teacher','all'))
);
CREATE INDEX IF NOT EXISTS ix_ann_org_published ON ann (org_id, is_pinned DESC, published_at DESC);
CREATE INDEX IF NOT EXISTS ix_ann_school_class ON ann (school_id, class_id);
