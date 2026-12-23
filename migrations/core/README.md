# Core Database Migrations

This directory contains ordered, forward-only PostgreSQL migrations.

## File naming

Use this format:

    NNNNNN_description.up.sql

Examples:

    000001_create_users.up.sql
    000002_add_user_status.up.sql

Rules:

- Use a six-digit positive version.
- Use lowercase letters and underscores in descriptions.
- Every migration version must be unique.
- Migrations execute in ascending version order.
- Version gaps are permitted.
- Do not create down migrations. Use a new forward migration
  to correct or reverse an earlier change.

## Execution rules

- Each migration runs in its own database transaction.
- Multiple SQL statements are permitted.
- Avoid statements that cannot run inside a transaction,
  including CREATE INDEX CONCURRENTLY and VACUUM.
- Qualify application objects with the authcore schema.
- Qualify migration metadata objects with authcore_meta.
- Do not depend on an implicit search_path.

## Immutability

Once a migration has been applied:

- Never edit or rename its SQL file.
- Never reuse its version number.
- Create a new migration for subsequent changes.

The migration runner records a SHA-256 checksum and verifies
it against the embedded file before applying new migrations.

## Ownership and privileges

Migrations execute using the dedicated authcore_migrator account.

The API account authcore_app must never execute migrations
or receive schema ownership privileges.
