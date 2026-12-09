---
name: gcp
description: "Google Cloud knowledge for Polycloud: scope, boundaries, decisions so far and checked facts. Load for any planning, coding, review or testing in this area."
---

# Google Cloud

- **Owner:** `gcp-engineer`.
- **Requirements:** TOP-1, TOP-2, PLAT-4, COST-5, COST-7, SEC-2.

## Scope

- Projects, regions and zones
- VPCs, subnets and firewall rules
- Workload identity federation for CI and workloads
- GKE clusters and node pools (with the Kubernetes platform engineer)
- Budgets and alerts (with the FinOps engineer)

## Not in scope

- Data services such as Cloud SQL, Firestore and Pub/Sub are owned by the data engineers; you are consulted on their Google Cloud side.
- The address plan and front door belong to the network engineer.

## Decisions so far

- At least two regions, three zones each (TOP-2).
- Terraform for infrastructure as code (skill `terraform`); development work in containers (skill `dev-containers`).
- Nothing billable without an approved spend request; every billable resource carries expiry tags (COST-5).

## Checked facts

Checked in December 2026. Check again before relying on prices.

- Every GKE cluster has a $0.10 per hour management fee. The free tier gives $74.40 a month per billing account, applied only to zonal and Autopilot clusters, so it covers one of them; regional Standard clusters always pay (cloud.google.com/kubernetes-engine/pricing).
- The $300 credit lasts 90 days (CON-2).
- Spot VMs are discounted by up to 91% and can be reclaimed at any time.

## Gotchas

None yet. Add them from reviewed "proposed skill updates" in handbacks.
