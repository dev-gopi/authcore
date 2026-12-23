#!/bin/sh

set -eu

PROJECT_ROOT="$(CDPATH= cd -- "$(dirname -- "$0")/.." && pwd)"

COMPOSE_FILE="$PROJECT_ROOT/deployments/compose/docker-compose.yml"
ENV_FILE="$PROJECT_ROOT/.env"

cd "$PROJECT_ROOT"

if [ ! -f "$ENV_FILE" ]; then
    echo "ERROR: .env file not found." >&2
    exit 1
fi

if ! command -v docker >/dev/null 2>&1; then
    echo "ERROR: Docker is required." >&2
    exit 1
fi

compose() {
    docker compose \
        --env-file "$ENV_FILE" \
        -f "$COMPOSE_FILE" \
        "$@"
}

echo "========== VALIDATE COMPOSE CONFIGURATION =========="
compose config --quiet

echo ""
echo "========== START OR RECREATE POSTGRESQL =========="
compose up -d --no-deps postgres

echo ""
echo "========== WAIT FOR POSTGRESQL =========="
compose exec -T postgres /bin/sh -ec '
    attempt=0

    until pg_isready -U "$POSTGRES_USER" -d "$POSTGRES_DB" >/dev/null 2>&1; do
        attempt=$((attempt + 1))

        if [ "$attempt" -ge 30 ]; then
            echo "ERROR: PostgreSQL did not become ready." >&2
            exit 1
        fi

        sleep 1
    done
'

echo ""
echo "========== PROVISION DATABASE ROLES =========="
compose exec -T postgres \
    /bin/sh /docker-entrypoint-initdb.d/10-provision-database-roles.sh

echo ""
echo "PASS: Database provisioning completed."
