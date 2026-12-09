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

- Foundations: `docs/architecture/foundations.md`, with decisions 0004, 0006, 0007, 0008 and 0010 to 0012 in `docs/decisions/`.
- You are consulted on every plan that touches identity, secrets or exposure.
- The lab is isolated from the personal homelab and from any employer's accounts (SEC-9).
- Terraform for infrastructure as code (skill `terraform`); development work in containers (skill `dev-containers`).
- Nothing billable without an approved spend request. Every cloud resource carries an `expires` tag: `utc-YYYYMMDD-HHMM` for session resources, `idle` for persistent ones (COST-5, 0003).
- `make create-all` builds the whole lab and `make destroy-all` destroys it; every stack joins them through its `stack.yaml`. After 7 days without a session, the idle wipe deletes everything the lab created in the clouds (0005, 0012).

## Checked facts

None yet.

## Gotchas

None yet. Add them from reviewed "proposed skill updates" in handbacks.
