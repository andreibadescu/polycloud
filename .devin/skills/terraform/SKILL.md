---
name: terraform
description: "Terraform conventions for Polycloud. Covers the local state outside the repository, version pinning, the providers lock file, how Terraform runs, and what never to do. Load for any Terraform planning, coding, review or testing."
---

# Terraform

The owner decided on 2026-12-09:

- Terraform, not OpenTofu.
- State is local on the Mac, unencrypted, and never committed or pushed (CON-5).

## State

- **Where:** `~/.polycloud/terraform/<site>-<stack>/terraform.tfstate`, one per stack instance, outside the
  repository and every worktree, with directory mode 0700 (design 3.6).
  - Every worktree uses the same state for an instance.
  - Terraform's local lock then stops two runs at once.
- **Who sees it:** only the deploy container, which mounts the state directories of the instances its run applies,
  and no others. Dev containers never see state (0005, 0010).
- **How it's configured:** use the local backend. Pass the path at `terraform init` as partial backend
  configuration. Never point it inside a worktree.
- **It holds secrets in plain text:**
  - Never print, `cat`, diff, upload or copy it.
  - Use `terraform output` only for values that aren't secret.
- **Safety net:** `*.tfstate*` and `.terraform/` are gitignored. A state file in a diff is a blocker.
- **After a wipe,** a state may still list deleted resources. The next `create` run sets aside a state whose
  resources are all gone as `terraform.tfstate.wiped-<run-id>`, and refreshes any other state through the normal
  plan. A state file is never deleted (0005, 0012, design 2.3).
- **If the state is lost:** every resource carries the `stack` and `expires` tags (0003), so the cleanup job
  (skill `finops`) still finds it.

## Versions

- Terraform and every provider and module are pinned exactly, to releases at least 7 days old.
- `.terraform.lock.hcl` is committed, with hashes for darwin_arm64, linux_arm64 and linux_amd64.
- The AWS provider accepts `aws login` credentials from 6.23.0 (AWS Prescriptive Guidance, Terraform AWS Provider
  best practices).

## Running

- **Dev containers** (skill `dev-containers`): `fmt`, `init -backend=false`, `validate` and `test` with mocked
  providers. No credentials and no state (0005, design 2.9).
- **The deploy container,** one per run: `plan`, `apply` and `destroy` (0010).
  - Plan files and plan JSON hold secrets in plain text. They are written only to its in-memory `/run/plans`, and
    never printed, uploaded or committed (0005, design 2.9).
  - The worktree is mounted read-only, so set `TF_DATA_DIR` to a writable in-memory path (`/run/tf/<instance>`)
    and run `init -lockfile=readonly` against the committed lock file (design 3.10; developer.hashicorp.com).
- **`init -backend=false` still uses a backend stored in `TF_DATA_DIR`:** it loads it and refreshes its state,
  `-reconfigure` included. So a networked `init` never reuses a data directory an offline run could have written:
  `make terraform-init` first empties each module's data directory, and stops if it's still there (dev-images plan
  3.8; `init_run.go`, hashicorp/terraform#33726).
- With `-lockfile=readonly`, a missing or incomplete lock fails `init` without naming the module, even with
  `-chdir`, so a script that loops over modules prints the name (measured, Terraform 1.17.3, 2026-12-10).
- **Free to run:** `fmt`, `validate` and `plan` are free.
- **Approved spend only:** `apply` against a cloud runs only within an approved spend request. Every session ends
  with `destroy` and the leftover check.
- **Credentials** reach Terraform only in the deploy container: the owner signs in interactively inside it, and
  the short-lived credentials are deleted with it (0010).

## Layout

Decided in 0005 and 0011, and in the design's section 3.6 (`docs/architecture/foundations.md`):

- **Stacks:** `infra/<provider>/<stack>/`. An instance is a stack at one site, named `<site>-<stack>`.
- **Classes:** persistent stacks are `bootstrap` (identities, applied with the bootstrap sign-in) or `baseline`
  (account-level budgets, exports and policies). `session` stacks hold everything else. A stack belongs to exactly
  one class.
- **`stack.yaml`:** each stack declares, per `contracts/stack.schema.json`, its class, sites and sign-in, the stacks
  it depends on, its no-API steps (each with its check, `before` or `after` the apply) and its adopt lookups.
  `create-all` orders the stacks by their dependencies.
- **Account pinning:** every provider configuration pins the identifiers in `contracts/accounts/<provider>.yaml`:
  AWS `allowed_account_ids`, an explicit Azure tenant and subscription, and the Google Cloud billing account. A
  plan refuses to run while they're empty (0011).
