---
name: review-code
description: "Procedure for the code reviewer. Reviews a work package's diff against its approved plan and returns a verdict with numbered findings."
---

# Review code

## Inputs

- `.work/<id>/diff.patch`, the plan `docs/plans/<id>.md` and the brief.
- From the second round, the earlier reviews of this diff and any `.work/<id>/owner-decisions-<n>.md`.
- Read the files in the worktree when the diff alone isn't enough.

## Check

1. **Matches the plan:** names, versions, values and files. Any deviation is explained. A skill restates plan and
   decision rules in short form and can leave out their named exceptions, so check a skill's wording, whether the
   diff edits it or the code is judged by it, against the source rule and its exceptions.
2. **Correct:** logic, edge cases, failure handling and resource lifecycle (create, update, destroy).
3. **Secure:**
   - no secrets;
   - least privilege;
   - inputs validated where they cross a trust boundary;
   - nothing exposed that the plan didn't intend.
4. **Conventions and simplicity:** it looks like the rest of the repository, with no speculative abstractions and
   no dead code.
5. **Checks present:** the tests and validation the plan names exist.
6. **Hygiene:**
   - nothing outside the brief's paths;
   - no state files, lockfile drift or generated noise;
   - versions pinned.
7. **Earlier rounds:** every finding of the earlier reviews of this diff stays resolved, and the code follows any
   `owner-decisions-<n>.md`.

## Output

Write `.work/<id>/review-code-<round>.md`:

- **Verdict:** `approve` only when there are no findings, minor ones included. Any finding means
  `changes required`.
- **Findings,** numbered. Each has:
  - a severity: **blocker**, **major** or **minor**;
  - the file and line;
  - what's wrong and what would fix it.

Report real problems only, not preferences or style. Don't edit code.
