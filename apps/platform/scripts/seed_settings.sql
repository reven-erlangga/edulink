-- Default core school settings keys. Values start NULL and are filled in later.
-- Idempotent on key; safe to run on every foundation database.
INSERT INTO settings (id, module, key, name, description, value, type)
VALUES
    (
        '00000000-0000-0000-0000-000000000411', 'core', 'foundation',
        'Nama Yayasan',
        '{"id":"Nama yayasan/sekolah","en":"Foundation/school name"}'::jsonb,
        NULL, 'string'
    ),
    (
        '00000000-0000-0000-0000-000000000412', 'core', 'address',
        'Alamat Yayasan',
        '{"id":"Alamat yayasan/sekolah","en":"Foundation/school address"}'::jsonb,
        NULL, 'text'
    ),
    (
        '00000000-0000-0000-0000-000000000413', 'core', 'phone',
        'Nomor Telepon Yayasan',
        '{"id":"Nomor telepon yayasan/sekolah","en":"Foundation/school phone number"}'::jsonb,
        NULL, 'string'
    ),
    (
        '00000000-0000-0000-0000-000000000414', 'core', 'email',
        'Email Yayasan',
        '{"id":"Email yayasan/sekolah","en":"Foundation/school email"}'::jsonb,
        NULL, 'string'
    )
ON CONFLICT (key) WHERE scope = 'platform' DO NOTHING;
