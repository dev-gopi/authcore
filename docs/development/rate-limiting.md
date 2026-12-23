# AuthCore Rate Limiting

## Runtime design

AuthCore uses Redis-backed token buckets. Redis server time drives refill and a Lua script enforces all dimensions and all configured HMAC key versions atomically. If any dimension rejects a request, no other dimension consumes a token.

Rate limits are attached per route. The API currently contains only the system status route; do not attach a limiter to liveness/readiness probes. Attach the appropriate policy when each feature route is registered.

```go
loginLimit, err := dependencies.RateLimiter.ForPolicy("login")
if err != nil {
    return err
}
loginIdentifier, err := ratelimit.JSONIdentifierMiddleware(
    ratelimit.DimensionIdentity,
    "email",
    16*1024,
)
if err != nil {
    return err
}

route := httpserver.Route{
    Method:  http.MethodPost,
    Pattern: "/api/v1/auth/login",
    Handler: http.HandlerFunc(controller.Login),
    Middleware: []httpserver.Middleware{
        httpserver.NewJSONContentTypeMiddleware(),
        loginIdentifier,
        loginLimit,
    },
}
```

The first middleware is outermost. For authenticated endpoints, authentication middleware must execute before the limiter and populate trusted context values using `ratelimit.WithIdentity`, `WithTenant`, `WithClient`, `WithDevice` or `WithSession`. Never populate these dimensions from untrusted headers or query values. For OAuth clients, use the client authenticated by the protocol layer, not an arbitrary `client_id` field.

`JSONIdentifierMiddleware` reads a bounded JSON body, extracts one top-level string field, restores the exact body for the controller, and does not log it. Malformed JSON remains the controller's responsibility. Use it for pre-authentication identity buckets such as login, OTP and recovery.

## Built-in policy groups

The default registry has separate policies for `login`, `registration`, `otp-send`, `otp-verify`, `password-recovery`, `token-access`, `token-refresh`, `public-api`, `authenticated-api`, `admin-api`, `super-admin-api` and `internal-api`. Each policy defines independent limits for IP, identity, client, tenant, device, session and/or global scope as appropriate. These are initial defaults, not universal capacity recommendations; load test and tune them for the deployment.

## External policy configuration

Set `AUTHCORE_RATE_LIMIT_POLICY_FILE` to a JSON file to replace the built-in policy list. Start from `configs/rate-limits.example.json`. Every policy must have a unique lowercase name, a `failure_mode` of `open` or `closed`, and one or more unique dimensions. Each dimension has `requests`, a Go duration string in `window`, `burst`, `required`, and optional `max_progressive_delay` (bounded to five minutes). Unknown fields and invalid limits fail application initialization.

Fail-closed policies return HTTP 503 when Redis or a required trusted dimension is unavailable. Fail-open policies proceed when the limiter is unavailable; the built-in public API policy uses fail-open, while authentication, token, administrative and internal policies use fail-closed. Choose fail-open only where availability is preferred over enforcement.

## HMAC key material and rotation

Generate a dedicated secret (do not reuse the Redis or database password):

```bash
openssl rand -base64 32 | tr '+/' '-_' | tr -d '=\n'
```

Configure `AUTHCORE_RATE_LIMIT_HMAC_ACTIVE_KEY_ID` and `AUTHCORE_RATE_LIMIT_HMAC_KEYS`. Format is `key-id=base64url-secret`; keep previous versions separated by semicolons, for example `v2=<new>;v1=<previous>`. Each key must decode to 32–128 bytes. The application enforces every version in the ring in one atomic Redis operation. Version buckets synchronize to the most restrictive state on each request, so dropping a previous key after the retention period does not reset the active bucket.

For rotation, deploy the new active key while retaining the previous key in the ring. In `.env`, quote the semicolon-separated value so the shell does not interpret it as a command separator: `AUTHCORE_RATE_LIMIT_HMAC_KEYS="v2=<new>;v1=<previous>"`. Keep previous keys for at least the longest possible bucket lifetime across all active policies (`burst * window / requests`, rounded up) plus the maximum progressive delay. Only then remove the old key. Removing an old key earlier creates new buckets and can reset the protection for identities whose older counters still existed.

Redis keys contain a domain-separated HMAC-SHA-256 pseudonym, key ID, policy and dimension; they do not contain raw email addresses, IP addresses, tenant IDs, sessions or device identifiers. HMAC protects low-entropy identifiers better than plain SHA-256, but Redis access must still be restricted and TLS/authentication enabled.

## Client IP and reverse proxies

By default, AuthCore uses the TCP peer address (`RemoteAddr`) and ignores `X-Forwarded-For`. Configure `AUTHCORE_RATE_LIMIT_TRUSTED_PROXIES` with exact proxy CIDRs only when AuthCore is behind proxies you operate. The resolver walks the forwarded chain from the trusted side and stops at the first untrusted address. Never configure `0.0.0.0/0` or trust arbitrary client-supplied forwarding headers. If the proxy chain is malformed, it safely falls back to the peer address.

## Responses, backoff and observability

A rejected request receives HTTP 429, a generic `rate_limit_exceeded` error, `Retry-After`, and the current IETF draft fields `RateLimit-Policy` and `RateLimit`. The policy field advertises the selected limiting quota and effective refill window; the current-limit field reports available quota and includes its retry window on throttled responses. Repeated attempts during a throttled burst can receive an exponentially increasing additional wait. `Retry-After` never undercuts the token's base refill time; the added progressive wait is capped by that dimension's `max_progressive_delay` and is anchored to the first rejection, so repeated attempts cannot extend one burst indefinitely. This does not sleep inside an HTTP handler. There is no permanent account lockout.

The limiter records aggregate allowed, rejected, backend-error and configuration-error counters through its Observer. The default in-memory metrics snapshot is available through `dependencies.RateLimiter.Metrics().Snapshot()` for the application's metrics integration. Logs include policy and failure information only; they never include raw identifiers.

## Integration tests

Run `make test-integration-redis` with Redis running and the new HMAC key settings present in `.env`. The integration suite covers token capacity, independent policies, multi-dimension atomicity, HMAC version overlap and concurrent requests. `make verify` covers formatting, unit tests, race detection, vet, build, dependency integrity and whitespace checks.
