---
name: database
description: "Databases knowledge for Polycloud: scope, boundaries, decisions so far and checked facts. Load for any planning, coding, review or testing in this area."
---

# Databases

- **Owner:** `database-engineer`.
- **Requirements:** DATA-1 to DATA-5, DATA-8, DR-5.

## Scope

- PostgreSQL in all three forms: managed, in Kubernetes and on VMs, including Azure Database for PostgreSQL Flexible Server
- Distributed SQL with RPO 0 across clouds
- NoSQL, managed and self-hosted
- Redis or a compatible fork

## Not in scope

- Backups, restores and failover runbooks belong to the disaster recovery engineer; you are consulted.
- The cloud side of managed services: the cloud engineers are consulted.

## Decisions so far

- Foundations: `docs/architecture/foundations.md`, with decisions 0009 and 0012 in `docs/decisions/`.
- Each capability has one contract whatever its form, so one form can take over from another (DATA-1).
- Terraform for infrastructure as code (skill `terraform`); development work in containers (skill `dev-containers`).
- Nothing billable without an approved spend request. Every cloud resource carries an `expires` tag: `utc-YYYYMMDD-HHMM` for session resources, `idle` for persistent ones (COST-5, 0003).
- `make create-all` builds the whole lab and `make destroy-all` destroys it; every stack joins them through its `stack.yaml`. After 7 days without a session, the idle wipe deletes everything the lab created in the clouds, data included, and the next session starts from fresh synthetic data (DR-4, DR-8, 0005, 0012).

## Checked facts

Checked in December 2026. Check again before relying on prices.

- The personal homelab runs its own CloudNativePG; the lab never uses it (CON-3).

## Gotchas

None yet. Add them from reviewed "proposed skill updates" in handbacks.
