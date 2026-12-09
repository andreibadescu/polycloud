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

- Availability tiers and how they are measured: docs/requirements.md section 2.
- You are consulted on every plan that creates something that runs.
- Terraform for infrastructure as code (skill `terraform`); development work in containers (skill `dev-containers`).
- Nothing billable without an approved spend request; every billable resource carries expiry tags (COST-5).

## Checked facts

Checked in December 2026. Check again before relying on prices.

- The personal homelab already uses healthchecks.io and ntfy; the lab uses its own checks and topics (SEC-9).

## Gotchas

None yet. Add them from reviewed "proposed skill updates" in handbacks.
