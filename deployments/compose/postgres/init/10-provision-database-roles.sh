#!/bin/sh

set -eu

: "${POSTGRES_USER:?POSTGRES_USER is required}"
: "${POSTGRES_PASSWORD:?POSTGRES_PASSWORD is required}"
: "${POSTGRES_DB:?POSTGRES_DB is required}"
: "${AUTHCORE_DB_USER:?AUTHCORE_DB_USER is required}"
: "${AUTHCORE_DB_PASSWORD:?AUTHCORE_DB_PASSWORD is required}"
: "${AUTHCORE_MIGRATOR_USER:?AUTHCORE_MIGRATOR_USER is required}"
: "${AUTHCORE_MIGRATOR_PASSWORD:?AUTHCORE_MIGRATOR_PASSWORD is required}"

valid_role_name() {
    case "$1" in
        ''|[!a-z_]*|*[!a-z0-9_]*)
            return 1
            ;;
    esac

    [ "${#1}" -le 63 ]
}

if ! valid_role_name "$AUTHCORE_DB_USER"; then
    echo "ERROR: Invalid application database role name." >&2
    exit 1
fi

if ! valid_role_name "$AUTHCORE_MIGRATOR_USER"; then
    echo "ERROR: Invalid migration database role name." >&2
    exit 1
fi

if [ "$AUTHCORE_DB_USER" = "$AUTHCORE_MIGRATOR_USER" ] ||
   [ "$POSTGRES_USER" = "$AUTHCORE_DB_USER" ] ||
   [ "$POSTGRES_USER" = "$AUTHCORE_MIGRATOR_USER" ]; then
    echo "ERROR: Database administrator, application and migrator roles must be different." >&2
    exit 1
fi

if [ "${#AUTHCORE_MIGRATOR_PASSWORD}" -lt 32 ]; then
    echo "ERROR: Migration database password must contain at least 32 characters." >&2
    exit 1
fi

PGPASSWORD="$POSTGRES_PASSWORD" psql \
    --no-password \
    --username "$POSTGRES_USER" \
    --dbname "$POSTGRES_DB" \
    --set=ON_ERROR_STOP=1 <<'SQL'

\getenv app_user AUTHCORE_DB_USER
\getenv app_password AUTHCORE_DB_PASSWORD

\getenv migrator_user AUTHCORE_MIGRATOR_USER
\getenv migrator_password AUTHCORE_MIGRATOR_PASSWORD

-- Create the application role if it does not exist.
SELECT format('CREATE ROLE %I', :'app_user')
WHERE NOT EXISTS (
    SELECT 1
    FROM pg_roles
    WHERE rolname = :'app_user'
)
\gexec

-- Enforce restricted application-role attributes.
SELECT format(
    'ALTER ROLE %I WITH
        LOGIN
        PASSWORD %L
        NOSUPERUSER
        NOCREATEDB
        NOCREATEROLE
        NOINHERIT
        NOREPLICATION
        NOBYPASSRLS',
    :'app_user',
    :'app_password'
)
\gexec

-- Create the dedicated migration role if it does not exist.
SELECT format('CREATE ROLE %I', :'migrator_user')
WHERE NOT EXISTS (
    SELECT 1
    FROM pg_roles
    WHERE rolname = :'migrator_user'
)
\gexec

-- Enforce restricted migration-role attributes.
SELECT format(
    'ALTER ROLE %I WITH
        LOGIN
        PASSWORD %L
        NOSUPERUSER
        NOCREATEDB
        NOCREATEROLE
        NOINHERIT
        NOREPLICATION
        NOBYPASSRLS
        CONNECTION LIMIT 5',
    :'migrator_user',
    :'migrator_password'
)
\gexec

-- Remove default access for unrelated database roles.
SELECT format(
    'REVOKE CONNECT, TEMPORARY ON DATABASE %I FROM PUBLIC',
    current_database()
)
\gexec

-- Allow only the intended application and migration roles to connect.
SELECT format(
    'GRANT CONNECT ON DATABASE %I TO %I, %I',
    current_database(),
    :'app_user',
    :'migrator_user'
)
\gexec

-- Create the application schema, owned by the migration role.
SELECT format(
    'CREATE SCHEMA IF NOT EXISTS authcore AUTHORIZATION %I',
    :'migrator_user'
)
\gexec

SELECT format(
    'ALTER SCHEMA authcore OWNER TO %I',
    :'migrator_user'
)
\gexec

-- Create an isolated migration metadata schema.
SELECT format(
    'CREATE SCHEMA IF NOT EXISTS authcore_meta AUTHORIZATION %I',
    :'migrator_user'
)
\gexec

SELECT format(
    'ALTER SCHEMA authcore_meta OWNER TO %I',
    :'migrator_user'
)
\gexec

-- The application may use application objects, but cannot create them.
REVOKE ALL ON SCHEMA authcore FROM PUBLIC;

SELECT format(
    'GRANT USAGE ON SCHEMA authcore TO %I',
    :'app_user'
)
\gexec

SELECT format(
    'REVOKE CREATE ON SCHEMA authcore FROM %I',
    :'app_user'
)
\gexec

-- Migration metadata is private to the migration role.
REVOKE ALL ON SCHEMA authcore_meta FROM PUBLIC;

SELECT format(
    'REVOKE ALL ON SCHEMA authcore_meta FROM %I',
    :'app_user'
)
\gexec

-- Remove public access to existing application objects.
REVOKE ALL ON ALL TABLES IN SCHEMA authcore FROM PUBLIC;
REVOKE ALL ON ALL SEQUENCES IN SCHEMA authcore FROM PUBLIC;
REVOKE EXECUTE ON ALL FUNCTIONS IN SCHEMA authcore FROM PUBLIC;

-- Grant the application only normal data-operation privileges.
SELECT format(
    'GRANT SELECT, INSERT, UPDATE, DELETE
     ON ALL TABLES IN SCHEMA authcore TO %I',
    :'app_user'
)
\gexec

SELECT format(
    'GRANT USAGE, SELECT
     ON ALL SEQUENCES IN SCHEMA authcore TO %I',
    :'app_user'
)
\gexec

-- Apply the same permissions automatically to future migration objects.
SELECT format(
    'ALTER DEFAULT PRIVILEGES FOR ROLE %I IN SCHEMA authcore
     GRANT SELECT, INSERT, UPDATE, DELETE ON TABLES TO %I',
    :'migrator_user',
    :'app_user'
)
\gexec

SELECT format(
    'ALTER DEFAULT PRIVILEGES FOR ROLE %I IN SCHEMA authcore
     GRANT USAGE, SELECT ON SEQUENCES TO %I',
    :'migrator_user',
    :'app_user'
)
\gexec

-- Remove PUBLIC function execution from future objects
-- created by the migration role in every schema.
SELECT format(
    'ALTER DEFAULT PRIVILEGES FOR ROLE %I
     REVOKE EXECUTE ON FUNCTIONS FROM PUBLIC',
    :'migrator_user'
)
\gexec


SQL

echo "PASS: AuthCore database roles and schemas provisioned."
