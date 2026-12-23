# ADR-0002: Canonical Issuer and Host Validation

- **Status:** Proposed; product and security-owner approval required
- **Date:** 2026-12-23

## Context

OAuth/OIDC issuer identity is a security identifier. Deriving it from arbitrary Host or X-Forwarded-Host values can create issuer confusion, token validation errors or hostile redirect behavior.

## Decision proposed

1. Every Realm has one configured canonical HTTPS issuer identifier.
2. The issuer is persisted and immutable after the Realm begins issuing tokens.
3. The API uses validated configuration for its external issuer; it never constructs the issuer from request Host or X-Forwarded-Host.
4. Nginx accepts only configured hostnames, removes untrusted forwarding headers and sets trusted proxy headers itself.
5. A custom domain is explicitly mapped to a Realm and certificate.
6. Unknown Host values are rejected. Client redirect and post-logout redirect URIs use separate exact allowlists.
7. The initial self-hosted deployment uses one operator-configured HTTPS issuer endpoint; multi-realm routing is explicit and is not inferred from tenant branding.

## Consequences

- Issuer configuration validation and exact-comparison tests are required.
- Host allowlisting and trusted-proxy configuration are part of deployment guidance.
- Custom-domain support requires explicit realm mapping, certificate management and tests.

## Approval

- Product owner: Pending
- Engineering owner: Pending
- Security owner: Pending
