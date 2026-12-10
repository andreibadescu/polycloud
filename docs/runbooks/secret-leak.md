# Runbook: a secret found or leaked

What to do when a secret scan stops a commit or a push, the CI scan fails, or GitHub reports a secret. The scan
itself is `tools/secret-scan/scan.sh`, run in a container by the hooks in `tools/secret-scan/hooks`, by
`make secret-scan` and by the `secret-scan` workflow; the code is the source of truth for its exact behaviour. Its
policy files, `tools/secret-scan/betterleaks.toml` and `tools/secret-scan/.betterleaksignore`, are read from local
`main` (CI: from the pushed commit), never from a branch, the work tree or the index, and every scan's header line
names the policy commit it used.

## 1. When it applies

- A hook stopped a `git commit` or a `git push` (every one passes `-c core.hooksPath=tools/secret-scan/hooks`,
  `AGENTS.md`).
- The `secret-scan` CI check failed.
- GitHub secret scanning raised an alert.
- GitHub push protection rejected a push.
- A secret appeared anywhere else, agents' tool output included, which `AGENTS.md` treats as public.

## 2. First rule

Never paste, print or log the value: not in chats, commits, issues, reports or tool output. Refer to a finding by its
rule, file, line and commit, as the scan prints them. An agent stops, reports to the orchestrator, and doesn't open
the value.

## 3. Reading the result

All of these block on purpose.

- **`secret-scan: secrets found`:** a finding, listed above it as `secret-scan: <rule> in <file> line <n>`, with
  ` commit <id>` for a committed one. If `the scan failed` appears too, treat it as a finding first: the findings are
  real, and items 4 to 6 apply. Then fix the failure's cause and run the scan again until a run passes with neither
  line, since part of the change may not have been read.
- **A broken policy on local `main`:** `the scan failed` in every scan of every worktree, with the header naming local
  `main`'s policy commit and the message naming a policy file or a configuration error. Every commit and push stops,
  a fix or a revert included, since each is scanned with the same policy. An agent stops and reports. The owner, on
  host git, takes the policy commit back (it can't have been pushed with the hooks on, since the pre-push scan fails
  too): `git reset --keep <the commit before it>` on `main`, a history change of an unpushed commit that needs the
  owner's OK. A corrected policy then lands as item 7 describes.
- **`secret-scan: the scan failed`:** nothing was checked. The lines above it give the reason, for example:
  - a shallow clone, a missing object, a git step that failed, or a scanner error;
  - a staged path the scan can't name: a space, a non-ASCII byte, `$`, a backtick, `;`, a quote or any character
    outside `A-Z a-z 0-9 . _ - /`. Rename the file, then commit again;
  - an extracted file the scanner skipped as binary, because its start looks like a binary format. It can't be
    committed as it is: change the start of the file so it no longer begins with a binary signature, or keep the file
    out of git. An agent reports to the orchestrator, and the owner picks one;
  - a staged root-level `.gitleaksignore` or `.betterleaksignore`. Take it out of the change: suppression lives only
    in `tools/secret-scan/.betterleaksignore` (item 7);
  - local git state: a `.gitleaksignore` or `.betterleaksignore` inside `.git` or at the main checkout's work-tree
    root, attribute rules in `.git/info/attributes`, or a `.git/info/grafts` file, whatever it holds. `AGENTS.md`
    forbids agents to change git state, so an agent stops and reports to the orchestrator, naming the file but not
    its lines. Then the owner, on the host:
    - for `info/attributes`, removes the rules, or OKs their removal; a file left with only comments passes;
    - for a `.gitleaksignore` or `.betterleaksignore` inside `.git` or at the main checkout's work-tree root, deletes
      the file (a committed one with a commit that removes it), or OKs its deletion. While it exists, one inside
      `.git` stops every commit and push from every worktree; one at the work-tree root stops only scans in the
      main-checkout form: commits, merges and pushes from the main checkout, and CI. Linked worktrees never see it.
      Any entry really needed goes in `tools/secret-scan/.betterleaksignore`, through item 7;
    - for `info/grafts`, deletes the file itself, or OKs its deletion. Removing its lines isn't enough: the scan
      refuses the file while it exists. To keep the grafted view, `git replace --convert-graft-file` turns the grafts
      into replace refs and deletes the file; the scan ignores replace refs and reads the original history.

    Then the scan runs again. Until then every commit and push from every worktree stops, the orchestrator's merges
    included, except for a work-tree-root ignore file, whose scope is given above.
- **A message before the scan, on the Mac:** the scanner image isn't pulled and the Mac is offline,
  `container system start` is needed, or make refused a value. Fix the cause and run the git command again.
- **A failed, timed-out or cancelled CI check without either `secret-scan:` line:** a step before the scan failed (a
  hook's file mode, the image pull from GHCR, Docker itself, or a value make refused), or the run hung or was
  cancelled. Fix the cause or, for a registry outage or a hang, re-run later. Until a run passes, the pushed commits
  count as unscanned.

Never bypass: no `--no-verify`, no other `core.hooksPath`, and never GitHub push protection's bypass.

## 4. Not committed (pre-commit)

Remove the value from the change, and keep it where it belongs: the secret manager, or a sign-in inside the deploy
container. It never left the Mac, unless it appeared in tool output; then item 6 applies as well.

## 5. Committed, not pushed

This covers the pre-push hook, a push that GitHub push protection rejected, and a package branch not yet merged and
pushed. The value is only in local history.

- Revoke or rotate it at the issuer if it is a real credential. This step is required.
- Remove it from every unpushed commit that holds it, with git on the host: `git commit --amend` for the last commit,
  an interactive rebase for earlier ones. Pass the `AGENTS.md` identity, signing and hooks flags, so every rewritten
  commit is signed again. An amend runs the pre-commit hook, but an interactive rebase doesn't run it for most of its
  steps, so the rewritten commits are checked by `make secret-scan` and by the pre-push hook, not at commit time.
- Rewriting history needs the owner's explicit OK first (`AGENTS.md`): ask through the orchestrator before the
  rewrite. If the owner refuses, the branch stays local and isn't pushed, because GitHub push protection would block
  it and its bypass is forbidden.
- A revoked entry (item 7) isn't an option here: it applies only to secrets already pushed.
- Check with `make secret-scan` afterwards.

## 6. Publicly exposed

Pushed (the CI scan or a GitHub alert), or seen in tool output, a chat, an issue or a log. Assume it is compromised
at once.

- From the moment of detection, keep a UTC timeline without the value: when and where it was exposed, detected and
  revoked, and what the audit logs showed. It records the exposure window.
- Revoke or rotate it at the issuer (AWS, Azure, Google Cloud, GitHub, or an SSH or signing key). This is the
  required step.
- Check the provider's audit logs and the cost guardrails for use.
- **Only when the value is in pushed git history:** leave the history in place and add a reviewed revoked entry
  (item 7), so `make secret-scan` and CI go green again; GitHub's guide says a revoked secret generally needs no
  rewrite. A rewrite and force-push is optional and destructive: it needs the owner's explicit OK, uses git on the
  host with the `AGENTS.md` identity, signing and hooks flags, and pushes with a host `git push`. It doesn't un-leak:
  clones, forks and caches keep the value. Close the GitHub alert as revoked.
- If the value is also in unpushed commits, item 5 applies to them too.
- Write a blameless postmortem, with the timeline and without the value, in `evidence/incidents/<id>/`.

## 7. A false positive, or a revoked secret left in history

Suppression is an entry in `tools/secret-scan/.betterleaksignore`, or, only when no entry form can hold the false
positive, a rule allowlist in `tools/secret-scan/betterleaks.toml`. A code reviewer reviews every entry, alone,
before it lands; one that widens a rule allowlist also needs the security engineer in consult. Inline allow
markers, other scanner configuration files, ignore files anywhere else and `.gitattributes` entries suppress
nothing.

- **First, change the text** if it isn't committed yet, so it doesn't look like a credential, for example an obvious
  placeholder.
- **Where it applies:** an entry or allowlist on a branch applies to no commit, push, `make secret-scan` or CI run
  until it is committed on local `main` (CI: until it is in the pushed commit). The orchestrator lands it alone on
  `main` after review: validated first in a container, then only the branch's change merged onto `main`, then the
  landed policy checked. If a false positive stops a commit mid-package, the coder commits the entry alone on the
  branch, unstages the stopped change (`git reset -q`, keeping the file), stops and reports; after the review and the
  landing, the orchestrator merges `main` into the branch, and the commit then passes. The scan's header line shows
  which policy commit applied.
- **Two forms:**
  - `<commit>:<file>:<rule>:<line>` for a finding in a commit already pushed, which is never rewritten, and for a
    false positive in a package-branch commit whose text was reworded later on the branch, so the squash merge
    doesn't carry it to `main`;
  - `<file>:<rule>:<line>` for a false positive made on a package branch, because the squash merge gives `main` a new
    commit. It matches that file, rule and line in every commit, so it is broader: reviews accept it only when the
    text can't be changed.
- **Two kinds,** each entry preceded by `#` comment lines that name the kind, the rule, the date and the reviewer, and
  never the value:
  - **false positive:** the reason it isn't a credential. Either form;
  - **revoked:** a real secret already pushed, left in history after it was revoked. Always the commit form. The
    comment names the issuer and the date it was revoked there. Never used for unpushed commits (item 5).
