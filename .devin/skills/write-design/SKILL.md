---
name: write-design
description: "Procedure for the architect. Writes an architecture increment (big decisions, contracts between teams, work packages) for a set of requirement IDs."
---

# Write a design

## Output

Write `docs/architecture/<area>.md` in your worktree, new or updated, with these sections:

1. **Goal:** the requirement IDs it covers, and any it defers, with the reason.
2. **Design:** what runs where, and the big choices, each with a one-line reason.
3. **Contracts between teams:** names, address ranges, tags, and the interfaces and outputs that other packages
   rely on.
4. **Cost:**
   - the estimated cost per hour while it runs;
   - what persists between sessions;
   - estimates labelled as estimates.
5. **Risks:** including accepted risks with their blast radius (AV-5).
6. **Work packages:** a YAML list with the fields shown in docs/team.md. It must parse as YAML, because the
   orchestrator copies it into the tracker by parsing it. Quote values that contain `: `.
7. **Pending decisions:** if there are any.

Record each decision with lasting impact in `docs/decisions/NNNN-<slug>.md`, with these sections: context,
decision, alternatives, consequences.

## Rules

- **Big decisions only.** No module layouts, variables, versions or values: those belong to the engineers.
- **Respect what exists.** Existing designs and decisions hold unless you say why they change.
- **Work packages:**
  - Each has exactly one owner engineer.
  - Each is small enough for one coder in one fresh context, for example one module or one component.
  - Each has done-when criteria that QA can prove.
  - Paths of packages that may run in parallel don't overlap.
- **Consult:**
  - `security-engineer` on identity, secrets and exposure;
  - `sre` on anything that runs;
  - `finops-engineer` on anything billable;
  - other engineers when their area is touched.
- **Decide what has a clear best answer.** When there isn't one, add a decision request
  (`.devin/skills/orchestrate/templates/decision-request.md`) to the handback. Write the design assuming your
  recommendation, marked pending.
- **Check facts against official sources** (service limits, regions, prices) and cite them. Don't rely on memory
  for anything that changes.
