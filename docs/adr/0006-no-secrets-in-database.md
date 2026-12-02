# ADR 0006: No secrets in the database, so no column encryption

**Status:** accepted.

## Context
Rule 15 forbids persisting kubeconfigs, tokens, cloud or snapshot credentials in plaintext. Column encryption of
the PostgreSQL tables (audit `before`/`after`, idempotency `body`) was proposed to satisfy it.

## Decision
KubeStack persists no secrets at all, so there is nothing for column encryption to protect:
- `audit_records.before/after` hold engine-neutral domain values (name, version, tier, snapshot schedule). Server-side
  OIDC material (CA, admin group) is `json:"-"` and never reaches them (tested in `internal/server/server_test.go`,
  "audit record leaks OIDC material").
- `idempotency_keys.body` holds API responses, which never carry secrets (rule 15). Join tokens stay in the engine's
  Kubernetes Secret; responses only name it (ADR 0003).
- Credentials KubeStack needs (database URL, OIDC client secret) are Kubernetes Secrets mounted into the pod.

Encryption in transit is `sslmode=verify-full` in `DATABASE_URL`; at rest it is the database's storage encryption.

## Consequences
- Audit columns stay plain JSONB: queryable by operators and auditors, no key management or rotation in KubeStack.
- Any new field written to the audit trail or the idempotency body must not be a secret; add it as `json:"-"` or
  reference it by ID. Revisit this ADR if a feature ever has to persist a secret.
