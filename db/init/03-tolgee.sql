DO $$
BEGIN
  IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'tolgee') THEN
    CREATE ROLE tolgee LOGIN PASSWORD 'tolgee';
  END IF;
END $$;

SELECT 'CREATE DATABASE tolgee OWNER tolgee' WHERE NOT EXISTS (SELECT 1 FROM pg_database WHERE datname = 'tolgee')\gexec
