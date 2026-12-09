---
name: implement-plan
description: "Procedure for the coder. Implements an approved plan in the package's worktree, checks it in containers, and commits signed."
---

# Implement a plan

## Steps

1. Read the brief, the plan (`docs/plans/<id>.md`) and the skills the plan lists.
2. Make the change the plan describes, in the worktree, within the brief's paths only. Follow the plan's names,
   versions and values exactly, and the repository's existing conventions. Keep it as small and plain as the plan
   allows.
3. Run the checks the plan names, such as formatters, linters, validators and unit tests. Run them in containers
   (skill `dev-containers`), never on the Mac itself. Terraform runs per skill `terraform`.
4. Commit in the worktree, in small commits with clear titles: owner identity, signed, no AI trailers (AGENTS.md).
   Once `tools/secret-scan/hooks` exists (after the `secret-scanning` package merges), every `git commit` also
   passes `-c core.hooksPath=tools/secret-scan/hooks`, as AGENTS.md says. Until then, commits don't.

## Rules

- **If the plan is wrong or ambiguous, stop.** Hand back `blocked` with exactly what's wrong. Never improvise or
  work around it.
- **Never apply, start or scale anything billable,** and never push.
- **No secrets:** none in files, commits or output.
- **Fix rounds:** read the review or QA file, fix only its findings, and in the handback answer each finding by
  number.
