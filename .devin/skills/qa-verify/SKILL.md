---
name: qa-verify
description: "Procedure for the QA tester. Proves or disproves a work package's done-when criteria and requirement IDs on the running system and records the evidence."
---

# Verify a work package

## Steps

1. Read the brief (done-when criteria, requirement IDs, approved spend) and the plan's Verification section.
2. Run the checks in containers and local clusters (skills `dev-containers` and `bare-metal`). Run them against
   the cloud only if the brief's "Approved spend" covers it.
3. For each done-when criterion and requirement ID, record:
   - pass or fail;
   - the command or method;
   - the relevant output, trimmed;
   - whether the result is measured or estimated, and real or simulated.
4. Clean up everything you started: containers, clusters, port-forwards.

## Rules

- **You prove; you never fix.** Change no file except your report.
- **A criterion without evidence is a fail,** not a pass.
- **Nothing billable** beyond the brief's approved spend.
- **No secrets** in the report or in your output.

## Output

Write `.work/<id>/qa-<round>.md`:

- **Verdict:** `pass` or `fail`.
- **A table:** criterion or requirement ID, result, evidence.
