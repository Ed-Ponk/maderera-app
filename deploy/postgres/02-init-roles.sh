#!/bin/bash
# deploy/postgres/02-init-roles.sh
# Inicializa roles maderera_migrator y maderera_app usando variables de entorno
set -e

if [ -z "${DB_MIGRATOR_PASSWORD}" ]; then
    echo "ERROR CRITICO: La variable de entorno DB_MIGRATOR_PASSWORD no esta definida o esta vacia." >&2
    echo "Asegurese de configurar DB_MIGRATOR_PASSWORD en su archivo .env antes de iniciar la base de datos." >&2
    exit 1
fi

if [ -z "${DB_APP_PASSWORD}" ]; then
    echo "ERROR CRITICO: La variable de entorno DB_APP_PASSWORD no esta definida o esta vacia." >&2
    echo "Asegurese de configurar DB_APP_PASSWORD en su archivo .env antes de iniciar la base de datos." >&2
    exit 1
fi

psql -v ON_ERROR_STOP=1 --username "$POSTGRES_USER" --dbname "$POSTGRES_DB" <<-EOSQL
    DO \$\$
    BEGIN
        IF NOT EXISTS (SELECT FROM pg_catalog.pg_roles WHERE rolname = '${DB_MIGRATOR_USER:-maderera_migrator}') THEN
            CREATE ROLE ${DB_MIGRATOR_USER:-maderera_migrator} WITH LOGIN PASSWORD '${DB_MIGRATOR_PASSWORD}';
        ELSE
            ALTER ROLE ${DB_MIGRATOR_USER:-maderera_migrator} WITH PASSWORD '${DB_MIGRATOR_PASSWORD}';
        END IF;

        IF NOT EXISTS (SELECT FROM pg_catalog.pg_roles WHERE rolname = '${DB_APP_USER:-maderera_app}') THEN
            CREATE ROLE ${DB_APP_USER:-maderera_app} WITH LOGIN PASSWORD '${DB_APP_PASSWORD}';
        ELSE
            ALTER ROLE ${DB_APP_USER:-maderera_app} WITH PASSWORD '${DB_APP_PASSWORD}';
        END IF;
    END
    \$\$;

    GRANT ALL PRIVILEGES ON DATABASE ${POSTGRES_DB:-maderera_db} TO ${DB_MIGRATOR_USER:-maderera_migrator};

    \connect ${POSTGRES_DB:-maderera_db}

    GRANT ALL ON SCHEMA public TO ${DB_MIGRATOR_USER:-maderera_migrator};
    GRANT CONNECT ON DATABASE ${POSTGRES_DB:-maderera_db} TO ${DB_APP_USER:-maderera_app};
    GRANT USAGE ON SCHEMA public TO ${DB_APP_USER:-maderera_app};

    ALTER DEFAULT PRIVILEGES FOR ROLE ${DB_MIGRATOR_USER:-maderera_migrator} IN SCHEMA public
        GRANT SELECT, INSERT, UPDATE, DELETE ON TABLES TO ${DB_APP_USER:-maderera_app};
    ALTER DEFAULT PRIVILEGES FOR ROLE ${DB_MIGRATOR_USER:-maderera_migrator} IN SCHEMA public
        GRANT USAGE, SELECT ON SEQUENCES TO ${DB_APP_USER:-maderera_app};

    -- Salvaguarda de inmutabilidad estricta sobre audit_log (append-only)
    DO \$\$
    BEGIN
        IF EXISTS (SELECT FROM information_schema.tables WHERE table_schema = 'public' AND table_name = 'audit_log') THEN
            REVOKE UPDATE, DELETE, TRUNCATE ON TABLE audit_log FROM ${DB_APP_USER:-maderera_app};
            GRANT SELECT, INSERT ON TABLE audit_log TO ${DB_APP_USER:-maderera_app};
        END IF;
    END
    \$\$;
EOSQL
