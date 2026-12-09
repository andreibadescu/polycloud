# The team

Polycloud is built by a team of AI agents, coordinated by one orchestrator, with the owner approving money and the
decisions that have no clear best answer.

## How the team is organised

- **Few stage roles.** A stage is a step in the pipeline: design, plan, code, review, test.
- **Specialists only where judgement is needed.** That is the engineers, who plan the work.
- **Domain knowledge lives in skills** (`.devin/skills/`), not in agents. A coder working on AWS loads the `aws`
  skill; there is no separate "AWS coder".
- **A fresh agent for every task.** Its context holds exactly what that task needs.

## Stage roles

| Role | Does | Starts with | Hands back |
|---|---|---|---|
| **Orchestrator** (the root session) | Keeps the work tracker, starts agents, enforces the gates, batches questions for the owner, merges. Never designs or codes. | AGENTS.md, the tracker, short handbacks | Status to the owner |
| **Architect** | The big picture for each increment: what runs where, regions and zones, contracts between teams. Splits the increment into work packages, each with one owner. | Requirements, current designs and decisions | A design doc and its work packages |
| **Architecture reviewer** | Checks the design against the requirements, cost, security and the existing architecture | The design and the requirements | A verdict and findings |
| **Engineer** (one per domain, below) | Plans one work package in detail: modules, resources, values, versions, verification, cost | Brief, domain skill, the relevant design, the relevant code | An implementation plan |
| **Plan reviewer** | Checks the plan for correctness, cost, security and whether it can be tested | The plan and its brief | A verdict and findings |
| **Coder** | Writes the code exactly to the plan. If the plan is wrong, it stops and reports back instead of improvising. | The plan, its skills, the paths it may change | Commits in the worktree |
| **Code reviewer** | Reviews the diff against the plan | The diff and the plan | A verdict and findings |
| **QA tester** | Proves the "done when" criteria and requirement IDs on the running system. Never fixes anything. | Brief, plan, running system | Pass or fail, with evidence |

## Engineers

| Team | Engineer | Domain skill |
|---|---|---|
| Infrastructure | AWS engineer | `aws` |
| Infrastructure | Azure engineer | `azure` |
| Infrastructure | GCP engineer | `gcp` |
| Infrastructure | Bare-metal engineer (homelab Talos, VMs, the MacBook) | `bare-metal` |
| Infrastructure | Network engineer | `network` |
| Infrastructure | FinOps engineer | `finops` |
| Platform | Kubernetes platform engineer | `kubernetes-platform` |
| Platform | Mesh engineer | `mesh` |
| Platform | Developer platform engineer | `developer-platform` |
| Data | Database engineer | `database` |
| Data | Messaging engineer | `messaging` |
| Data | Disaster recovery engineer | `disaster-recovery` |
| Cross-cutting | Security engineer | `security` |
| Cross-cutting | SRE | `sre` |
| Product | Shop engineer | `shop` |

- **Two modes.** An engineer either plans a package it owns, or is *consulted* on another engineer's plan and
  reviews it through its own domain.
- **Who is consulted:**
  - the security engineer, on anything touching identity, secrets or exposure;
  - the SRE, on anything that runs;
  - the FinOps engineer, on anything billable.
- **Later work reuses these roles.** Chaos testing, red team and performance testing come at the end of the
  project, done by engineers, coders and QA with their own skills.

## How work flows

```
requirement IDs
  → architect → architecture reviewer        (the owner decides only what has no clear best answer)
  → work packages, in dependency order; independent ones in parallel
      engineer (plan) → plan reviewer + consulted engineers → coder → code reviewer → QA tester
  → the orchestrator merges, signed
```

### Work packages

The architect writes each work package with these fields, and the orchestrator routes it by them:

```yaml
- id: aws-network
  goal: VPCs in 2 regions × 3 zones, per the address plan
  requirements: [TOP-2, NET-5, COST-5]
  owner: aws-engineer
  consult: [security-engineer, finops-engineer]
  depends_on: [address-plan]
  paths: [infra/aws/network/**]
  done_when:
    - terraform validate and plan are clean
    - the plan shows 2 regions × 3 zones with the address plan's ranges
```

**Fast path:** trivial changes, such as a version bump or a typo, skip planning and go coder → code reviewer → QA.

## Rules that keep context clean

1. **Memory lives in files, not in agents:**
   - requirements, designs, decisions and plans are committed;
   - the tracker, briefs, handbacks and reviews are local, in `.work/`.
2. **Agents receive a brief file, never a pasted conversation.** They read what the brief lists, and the paths
   they may change.
3. **Handbacks are short**, about 200 words. The orchestrator reads handbacks, never code.
4. **Reviewers never see the author's reasoning.** They get only the output and its inputs, and they run on a
   different model family than the authors.
5. **Reviews repeat, with no round limit, until one finds nothing.** Only then does the work move on or merge.
   - A review approves only when it has no findings, minor ones included. Reviewers report real problems, not
     preferences or style.
   - After each fix, a fresh reviewer checks the output again. It also gets the earlier reviews of that output, to
     check that their findings stay resolved.
   - The orchestrator asks the owner when the rounds stop converging: the same finding comes back after being fixed
     twice, or the author and the reviewer disagree on whether something is a problem.
   - The orchestrator's decisions during fix rounds, and the owner's answers, go in
     `.work/<id>/owner-decisions-<n>.md`. The author and later reviewers read them as inputs.
6. **A work package fits one coder in one fresh context**, for example one module or one component. It lists the
   paths it may change, and each package has its own worktree.
7. **Fresh agents per stage.** The only reuse is within one package: the same engineer or coder is resumed to fix
   its own review findings.
8. **Sub-agents can't ask the owner anything.** Questions go into the handback, and the orchestrator asks.

## Separation of duties

- **Nobody approves their own work.** Whoever builds something never reviews it, and only QA decides that it
  works.
- **Cost is guarded by code first:** budgets, expiry tags and the cleanup job. Reviews come on top.
- **The red team never edits the defences.**
