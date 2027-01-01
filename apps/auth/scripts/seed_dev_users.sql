-- Dev-only seed: one active user per supported role, password "demo-password".
-- Hash generated with Python argon2-cffi (argon2id, m=65536,t=3,p=4).
-- Never mount this script in production.
INSERT INTO auth_users
    (id, organization_id, tenant, email, full_name, password_hash, roles, is_active)
VALUES
    ('00000000-0000-0000-0000-000000000101', '00000000-0000-0000-0000-000000000001', 'demo', 'owner@demo.sch.id', 'Demo owner', '$argon2id$v=19$m=65536,t=3,p=4$7cxj9hM0n1/Ktfog0mqnRw$pxxj4alwI9DyO83RVpIHVnFWENiMVJV5UxSoOzUBhwE', ARRAY['owner'], TRUE),
    ('00000000-0000-0000-0000-000000000102', '00000000-0000-0000-0000-000000000001', 'demo', 'admin@demo.sch.id', 'Demo admin', '$argon2id$v=19$m=65536,t=3,p=4$7cxj9hM0n1/Ktfog0mqnRw$pxxj4alwI9DyO83RVpIHVnFWENiMVJV5UxSoOzUBhwE', ARRAY['admin'], TRUE),
    ('00000000-0000-0000-0000-000000000103', '00000000-0000-0000-0000-000000000001', 'demo', 'principal@demo.sch.id', 'Demo principal', '$argon2id$v=19$m=65536,t=3,p=4$7cxj9hM0n1/Ktfog0mqnRw$pxxj4alwI9DyO83RVpIHVnFWENiMVJV5UxSoOzUBhwE', ARRAY['principal'], TRUE),
    ('00000000-0000-0000-0000-000000000104', '00000000-0000-0000-0000-000000000001', 'demo', 'treasurer@demo.sch.id', 'Demo treasurer', '$argon2id$v=19$m=65536,t=3,p=4$7cxj9hM0n1/Ktfog0mqnRw$pxxj4alwI9DyO83RVpIHVnFWENiMVJV5UxSoOzUBhwE', ARRAY['treasurer'], TRUE),
    ('00000000-0000-0000-0000-000000000105', '00000000-0000-0000-0000-000000000001', 'demo', 'finance@demo.sch.id', 'Demo finance', '$argon2id$v=19$m=65536,t=3,p=4$7cxj9hM0n1/Ktfog0mqnRw$pxxj4alwI9DyO83RVpIHVnFWENiMVJV5UxSoOzUBhwE', ARRAY['finance'], TRUE),
    ('00000000-0000-0000-0000-000000000106', '00000000-0000-0000-0000-000000000001', 'demo', 'librarian@demo.sch.id', 'Demo librarian', '$argon2id$v=19$m=65536,t=3,p=4$7cxj9hM0n1/Ktfog0mqnRw$pxxj4alwI9DyO83RVpIHVnFWENiMVJV5UxSoOzUBhwE', ARRAY['librarian'], TRUE),
    ('00000000-0000-0000-0000-000000000107', '00000000-0000-0000-0000-000000000001', 'demo', 'staff@demo.sch.id', 'Demo staff', '$argon2id$v=19$m=65536,t=3,p=4$7cxj9hM0n1/Ktfog0mqnRw$pxxj4alwI9DyO83RVpIHVnFWENiMVJV5UxSoOzUBhwE', ARRAY['staff'], TRUE),
    ('00000000-0000-0000-0000-000000000108', '00000000-0000-0000-0000-000000000001', 'demo', 'it@demo.sch.id', 'Demo it', '$argon2id$v=19$m=65536,t=3,p=4$7cxj9hM0n1/Ktfog0mqnRw$pxxj4alwI9DyO83RVpIHVnFWENiMVJV5UxSoOzUBhwE', ARRAY['it'], TRUE),
    ('00000000-0000-0000-0000-000000000109', '00000000-0000-0000-0000-000000000001', 'demo', 'teacher@demo.sch.id', 'Demo teacher', '$argon2id$v=19$m=65536,t=3,p=4$7cxj9hM0n1/Ktfog0mqnRw$pxxj4alwI9DyO83RVpIHVnFWENiMVJV5UxSoOzUBhwE', ARRAY['teacher'], TRUE),
    ('00000000-0000-0000-0000-000000000110', '00000000-0000-0000-0000-000000000001', 'demo', 'student@demo.sch.id', 'Demo student', '$argon2id$v=19$m=65536,t=3,p=4$7cxj9hM0n1/Ktfog0mqnRw$pxxj4alwI9DyO83RVpIHVnFWENiMVJV5UxSoOzUBhwE', ARRAY['student'], TRUE),
    ('00000000-0000-0000-0000-000000000111', '00000000-0000-0000-0000-000000000001', 'demo', 'parent@demo.sch.id', 'Demo parent', '$argon2id$v=19$m=65536,t=3,p=4$7cxj9hM0n1/Ktfog0mqnRw$pxxj4alwI9DyO83RVpIHVnFWENiMVJV5UxSoOzUBhwE', ARRAY['parent'], TRUE)
ON CONFLICT (id) DO UPDATE SET
    organization_id = EXCLUDED.organization_id,
    tenant = EXCLUDED.tenant,
    email = EXCLUDED.email,
    full_name = EXCLUDED.full_name,
    password_hash = EXCLUDED.password_hash,
    roles = EXCLUDED.roles,
    is_active = EXCLUDED.is_active,
    updated_at = now();
