CREATE TABLE IF NOT EXISTS bill_types (
    id UUID PRIMARY KEY,
    org_id UUID NOT NULL,
    school_id UUID NOT NULL,
    code VARCHAR(40) NOT NULL,
    name VARCHAR(150) NOT NULL,
    default_amount INTEGER NOT NULL CHECK (default_amount >= 0),
    frequency VARCHAR(20) NOT NULL DEFAULT 'monthly',
    is_active BOOLEAN NOT NULL DEFAULT TRUE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT uq_bill_types_school_code UNIQUE (school_id, code)
);

CREATE TABLE IF NOT EXISTS bills (
    id UUID PRIMARY KEY,
    org_id UUID NOT NULL,
    school_id UUID NOT NULL,
    student_id UUID NOT NULL,
    bill_type_id UUID NOT NULL REFERENCES bill_types(id),
    title VARCHAR(200) NOT NULL,
    amount INTEGER NOT NULL,
    discount_amount INTEGER NOT NULL DEFAULT 0,
    credit_applied INTEGER NOT NULL DEFAULT 0,
    paid_amount INTEGER NOT NULL DEFAULT 0,
    due_date DATE NOT NULL,
    period_month VARCHAR(7),
    status VARCHAR(20) NOT NULL DEFAULT 'unpaid',
    void_reason VARCHAR(255),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT ck_bills_status CHECK (status IN ('unpaid','partial','paid','void'))
);
CREATE UNIQUE INDEX IF NOT EXISTS uq_bill_period
    ON bills (school_id, bill_type_id, student_id, period_month)
    WHERE period_month IS NOT NULL;
CREATE INDEX IF NOT EXISTS ix_bills_org_school_status ON bills (org_id, school_id, status);
CREATE INDEX IF NOT EXISTS ix_bills_student ON bills (org_id, student_id);

CREATE TABLE IF NOT EXISTS payments (
    id UUID PRIMARY KEY,
    org_id UUID NOT NULL,
    school_id UUID NOT NULL,
    student_bill_id UUID NOT NULL REFERENCES bills(id),
    student_id UUID NOT NULL,
    amount INTEGER NOT NULL CHECK (amount > 0),
    method VARCHAR(30) NOT NULL DEFAULT 'transfer',
    reference_no VARCHAR(100),
    status VARCHAR(20) NOT NULL DEFAULT 'pending',
    verified_by UUID,
    verified_at TIMESTAMPTZ,
    paid_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    notes TEXT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT ck_payments_status CHECK (status IN ('pending','verified','rejected'))
);
CREATE INDEX IF NOT EXISTS ix_payments_bill ON payments (org_id, student_bill_id);
CREATE INDEX IF NOT EXISTS ix_payments_org_status ON payments (org_id, status);

CREATE TABLE IF NOT EXISTS bulk_runs (
    id UUID PRIMARY KEY,
    org_id UUID NOT NULL,
    idempotency_key VARCHAR(200) NOT NULL UNIQUE,
    school_id UUID NOT NULL,
    bill_type_id UUID NOT NULL,
    title VARCHAR(200) NOT NULL,
    due_date DATE NOT NULL,
    period_month VARCHAR(7),
    total INTEGER NOT NULL DEFAULT 0,
    created_count INTEGER NOT NULL DEFAULT 0,
    skipped_count INTEGER NOT NULL DEFAULT 0,
    status VARCHAR(20) NOT NULL DEFAULT 'completed',
    created_by UUID,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS gateway_credentials (
    id UUID PRIMARY KEY,
    org_id UUID NOT NULL,
    provider VARCHAR(30) NOT NULL DEFAULT 'midtrans',
    environment VARCHAR(20) NOT NULL DEFAULT 'sandbox',
    merchant_id VARCHAR(120),
    client_key VARCHAR(255),
    server_key_ciphertext TEXT NOT NULL,
    is_active BOOLEAN NOT NULL DEFAULT FALSE,
    verified_at TIMESTAMPTZ,
    last_error TEXT,
    created_by UUID,
    updated_by UUID,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT uq_gateway_org_provider UNIQUE (org_id, provider),
    CONSTRAINT ck_gateway_env CHECK (environment IN ('sandbox','production'))
);

CREATE TABLE IF NOT EXISTS gateway_transactions (
    id UUID PRIMARY KEY,
    org_id UUID NOT NULL,
    school_id UUID NOT NULL,
    student_bill_id UUID NOT NULL REFERENCES bills(id),
    provider VARCHAR(30) NOT NULL DEFAULT 'midtrans',
    environment VARCHAR(20) NOT NULL DEFAULT 'sandbox',
    order_id VARCHAR(140) NOT NULL UNIQUE,
    gross_amount INTEGER NOT NULL,
    snap_token TEXT,
    redirect_url TEXT,
    status VARCHAR(20) NOT NULL DEFAULT 'pending',
    provider_status VARCHAR(30),
    payment_id UUID,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
ALTER TABLE gateway_transactions ADD COLUMN IF NOT EXISTS provider_status VARCHAR(30);
ALTER TABLE gateway_transactions ADD COLUMN IF NOT EXISTS payment_id UUID;
CREATE INDEX IF NOT EXISTS ix_gateway_txn_bill ON gateway_transactions (org_id, student_bill_id);

-- Read-model projections of student/guardian/enrollment data owned by S4/S2.
-- Finance never writes these through the business API; external sync keeps
-- them fresh and all finance queries remain org/school scoped.
CREATE TABLE IF NOT EXISTS student_refs (
    id UUID PRIMARY KEY,
    org_id UUID NOT NULL,
    school_id UUID NOT NULL,
    nis VARCHAR(40) NOT NULL,
    full_name VARCHAR(150) NOT NULL,
    user_id UUID,
    deleted_at TIMESTAMPTZ
);
CREATE INDEX IF NOT EXISTS ix_student_refs_school ON student_refs (org_id, school_id);

CREATE TABLE IF NOT EXISTS enrollment_refs (
    id UUID PRIMARY KEY,
    org_id UUID NOT NULL,
    school_id UUID NOT NULL,
    student_id UUID NOT NULL REFERENCES student_refs(id),
    status VARCHAR(20) NOT NULL DEFAULT 'active',
    enrolled_at DATE
);
CREATE INDEX IF NOT EXISTS ix_enrollment_refs_student ON enrollment_refs (org_id, student_id, status);

CREATE TABLE IF NOT EXISTS guardian_refs (
    id UUID PRIMARY KEY,
    org_id UUID NOT NULL,
    student_id UUID NOT NULL REFERENCES student_refs(id),
    user_id UUID NOT NULL
);
CREATE INDEX IF NOT EXISTS ix_guardian_refs_user ON guardian_refs (org_id, user_id);
