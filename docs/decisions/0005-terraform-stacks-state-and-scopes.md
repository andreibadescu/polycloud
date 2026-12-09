# 0005. Terraform stacks, state and scopes

- **Status:** accepted (revised in fix rounds 2 to 5 and 10, 2026-12-09: the stale-state set-aside and the no-API steps in
  `stack.yaml`)
- **Date:** December 2026
- **Design:** [foundations](../architecture/foundations.md), sections 2.9 and 3.6

## Context

- State is local on the Mac, unencrypted, and holds secrets (CON-5). Plan files and their JSON also hold sensitive
  values in plain text.
- One command must build everything and one destroy everything (REPO-8). Single-cloud or single-site forms must be
  possible too.
- Some stacks need a different sign-in from others. On AWS, identities have to be created as root, because root
  can't assume roles and nothing else exists yet.
- A lost state must not break its neighbours, and its resources must stay findable.
- Each provider offers a different cheap container for resources:
  - AWS: accounts;
  - Azure: resource groups;
  - Google Cloud: projects, whose IDs can never be reused.

## Decision

- **Stacks and instances:**
  - A stack is `infra/<provider>/<stack>/`.
  - An instance is stack × site, named `<site>-<stack>`.
  - Each instance has its own state, at `~/.polycloud/terraform/<site>-<stack>/terraform.tfstate`.
- **Three stack classes,** declared in each stack's `stack.yaml`, together with its sites, its sign-in, its
  dependencies, and any no-API steps it needs, each with its check and its position (before or after the
  stack's apply):
  - `bootstrap`: identities and trusts, applied with the bootstrap sign-in;
  - `baseline`: account-level budgets, exports and policies;
  - `session`: everything else.

  A stack belongs to exactly one class. The lab commands order the stacks by their dependencies.
- **Only the deploy container mounts state directories:** those of the instances its run applies, which can be
  several in one run, and no others.
  - Dev containers run `init -backend=false`, `validate` and `test` with mocked providers.
  - Plan files and plan JSON never leave the deploy container: they are written to its in-memory `/run/plans`,
    never to a host mount (design 2.9).
- **Account pinning:** every provider configuration pins the lab's stable identifiers from `contracts/accounts/`
  (decision 0011).
- **References between stacks** use provider data sources, by name or tag, never `terraform_remote_state`.
- **Scopes:**
  - **AWS:** one standalone account.
  - **Azure:** one subscription, with persistent resource groups `pc-az0-*` and one resource group per session
    stack instance.
  - **Google Cloud:** a `persist` and a `lab` project. Their IDs carry the generation of the `create` run that
    built them, and stacks find them by label.

## Alternatives

- **A single shared registry of stacks:** every package would edit the same file.
- **One stack per provider for everything:** it mixes sign-ins and lifecycles, and one destroy could reach
  everything.
- **`terraform_remote_state` between stacks:** it reads another state's secrets, and it breaks when that state is
  lost.
- **AWS Organizations with member accounts:** it isolates better, but it puts the credits on the wrong account, and
  the accounts take time to close.

## Consequences

- `create-all` and `destroy-all` work for any set of stacks, including those later increments add.
- Local state stays on the Mac through a wipe, and it may still list deleted resources. The next `create-all`
  handles it per instance:
  - a state whose resources are all gone is set aside as `terraform.tfstate.wiped-<run-id>`, and the instance
    starts from empty state;
  - any other state is refreshed by the normal plan, which drops what's gone and creates it again.

  No state file is ever deleted.
- The `terraform` skill records these rules for coders.
