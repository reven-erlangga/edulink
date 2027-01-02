-- Activation workflow (Temporal): recipient contact captured at issue time so
-- the workflow can email the activation link and the completion confirmation.
ALTER TABLE codes ADD COLUMN IF NOT EXISTS recipient_email TEXT NOT NULL DEFAULT '';
ALTER TABLE codes ADD COLUMN IF NOT EXISTS recipient_name TEXT NOT NULL DEFAULT '';
ALTER TABLE codes ADD COLUMN IF NOT EXISTS subdomain TEXT NOT NULL DEFAULT '';
