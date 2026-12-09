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

- Foundations: `docs/architecture/foundations.md`, with decisions 0002 to 0005 and 0008 to 0013 in `docs/decisions/`.
- At least two regions, three availability zones each (TOP-2).
- Terraform for infrastructure as code (skill `terraform`); development work in containers (skill `dev-containers`).
- Nothing billable without an approved spend request. Every cloud resource carries an `expires` tag: `utc-YYYYMMDD-HHMM` for session resources, `idle` for persistent ones (COST-5, 0003).
- `make create-all` builds the whole lab and `make destroy-all` destroys it; every stack joins them through its `stack.yaml`. After 7 days without a session, the idle wipe deletes everything the lab created in the clouds (0005, 0012).

## Checked facts

Checked in December 2026. Check again before relying on prices.

- EKS costs $0.10 per cluster-hour in standard support and $0.60 in extended support (aws.amazon.com/eks/pricing).
- A NAT gateway costs $0.045 per hour plus $0.045 per GB processed in us-east-1; every public IPv4 address costs $0.005 per hour (aws.amazon.com/vpc/pricing).
- The account must be on the Paid plan: the Free plan doesn't support multi-region or cross-region features. Credits still apply (CON-2).
- New accounts have low vCPU quotas; ask for increases before real scale tests.
- AWS Free Tier credits: the FAQ says they last 6 months, the Terms say 12 (design S22). Plan on 6 (CON-2, design section 4).
- `aws login` needs AWS CLI 2.32.0 or later, and an IAM user needs the permissions of `SignInLocalDevelopmentAccess` to use it (AWS CLI user guide).
- "Activate IAM Access" controls only the billing console pages. The lab uses only APIs, so it isn't a setup step (design S50, 0013).
- Cost allocation tag keys take up to 24 hours to appear, and only then can they be activated (design S4, 0003).

## Gotchas

- `aws login` accepts root too. Root is allowed only for bootstrap stacks and `destroy-all`, so the identity check refuses it everywhere else (0010, 0011).
- Root can't assume roles (design S41).
- Cost Explorer can't be enabled by API. Enabling it in the console creates an AWS services anomaly monitor and a daily subscription, and an account may have only one AWS services monitor, so `aws0-account` adopts that pair (design S36, 2.7; Cost Management quotas).
- Resource Explorer is on by default. A `Search` or `ListResources` in a region with no user-owned index creates an index and a view there, once its service-linked role exists. Each region allows one user-owned index, and after an aggregator index is deleted, another can't be promoted for 24 hours (Resource Explorer User Guide, DeleteIndex API; design S12a).
- `AWSServiceRoleForSupport` exists in every account and can't be deleted (AWS Support docs). The default EventBridge bus and Athena's `primary` workgroup exist in every region and can't be deleted. `DeleteEventBus` documents no error for the default bus, so exclude it by ARN (EventBridge and Athena API references; design 3.8).
