---
name: developer-platform
description: "Developer platform knowledge for Polycloud: scope, boundaries, decisions so far and checked facts. Load for any planning, coding, review or testing in this area."
---

# Developer platform

- **Owner:** `developer-platform-engineer`.
- **Requirements:** PLAT-5, PLAT-6, PLAT-7, PLAT-8.

## Scope

- Golden paths and self-service: a service, database, topic, queue or bucket by declaration
- Multi-tenancy: tenant fences, quotas, virtual clusters
- Progressive delivery and feature flags
- Kyverno policies for tenancy and platform conventions

## Not in scope

- Security admission policies belong to the security engineer.
- The data capabilities behind the golden paths belong to the data engineers.

## Decisions so far

- Kyverno is required by the owner; each business unit is a separate tenant (APP-1).
- Terraform for infrastructure as code (skill `terraform`); development work in containers (skill `dev-containers`).
- Nothing billable without an approved spend request; every billable resource carries expiry tags (COST-5).

## Checked facts

None yet.

## Gotchas

None yet. Add them from reviewed "proposed skill updates" in handbacks.
