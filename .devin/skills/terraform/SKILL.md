---
name: terraform
description: "Terraform conventions for Polycloud. Covers the local state outside the repository, version pinning, the providers lock file, how Terraform runs, and what never to do. Load for any Terraform planning, coding, review or testing."
---

# Terraform

The owner decided on 2026-12-09:

- Terraform, not OpenTofu.
- State is local on the Mac, unencrypted, and never committed or pushed (CON-5).

## State

- **Where:** `~/.polycloud/terraform/<stack>/terraform.tfstate`, outside the repository and every worktree, with
  directory mode 0700.
  - Every worktree uses the same state for a stack.
  - Terraform's local lock then stops two runs at once.
- **How it's configured:** use the local backend. Pass the path at `terraform init` as partial backend
  configuration. Never point it inside a worktree.
- **It holds secrets in plain text:**
  - Never print, `cat`, diff, upload or copy it.
  - Use `terraform output` only for values that aren't secret.
- **Safety net:** `*.tfstate*` and `.terraform/` are gitignored. A state file in a diff is a blocker.
- **If the state is lost:** every billable resource carries the expiry tags (COST-5), so the cleanup job
  (skill `finops`) still finds it.

## Versions

- Terraform and every provider and module are pinned exactly, to releases at least 7 days old.
- `.terraform.lock.hcl` is committed, with hashes for darwin_arm64, linux_arm64 and linux_amd64.

## Running

- **Where:** in a container (skill `dev-containers`), with the stack's state directory mounted.
- **Free to run:** `fmt`, `validate` and `plan` are free.
- **Approved spend only:** `apply` against a cloud runs only within an approved spend request. Every session ends
  with `destroy` and the leftover check.
- **Credentials:** how cloud credentials reach Terraform is decided in the first cloud work package (owner:
  `security-engineer`). Until then, Terraform gets none.

## Layout

The architecture (`docs/architecture/`) sets the stacks, modules and naming. Record them here once they're
decided.
