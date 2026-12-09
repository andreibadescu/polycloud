---
name: aws
description: "AWS knowledge for Polycloud: scope, boundaries, decisions so far and checked facts. Load for any planning, coding, review or testing in this area."
---

# AWS

- **Owner:** `aws-engineer`.
- **Requirements:** TOP-1, TOP-2, PLAT-4, COST-5, COST-7, SEC-2.

## Scope

- The AWS account, its regions and availability zones
- VPCs, subnets, routing and security groups
- IAM, OIDC federation for CI and workloads
- EKS clusters and node groups (with the Kubernetes platform engineer)
- AWS budgets and alerts (with the FinOps engineer)

## Not in scope

- Data services such as RDS, Aurora, DynamoDB and SQS are owned by the data engineers; you are consulted on their AWS side.
- The address plan and front door belong to the network engineer.

## Decisions so far

- At least two regions, three availability zones each (TOP-2).
- Terraform for infrastructure as code (skill `terraform`); development work in containers (skill `dev-containers`).
- Nothing billable without an approved spend request; every billable resource carries expiry tags (COST-5).

## Checked facts

Checked in December 2026. Check again before relying on prices.

- EKS costs $0.10 per cluster-hour in standard support and $0.60 in extended support (aws.amazon.com/eks/pricing).
- A NAT gateway costs $0.045 per hour plus $0.045 per GB processed in us-east-1; every public IPv4 address costs $0.005 per hour (aws.amazon.com/vpc/pricing).
- The account must be on the Paid plan: the Free plan doesn't support multi-region or cross-region features. Credits still apply (CON-2).
- New accounts have low vCPU quotas; ask for increases before real scale tests.

## Gotchas

None yet. Add them from reviewed "proposed skill updates" in handbacks.
