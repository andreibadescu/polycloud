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

- Cilium and Istio are required by the owner.
- Terraform for infrastructure as code (skill `terraform`); development work in containers (skill `dev-containers`).
- Nothing billable without an approved spend request; every billable resource carries expiry tags (COST-5).

## Checked facts

None yet.

## Gotchas

None yet. Add them from reviewed "proposed skill updates" in handbacks.
