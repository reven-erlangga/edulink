-- Attendance absence excuses (student/parent submitted, teacher decided).
CREATE TABLE IF NOT EXISTS exc (
    id UUID PRIMARY KEY,
    org_id UUID NOT NULL,
    school_id UUID NOT NULL,
    session_id UUID NOT NULL REFERENCES ses(id) ON DELETE CASCADE,
    class_id UUID NOT NULL REFERENCES cls(id) ON DELETE CASCADE,
    student_id UUID NOT NULL,
    status TEXT NOT NULL CHECK (status IN ('izin', 'sakit')),
    note TEXT NOT NULL DEFAULT '',
    state TEXT NOT NULL DEFAULT 'pending' CHECK (state IN ('pending', 'approved', 'rejected')),
    submitted_by UUID,
    decided_by UUID,
    decided_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS ix_exc_class_state ON exc (org_id, class_id, state, created_at);
CREATE INDEX IF NOT EXISTS ix_exc_session_student ON exc (org_id, session_id, student_id);
