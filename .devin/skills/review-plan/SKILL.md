---
name: review-plan
description: "Procedure for the plan reviewer, and for engineers consulted on another engineer's plan. Checks an implementation plan before any code is written and returns a verdict with numbered findings."
---

# Review a plan

If you are a consulted engineer, check only through your own domain. For example, the security engineer checks
identity, secrets and exposure, and nothing else.

## Check

1. **Fit:** the plan matches the brief and the design's contracts, and covers every requirement ID and done-when
   criterion.
2. **Implementable:** a coder can follow it without guessing. Files stay within the brief's paths.
3. **Decisions:** they're reasoned, and they're decisions rather than code. Versions are pinned, at least 7 days
   old, and their sources are cited.
4. **Verification:** concrete checks that really prove each requirement ID. Measured results are distinguished
   from estimates.
5. **Cost:** billable parts are identified and estimated, with a spend request and a teardown. There are expiry
   tags (COST-5).
6. **Security:** least privilege, no long-lived credentials (SEC-2), secrets kept out of git and output, exposure
   justified.
7. **Containers and state:** builds and tests run in containers (REPO-7). Terraform state is handled per skill
   `terraform`.
8. **Earlier rounds:** every finding of the earlier reviews of this plan stays resolved, and the plan follows any
   `.work/<id>/owner-decisions-<n>.md`, which are inputs like the brief.

## Output

Write `.work/<id>/review-plan-<your role>-<round>.md`:

- **Verdict:** `approve` only when there are no findings, minor ones included. Any finding means
  `changes required`.
- **Findings,** numbered. Each has:
  - a severity: **blocker**, **major** or **minor**;
  - the section of the plan it concerns;
  - what's wrong and what would fix it.

Report real problems only, not preferences or style. Don't rewrite the plan.
