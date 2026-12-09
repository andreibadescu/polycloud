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

- Foundations: `docs/architecture/foundations.md`, with decisions 0001 to 0003, 0005 to 0008 and 0010 to 0013 in `docs/decisions/`.
- Kyverno is required by the owner; each business unit is a separate tenant (APP-1).
- Terraform for infrastructure as code (skill `terraform`); development work in containers (skill `dev-containers`).
- Nothing billable without an approved spend request. Every cloud resource carries an `expires` tag: `utc-YYYYMMDD-HHMM` for session resources, `idle` for persistent ones (COST-5, 0003).
- `make create-all` builds the whole lab and `make destroy-all` destroys it; every stack joins them through its `stack.yaml`. After 7 days without a session, the idle wipe deletes everything the lab created in the clouds (0005, 0012).

## Checked facts

None yet.

## Gotchas

- GitHub Actions artefact uploads don't keep file permissions, so tar executables before uploading them (actions/upload-artifact README). The cleanup workflow passes its binaries as one tar archive, checked by SHA-256 (design 3.8).
