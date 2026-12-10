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

- Foundations: `docs/architecture/foundations.md`, with decisions 0002 to 0005 and 0008 to 0013 in `docs/decisions/`.
- At least two regions, three availability zones each (TOP-2).
- Terraform for infrastructure as code (skill `terraform`); development work in containers (skill `dev-containers`).
- Nothing billable without an approved spend request. Every cloud resource carries an `expires` tag: `utc-YYYYMMDD-HHMM` for session resources, `idle` for persistent ones (COST-5, 0003).
- `make create-all` builds the whole lab and `make destroy-all` destroys it; every stack joins them through its `stack.yaml`. After 7 days without a session, the idle wipe deletes everything the lab created in the clouds (0005, 0012).

## Checked facts

Checked in December 2026. Check again before relying on prices.

- The AKS Free tier has no control-plane fee; the Standard tier costs $0.10 per cluster-hour (learn.microsoft.com/azure/aks/free-standard-pricing-tiers).
- The system node pool can't run on spot; user node pools can.
- The $200 credit lasts only 30 days from sign-up (CON-2); the 12-month free amounts include a B1ms PostgreSQL Flexible Server.
- Cosmos DB's free tier (1,000 RU/s, 25 GB) lasts for the life of one account per subscription and must be chosen at creation.
- Microsoft publishes no Azure CLI package for Debian 13, and Debian 13's verifier rejects its apt repository key. The
  `infra` image installs the bookworm `.deb` by URL, checked against the SHA-256 in Microsoft's `Packages` index
  (Azure/azure-cli#32069, #32731; dev-images plan 3.3; 2026-12-10).
- Anomaly detection turns on when a Cost Analysis smart view is opened, and trains on 60 days of usage (Microsoft Learn). The design uses no Azure anomaly alerts: budgets and the spending limit guard Azure (design 2.7, 0008).

## Gotchas

- A custom role can't be deleted while it's assigned, and deleting one needs `roleDefinitions/delete`. So the idle wipe leaves the cleanup identity's role definition behind, unassigned (Azure RBAC docs; design S55, 0012).
