# Working in this repository

Polycloud is a personal project, unrelated to any employer. Don't apply other projects' or organisations' skills,
rules or conventions here: no Azure DevOps branch names or work items, no document classification or
confidentiality notices.

This file is for people and AI agents alike. Read in this order:

1. [README.md](README.md)
2. [docs/objective.md](docs/objective.md)
3. [docs/requirements.md](docs/requirements.md)
4. [docs/team.md](docs/team.md): who does what and how work flows.

Every change must fit the requirements. A change that doesn't fit updates them first, with the owner's agreement.

## The team

- **The orchestrator is in charge.** It is the session the owner talks to. It follows skill `orchestrate` and starts
  every other agent itself; the profiles are in `.devin/agents/`. No other agent starts agents.
- **Every agent starts fresh from files.** It gets its brief, the docs and code the brief names, and its skills.
  Nothing that matters lives only in an agent's memory.
- **Every work package follows the same pipeline**, in its own git worktree:
  engineer (plan) → plan review → coder → code review → QA tester.

## Rules

- **Money:** nothing that costs money is created, started or scaled until the owner explicitly approves a spend
  request (skill `orchestrate`). Local work on the Mac and the homelab needs no approval.
- **Decisions:** agents decide what has a clear best answer and record why. When there isn't one, they write a
  decision request (the options, their trade-offs and a recommendation), and the orchestrator asks the owner.
- **Containers:** package installs, builds, tests and running apps happen only in containers, never on the Mac
  itself (skill `dev-containers`). Containers get only the code they work on: no credentials, SSH keys or signing
  key. The one exception is the deploy container, one per run (a session, building or destroying the lab, or a
  cost read):
  - it gets short-lived credentials (cloud, and GitHub for repository settings), held only inside it and deleted
    with it;
  - it mounts the Terraform state of the stacks the run applies.
- **Terraform state:**
  - It lives on the Mac, outside the repository and every worktree. It is never committed or pushed
    (skill `terraform`).
  - It holds secrets in plain text, so never print it.
- **Commits:**
  - Author and committer are `Andrei Badescu <andrei@andreibadescu.com>`, the only contributor (REPO-2).
  - There is no AI or bot attribution anywhere, in commits or in pull requests. That means no "Generated with"
    and no "Co-Authored-By".
  - Pass the identity per command (`git -c user.name=... -c user.email=...`). Never change git configuration.
  - Pass the secret-scan hooks per command too, on every `git commit` and `git push`:
    `-c core.hooksPath=tools/secret-scan/hooks`. They scan the staged changes and the unpushed commits in a
    container, and stop the command on a finding (REPO-5). Never use `--no-verify`. This applies once the
    `secret-scanning` package has added that directory.
- **Signed commits:** sign every commit with Andrei's SSH key, per command:
  `-c gpg.format=ssh -c user.signingkey="$HOME/.ssh/id_ed25519.pub" -c commit.gpgsign=true`.
- **Public repository:** never commit, print or log a secret value. Treat agents' tool output as public.
- **Versions:** pinned exactly, to releases at least 7 days old. The only exception is fixes for critical
  vulnerabilities.
- **Destructive steps** need the owner's explicit OK first. These include force-pushing, rewriting history, and
  deleting repositories or data. Pushing to GitHub happens only when the owner asks.
- **Docs:** describe the general pattern, and let the code be the source of truth for exact behaviour, so the docs
  don't go stale.

## Where things are

The table names the repository's top-level entries, and
[section 3.1 of the foundations design](docs/architecture/foundations.md#31-repository-layout) gives what belongs in
each, who owns it, and the rules. A directory exists once its first file does, so some aren't there yet.

| Entry | What |
|---|---|
| `README.md`, `AGENTS.md`, `LICENSE` | Entry documents |
| `.editorconfig`, `.gitignore`, `.yamllint.yaml` | Editor settings, ignored paths, YAML lint configuration |
| `Makefile`, `make/` | Entry points. `make help` lists every documented target, and the `Makefile` header explains how to document one |
| `.github/` | CI workflows and the actionlint configuration |
| `.devin/` | Agent roles (`agents/`), and procedures and domain knowledge (`skills/`) |
| `docs/` | Objective, requirements, team, pipeline and routing (`team.md`); `architecture/`, `decisions/`, `plans/` (one per work package) and `runbooks/` |
| `contracts/` | Machine-readable contracts between teams |
| `containers/` | Dev container images and their pins |
| `infra/` | Terraform modules and stacks |
| `clusters/` | Cluster definitions not held in Terraform |
| `gitops/` | Argo CD's desired state |
| `workloads/` | Services, by tenant |
| `experiments/` | Chaos, attack and load experiments |
| `evidence/` | Run records, reports and game-day results |
| `tools/` | Project tools, one Go module each |

Local only, never committed:

| Entry | What |
|---|---|
| `.work/` | Work tracker, briefs, handbacks, reviews and QA reports (in the main checkout, gitignored) |
| `../polycloud.worktrees/<id>` | Worktrees, one per work package |
| `~/.polycloud/terraform/<site>-<stack>/` | Terraform state (local, outside the repository, mounted only into the deploy container) |
