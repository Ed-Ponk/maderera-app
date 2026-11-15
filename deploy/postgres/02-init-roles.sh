#!/bin/bash
# deploy/postgres/02-init-roles.sh
# Inicializa roles maderera_migrator y maderera_app usando variables de entorno
set -e

if [ -z "$DB_MIGRATOR_PASSWORD" ] || [ -z "$DB_APP_PASSWORD" ]; then
    echo "ERROR: Las variables DB_MIGRATOR_PASSWORD y DB_APP_PASSWORD son obligatorias para inicializar los roles."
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
EOSQL
