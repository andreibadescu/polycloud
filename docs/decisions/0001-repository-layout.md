# 0001. Repository layout and path ownership

- **Status:** accepted
- **Date:** December 2026
- **Design:** [foundations](../architecture/foundations.md), section 3.1

## Context

- Work packages run in parallel, each in its own worktree. Two packages that edit the same file produce merge
  conflicts and blur ownership.
- Later increments need a place for infrastructure, cluster definitions, GitOps, workloads, experiments and
  evidence, and those places must not need reshuffling as the project grows.
- Several values are shared between teams: sites, address ranges, tenants and cost policy. Terraform, tools and
  checks all read them.

## Decision

- Top-level directories are organised by kind of artefact: `infra/`, `clusters/`, `gitops/`, `workloads/`,
  `experiments/`, `evidence/`, `tools/`, `containers/`, `contracts/` and `docs/`, as listed in the design.
- Infrastructure code lives at `infra/<provider>/<stack>/`. Sites are stack instances, not directories.
- Machine-readable contracts between teams go in `contracts/`, one file per contract, and each file has one
  owning package. The code reads them, so they are the source of truth for exact values.
  - When later packages fill a contract in, an early package owns its schema and an empty example, so that no
    package reads a format before it exists. This applies to runs, accounts, stack descriptors and cleanup.
- Each stack declares its class, sites, sign-in and dependencies in a `stack.yaml` inside its own directory, so the
  lab commands discover stacks without a shared registry file.
- Shared entry points are split per package:
  - the top-level `Makefile` includes `make/*.mk`, and each package owns its own fragment. Make runs on the host,
    and its targets only call git, the container CLIs and the cluster tools;
  - each package owns its own `.github/workflows/<area>.yml`.
- Each project tool is its own module under `tools/<tool>/`.
- A package's paths are whole subtrees or single files, and no file has two owners.
- A new top-level entry needs a change to the design.

## Alternatives

- **Layout by provider first** (`aws/`, `azure/`, …, each with clusters, apps and so on): it scatters
  cross-cloud concerns such as GitOps, experiments and evidence across providers.
- **Layout by business unit first:** most of the platform is shared, so most files would have no natural home.
- **One shared Makefile and CI workflow:** simpler at first, but every package would edit them, which breaks
  parallel work.
- **Shared values copied into each stack:** they drift. A single file per contract, checked by tests, doesn't.

## Consequences

- The orchestrator can check that two packages' `paths` don't overlap before running them in parallel.
- Adding a provider, a stack or a tool never touches another package's files.
- `make help` and the CI summary span many small files. That is a small cost to readers.
- The layout table in the design and the `AGENTS.md` index must be kept in step. The `repo-skeleton` package does
  this first.
