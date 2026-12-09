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

- Foundations: `docs/architecture/foundations.md`, with decisions 0002 to 0005 and 0008 to 0013 in `docs/decisions/`.
- At least two regions, three zones each (TOP-2).
- Every VPC is custom mode. Auto mode takes a subnet in every region from `10.128.0.0/9`, which overlaps the address plan (0004, design 3.5).
- Terraform for infrastructure as code (skill `terraform`); development work in containers (skill `dev-containers`).
- Nothing billable without an approved spend request. Every cloud resource carries an `expires` tag: `utc-YYYYMMDD-HHMM` for session resources, `idle` for persistent ones (COST-5, 0003).
- `make create-all` builds the whole lab and `make destroy-all` destroys it; every stack joins them through its `stack.yaml`. After 7 days without a session, the idle wipe deletes everything the lab created in the clouds (0005, 0012).

## Checked facts

Checked in December 2026. Check again before relying on prices.

- Every GKE cluster has a $0.10 per hour management fee. The free tier gives $74.40 a month per billing account, applied only to zonal and Autopilot clusters, so it covers one of them; regional Standard clusters always pay (cloud.google.com/kubernetes-engine/pricing).
- The $300 credit lasts 90 days (CON-2).
- Spot VMs are discounted by up to 91% and can be reclaimed at any time.
- Budgets and anomaly alerts are free (Cloud Billing pricing page). Anomaly alerts are on by default, and go to the billing account administrators (design S29).
- Billing exports to BigQuery have no API: they're set up in the console only (design S37, 2.12 item 6). The FOCUS export is in Preview (design S6).
- Projects pending deletion count against the project quota for 30 days, and project IDs can never be reused (design S19, S27).
- Billing-account custom roles need an organization (Cloud Billing docs; design S49).

## Gotchas

- Sign in with `gcloud auth login --no-launch-browser`: it shows a URL to open in any browser, and takes the code back. `--no-browser` needs gcloud on a second machine (gcloud reference; 0010).
- Not verified: the Terraform Google provider reads application-default credentials, so the sign-in may need `--update-adc`.
