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

Checked in December 2026.

- The `rhysd/actionlint:1.7.12` image at the `Makefile`'s digest bundles Alpine 3.23.3 and Python 3.12.12, both
  older than the current releases on 2026-11-14 (actionlint issue #779). The issue is a freshness report and names no
  advisory, and no vulnerability scan of the image has been checked. Run it only as `make lint` does: no network, the
  worktree read-only, user 65534 and no environment (`Makefile`; repo-skeleton plan, section 8).

## Gotchas

- A writable worktree lets a container redirect the worktree's `.git` file, which host git then follows
  (canonical/workshop#1139). So, through its mounts, a dev container must not be able to change anything the host
  runs, files that don't exist yet included; changes reach the host only through git on the host. The `dev-images`
  package decides the mechanism (repo-skeleton plan, section 8).
- Text searches over Makefiles catch mistakes, not deliberate tricks. `$(call shell,...)` runs the built-in without
  the `$(shell` or `${shell` form the searches look for, and `$(call $(v),...)` without the literal name at all (GNU
  make manual, "The call Function"). Text built at run time and parsed by `$(eval)` can do the same (GNU make
  manual, "The eval Function"). Mounts and code review guard against hostile content.
