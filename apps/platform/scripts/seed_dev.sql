-- Dev-only seed data for the platform service. Never mount in production.
INSERT INTO users (id, email, full_name, phone, is_active)
VALUES
    ('00000000-0000-0000-0000-000000000201', 'admin@edulink.id', 'Platform Admin', NULL, TRUE),
    ('00000000-0000-0000-0000-000000000202', 'staff@edulink.id', 'Staff Demo', '081200000002', TRUE),
    ('00000000-0000-0000-0000-000000000203', 'student@edulink.id', 'Student Demo', NULL, TRUE),
    ('00000000-0000-0000-0000-000000000204', 'parent@edulink.id', 'Parent Demo', '081200000004', TRUE),
    -- Demo identity fixtures aligned with apps/auth seed (auth user ids 101-111)
    ('00000000-0000-0000-0000-000000000101', 'owner@demo.sch.id', 'Demo owner', NULL, TRUE),
    ('00000000-0000-0000-0000-000000000109', 'teacher@demo.sch.id', 'Demo teacher', NULL, TRUE),
    ('00000000-0000-0000-0000-000000000110', 'student@demo.sch.id', 'Demo student', NULL, TRUE),
    ('00000000-0000-0000-0000-000000000111', 'parent@demo.sch.id', 'Demo parent', NULL, TRUE)
ON CONFLICT DO NOTHING;

-- Keep platform role projection aligned with apps/auth demo identities.
UPDATE users SET roles = ARRAY['owner']::text[] WHERE id = '00000000-0000-0000-0000-000000000101';
UPDATE users SET roles = ARRAY['teacher']::text[] WHERE id = '00000000-0000-0000-0000-000000000109';
UPDATE users SET roles = ARRAY['student']::text[] WHERE id = '00000000-0000-0000-0000-000000000110';
UPDATE users SET roles = ARRAY['parent']::text[] WHERE id = '00000000-0000-0000-0000-000000000111';

INSERT INTO staff (id, user_id, nip, position, department, employment_status, joined_at, is_active)
VALUES
    ('00000000-0000-0000-0000-000000000302', '00000000-0000-0000-0000-000000000202', '198001012005011001',
     'Administrator', 'Tata Usaha', 'active', DATE '2020-07-01', TRUE)
ON CONFLICT DO NOTHING;

INSERT INTO students (id, user_id, nis, nisn, gender, birth_date, birth_place, entry_year, preferred_name, is_active)
VALUES
    ('00000000-0000-0000-0000-000000000303', '00000000-0000-0000-0000-000000000203', '20260001',
     '0012345678', 'L', DATE '2010-05-12', 'Bandung', '2026', 'Demo', TRUE)
ON CONFLICT DO NOTHING;

INSERT INTO parents (id, user_id, relationship, occupation, phone, is_active)
VALUES
    ('00000000-0000-0000-0000-000000000304', '00000000-0000-0000-0000-000000000204', 'guardian',
     'Wiraswasta', '081200000004', TRUE)
ON CONFLICT DO NOTHING;

INSERT INTO settings (id, key, name, description, value, type)
VALUES
    ('00000000-0000-0000-0000-000000000401', 'platform.name', 'Nama Platform',
     '{"id":"Nama platform yang ditampilkan","en":"Displayed platform name"}'::jsonb,
     '"EduLink"'::jsonb, 'string'),
    ('00000000-0000-0000-0000-000000000402', 'platform.maintenance', 'Mode Maintenance',
     '{"id":"Aktifkan mode pemeliharaan","en":"Enable maintenance mode"}'::jsonb,
     'false'::jsonb, 'bool'),
    ('00000000-0000-0000-0000-000000000403', 'portal.max_operators', 'Batas Operator Portal',
     '{"id":"Jumlah maksimum operator portal","en":"Maximum number of portal operators"}'::jsonb,
     '25'::jsonb, 'int')
ON CONFLICT DO NOTHING;

INSERT INTO tickets (id, ticket_number, subject, description, category, priority, status, created_by)
VALUES
    ('00000000-0000-0000-0000-000000000501', 'TKT-20270101-SEED', 'Contoh tiket',
     'Tiket contoh untuk pengembangan lokal.', 'technical', 'normal', 'open',
     '00000000-0000-0000-0000-000000000201')
ON CONFLICT DO NOTHING;
