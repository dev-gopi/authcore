#!/bin/sh

set -eu

HBA_FILE="${PGDATA}/pg_hba.conf"

if [ ! -f "$HBA_FILE" ]; then
    echo "ERROR: PostgreSQL pg_hba.conf not found: $HBA_FILE"
    exit 1
fi

# Enforce SCRAM authentication for local connections.
sed -i -E \
  's/^([[:space:]]*local[[:space:]]+all[[:space:]]+all[[:space:]]+)trust([[:space:]]*)$/\1scram-sha-256\2/' \
  "$HBA_FILE"

sed -i -E \
  's/^([[:space:]]*local[[:space:]]+replication[[:space:]]+all[[:space:]]+)trust([[:space:]]*)$/\1scram-sha-256\2/' \
  "$HBA_FILE"

if grep -Eq '^[[:space:]]*local[[:space:]].*[[:space:]]trust([[:space:]]|$)' "$HBA_FILE"; then
    echo "ERROR: Local trust authentication still exists."
    exit 1
fi

grep -Eq '^[[:space:]]*local[[:space:]]+all[[:space:]]+all[[:space:]]+scram-sha-256([[:space:]]|$)' "$HBA_FILE"
grep -Eq '^[[:space:]]*local[[:space:]]+replication[[:space:]]+all[[:space:]]+scram-sha-256([[:space:]]|$)' "$HBA_FILE"

echo "PASS: PostgreSQL local authentication hardened."
