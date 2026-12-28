-- Initial migration. Ensures UUID generation is available regardless of
-- PostgreSQL version.
CREATE EXTENSION IF NOT EXISTS pgcrypto;
