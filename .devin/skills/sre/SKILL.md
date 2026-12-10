---
name: sre
description: "SRE knowledge for Polycloud: scope, boundaries, decisions so far and checked facts. Load for any planning, coding, review or testing in this area."
---

# SRE

- **Owner:** `sre`.
- **Requirements:** AV-1 to AV-7, OBS-1 to OBS-7.

## Scope

- Observability: OpenTelemetry, Prometheus, Grafana, logs and traces, dashboards as code, the outside watcher
- SLOs, error budgets and burn-rate alerts
- Runbooks, incident practice, postmortems and the status page

## Not in scope

- Chaos experiments and load tests come at the end of the project.

## Decisions so far

- Foundations: `docs/architecture/foundations.md`, with decisions 0008, 0009, 0010, 0012 and 0013 in `docs/decisions/`.
- Availability tiers and how they are measured: docs/requirements.md section 2.
- You are consulted on every plan that creates something that runs.
- Terraform for infrastructure as code (skill `terraform`); development work in containers (skill `dev-containers`).
- Nothing billable without an approved spend request. Every cloud resource carries an `expires` tag: `utc-YYYYMMDD-HHMM` for session resources, `idle` for persistent ones (COST-5, 0003).
- `make create-all` builds the whole lab and `make destroy-all` destroys it; every stack joins them through its `stack.yaml`. After 7 days without a session, the idle wipe deletes everything the lab created in the clouds (0005, 0012).

## Checked facts

Checked in December 2026. Check again before relying on prices.

- The personal homelab already uses healthchecks.io and ntfy; the lab uses its own checks and topics (SEC-9).

## Gotchas

- **Reading CI** of the public repository: run and job conclusions are readable through the REST API without a
  token; run pages need a sign-in, job logs a token (the `repo` scope is enough), and job summaries have no API.
  The packages API needs `read:packages`, which `gh`'s default scopes (`repo`, `read:org`, `gist`) lack (GitHub
  Docs, gh manual, cli/cli#11356; 2026-12-10).
- **Re-runs:** "Re-run failed jobs" re-runs only the failed jobs, matrix legs included, and their dependents, so
  legs can end with different run attempts, and it can still download artifacts an earlier attempt uploaded;
  "Re-run all jobs" can't (GitHub Docs; actions/upload-artifact#323, #585; 2026-12-10).
