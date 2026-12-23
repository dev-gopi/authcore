# AuthCore Trust-Boundary Register

**Status:** Product and Engineering baseline accepted; independent Security Owner review pending
**Specification:** AuthCore Engineering Specification, revision 3.0 FINAL

Every boundary must define authentication, authorization, transport protection, input validation, rate limits, timeouts, error handling, audit and data classification before the connected feature is released.

| ID | Boundary | Required controls |
|---|---|---|
| TB-01 | Internet/browser to Nginx | TLS; configured hostname allowlist; reject unknown hosts; strip untrusted forwarding headers; request/body limits; timeouts and edge abuse controls. |
| TB-02 | Nginx to Go API | Private exposure; explicitly trusted proxy configuration; validate method, content type, body size and route; issuer comes from validated configuration, not Host or X-Forwarded-Host. |
| TB-03 | Go API to PostgreSQL | Dedicated least-privilege runtime role; role is not owner, superuser or BYPASSRLS; tenant context is server-derived and transaction-local; RLS with FORCE on every tenant-owned table; parameterized queries and bounded pool/timeouts. |
| TB-04 | Go API to Redis | Authenticated private Redis; TLS on untrusted networks; namespace isolation; no canonical identity/authorization truth held only in cache; HMAC pseudonyms for sensitive rate-limit dimensions; bounded commands/timeouts. |
| TB-05 | API/worker to external providers | Explicit provider configuration; TLS validation; egress allowlists and SSRF defenses; response-size/time limits; retry budgets/circuit breakers; protected secret references and audited provider changes. |
| TB-06 | Human administrator to Admin Console/CLI | Named identities; strong MFA; separate privileged sessions; least privilege and separation of duties; re-authentication for high-risk actions; audited administrative changes. |
| TB-07 | Workload client to Vault API | Workload authentication; short-lived/scoped credentials; tenant and path authorization; deny by default; secret redaction and audit-before-release for protected operations. |
| TB-08 | API node to worker/coordination system | Authenticated service identity; schema validation; idempotency; bounded retries/payloads; integrity-protected tenant context; no privilege elevation from message fields. |
| TB-09 | Application roles to audit/backup storage | Restricted access; encryption in transit/at rest; tamper-evident audit checkpoints; separate backup access; restore validation and retention rules. |
| TB-10 | Individual/organization Vault Spaces | Explicit owner and grants; tenant check on every operation; path-level policy; no implied permission from organization membership; audit sensitive reads/writes. |

## Global trust rules

1. Data crossing a boundary is untrusted until validated for that boundary.
2. Authentication does not imply authorization; authorization is server-side for each resource and action.
3. Tenant context comes from authenticated server-side context and resource ownership, never caller-controlled tenant IDs.
4. Never derive the canonical issuer from arbitrary `Host` or `X-Forwarded-Host` headers.
5. Passwords, OTPs, recovery codes, tokens, private keys, plaintext Vault secrets and raw high-entropy device signals never appear in logs, metrics, traces or errors.
6. Failure behavior is explicit per operation; security-sensitive operations fail closed when a required security control is unavailable.
7. Provider calls, retries, parsers, request bodies, queues and cryptographic work are bounded.
8. Each boundary has an owner and testable controls before production use.

Documentation does not prove enforcement. Each row requires runtime wiring, negative tests, dependency-failure tests where applicable, audit evidence and a runbook.
