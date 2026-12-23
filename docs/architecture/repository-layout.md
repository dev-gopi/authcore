# AuthCore Repository Layout

AuthCore uses one Go module and one pnpm workspace. The backend remains a Go modular monolith; the React workspace is a separate frontend build boundary.

```text
cmd/                       Go executable entry points
internal/modules/          Go business modules (private implementation)
internal/platform/         Go infrastructure and shared platform capabilities
migrations/                Embedded, ordered SQL migrations
configs/                   Safe example configuration
scripts/                   Local engineering and supply-chain scripts
docs/                      Architecture, security and development guidance
apps/admin-console/        React + TypeScript administration UI workspace
packages/                  Shared frontend packages (introduced when needed)
```

The pnpm workspace glob permits additional isolated applications and shared packages. The current Admin Console is only a toolchain scaffold. Login Portal, Account Console and Developer Portal must be introduced as separate applications/origins when their browser security and BFF contracts are implemented; they are not represented as completed applications today.

Go modules may depend on exported contracts from other modules but must not read another module's private tables directly. Frontend apps must use documented backend APIs and must never receive server-side secrets through build-time environment variables.
