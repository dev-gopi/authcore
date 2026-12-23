# ADR-0001: Separate Deployment, Realm and Tenant Boundaries

- **Status:** Accepted by Product Owner and Engineering Owner; independent Security Owner review pending
- **Date:** 2026-12-23

## Context

Installation-wide operational/cryptographic state, identity/protocol namespaces and customer data isolation are different security concerns. Treating Realm and Tenant as synonyms creates ambiguity in issuer identity, client namespace, authorization and data ownership.

## Decision

1. A Deployment represents one installed AuthCore control plane/data plane and operational key domain.
2. A Deployment may contain one or more Realms.
3. A Realm is an identity/protocol namespace with one canonical HTTPS issuer.
4. A Realm may contain multiple Tenants.
5. A Tenant is the customer security, administration and data boundary.
6. Organizations exist within a Tenant; user, organization and workload authorization subjects are represented by typed Principals.
7. Tenant context is resolved from trusted server-side authentication and resource ownership; caller-supplied tenant IDs never establish trust.

## Consequences

- Database keys and foreign keys preserve deployment/realm/tenant relationships.
- Realm issuer and client namespace rules are stable before protocol endpoints are implemented.
- Authorization and RLS consistently enforce tenant boundaries.
- Cross-realm account linking requires explicit proof and audit.

## Alternatives rejected

- Using Realm and Tenant as interchangeable names.
- Using an email address as a global user primary key.
- Inferring tenant membership from request payloads or headers.

## Approval record

- Product Owner: Approved by the project maintainer on 2026-12-23.
- Engineering Owner: Approved by the project maintainer on 2026-12-23.
- Independent Security Owner: Pending appointment and independent review.
- Approval scope: Product and engineering acceptance of the architecture decision.
- Security limitation: This approval is not an independent security review or production security sign-off.
- Implementation gate: WP-A2 implementation remains blocked until the required independent review and prerequisite decisions are recorded.
