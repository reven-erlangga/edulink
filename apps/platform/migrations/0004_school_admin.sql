-- School Admin (S4 People + Operations) merged into the platform service.
-- Finance remains owned by apps/finance.
-- Tables: student_guardians, teachers, activation_codes, ppdb_applications,
-- staff_attendances, teacher_leaves, extracurriculars, staff_tasks.

CREATE TABLE IF NOT EXISTS student_guardians (
    student_id UUID NOT NULL REFERENCES students(id) ON DELETE CASCADE,
    guardian_id UUID NOT NULL REFERENCES parents(id) ON DELETE CASCADE,
    is_primary BOOLEAN NOT NULL DEFAULT FALSE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (student_id, guardian_id)
);
CREATE INDEX IF NOT EXISTS ix_student_guardians_guardian ON student_guardians (guardian_id);

CREATE TABLE IF NOT EXISTS teachers (
    id UUID PRIMARY KEY,
    user_id UUID NOT NULL UNIQUE REFERENCES users(id) ON DELETE CASCADE,
    nip TEXT,
    is_active BOOLEAN NOT NULL DEFAULT TRUE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX IF NOT EXISTS uq_teachers_nip ON teachers (nip) WHERE nip IS NOT NULL;

CREATE TABLE IF NOT EXISTS activation_codes (
    id UUID PRIMARY KEY,
    code TEXT NOT NULL UNIQUE,
    role TEXT NOT NULL,
    student_id UUID REFERENCES students(id) ON DELETE SET NULL,
    guardian_id UUID REFERENCES parents(id) ON DELETE SET NULL,
    status TEXT NOT NULL DEFAULT 'active'
        CHECK (status IN ('active', 'used', 'revoked', 'expired')),
    expires_at TIMESTAMPTZ,
    created_by UUID,
    used_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS ix_activation_codes_status ON activation_codes (status);

CREATE TABLE IF NOT EXISTS ppdb_applications (
    id UUID PRIMARY KEY,
    registration_no TEXT NOT NULL UNIQUE,
    full_name TEXT NOT NULL,
    nisn TEXT,
    parent_name TEXT NOT NULL,
    parent_phone TEXT NOT NULL,
    previous_school TEXT,
    target_grade TEXT,
    status TEXT NOT NULL DEFAULT 'submitted'
        CHECK (status IN ('submitted', 'verified', 'accepted', 'rejected', 'converted')),
    converted_student_id UUID REFERENCES students(id) ON DELETE SET NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS ix_ppdb_applications_status ON ppdb_applications (status);

CREATE TABLE IF NOT EXISTS staff_attendances (
    id UUID PRIMARY KEY,
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    attendance_date DATE NOT NULL,
    check_in_at TIMESTAMPTZ,
    check_out_at TIMESTAMPTZ,
    status TEXT NOT NULL DEFAULT 'present'
        CHECK (status IN ('present', 'late', 'absent', 'leave', 'sick')),
    notes TEXT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (user_id, attendance_date)
);
CREATE INDEX IF NOT EXISTS ix_staff_attendances_date ON staff_attendances (attendance_date DESC);

CREATE TABLE IF NOT EXISTS teacher_leaves (
    id UUID PRIMARY KEY,
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    start_date DATE NOT NULL,
    end_date DATE NOT NULL,
    leave_type TEXT NOT NULL DEFAULT 'izin',
    reason TEXT,
    substitute_teacher_id UUID REFERENCES teachers(id) ON DELETE SET NULL,
    status TEXT NOT NULL DEFAULT 'pending'
        CHECK (status IN ('pending', 'approved', 'rejected', 'cancelled')),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT ck_teacher_leaves_dates CHECK (end_date >= start_date)
);
CREATE INDEX IF NOT EXISTS ix_teacher_leaves_status ON teacher_leaves (status);

CREATE TABLE IF NOT EXISTS extracurriculars (
    id UUID PRIMARY KEY,
    name TEXT NOT NULL,
    coach_user_id UUID REFERENCES users(id) ON DELETE SET NULL,
    schedule TEXT,
    description TEXT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS staff_tasks (
    id UUID PRIMARY KEY,
    title TEXT NOT NULL,
    description TEXT,
    task_type TEXT NOT NULL DEFAULT 'general',
    assignee_user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    assigned_by UUID REFERENCES users(id) ON DELETE SET NULL,
    due_date DATE,
    status TEXT NOT NULL DEFAULT 'open'
        CHECK (status IN ('open', 'in_progress', 'done', 'cancelled')),
    completed_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS ix_staff_tasks_assignee_status ON staff_tasks (assignee_user_id, status);
