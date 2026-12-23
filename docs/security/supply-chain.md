# AuthCore Software Supply Chain and Reproducible Build Plan

**Status:** Initial engineering controls implemented; hosted CI evidence pending

## Pinned toolchains

| Tool | Pinned version | Source of truth |
|---|---:|---|
| Go | 1.27.5 | `go.mod`, `.go-version` |
| Node.js | 26.15.0 LTS | `.nvmrc`, `.node-version` |
| pnpm | 12.30.1 | root `package.json` |
| Syft | 1.58.0 | `scripts/generate-sbom.sh` and this document |

Direct frontend dependencies use exact versions. `pnpm-lock.yaml` must be committed and CI installs with `--frozen-lockfile`. Go dependencies remain pinned by `go.mod` and authenticated by `go.sum`.

Node.js 26 is selected because it is the Active LTS line; do not use Node.js 27 Alpha for production build tooling. Corepack is not bundled with Node.js starting at Node.js 25, so this repository installs its exact pnpm version through npm instead.

## CI gates

GitHub Actions workflows provide:

- Go formatting, unit tests, race tests, `go vet`, build and module verification.
- React TypeScript checking and production Vite build.
- Production dependency advisory audit.
- Gitleaks scanning against full Git history.
- `govulncheck` analysis of reachable Go vulnerabilities.
- SPDX JSON source SBOM generation and artifact retention.
- Dependabot proposals for Go, npm/pnpm, Docker and GitHub Actions dependencies.

Every third-party GitHub Action is referenced by a full commit SHA. Version comments are for human review only; the immutable SHA is authoritative. Review action-source changes before accepting automated SHA updates.

## Local commands

```bash
make verify
make security-go
make sbom
make reproducible-build
```

`make sbom` requires Syft 1.58.0. Install it from the official Anchore release and verify the downloaded archive against the release checksum file before placing `syft` on `PATH`.

## Reproducible Go binary

`scripts/build-reproducible.sh` pins the Go toolchain check, disables CGO for the default target, uses `-trimpath`, enables VCS metadata and clears the linker build ID. Default target is Linux amd64. Set `GOOS`, `GOARCH` and `OUTPUT` to build another target.

A reproducibility claim requires two independent clean checkouts of the same commit, identical toolchain and target settings, identical module checksums, and matching SHA-256 output. Merely using deterministic flags is not proof. Container image reproducibility is not yet claimed because AuthCore application Dockerfiles and release images are not part of this workspace baseline.

## Repository settings still required

After the first hosted CI run, configure the repository to require the `Go and React verification` check and the `Secret scanning`, `Go vulnerability analysis`, and `Source SBOM` jobs before merge. Protect the default branch, require review for changes to workflows/toolchain/lockfiles, disable force pushes, and restrict who can change repository Actions permissions.

Secret scanning in Actions does not replace GitHub secret-scanning configuration or local scanning. Enable platform secret scanning/push protection where available. Any secret found in Git history must be revoked/rotated; deleting the current file is insufficient.

## Scope limitations

- The Admin Console is only a React toolchain scaffold; no authentication or admin workflow is implemented here.
- This repository snapshot has no application Dockerfile, so image signing, image SBOM, image provenance and runtime image scanning remain future release work.
- CI workflow files are prepared, but they are not proven until a hosted run is successful and branch protection is configured.
- No external penetration test, security-owner sign-off or production release approval is implied by these engineering gates.
