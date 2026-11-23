-- deploy/postgres/init-roles.sql
-- Inicializacion de roles para Maderera San Judas Tadeo
-- Define permisos de maderera_migrator (DDL) y maderera_app (DML minimo)

DO $$
BEGIN
    IF NOT EXISTS (SELECT FROM pg_catalog.pg_roles WHERE rolname = 'maderera_migrator') THEN
        CREATE ROLE maderera_migrator WITH LOGIN;
    END IF;

    IF NOT EXISTS (SELECT FROM pg_catalog.pg_roles WHERE rolname = 'maderera_app') THEN
        CREATE ROLE maderera_app WITH LOGIN;
    END IF;
END
$$;

GRANT ALL PRIVILEGES ON DATABASE maderera_db TO maderera_migrator;
GRANT ALL ON SCHEMA public TO maderera_migrator;

GRANT CONNECT ON DATABASE maderera_db TO maderera_app;
GRANT USAGE ON SCHEMA public TO maderera_app;

ALTER DEFAULT PRIVILEGES FOR ROLE maderera_migrator IN SCHEMA public
    GRANT SELECT, INSERT, UPDATE, DELETE ON TABLES TO maderera_app;
ALTER DEFAULT PRIVILEGES FOR ROLE maderera_migrator IN SCHEMA public
    GRANT USAGE, SELECT ON SEQUENCES TO maderera_app;

-- Salvaguarda de inmutabilidad estricta: audit_log es estrictamente append-only para maderera_app
DO $$
BEGIN
    IF EXISTS (SELECT FROM information_schema.tables WHERE table_schema = 'public' AND table_name = 'audit_log') THEN
        REVOKE UPDATE, DELETE, TRUNCATE ON TABLE audit_log FROM maderera_app;
        GRANT SELECT, INSERT ON TABLE audit_log TO maderera_app;
    END IF;
END
$$;
