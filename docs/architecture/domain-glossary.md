# AuthCore Domain Glossary

**Status:** Product and Engineering baseline accepted; independent Security Owner review pending
**Specification:** AuthCore Engineering Specification, revision 3.0 FINAL

This is the canonical vocabulary for Go domain packages, database schemas, API contracts, authorization, audit and operator documentation. It defines intended semantics; it does not claim that the features are implemented.

## Canonical hierarchy

```text
Deployment
└── Realm (identity and issuer namespace)
    └── Tenant (customer security and data boundary)
        ├── Organizations
        ├── User principals and human users
        ├── Application clients
        ├── Policies and grants
        └── Vault Spaces
```

A deployment may contain one or more realms. A realm may contain multiple tenants. Realm and Tenant are distinct concepts and must never be used interchangeably.

## Terms and invariants

| Term | Meaning | Rules |
|---|---|---|
| **Deployment** | One installed AuthCore control plane and data plane. | Owns installation identity, deployment-wide operational settings, seal state and recovery domain. Deployment administration is distinct from tenant administration. |
| **Realm** | An identity/protocol namespace with one canonical issuer identifier. | Client namespace, federation configuration and authentication policy are realm-scoped. The issuer is operator-configured and immutable after token issuance. |
| **Tenant** | Customer security, administration and data boundary within a realm. | Derived from trusted server-side authentication and resource ownership. A tenant ID in a request body, query or header is never proof of membership. |
| **Organization** | Business grouping within one tenant. | Membership and shared-resource grouping only; membership does not automatically grant access to every resource or Vault Space. |
| **Principal** | Typed authorization subject or resource owner. | May represent a user, organization, workload or system role. References are typed and backed by real foreign keys. |
| **User** | Human identity within a realm. | Has tenant-scoped memberships and realm-scoped identifiers. Email and phone are contact/verification identifiers, not universal identity keys. Account linking requires explicit proof or a trusted, audited administrative process. |
| **Application client** | Registered software application using AuthCore protocols. | Client identity and redirects follow an explicit realm/client namespace rule. A caller-supplied client ID is not authenticated client context. |
| **Vault Space** | Secret namespace owned by a user or organization principal. | Ownership and member grants are separate; every operation also checks tenant and path policy. |
| **Membership** | State- and time-bounded relationship to a tenant or organization. | Changes are explicit, auditable domain operations and invalidate relevant authorization decisions. |
| **Identifier** | Normalized typed value such as email or phone. | Uniqueness scope is explicit; verification state is separate from the value. An unverified identifier is not proof of identity. |

## Domain invariants

1. Deployment, Realm, Tenant, Organization, Principal and User are separate domain types.
2. Every tenant-owned record has explicit tenant ownership; it is never inferred from caller input.
3. A Principal is an authorization abstraction, not a replacement for its User, Organization or Workload record.
4. Organization membership is not blanket authorization to organization- or user-owned resources.
5. Tenant branding or custom domains do not silently create a new issuer or change an existing subject identifier.
6. User identifiers are normalized and scoped; account linking is separately authenticated and audited.
7. Protocol subject identifiers remain distinct from internal database primary keys.
8. Service modules use public module contracts rather than another module's private tables.

## Naming guidance

- Use explicit `deployment_id`, `realm_id` and `tenant_id` where required by ownership.
- Avoid ambiguous names such as `customer_id` when the value is actually a tenant, organization or user ID.
- Prefer typed principal references and real foreign keys over unvalidated polymorphic IDs.
- Do not use email as a universal user primary key.

## Application client identifier scope

An application client belongs to a Realm.

- `client_id` is unique within its Realm.
- Enforce `UNIQUE (realm_id, client_id)` in the database.
- Internal application client identifiers are immutable.
- Redirect URI and post-logout redirect URI allowlists are maintained per client and use exact matching.

This is the accepted Product and Engineering baseline. Independent Security Owner review remains pending.

## Tenant lifecycle

The canonical tenant lifecycle states are:

`provisioning`, `active`, `suspended`, `deletion_pending`, `deleted`

The following invariants apply:

- Suspension immediately blocks tenant-scoped access.
- A suspended tenant may be reactivated only through an authorized and audited operation.
- Deletion begins through `deletion_pending` and follows controlled retention and anonymization.
- Tenant-scoped sessions, credentials and grants are revoked during deletion.
- Audit evidence follows its own retention policy and is not automatically cascade-deleted.
- Deleted tenant identifiers are never reused.

## Decisions still required before dependent implementation

The following decisions remain open and must be recorded before dependent functionality is implemented:

1. Cross-realm account linking, proof of control, trusted administrative linking, unlinking and audit semantics. Resolve before federation and account-linking implementation.
2. External protocol subject identifier stability and public versus pairwise subject policy. Resolve before finalizing OIDC behavior in WP-A4.

The approved client identifier and tenant lifecycle decisions must not be silently changed by later schema or API implementation. Any material change requires an explicit ADR amendment.
