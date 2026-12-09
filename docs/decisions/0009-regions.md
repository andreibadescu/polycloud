# 0009. Cloud regions for slots 1 and 2

- **Status:** accepted. D-1 and D-3 were decided by the orchestrator under the owner's delegation, on 2026-12-09
  (O-4).
- **Date:** December 2026
- **Design:** [foundations](../architecture/foundations.md), sections 2.11 and 3.2

## Context

- TOP-2 asks for two regions per cloud, each with at least three zones. COST-7 asks for the cheapest suitable
  regions.
- The cross-cloud synchronous quorum for Tier 0 money (DATA-3, RPO 0) adds an inter-cloud round trip to every
  write.
- A single home machine isn't a candidate for a synchronous quorum.
- Names and addresses use slots (decisions 0002 and 0004), so a region only fills the mapping in
  `contracts/sites.yaml`, the home locations, and the allowed-region lists.

## Decision

| Slot | AWS | Azure | Google Cloud |
|---|---|---|---|
| 1 (Northern Virginia) | `us-east-1` (6 AZs) | East US 2 (4 zones, Virginia) | `us-east4` (zones a, b, c, Ashburn) |
| 2 (Midwest) | `us-east-2` (3 AZs, Ohio) | Central US (3 zones, Iowa), a pair with East US 2 | `us-central1` (zones a, b, c, f, Council Bluffs, Iowa) |

- **Slot 1 is one metro.** A cross-cloud round trip there is about 1–2 ms (estimate).
- **Slot 2 is not one metro:**
  - Azure and Google Cloud are both in Iowa, about 2–5 ms apart (estimate).
  - AWS is in Ohio, about 15–20 ms away (estimate).
  - A majority quorum of three needs only its two nearest members, so slot 2 commits through the two Iowa members.
- Each site uses three zones. On AWS, zones are chosen by AZ ID.
- `us-east-1` always stays in the AWS allowed-region list for global services.
- **Known trade-off, accepted:** Google Cloud `us-east4` costs about 13% more on demand than `us-central1`. These
  figures come from third-party price lists, to be confirmed on Google's pricing page in the Google Cloud network
  plan.

## Alternatives

- **D-3 option B, moving `gcp2` to `us-east5` (Columbus, Ohio)** next to AWS, with Azure staying in Iowa: it gives
  the same two-near-members shape, but in Ohio instead of Iowa, and needs its price checked. Option A was chosen,
  because the data increment can revisit this cheaply.
- **Google Cloud `us-east1` (South Carolina) for slot 1:** cheaper, but about 10–15 ms from Virginia on every
  Tier 0 write.
- **Western Europe:** lower latency to a European home, but usually higher prices, and the bare-metal site isn't in
  any synchronous path.

## Consequences

- Moving a slot later changes only the region and zone fields, the home locations and the allowed-region lists.
- The data increment decides where each quorum's members sit. It may move `gcp2` or `aws2` by editing
  `contracts/sites.yaml`.
