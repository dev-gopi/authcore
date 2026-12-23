# AuthCore Security Threat Model

**Status:** Product and Engineering baseline accepted; independent Security Owner review pending
**Specification:** AuthCore Engineering Specification, revision 3.0 FINAL
**Review:** Before each security-sensitive capability and before release

## 1. Scope

This model covers HTTP entry points, identity and tenant data, credentials, sessions/tokens, OAuth/OIDC and federation, authorization, device/authenticator management, AuthCore Vault, audit, workers, external providers, deployment operations and backup/recovery.

This document records threats and required controls. It does not claim that controls not yet implemented and tested are already effective.

## 2. Assets

| Asset | Examples | Security properties |
|---|---|---|
| Installation and realm identity | Deployment ID, realm IDs, canonical issuer, client namespace | Authenticity, integrity, availability |
| Human/workload identities | Profiles, identifiers, principals, memberships, service identities | Confidentiality, integrity, tenant isolation |
| Authentication material | Password verifiers, passkeys, OTP seeds, recovery codes | Confidentiality, integrity, anti-replay |
| Sessions/protocol artifacts | Browser sessions, refresh families, codes, access tokens, signing keys, JWKS state | Confidentiality, integrity, revocability, anti-replay |
| Authorization state | Roles, scopes, policies, grants, organization relationships | Integrity, least privilege, explainability |
| Tenant business data | Organizations, groups and tenant-owned records | Confidentiality, integrity, tenant isolation |
| Vault material | Secrets, ciphertext, DEKs/KEKs, seal material, recovery shares, KMS references | Confidentiality, integrity, key custody, availability |
| Audit/security events | Login events, admin actions, secret access, policy decisions | Integrity, attribution, retention |
| Operational assets | Configuration, deployment credentials, backups, logs, queues, provider credentials | Confidentiality, integrity, availability, recoverability |

## 3. Threat actors

- Anonymous internet attacker probing public endpoints and protocol handlers.
- Credential-stuffing, phishing or session-theft attacker targeting end users.
- Malicious/compromised tenant user or tenant administrator attempting cross-tenant or deployment-wide access.
- Compromised application, workload or service credential abusing granted scope.
- Compromised provider, federation metadata source or integration endpoint.
- Malicious/compromised operator with deployment, database, backup or key-management access.
- Attacker with access to a database dump, Redis snapshot, backup, log store or build artifact.
- Insider or accidental operator error causing unsafe configuration, key loss or data exposure.

## 4. Trust assumptions and non-assumptions

- The operator secures the host, network, TLS certificates and backups; AuthCore documents and validates its required configuration.
- A reverse proxy is trusted only when explicitly configured. Private IP ranges or forwarding headers alone do not establish trust.
- PostgreSQL and Redis are infrastructure dependencies, not substitutes for application authorization.
- Caller-supplied tenant/user/client/device/role values do not establish trusted identity context.
- A matching device fingerprint is not proof of credential possession, MFA or device ownership.
- A green unit-test run or local login is not production-readiness evidence.
- A provider, KMS/HSM or recovery mechanism is not supported until its exact configuration and failure behavior are tested.

## 5. STRIDE register

| Threat | Abuse case | Impact | Required controls/evidence |
|---|---|---|---|
| Spoofing | Stolen password/session, forged federation assertion, fake workload identity or issuer confusion | Account takeover or unauthorized token issuance | MFA/WebAuthn; exact issuer/audience/signature validation; secure session rotation; provider trust configuration; replay tests. |
| Tampering | Modify tenant IDs, redirects, policies, ciphertext, migration records or queued payloads | Cross-tenant access, policy bypass or secret corruption | Server-derived tenant context; exact redirect allowlists; AEAD/AAD; parameterized SQL; migration checksums; immutable policy versions; integrity-protected messages. |
| Repudiation | Privileged user denies changing a role, reading a secret or revoking a credential | Undetectable misuse and weak investigations | Named actors; request correlation; append-only/tamper-evident audit; independent forwarding/checkpoints; audit-failure tests. |
| Information disclosure | SQL/Redis/backup dump, error or log exposes credentials, tokens, personal data or another tenant's records | Account takeover, privacy breach or tenant compromise | Least privilege; RLS and object authorization; encryption; keyed pseudonyms; log redaction; data minimization; cross-tenant negative tests. |
| Denial of service | Login/OTP abuse, expensive hashing/crypto, oversized bodies or provider retry storm | Availability loss and resource exhaustion | Distributed rate limits; bounded body/concurrency; timeouts; backpressure; retry budgets; circuit breakers; mixed valid/invalid load tests. |
| Elevation of privilege | Tenant admin changes deployment policy; user changes another tenant's role; service account has broad DB rights | Administrative or cross-tenant compromise | Separation of duties; deny-by-default authorization; RLS on every tenant-owned table; app role never bypasses RLS; privileged-action tests. |

## 6. Additional high-priority scenarios

| ID | Scenario | Required prevention/detection |
|---|---|---|
| TM-01 | Host-header/forwarded-host poisoning changes issuer or redirect destination | Canonical issuer from validated configuration; proxy host allowlist; exact issuer/redirect checks; reject unknown Host. |
| TM-02 | Tenant substitution or IDOR reveals another tenant's record | Resolve tenant from authenticated context and ownership; composite tenant FKs; RLS; resource authorization; cross-tenant tests. |
| TM-03 | Redis outage disables abuse protection or causes unsafe fallback | Per-policy fail-open/closed; bounded 503; metrics/alerts; dependency-outage tests. |
| TM-04 | HMAC rotation resets rate-limit buckets or exposes identifiers | Version overlap; synchronized bucket state; no raw identifiers in keys/logs; rotation continuity tests. |
| TM-05 | Federation/JWKS/LDAP fetch enables SSRF or accepts malicious trust material | Egress controls; DNS/IP validation; TLS; issuer allowlists; signature/audience/expiry/replay checks; metadata refresh tests. |
| TM-06 | Audit outage allows privileged operation without durable evidence | Audit-before-release for high-risk actions; explicit fail-closed behavior; outbox replay and checkpoint verification. |
| TM-07 | Lost/compromised seal or recovery material exposes or permanently loses Vault data | Key hierarchy/purpose separation; one active seal strategy; controlled custody; tested recovery/rotation; no plaintext key persistence. |
| TM-08 | Backup/restore bypasses tenant, key or audit protections | Encrypted backups; separated access; isolated restore; verify migration version, key generation, audit chain and tenant isolation before cutover. |

## 7. Security invariants

1. Authentication and authorization are separate; authorization is server-side and deny-by-default.
2. Tenant identity is server-derived, transaction-scoped and enforced by application and database controls.
3. The runtime DB role is never superuser, table owner or `BYPASSRLS`.
4. Passwords, OTPs, recovery codes, tokens, private keys, plaintext Vault secrets and raw high-entropy device signals are never logged.
5. Protocol validation uses configured issuer, audience, allowlisted algorithms and exact redirect rules.
6. Rate limits and resource budgets apply before expensive or externally dependent work.
7. Security-sensitive events are attributable and auditable; audit failure behavior is explicit.
8. Rotation, revocation, recovery and deletion have tested semantics; no hidden recovery bypass is permitted.

## 8. Required evidence

- Positive and negative authentication, authorization and protocol tests.
- Cross-tenant repository, runtime-role RLS and IDOR tests.
- Replay, token rotation, revocation and key-version overlap tests.
- Dependency outage, timeout, retry, fail-open/closed and backpressure tests.
- Secret/PII leakage tests for logs, errors, traces, metrics and fixtures.
- Migration from empty database, supported upgrade, rollback/forward-fix and restore tests.
- Security review for high-risk changes and independent penetration testing before production release.

## 9. Ownership and approval

- Product Owner: Project maintainer; assigned.
- Engineering Owner: Project maintainer; assigned.
- Product and Engineering Owners approved ADR-0001, ADR-0002 and ADR-0003 on 2026-12-23, subject to independent Security Owner review.
- Realm/client identifier uniqueness and tenant lifecycle defaults were approved by Product and Engineering on 2026-12-23.
- Independent Security Owner: Not yet assigned; review is required for WP-A0 exit.
- Operations Owner: Not yet assigned; required before production operational sign-off.
- Privacy/Legal Owner: Not yet assigned; required before production retention and device-signal approval.

This threat model is an engineering risk baseline, not evidence that every listed control has been implemented or independently validated. WP-A0 remains open until independent security review and remaining governance gates are completed.
