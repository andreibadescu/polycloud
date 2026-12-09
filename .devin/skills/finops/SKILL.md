---
name: finops
description: "FinOps knowledge for Polycloud: scope, boundaries, decisions so far and checked facts. Load for any planning, coding, review or testing in this area."
---

# FinOps

- **Owner:** `finops-engineer`.
- **Requirements:** COST-1 to COST-8, OBS-7.

## Scope

- Budgets and alerts in every cloud
- The expiry tag on every billable resource and the cleanup job that deletes anything past it
- The leftover check after every teardown
- Cost per session, per site and per tenant

## Not in scope

- The resources themselves belong to their engineers; you are consulted on anything billable.

## Decisions so far

- At most $100 a month, $250 in a planned showcase month, $5 a month for what persists (COST-1, COST-2, COST-4).
- Nothing billable without the owner's approved spend request.
- Terraform for infrastructure as code (skill `terraform`); development work in containers (skill `dev-containers`).
- Nothing billable without an approved spend request; every billable resource carries expiry tags (COST-5).

## Checked facts

Checked in December 2026. Check again before relying on prices.

- Credits: Azure $200 for 30 days, Google Cloud $300 for 90 days, AWS up to $200 for 6 months (CON-2).
- The usual surprise bills: NAT gateways, public IPv4 addresses, load balancers and disks left behind by Kubernetes, managed logging add-ons, traffic between clouds.

## Gotchas

None yet. Add them from reviewed "proposed skill updates" in handbacks.
