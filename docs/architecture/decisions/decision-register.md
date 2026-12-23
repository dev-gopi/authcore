# AuthCore Architecture Decision Register

**Status:** Product and Engineering approvals recorded for the WP-A0 baseline; independent Security Owner review pending.
**Approval date:** 2026-12-23
**Source:** AuthCore Enterprise Architecture and Engineering Specification, revision 3.0 FINAL.

This register records approved architecture boundaries and identifies decisions that remain open. A proposed default is not an approved decision. A recorded Product/Engineering approval is not an independent security review.

## WP-A0 decisions accepted by Product and Engineering

| ID | Decision | Accepted baseline | Approval status | Implementation gate |
|---|---|---|---|---|
| ADR-0001 | Domain boundaries | Deployment > Realm > Tenant > Organization/Principal. Deployment, Realm and Tenant are distinct. Tenant context is trusted only when derived server-side. | Product and Engineering approved; Security review pending. | Use consistently in all future domain and data models. |
| ADR-0002 | Canonical issuer | Each Realm has a configured canonical HTTPS issuer. Never derive it from arbitrary Host or X-Forwarded-Host. Unknown hosts are rejected. The initial self-hosted profile uses an operator-configured issuer endpoint; additional realm/host routing must be explicit. | Product and Engineering approved; Security review pending. | Issuer and host-routing behavior must be tested before OAuth/OIDC release. |
| ADR-0003 | Tenant database isolation | RLS inventory for all tenant-owned tables, FORCE RLS where appropriate, transaction-local server-derived tenant context, separate least-privilege runtime and migration roles, tenant-scoped constraints, and runtime-role isolation tests. | Product and Engineering approved; Security review pending. | WP-A2 implementation remains blocked pending independent review and prerequisite decisions. |
| DEC-005 | Tenant lifecycle and deletion semantics | States are provisioning, active, suspended, deletion_pending and deleted. Suspension blocks access; deletion revokes tenant-scoped sessions, credentials and grants; audit retention is independent; tenant IDs are never reused. | Product and Engineering approved 2026-12-23; Security review pending. | WP-A2 tenant lifecycle schema and services. |
| DEC-004 | Realm/client identifier namespace and uniqueness | `client_id` is unique within a Realm; enforce `UNIQUE (realm_id, client_id)`. Internal client identifiers are immutable; redirect allowlists are per client. | Product and Engineering approved 2026-12-23; Security review pending. | Client schema implementation. |

## Decisions required before dependent implementation

| ID | Decision | Current position | Required before |
|---|---|---|---|
| DEC-006 | Cross-realm account linking | Open; define proof of control, trusted administrative linking, unlinking and audit semantics. | Federation/account-linking implementation. |
| DEC-007 | External subject identifier policy | Open; define stable public or pairwise subject behavior and privacy consequences. | WP-A4 OIDC behavior. |
| DEC-008 | Access-token format by client/resource | Specification recommends selecting JWT or opaque tokens by client and resource requirements; no blanket format is approved here. | WP-A4 protocol profile. |
| DEC-009 | First-party browser architecture | BFF is the recommended default for privileged first-party portals; final routing, cookie and CSRF contract remains to be approved. | WP-A3 and frontend authentication design. |
| DEC-010 | Cryptographic worker isolation | Separate process is the recommended production-grade boundary; residual risk of in-process key handling must be evaluated before selection. | WP-A8. |
| DEC-011 | KMS/HSM provider support | Exact providers, versions and workload authentication modes must be named and tested before support is claimed. | WP-A8. |
| DEC-012 | Auto-unseal recovery escrow | No hidden fallback. Decide whether independent offline recovery escrow is supported and how it is controlled. | WP-A8. |
| DEC-013 | Recovery objectives | Suggested planning targets are 15-minute RPO and 4-hour RTO; actual objectives require operational approval and restore evidence. | WP-A10. |
| DEC-014 | Device-signal retention | Minimize raw signal storage; retention and keyed-digest deletion require Privacy/Legal review. | WP-A6. |
| DEC-015 | Security verification target | ASVS 5.0.0 Level 2 baseline with selected Level 3 controls is the proposed target; formal verification scope remains to be approved. | WP-A12. |
| DEC-016 | Dynamic secret engine release conditions | Do not release an engine until upstream credential revocation and reconciliation behavior is tested. | WP-A11. |

## Governance and review gates

1. Product and Engineering approvals for ADR-0001 through ADR-0003 were recorded on 2026-12-23.
2. Independent Security Owner review remains pending. No independent security approval is claimed.
3. Privacy/Legal and Operations ownership remain unassigned.
4. Every decision that changes tenant boundaries, issuer semantics, key custody, authentication or authorization must be captured in an ADR with rationale, owner, review and migration consequences.
5. No downstream implementation may silently decide an open item listed above.
6. WP-A0 cannot be formally closed while its required independent security review and WP-A2 prerequisite decisions remain outstanding.

## WP-A0 current exit status

- Product and Engineering approval of ADR-0001, ADR-0002 and ADR-0003: recorded on 2026-12-23.
- Realm/client identifier uniqueness: approved by Product and Engineering on 2026-12-23.
- Tenant lifecycle and deletion semantics: approved by Product and Engineering on 2026-12-23.
- Domain and issuer baseline: accepted at Product/Engineering level.
- Tenant database isolation baseline: accepted at Product/Engineering level; implementation not yet started.
- Independent Security Owner appointment and review: pending.
- Privacy/Legal Owner and Operations Owner: not yet assigned.
- Cross-realm account linking and external subject identifier policy: deferred to dependent work packages.
- WP-A0: **open pending independent Security Owner review and remaining governance gates**.
- WP-A2: **blocked pending WP-A0 exit**.
