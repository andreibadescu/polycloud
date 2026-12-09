---
name: bare-metal
description: "Bare metal knowledge for Polycloud: scope, boundaries, decisions so far and checked facts. Load for any planning, coding, review or testing in this area."
---

# Bare metal

- **Owner:** `bare-metal-engineer`.
- **Requirements:** TOP-3, TOP-5, PLAT-1, CON-1, CON-3, REPO-7.

## Scope

- The Talos lab cluster on the homelab, as VMs, separate from the personal cluster
- Plain VMs for the older-estate tier (TOP-5)
- Local clusters and dev containers on the MacBook

## Not in scope

- The personal homelab cluster itself. It is a separate repository (`~/p/homelab`) with its own rules; anything it must provide for the lab, such as VM capacity, is changed there, through its own workflow, with the owner's agreement.
- Cluster baseline and GitOps belong to the Kubernetes platform engineer.

## Decisions so far

- The lab never disturbs the personal services on the homelab: no chaos, attacks or load tests touch the personal cluster (CON-3).
- Terraform for infrastructure as code (skill `terraform`); development work in containers (skill `dev-containers`).
- Nothing billable without an approved spend request; every billable resource carries expiry tags (COST-5).

## Checked facts

Checked in December 2026. Check again before relying on prices.

- Homelab: Dell Latitude 5550, Intel Core i7 U-series, 32 GB RAM, 500 GB SSD, one Talos node running personal services in about 8 GB, with KubeVirt installed.
- MacBook Pro: M4 Pro, 24 GB RAM, 500 GB SSD, arm64; images are built for arm64 and amd64.
- On the Mac (checked 2026-12-09): Apple container CLI 1.7.1, Docker 29.5.2 on colima, kind, talosctl and terraform are installed.

## Gotchas

None yet. Add them from reviewed "proposed skill updates" in handbacks.
