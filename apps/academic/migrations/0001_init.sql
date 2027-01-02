-- EduLink Academic service schema.
-- One-syllable table names: curr, year, term, subj, cls, teach, slot,
-- exam, grade, card, task, work, mat, file, vid.
-- Every tenant-owned table carries org_id; student/user references are kept as
-- UUIDs without foreign keys because those aggregates are owned by the platform
-- service (or the legacy backend), and enrollment is intentionally not modeled.

CREATE TABLE IF NOT EXISTS curr (
    code TEXT PRIMARY KEY,
    name TEXT NOT NULL,
    description TEXT NOT NULL DEFAULT '',
    is_active BOOLEAN NOT NULL DEFAULT TRUE
);

CREATE TABLE IF NOT EXISTS year (
    id UUID PRIMARY KEY,
    org_id UUID NOT NULL,
    school_id UUID NOT NULL,
    name TEXT NOT NULL,
    is_active BOOLEAN NOT NULL DEFAULT FALSE,
    start_date DATE,
    end_date DATE,
    curriculum_code TEXT REFERENCES curr(code) ON DELETE SET NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX IF NOT EXISTS uq_year_school_name ON year (org_id, school_id, lower(name));
CREATE INDEX IF NOT EXISTS ix_year_school ON year (org_id, school_id);

CREATE TABLE IF NOT EXISTS term (
    id UUID PRIMARY KEY,
    org_id UUID NOT NULL,
    year_id UUID NOT NULL REFERENCES year(id) ON DELETE CASCADE,
    name TEXT NOT NULL,
    is_active BOOLEAN NOT NULL DEFAULT FALSE,
    start_date DATE,
    end_date DATE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX IF NOT EXISTS uq_term_year_name ON term (year_id, lower(name));
CREATE INDEX IF NOT EXISTS ix_term_year ON term (year_id);

CREATE TABLE IF NOT EXISTS subj (
    id UUID PRIMARY KEY,
    org_id UUID NOT NULL,
    code TEXT NOT NULL,
    name TEXT NOT NULL,
    is_active BOOLEAN NOT NULL DEFAULT TRUE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX IF NOT EXISTS uq_subj_org_code ON subj (org_id, lower(code));

CREATE TABLE IF NOT EXISTS cls (
    id UUID PRIMARY KEY,
    org_id UUID NOT NULL,
    school_id UUID NOT NULL,
    year_id UUID NOT NULL REFERENCES year(id) ON DELETE CASCADE,
    name TEXT NOT NULL,
    grade_level_id UUID,
    major_id UUID,
    homeroom_teacher_id UUID,
    capacity INTEGER NOT NULL CHECK (capacity > 0),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX IF NOT EXISTS uq_cls_year_name ON cls (school_id, year_id, lower(name));
CREATE INDEX IF NOT EXISTS ix_cls_school_year ON cls (org_id, school_id, year_id);

CREATE TABLE IF NOT EXISTS teach (
    id UUID PRIMARY KEY,
    org_id UUID NOT NULL,
    school_id UUID NOT NULL,
    class_id UUID NOT NULL REFERENCES cls(id) ON DELETE CASCADE,
    subject_id UUID NOT NULL REFERENCES subj(id) ON DELETE CASCADE,
    teacher_id UUID,
    weekly_hours INTEGER NOT NULL CHECK (weekly_hours > 0),
    passing_grade DOUBLE PRECISION NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (class_id, subject_id)
);
CREATE INDEX IF NOT EXISTS ix_teach_class ON teach (class_id);

CREATE TABLE IF NOT EXISTS slot (
    id UUID PRIMARY KEY,
    org_id UUID NOT NULL,
    school_id UUID NOT NULL,
    class_id UUID NOT NULL REFERENCES cls(id) ON DELETE CASCADE,
    subject_id UUID REFERENCES subj(id) ON DELETE SET NULL,
    teacher_id UUID,
    day_of_week INTEGER NOT NULL CHECK (day_of_week BETWEEN 0 AND 6),
    start_time TEXT NOT NULL,
    end_time TEXT NOT NULL,
    room TEXT NOT NULL DEFAULT '',
    semester_id UUID REFERENCES term(id) ON DELETE SET NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CHECK (end_time > start_time)
);
CREATE INDEX IF NOT EXISTS ix_slot_class_day ON slot (class_id, day_of_week);
CREATE INDEX IF NOT EXISTS ix_slot_teacher ON slot (org_id, teacher_id);

CREATE TABLE IF NOT EXISTS exam (
    id UUID PRIMARY KEY,
    org_id UUID NOT NULL,
    school_id UUID NOT NULL,
    class_id UUID NOT NULL REFERENCES cls(id) ON DELETE CASCADE,
    subject_id UUID REFERENCES subj(id) ON DELETE SET NULL,
    year_id UUID NOT NULL REFERENCES year(id) ON DELETE CASCADE,
    title TEXT NOT NULL,
    assessment_type TEXT NOT NULL DEFAULT 'uh',
    category TEXT NOT NULL DEFAULT 'daily'
        CHECK (category IN ('daily', 'midterm', 'final', 'remedial')),
    max_score DOUBLE PRECISION NOT NULL CHECK (max_score > 0 AND max_score <= 1000),
    assessment_date DATE,
    parent_assessment_id UUID REFERENCES exam(id) ON DELETE CASCADE,
    created_by UUID,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS ix_exam_class ON exam (class_id);
CREATE INDEX IF NOT EXISTS ix_exam_parent ON exam (parent_assessment_id);

CREATE TABLE IF NOT EXISTS grade (
    id UUID PRIMARY KEY,
    org_id UUID NOT NULL,
    exam_id UUID NOT NULL REFERENCES exam(id) ON DELETE CASCADE,
    student_id UUID NOT NULL,
    score DOUBLE PRECISION NOT NULL CHECK (score >= 0),
    comment TEXT NOT NULL DEFAULT '',
    graded_by UUID,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (exam_id, student_id)
);
CREATE INDEX IF NOT EXISTS ix_grade_student ON grade (org_id, student_id);

CREATE TABLE IF NOT EXISTS card (
    id UUID PRIMARY KEY,
    org_id UUID NOT NULL,
    school_id UUID NOT NULL,
    student_id UUID NOT NULL,
    year_id UUID NOT NULL REFERENCES year(id) ON DELETE CASCADE,
    status TEXT NOT NULL DEFAULT 'draft'
        CHECK (status IN ('draft', 'blocked', 'published')),
    final_average DOUBLE PRECISION,
    payload_json JSONB NOT NULL DEFAULT '{}'::jsonb,
    published_at TIMESTAMPTZ,
    published_by UUID,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS ix_card_student_year ON card (org_id, student_id, year_id);

CREATE TABLE IF NOT EXISTS task (
    id UUID PRIMARY KEY,
    org_id UUID NOT NULL,
    school_id UUID NOT NULL,
    class_id UUID NOT NULL REFERENCES cls(id) ON DELETE CASCADE,
    subject_id UUID REFERENCES subj(id) ON DELETE SET NULL,
    teacher_id UUID,
    title TEXT NOT NULL,
    description TEXT NOT NULL DEFAULT '',
    due_at TIMESTAMPTZ,
    max_score DOUBLE PRECISION NOT NULL CHECK (max_score > 0 AND max_score <= 1000),
    status TEXT NOT NULL DEFAULT 'published',
    attachment_url TEXT NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS ix_task_class ON task (class_id, created_at DESC);

CREATE TABLE IF NOT EXISTS work (
    id UUID PRIMARY KEY,
    org_id UUID NOT NULL,
    school_id UUID NOT NULL,
    task_id UUID NOT NULL REFERENCES task(id) ON DELETE CASCADE,
    student_id UUID NOT NULL,
    content TEXT NOT NULL DEFAULT '',
    attachment_url TEXT NOT NULL DEFAULT '',
    score DOUBLE PRECISION,
    feedback TEXT NOT NULL DEFAULT '',
    submitted_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    graded_at TIMESTAMPTZ,
    graded_by UUID,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (task_id, student_id)
);
CREATE INDEX IF NOT EXISTS ix_work_assignment ON work (org_id, task_id);
CREATE INDEX IF NOT EXISTS ix_work_student ON work (org_id, student_id);

CREATE TABLE IF NOT EXISTS vid (
    id UUID PRIMARY KEY,
    org_id UUID NOT NULL,
    school_id UUID NOT NULL,
    class_id UUID NOT NULL REFERENCES cls(id) ON DELETE CASCADE,
    subject_id UUID REFERENCES subj(id) ON DELETE SET NULL,
    teacher_id UUID,
    title TEXT NOT NULL,
    description TEXT NOT NULL DEFAULT '',
    original_filename TEXT NOT NULL DEFAULT '',
    source_mime TEXT NOT NULL DEFAULT '',
    source_key TEXT NOT NULL,
    status TEXT NOT NULL DEFAULT 'processing'
        CHECK (status IN ('processing', 'ready', 'failed')),
    error_message TEXT NOT NULL DEFAULT '',
    duration_seconds DOUBLE PRECISION,
    width INTEGER,
    height INTEGER,
    size_bytes BIGINT NOT NULL DEFAULT 0,
    hls_prefix TEXT NOT NULL DEFAULT '',
    thumbnail_key TEXT NOT NULL DEFAULT '',
    renditions JSONB NOT NULL DEFAULT '[]'::jsonb,
    segments_count INTEGER NOT NULL DEFAULT 0,
    segment_seconds INTEGER NOT NULL DEFAULT 6,
    processing_ms INTEGER,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS ix_vid_class ON vid (class_id, created_at DESC);
CREATE INDEX IF NOT EXISTS ix_vid_status ON vid (org_id, status);

CREATE TABLE IF NOT EXISTS mat (
    id UUID PRIMARY KEY,
    org_id UUID NOT NULL,
    school_id UUID NOT NULL,
    class_id UUID NOT NULL REFERENCES cls(id) ON DELETE CASCADE,
    subject_id UUID REFERENCES subj(id) ON DELETE SET NULL,
    teacher_id UUID,
    title TEXT NOT NULL,
    description TEXT NOT NULL DEFAULT '',
    url TEXT NOT NULL DEFAULT '',
    video_id UUID REFERENCES vid(id) ON DELETE SET NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS ix_mat_class ON mat (class_id, created_at DESC);

CREATE TABLE IF NOT EXISTS file (
    id UUID PRIMARY KEY,
    org_id UUID NOT NULL,
    school_id UUID NOT NULL,
    material_id UUID NOT NULL REFERENCES mat(id) ON DELETE CASCADE,
    key TEXT NOT NULL,
    name TEXT NOT NULL,
    mime TEXT NOT NULL,
    size_bytes BIGINT NOT NULL DEFAULT 0,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS ix_file_material ON file (material_id);
