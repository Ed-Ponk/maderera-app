-- deploy/postgres/01-extensions.sql
-- Extensiones requeridas para rangos, exclusion constraints e indices
CREATE EXTENSION IF NOT EXISTS btree_gist;
