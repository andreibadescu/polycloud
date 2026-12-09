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

- Every data store has a tier, and so a stated RPO and RTO (DR-1).
- Terraform for infrastructure as code (skill `terraform`); development work in containers (skill `dev-containers`).
- Nothing billable without an approved spend request; every billable resource carries expiry tags (COST-5).

## Checked facts

None yet.

## Gotchas

None yet. Add them from reviewed "proposed skill updates" in handbacks.
