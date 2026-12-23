# AuthCore Governance and Review Ownership

**Status:** Owner assignments recorded; independent security review pending
**Date:** 2026-12-23
**Applies to:** AuthCore architecture, implementation and release decisions

## Assigned ownership

| Responsibility | Assignment | Scope and limits |
|---|---|---|
| Product Owner | Project maintainer | Product scope, requirements, supported behavior and prioritization. |
| Engineering Owner | Project maintainer | Architecture, implementation, repository quality, migrations, compatibility and engineering delivery. |
| Security Owner | Independent security reviewer — not yet assigned | Threat-model review, security risk acceptance, cryptography/key-custody review and security sign-off. This role is intentionally unfilled until an independent reviewer is appointed. |
| Privacy/Legal Owner | Not yet assigned | Privacy impact assessment, jurisdictional requirements, retention and deletion approval. |
| Operations Owner | Not yet assigned | Deployment controls, backup/restore evidence, monitoring, incident runbooks and operational sign-off. |

The same project maintainer currently holds Product Owner and Engineering Owner responsibilities because AuthCore is in solo development. This is an explicit development-stage arrangement, not a claim of independent review or separation of duties.

## Approval and review rules

1. Owner assignment does not itself approve an ADR, security control, risk acceptance or release.
2. Product and engineering decisions must be recorded in the relevant ADR or decision log with an explicit approval date and rationale.
3. Security-sensitive decisions remain proposed until reviewed by an independent Security Owner. This includes the threat model, trust boundaries, tenant isolation, authentication, OAuth/OIDC, cryptography, Vault seal/key lifecycle and recovery.
4. The project maintainer must not mark independent security review as complete while the Security Owner role is unassigned.
5. Privacy/legal and operations approvals remain pending until the corresponding owners and evidence are available.
6. Any temporary exception must identify the affected requirement, threat, compensating control, expiry/review date and approving owner. An exception cannot waive a mandatory release gate from the engineering specification.

## WP-A0 status

- Domain glossary, threat model, trust-boundary register and data-classification draft: created.
- ADR-0001, ADR-0002 and ADR-0003: proposed; owner assignment recorded, individual approvals still to be documented.
- Product Owner and Engineering Owner: assigned to the project maintainer.
- Independent Security Owner review: pending.
- Privacy/legal and operations ownership: pending.

**WP-A0 is not formally closed.** It may close after the domain and issuer decisions are explicitly approved, the trust/domain documents are internally consistent, and the independent Security Owner review is completed or a documented pre-implementation review exception is approved. WP-A2 must not begin database implementation until its domain, issuer and tenant-isolation decisions are resolved.
