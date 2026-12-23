# AuthCore Data Classification Standard

**Status:** Draft; security-owner and privacy/legal review required
**Specification:** AuthCore Engineering Specification, revision 3.0 FINAL

This proposed classification is the baseline for schemas, APIs, logs, traces, metrics,
queues, backups, support tooling and data-retention decisions. The classification applies
to the data itself, not merely to the storage system.

## Classification levels

| Level | Meaning | Examples | Minimum handling |
|---|---|---|---|
| **Public** | Approved for unauthenticated disclosure. | Public documentation, published discovery metadata, explicitly public product information. | Integrity protection; publish only through approved routes. Do not place secrets or tenant-private metadata in this class. |
| **Internal** | Not intended for public disclosure; exposure has limited operational impact. | Internal service topology, non-sensitive deployment metadata, aggregated health metrics without user/tenant identifiers. | Authenticated staff/service access; do not expose through public endpoints; redact infrastructure details where practical. |
| **Confidential** | Personal, tenant or security-operational data whose disclosure can harm a person or customer. | User profiles, verified/unverified email and phone, tenant and organization membership, authorization decisions, device metadata, identifiable audit events, support records. | Least-privilege access; encryption in transit and at rest; tenant isolation; data minimization; access auditing; approved retention and deletion. |
| **Restricted** | Credentials, cryptographic material or data that enables account takeover, secret disclosure or control-plane compromise. | Password verifiers, OTP seeds, recovery-code verifiers, session/refresh/access tokens, authorization codes, private signing keys, Vault plaintext, DEKs/KEKs, seal/recovery material and provider credentials. | Strongest access separation; encryption and purpose separation; no logging/tracing/metric inclusion; short-lived handling where possible; explicit rotation/revocation/destruction; audited access; protected backup/recovery. |

## Classification rules

1. Use the highest classification of any field contained in an aggregate record or event.
2. A hash or encrypted representation is not automatically Public or Internal. Password verifiers, token hashes, HMAC identifiers and ciphertext metadata remain classified according to the harm enabled by exposure.
3. Tenant ownership is an authorization dimension independent of classification. Confidential or Restricted data still requires tenant and object authorization.
4. Identifiable audit events are Confidential. Audit integrity requirements remain high even where event payloads are minimized.
5. Logs, traces, metrics and error messages must not contain Restricted data. Confidential identifiers are omitted or replaced with purpose-specific keyed pseudonyms where operational correlation is required.
6. Raw high-entropy device signals are not retained by default. Any device-derived digest requires a documented purpose, key versioning, access control, retention and deletion behavior.
7. Redis is not a system of record for identity, authorization or secret material. Do not place plaintext credentials or Vault secrets in Redis.
8. Backups inherit the highest classification of the data they contain and require separate access controls, encryption and restore testing.

## Storage and transfer requirements

- Encrypt Confidential and Restricted data in transit and at rest according to the deployment profile.
- Restrict access by service identity and least privilege; database access must additionally enforce tenant isolation.
- Use dedicated cryptographic keys and purpose separation for credential, token, identifier and Vault use cases.
- Keep secret values out of application configuration files, source control, build logs and diagnostic output.
- External transfers require an approved provider, authenticated transport, explicit data fields, timeouts and documented purpose.

## Retention and deletion decisions still open

This classification does not establish a legal retention schedule. Before production, the product/security/privacy owners must define retention by data category, deletion and anonymization behavior, legal-hold handling, backup expiry, audit retention and cryptographic-erasure semantics. Device-signal retention requires a separate privacy assessment.

## Approval

- Engineering owner: Pending
- Security owner: Pending
- Privacy/legal owner: Pending
