---
name: shop
description: "Shop knowledge for Polycloud: scope, boundaries, decisions so far and checked facts. Load for any planning, coding, review or testing in this area."
---

# Shop

- **Owner:** `shop-engineer`.
- **Requirements:** APP-1 to APP-7, DR-9.

## Scope

- The shop business unit: its services, journeys (browse, cart, checkout, payment), resilience patterns, correctness checks and simulated third parties

## Not in scope

- The platform the shop runs on belongs to the platform team.

## Decisions so far

- Foundations: `docs/architecture/foundations.md`, with decisions 0002, 0003, 0006 and 0007 in `docs/decisions/`.
- The shop is the first business unit; streaming, social and the neobank come later (APP-1).
- Services are polyglot (APP-2); Tier 0 money paths are written in this repository (APP-3).
- All data is synthetic (APP-7).
- Terraform for infrastructure as code (skill `terraform`); development work in containers (skill `dev-containers`).
- Nothing billable without an approved spend request. Every cloud resource carries an `expires` tag: `utc-YYYYMMDD-HHMM` for session resources, `idle` for persistent ones (COST-5, 0003).
- `make create-all` builds the whole lab and `make destroy-all` destroys it; every stack joins them through its `stack.yaml`. After 7 days without a session, the idle wipe deletes everything the lab created in the clouds (0005, 0012).

## Checked facts

None yet.

## Gotchas

None yet. Add them from reviewed "proposed skill updates" in handbacks.
