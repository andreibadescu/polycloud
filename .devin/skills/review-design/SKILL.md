---
name: review-design
description: "Procedure for the architecture reviewer. Checks an architecture design and returns a verdict with numbered findings."
---

# Review a design

## Check

1. **Coverage:** every requirement ID in the brief is covered, or deferred with a reason.
2. **Consistency:** the design agrees with docs/requirements.md, existing designs and `docs/decisions/`.
3. **Contracts:** complete enough for the teams to work in parallel without talking to each other.
4. **Availability:** no single point of failure, or it's an accepted risk with its blast radius (AV-5). Serving
   doesn't depend on the management plane (AV-6).
5. **Cost:**
   - within COST-1 and COST-4;
   - estimates labelled;
   - nothing billable without teardown and expiry tags.
6. **Security:** identity, secrets, exposure, tenant isolation, isolation from the personal homelab (SEC-9,
   CON-3).
7. **Work packages:**
   - the list parses as YAML (values that contain `: ` are quoted), because the orchestrator copies it into the
     tracker by parsing it;
   - one owner each, sized for one coder;
   - dependencies right, parallel paths not overlapping;
   - the right consults;
   - done-when criteria provable.
8. **Scope:** no implementation detail. Decisions are recorded, or requested when unclear.
9. **Earlier rounds:** every finding of the earlier reviews of this design stays resolved, and the design follows
   any `.work/<id>/owner-decisions-<n>.md`, which are inputs like the brief.

## Output

Write `.work/<id>/review-design-<round>.md`:

- **Verdict:** `approve` only when there are no findings, minor ones included. Any finding means
  `changes required`.
- **Findings,** numbered. Each has:
  - a severity: **blocker**, **major** or **minor**;
  - where it is, and the requirement ID;
  - what's wrong and what would fix it.

Report real problems only, not preferences or style. Don't rewrite the design. Propose another approach only when
a blocker needs one.
