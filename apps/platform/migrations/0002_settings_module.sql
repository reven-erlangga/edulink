-- Group settings by module and allow NULL values for keys that are seeded
-- first and filled in later.
ALTER TABLE settings ADD COLUMN IF NOT EXISTS module TEXT NOT NULL DEFAULT 'core';
ALTER TABLE settings ALTER COLUMN value DROP NOT NULL;

CREATE INDEX IF NOT EXISTS idx_settings_module ON settings (module);
