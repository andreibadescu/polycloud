# 0004. Top-level address plan

- **Status:** accepted (revised in fix round 5, 2026-12-09: Google Cloud's auto-mode range)
- **Date:** December 2026
- **Design:** [foundations](../architecture/foundations.md), section 3.5

## Context

- NET-5 asks for one address plan with no overlaps across sites. SEC-9 and CON-3 ask for no overlap with the
  personal homelab.
- The homelab uses:
  - the home LAN `192.168.1.0/24`;
  - pods `10.244.0.0/16`;
  - services `10.96.0.0/12`;
  - a tailnet in `100.64.0.0/10`.
- Provider and tool defaults cluster around a few ranges:
  - AKS's pod default `10.244.0.0/16`, and `10.0.0.0/16` used for services in its documentation;
  - Talos in Docker's `10.5.0.0/24`;
  - kind's `10.244.0.0/16`;
  - EKS's `10.100.0.0/16` or `172.20.0.0/16`;
  - Docker's networks in `172.17.0.0/16` and above;
  - Google Cloud's auto-mode VPC networks, which take a subnet in every region from `10.128.0.0/9`. That covers
    this plan's cross-site block, its reserve and an excluded block, and the Terraform resource creates auto mode
    unless told otherwise. So every Google Cloud VPC is custom mode, and the plan check fails any other.
- Cilium Cluster Mesh and Istio multi-cluster need pod ranges that are unique across clusters.
- TOP-2 needs at least two regions per cloud, and TOP-6 leaves room for future sites.

## Decision

- **The lab uses only `10.0.0.0/8`.** `172.16.0.0/12`, `192.168.0.0/16` and `100.64.0.0/10` are never routed by the
  lab.
- **Inside `10.0.0.0/8`:**

  | Block | Use |
  |---|---|
  | `10.0.0.0/12` | Excluded: defaults |
  | `10.16.0.0/12` | Azure |
  | `10.32.0.0/12` | AWS |
  | `10.48.0.0/12` | Google Cloud |
  | `10.64.0.0/12` | Bare metal |
  | `10.80.0.0/12` | MacBook |
  | `10.96.0.0/12` | Excluded: the homelab's services |
  | `10.112.0.0/12` | Future sites |
  | `10.128.0.0/12` | Cross-site, including the overlay |
  | `10.144.0.0/12`–`10.224.0.0/12` | Reserve |
  | `10.240.0.0/12` | Excluded: the homelab's pods |

- **Each site slot gets a `/14`:** a `/16` each for nodes, pods and services, and one in reserve.
- **Every cluster sets its pod and service ranges explicitly,** so no default is ever used.
- **The bare-metal site's nodes use a lab-only network** from the `bm1` block, never the home LAN.
- **Per-zone subnets** belong to the network engineer's `address-plan` package, in `contracts/sites.yaml`.

## Alternatives

- **Use `172.16.0.0/12` for some providers:** AKS rejects ranges containing `172.30.0.0/16` and `172.31.0.0/16`,
  and Docker's defaults live there on the Mac.
- **Use `100.64.0.0/10` for pods:** this collides with the personal tailnet.
- **Smaller per-site blocks** (`/16` per site): pods and nodes would compete, and there'd be no room for a
  second cluster.
- **Pack the allocations densely from `10.0.0.0`:** this overlaps the defaults, so a forgotten override would
  collide silently.

## Consequences

- Any lab address tells you its provider (second octet `16–31`, `32–47` or `48–63`), its slot and its role.
- A `/16` of pods holds 256 nodes at a `/24` each, which is enough for SC-2 per cluster.
- Public Wi-Fi networks that use `10.x` may collide with the Mac's routes. This is accepted, because the Mac is
  only an edge site.
- Giving `bm1` a lab-only network may need a change in the personal homelab repository, through its own workflow.
