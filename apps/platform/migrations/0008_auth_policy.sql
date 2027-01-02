-- Auth policy registry keys consumed by the auth service through the
-- internal auth-policy endpoint. Idempotent: safe to re-run after truncate.

INSERT INTO settings (id, key, module, name, description, value, type, scope, config_group, sort_order, is_sensitive, scopes, allowed_values, min_value, max_value, created_at, updated_at) VALUES
(gen_random_uuid(),'auth.max_failed_attempts','config','Batas gagal login sebelum dikunci','{"id":"Resolved by the auth service through the platform config engine"}'::jsonb,'5'::jsonb,'int','registry','Keamanan',0,FALSE,ARRAY['organization']::text[],NULL,1,50,now(),now()),
(gen_random_uuid(),'auth.lock_minutes','config','Lama kunci akun (menit)','{"id":"Resolved by the auth service through the platform config engine"}'::jsonb,'15'::jsonb,'int','registry','Keamanan',0,FALSE,ARRAY['organization']::text[],NULL,1,1440,now(),now()),
(gen_random_uuid(),'auth.ip_max_attempts','config','Batas gagal per IP+identifier','{"id":"Resolved by the auth service through the platform config engine"}'::jsonb,'5'::jsonb,'int','registry','Keamanan',0,FALSE,ARRAY['organization']::text[],NULL,1,100,now(),now()),
(gen_random_uuid(),'auth.ip_window_minutes','config','Jendela rate-limit IP (menit)','{"id":"Resolved by the auth service through the platform config engine"}'::jsonb,'15'::jsonb,'int','registry','Keamanan',0,FALSE,ARRAY['organization']::text[],NULL,1,1440,now(),now()),
(gen_random_uuid(),'auth.password_min_length','config','Panjang minimal password','{"id":"Must not exceed auth.password_max_length in the same context"}'::jsonb,'8'::jsonb,'int','registry','Keamanan',0,FALSE,ARRAY['organization']::text[],NULL,8,128,now(),now()),
(gen_random_uuid(),'auth.password_max_length','config','Panjang maksimal password','{"id":"Must not be below auth.password_min_length in the same context"}'::jsonb,'128'::jsonb,'int','registry','Keamanan',0,FALSE,ARRAY['organization']::text[],NULL,8,256,now(),now()),
(gen_random_uuid(),'auth.password_require_uppercase','config','Password wajib huruf besar','{}'::jsonb,'false'::jsonb,'bool','registry','Keamanan',0,FALSE,ARRAY['organization']::text[],NULL,NULL,NULL,now(),now()),
(gen_random_uuid(),'auth.password_require_lowercase','config','Password wajib huruf kecil','{}'::jsonb,'false'::jsonb,'bool','registry','Keamanan',0,FALSE,ARRAY['organization']::text[],NULL,NULL,NULL,now(),now()),
(gen_random_uuid(),'auth.password_require_digit','config','Password wajib angka','{}'::jsonb,'false'::jsonb,'bool','registry','Keamanan',0,FALSE,ARRAY['organization']::text[],NULL,NULL,NULL,now(),now()),
(gen_random_uuid(),'auth.password_require_symbol','config','Password wajib simbol','{}'::jsonb,'false'::jsonb,'bool','registry','Keamanan',0,FALSE,ARRAY['organization']::text[],NULL,NULL,NULL,now(),now()),
(gen_random_uuid(),'auth.reset_ttl_hours','config','Masa berlaku link reset password (jam)','{"id":"Platform default; auth local fallback remains 30m when platform is unavailable"}'::jsonb,'24'::jsonb,'int','registry','Keamanan',0,FALSE,ARRAY['organization']::text[],NULL,1,720,now(),now()),
(gen_random_uuid(),'auth.reset_cooldown_seconds','config','Jeda minimum antar permintaan reset password (detik)','{}'::jsonb,'60'::jsonb,'int','registry','Keamanan',0,FALSE,ARRAY['organization']::text[],NULL,1,3600,now(),now()),
(gen_random_uuid(),'auth.reset_ip_max_requests','config','Batas permintaan reset password per IP','{}'::jsonb,'20'::jsonb,'int','registry','Keamanan',0,FALSE,ARRAY['organization']::text[],NULL,1,1000,now(),now()),
(gen_random_uuid(),'auth.reset_account_max_requests','config','Batas permintaan reset password per akun','{}'::jsonb,'5'::jsonb,'int','registry','Keamanan',0,FALSE,ARRAY['organization']::text[],NULL,1,100,now(),now()),
(gen_random_uuid(),'auth.reset_rate_window_minutes','config','Jendela rate-limit reset password (menit)','{}'::jsonb,'15'::jsonb,'int','registry','Keamanan',0,FALSE,ARRAY['organization']::text[],NULL,1,1440,now(),now()),
(gen_random_uuid(),'auth.invitation_ttl_days','config','Masa berlaku undangan (hari)','{}'::jsonb,'7'::jsonb,'int','registry','Keamanan',0,FALSE,ARRAY['organization']::text[],NULL,1,365,now(),now()),
(gen_random_uuid(),'auth.activation_ttl_days','config','Masa berlaku kode aktivasi siswa/ortu (hari)','{}'::jsonb,'7'::jsonb,'int','registry','Keamanan',0,FALSE,ARRAY['organization']::text[],NULL,1,365,now(),now()),
(gen_random_uuid(),'auth.session_ttl_hours','config','Masa berlaku sesi login (jam)','{}'::jsonb,'720'::jsonb,'int','registry','Keamanan',0,FALSE,ARRAY['organization']::text[],NULL,1,8760,now(),now()),
(gen_random_uuid(),'auth.introspection_cache_seconds','config','TTL cache introspeksi token (detik)','{}'::jsonb,'30'::jsonb,'int','registry','Keamanan',0,FALSE,ARRAY['organization']::text[],NULL,1,3600,now(),now()),
(gen_random_uuid(),'security.revoke_other_sessions_on_reset','config','Reset password mencabut sesi lain langsung?','{"id":"US-07: default false — sesi lain dicabut saat refresh berikutnya"}'::jsonb,'false'::jsonb,'bool','registry','Keamanan',0,FALSE,ARRAY['organization']::text[],NULL,NULL,NULL,now(),now())
ON CONFLICT (key) WHERE scope = 'registry' DO UPDATE SET
  module = EXCLUDED.module,
  name = EXCLUDED.name,
  description = EXCLUDED.description,
  value = EXCLUDED.value,
  type = EXCLUDED.type,
  config_group = EXCLUDED.config_group,
  sort_order = EXCLUDED.sort_order,
  is_sensitive = EXCLUDED.is_sensitive,
  scopes = EXCLUDED.scopes,
  allowed_values = EXCLUDED.allowed_values,
  min_value = EXCLUDED.min_value,
  max_value = EXCLUDED.max_value,
  updated_at = now();
