# AuthCore Local Infrastructure

## Services

| Service | Container port | Host port |
|---|---:|---:|
| PostgreSQL | 5432 | 15432 |
| Redis | 6379 | 16379 |

## Start

docker compose -f deployments/compose/docker-compose.yml up -d

## Stop

docker compose -f deployments/compose/docker-compose.yml down

## Logs

docker compose -f deployments/compose/docker-compose.yml logs -f

## Status

docker compose -f deployments/compose/docker-compose.yml ps

## Storage

PostgreSQL:
authcore_postgres_data

Redis:
authcore_redis_data

## Credentials

Development credentials are stored in the
root .env file.

Do not commit .env or expose its contents.

## Database access

Host:
127.0.0.1

Port:
15432

Database:
authcore

Application user:
authcore_app

## Redis access

Host:
127.0.0.1

Port:
16379

Authentication:
Password configured in .env

## API health endpoints

- `GET /health/live`: process liveness; does not query dependencies.
- `GET /health/ready`: readiness; requires PostgreSQL and Redis to respond.

Use `/health/live` for process liveness probes and `/health/ready` for traffic readiness probes. The shared readiness timeout is configured by `AUTHCORE_HEALTH_CHECK_TIMEOUT` (default `2s`).
