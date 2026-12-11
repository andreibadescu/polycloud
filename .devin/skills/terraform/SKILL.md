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
- `.terraform.lock.hcl` is committed, with hashes for darwin_arm64, linux_arm64 and linux_amd64, in every module
  that declares `required_providers`, not only in stacks. Terraform writes a lock only in the directory where `init`
  runs (HashiCorp's dependency lock file docs), and `terraform.sh` runs `init -lockfile=readonly` in every module,
  but `terraform-lock-patch` writes a lock only where the module's own files name `required_providers`. So a module
  that gets providers only through its children declares them itself (`containers/scripts/terraform.sh`).
- **Who signed a provider:** Terraform installs a package signed by any key the registry names for the release, and
  only labels it `signed by HashiCorp`, `signed by a HashiCorp partner` or `self-signed`. So when a lock is written,
  every `- Retrieved <provider> <version> for <platform> (...)` line that `make -s terraform-lock-patch` prints for a
  `hashicorp/` provider ends `(signed by HashiCorp)`, one per platform and module. Only these lines count:
  `providers lock` always downloads, while `init` from the `infra` image's plugin cache (`TF_PLUGIN_CACHE_DIR` on
  the worktree's `-tf` volume) prints `- Using ... from the shared cache directory`, with no signer (plugin signing
  docs, hashicorp/terraform#32780; naming-tags plan section 4 and V5). Context: HCSEC-2026-64 in skill `security`.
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
- `make terraform-lock-patch` downloads every provider package again for each platform and module, so it is slow:
  more than 15 minutes for naming-tags' three providers (measured 2026-12-10). Plan the wait and any timeout.
- **Writing modules and tests** (measured, Terraform 1.17.3, 2026-12-11):
  - A list never equals a tuple literal: `tolist(["a"]) == ["a"]` is `false`. Tests compare `jsonencode` of both.
  - `yamldecode` reads YAML 1.1 booleans: an unquoted `on` is `true` as a value, and `"true"` as a key. Contracts
    quote such strings (naming-tags plan 3.3).
  - Some functions, `contains` among them, return an unknown value for an untyped `null` instead of failing, and a
    precondition whose condition is unknown passes the plan and waits for apply. Convert every value read from a
    contract or an `any` input first, with a typed fallback such as `tostring(null)` (`infra/modules/naming`).
  - `range` refuses more than 1024 elements.
  - A test run's asserts are still evaluated after its `expect_failures` failure, so a failing run can assert the
    exact errors.
  - An absolute module source is copied into `.terraform/modules/<name>`, so `path.module` is the copy and a path
    that climbs out of the module breaks; a test `run` block refuses it. Use `./` or `../` sources.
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
