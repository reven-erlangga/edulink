-- CBT service schema (exams, questions/options, attempts, answers, proctor events)
CREATE TABLE IF NOT EXISTS class_ref (
    id UUID PRIMARY KEY,
    org_id UUID NOT NULL,
    school_id UUID NOT NULL,
    name VARCHAR(200) NOT NULL
);
CREATE TABLE IF NOT EXISTS subject_ref (
    id UUID PRIMARY KEY,
    org_id UUID NOT NULL,
    name VARCHAR(200) NOT NULL
);
CREATE TABLE IF NOT EXISTS teach_ref (
    class_id UUID NOT NULL,
    teacher_id UUID NOT NULL,
    PRIMARY KEY (class_id, teacher_id)
);
CREATE TABLE IF NOT EXISTS student_ref (
    id UUID PRIMARY KEY,
    org_id UUID NOT NULL,
    school_id UUID NOT NULL,
    user_id UUID,
    full_name VARCHAR(200) NOT NULL,
    nis VARCHAR(60) NOT NULL
);
CREATE TABLE IF NOT EXISTS enroll_ref (
    id UUID PRIMARY KEY,
    org_id UUID NOT NULL,
    class_id UUID NOT NULL,
    student_id UUID NOT NULL,
    status VARCHAR(20) NOT NULL DEFAULT 'active'
);
CREATE INDEX IF NOT EXISTS ix_enroll_ref_class ON enroll_ref (org_id, class_id, status);
CREATE TABLE IF NOT EXISTS guard_ref (
    org_id UUID NOT NULL,
    student_id UUID NOT NULL,
    user_id UUID NOT NULL,
    PRIMARY KEY (org_id, student_id, user_id)
);

CREATE TABLE IF NOT EXISTS exam (
    id UUID PRIMARY KEY,
    org_id UUID NOT NULL,
    school_id UUID NOT NULL,
    class_id UUID NOT NULL,
    subject_id UUID,
    created_by UUID NOT NULL,
    title VARCHAR(200) NOT NULL,
    description TEXT,
    start_at TIMESTAMPTZ NOT NULL,
    end_at TIMESTAMPTZ NOT NULL,
    duration_minutes INTEGER NOT NULL CHECK (duration_minutes >= 1),
    shuffle_questions BOOLEAN NOT NULL DEFAULT FALSE,
    shuffle_options BOOLEAN NOT NULL DEFAULT FALSE,
    show_result BOOLEAN NOT NULL DEFAULT TRUE,
    proctoring_enabled BOOLEAN NOT NULL DEFAULT TRUE,
    tab_switch_detection BOOLEAN NOT NULL DEFAULT TRUE,
    fullscreen_required BOOLEAN NOT NULL DEFAULT FALSE,
    block_copy_paste BOOLEAN NOT NULL DEFAULT TRUE,
    max_violations INTEGER,
    status VARCHAR(20) NOT NULL DEFAULT 'draft' CHECK (status IN ('draft','published','closed')),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT ck_exam_window CHECK (end_at > start_at),
    CONSTRAINT ck_exam_violations CHECK (max_violations IS NULL OR max_violations >= 0)
);
CREATE INDEX IF NOT EXISTS ix_exam_org_class ON exam (org_id, class_id);
CREATE INDEX IF NOT EXISTS ix_exam_status_start ON exam (org_id, status, start_at);

CREATE TABLE IF NOT EXISTS ques (
    id UUID PRIMARY KEY,
    org_id UUID NOT NULL,
    school_id UUID NOT NULL,
    exam_id UUID NOT NULL REFERENCES exam(id) ON DELETE CASCADE,
    question_type VARCHAR(30) NOT NULL DEFAULT 'multiple_choice',
    prompt TEXT NOT NULL,
    points NUMERIC(8,2) NOT NULL CHECK (points > 0),
    position INTEGER NOT NULL DEFAULT 0,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS ix_ques_exam ON ques (exam_id, position);

CREATE TABLE IF NOT EXISTS opt (
    id UUID PRIMARY KEY,
    org_id UUID NOT NULL,
    school_id UUID NOT NULL,
    question_id UUID NOT NULL REFERENCES ques(id) ON DELETE CASCADE,
    label TEXT NOT NULL,
    is_correct BOOLEAN NOT NULL DEFAULT FALSE,
    position INTEGER NOT NULL DEFAULT 0
);
CREATE INDEX IF NOT EXISTS ix_opt_question ON opt (question_id, position);

CREATE TABLE IF NOT EXISTS att (
    id UUID PRIMARY KEY,
    org_id UUID NOT NULL,
    school_id UUID NOT NULL,
    exam_id UUID NOT NULL REFERENCES exam(id) ON DELETE CASCADE,
    student_id UUID NOT NULL,
    status VARCHAR(20) NOT NULL DEFAULT 'in_progress' CHECK (status IN ('in_progress','submitted','auto_submitted')),
    started_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    expires_at TIMESTAMPTZ NOT NULL,
    submitted_at TIMESTAMPTZ,
    score NUMERIC(8,2),
    max_score NUMERIC(8,2),
    violation_count INTEGER NOT NULL DEFAULT 0,
    last_seen_at TIMESTAMPTZ,
    submit_reason VARCHAR(40),
    question_order JSONB NOT NULL DEFAULT '[]'::jsonb,
    option_orders JSONB NOT NULL DEFAULT '{}'::jsonb,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT uq_att_exam_student UNIQUE (exam_id, student_id)
);
CREATE INDEX IF NOT EXISTS ix_att_org_exam ON att (org_id, exam_id, status);

CREATE TABLE IF NOT EXISTS ans (
    id UUID PRIMARY KEY,
    org_id UUID NOT NULL,
    school_id UUID NOT NULL,
    attempt_id UUID NOT NULL REFERENCES att(id) ON DELETE CASCADE,
    question_id UUID NOT NULL REFERENCES ques(id) ON DELETE CASCADE,
    option_id UUID REFERENCES opt(id) ON DELETE SET NULL,
    is_correct BOOLEAN,
    score NUMERIC(8,2),
    answered_at TIMESTAMPTZ,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT uq_ans_attempt_question UNIQUE (attempt_id, question_id)
);
CREATE INDEX IF NOT EXISTS ix_ans_attempt ON ans (attempt_id);

CREATE TABLE IF NOT EXISTS evt (
    id UUID PRIMARY KEY,
    org_id UUID NOT NULL,
    school_id UUID NOT NULL,
    attempt_id UUID NOT NULL REFERENCES att(id) ON DELETE CASCADE,
    event_type VARCHAR(40) NOT NULL,
    counted BOOLEAN NOT NULL DEFAULT FALSE,
    client_ts TIMESTAMPTZ,
    question_id UUID,
    event_details JSONB NOT NULL DEFAULT '{}'::jsonb,
    occurred_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS ix_evt_attempt ON evt (attempt_id, occurred_at);
