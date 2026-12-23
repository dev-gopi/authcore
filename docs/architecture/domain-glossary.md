# AuthCore Domain Glossary

**Status:** Draft for WP-A0 review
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

## Items requiring approval

- Realm/client ID uniqueness and namespace rule.
- Tenant lifecycle and cross-realm account-linking semantics.
- Named security owner for approval of threat-model and trust-boundary changes.
