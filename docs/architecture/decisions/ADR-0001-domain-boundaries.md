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

## Accepted client and tenant lifecycle constraints

### Application client identifiers

- `client_id` is unique within its Realm, not globally across all Realms.
- Enforce the database constraint `UNIQUE (realm_id, client_id)`.
- Internal application client identifiers are immutable.
- Redirect URI and post-logout redirect URI allowlists belong to each individual client and use exact matching.

### Tenant lifecycle

The accepted tenant lifecycle states are:

`provisioning`, `active`, `suspended`, `deletion_pending`, `deleted`

The following invariants apply:

1. Suspension immediately blocks tenant-scoped access.
2. A suspended tenant may return to active only through an authorized and audited reactivation operation.
3. Deletion begins through `deletion_pending`, allowing controlled retention and anonymization.
4. Tenant-scoped sessions, credentials and grants are revoked during deletion.
5. Audit evidence follows its own retention policy and is not automatically cascade-deleted with tenant records.
6. A deleted tenant identifier is never reused.

These decisions are accepted by the Product Owner and Engineering Owner. Independent Security Owner review remains pending.


## Approval record

- Product Owner: Approved by the project maintainer on 2026-12-23.
- Engineering Owner: Approved by the project maintainer on 2026-12-23.
- Independent Security Owner: Pending appointment and independent review.
- Approval scope: Product and Engineering acceptance of the architecture decision.
- Security limitation: This approval is not an independent security review or production security sign-off.
- Implementation gate: WP-A2 implementation remains blocked until the required independent review and prerequisite decisions are recorded.
