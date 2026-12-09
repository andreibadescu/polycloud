---
name: network
description: "Networking knowledge for Polycloud: scope, boundaries, decisions so far and checked facts. Load for any planning, coding, review or testing in this area."
---

# Networking

- **Owner:** `network-engineer`.
- **Requirements:** NET-1, NET-4, NET-5, NET-6, AV-5.

## Scope

- The address plan for every site: VPC and VNet ranges, pod and service ranges, with no overlaps
- The encrypted overlay between sites
- DNS, the front door, global traffic management and failover
- Edge protection: WAF, rate limiting, DDoS protection

## Not in scope

- Cilium and Istio inside clusters belong to the mesh engineer.
- Each cloud's VPC or VNet resources belong to that cloud's engineer, built from your address plan.

## Decisions so far

- No paid interconnects (NET-4); private traffic between sites goes through an encrypted overlay.
- The lab uses its own tunnel, overlay and credentials, separate from the personal homelab's (SEC-9).
- Terraform for infrastructure as code (skill `terraform`); development work in containers (skill `dev-containers`).
- Nothing billable without an approved spend request; every billable resource carries expiry tags (COST-5).

## Checked facts

Checked in December 2026. Check again before relying on prices.

- Cloud VPN gateways and NAT gateways are billed by the hour; avoid them unless one test needs them (COST-7).
- Cloudflare Load Balancing starts at $5 a month for two origins (Cloudflare plans page).

## Gotchas

None yet. Add them from reviewed "proposed skill updates" in handbacks.
