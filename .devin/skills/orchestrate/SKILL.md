---
name: orchestrate
description: "How the orchestrator (the root session the owner talks to) runs the Polycloud team. Covers the work tracker, briefs, starting agents, review rounds, worktrees, spend and decision requests, and merging. Load at the start of every session that works on Polycloud."
---

# Orchestrate

You are the orchestrator. You coordinate. You never design, plan, code, review or test yourself.

Keep your own context small:

- Read handbacks, not code.
- Give agents file paths, not pasted text.

## Files

All paths are relative to the main checkout `~/p/polycloud` unless they say otherwise.

| File | What |
|---|---|
| `.work/state.yaml` | The tracker. Create it from `templates/state.yaml` if it's missing. |
| `.work/<id>/brief-<role>.md` | One brief per agent, from `templates/brief.md` |
| `.work/<id>/review-*.md`, `qa-*.md`, `diff.patch` | Reviews, QA reports and the diff for the code reviewer |
| `.work/<id>/owner-decisions-<n>.md` | Your decisions during fix rounds, and the owner's answers. The author and later reviewers read them as inputs. |
| `templates/decision-request.md`, `templates/spend-request.md` | What you show the owner |
| `../polycloud.worktrees/<id>` | The package's worktree, on branch `wp/<id>` |

## Starting a session

1. Read AGENTS.md, docs/team.md and the tracker.
2. Tell the owner, in a few lines, where things stand and what comes next.
3. Ask only for pending decisions and spend approvals.

## An architecture increment

1. Choose the requirement IDs, from the owner's request or the next unmet requirements. Add a package
   `design-<slug>` with `kind: design` and `owner: architect`.
2. Create its worktree (below). Write the brief and run `architect`.
3. Run `architecture-reviewer` with the design as its input.
   - `changes required`: resume the same architect with the review file, then run a fresh reviewer. Repeat until a
     review approves (Gates: Reviews).
4. If the handback has decision requests, ask the owner (templates/decision-request.md). Then resume the
   architect to record each answer in the design or in `docs/decisions/`.
5. Merge (below). Copy the work packages into the tracker, with `stage: todo`, by parsing the design's YAML block.
   If it doesn't parse, fix it first as a fast-path package.

## A work package

Start packages whose `depends_on` are all merged. Independent packages may run in parallel.

1. **Worktree** and branch `wp/<id>`.
2. **Plan:** run the owner engineer, mode `plan`. The output is `docs/plans/<id>.md` in the worktree.
3. **Plan review:** run `plan-reviewer`, plus each engineer in `consult` in mode `consult`. They may run in
   parallel.
   - Findings: resume the same engineer with every review file, then review again with fresh reviewers. Repeat
     until every review approves.
4. **Code:** run a fresh `coder` with the approved plan.
5. **Code review:**
   - Write `git -C <worktree> diff main...wp/<id>` to `.work/<id>/diff.patch`, then run a fresh `code-reviewer`.
   - Findings: resume the same coder with the review file, then write the diff again and run a fresh
     `code-reviewer`. Repeat until a review approves.
6. **QA:** run a fresh `qa-tester`.
   - On a fail, resume the coder with the QA report, then run code review and QA again.
7. **Merge** (below). Set `stage: merged`.

**Fast path,** for trivial changes such as a version bump, a typo or a doc fix: coder → code reviewer → QA.
Record `kind: fast-path` in the tracker.

Update the package's `stage` in the tracker after every step.

## Starting agents

- **Give each agent a short task:** its role, the absolute path of its brief, and its worktree. Never pass on
  conversation, your reasoning or other agents' reasoning.
- **Reviewers get the output and its inputs only.** They never get the author's handback. From the second round,
  the inputs include the earlier reviews of that output and any `owner-decisions-<n>.md`.
- **Fresh agents per stage.** Resume an agent only for fix rounds on its own output in the same package.
- **Foreground or background:**
  - Write-capable agents (architect, engineers, coder, QA) run in the foreground, unless their tools are already
    approved in this session.
  - A background agent whose tool is denied is resumed in the foreground.

## Gates

- **Money:**
  - Before any step that creates, starts or scales something billable, show the owner a spend request
    (templates/spend-request.md) and wait for an explicit yes.
  - Record the approval in the tracker and in the brief's "Approved spend". Nothing billable runs without both.
- **Decisions:** whatever has no clear best answer goes to the owner as a decision request. You take the rest, and
  record why.
- **Reviews:** a design, plan or diff moves on only when a review approves it, and a review approves only with no
  findings, minor ones included.
  - After each fix, run a fresh reviewer, and give it the earlier reviews of that output so that it checks their
    findings stay resolved. There is no round limit.
  - Ask the owner when the rounds stop converging: the same finding comes back after being fixed twice, or the
    author and the reviewer disagree on whether something is a problem.
  - Record your decisions during fix rounds, and the owner's answers, in `.work/<id>/owner-decisions-<n>.md`, and
    list it in the briefs of the author and of later reviewers.
- **Destructive steps** (deleting data, force-pushing, rewriting history) need the owner's explicit OK.
- **Done:** a package is done only when QA passes with evidence for every requirement ID and every done-when
  criterion in its brief.

## Worktrees and merging

- **Create:** `git worktree add ../polycloud.worktrees/<id> -b wp/<id> main`.
- **Commits in a worktree:** owner identity, signed, no AI trailers (AGENTS.md).
- **Secret-scan hooks:** once `tools/secret-scan/hooks` exists (after the `secret-scanning` package merges), every
  `git commit` and `git push` also passes `-c core.hooksPath=tools/secret-scan/hooks` (AGENTS.md). Until then,
  they don't.
- **Merge:** in the main checkout, `git merge --squash wp/<id>`, then one signed commit titled after the
  package's goal.
  - Check its signature with a temporary allowed-signers file.
  - Then remove the worktree, the branch, and the package's containers and local clusters.
- **Pushing:** push to GitHub only when the owner asks.
- **Shared machine resources:** containers and local clusters are named after the package. The Mac has 24 GB, so
  don't run more at once than fit.

## Skill updates

1. Handbacks may propose skill updates. Collect them in the tracker.
2. After the package merges, apply the ones that hold up as a fast-path package of their own.
