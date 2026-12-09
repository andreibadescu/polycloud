# 0011. Pin the lab's accounts and keep its CLI configuration inside the deploy container

- **Status:** accepted (revised in fix rounds 2, 6 and 8, 2026-12-09)
- **Date:** 2026-12-09
- **Design:** [foundations](../architecture/foundations.md), sections 2.7, 3.6 and 3.10

## Context

- SEC-9 isolates the lab from the personal homelab and from any employer's accounts and credentials.
- The Mac is also used for other organisations' work. Its cloud CLIs may be signed in to other tenants.
- After a wipe, everything inside the accounts is rebuilt. The accounts themselves, the subscription and the
  billing account stay.

## Decision

- **The stable identifiers are committed** in `contracts/accounts/{aws,azure,gcp}.yaml`, following
  `contracts/accounts.schema.json`:
  - AWS: the account ID;
  - Azure: the tenant and subscription IDs, and the owner's user object ID, which the cleanup's exclusion and
    role-assignment condition use to protect the owner's access (design 2.8, 3.8);
  - Google Cloud: the billing account ID.

  Each file is owned by its `*-identity` package, and filled once by a code change after sign-up.
- **Google Cloud projects aren't pinned by ID,** because each build creates new ones. Stacks find the active
  `persist` and `lab` projects by label, and the check confirms they belong to the pinned billing account.
- **Every provider configuration pins the identifiers:**
  - AWS: `allowed_account_ids`;
  - Azure: an explicit tenant and subscription;
  - Google Cloud: the billing account check.

  A plan refuses to run while they are empty.
- **Before every plan and apply,** the deploy container checks the signed-in identity against the same file, and
  refuses on any mismatch. On AWS, root is accepted only for bootstrap stacks and `destroy-all`. A
  state reconcile runs with its instance's apply sign-in, just before that apply, so a baseline stack is never
  reconciled as root (design 2.3).
- **The lab's CLI configuration is generated inside the deploy container.** The host's CLI configuration is never
  mounted into any container.
- **Account identifiers aren't secret.** AWS says this of account IDs.

## Alternatives

- **Relying on named profiles on the host:** one wrong default profile reaches an employer's account.
- **Pinning Google Cloud project IDs:** they change with every build, because project IDs can never be reused.

## Consequences

- The plan check also verifies that providers carry the pins.
- Public CI logs and committed reports may show the lab's own identifiers. Nobody else's are ever printed
  (decision 0008).
