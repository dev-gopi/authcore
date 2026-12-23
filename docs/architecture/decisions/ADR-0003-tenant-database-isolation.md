# ADR-0003: Database-Enforced Tenant Isolation

- **Status:** Accepted by Product Owner and Engineering Owner; independent Security Owner review pending; implementation belongs to WP-A2
- **Date:** 2026-12-23

## Context

Application-only tenant filters are vulnerable to omission, unsafe joins and future code paths that forget an ownership predicate. Tenant isolation must be enforced at repository and database layers.

## Decision

1. Every tenant-owned table is included in an explicit RLS inventory.
2. RLS is enabled and `FORCE ROW LEVEL SECURITY` is applied to every tenant-owned table.
3. Missing, malformed or unknown tenant context fails closed.
4. Tenant context is set transaction-locally only after trusted server-side tenant resolution, using `SET LOCAL` in the same transaction as tenant data access.
5. Runtime `authcore_app` is not a superuser, table owner or `BYPASSRLS` role.
6. A separate migration role owns application schema objects; runtime application code cannot execute migrations or create schema objects.
7. Tenant-scoped foreign keys include tenant ownership columns where needed to prevent cross-tenant references.
8. RLS tests execute with actual runtime credentials, not a superuser or migration connection.

## Consequences

- Repositories use a transaction helper that sets tenant context and keeps tenant queries in that transaction.
- Connection-pool reuse cannot leak tenant context between requests.
- Migration tests verify ownership, role attributes, grants, RLS enablement and cross-tenant denial.
- Background jobs establish trusted tenant context explicitly.


## Approval record

- Product Owner: Approved by the project maintainer on 2026-12-23.
- Engineering Owner: Approved by the project maintainer on 2026-12-23.
- Independent Security Owner: Pending appointment and independent review.
- Approval scope: Product and Engineering acceptance of the architecture decision.
- Security limitation: This approval is not an independent security review or production security sign-off.
- Implementation gate: WP-A2 implementation remains blocked until the required independent review and prerequisite decisions are recorded.
