---
name: disaster-recovery
description: "Disaster recovery knowledge for Polycloud: scope, boundaries, decisions so far and checked facts. Load for any planning, coding, review or testing in this area."
---

# Disaster recovery

- **Owner:** `disaster-recovery-engineer`.
- **Requirements:** DR-1 to DR-9, DATA-7.

## Scope

- Backups following 3-2-1-1-0 and the immutable copy
- The restore every session starts with, and its timing (DR-4)
- Failover and failback runbooks
- Measuring RPO and RTO

## Not in scope

- Running the data stores belongs to the data engineers.

## Decisions so far

- Foundations: `docs/architecture/foundations.md`, with decisions 0009 and 0012 in `docs/decisions/`.
- Every data store has a tier, and so a stated RPO and RTO (DR-1).
- Terraform for infrastructure as code (skill `terraform`); development work in containers (skill `dev-containers`).
- Nothing billable without an approved spend request. Every cloud resource carries an `expires` tag: `utc-YYYYMMDD-HHMM` for session resources, `idle` for persistent ones (COST-5, 0003).
- `make create-all` builds the whole lab and `make destroy-all` destroys it; every stack joins them through its `stack.yaml`. After 7 days without a session, the idle wipe deletes everything the lab created in the clouds, backups included, so the immutable copy's retention is no longer than the idle period (DR-3). The next session starts from fresh synthetic data (DR-4, DR-8, 0005, 0012).

## Checked facts

None yet.

## Gotchas

None yet. Add them from reviewed "proposed skill updates" in handbacks.
