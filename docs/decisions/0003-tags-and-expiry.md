# 0003. Mandatory tags, value formats and expiry for everything

- **Status:** accepted (revised in fix round 2, 2026-12-09, after the owner's decision O-1, and in fix rounds 4,
  7 to 10, for the fallbacks)
- **Date:** December 2026
- **Design:** [foundations](../architecture/foundations.md), sections 3.4 and 3.8

## Context

- COST-5 requires an expiry on every cloud resource and deletion after it. COST-6 and OBS-7 need cost per
  session, site and tenant. CON-5 needs a lost state's resources to stay findable.
- The providers' rules differ:
  - Google Cloud labels are lowercase, at most 63 characters, and project-label values must start with a letter.
  - Azure tag names are case-insensitive, and some Azure types allow only 15 tags.
  - Several Google Cloud networking types take no labels at all.
- The owner decided (O-1) that the lab is short-term, and that everything it created is deleted after 7 days
  without a session (decision 0012). That replaces the earlier "about a year" horizon for persistent resources.

## Decision

- **Seven mandatory keys:** `project`, `session`, `site`, `tenant`, `package`, `stack` and `expires`.
  - Values match `[a-z]([-a-z0-9]*[a-z0-9])?`, at most 63 characters.
  - At most 10 lab-defined tags per resource.
- **Formats:**
  - `session`: `s-YYYYMMDD-NN`, or `persistent`;
  - `stack`: `<site>-<stack>`, or `k8s-<cluster>` for resources a cluster's controllers create;
  - `expires`: `utc-YYYYMMDD-HHMM` for session resources, or `idle` for persistent ones (bootstrap and baseline
    stacks).
- **Session resources** expire at the session's planned end plus a margin. The value comes from the run record,
  so plans within a session are stable, and the cost policy caps it. The hourly cleanup deletes them once expired.
- **Persistent resources** carry `expires=idle`.
  - They are deleted by the idle wipe, when 7 days have passed without a session, or by `destroy-all`.
  - The plan check refuses `idle` in a session stack.
- **Every resource is created by code** (O-3), so every taggable resource is tagged.
- **Fallbacks:**
  - Google Cloud types without labels: the same pairs in `description`, and they exist only in the `lab` project.
  - Azure child resources and types without tags: covered by their resource group.
  - Azure objects at subscription scope that take no tags and sit in no resource group: budgets and Cost
    Management exports carry the scheme's `pc-` name with the stack; policy assignments carry the pairs in
    `metadata`; role assignments and custom role definitions carry them in `description`.
  - Google Cloud budgets, which take no labels: a `displayName` starting with `pc-`.
  - An object without its type's marking isn't the lab's: the cleanup only reports it, never deletes it, and
    never counts it against "empty", so it can't hold up the wipe's self-removal (design 3.8 class 1).
  - AWS types that can't be tagged: deleted with their parent and listed by the leftover check.
  - Provider-owned objects, such as AWS service-linked roles, and provider defaults, such as the default
    EventBridge bus, aren't lab resources and need no marking. The cleanup excludes them by a rule per cloud, and
    more generally treats any unmarked object of a non-billable type as not the lab's (design 3.8).
- **Only the naming module computes tags.**

## Alternatives

- **A timestamp on persistent resources, renewed by every session:** this needs a sign-in to every cloud at every
  session, even for a one-cloud session. The idle clock (0012) gives the same result with one value.
- **A long horizon of about a year:** dropped by O-1. The lab won't run that long, and an idle lab must not keep
  anything.
- **`expires=never`:** it doesn't meet COST-5, and nothing would ever delete those resources.
- **ISO 8601 timestamps:** not valid in Google Cloud labels (uppercase letters and colons).

## Consequences

- One parser serves the cleanup job, the plan check and the cost report, tested against
  `contracts/tag-examples.yaml`.
- There is no renewal work: persistent resources live exactly as long as the lab is in use.
- On AWS, the cost allocation tags can be activated only once their keys have appeared, up to 24 hours after the
  first tagged resources exist. The cost report's `activate-tags` step retries until they are active (design 3.9).
- The cluster increment must configure its controllers to apply the same tags.
