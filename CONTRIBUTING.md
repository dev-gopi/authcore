# Contributing to AuthCore

## Required toolchain

- Go `1.27.4` (pinned in `go.mod` and `.go-version`).
- Node.js `26.15.0` LTS (pinned in `.nvmrc` and `.node-version`).
- pnpm `12.30.1` (pinned in the root `package.json`).
- Docker Compose for PostgreSQL and Redis integration tests.

Use the repository's version files rather than selecting a floating `latest` toolchain.

## First-time setup

```bash
nvm install
nvm use
npm install --global pnpm@12.30.1
pnpm install
```

The first `pnpm install` creates `pnpm-lock.yaml`. Commit that lockfile. Subsequent installs and CI must use the frozen lockfile:

```bash
pnpm install --frozen-lockfile
```

## Local verification

```bash
make verify
make test-integration
make security-go
make sbom
```

Integration tests require the local services and `.env` configuration described in `docs/development/local-infrastructure.md`.

## Dependency and secret rules

- Pin direct JavaScript dependencies to exact versions and commit `pnpm-lock.yaml`.
- Keep `go.mod` and `go.sum` synchronized; do not bypass checksum verification.
- Never commit `.env`, credentials, access tokens, private keys, or generated secret material.
- Do not add broad secret-scanner allowlists to silence real findings. Rotate any credential that was committed.
- Review automated dependency updates; do not merge them solely because CI is green.
- GitHub Actions in workflows must use full commit SHAs. Update the SHA and version comment together.
- Treat generated SBOMs as release evidence and retain them with the corresponding source revision.

## Frontend boundary

`apps/admin-console` is a toolchain scaffold, not an implemented administration product. Do not place authentication secrets in Vite environment variables: values exposed to browser builds are public. Browser sessions, CSRF and BFF boundaries are defined in the architecture/security documents and must be implemented before privileged workflows are added.
