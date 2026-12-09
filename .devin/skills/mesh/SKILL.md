---
name: mesh
description: "Service mesh and cluster networking knowledge for Polycloud: scope, boundaries, decisions so far and checked facts. Load for any planning, coding, review or testing in this area."
---

# Service mesh and cluster networking

- **Owner:** `mesh-engineer`.
- **Requirements:** NET-2, NET-3, SEC-1.

## Scope

- Cilium in every cluster: network policy (default deny), flow visibility, Cluster Mesh experiments
- Istio across clusters and clouds: mutual TLS, locality-aware failover, fault injection

## Not in scope

- The overlay and address plan belong to the network engineer.

## Decisions so far

- Foundations: `docs/architecture/foundations.md`, with decision 0004 in `docs/decisions/`.
- Cilium and Istio are required by the owner.
- Terraform for infrastructure as code (skill `terraform`); development work in containers (skill `dev-containers`).
- Nothing billable without an approved spend request. Every cloud resource carries an `expires` tag: `utc-YYYYMMDD-HHMM` for session resources, `idle` for persistent ones (COST-5, 0003).
- `make create-all` builds the whole lab and `make destroy-all` destroys it; every stack joins them through its `stack.yaml`. After 7 days without a session, the idle wipe deletes everything the lab created in the clouds (0005, 0012).

## Checked facts

None yet.

## Gotchas

None yet. Add them from reviewed "proposed skill updates" in handbacks.
