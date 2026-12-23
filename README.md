# AuthCore

Self-hosted Enterprise Authentication and Authorization Platform.

## Technology stack

- Language: Go
- Architecture: Modular Monolith
- Database: PostgreSQL
- Cache: Redis
- API: REST
- Frontend: React + TypeScript + Vite (pnpm workspace)

## Project Status

Engineering foundation is in place. Core IAM capabilities and portal features are being added incrementally.

## Engineering Principles

- Secure by default.
- Explicit dependency boundaries.
- Versioned database migrations.
- Automated testing.
- No production secrets in source control.

## Development commands

AuthCore provides a root Makefile for formatting, tests, integration
testing, infrastructure, builds, and verification.

Run `make help` to see all available commands.

The Admin Console workspace is a toolchain scaffold only; it does not yet implement identity-management workflows.

See [Development Commands](docs/development/project-commands.md)
for the command reference.
