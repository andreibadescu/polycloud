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

- Cluster API manages clusters wherever a provider supports it; the cluster running it can be rebuilt or moved (PLAT-2).
- Serving traffic never depends on the management plane (AV-6).
- Terraform for infrastructure as code (skill `terraform`); development work in containers (skill `dev-containers`).
- Nothing billable without an approved spend request; every billable resource carries expiry tags (COST-5).

## Checked facts

None yet.

## Gotchas

None yet. Add them from reviewed "proposed skill updates" in handbacks.
