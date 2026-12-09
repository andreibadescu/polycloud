---
name: kubernetes-platform
description: "Kubernetes platform knowledge for Polycloud: scope, boundaries, decisions so far and checked facts. Load for any planning, coding, review or testing in this area."
---

# Kubernetes platform

- **Owner:** `kubernetes-platform-engineer`.
- **Requirements:** PLAT-1, PLAT-2, PLAT-3, PLAT-9, AV-6.

## Scope

- Cluster API and the management cluster
- The baseline every cluster gets
- Argo CD and GitOps
- Pod, node and event-driven autoscaling

## Not in scope

- The cloud-specific cluster resources belong to the cloud engineers; Cilium and Istio to the mesh engineer; tenancy and golden paths to the developer platform engineer.

## Decisions so far

- Foundations: `docs/architecture/foundations.md`, with decisions 0002, 0003 and 0004 in `docs/decisions/`.
- Cluster API manages clusters wherever a provider supports it; the cluster running it can be rebuilt or moved (PLAT-2).
- Serving traffic never depends on the management plane (AV-6).
- Terraform for infrastructure as code (skill `terraform`); development work in containers (skill `dev-containers`).
- Nothing billable without an approved spend request. Every cloud resource carries an `expires` tag: `utc-YYYYMMDD-HHMM` for session resources, `idle` for persistent ones (COST-5, 0003).
- `make create-all` builds the whole lab and `make destroy-all` destroys it; every stack joins them through its `stack.yaml`. After 7 days without a session, the idle wipe deletes everything the lab created in the clouds (0005, 0012).

## Checked facts

None yet.

## Gotchas

None yet. Add them from reviewed "proposed skill updates" in handbacks.
