# 0002. One naming scheme with slot-based site codes

- **Status:** accepted (amended in design amendment 1, December 2026: S3 buckets in the account regional namespace)
- **Date:** December 2026
- **Design:** [foundations](../architecture/foundations.md), sections 3.2 and 3.3

## Context

- Every resource at every site needs a name that people can read and that fits every provider's rules.
- The tightest common limits are AWS load balancer and target group names, at 32 characters, and GKE cluster
  names, at 40. Azure storage accounts allow 3–24 lowercase letters and digits, globally unique.
- Some names stay reserved after deletion: Key Vault keeps them up to 90 days, and Google Cloud project IDs can
  never be reused.
- S3 bucket names are global by default, but S3 also offers an account regional namespace: only the owning account
  can create a bucket in it, a deleted name stays reserved for that account, and the name ends with
  `-<account ID>-<region code>-an` within 63 characters (design S60).
- Regions are chosen in decision 0009, but a region may move later for capacity, price or the data increment's
  quorum placement.

## Decision

- **Site code** = provider code plus slot: `az1`, `aws1`, `gcp1`, `bm1`, `mac1`.
  - Slot 0 is the account level.
  - Slots 1–4 are regions, or sites on our own hardware.
  - Region and zone names are a mapping in `contracts/sites.yaml`, not part of any name.
- **Names:** `pc-<site>[-<tenant>]-<component>[-<qualifier>]`.
  - Lowercase letters, digits and single hyphens, starting with a letter.
  - At most 32 characters by default.
  - The tenant is omitted for platform resources.
- **Tighter limits:** the naming module holds a limit table for each resource type (for example Key Vault 3–24,
  Google Cloud project and service account IDs 6–30, AKS node pools 1–12 with letters and digits only).
  - It fails the plan when a name doesn't fit, and never truncates, because truncated names can collide.
  - Types with very short limits inside a named parent, such as AKS node pools, use only
    `<component><index>`.
- **Types that allow only letters and digits** use the same parts without hyphens.
- **Globally unique names** add a 4-character suffix, derived from a hash of the account scope plus a
  generation:
  - for session resources, the session ID;
  - for persistent resources, the ID of the `create` run that built them.

  A rebuild after a wipe or a destroy never collides with a reserved name, or with a Google Cloud project ID that
  can never be reused. Consumers find these resources by tag or label, never by recomputing the name.
- **S3 buckets** go in the lab account's regional namespace: `<scheme name>-<suffix>-<account ID>-<region>-an`, at
  most 63 characters, with the region of the bucket's site, where the bucket is created. The suffix's inputs
  (account IDs and dated run IDs) are public, so in the global namespace anyone could take a coming bucket name
  first, or a lab bucket's name after a wipe; in the account's namespace nobody else can. Source: the `naming-tags`
  plan, section 3.10, from that package's owner decision 4 (design 3.3).
- **Azure resource groups** are one per stack instance, named `pc-<site>-<stack>`.
- **Only the naming module computes names.**

## Alternatives

- **Region codes in names,** such as `aws-use1`: more self-describing, but 3–4 characters longer, and every name
  changes when a region changes.
- **Random suffixes on every name:** unique, but names change on every apply unless they're stored in state, and
  they're hard to read.
- **No project prefix:** shorter, but the lab's resources would be harder to tell apart from the defaults
  providers create.
- **S3 buckets in the global namespace, with only the suffix:** shorter names without the account ID, but anyone who
  computes a coming name from its public inputs can create that bucket first, and a deleted lab bucket's name can be
  taken by someone else.

## Consequences

- A failure test reads naturally: "lose `aws1`".
- A name doesn't say which region it is in. The region is in the provider's metadata and in
  `contracts/sites.yaml`.
- Session-scoped globally unique resources get new names each session, so dashboards and runbooks refer to them
  by tag or by stable prefix.
- S3 bucket names carry the AWS account ID, which isn't secret (decision 0011), and the region, so a bucket can be
  created only in the region its name names. In the lab's regions, 37 characters remain for the scheme name and its
  suffix.
