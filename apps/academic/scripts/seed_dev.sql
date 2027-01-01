-- Development seed for the academic service. Organizations and schools are
-- owned by the platform service, so only the global curriculum catalogue is
-- seeded here. Operators seed schools/classes through the authenticated API.
INSERT INTO curr (code, name, description, is_active) VALUES
  ('K13-SD', 'Kurikulum 2013 — SD/MI', 'K13 jenjang SD/MI (kelas 1–6).', TRUE),
  ('K13-SMP', 'Kurikulum 2013 — SMP/MTs', 'K13 jenjang SMP/MTs (kelas 7–9).', TRUE),
  ('K13-SMA', 'Kurikulum 2013 — SMA/MA', 'K13 jenjang SMA/MA (kelas 10–12).', TRUE),
  ('K13-SMK', 'Kurikulum 2013 — SMK/MAK', 'K13 jenjang SMK/MAK (kelas 10–12 + kejuruan).', TRUE),
  ('MERDEKA-SD', 'Kurikulum Merdeka — SD/MI', 'Merdeka jenjang SD/MI (Fase A–C).', TRUE),
  ('MERDEKA-SMP', 'Kurikulum Merdeka — SMP/MTs', 'Merdeka jenjang SMP/MTs (Fase D).', TRUE),
  ('MERDEKA-SMA', 'Kurikulum Merdeka — SMA/MA', 'Merdeka jenjang SMA/MA (Fase E–F).', TRUE),
  ('MERDEKA-SMK', 'Kurikulum Merdeka — SMK/MAK', 'Merdeka jenjang SMK/MAK (Fase E–F + kejuruan).', TRUE)
ON CONFLICT (code) DO NOTHING;
