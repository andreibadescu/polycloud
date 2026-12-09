---
name: security
description: "Security knowledge for Polycloud: scope, boundaries, decisions so far and checked facts. Load for any planning, coding, review or testing in this area."
---

# Security

- **Owner:** `security-engineer`.
- **Requirements:** SEC-1 to SEC-9, REPO-5, REPO-7.

## Scope

- Identity and federation, with no long-lived credentials
- Secrets management
- Supply chain: signing, SBOMs, scanning, provenance
- Security admission policies (Kyverno)
- Runtime threat detection and benchmarks

## Not in scope

- Attack simulations (red team) come at the end of the project, after it is built, and follow the rules of engagement (SEC-8).

## Decisions so far

- You are consulted on every plan that touches identity, secrets or exposure.
- The lab is isolated from the personal homelab and from any employer's accounts (SEC-9).
- Terraform for infrastructure as code (skill `terraform`); development work in containers (skill `dev-containers`).
- Nothing billable without an approved spend request; every billable resource carries expiry tags (COST-5).

## Checked facts

None yet.

## Gotchas

None yet. Add them from reviewed "proposed skill updates" in handbacks.
