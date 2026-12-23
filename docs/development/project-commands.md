# AuthCore Development Commands

AuthCore uses GNU Make to provide consistent development,
testing, infrastructure, and verification commands.

Run commands from the repository root.

## Requirements

- Go toolchain matching go.mod.
- GNU Make.
- Docker Engine and Docker Compose.
- PostgreSQL and Redis configuration in `.env` for integration tests.

Run `make help` to display available commands.

## Code quality

| Command | Purpose |
|---|---|
| `make fmt` | Format all Go source files |
| `make fmt-check` | Verify Go formatting |
| `make test` | Run all unit tests |
| `make test-race` | Run race detection |
| `make vet` | Run Go static analysis |
| `make build` | Build all packages |
| `make mod-verify` | Verify module checksums |
| `make diff-check` | Check Git diff whitespace |
| `make verify` | Run the complete local verification sequence |

## Integration testing

Start the local infrastructure before integration testing:

    make infra-up

Run all integration tests:

    make test-integration

Individual integration suites:

    make test-integration-redis
    make test-integration-database
    make test-integration-migrations

Integration tests use the credentials from `.env`.
Do not commit `.env` or print its contents.

## Infrastructure

| Command | Purpose |
|---|---|
| `make compose-config` | Validate Compose configuration |
| `make infra-up` | Start PostgreSQL and Redis |
| `make infra-down` | Stop containers |
| `make infra-status` | Inspect service status |
| `make infra-logs` | Follow service logs |
| `make db-provision` | Provision application and migration roles |

`make infra-down` preserves named volumes.
Never use volume-removal commands as part of routine development cleanup.

## Database migrations

| Command | Purpose |
|---|---|
| `make migrate-up` | Apply pending SQL migrations and record their checksums. |
| `make migrate-status` | Show applied and pending migrations without changing the database. |
| `make migrate-version` | Show the latest applied migration without changing the database. |

These commands load the local `.env` file and use the dedicated
`AUTHCORE_MIGRATOR_USER` and `AUTHCORE_MIGRATOR_PASSWORD` credentials.
They do not use the API database account or Redis credentials.

The migration runner serializes concurrent runs, applies each migration
and its history record in one transaction, and rejects changed or missing
applied migrations.

`migrate-status` and `migrate-version` are read-only. `migrate-up` is the
only command in this group that changes database state. Review migration
SQL and take the required database backup before applying production changes.

## Application

Run the API locally:

    make run-api

The API uses application database credentials and Redis credentials.

The migration executable is a separate command and uses the dedicated
migrator database credentials (`AUTHCORE_MIGRATOR_USER` and
`AUTHCORE_MIGRATOR_PASSWORD`). It does not initialize Redis or the HTTP
server, and it must not run automatically during API startup.

Run migration commands from the repository root:

    make migrate-status
    make migrate-up
    make migrate-version

`migrate-status` is read-only. `migrate-up` applies pending migrations
through the transactional migration runner. `migrate-version` reports the
latest applied migration. These commands load `.env` into their process
environment and require the dedicated migrator credentials to be configured.

## Recommended local workflow

    make infra-up
    make compose-config
    make verify
    make test-integration

Before committing:

    make fmt
    make verify
