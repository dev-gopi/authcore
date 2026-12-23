# AuthCore Health and Readiness

## Endpoints

| Endpoint | Purpose | Dependency checks | Success |
|---|---|---|---|
| `GET /health/live` | Process liveness | None | `200` while the HTTP process can handle requests |
| `GET /health/ready` | Traffic readiness | PostgreSQL and Redis | `200` only when both respond; otherwise `503` |
| `GET /` | Basic service identity | None | `200` with the service status |

Liveness deliberately does not query PostgreSQL or Redis. A temporary dependency outage must not cause an orchestrator to restart a healthy API process repeatedly.

Readiness runs PostgreSQL and Redis probes concurrently with one shared request-derived timeout. Configure it with `AUTHCORE_HEALTH_CHECK_TIMEOUT` (default `2s`, supported range `100ms` to `10s`). The endpoint reports only `ok` or `unavailable`; it never returns driver errors, connection strings, usernames or credentials.

## PostgreSQL integration

The API uses the least-privilege `authcore_app` pool. Startup performs a bounded ping before the HTTP server starts. The readiness endpoint repeats a bounded ping against the live pool. The PostgreSQL integration test verifies the configured application role, database, server version, `SELECT 1`, a read-only transaction and configured pool bounds.

## Redis integration

Startup performs a bounded Redis ping. Readiness repeats a bounded ping using the existing authenticated Redis client and pool. Redis connection and rate-limit behavior have separate integration tests.

## Local verification

```bash
make verify
make test-integration
```

The integration target requires the local PostgreSQL and Redis services to be running and `.env` to be configured.

## Operational guidance

- Use `/health/live` for liveness probes and `/health/ready` for readiness probes.
- Do not use readiness as a dependency diagnostics API; inspect protected operator telemetry and service logs for diagnosis.
- Do not configure health probes to depend on the root `/` endpoint.
- Docker Compose already has container-level health checks for PostgreSQL and Redis; application readiness independently verifies the API's authenticated connections to those services.
- A readiness failure should remove the API instance from traffic. It should not directly restart the process.
