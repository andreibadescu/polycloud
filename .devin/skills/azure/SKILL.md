---
name: azure
description: "Azure knowledge for Polycloud: scope, boundaries, decisions so far and checked facts. Load for any planning, coding, review or testing in this area."
---

# Azure

- **Owner:** `azure-engineer`.
- **Requirements:** TOP-1, TOP-2, PLAT-4, COST-5, COST-7, SEC-2.

## Scope

- The subscription, resource groups, regions and availability zones
- VNets, subnets, NSGs and routing
- Entra ID workload identity and federation for CI and workloads
- AKS clusters and node pools (with the Kubernetes platform engineer)
- Azure budgets and alerts (with the FinOps engineer)

## Not in scope

- Data services such as PostgreSQL Flexible Server, Cosmos DB, Service Bus and Event Hubs are owned by the data engineers; you are consulted on their Azure side.
- The address plan and front door belong to the network engineer.

## Decisions so far

- At least two regions, three availability zones each (TOP-2).
- Terraform for infrastructure as code (skill `terraform`); development work in containers (skill `dev-containers`).
- Nothing billable without an approved spend request; every billable resource carries expiry tags (COST-5).

## Checked facts

Checked in December 2026. Check again before relying on prices.

- The AKS Free tier has no control-plane fee; the Standard tier costs $0.10 per cluster-hour (learn.microsoft.com/azure/aks/free-standard-pricing-tiers).
- The system node pool can't run on spot; user node pools can.
- The $200 credit lasts only 30 days from sign-up (CON-2); the 12-month free amounts include a B1ms PostgreSQL Flexible Server.
- Cosmos DB's free tier (1,000 RU/s, 25 GB) lasts for the life of one account per subscription and must be chosen at creation.

## Gotchas

None yet. Add them from reviewed "proposed skill updates" in handbacks.
