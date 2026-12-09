---
name: finops
description: "FinOps knowledge for Polycloud: scope, boundaries, decisions so far and checked facts. Load for any planning, coding, review or testing in this area."
---

# FinOps

- **Owner:** `finops-engineer`.
- **Requirements:** COST-1 to COST-8, OBS-7.

## Scope

- Budgets and alerts in every cloud
- The expiry tag on every resource, the cleanup job that deletes anything past it, and the idle wipe
- The leftover check after every teardown
- Cost per session, per site and per tenant

## Not in scope

- The resources themselves belong to their engineers; you are consulted on anything billable.

## Decisions so far

- Foundations: `docs/architecture/foundations.md`, with decisions 0002, 0003, 0005, 0007, 0008 and 0010 to 0013 in `docs/decisions/`.
- At most $100 a month, $250 in a planned showcase month, $5 a month for what persists (COST-1, COST-2, COST-4).
- Terraform for infrastructure as code (skill `terraform`); development work in containers (skill `dev-containers`).
- Nothing billable without an approved spend request.
- Tags: seven mandatory keys, `project`, `session`, `site`, `tenant`, `package`, `stack` and `expires`. `session` is `s-YYYYMMDD-NN` or `persistent`. `expires` is `utc-YYYYMMDD-HHMM` for session resources, or `idle` for persistent ones (bootstrap and baseline stacks); the plan check refuses `idle` in a session stack (0003, design 3.4).
- Hourly cleanup classes, evaluated in this order for each resource: 1. excluded (what existed before the lab, what the provider owns, and anything unmarked that isn't billable), never deleted; 2. `expires=idle`, kept until the wipe; 3. expired, deleted; 4. unmarked, billable, in a session scope and older than the grace period, deleted (design 3.8, 0008).
- The idle wipe runs once the cost policy's idle period (7 days) has passed without a session. It deletes in this order: session resources; persistent data and exports; budgets, alerts and policies; the inventory; the other identities; the cleanup's own trust; last, its own identity (0012, design 2.3, 3.8).
- Onboarding is `make create-all`, not a runbook. `make destroy-all` runs the same wipe as the idle path (0012, 0013).
- Budgets: per cloud, one on gross cost that alerts before credits, plus one on net cost for COST-1 (0008, design 2.7).

## Checked facts

Checked in December 2026. Check again before relying on prices.

- Credits: Azure $200 for 30 days, Google Cloud $300 for 90 days, AWS up to $200 for 6 months (CON-2).
- The usual surprise bills: NAT gateways, public IPv4 addresses, load balancers and disks left behind by Kubernetes, managed logging add-ons, traffic between clouds.
- Budgets include credits by default: AWS's `IncludeCredit` is true, and Google Cloud subtracts all credits. So the gross budgets set `IncludeCredit=false` and `EXCLUDE_ALL_CREDITS`. Azure's cost data is gross already (AWS Budgets API; Google Cloud budgets docs; design 2.7).
- Cost Explorer API requests cost $0.01 each (AWS Cost Explorer pricing).

## Gotchas

None yet. Add them from reviewed "proposed skill updates" in handbacks.
