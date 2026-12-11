# 0001. Repository layout and path ownership

- **Status:** accepted
- **Date:** December 2026; amended December 2026 (no placeholder READMEs, `repo-skeleton` slimmed), and in design
  amendment 1, December 2026 (git hooks under `tools/` aren't a Go module)
- **Design:** [foundations](../architecture/foundations.md), section 3.1

## Context

- Work packages run in parallel, each in its own worktree. Two packages that edit the same file produce merge
  conflicts and blur ownership.
- Later increments need a place for infrastructure, cluster definitions, GitOps, workloads, experiments and
  evidence, and those places must not need reshuffling as the project grows.
- Several values are shared between teams: sites, address ranges, tenants and cost policy. Terraform, tools and
  checks all read them.
- Git records files, not directories, so a directory exists in the repository only once a file is in it. Many
  directories in the layout stay empty for several increments.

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
- Each project tool is its own module under `tools/<tool>/`. The one exception is a tool made of git hooks, such as
  `tools/secret-scan/`: git runs hooks on the host, so they are shell scripts that use only git, make and shell
  built-ins, and the directory has no module (decision 0007; the owner's decision 1 of 2026-12-10 in the
  `secret-scanning` plan).
- A package's paths are whole subtrees or single files, and no file has two owners.
- A new top-level entry needs a change to the design.
- A directory appears with the first package that puts a file in it. There are no placeholder READMEs: the design's
  layout table says what belongs where and who owns it.
- The files that every package would otherwise share or need first (the `Makefile`, `.gitignore`, `.editorconfig`,
  the lint configuration and workflow, and the `AGENTS.md` index) have one owner, the `repo-skeleton` package, which
  runs before any other.

## Alternatives

- **Layout by provider first** (`aws/`, `azure/`, …, each with clusters, apps and so on): it scatters
  cross-cloud concerns such as GitOps, experiments and evidence across providers.
- **Layout by business unit first:** most of the platform is shared, so most files would have no natural home.
- **One shared Makefile and CI workflow:** simpler at first, but every package would edit them, which breaks
  parallel work.
- **Shared values copied into each stack:** they drift. A single file per contract, checked by tests, doesn't.
- **A README in every top-level directory from the start:** it shows the layout when browsing, but it repeats the
  design's table, most of those directories stay empty for several increments, and the owners it names go stale
  (`AGENTS.md`: docs describe the general pattern).
- **No `repo-skeleton` package, each shared file created by the first package that needs it:** packages that run in
  parallel would then edit `.gitignore` together, and a gap in it could put state or plan files in a public
  repository.
- **The shared files folded into `dev-images`:** one package fewer, but it is already one of the largest, and its
  owner's domain is the images, not the repository's conventions.

## Consequences

- The orchestrator can check that two packages' `paths` don't overlap before running them in parallel.
- Adding a provider, a stack or a tool never touches another package's files.
- `make help` and the CI summary span many small files. That is a small cost to readers.
- The `AGENTS.md` index names each top-level entry and links to the design's table for the detail and the owners, so
  only the list of entries must be kept in step. The `repo-skeleton` package writes it first.
- Some directories in the table don't exist until their first package, so the Makefile and the checks must work
  without them.
