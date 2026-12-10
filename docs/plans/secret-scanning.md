# Plan: secret-scanning

- **Owner:** security-engineer. **Consulted:** sre.
- **Design:** [foundations](../architecture/foundations.md), sections 1 (REPO-5 row), 2.1, 3.1, 3.11 and 6; decisions
  0001, 0006 and 0007; the `dev-images` plan, sections 3.2 and 3.14; the `repo-skeleton` plan, sections 3.2 to 3.5;
  `.work/secret-scanning/owner-decisions-1.md` (2026-12-10).
- **Revised** in fix round 1 (2026-12-10), for the plan reviewer's findings 1 to 6, the SRE's findings 1 to 7, and
  owner-decisions-1 items 2 and 3; in fix round 2 (2026-12-10), for the plan reviewer's findings 1 to 5, the SRE's
  findings 1 to 5, and owner-decisions-1 item 4; in fix round 3 (2026-12-10), for the plan reviewer's findings 1
  and 2 and the SRE's findings 1 to 3; in fix round 4 (2026-12-10), for the plan reviewer's finding 1 and the
  SRE's finding 1; in fix round 5 (2026-12-10), for the plan reviewer's finding 1; in fix round 6 (2026-12-10),
  for the plan reviewer's finding 1 and the SRE's finding 1; in fix round 7 (2026-12-10), for the plan reviewer's
  findings 1 to 3 and the SRE's finding 1 and notes; in fix round 8 (2026-12-10), for the plan reviewer's finding 1
  and the SRE's note on the replace-ref cases; in fix round 9 (2026-12-10), for the finding both reviewers raised on
  `info/grafts`; in fix round 10 (2026-12-10), for the plan reviewer's findings 1 and 2 and the SRE's finding 1; in
  fix round 11, for owner decision 5; and in fix round 12 (2026-12-10), for the coder's measured V0 results: the
  scanner is pointed at the common directory (history, push) or at extracted staged lines (`dir`), with no count
  check; and in fix round 13 (2026-12-10): no ignore file may sit at the scanner's source, safe staged paths only,
  a stricter patch parser, binary-skip detection, V0 g's pass conditions and runbook fixes; and in fix round 14
  (2026-12-10): `\ No newline` lines skipped, ignore files refused at the main checkout's work-tree root, the skip
  rule in step 9, every offender named in one run, and runbook routes; and in fix round 15 (2026-12-10): the
  work-tree-root case moved to V3.13.7, the runbook's scope for it, and V3.11's no-newline and `MZ` cases fixed; and
  in fix round 17 (2026-12-10, owner decision 6): two reviewed rule allowlists in `betterleaks.toml` for the coder's
  10 false positives (3.8, V0 n), and the `diff.noprefix` result accepted as fail-closed (V0 l); and in fix round
  17b (owner decision 7): the staged scan reads both policy files from `HEAD` (3.4 steps 5 and 8, V3.14.2, V3.14.5);
  and in fix round 17c (owner decision 8): push and history scans read them from `origin/main` (else `HEAD`), CI on
  a pull request from the base commit; and in fix round 18 (owner decision 9, replacing 8): every local scan reads
  them from local `main`, CI from the pushed commit, `<policy>` is `scan.sh`'s third argument, 3.8's merge order,
  V0 n and V2.2 pass the branch commit before the merge, no literal test values in V0 n, and runbook scopes; and
  in fix round 19 (owner decisions 10 and 11): the mid-package landing route, validation before and after a
  landing, a merge-based landing (`git apply --3way --index`), the hooks pinning the policy source, the D1 re-run's
  place before the squash merge, V0 n's scratch policy commit, and the runbook's broken-policy route; and in fix
  round 20 (owner decisions 12 and 13): who approves an entry, the squash merge keeping `main`'s policy files, the
  coder unstaging before a mid-package merge, and V3.13's `main` and V3.14.1 to V3.14.2 fixed to land cleanly;
  and in fix round 21: policy paths restored one at a time after the squash merge, and V3.13's empty first landing;
  and in fix round 22, from the coder's measured V0 n and V0 l: 3.8's allowlist patterns corrected, one entry for
  cd63261's committed pattern, and the header-prefix text corrected (step 1 already overrides them); and in fix
  round 23: QA merges `main` after V3.13's landing and before V3.14.1's entry, V2.2 lands both policy files, V0 l's
  header-prefix cases and stop rule, and 3.8's commit form for an unpushed branch commit, named to the code reviewer.
- **Facts checked** at the sources listed at the end, in December 2026 (on or after 2026-12-10). The 7-day cutoff for
  every pin in this plan is **2026-12-03**, as in `dev-images`.

## 1. Goal, requirement IDs, done when

**Goal:** Secret scanning in a container at three points, namely a pre-commit hook that scans the staged changes, a
pre-push hook that scans the commits not yet pushed, and CI on every push with the full history, plus make secret-scan
for the full history and a runbook for a leaked secret. The hooks live in tools/secret-scan/hooks, and every git commit
and git push passes -c core.hooksPath=tools/secret-scan/hooks, as the AGENTS.md commit rule requires, so no git
configuration is changed

**Requirement IDs:** REPO-5, REPO-1, SEC-2

**Done when:**

- D1. make secret-scan scans the full history of every branch in a container and reports zero findings
- D2. in a throwaway repository outside this one, a planted fake credential is detected, and the repository is deleted
  afterwards
- D3. in that throwaway repository, git -c core.hooksPath=<path to tools/secret-scan/hooks> commit with a staged fake
  credential is stopped, and git push with that flag is stopped when an unpushed commit (made without the hook) holds
  one, each naming the file and rule without printing the value
- D4. both hooks run their scan in a container, need nothing installed on the host beyond section 2.1, and pass on a
  clean staged change and clean unpushed commits
- D5. after the owner pushes to GitHub, the CI scan runs on push with the full history and uses only actions pinned by
  full commit SHA

**Paths this package may change:** `tools/secret-scan/**`, `make/secret-scan.mk`, `.github/workflows/secret-scan.yml`,
`docs/runbooks/secret-leak.md`. Nothing else.

## 2. Inputs relied on

- **Design 2.1:** the host runs only git and signing, `make`, the Apple `container` CLI, colima with the Docker CLI,
  kind and talosctl.
- **Design 3.1:** the paths above are this package's. Secret scanning covers every path, `testdata/` included. A
  directory appears with its first file, and nobody adds placeholders.
- **Design 3.11:** one workflow file per package, least-privilege `permissions`, no `pull_request_target`, actions
  pinned by full commit SHA, and CI uses the same images, by digest, as the Mac.
- **Design 1, REPO-5 row:** GitHub's own secret scanning and push protection belong to `github-settings`. This package
  doesn't depend on them, and they back it up (section 8).
- **`AGENTS.md`:** every `git commit` and `git push` passes `-c core.hooksPath=tools/secret-scan/hooks`, never
  `--no-verify`, with the identity and SSH signing passed per command, and git configuration is never changed.
  Destructive steps, such as rewriting history or force-pushing, need the owner's explicit OK first.
- **Owner decisions 1 (2026-12-10):**
  - item 1: `tools/secret-scan/` holds shell hooks and settings and is not a Go module. Accepted; the architect records
    the exception after this package merges;
  - item 2: incident postmortems go in `evidence/incidents/<id>/`, next to `evidence/gamedays/<id>/`. The runbook names
    the directory. It isn't this package's path, so nothing is planned there;
  - item 3: revoking a leaked secret is the required step. A history rewrite or force-push needs the owner's explicit
    OK. A revoked secret left in history is suppressed with a reviewed entry that names it as revoked (3.8);
  - item 4: a real secret in a committed but unpushed commit is revoked, then removed from the unpushed commits with
    host git (amend or rebase, signed, hooks on), after the owner's explicit OK asked through the orchestrator. A
    refused rewrite means the branch isn't pushed. Keeping the history with a revoked entry applies only to secrets
    already pushed, because GitHub push protection would block every later push and its bypass stays forbidden.
- **`repo-skeleton` (merged):**
  - the `Makefile`: `ROOT`, `CONTAINER_CLI` (`docker` only with `GITHUB_ACTIONS=true`), fragment rules 1 to 9, the
    lexical rules, the host-tool rule, and the comment line above each image reference (tag and release date) that
    `pin-check` reads;
  - `make lint` (yamllint strict at 120 columns, actionlint with shellcheck), which the new workflow must pass;
  - `lint.yml`'s checkout pin, `actions/checkout@3d3c42e5aac5ba805825da76410c181273ba90b1  # v7.0.1`, reused as is.
- **`dev-images` (merged):**
  - 3.2 and owner rule O1: the worktree is mounted read-only, and nothing a container writes reaches anything the host
    runs, `tools/secret-scan/hooks/` included;
  - 3.14: the mount rule and the flag allowlist. A new mount form or networked line is reviewed by the security
    engineer like a mount. Section 8 holds that review for this package's three exceptions;
  - the pinned cosign v3.1.6 digest in `make/containers.mk` (section 4 reuses the same digest).
- **Skill `dev-containers`:** a bind source must be an existing directory, guest mounts must not nest, and an unnamed
  `--rm` container is fine when it mounts no volume.
- **Skill `orchestrate`:** worktrees are created with `git worktree add ../polycloud.worktrees/<id> -b wp/<id> main`,
  so the admin directory is `.git/worktrees/<id>` in the main checkout. Merges are `git merge --squash` followed by one
  `git commit`.

**Consumers:** every later commit and push (`AGENTS.md`), including the orchestrator's merges and pushes in the main
checkout; skill `orchestrate`'s merge steps, which gain 3.8's "Landing a policy change" (validate in a container,
land only the branch's change with `git apply --3way --index`, check the landed policy), its mid-package route
(coder unstages and stops, a code reviewer reviews the entry, with the security engineer in consult for a
rule-allowlist change, the orchestrator lands it and merges `main` into the branch), QA's default-source D1 re-run
in the worktree before the squash merge, the squash merge keeping `main`'s policy files (restored one path at a
time: `git checkout HEAD --` for a path `HEAD` holds, `git rm -q -f --ignore-unmatch --` otherwise), and the runbook's
broken-policy route; the orchestrator updates the skill (owner decisions 9 to 13); `pin-check`, which reads the image comment lines in `make/secret-scan.mk` and the action pin in
`secret-scan.yml`; code reviewers, who review every suppression entry, and the security engineer, consulted for
every rule-allowlist change (3.8, owner decision 13).

## 3. Approach

### 3.1 Files

| File | Mode | What |
|---|---|---|
| `tools/secret-scan/hooks/pre-commit` | 100755 | Host hook: works out where the staged changes are, then runs `make secret-scan-staged` (3.5) |
| `tools/secret-scan/hooks/pre-push` | 100755 | Host hook: reads the refs being pushed, then runs `make secret-scan-push` (3.5) |
| `tools/secret-scan/scan.sh` | 100644 | Runs inside the scanner image with `sh`: validates its arguments, builds the shim (3.3), proves git can read what will be scanned, runs the scanner, and turns its exit code and error-level log lines into one result (3.4) |
| `tools/secret-scan/report.tmpl` | 100644 | Go text template that prints one line per finding, with no value (3.4) |
| `tools/secret-scan/betterleaks.toml` | 100644 | The bundled rules (`useDefault`) plus the two reviewed rule allowlists of 3.8. Scans read it from local `main` (CI: the pushed commit), copied to `/tmp/secret-scan/policy/` (3.4 steps 5 and 8), never from the work tree; fix rounds 17 and 18 |
| `make/secret-scan.mk` | 100644 | Targets `secret-scan`, `secret-scan-verify` (documented), `secret-scan-staged`, `secret-scan-push` (internal) (3.6) |
| `.github/workflows/secret-scan.yml` | 100644 | CI: full history on every push and pull request (3.7) |
| `docs/runbooks/secret-leak.md` | 100644 | What to do when a scan or GitHub finds a secret (3.9) |

`tools/secret-scan/.betterleaksignore` is created only when a reviewed entry needs it (3.8). There is no Go module
under `tools/secret-scan/` (owner decision 1): the scanner is an upstream binary in its own image, and the hooks must be
shell scripts because git runs them on the host.

### 3.2 Scanner and how every scan runs

**Scanner:** Betterleaks v1.10.1, the stable line, from its own image `ghcr.io/betterleaks/betterleaks:v1.10.1`,
pinned by index digest (section 4 gives the choice against Gitleaks).

**One container form for every scan,** under both CLIs, with no name because it mounts no volume:

`run --rm --network none --user 65534:65534 --cpus 2 --memory 1G --volume $(ROOT):/work:ro [--volume <common>:/scan:ro]
--workdir /work --entrypoint /bin/sh $(SECRET_SCAN_IMAGE) tools/secret-scan/scan.sh <mode> <arguments>`

- `/work` is the checkout that holds this package: `scan.sh` and `report.tmpl` come from it. The policy files
  (`betterleaks.toml`, `.betterleaksignore`) don't: `scan.sh` reads them with git from local `main`, or from the
  explicit policy revision (3.4 step 5).
- **The scanned history** is the git directory of the repository the command runs in. Git's history isn't always
  inside the worktree: in a linked worktree, `.git` is a file that points to `<main checkout>/.git/worktrees/<id>`,
  and the objects and refs sit in the main checkout's `.git` (the *common directory*). A make recipe can't run git on
  the host (the host-tool rule), so the container reads the common directory itself, **read-only**:
  - when the common directory is this checkout's own `.git` directory (the main checkout, and CI's clone), it is
    already inside `/work`, and there's no second mount: `<common>` in the container is `/work/.git`;
  - otherwise (a linked worktree, or another repository such as QA's throwaway one), it is mounted at `/scan` with
    `:ro`, and `<common>` in the container is `/scan`. Guest paths don't nest, and the host paths don't overlap.
- No environment variables, no ports, no credentials. The image runs as root by default, so `--user 65534:65534`.
- `--cpus 2 --memory 1G`, as `make lint`. Each scan lives for one run.

### 3.3 Scan modes and the shim

Three modes, all with the same scanner flags (3.4). `<filter>` is `--diff-filter=uxdb`.

| Mode | Started by | Scans | Scanner arguments |
|---|---|---|---|
| `history` | `make secret-scan`, CI | Every commit reachable from any ref, all worktrees' `HEAD`s included | `--log-opts` with `--full-history <filter> --diff-merges=first-parent --no-textconv --no-ext-diff <tip>...` |
| `staged` | pre-commit hook | The index that `git commit` is about to commit, against `HEAD` | `dir .` on the added lines `scan.sh` extracts (3.4 step 6) |
| `push` | pre-push hook | The commits reachable from the pushed objects and from no remote-tracking ref | `--log-opts` with `--full-history <filter> --diff-merges=first-parent --no-textconv --no-ext-diff <rev>... --not <remote tip>...` |

`<tip>...` and `<remote tip>...` are object IDs that `scan.sh` resolves in the shim (3.4 step 5), not ref names: the
tips of every ref and every worktree's `HEAD`, and the tips of every remote-tracking ref. With no remote-tracking ref,
`--not` and its list are left out.

Why these options:

- Betterleaks runs `git log -p -U0` followed by the `--log-opts` words, split on single spaces. Without `--log-opts`
  it uses `--full-history --all --diff-filter=tuxdb` [S14]. With `--log-opts`, it runs one git process, so git's own
  filtering and patch output hold [S2][S17]. The history mode keeps `--full-history`, replaces `--all` with explicit
  tips, and changes the rest, as below.
- **`--diff-filter=uxdb`, not the default `tuxdb`:** lower-case letters exclude. `t` would exclude type changes: a
  symlink or a submodule replaced by a regular file, or the reverse [S19]. A credential written into a file that
  replaced a symlink would then never be scanned. `uxdb` still leaves out unmerged, unknown, deleted and broken pairs:
  deletions only remove lines, and the scanner reads added lines. V3.10 proves a type change is scanned. The staged
  mode's own `git diff` uses no filter [S14].
- **`--diff-merges=first-parent`:** `git log -p` prints no diff for a merge commit, so a value added only while
  resolving a merge is never scanned. That gap is reported open in Betterleaks (#386) and Gitleaks (#1028) [S6]. With
  the first-parent diff, every merge is scanned against its first parent: a value the merge added always shows, and
  the second parent's changes are scanned once more. A third party measured this option finding a merge-only key with
  Gitleaks 8.30.1 [S6]. v1.10.0's changelog lists "detect merge commits" and "dont default to scanning merge requests"
  (#455) without documenting an option [S2], so V0 c and V0 i check what v1.10.1 does with merges, and V3.7 proves
  the result.
- **`--no-textconv --no-ext-diff`:** a text-conversion or external diff driver could rewrite the patch the scanner
  reads. Betterleaks v1.10 already ignores the repository's own git configuration [S2]; these words close it for the
  history and push modes too. In the staged mode, `scan.sh`'s own `git diff` passes `--no-ext-diff` (3.4 step 6).
- **`--not <remote tip>...`:** "not yet pushed" means not on any remote-tracking ref. Polycloud has one remote, so this
  equals that remote's refs. On the first push to an empty repository, every pushed commit is scanned.
- **Explicit tips, not `--all` or `--remotes`.** Betterleaks v1.10.1 doesn't run git in the directory it is given: by
  default it runs git against a private git directory that shares the repository's objects, carries over only
  validated format and work-tree settings, and doesn't load the repository's executable configuration, hooks or
  `info/attributes` [S30]. Which refs and `HEAD`s that directory holds isn't documented, so `--all` or `--remotes`
  there could walk fewer tips than step 6 does in the shim. Object IDs need only the shared objects, so the scanner
  and step 6 walk exactly the same commits. The tips are those `--all` would give in the shim, where every worktree's
  `HEAD` counts unless `--single-worktree` is given [S12]: branches, in-progress worktree branches, detached worktree
  `HEAD`s, tags, `refs/stash` and `refs/remotes/*`. V0 m proves the scanner reaches commits held only by each kind.

**What the scanner is pointed at (revised after the coder's V0, fix round 12).** Measured on the pinned image:
Betterleaks v1.10.1 refuses a linked worktree whose git directory isn't one of `<common>/worktrees/*` unless
`--trust-local-git-config` is given (`sources/git_repo.go`, `populate`, at the tag), so it refused the shim below; it
drops every inherited `GIT_*` variable; and pointed at the common directory itself, read-only, it scans the history
[S33]. So:

- **`history` and `push`:** `betterleaks git <common>`, the common directory itself (`/scan` or `/work/.git`), with
  the mode's `--log-opts` and its explicit tips. No shim is given to the scanner.
- **`staged`:** the scanner gets no git repository at all. `scan.sh` writes the added lines of the staged patch, which
  its own git produces from the shim (3.4 step 6), into files under `/tmp/secret-scan/staged/`, one per staged path,
  each added line at its line number in the staged file and blank lines elsewhere, and runs `betterleaks dir .` there.
  Findings then carry the staged path and its real line number, which the commit-less suppression form needs (3.8).
- **Not `--trust-local-git-config`:** it would load the repository's local configuration into the scanner's git,
  executable settings included, and the overrides of 3.4 step 1 can't reach that git, because the scanner drops
  `GIT_*` variables; the settings of "Repository settings that could blind the scan" would then blind the scanner.

**The shim.** It is now used only by `scan.sh`'s own git (steps 5 and 6), which accepts it. To make that git use
exactly the right `HEAD` and index on read-only mounts, `scan.sh` builds a linked-worktree shim in the container's own
`/tmp`:

- `/tmp/secret-scan/gd/HEAD`: a copy of the scanned git directory's `HEAD`;
- `/tmp/secret-scan/gd/commondir`: one line, the container path of the common directory;
- `/tmp/secret-scan/gd/index`: in the `staged` mode only, a copy of the index file the hook named;
- `/tmp/secret-scan/wt/.git`: one line, `gitdir: /tmp/secret-scan/gd`;
- in the `staged` mode only, an **empty `.gitattributes`** in `/tmp/secret-scan/wt` at the path of every
  `.gitattributes` in the copied index.

Git then treats `/tmp/secret-scan/wt` as a linked worktree whose objects, refs and configuration are the common
directory's. The shim belongs to the container user, and any index refresh writes only the copy. The scanned git
directory is the common directory itself, or `<common>/worktrees/<name>` for a linked worktree's staged changes.

**Why the empty `.gitattributes` files.** Git reads attributes from the work tree, and when a `.gitattributes` is
missing there, from the index [S27]. The shim's work tree is otherwise empty, so every `.gitattributes` in the staged
index would apply to the staged diff. A path marked `-diff` or `binary` then shows as "Binary files differ", which the
extraction of 3.4 step 6 skips (it writes no file for a binary entry). So a committed `.gitattributes` could hide a
credential from the pre-commit scan. An empty file at each of those paths is read instead of the index's copy, so no
committed attribute applies. This doesn't depend on the scanner passing any variable to git. The `history` and
`push` shims have no index and no work-tree files, so no committed attribute applies there either.

**The other attribute sources** [S27] are closed too, in every mode:

- `<common>/info/attributes` has the highest precedence of all, and the shim reaches it through `commondir`. It isn't
  committed, but a `* -diff` line there would make every diff binary, and the scan would report clean without reading
  anything. So 3.4 step 3 fails when that file holds any line that isn't blank or a comment;
- the system file is skipped (`GIT_ATTR_NOSYSTEM=1`);
- the global file can't be found: `HOME=/tmp`, `XDG_CONFIG_HOME` is unset, and `GIT_CONFIG_GLOBAL=/dev/null`.

**Repository settings that could blind the scan.** The repository's own configuration (`<common>/config`, any
`config.worktree`, and every file they pull in through `include.path` or `includeIf`) is read through `commondir`. Some
of its settings can make every diff "Binary files differ", or change the patch so that neither the scanner nor step 6
reads the added lines, so the scan would report clean without reading anything [S29]:

- `core.bigFileThreshold` at a small value treats every file as binary;
- `attr.tree` (git 2.43 or later) reads attributes from a tree instead of the work tree, which would bypass the empty
  `.gitattributes` files, in every mode;
- `core.attributesFile` points at an attributes file;
- `color.ui` or `color.diff` at `always` puts colour codes before every patch line;
- `diff.noprefix`, `diff.mnemonicPrefix`, `diff.srcPrefix` and `diff.dstPrefix` change the file headers the scanner
  parses, and `log.showSignature` adds lines to every commit;
- `log.showRoot` at `false` prints every root commit without its diff, so a credential in a root commit would go
  unscanned in the `history` mode, and in the `push` mode on a first push [S29];
- replace refs (`refs/replace/<id>`, written by `git replace`) make git read a replacement object instead of the
  original. A commit holding a credential, replaced by a clean one, would be scanned as the clean one, while
  `git push` still sends the original, since pack transfer ignores replacements [S31]. A replace ref isn't
  configuration, but `core.useReplaceRefs=false` makes git ignore every replace ref [S29];
- `<common>/info/grafts` rewrites a commit's parents on every parse, and `core.useReplaceRefs` doesn't turn it off. A
  graft that skips a commit adding a credential would hide it from the `history` walk and from step 6 alike, and
  `advice.graftFileDeprecated=false` silences the hint that would otherwise reach step 6's stderr [S32]. No
  configuration entry disables grafts, so 3.4 step 3 refuses the file whenever it exists, whatever it holds: git
  prints its hint as soon as it opens the file, so even an empty one would fail step 6 with an unnamed reason.

Configuration from the command scope, which `GIT_CONFIG_COUNT` provides, takes precedence over every configuration
file, included files too [S29]. So 3.4 steps 1 and 5 set each of these to a safe value there, and the repository's
values never apply to step 6 or to the tips step 5 resolves, whichever file they come from. The scanner's private git
directory doesn't load the repository's executable configuration or `info/attributes` [S30], and Betterleaks drops
every inherited `GIT_*` variable (V0 j, measured), so these entries never reach the scanner: they keep step 6, the
tips and the staged extraction honest. V0 l records, for the history and push modes, whether each setting alone
blinds the scanner; in the staged mode the scanner reads only what step 6 extracts, so it is blinded whenever step 6
is, and these entries are what keep step 6 unblinded.

Files that are binary by content (a NUL byte) stay unscanned in every mode (section 9 item 2).

### 3.4 `tools/secret-scan/scan.sh`

POSIX `sh` (the image's busybox), run as `sh tools/secret-scan/scan.sh <mode> <common> [arguments]`:

- `history <common> <policy>`
- `staged <common> <policy> <worktree name or -> <index file name>`
- `push <common> <policy> <rev>...`

`<policy>` is always the third argument, in every mode: `-` for step 5's default policy revision, or an explicit
object ID (owner decision 9). It comes from `SECRET_SCAN_POLICY_REV` (3.6).

Inside the container, any busybox tool may be used. In this order, stopping at the first failure with the
scan-failure message of step 9:

1. `set -eu`. Unset `CDPATH` and `XDG_CONFIG_HOME`. Export `HOME=/tmp`, `GIT_CONFIG_NOSYSTEM=1`,
   `GIT_CONFIG_GLOBAL=/dev/null`, `GIT_ATTR_NOSYSTEM=1`, `GIT_OPTIONAL_LOCKS=0` and `GIT_TERMINAL_PROMPT=0`. Unset
   `GIT_DIR`, `GIT_WORK_TREE`, `GIT_INDEX_FILE`, `GIT_COMMON_DIR`, `GIT_OBJECT_DIRECTORY`,
   `GIT_ALTERNATE_OBJECT_DIRECTORIES` and `GIT_ATTR_SOURCE`. Export these command-scope entries through
   `GIT_CONFIG_COUNT` (14), `GIT_CONFIG_KEY_<n>` and `GIT_CONFIG_VALUE_<n>`, in this order (step 5 adds a
   fifteenth):

   | n | Key | Value | Why |
   |---|---|---|---|
   | 0 | `safe.directory` | `*` | below |
   | 1 | `core.bigFileThreshold` | `512m` | git's own default, whatever the repository sets (3.3) |
   | 2 | `core.attributesFile` | `/dev/null` | no attributes file from any configuration (3.3) |
   | 3 | `color.ui` | `never` | no colour codes in the patch (3.3) |
   | 4 | `color.diff` | `never` | the same; it takes precedence over `color.ui` |
   | 5 | `diff.noprefix` | `false` | the `a/` and `b/` headers the scanner parses (3.3) |
   | 6 | `diff.mnemonicPrefix` | `false` | the same |
   | 7 | `diff.srcPrefix` | `a/` | the same, for git 2.45 or later |
   | 8 | `diff.dstPrefix` | `b/` | the same |
   | 9 | `log.showSignature` | `false` | no signature lines in the patch |
   | 10 | `log.showRoot` | `true` | git's default: root commits keep their diff (3.3) |
   | 11 | `core.useReplaceRefs` | `false` | read original objects, never replacements (3.3) |
   | 12 | `diff.interHunkContext` | `0` | with `-U0`, no context lines merged between hunks, so the extraction of step 6 sees only `@@` headers and `+`/`-` lines |
   | 13 | `core.quotePath` | `true` | git's default: a path with unusual bytes is quoted, which step 6 then refuses |

   - **Why `safe.directory=*`:** under Docker on the runner, the clone belongs to another uid. The shim belongs to the
     container user, and so does the scanner's private git directory [S30], and git's ownership check examines those;
     the setting covers any check this plan didn't foresee. Git honours `safe.directory` from `GIT_CONFIG_COUNT` only
     from 2.38.0 [S20], so the image's git must be 2.38 or later (V0 b, measured 2.49.1). The setting applies only to
     `scan.sh`'s own git: Betterleaks drops every inherited `GIT_*` variable, and finds the fake in a foreign-owned
     repository without it (V0 j, measured), so S9's passthrough claim doesn't hold for v1.10.1. It is safe here: the data is read-only, the container is offline,
     and the configuration comes from the owner's own repository. V6 is the only planned test of the cross-uid case
     on a real mount; V0 e records whether the Mac's mounts also look foreign to uid 65534.
2. Check the arguments again, as make did (3.6): the mode is one of the three; `<common>` is exactly `/work/.git` or
   `/scan`; `<policy>` is `-` or exactly 40 or 64 characters of `0-9 a-f`; the worktree name is `-` or uses only `A-Z a-z 0-9 . _ -` and isn't `.` or `..`; the index name is
   `index`, `index.lock` or `next-index-<digits>.lock`; in the `push` mode there is at least one rev, and every rev
   uses only `0-9 a-f`.
3. Check the repository: `<common>/HEAD` and `<common>/objects` exist, and `<common>/shallow` doesn't ("shallow clone:
   the full history isn't here"). For a worktree name, `<common>/worktrees/<name>/HEAD` exists and that directory's
   `commondir` resolves to `<common>`. Then, if `<common>/info/attributes` exists, every line in it must be blank or
   start with `#` (after leading blanks); otherwise fail with `<common>/info/attributes holds attribute rules, which
   would hide content from the scan; see docs/runbooks/secret-leak.md`, naming the file but not its lines. If
   `<common>/info/grafts` exists at all, empty or holding only comments included, fail with `<common>/info/grafts
   exists, and git would graft commits or print its hint into the scan; see docs/runbooks/secret-leak.md`. The
   reason covers both cases [S32]: with `advice.graftFileDeprecated` on, git prints its deprecation hint as soon as it
   opens the file, before reading a line, so any grafts file, even empty, would fail step 6 without naming the cause;
   with the advice off, no hint appears, and a graft could hide commits from both the scanner's walk and step 6
   without any sign. So step 3 refuses the file in every case. No configuration entry can override either file, which
   is why they are refused rather than overridden (3.3). If `<common>/.gitleaksignore` or `<common>/.betterleaksignore`
   exists, fail too, naming it: the history and push modes scan `<common>`, and the scanner would read either file as
   suppression entries (step 6, "No suppression from the change itself"). The same applies to the folder that holds
   `<common>`, which is the work tree in the main-checkout form and in CI (the checkout is mounted at `/work` and
   `<common>` is its `.git`): if `/work/.gitleaksignore` or `/work/.betterleaksignore` exists in that form, the scan fails, naming it, in every
   mode, whether or not V0 h shows the scanner reading it. All offenders of this step are named in one run.
4. Build the shim (3.3). In the `staged` mode, the named index file must exist in the scanned git directory. After
   copying it, list the copy's paths whose last component is `.gitattributes` with `git -C /tmp/secret-scan/wt
   ls-files -z`, and create an empty file at each one under `/tmp/secret-scan/wt`, making parent directories as
   needed (busybox `xargs -0`, so any path name works). Git never stores `..`, absolute or `.git` paths in an index,
   so every file lands inside the shim's work tree.
5. Check the shim: `git -C /tmp/secret-scan/wt rev-parse --git-common-dir` prints `<common>`. In the `push` mode,
   `git -C /tmp/secret-scan/wt cat-file -e <rev>` succeeds for every rev. Then:
   - add entry 14, `attr.tree` set to the empty tree of the repository's object format, from
     `git -C /tmp/secret-scan/wt hash-object -t tree /dev/null` (which writes nothing), and raise `GIT_CONFIG_COUNT`
     to 15. Git then reads no attributes from any tree, work tree or index, whatever the repository's own `attr.tree`
     says (3.3); the empty `.gitattributes` files of step 4 stay as a second layer;
   - resolve the tips of 3.3, with entry 11 in force so replace refs are ignored: in the `history` mode, the unique
     object IDs that `git -C /tmp/secret-scan/wt rev-list --all --no-walk` prints (every ref and every worktree's
     `HEAD`); in the `push` mode, those of `git -C /tmp/secret-scan/wt for-each-ref --format='%(objectname)'
     refs/remotes/`. Each must use only `0-9 a-f`. These object IDs, never ref names, go into the mode's `--log-opts`
     words for step 6 and the scanner alike. A `history` scan with no tips (a repository with no commit yet) has
     nothing to scan: it prints step 7's header with a count of 0 and exits 0;
   - **Policy revision** (owner decisions 7 and 9), so no unreviewed change to a policy file applies to the scan of
     the commits that carry it. Every change to local `main` is a squash merge the orchestrator makes after review,
     so:
     - `staged`, `push` and `history` (default `-`): local `refs/heads/main`; if it doesn't resolve, none;
     - CI: the pushed commit, which the workflow passes explicitly (3.7); on `main` every commit is a reviewed merge;
     - an explicit policy argument, a lowercase object ID, overrides the default (tests, V0 n, V2.2).

     The revision is resolved with `git -C /tmp/secret-scan/wt rev-parse --verify --quiet '<rev>^{commit}'`, entry
     11 in force; an explicit argument that doesn't resolve ends in `the scan failed`. Step 7's header names the
     policy revision's object ID, or `none`.
   - **Policy files from that revision.** For each of `tools/secret-scan/betterleaks.toml` and
     `tools/secret-scan/.betterleaksignore`, `git ls-tree <rev> -- <path>` must show mode `100644` and type `blob`,
     and `git show <rev>:<path>` writes it to
     `/tmp/secret-scan/policy/` (a private folder `scan.sh` makes, mode 700). A path absent at the revision, or no
     revision at all (no local `main`), means none: `policy/betterleaks.toml` then holds only `[extend]` and
     `useDefault = true`, and `policy/` holds no ignore file. Any other result (another mode or type, a non-zero
     exit, anything on stderr) ends in `the scan failed`, naming the file. A change to either file goes through
     review and takes effect for every local scan once it is committed on local `main`, and in CI for the commits
     pushed after it. No push is needed for it to apply locally. This package's own policy files land on `main`
     first, in a commit of their own, before the rest of the package (3.8's order).
6. **Prove git can read everything the scanner will read.** Run the scanner's own git command,
   `git -C /tmp/secret-scan/wt log -p -U0` with the mode's `--log-opts` words, or, in the `staged` mode,
   `git -C /tmp/secret-scan/wt diff -U0 --no-ext-diff --staged .`, with stdout to `/tmp/secret-scan/patch` and stderr
   to `/tmp/secret-scan/git.err`. It must exit 0 and leave `git.err` empty.
   - In the `history` and `push` modes, the *expected count* is the number of commits in that patch with at least one
     added line inside a hunk: a line starting with `+` after an `@@` header, before the next `diff` or `commit`
     header line. busybox `awk` counts it. It is printed for evidence only (step 7): the scanner prints no
     commits-scanned line to compare it with (V0 g, measured), so there is no count check.
   - In the `staged` mode, busybox `awk` writes each file's added lines from the patch into
     `/tmp/secret-scan/staged/<path>`, using the hunk headers (`+<start>,<count>`) to put each line at its line
     number in the staged file, with blank lines before it; it counts both `+` and context lines when it tracks the
     line number, in case a context line ever appears. A line starting with `\` (git's `\ No newline at end of
     file`, printed after the `-` or `+` line it belongs to) is skipped: it doesn't count towards the hunk's lines
     or the line number, and is never written (V0 f checks the layout, V3.11 tests it). A hunk header's `+<start>` with no count means a count of 1.
     File headers (`diff --git`, `---`, `+++ b/`) are read only between a `diff --git` line and that file's first
     `@@`; inside a hunk, `awk` reads exactly the lines the header's counts announce, so an added line whose text
     starts `++ b/` (shown as `+++ b/`) stays content. Binary entries ("Binary files differ") and deletions give no
     file.
   - **Files the scanner would skip as binary.** `betterleaks dir` may skip a file whose first bytes match a binary
     format (`MZ`, `%PDF`, `%!`, `{\rtf`, `BZh` and others), and the rest of a long single-line file when a chunk
     starts with one, as Gitleaks' file source does, logging only a debug line `skipping binary file` with the path,
     and exiting 0 with "no leaks found" [S35]. The git modes read patch text and don't. That v1.10.1 does the same is
     to be confirmed by V0 g. If it does, `scan.sh` runs the staged scan with `--log-level debug`, keeps that log
     inside the container and never prints its debug lines (only its own `secret-scan:` lines with the skipped
     paths, and step 9's matching as before), and turns each skip line into `the scan failed`,
     naming the path (route: 3.9 item 3). If a skip prints no such line, the gap is recorded in section 9 as
     pre-commit only: the push hook and CI scan the same lines as patch text and catch it.
   - **Paths, without any shell risk.** Paths come from the `+++ b/` headers. Before any file is written, every path
     must be made only of `A-Z a-z 0-9 . _ - /`, must not start with `-` or `/`, and must have no empty, `.` or `..`
     component; a quoted path (git quotes unusual bytes, entry 13) fails that test, and so does a path with a space
     (git adds a tab after such a `+++` path), `$`, a backtick, `;` or a non-ASCII name. `scan.sh` checks every staged path and
     both ignore-file names below before it fails, then ends the scan with `the scan failed`, naming **every**
     offender in one run, and the runbook route of 3.9 item 3 (rename the file). Paths are never
     evaluated by a shell: `awk` writes each file itself, and parent folders are made with `mkdir -p -- <dir>`, the
     directory passed as one argument from an `awk` or `xargs -0` pipeline.
   - **No suppression from the change itself.** `betterleaks dir .` reads a `.gitleaksignore` or `.betterleaksignore`
     from the folder it scans, as well as the one `--gitleaks-ignore-path` names [S34], so a staged root-level file with either name would suppress the staged change's
     own findings. If the staged patch adds or changes a root-level `.gitleaksignore` or `.betterleaksignore`, the scan
     fails, naming each (with any refused path, above), before the scanner runs; this repository keeps suppression only in
     `tools/secret-scan/.betterleaksignore` (3.8). Step 3 refuses the same two names in `<common>`, the folder the
     history and push modes scan. V0 h and V3.11 prove both.
   - With no added line at all, the staged scan has nothing to scan and exits 0 after step 7's header.
   - The patch file is then deleted. It never leaves the container.

   Why: the Gitleaks code Betterleaks comes from can log an error, report `0 commits scanned` and `no leaks found`,
   and exit 0 when its own git fails (Gitleaks #1981, #2129) [S18]. Running the same git step first, on the same
   read-only objects, catches a missing object, a version mismatch or a stale worktree before the scanner runs. In the
   `history` and `push` modes the scanner runs its own git in its own private directory [S30], so step 6 proves the
   data can be read, and the explicit tips of step 5 make both walk the same commits; V0 m proves the scanner reaches
   them. In the `staged` mode the scanner reads exactly what step 6 extracted.
7. Print one line to stderr naming the mode and what it scans: paths, and in the `history` and `push` modes the
   expected count, as `<n> commits with added lines`; in the `staged` mode, the number of files extracted.
8. Run the scanner with the mode's arguments (3.3): `betterleaks git <common>` in the `history` and `push` modes, or,
   in the `staged` mode, `betterleaks dir .` with `/tmp/secret-scan/staged` as the current directory, so findings
   name the staged paths. Use these flags, each in `--flag=value`
   form, because `--redact` takes an optional value and a separate word would become a positional argument. The
   scanner is found by name on the image's `PATH`, which `scan.sh` doesn't change (V3.16 relies on this). Its stdout
   (the report) goes to `/tmp/secret-scan/report` and its stderr (the log) to `/tmp/secret-scan/scanner.log`; both
   are copied to the matching output after the scanner ends; when the staged scan runs with `--log-level debug`
   (step 6), only the log's non-debug lines are copied to stderr. Never `exec`, so its result can be checked:
   - `--no-banner`, and `--no-color`, since the log's level tokens carry colour codes otherwise (measured);
   - `--redact=100`, as defence in depth: no finding is printed in verbose form anyway;
   - `--ignore-gitleaks-allow`, so inline `betterleaks:allow` and `gitleaks:allow` markers suppress nothing [S8];
   - `--gitleaks-ignore-path=/tmp/secret-scan/policy` and `--config=/tmp/secret-scan/policy/betterleaks.toml`: the
     policy copies step 5 writes from the policy revision (owner decisions 7 and 9). No policy file is read from
     `/work`, the work tree or the index, so a commit can't widen the allowlist or the ignore list for its own scan.
     The config is the bundled rules through `[extend] useDefault = true` plus 3.8's reviewed rule allowlists, and
     an explicit `--config` means no configuration is read from the scanned source. The scanner also reads ignore
     files at its source, so steps 3 and 6 make sure none is there;
   - `--report-format=template`, `--report-template=/work/tools/secret-scan/report.tmpl`, `--report-path=-`
     (stdout);
   - `--exit-code=3`, so findings exit 3. Scanner errors exit 1 (Betterleaks #347) [S18], even when there are findings
     (measured), and a Go runtime panic or fatal error exits 2 [S23], so 3 is used by neither. V0 c measured that a
     finding exits 3, and V0 g checks that no failure case exits 3.


   No other configuration, no `--validation` (off by default, and the container has no network anyway), no
   `--unsafe-auto-load-config`, and no `--verbose`.
9. **Decide**, in this order. Before matching, `scan.sh` strips ANSI escape sequences (`ESC[...m`) from the log, in
   case `--no-color` doesn't cover every line:
   - at least one line in the report, with exit code 3, or with exit code 1 (a scan error with findings, measured):
     print `secret-scan: secrets found (listed above). See docs/runbooks/secret-leak.md.` and exit 1. If the exit
     code was 1, the log has an error-level line or (staged mode) a skip line, also print the scan-failure line
     below, naming any skipped path; the exit code stays 1, since the findings are real either way;
   - exit code 0, an empty report, no log line at level `ERR`, `FTL` or `PNC`, and, in the staged mode when V0 g
     found one, no skip line in the form V0 g recorded (step 6): exit 0;
   - anything else, and every earlier failure: print `secret-scan: the scan failed, so nothing was checked. See
     docs/runbooks/secret-leak.md.` with the reason, and exit 2. That includes exit 3 with an empty report, and exit 2
     from a panic.

   **No count check.** v1.10.1 prints no commits-scanned line, only `scanned ~N bytes` (measured), so the count check
   of earlier rounds is gone. The scan rests on step 6, the exit code and the error-level check. That is allowed only
   if V0 g shows every one of its failure cases ending in a non-zero exit or an error-level line; if any ended with
   exit 0 and no error-level line, the coder stops and reports. The level tokens are matched in the exact form V0 g
   records, after stripping colour codes, so a change in the log format fails closed.

**`report.tmpl`** prints, for each finding, one line:
`secret-scan: <RuleID> in <File> line <StartLine>`, followed by ` commit <Commit>` when the commit is set (it isn't in
the `staged` mode). It uses only `range`, `if` and those four fields: never `Secret`, `Match`, `Line` or
`Fingerprint`. With no findings it prints nothing.

### 3.5 The hooks

Both are POSIX `sh`, start with `#!/bin/sh` and `set -eu`, and use only shell built-ins (`cd`, `pwd -P`, `read -r`,
`case`, `test`, `printf`, `unset`, `exit`), `git` and `make`. No `dirname`, `basename`, `sed`, `mktemp` or other
program. Every message goes to stderr and starts with `secret-scan:`. Any failure stops the git command: a hook never
exits 0 unless the scan ran and passed, or there was nothing to scan.

Common start:

1. `unset CDPATH MAKEFLAGS MFLAGS MAKELEVEL MAKEFILES`. `CDPATH` would make `cd` search other directories for a
   relative operand and print where it went, which would corrupt the paths below or point them at another
   repository. The make variables would let a parent `make` change this one.
2. `root=$(cd "${0%/*}/../../.." && pwd -P)`: the checkout that holds the hook and the `Makefile`. With the relative
   `core.hooksPath`, git runs hooks from the worktree's root and resolves the path from there [S10], so this is the
   current worktree. In QA's throwaway repository, the absolute hooks path makes it this package's checkout.
3. `common=$(cd "$(git rev-parse --git-common-dir)" && pwd -P)`: the scanned repository's common directory, without
   symlinks.

**pre-commit:**

1. `gitdir=$(cd "$(git rev-parse --git-dir)" && pwd -P)`.
2. The worktree name: empty when `gitdir` equals `common`; otherwise `gitdir` must be `$common/worktrees/<name>`, and
   the name is its last component. Anything else stops the commit.
3. The index: `GIT_INDEX_FILE` if set, else `$gitdir/index`. Git sets it for every commit: `.git/index` for a plain
   commit, `index.lock` for `commit -a`, and `next-index-<pid>.lock` for `commit <paths>` [S11]. A relative value is
   taken from the current directory (the worktree's root). Its directory, resolved with `cd` and `pwd -P`, must equal
   `gitdir`, else the commit stops. The file name is passed on.
4. `make -s --no-print-directory -C "$root" secret-scan-staged SECRET_SCAN_COMMON_DIR="$common"
   SECRET_SCAN_WORKTREE="<name>" SECRET_SCAN_INDEX="<file name>" SECRET_SCAN_POLICY_REV=-`: the policy source is
   pinned to local `main`, and a command-line value overrides any exported one (owner decision 10). On failure, print `secret-scan: commit stopped; see
   the messages above and docs/runbooks/secret-leak.md`, and exit 1. That line also covers a failure before
   `scan.sh` starts, such as a value make refuses.

**pre-push:**

1. Read every stdin line as `<local ref> <local object> <remote ref> <remote object>` [S10]. The local object must
   be non-empty and use only `0-9 a-f`, else the push stops. All zeros means a deletion and is skipped; every other
   local object is added to the list.
2. An empty list exits 0 with nothing to scan.
3. `make -s --no-print-directory -C "$root" secret-scan-push SECRET_SCAN_COMMON_DIR="$common"
   SECRET_SCAN_REVS="<list>" SECRET_SCAN_POLICY_REV=-`, pinned as above. On failure, as above, saying the push was
   stopped.

The remote name and URL arguments aren't used: the push mode excludes every remote-tracking tip (3.3).

### 3.6 `make/secret-scan.mk`

Follows fragment rules 1 to 9 and the lexical rules in full: comments only as whole lines starting with `#`, no
`define`, no line ending in `\`, no `shell` function, no `$(MAKE)`, `${MAKE}` or `+`, and recipe lines that only run
`$(CONTAINER_CLI) run`. A header comment says what the fragment does, and that its second mount and its git-derived
arguments are the reviewed exceptions of this plan's section 8.

**Images,** each with its comment line directly above, in the `Makefile`'s form:

- `# ghcr.io/betterleaks/betterleaks:v1.10.1 released <date>` above
  `SECRET_SCAN_IMAGE := ghcr.io/betterleaks/betterleaks@sha256:<index digest>` (section 4 says how the coder finds
  both values);
- `# ghcr.io/sigstore/cosign/cosign:v3.1.6 released 2026-11-25` above `SECRET_SCAN_COSIGN_IMAGE :=` the same digest
  as `COSIGN_IMAGE` in `make/containers.mk`. The fragment keeps its own copy rather than use another package's
  variable, which isn't one of `dev-images`' interfaces (3.14). `pin-check` checks both.
- `SECRET_SCAN_SIGNER := https://github.com/betterleaks/betterleaks/.github/workflows/release.yml@refs/tags/v1.10.1`.

**Variables.** All checks run only when `$(MAKECMDGOALS)` holds `secret-scan`, `secret-scan-staged` or
`secret-scan-push`, so `make help`, `make lint` and every other target work whatever the checkout's layout. Each check
reads `$(value ...)`, the text as given, before anything expands it (as `make/containers.mk` does), and fails with
`$(error)` naming the variable and what's allowed. Character sets are checked by removing each allowed character with
nested `$(subst)`, split over a few `SECRET_SCAN_CS_*` assignments, and requiring nothing left.

| Variable | Default | Allowed |
|---|---|---|
| `SECRET_SCAN_COMMON_DIR` | `$(realpath $(ROOT)/.git)` when `$(ROOT)/.git/HEAD` exists (the main checkout, CI). Otherwise, when `$(ROOT)`'s parent directory is named `<name>.worktrees`, `<that parent's parent>/<name>/.git`, if `worktrees/$(notdir $(ROOT))/HEAD` exists in it (`orchestrate`'s layout). Otherwise make stops and asks for the value `git rev-parse --path-format=absolute --git-common-dir` prints | One word of `A-Z a-z 0-9 . _ - /`; starts with `/`; equal to its own `$(abspath)`, so no `.`, `..` or trailing `/`; last component exactly `.git`; holds `HEAD` and `objects` |
| `SECRET_SCAN_POLICY_REV` | `-`: `scan.sh`'s default policy revision, local `main` (3.4 step 5). CI sets it to the pushed commit (3.7); V0 n and V2.2 set it to the branch commit before the merge | `-`, or exactly 40 or 64 characters of `0-9 a-f`; passed to `scan.sh` as its third argument in every mode (owner decision 9). The hooks always pass `-` on make's command line, which overrides any exported value, so only a direct `make` call can set another (owner decision 10) |
| `SECRET_SCAN_WORKTREE` | `$(notdir $(ROOT))` when the common directory's default came from `orchestrate`'s layout; otherwise empty: the main worktree | Empty, or one word of `A-Z a-z 0-9 . _ -`, not `.` or `..`, with `<common>/worktrees/<it>/HEAD` present |
| `SECRET_SCAN_INDEX` | `index` | `index`, `index.lock`, or `next-index-<digits>.lock` |
| `SECRET_SCAN_REVS` | empty | Words of `0-9 a-f` only; `secret-scan-push` stops when it's empty |

`$(wildcard)` results only feed these `ifeq` tests and never reach a recipe.

**Derived:** when `SECRET_SCAN_COMMON_DIR` equals `$(realpath $(ROOT)/.git)`, `SECRET_SCAN_MOUNT` is empty and
`SECRET_SCAN_IN` is `/work/.git`; otherwise `SECRET_SCAN_MOUNT` is `--volume $(SECRET_SCAN_COMMON_DIR):/scan:ro` and
`SECRET_SCAN_IN` is `/scan`. `SECRET_SCAN_RUN` is 3.2's flag list up to `--entrypoint /bin/sh`.

**Targets,** all in `.PHONY`:

| Target | Help | Recipe |
|---|---|---|
| `secret-scan` | `Scan the full history of every branch for secrets, in a container` | `$(CONTAINER_CLI) run $(SECRET_SCAN_RUN) $(SECRET_SCAN_IMAGE) tools/secret-scan/scan.sh history $(SECRET_SCAN_IN) $(SECRET_SCAN_POLICY_REV)` |
| `secret-scan-staged` | none (pre-commit only) | the same, with `staged $(SECRET_SCAN_IN) $(SECRET_SCAN_POLICY_REV) <worktree, or - when empty> $(SECRET_SCAN_INDEX)` |
| `secret-scan-push` | none (pre-push only) | the same, with `push $(SECRET_SCAN_IN) $(SECRET_SCAN_POLICY_REV) $(SECRET_SCAN_REVS)` |
| `secret-scan-verify` | `Verify the scanner image's signature with cosign (uses the network)` | `$(CONTAINER_CLI) run --rm --user 65532:65532 --cpus 1 --memory 512M $(SECRET_SCAN_COSIGN_IMAGE) verify --certificate-identity $(SECRET_SCAN_SIGNER) --certificate-oidc-issuer https://token.actions.githubusercontent.com $(SECRET_SCAN_IMAGE)` |

`secret-scan-verify` is the only networked line: no mount, no environment, and only the pinned cosign runs. It isn't
used in CI, since a digest can't change after the signature has been checked once.

### 3.7 `.github/workflows/secret-scan.yml`

- `name: secret-scan`. Triggers: `push` and `pull_request`, with no branch or path filters, as `lint.yml`. No
  `pull_request_target`, `workflow_run` or `workflow_dispatch`.
- Top-level `permissions: contents: read`, and nothing else: no `id-token`, no `secrets.` reference, no `${{ }}` in
  any `run:`.
- One job, `secret-scan` (also its `name`), `runs-on: ubuntu-24.04`, `timeout-minutes: 10`, `defaults.run.shell:
  bash`.
- Steps:
  1. The checkout action at the same SHA and comment as `lint.yml`, with `fetch-depth: 0` (every branch and tag, the
     whole history [S13]) and `persist-credentials: false`, so no token is left in the clone for the container to
     read.
  2. `Hooks are executable`: `git ls-files --stage -- tools/secret-scan/hooks` lists exactly the two hooks, both with
     mode `100755`, or the step fails. Git skips a hook that isn't executable, which would turn the local layers off
     without an error (section 9, item 5).
  3. `Commits in this clone`: prints `git rev-list --all --count`, as evidence that the whole history is present.
     `scan.sh`'s steps 6 and 9 are what fail the job when the scan didn't really run.
  4. `make secret-scan CONTAINER_CLI=docker SECRET_SCAN_POLICY_REV="$GITHUB_SHA"`: the policy files come from the
     pushed commit (owner decision 9); on `main` every commit is a reviewed squash merge. `GITHUB_SHA` is the
     runner's own variable, so no `${{ }}` expression appears inside `run:`, and make validates the value (3.6).
     The step has its own `timeout-minutes: 8`, below the job's 10, so a hung image
     pull, Docker step or scan fails this step instead of cancelling the job. On failure, `scan.sh` prints whether
     secrets were found or the scan failed, and the runbook's path (OBS-4).
  5. `Where to go next`, with `if: failure() || cancelled()`: prints one fixed line naming
     `docs/runbooks/secret-leak.md`, saying the check failed through a finding, a failed scan, a step before the scan
     (a hook's mode, the image pull, Docker, or a value make refused), or a timed-out or cancelled run, and that the
     pushed commits count as unscanned until a run passes. No `${{ }}`. It covers the failures before `scan.sh` starts,
     which print no runbook path of their own, and a job that runs past its own limit, which GitHub cancels, so that
     `failure()` alone would be false [S24] (OBS-4).
- Inline comments have two spaces before `#`. The file passes `make lint`.

### 3.8 Suppression entries

- **Rule allowlists (fix round 17, owner decision 6).** The coder's first full scan found 10 false positives that
  per-finding entries can't hold, because the file changes on every package bump or the text sits in this plan:
  8 `generic-password` on `passwd=`/`base-passwd=` lines of `containers/{go,infra}/packages-{amd64,arm64}.txt`
  (package versions, bf4a0be) and 2 `curl-auth-user` whose "secret" is a fixed container uid:gid in a `--user`
  flag a few lines after the word `curl`: `65532:65532`, cosign's nonroot user, in `make/containers.mk` line 197
  (bf4a0be, measured in fix round 22), and `65534:65534`, nobody, in this plan (8527165).
  `tools/secret-scan/betterleaks.toml` holds exactly this (corrected in fix round 22 from V0 n's measured run), and
  step 8 passes it with `--config`:

  ```toml
  [extend]
  useDefault = true

  # false positive, generic-password, <date>, <approving code reviewer>, security engineer in consult: package versions in generated manifests
  [[allowlists]]
  description = "package versions of the password-file packages in generated package manifests"
  targetRules = ["generic-password"]
  condition = "AND"
  paths = ['''(^|/)containers/(go|infra)/packages-(amd64|arm64)\.txt$''']
  regexTarget = "line"
  regexes = ['''^\+?(base-)?pass[w]d=[0-9A-Za-z.+:~_-]+\n?$''']

  # false positive, curl-auth-user, <date>, <approving code reviewer>, security engineer in consult: fixed container uid:gid pairs, not credentials
  [[allowlists]]
  description = "nobody (65534) and nonroot (65532) uid:gid in --user flags"
  targetRules = ["curl-auth-user"]
  regexTarget = "secret"
  regexes = ['''^(65534:65534|65532:65532)$''']
  ```

  Measured by the coder (V0 n, fix round 22): Betterleaks hands a `line` allowlist the line with its trailing
  newline, so the pattern ends `\n?$`; and the pattern is written `pass[w]d`, which matches the same lines, so
  that neither this file nor this plan holds the literal keyword-and-`=` text that the earlier pattern did, which
  was itself a `generic-password` finding. The candidate passed every scratch case of V0 n in both modes.

  Each allowlist names one rule, so every other rule still applies to the same text (a manifest line holding a
  GitHub token is still a `github-pat` finding). The first needs both the manifest path and a whole line of the form
  `name=version`, so it survives package bumps and nothing else in those files is hidden. The second hides only the
  two exact values.
- **The earlier pattern's committed copy.** This plan's copy of the earlier pattern, committed in cd63261 (plan
  line 622 there), is a `generic-password` finding in that branch commit, which is never rewritten. It gets one
  commit-form entry, the coder's only entry in `tools/secret-scan/.betterleaksignore`:

  ```text
  # false positive, generic-password, <date>, <approving code reviewer>: an allowlist regex quoted in the plan
  <full object ID of cd63261>:docs/plans/secret-scanning.md:generic-password:622
  ```

  It matches only that commit. The squash merge brings in the reworded text, so `main` holds no matching line, and
  the entry stops matching anything once the branch is deleted. A code reviewer reviews and approves it, and its
  comment names that code reviewer: the coder writes the commit date for `<date>` and `code review of
  secret-scanning` for `<approving code reviewer>` (owner decisions 14 and 15); a single fingerprint needs no security-engineer consult (owner decision 13). It
  lands with `betterleaks.toml` in 3.8's step 2.

  For both allowlists above: a new allowlist, or a wider one, follows the same review as an entry (kind, rule, date
  and reviewer in a `#` comment, never a value) and is accepted only when no entry form can hold the false positive.
  V0 n confirms the format on the pinned image before the file is committed.
- **Every other suppression** is an entry in `tools/secret-scan/.betterleaksignore`, read through
  `--gitleaks-ignore-path` (3.4). Betterleaks v1.10.1 reads a `.betterleaksignore` or `.gitleaksignore` from that
  directory [S8]; this package uses only `.betterleaksignore`, and a review rejects a `.gitleaksignore` there. V0 h
  confirms which names load and how each form below matches. Ignore files at the scanner's source are kept out by
  3.4 steps 3 and 6 (see "What can't suppress anything").
- **Two forms**, chosen by where the commit is:
  - **commit form,** `<commit>:<file>:<rule>:<line>`, for a finding in a commit already pushed, which is never
    rewritten; and for a false positive in a package-branch commit whose text the squash merge doesn't carry to
    `main` (the text was reworded later on the branch), where a commit-less entry would hide that line in every
    commit (cd63261's entry, above);
  - **commit-less form,** `<file>:<rule>:<line>`, for a false positive made on a package branch. The orchestrator's
    `git merge --squash` gives `main` a new commit, so a commit-form entry would match neither the merge's staged scan
    nor later history scans. The commit-less form matches the staged finding and the same file, rule and line in every
    commit, so it survives the squash merge (V0 h, V3.14). It is broader: a later real credential at exactly that
    file, line and rule would be hidden. Reviews prefer changing the text, and accept this form only when that isn't
    possible.
- **Where policy applies, and the merge order** (owner decision 9). Every scan reads `betterleaks.toml` and
  `.betterleaksignore` from local `main` (CI: from the pushed commit), never from the branch, the work tree or the
  index (3.4 step 5). An entry or allowlist on a package branch therefore applies to no scan until it is on local
  `main`, and a squash merge that carries both a finding and its new entry is stopped. The hooks pass
  `SECRET_SCAN_POLICY_REV=-` on make's command line, so an exported value never reaches a hooked commit or push;
  only a direct `make` call accepts another value, for tests and checks (owner decision 10).
- **Landing a policy change** (owner decisions 10 and 11), the same steps whenever it happens:
  1. **Validate first, in a container:** in the package's worktree, `make secret-scan
     SECRET_SCAN_POLICY_REV=<the branch commit holding the change>` must not end in `the scan failed` and must
     print no error-level line (V2.2's form). A file that doesn't load never lands.
  2. **Land only the branch's change, merged with `main`,** never `git checkout <branch> --`, so entries other
     packages landed meanwhile are kept and none removed on `main` comes back: in the main checkout, on `main`,
     `git diff main...<branch> -- tools/secret-scan/betterleaks.toml tools/secret-scan/.betterleaksignore | git
     apply --3way --index`, then a commit of only those paths. Its staged change holds no finding, so the hook
     passes. On a conflict the orchestrator stops, resolves it, and the code reviewer (with the security
     engineer in consult for a rule-allowlist change) reviews the result before the commit.
  3. **Check the landed policy:** in the worktree, `make secret-scan` with the default source must not end in
     `the scan failed`. If it does, the runbook's broken-policy route applies (3.9 item 3).
- **When it lands.**
  - **Mid-package** (owner decision 10): when a coder meets a false positive that can't be reworded, the commit is
    stopped. The coder commits the entry alone on the branch (that commit passes), unstages the stopped change and
    keeps the file (`git reset -q`, so the index matches `HEAD`; a merge refuses to start otherwise), stops and
    reports. A code reviewer reviews the entry alone, with the security engineer in consult if it widens a rule
    allowlist (owner decision 13); that review is the approval for the early landing. The orchestrator then
    lands it (steps 1 to 3) and merges `main` into the package branch; every worktree reads `refs/heads/main`
    through the shared common directory, so the coder's commit then passes. No push is needed.
  - **At merge:** step 1 to 3 for any policy change still on the branch (this package's own `betterleaks.toml`
    included, V2.2); then QA's default-source D1 re-run in the worktree (V2.2), which the squash merge waits for
    (the package isn't done until it passes; a failure is a finding for the coder, with the policy commit kept);
    then the squash merge of the rest, whose staged scan reads the new policy; then a push when the owner asks.
    The squash merge keeps `main`'s policy files (owner decision 13): after `git merge --squash <branch>`, the
    orchestrator restores them one path at a time, for each of `tools/secret-scan/betterleaks.toml` and
    `tools/secret-scan/.betterleaksignore`: if `git ls-tree HEAD -- <path>` prints it, `git checkout HEAD --
    <path>`; if not, `git rm -q -f --ignore-unmatch -- <path>`, which removes a copy the squash brought in and
    does nothing otherwise. A single `checkout` naming both paths would fail whenever `main` has no
    `.betterleaksignore`, this package's own merge included. This also resolves any conflict on those paths. The branch's reviewed change is
    already in `main` from step 2, so nothing reviewed is lost and no entry another package landed is dropped.

  Each scan's header names the policy revision it used. V3.14.1 to V3.14.3 and V3.14.5 test this. The orchestrator
  updates skill `orchestrate`'s merge steps to match (section 2).
- **Two kinds**, each entry preceded by `#` comment lines that name the kind, the rule, the date and the reviewer, and
  never the value:
  - **false positive:** the reason it isn't a credential. Either form;
  - **revoked** (owner decisions 3 and 4): a real secret **already pushed**, left in history after it was revoked.
    Always the commit form. The comment names the issuer (AWS, Azure, Google Cloud, GitHub, or which key) and the date
    it was revoked there. This is how `make secret-scan` and CI go green again without a history rewrite. It is never
    used for unpushed commits: GitHub push protection would still block them [S22], so they are rewritten instead
    (3.9 item 5).
- **The preferred fix** for text that isn't committed yet is to change it so it doesn't look like a credential, for
  example an obvious placeholder.
- **What can't suppress anything:** inline allow markers (`--ignore-gitleaks-allow`); a `.gitleaks.toml` or
  `.betterleaks.toml` in the scanned repository (no auto-load, and step 8 names the policy copy
  `/tmp/secret-scan/policy/betterleaks.toml` explicitly); a policy file changed on a branch, in the work tree or in
  the index (read only from local `main`, 3.4 step 5); a `.gitleaksignore` or `.betterleaksignore` in the
  scanned repository. The scanner reads those two names at its source as well as at `--gitleaks-ignore-path` [S34],
  so none may sit at a source: step 3 refuses either name inside `<common>`, and at the work-tree root beside it in
  the main-checkout form and in CI (whether the scanner would read it there is recorded by V0 h), step 6 refuses a staged root-level one before the scanner runs
  (the lookup is at the source root only [S34]; V0 h confirms it with a nested file too), and a binary-looking extracted file can't slip through
  unread (step 6, [S35]). V0 h, V3.11 and V3.13.7 prove it. Also a `.gitattributes` marking a path `-diff` or `binary` (the shim's empty `.gitattributes`
  files and the empty `attr.tree`, 3.3), rules in `info/attributes` and any `info/grafts` file (3.4 step 3 refuses
  both), the repository's
  settings of 3.3 such as `core.bigFileThreshold`, `attr.tree`, `core.attributesFile` or `log.showRoot`, set directly
  or through an include, and replace refs (all overridden from the command scope, 3.4 steps 1 and 5), and environment
  variables (the container gets none).
- **Who approves an entry** (owner decision 13): a code reviewer reviews every entry, alone, before it lands. An
  entry that widens a rule allowlist in `betterleaks.toml` (anything beyond a single fingerprint in
  `.betterleaksignore`) also needs the security engineer in consult.
- **For the coder:** if `make secret-scan` reports anything in this repository's history, stop and report each
  finding by file, line, rule and commit, never the value. The code reviewer decides whether it is real (then the
  runbook applies) or a false positive (then an entry as above, reviewed), with the security engineer in consult
  for a rule allowlist or whenever the finding might be a real credential.

### 3.9 `docs/runbooks/secret-leak.md`

An operational runbook (design 3.1): use and recovery, no setup steps. It describes the general pattern and leaves exact
behaviour to the code. Sections, in this order:

1. **When it applies:** a hook stopped a commit or push; the CI scan failed; GitHub secret scanning raised an alert;
   GitHub push protection rejected a push; or a secret appeared anywhere else, agents' tool output included, which
   `AGENTS.md` treats as public.
2. **First rule:** never paste, print or log the value, in chats, commits, issues, reports or tool output. Refer to a
   finding by rule, file, line and commit. An agent stops and reports to the orchestrator, and doesn't open the value.
3. **Reading the result:** all of these block on purpose.
   - `secret-scan: secrets found`: a finding, with its `secret-scan:` lines. If `the scan failed` appears too, treat
     it as a finding first: the findings are real and items 4 to 6 apply. Then fix the failure's cause and run the
     scan again, until a run passes with neither line, since part of the change may not have been read.
   - **A broken policy on local `main`** (owner decision 11): `the scan failed` in every scan of every worktree,
     with step 7's header naming local `main`'s policy commit and the message naming a policy file or a
     configuration error. Every commit and push stops, a fix or a revert included, since each is scanned with the
     same policy. An agent stops and reports. The owner, on host git, takes the policy commit back (it can't have
     been pushed with hooks on, since the pre-push scan fails too): `git reset --keep <the commit before it>` on
     `main`, a history change of an unpushed commit that needs the owner's OK. A corrected policy then lands
     through 3.8.
   - `secret-scan: the scan failed`: nothing was checked, for example a shallow clone, a missing object, a git step
     that failed, a scanner error, a staged path the scan can't name: a space, a non-ASCII byte, `$`, a backtick,
     `;`, a quote or any character outside `A-Z a-z 0-9 . _ - /` (rename the file, then commit again), an extracted
     file the scanner skipped as binary (it can't be committed as it is: change the start of the file so it no
     longer begins with a binary signature, or keep the file out of git; an agent reports to the orchestrator and
     the owner picks one), a staged root-level
     `.gitleaksignore` or `.betterleaksignore` (take it out of the change: suppression lives only in
     `tools/secret-scan/.betterleaksignore`, 3.8), a `.gitleaksignore` or `.betterleaksignore` inside `.git`, or at
     the main checkout's work-tree root, attribute
     rules in `.git/info/attributes`, or
     a `.git/info/grafts` file, whatever it holds. Those files are local git state, which `AGENTS.md` forbids
     changing. So an agent stops and reports to the orchestrator, naming the file but not its lines. Then the owner,
     on the host:
     - for `info/attributes`, removes the rules, or OKs their removal; a file left with only comments passes;
     - for a `.gitleaksignore` or `.betterleaksignore` inside `.git`, or at the main checkout's work-tree root,
       deletes the file (for a committed one, with a commit that removes it), or OKs its deletion. While it exists,
       one inside `.git` stops every commit and push from every worktree; one at the work-tree root stops only scans
       in the main-checkout form: commits, merges and pushes from the main checkout, and CI (linked worktrees never
       see it). Any entry really needed goes in `tools/secret-scan/.betterleaksignore`, through
       3.8;
     - for `info/grafts`, deletes the file itself, or OKs its deletion; removing its lines isn't enough, since step 3
       refuses the file while it exists. To keep the grafted view, `git replace --convert-graft-file` turns the grafts
       into replace refs and deletes the file; the scan ignores replace refs (3.4 step 1, entry 11) and reads the
       original history [S31].

     Then the scan runs again. Until then, every commit and push from every worktree stops, the orchestrator's merges
     included, except for a work-tree-root ignore file, whose scope is given above.
   - A message before the scan, on the Mac: the scanner image not pulled while offline, `container system start`
     needed, or a value make refuses.
   - A failed, timed-out or cancelled CI check without either `secret-scan:` line: a step before the scan failed (a
     hook's file mode, the image pull from GHCR, Docker itself, or a value make refused), or the run hung or was
     cancelled. Fix the cause or, for a registry outage or a hang, re-run later. Until a run passes, the pushed commits
     count as unscanned.

   Never bypass: no `--no-verify`, no other `core.hooksPath`, and never GitHub push protection's bypass.
4. **Not committed (pre-commit):** remove the value from the change and keep it where it belongs (the secret manager,
   or a sign-in inside the deploy container). It never left the Mac, unless it appeared in tool output; then item 6
   applies as well.
5. **Committed, not pushed (pre-push, a push that GitHub push protection rejected, or a package branch not yet merged
   and pushed):** the value is only in local history (owner decision 4).
   - Revoke or rotate it at the issuer if it is a real credential. This step is required.
   - Remove it from every unpushed commit that holds it, with git on the host: `git commit --amend` for the last
     commit, an interactive rebase for earlier ones. Pass the `AGENTS.md` identity, signing and hooks flags, so every
     rewritten commit is signed again. An amend runs the pre-commit hook, but an interactive rebase doesn't run it for
     most of its steps, so the rewritten commits are checked by `make secret-scan` and by the pre-push hook, not at
     commit time.
   - Rewriting history needs the owner's explicit OK first (`AGENTS.md`): ask through the orchestrator before the
     rewrite. If the owner refuses, the branch stays local and isn't pushed, because GitHub push protection would block
     it [S22] and its bypass is forbidden.
   - A revoked entry (3.8) isn't an option here: it applies only to secrets already pushed.
   - Check with `make secret-scan` afterwards.
6. **Publicly exposed:** pushed (the CI scan or a GitHub alert), or seen in tool output, a chat, an issue or a log.
   Assume it is compromised at once.
   - From the moment of detection, keep a UTC timeline without the value: when and where it was exposed, detected,
     revoked, and what the audit logs showed. It records the exposure window.
   - Revoke or rotate it at the issuer (AWS, Azure, Google Cloud, GitHub, or an SSH or signing key). This is the
     required step.
   - Check the provider's audit logs and the cost guardrails for use.
   - **Only when the value is in pushed git history:** leave the history in place and add a reviewed revoked entry
     (3.8), so `make secret-scan` and CI go green again (owner decision 3); GitHub's guide says a revoked secret
     generally needs no rewrite [S15]. A rewrite and force-push is optional and destructive: it needs the owner's
     explicit OK, uses git on the host with the `AGENTS.md` identity, signing and hooks flags, and pushes with a host
     `git push`. It doesn't un-leak: clones, forks and caches keep the value. Close the GitHub alert as revoked.
   - If the value is also in unpushed commits, item 5 applies to them too.
   - Write a blameless postmortem (OBS-5), with the timeline and without the value, in `evidence/incidents/<id>/`
     (owner decision 2).
7. **A false positive:** 3.8's process. An entry on a branch doesn't apply to any commit, push,
   `make secret-scan` or CI run until it is committed on local `main` (CI: until it is in the pushed commit). If
   it stops a commit mid-package, the coder commits the entry alone on the branch, unstages the stopped change
   (`git reset -q`, keeping the file), stops and reports; a code reviewer reviews it, with the security engineer
   in consult for a rule-allowlist change; the orchestrator lands it (3.8 "Landing a policy change") and merges `main` into the
   branch, and the commit then passes. Each scan's header line names the policy revision it used, so a responder can see which policy applied.

### 3.10 Interfaces others rely on

- **Hooks:** `git -c core.hooksPath=tools/secret-scan/hooks commit|push`, from any worktree of this repository, the
  main checkout included. A non-zero exit stops the command. Each finding prints
  `secret-scan: <rule> in <file> line <n>[ commit <sha>]`, and a failed result ends with `secrets found` or
  `the scan failed`.
- **`make secret-scan`:** the full history of every ref, in a container. `SECRET_SCAN_COMMON_DIR=<path to a .git
  directory>` scans another repository read-only.
- **Suppression:** entries in `tools/secret-scan/.betterleaksignore`, in the two forms and two kinds of 3.8, and
  the rule allowlists in `tools/secret-scan/betterleaks.toml`, each reviewed by a code reviewer, with the security
  engineer in consult for an allowlist change (owner decision 13), and read from local `main` only. Fixtures under any `testdata/` are scanned too, so they hold no credential-like values unless an
  entry covers them.
- **For `pin-check`:** two image comment lines in `make/secret-scan.mk`, and one action pin in `secret-scan.yml`.
- **CI status check name:** `secret-scan`.

## 4. Choices and values

### Scanner: Betterleaks v1.10.1

Decided, because it has a clear best answer for this use:

| | Betterleaks v1.10.1 | Gitleaks 8.30.1 |
|---|---|---|
| Released | 2026-11-12 [S1] | 2026-03-21 [S4] |
| Maintenance | Active, by the Gitleaks authors, the original author included; v1 maintained on `v1.x` while v2 is in release candidates [S3] | Feature complete: "future releases will be security patches only" [S4] |
| Repository's own git configuration | Ignored by default since v1.10.0 [S2] | Used |
| Configuration in the scanned repository | Loaded only with `--unsafe-auto-load-config` [S2][S8] | Loaded from the source directory unless `--config` is given |
| Provider requests | Only with `--validation`, off by default [S16] | None |
| Image signing | Keyless cosign signing of checksums and images in its release workflow [S7] | Not checked |
| Merge commits | `git log -p` mode reported missing merge-only values (#386); v1.10.0 lists "detect merge commits" with no documented option [S2][S6]. Here, `--diff-merges=first-parent`, checked by V0 c, V0 i and V3.7 | Same gap (#1028) [S6] |
| CLI for this plan | `git` with `--log-opts`, `dir`, `--no-color`, template reports, `--ignore-gitleaks-allow`, `--gitleaks-ignore-path`, `--exit-code`, `--redact` [S8][S14] | The same |

- **Not v2:** it is a release candidate (rc.18 on 2026-12-07), and REPO-4 pins releases.
- **Not TruffleHog:** it has the same merge gap and no option for it [S6], and it calls providers to verify findings
  unless told not to.
- **Known issue:** #540 reports three fixed High advisories in v1.10.1's indirect dependencies
  (`klauspost/compress`, `golang.org/x/crypto`, `golang.org/x/text`), none critical, with a fix proposed for `v1.x`
  [S5]. Accepted for now (section 8). The next v1 release that is at least 7 days old replaces this pin through the
  fast path.

### Images and versions

| Pin | Value | Date checked at the source |
|---|---|---|
| Scanner image | `ghcr.io/betterleaks/betterleaks:v1.10.1`, by index digest | Release 2026-11-12 [S1] |
| cosign image | `ghcr.io/sigstore/cosign/cosign:v3.1.6`, the digest already in `make/containers.mk` | 2026-11-25, as `dev-images` records |
| Checkout action | `actions/checkout@3d3c42e5aac5ba805825da76410c181273ba90b1  # v7.0.1`, as `lint.yml` | Pinned and checked by `repo-skeleton` |

**The scanner digest and date,** found by the coder before writing the fragment (V0):

- The index digest of `ghcr.io/betterleaks/betterleaks:v1.10.1`, read anonymously (for example `container image pull`
  then `container image inspect`), with `linux/amd64` and `linux/arm64` entries.
- The date on the comment line is the later of 2026-11-12 and the newest `created` of the two platforms' configs
  (skill `dev-containers`). It must be on or before 2026-12-03.
- V0 a's cosign verification passes with the `SECRET_SCAN_SIGNER` identity, and V4 repeats it through
  `make secret-scan-verify` once the fragment exists. If cosign reports another identity, or no signature, the coder
  stops and reports what cosign shows. The identity is never loosened to a pattern.

### Settings and names

- Scan containers: user `65534:65534`, `--cpus 2`, `--memory 1G`, `--network none`, no name. cosign: user
  `65532:65532`, `--cpus 1`, `--memory 512M`, as `images-verify`.
- Container paths: `/work` (this checkout), `/scan` (a common directory outside it), `/tmp/secret-scan/{wt,gd}` (the
  shim), `/tmp/secret-scan/scanner.log` (the scanner's log).
- `scan.sh` exit codes: 0 clean, 1 secrets found, 2 the scan failed. The scanner's own `--exit-code` is 3.
- CI: the job's `timeout-minutes: 10`, the scan step's `timeout-minutes: 8`.
- Make names: the `SECRET_SCAN_` prefix for every variable, and `secret-scan` for every target, so nothing collides
  with another fragment.

### Before writing the files, the coder confirms at the source (V0)

V0 runs before `make/secret-scan.mk` exists, so it runs the pinned images directly, outside make: the scanner with
`container run --rm --network none`, read-only mounts of scratch repositories under `$TMPDIR` and `--entrypoint
/bin/sh`. Only a's cosign run uses the network. If any check fails, the coder stops and reports; nothing is worked
around.

- a. v1.10.1 is still the newest v1 release at least 7 days old, and its date is 2026-11-12 [S1]. The digest and date
  as above. Then the cosign image runs directly, as `secret-scan-verify` will: `container run --rm --user 65532:65532
  --cpus 1 --memory 512M <cosign digest> verify --certificate-identity <SECRET_SCAN_SIGNER's value>
  --certificate-oidc-issuer https://token.actions.githubusercontent.com <scanner digest>`, and it passes.
- b. In the pinned image: `/bin/sh` exists; `git --version` is **2.38 or later** (`safe.directory` from
  `GIT_CONFIG_COUNT` [S20], and `--diff-merges`); `betterleaks version` prints 1.10.1.
- c. `betterleaks --help`, `betterleaks git --help` and `betterleaks dir --help` list every flag 3.4 uses,
  `--log-opts`, `--no-color` and `--log-level` included, and show
  `--validation` defaulting to false and `--unsafe-auto-load-config` existing; `template` is a report format, and
  `--report-path=-` writes to stdout [S8]. `--exit-code=3` is accepted and a run with a finding exits 3. If
  `git --help` lists any option for merge commits, the coder stops and reports before coding, so the security engineer
  chooses between it and `--diff-merges=first-parent`.
- d. The default rules include `github-pat`, the rule QA's fake credential is built for (V3).
- e. With the Apple `container` CLI, a directory under `$TMPDIR` mounts at `/scan` with `:ro`, and a write to it fails
  even as root. The coder records the owner uid the container sees on `/scan` (whether the Mac also exercises the
  cross-uid case of 3.4 step 1).
- f. **What the scanner is pointed at** (re-run after fix round 12; the first run measured that v1.10.1 refuses the
  shim). In a scratch repository with a linked worktree, on read-only mounts:
  - `betterleaks git <common>` with the history mode's `--log-opts` and explicit tips finds a planted fake (already
    measured for the history mode), and with the push mode's `--log-opts` finds a fake in an unpushed commit;
  - from the main worktree's staged index and from the linked worktree's, `scan.sh`'s own git on the shim produces
    the staged patch, the extraction of 3.4 step 6 writes the added lines at their line numbers, and
    `betterleaks dir .` in `/tmp/secret-scan/staged` finds a staged fake, naming the staged path (relative, as
    `sub/x.txt`) and its line number in the staged file;
  - **no newline at end of file:** a committed file whose last line `a` has no newline, then a staged change that
    replaces that line and appends a fake (both written with `printf`, no trailing newline). The patch shows the
    `\ No newline at end of file` marker inside the hunk; the extraction skips it, writes the fake at its real line,
    and `dir` finds it there.

  If any of these doesn't, the coder stops and reports.
- g. **Failure behaviour.** Scratch repositories: one with ordinary commits, one **clean merge** made
  with `git merge --no-ff` whose first-parent diff adds lines (a clean file from the side branch), and one commit of
  each of these kinds: rename-only, mode-only, deletion-only, binary-only, empty, removed-lines-only, and, if the
  bundled configuration skips any paths, one that adds lines only to such a path (for example `go.sum`). The merge
  matters because every pull-request run scans one: `actions/checkout` checks out the merge commit GitHub makes for
  the pull request [S28]. With `--exit-code=3`
  and the history mode's `--log-opts`, the coder records Betterleaks' exit code and log for:
  - a clean run and a run with a finding;
  - nothing to scan: the push mode's `--log-opts` over an empty range (a rev already reachable from a remote-tracking
    ref), and over a range holding only a rename-only commit;
  - `git` failure cases: one invalid `--log-opts` word; a rev that doesn't exist; and a missing blob, with the
    scanner run straight on the broken repository, without step 6;
  - `dir` cases: a clean extracted folder (must exit 0, empty report); one with a fake (must exit 3 and report it);
  - **binary-skip cases [S35]**, recorded, with `--log-level debug`: extracted files whose first line is `MZ`,
    `%PDF-1.4` or `{\rtf1` followed by a fake, and one single-line file of 125,000 `a` characters, then `MZ token=`
    and a fake (Gitleaks #2328's layout). For each, the coder records whether `dir` reports it or skips it, and the
    exact debug line a skip prints. The same files, committed in a scratch repository, must be found by
    `betterleaks git` with the history mode's `--log-opts`; if any isn't, the coder stops and reports. 3.4 step 6
    turns each skip line into a failure, and section 9 item 2 records a skip that prints no line;
  - recorded only, not a failure case (the real scan can't meet it, since `scan.sh` writes every extracted file
    itself as the scanning user): an unreadable file (mode 000, the scanner running as uid 65534).

  **Pass conditions:** the clean runs and the nothing-to-scan runs exit 0 with an empty report and no error-level
  line; each run with a finding exits 3 and reports it; every failure case ends with a non-zero exit other than 3, or
  with an error-level line. The coder records the exact form of the level tokens (`ERR`, `FTL`, `PNC`, `WRN`, `INF`)
  with `--no-color` and after stripping colour codes, which step 9 matches (the first run measured `ESC[31mERR`
  without `--no-color`, no commits-scanned line, and exit 1 for a scan error even with findings). If any condition
  fails, or the log has no level tokens, the coder stops and reports. Inherited `GIT_*` variables are dropped
  (measured), so no case depends on them.
- h. **Suppression.** With a scratch directory holding a `.betterleaksignore`, mounted read-only and named by
  `--gitleaks-ignore-path`: whether `.betterleaksignore`, `.gitleaksignore` or both load; that one commit-form entry
  suppresses exactly its history finding and not the same file, rule and line in another commit; that one commit-less
  entry suppresses the staged finding and the matching history finding in every commit, and no other line; and what a
  malformed line does. Also: a `.betterleaksignore` and a `.gitleaksignore` at the root of the folder `betterleaks
  dir .` scans, holding the staged finding's fingerprint, are recorded as suppressing it or not; the same for the two
  files one folder down (`sub/`), and for the two files placed in the `<common>` that `betterleaks git <common>`
  scans [S34]. If a file below the root suppresses anything, the coder stops and reports (step 6 refuses only
  root-level ones). Main-checkout form: a repository with both files committed and present at its work-tree root,
  holding a history finding's entry, scanned with `betterleaks git <repo>/.git`; the coder records whether either
  suppresses it (3.4 step 3 refuses them in that form either way); whatever v1.10.1 does, `scan.sh`'s step 6
  and step 3 refusals (V3.11, V3.13.7) make it irrelevant. If the forms don't behave as 3.8 says, the coder stops and reports.
- i. **Merge-only values.** In a scratch repository, a value added only in a merge resolution (V3.7's steps) is found
  by `betterleaks git` with the history mode's `--log-opts`, and attributed to the merge commit. If it isn't, the coder
  stops and reports; it doesn't switch to another option on its own.
- j. **The image's user and `GIT_CONFIG_*` passthrough** (S9's claims, which come from Chainguard's page about its own
  image). `container image inspect` shows the scanner image's configured user; the coder records it (3.2 assumes
  root, hence `--user 65534:65534`). Then, in one container run as `--user 0:0` with no mounts and no network: `git
  init` a repository in `/tmp`, commit a planted fake with git in the container, `chown -R 1:1` it, so git sees it owned
  by another user, and run `betterleaks git` on it twice: without the `GIT_CONFIG_*` variables, and with
  `GIT_CONFIG_COUNT=1`, `GIT_CONFIG_KEY_0=safe.directory` and `GIT_CONFIG_VALUE_0=*`. The coder records both results
  and whether the variables reach the scanner's git. Because the scanner runs git in its own private directory [S30],
  the run without the variables may also find the fake; that is fine. The coder stops and reports only if the run with
  the variables doesn't find the fake, since CI's clone belongs to another uid and must still be scanned.
- k. **`.gitattributes` in the staged mode.** A scratch repository has a committed `.gitattributes` holding
  `notes.txt -diff` and a committed `sub/.gitattributes` holding `* binary`. A fake is staged in `notes.txt` and
  another in `sub/x.txt`. The scanner reads only what step 6 extracts (3.3), so the attribute layers matter for
  `scan.sh`'s own git: with neither layer (the empty `.gitattributes` files and the `attr.tree` entry), step 6's
  `git diff --staged` on the shim must show both files as binary (the gap); with either layer alone, and with both,
  it must show both as text, the extraction must write both added lines, and `betterleaks dir .` must find both
  fakes. If any of that doesn't hold, the coder stops and reports.
- l. **Repository settings** (3.3). A scratch repository holds a planted fake in history and another staged. Its
  common directory is mounted at `/scan`, so every path written into its configuration is the container path. Its own
  configuration sets, one at a time:
  - `core.bigFileThreshold` to `1`;
  - `attr.tree` to `HEAD`, whose tree has a `.gitattributes` holding `* -diff`;
  - an `include.path` to `extra.config` next to the config, which sets `core.attributesFile` to
    `/scan/qa-attributes`, a file in the common directory holding `* -diff`;
  - `color.ui` and `color.diff` to `always`;
  - the header-prefix settings, one at a time: `diff.noprefix` to `true`, `diff.mnemonicPrefix` to `true`, and
    `diff.dstPrefix` to `x/`;
  - `log.showRoot` to `false`, with a fake in the repository's root commit;
  - a replace ref: commit C adds a fake and its child D removes it again, so no later commit holds the fake; then
    `git replace C <clean commit with C's parent and C's parent's tree>`. With the replacement in force, no commit's
    diff shows the fake; without it, the fake shows at C;
  - grafts: the same C and D in a fresh branch, with `<common>/info/grafts` holding D's ID followed by C's parent's
    ID, so the walk skips C, and `advice.graftFileDeprecated` set to `false` to silence git's hint.

  For each, the coder runs step 6's git command and `betterleaks git`, in the history and staged modes (the history
  mode alone for the last three), once without step 1's and step 5's entries and once with all of them. Without the
  entries, step 6's git must show each case hiding its fake (a binary or missing diff, C skipped, a lower expected
  count), which proves the case is real, for example that the include's path is seen; if a case doesn't, the coder
  stops and reports, because the test would prove nothing. The scanner's result without the entries is recorded
  only, since its private directory may ignore the repository's configuration [S30]. With the entries, every run of
  step 6 and of the scanner must find every fake, and step 6's patch must show every fake's added line. The grafts
  case is the exception, since no entry disables grafts: with the entries, step 6's git must
  still skip C, which shows why `scan.sh`'s step 3 refuses the file rather than overriding it. The refusal itself is
  tested in V3.11, once `scan.sh` exists. If any run doesn't behave so, the coder stops and reports.

  **Header-prefix settings (corrected in fix rounds 22 and 23).** These are an exception to the rule above: they
  don't hide the fake from step 6's git, so their without-entries result is recorded only and never stops the coder.
  `diff.noprefix=true`, `diff.mnemonicPrefix=true` and `diff.dstPrefix` change the `+++ b/` headers step 6 reads. Step 1's entries already override all three
  (`diff.noprefix=false`, `diff.mnemonicPrefix=false`, `diff.dstPrefix=b/`). Measured by the coder: without the
  entries, `diff.noprefix` removes the `b/` headers and the staged scan refuses the change; with the entries, none
  of the three settings makes the staged scan fail, and both modes find the fake. So V0 l expects, with the
  entries, for each setting: both modes find the fake, exit 3, no `the scan failed`. The round-17 text that called
  this a fail-closed case with no override was wrong.
- m. **Tips the scanner reaches.** A scratch repository has, besides `main`, one commit that adds a line and is
  reachable only from each of: a tag, `refs/stash` (made with `git stash`), a remote-tracking ref (fetched from a
  local bare repository and then deleted there), and a linked worktree's detached `HEAD`. In the history mode, with
  step 5's tips:
  - with those lines clean, the scanner exits 0 with an empty report and no error-level line;
  - with a fake in each of those commits, the scanner must report every fake. If it misses one, the coder stops and
    reports, since the history scan would then miss commits that exist; the security engineer then chooses another
    way to reach them, or records the gap in section 9.

  The coder also records what `--all` in place of the tips would find, to show whether the scanner's private
  directory holds those refs [S30].
- n. **Rule allowlists (fix round 17).** Unlike a to m, V0 n runs after the files exist: it is the coder's re-run
  after stopping under 3.8, so it may use `make secret-scan`. Before the merge, local `main` holds no policy file,
  so every `make secret-scan` of this repository here passes `SECRET_SCAN_POLICY_REV=<the branch commit that holds
  3.8's file>` (owner decision 9, option B), labelled pre-merge evidence. The scratch-repository cases instead
  commit 3.8's file on the scratch repository's own `main` and use the default `-` (owner decision 10). With `betterleaks.toml` exactly as 3.8 gives it, except the two comment placeholders (owner decision 14: the coder writes the commit date for `<date>` and `code review of <package id>` for `<approving code reviewer>`), on
  the pinned image, in both `betterleaks git` (history mode) and `betterleaks dir .` (staged extraction):
  - the file loads with no `WRN` or error line, and V0 c's planted `github-pat` fake is still found, so
    `useDefault` keeps the bundled rules;
  - `make secret-scan` on this branch, with the branch commit holding both policy files, no longer reports the 10
    findings of 3.8 or cd63261's line (its entry) and reports nothing else, so this
    plan, the runbook and `betterleaks.toml` hold no other value a rule matches outside the allowlisted cases;
  - in a scratch repository, with every test value made at run time and none written in this plan: still reported:
    a GitHub-token fake on the manifest's `passwd` line, in `containers/go/packages-amd64.txt`; a random
    password-like value with a character outside the version set on that line, in that file; the manifest's real
    `passwd` line, copied from the file at run time, in any other path; and a `curl` user and password pair of
    random characters. Not reported: that `passwd` line with its version bumped, in each manifest path, and the
    nobody uid:gid pair after `curl`, in any file.

  If v1.10.1 doesn't support `[[allowlists]]` with `targetRules`, `condition` or `regexTarget`, or any case above
  differs, the coder stops and reports; it doesn't widen a pattern on its own.

## 5. Skills the coder must load

`implement-plan` (the procedure), `security`, `dev-containers` and `developer-platform`.

## 6. Verification

QA runs everything on the Mac in this package's worktree, except V6, after the owner pushes. On the host it uses only
git, make, the `container` CLI, shell built-ins, `grep -F` to check outputs, and `rm` on files under the throwaway
directory and on that directory itself, which D2 requires. It holds no GitHub token. `$WT` is this worktree's absolute path, `$IMG` the
`SECRET_SCAN_IMAGE` value, and `$D` the throwaway directory, `"$(cd "$TMPDIR" && pwd -P)/polycloud-secret-scan-qa"`,
outside every repository. QA first shows it doesn't exist; `git init` creates it in V3.1.

**The fake credentials** are made at run time and never written into this repository, a report or the terminal. Each
one is `ghp_` followed by 36 random letters and digits, made inside the scanner image:

```sh
fake="ghp_$(container run --rm --network none --entrypoint /bin/sh "$IMG" -c 'tr -dc A-Za-z0-9 </dev/urandom | head -c 36')"
```

QA makes `fake`, `fake2` and so on the same way. Every hook and scan output is saved under `$D` and checked with
`grep -F -c -- "$fake"` (must be 0). QA never echoes the variables. Commits in `$D` use `-c user.name=QA -c
user.email=qa@example.invalid -c commit.gpgsign=false`, written below as `$ID`. `$HP` is
`-c core.hooksPath=$WT/tools/secret-scan/hooks`, and `$RH` is the relative `-c core.hooksPath=tools/secret-scan/hooks`.

**V1. Static checks**

1. `make lint` passes, the new workflow included.
2. `make help` lists `secret-scan` and `secret-scan-verify`, and not the two internal targets.
3. In `make/secret-scan.mk`: no `$(shell` or `${shell`, no `$(MAKE)` or `${MAKE}`, no `define`, no line ending in
   `\`, no `#` except in column 1 of a comment line, and every recipe line starts with `$(CONTAINER_CLI) run`. Each
   image reference has its comment line directly above.
4. `git ls-files --stage tools/secret-scan` shows both hooks at `100755`.
5. Reading the hooks: no command other than shell built-ins, `git` and `make` (D4), and `CDPATH` is unset first.
6. shellcheck in the actionlint image the `Makefile` pins, offline and read-only:
   `container run --rm --network none --user 65534:65534 --volume "$WT":/work:ro --workdir /work --entrypoint /bin/sh
   <ACTIONLINT_IMAGE> -c 'shellcheck -s sh tools/secret-scan/hooks/pre-commit tools/secret-scan/hooks/pre-push
   tools/secret-scan/scan.sh'` reports nothing.
7. `secret-scan.yml`'s make step passes `SECRET_SCAN_POLICY_REV="$GITHUB_SHA"`, with no `${{ }}` inside `run:`
   (owner decision 9).
   `secret-scan.yml` has exactly one `uses:`, at a 40-character SHA, `permissions: contents: read` only,
   `fetch-depth: 0` and `persist-credentials: false`. The make step has `timeout-minutes: 8` and the job 10. The last
   step, `Where to go next`, has `if: failure() || cancelled()`, names `docs/runbooks/secret-leak.md`, mentions
   timed-out and cancelled runs, and has no `${{ }}`.
8. `report.tmpl` names none of `Secret`, `Match`, `Line` or `Fingerprint`.
9. Reading `scan.sh`: no `exec` of the scanner, which is called by name with `PATH` unchanged; `--diff-filter=uxdb` in
   both `--log-opts` strings; step 6's git check and expected count; `--exit-code=3`; the report captured, so step 9
   can require a report line for "secrets found"; step 9's three outcomes, with `--no-color`, colour codes stripped
   before matching, exit 1 with report lines handled as findings, and no count check; `betterleaks git <common>` for
   the history and push modes and `betterleaks dir .` on the extracted lines for the staged mode, never the shim and
   never `--trust-local-git-config`; the empty `.gitattributes` files of step 4 in the `staged` mode, `GIT_ATTR_NOSYSTEM=1`, and
   `XDG_CONFIG_HOME` and `GIT_ATTR_SOURCE` unset; step 1's fourteen command-scope entries (0 to 13) with the values
   of its table, `log.showRoot=true`, `core.useReplaceRefs=false` and `diff.interHunkContext=0` included, and step 5's
   `attr.tree` entry 14 with `GIT_CONFIG_COUNT` at 15; step 6's path test and its refusal of staged root-level ignore
   files, step 3's refusal of ignore files in `<common>` and at the main checkout's work-tree root, step 6's
   skipping of `\` lines and its naming of every offender in one run, and, when V0 g found a skip line, the
   `--log-level debug` staged run, step 8's copying of non-debug lines only and step 9's skip-line rule; `betterleaks.toml`
   identical to 3.8's block except that `<date>` and `<approving code reviewer>` in the two comments hold the commit
   date and `code review of <package id>`, filled by the coder (owner decision 14), with nothing else differing, each
   allowlist naming one rule and preceded by its review comment; `.betterleaksignore` identical to 3.8's cd63261
   entry block except `<date>` (the commit date), `<approving code reviewer>` (`code review of secret-scanning`) and
   `<full object ID of cd63261>` (owner decision 15); `<policy>` as the
   third argument in every mode, checked in step 2, and passed by all three recipes of 3.6; step 5's policy revision
   (local `refs/heads/main` by default, none if absent, an explicit argument overriding it), mode and type checked,
   `git show <rev>:<path>` into `/tmp/secret-scan/policy/`, the `useDefault`-only file when absent; step 8's
   `--config=/tmp/secret-scan/policy/betterleaks.toml` and `--gitleaks-ignore-path=/tmp/secret-scan/policy`; and no
   policy file (`betterleaks.toml`, `.betterleaksignore`) read from `/work` in any mode; both hooks pass
   `SECRET_SCAN_POLICY_REV=-` on make's command line (owner decision 10); step 5's tips, as object IDs, in place of `--all` and `--remotes`, with no `--all` or
   `--remotes` left in either `--log-opts` string; step 3's check on `<common>/info/grafts` (fail whenever the file
   exists, empty or comments only included, naming the file and pointing to the runbook); step 3's check on
   `<common>/info/attributes` (fail on
   any line that isn't blank or a comment, with a message pointing to the runbook, not telling the reader to remove
   anything).

**V2. Full history of this repository (D1)**

1. `make -n secret-scan` shows `--network none`, `--user 65534:65534`, the limits, `$WT` at `/work:ro`, the main
   checkout's `.git` at `/scan:ro`, and `history /scan -`.
2. **Before the merge** (pre-merge evidence, owner decision 9, option B): `make secret-scan
   SECRET_SCAN_POLICY_REV="$(git -C "$WT" rev-parse HEAD)"` exits 0, prints no `secret-scan:` finding line, its log
   says no leaks were found, and its header names that commit as the policy revision. **After** the orchestrator
   has landed this package's policy files (`betterleaks.toml` and `.betterleaksignore`, whose cd63261 entry D1
   needs) in a commit of their own on local `main` (3.8 "Landing a policy change") and before
   the squash merge, QA repeats D1 in `$WT` with the default source: `make secret-scan` with no policy variable
   gives the same result, its header naming local `main`'s commit. The squash merge waits for this run, and the
   package isn't done until it passes. A failure that ends in `the scan failed` is the broken-policy route (3.9
   item 3); a finding goes back to the coder, with the policy commit kept.
3. `scan.sh`'s header line gives the expected count (commits with added lines, 3.4 step 6), for evidence; there is no
   count check, since the scanner prints no commits-scanned line. QA also records `git rev-list --all --count` on the host; the difference is
   the commits with no added line (renames, mode changes, deletions, binary-only, empty or removals-only commits), and
   QA lists them.
4. `git for-each-ref` on the host lists the refs: every branch, worktree branches included, the tags and `refs/stash`
   if present. `scan.sh` passes their tips, and every worktree's `HEAD`, as object IDs (3.4 step 5), and V0 m shows
   the scanner reaches commits held only by a tag, `refs/stash`, a remote-tracking ref or a detached worktree `HEAD`.
5. In the main checkout's `.git/config`, read on the host with `git config --get-regexp`, no remote URL holds a user or
   password and no `http.*.extraheader` is set, so the read-only mount gives the container no credential.
6. QA records how long `make secret-scan` took, as measured.

**V3. Throwaway repository (D2, D3, D4)**

1. `git init -b main "$D/work"`, `git init --bare "$D/remote.git"`, and
   `git -C "$D/work" remote add origin "$D/remote.git"`.
2. **Clean staged change passes:** add a clean file, commit with `$ID $HP`. Exit 0, one commit.
3. **Clean unpushed commits pass:** a second clean commit, then `git -C "$D/work" $HP push origin HEAD:main`. Exit 0,
   and `git ls-remote "$D/remote.git"` shows the new commit.
4. **Staged fake stopped:** write `$fake` alone on the line of `notes.txt`, `git add`, commit with `$ID $HP`. Non-zero
   exit; the output has `github-pat`, `notes.txt` and `secrets found`; `grep -F -c -- "$fake"` on it is 0; the commit
   count is unchanged.
5. **Unpushed fake stopped:** commit `notes.txt` with `$ID` and without `$HP` (git then finds no active hook). Then
   `git -C "$D/work" $HP push origin HEAD:main`: non-zero exit; the output has `github-pat`, `notes.txt` and the commit;
   no `$fake`; `git ls-remote` still shows the clean commit.
6. **Planted credential detected:** `make -C "$WT" secret-scan SECRET_SCAN_COMMON_DIR="$(cd "$D/work/.git" && pwd
   -P)"`: non-zero exit, a finding for `notes.txt` with `github-pat` and V3.5's commit, no `$fake`.
7. **Merge-only value:** create branch `side` from `main` with one clean commit, and one clean commit on `main`; `git
   merge --no-ff --no-commit side`; add `merged.txt` holding `$fake2`; `git add`; commit with `$ID` and without `$HP`.
   V3.6's command then also reports `merged.txt` at the merge commit's SHA, and a `$HP` push of `main` is stopped
   naming `merged.txt`. No `$fake2` in either output.
8. **Other indexes:** on a tracked, committed clean file, append `$fake3` without staging. `git $ID $HP commit -a` is
   stopped, and so is `git $ID $HP commit -- <that file>`; both name the file. Neither creates a commit.
9. **Linked worktree:** `git -C "$D/work" worktree add "$D/wt2"`. In `$D/wt2`, a staged `$fake4` is stopped by a `$HP`
   commit, and a clean staged change passes.
10. **Type change:** in `$D/work`, make `link.txt` a symlink in the index only, with git:
    `git update-index --add --cacheinfo 120000,<blob>,link.txt`, where `<blob>` is the output of
    `git hash-object -w --stdin` fed a target name; commit with `$ID` and without `$HP`. Then write `$fake5` to
    `link.txt` as a regular file, `git add link.txt` (the index entry changes from 120000 to 100644), and commit with
    `$ID` and without `$HP`. V3.6's command then reports `link.txt` at that commit, and a `$HP` push of `main` is
    stopped naming `link.txt`. No `$fake5` in either output.
11. **No suppression from the scanned repository:** stage `$fake6` in `a.txt` followed by ` gitleaks:allow`, and
    `$fake7` in `b.txt` followed by ` betterleaks:allow`, plus a `.betterleaks.toml` and `.gitleaks.toml`, each with
    an `[allowlist]` whose `paths` match `a.txt` and `b.txt`, and a `.betterleaksignore` and `.gitleaksignore` with
    `a.txt:github-pat:1` and `b.txt:github-pat:1`. A `$HP` commit is stopped with `the scan failed`, naming the
    staged root-level `.betterleaksignore` and `.gitleaksignore` (3.4 step 6). Unstage those two ignore files and
    commit again with `$HP`: it is stopped with `secrets found`, naming `a.txt` and `b.txt`. Then write a
    `.betterleaksignore` into `$D/work/.git/` itself: V3.6's command ends in `the scan failed`, naming it (3.4 step
    3); then `rm` it. (The work-tree-root refusal is tested in the main-checkout form, in V3.13.7.) Stage files named `odd name.txt` and
    `x$(touch pwned);y.txt` together: one `$HP` commit ends in `the scan failed`, naming both paths, and no `pwned`
    file appears anywhere; unstage them with `git -C "$D/work" reset -q`. **No newline at end of file:** commit
    `nl.txt` holding `printf 'a'`, with `$ID $HP`; then `printf 'b\n%s' "$fake10" > nl.txt`, `git add`: a `$HP`
    commit ends in `secrets found`, its output holding `github-pat in nl.txt line 2` (`report.tmpl`'s form), without
    the value; then unstage with `git -C "$D/work" reset -q`. **Binary-looking start:** with nothing else staged, stage
    `mz.txt` holding `printf 'MZ %s\n' "$fake11"`. Per V0 g's record, a `$HP` commit ends in `secrets found` naming
    it (`dir` reports it), or in `the scan failed` naming it (a skip line); if a skip prints no line, the commit
    passes (section 9 item 2) and a `$HP` push of it is stopped, naming `mz.txt`. It never passes silently at both
    layers, and no output holds the value. Then unstage
    everything with `git -C "$D/work" reset -q`, and test `.gitattributes`: commit, with `$ID` and without `$HP`, a
    `.gitattributes` holding `attr.txt -diff` and a `sub/.gitattributes` holding `* binary`. Stage `$fake12` in
    `attr.txt` and `$fake13` in `sub/x.txt`: a `$HP` commit is stopped, naming both files. Commit them with `$ID` and
    without `$HP`: V3.6's command reports both. The two `sub/` files exist only in the index, as V3.10's symlink does,
    so no directory is made on the host: each is `git -C "$D/work" update-index --add --cacheinfo
    100644,<blob>,sub/<name>`, where `<blob>` is the output of `git -C "$D/work" hash-object -w --stdin` fed its
    content (`* binary`, or `$fake13`). No `$fake12` or `$fake13` in either output. Last, `info/attributes`:
    write a comment line and a blank line to `$D/work/.git/info/attributes`; V3.6's command still scans, and reports
    the earlier findings rather than `the scan failed`.
    Add a `* -diff` line: V3.6's command, and a `$HP` commit of a clean staged change, each end in `the scan failed`,
    naming `info/attributes`. Then `rm "$D/work/.git/info/attributes"`.
    Then the **repository settings** of 3.3. These change only the throwaway repository's own configuration, which
    V3.19 deletes. Stage `$fake14` in `cfg.txt`. Set each of these in turn with `git -C "$D/work" config`, and unset
    it again after its check: `core.bigFileThreshold 1`; `attr.tree HEAD`, after committing, with `$ID` and without
    `$HP`, a `.gitattributes` that also holds `* -diff` (unstaging `cfg.txt` for that commit and staging it again);
    `include.path extra.config`, where `$D/work/.git/extra.config` sets `core.attributesFile` to
    `/scan/qa-attributes`, and `$D/work/.git/qa-attributes` holds `* -diff` (the container sees the common directory
    at `/scan`, for V3.6's command and the `$HP` hook alike, so that path exists there, as V0 l requires); `color.ui
    always` with `color.diff always`; and `diff.noprefix true`. With each set, V3.6's command still reports the earlier
    findings, never a clean result, and a `$HP` commit is stopped, naming `cfg.txt`. No `$fake14` in any output. Last,
    unstage `cfg.txt` with `git -C "$D/work" reset -q`, and `rm` `extra.config` and `qa-attributes`.
    Then two history cases:
    - **`log.showRoot`:** `git init -b main "$D/root"`; commit `root.txt` holding `$fake15` as its first commit, with
      `$ID` and without `$HP`; `git -C "$D/root" config log.showRoot false`. `make -C "$WT" secret-scan
      SECRET_SCAN_COMMON_DIR="$(cd "$D/root/.git" && pwd -P)"` still reports `root.txt`. No `$fake15` in the output;
    - **replace refs:** in `$D/work`, make a clean commit with V3.5's parent and that parent's tree, using
      `git $ID commit-tree <parent>^{tree} -p <parent> -m clean`, and `git replace <V3.5 commit> <that commit>`. A `$HP`
      push of `main` is still stopped, with a `notes.txt` finding that names V3.5's own commit (` commit <V3.5 ID>`).
      Other unpushed fakes stop the push too, and with the replacement in force a later commit's diff would show
      `notes.txt` as added there, so only V3.5's own ID on that finding proves the override. Then
      `git -C "$D/work" replace -d <V3.5 commit>`;
    - **grafts:** write a comment line and a blank line to `$D/work/.git/info/grafts`. V3.6's command ends in
      `the scan failed`, naming `info/grafts`, as an existing file always does. Then add one graft line, V3.5's ID
      followed by V3.5's parent's ID (a valid graft that changes nothing), and set `git -C "$D/work" config
      advice.graftFileDeprecated false`. V3.6's command, and a `$HP` commit of a clean staged change, each end in
      `the scan failed`, naming `info/grafts`. Then `rm "$D/work/.git/info/grafts"` and unset the setting; V3.6's
      command then scans again and reports the earlier findings.
12. **This repository's layout:** in `$WT`, with nothing staged, `sh tools/secret-scan/hooks/pre-commit` exits 0 (the
    linked-worktree path with `orchestrate`'s layout).
13. **Main-checkout form:** `git clone -q --branch wp/secret-scanning "$WT" "$D/clone"` (its common directory is its
    own `.git`, as in the main checkout), `git init --bare "$D/clone-remote.git"`, and
    `git -C "$D/clone" remote add qa "$D/clone-remote.git"`. A push to the named remote `qa`, which has git's default
    fetch refspec, updates `refs/remotes/qa/*`, so each later push scans only its new commits; a push to a bare path
    would update no remote-tracking ref [S25]. In `$D/clone`, with the relative hooks path `$RH`, and `$PUSH` standing
    for `git -C "$D/clone" $RH push qa HEAD:refs/heads/main`. **Landing a policy file** (owner decisions 9 to 11) means
    step 2 of 3.8's "Landing a policy change", on the clone's local `main`, with the same command:
    `git -C "$D/clone" worktree add -q "$D/pol" main`, `git -C "$D/pol" diff main...<branch> --
    tools/secret-scan/betterleaks.toml tools/secret-scan/.betterleaksignore | git -C "$D/pol" apply --3way --index`,
    `git -C "$D/pol" $ID commit -q -m policy`, then `git -C "$D/clone" worktree remove "$D/pol"`. First, QA makes the clone's local `main` with
    `git -C "$D/clone" branch main "$(git -C "$D/clone" merge-base refs/remotes/origin/main HEAD)"`, the last
    commit `wp/secret-scanning` shares with the real `main`; and lands `wp/secret-scanning`'s `betterleaks.toml`
    and `.betterleaksignore`. That merge base holds this package's policy already if the branch merged `main`
    after a policy landing (3.8's mid-package route); then the landing's diff is empty, QA skips the first landing,
    and the clone's `main` itself is "the first landed policy commit" of V3.14.3 (it holds neither of QA's
    entries). After a landing that wasn't skipped, QA merges the clone's `main` into the branch, as 3.8's routes do
    after every landing: `git -C "$D/clone" $ID merge -q --no-edit main` (clean, since both sides added identical
    policy files; its first-parent diff is empty). Step 2's `$PUSH` then carries that merge and the policy commit,
    so the header counts of steps 3 and 4 are unchanged. Every scan below reads the policy from local `main`, and
    its header names that commit as the policy revision:
    1. `make -C "$D/clone" -n secret-scan-staged` shows no `/scan` mount and `staged /work/.git - - index`;
    2. a clean staged change, `clean.txt`, passes a `$ID $RH` commit, and `$PUSH` passes;
    3. **nothing to scan:** `git mv clean.txt moved.txt`, committed with `$ID $RH` (passes), then `$PUSH` passes and
       its header line reads `0 commits with added lines`; then `git update-index --chmod=+x moved.txt`, committed and
       pushed the same way, with the same result. Last, an **empty range:** `git -C "$D/clone" $RH push qa
       HEAD:refs/heads/again`, a new branch at the commit already pushed, passes, and its header line also reads
       `0 commits with added lines`;
    4. **a clean merge:** `git -C "$D/clone" switch -c side2`; commit a clean `side.txt` with `$ID $RH`; switch back
       to `wp/secret-scanning`; `git -C "$D/clone" $ID $RH merge --no-ff --no-edit side2`. Then `$PUSH` passes, and
       its header line reads `2 commits with added lines` (the side commit, and the merge's first-parent diff), with
       no finding and no error-level line;
    5. a staged `$fake8` in `c.txt` is stopped by a `$ID $RH` commit, naming `c.txt`, with no value. Then
       `git -C "$D/clone" rm -q --cached c.txt` and `rm "$D/clone/c.txt"`;
    6. `d.txt` holding `$fake9`, committed with `$ID` and without `$RH`: `$PUSH` is stopped, naming `d.txt`.
    7. **Ignore file at the work-tree root** (3.4 step 3, main-checkout form, where `/work` is the clone and
       `<common>` is `/work/.git`): write `.betterleaksignore` holding `d.txt:github-pat:1` at `$D/clone`'s root and
       commit only it, `git -C "$D/clone" add .betterleaksignore` then
       `git -C "$D/clone" $ID commit -q -m ignore -- .betterleaksignore`, without `$RH`. Then
       `make -C "$D/clone" secret-scan`, a `$ID $RH` commit of a clean change, and `$PUSH` each end in
       `the scan failed`, naming `.betterleaksignore`, and none prints `secrets found`. Then
       `git -C "$D/clone" rm -q .betterleaksignore` and commit with `$ID $RH`, which passes; `$PUSH` is then stopped
       only by `d.txt` (`secrets found`, as in step 6), so V3.14 starts from the same findings.
14. **Suppression entries survive as 3.8 says,** in `$D/clone`, whose `/work` is the clone itself:
    1. **commit form:** first `git -C "$D/clone" $ID merge -q --no-edit main` (a no-op when V3.13 already merged
       it), so the landing below modifies the file `main` holds instead of adding it again; then append to
       `tools/secret-scan/.betterleaksignore` a comment line and
       `<V3.13.6 commit>:d.txt:github-pat:1`, and commit it with `$ID $RH` (passes). `$PUSH` is still stopped,
       naming `d.txt`: the push scan reads the policy from local `main`, not from the branch (owner decision 9).
       Land `.betterleaksignore` from `wp/secret-scanning`; `$PUSH` now passes. Then merge the clone's `main` into
       the branch, as 3.8's routes do after a landing: `git -C "$D/clone" $ID merge -q --no-edit main` (clean, both
       sides added the same file; its first-parent diff is empty, so later pushes and V3.14.3 are unchanged). This tests
       the form's matching only: a real unpushed secret is rewritten instead (3.9 item 5);
    2. **mid-package route, then the commit-less form across a squash merge** (owner decision 10):
       `git -C "$D/clone" switch -c fp`; write `e.txt` holding `$fake10`, `git add` it: a `$ID $RH` commit is
       **stopped**, naming `e.txt`. `git -C "$D/clone" reset -q` (unstage, keep the file); add a comment line and
       `e.txt:github-pat:1` to `.betterleaksignore` and commit only it with `$ID $RH` (passes: no finding staged);
       `git add e.txt`: a `$ID $RH` commit is still stopped, since the entry is only on the branch. Then
       `git -C "$D/clone" reset -q`, so the index matches `HEAD` (a merge refuses to start otherwise). Land
       `.betterleaksignore` from `fp`, then `git -C "$D/clone" $ID merge -q --no-edit main`; `git add e.txt` again,
       and now the `$ID $RH` commit of `e.txt` passes. Switch back to `wp/secret-scanning`; `git merge --squash fp`; `git $ID $RH commit`
       passes, and `$PUSH` passes too, reading the same local `main`;
    3. With an explicit policy revision, as CI passes the pushed commit, `make -C "$D/clone" secret-scan SECRET_SCAN_POLICY_REV=<the first landed policy commit's ID>`
       reports `d.txt` and `e.txt` (that policy has neither entry), its header naming that commit; `SECRET_SCAN_POLICY_REV=main` makes make refuse before
       any container starts. Then `make -C "$D/clone" secret-scan` exits 0, so both entries match in history, on `fp` and in the squash commit,
       and the rest of this repository's history is clean;
    4. **only their own finding:** append `$fake11` as line 2 of `e.txt`, `git add`, and a `$ID $RH` commit is stopped,
       naming `e.txt`; then `git -C "$D/clone" reset -q --hard`;
    5. **a commit can't widen its own policy** (owner decision 7): write `f.txt` holding `$fake12`; append to the
       work-tree copy of `tools/secret-scan/betterleaks.toml` an allowlist with `targetRules = ["github-pat"]` and
       `paths = ['''f\.txt''']`, and to `.betterleaksignore` the entry `f.txt:github-pat:1`; `git add` all three. A
       `$ID $RH` commit is stopped, naming `f.txt`. Unstage both policy files with `git -C "$D/clone" reset -q --
       tools/secret-scan`, keeping their work-tree changes: the commit is still stopped, naming `f.txt`. Then
       `git -C "$D/clone" reset -q --hard` and `rm "$D/clone/f.txt"`.
15. **A failed scan is never "clean":** `git init -b main "$D/broken"`; commit `gone.txt` with unique clean content,
    with `$ID` and without `$HP`; remove that blob's loose object, `$D/broken/.git/objects/<first two characters>/<the
    rest>` of `git -C "$D/broken" rev-parse HEAD:gone.txt`. Then `make -C "$WT" secret-scan
    SECRET_SCAN_COMMON_DIR="$(cd "$D/broken/.git" && pwd -P)"` exits non-zero and prints `the scan failed` and the
    runbook's path, not a clean result. This proves step 6.
16. **Step 9 decides on the scanner's own result.** QA runs the scan container form directly, outside make:
    `container run --rm --network none --user 65534:65534 --cpus 2 --memory 1G --volume "$WT":/work:ro --volume
    "$D/work/.git":/scan:ro --workdir /work --entrypoint /bin/sh "$IMG" -c '<script>'`. The script writes a stub
    `betterleaks` shell script into `/tmp/stub/`, makes it executable, puts `/tmp/stub` first on `PATH`, and runs
    `sh tools/secret-scan/scan.sh history /scan -`. The stub ignores its arguments and prints log lines to stderr, and
    report lines to stdout, in the forms `scan.sh` matches (read from `scan.sh` and `report.tmpl`). Step 6 passes,
    because the git data is sound, so each run reaches step 9. First QA runs V3.6's command again and notes the
    expected count in its header line. Then seven runs:
    1. control: a clean log (V0 g's form, with no error-level line), no report line, and exit 0.
       `scan.sh` exits 0;
    2. an error-level line, no report line, and exit 0. `scan.sh` prints `the scan failed` and the
       runbook's path, and exits 2;
    3. no output and exit 1. The same as run 2;
    4. one report line, an error-level line, and exit 1, as a scan error with findings gives (measured). `scan.sh`
       prints `secrets found` and `the scan failed`, and exits 1;
    5. one report line, the clean log, and exit 3. `scan.sh` prints `secrets found` and exits 1;
    6. a `PNC` line, no report line, and exit 2, as a Go panic gives. The same as run 2;
    7. no report line and exit 3. The same as run 2.
17. **Read-only mount:** `container run --rm --network none --user 0:0 --volume "$D/work/.git":/scan:ro --entrypoint
    /bin/sh "$IMG" -c 'touch /scan/probe'` fails, and `$D/work/.git/probe` doesn't exist.
18. **Timing (SRE):** QA records how long V3.2's commit and V3.3's push took, as measured.
19. **Clean-up (D2):** `rm -rf "$D"`, then show that `$D` no longer exists.

**V4. Signature**

`make secret-scan-verify` passes (it uses the network, at no cost).

**V5. Containers only (D4)**

From V1.5, V2.1, V3.13.1 and V3: every scan ran in the scanner container. The hooks called only `git` and `make`, and
the make recipes only `container run`.

**V6. CI (D5), after the owner pushes**

QA reads the run without a token, as `dev-images` V10.1 does (its owner decision 2.6): GitHub's REST API gives run,
job and step conclusions of a public repository anonymously [S26]. QA calls it from the pinned curl image of
`make/containers.mk` (`CURL_IMAGE`), with `container run --rm --user 65534:65534 --cpus 1 --memory 256M` and no mount,
and labels what it read as anonymous API reads.

1. The workflow runs for the pushed commit (`/repos/andreibadescu/polycloud/actions/workflows/secret-scan.yml/runs`,
   matched by `head_sha`): the `push` run has the conclusion `success`.
2. Its jobs (`/actions/runs/<run id>/jobs`): the `secret-scan` job is `success`; the steps `Hooks are executable`,
   `Commits in this clone` and the make step are `success`; and `Where to go next` is `skipped`. A successful make step
   means `scan.sh` passed step 3 (no shallow clone), step 6 and step 9.
   With `fetch-depth: 0` (V1.7), that shows the full history was scanned.
3. The job's log is needed only if a step failed. Then the orchestrator relays the failing step's lines with `gh run
   view <run id> --log --job <job id>`, under its existing scope and no new one, and QA labels them relayed.
4. V1.7 holds for the pushed file. If `pin-check` has merged, it passes on `secret-scan.yml` and
   `make/secret-scan.mk`.
5. This run is the only planned test of the cross-uid case of 3.4 step 1 on a real mount (V0 j proves the
   passthrough, and V0 e shows whether the Mac's mounts look foreign to uid 65534 too).

**Evidence map**

| ID or criterion | Evidence |
|---|---|
| D1 | V2 |
| D2 | V3.6, V3.7, V3.10, V3.19 |
| D3 | V3.4, V3.5, V3.8 to V3.11, V3.13 |
| D4 | V3.2, V3.3, V3.9, V3.12, V3.13, V1.5, V5 |
| D5 | V6, V1.7 |
| REPO-5 | No secret is committed: V3.4, V3.8 to V3.11 and V3.13 (pre-commit); V3.5, V3.7, V3.10 and V3.13 (pre-push). Suppression stays narrow, `.gitattributes` included: V3.11, V3.14. A failed scan never passes: V3.15 (step 6) and V3.16 (step 9); refused paths, staged root-level ignore files and ones inside `.git`, a `\ No newline` hunk and a binary-looking staged file: V3.11; an ignore file at the main checkout's work-tree root: V3.13.7. Commits with nothing to scan, an empty range and a clean merge don't block: V3.13.3, V3.13.4. The full history is scanned: V2 (Mac) and V6 (CI) |
| REPO-1 | V6: the check runs on the public GitHub repository |
| SEC-2 | Plaintext credentials in Git are caught (V3); CI holds no credential (V1.7, read-only token not persisted); scan containers get no credential or environment (V2.1, V2.5) |

## 7. Cost

- Nothing billable. Scans run on the Mac and on GitHub's standard runners, free for public repositories (design
  source S12). Pulls from GHCR are anonymous and free.
- Estimated cost per hour: $0.
- QA needs no spend request.
- Teardown: V3.19 deletes the throwaway repositories. Scan containers are removed with `--rm`. No volume is created.

## 8. Security

- **Identities and permissions:** none are created. CI has `contents: read` only, no `id-token` and no secrets, and
  the checkout leaves no token behind (`persist-credentials: false`).
- **Secrets:** the scanner prints rule, file, line and commit, never the value (template and `--redact=100`). QA's
  fakes are random, made at run time inside a container, and never stored in the repository or a report. The plan
  holds no credential-shaped literal. The runbook's first rule is never to print a value, and suppression comments
  never hold one.
- **Exposure:** scan containers have no network, no ports, no environment and no writable mount. They can't write
  anything the host runs (O1), and the hooks are on O1's list.
- **Reviewed exceptions,** recorded here as `dev-images` 3.14 and owner decision 2.1 require:
  - **The mount `--volume <common>:/scan:ro`.** Needed because a linked worktree's history lives outside it and a
    recipe can't run git on the host. Bounded: read-only (enforced by the hypervisor, V3.17); the source is a git
    directory only (last component `.git`, with `HEAD` and `objects`), never a home or key directory; no nesting.
    What it shows the container (objects, refs, other worktrees' indexes, `.git/config`) holds no credential in this
    setup (V2.5), and the container is offline. Mounting the main checkout instead was rejected: it would expose
    `.work/` and every other file.
  - **Strings from git on a recipe line** (fragment rule 6). The common directory's path, the worktree name, the index
    file name and the pushed object names come from git's metadata on the host, not from repository content. Each is
    checked at parse time against a closed character set or list, through `$(value)` before any expansion, so no
    shell metacharacter or make reference can pass. `scan.sh` checks them again.
  - **`SECRET_SCAN_POLICY_REV` on a recipe line** (owner decision 9). It comes from the caller, not from git
    metadata: `-` by default, `$GITHUB_SHA` in CI, an object ID typed by QA or the coder. It is checked at parse
    time, through `$(value)`, to be `-` or exactly 40 or 64 characters of `0-9 a-f`, so it holds no
    metacharacter; `scan.sh`'s step 2 checks it again, and it only names a revision to read two files from.
  - **The networked line `secret-scan-verify`.** Only the pinned cosign runs, with no mount and no environment. It
    reads public registry and transparency-log data.
- **Supply chain:**
  - The scanner image is pinned by index digest and dated on or before the 7-day cutoff. Its keyless signature is
    verified against the exact release-workflow identity at that tag (V0 a, V4), with cosign 3.1.6, which fixes
    GHSA-8984-84r5-8mvx (skill `security`).
  - It runs as uid 65534, offline, on read-only data, so a compromised image could at worst report a false "clean"
    or print repository content to the terminal. Two independent layers remain: the CI scan runs on GitHub's runners,
    and GitHub's own push protection (`github-settings`) uses a different engine.
  - #540's advisories are in compression, cryptography and text libraries. Reaching them needs crafted input in this
    repository's own history, which only the owner writes. Not critical, so no pin exception is needed.
  - The workflow reuses an action SHA already checked by `repo-skeleton`.
- **Fail closed:** every hook, make and `scan.sh` error stops the git command and fails CI: a missing image while
  offline, a stopped container service, a value make refuses, a shallow clone, attribute rules in `info/attributes`,
  any `info/grafts` file, an unexpected index, a missing object,
  a git step that fails or writes to stderr, a staged path outside the allowed characters or with an empty, `.` or
  `..` component, a staged root-level `.gitleaksignore` or `.betterleaksignore`, either file inside `<common>` or at the main checkout's work-tree root, an
  extracted file the scanner skips as binary (a skip line, step 9), a scanner error (exit 1, even with findings), and a log line at an error
  level, after colour codes are stripped. `scan.sh` names each outcome and the runbook (V3.15,
  V3.16), and CI's `if: failure() || cancelled()` step names the runbook for failures before `scan.sh` starts and for
  timed-out or cancelled runs.
- **What stays possible:** `--no-verify`, another `core.hooksPath`, or GitHub push protection's bypass can't be
  prevented locally. `AGENTS.md` and the runbook forbid them, and CI plus push protection catch what gets through.

## 9. Risks and open questions

1. **`tools/secret-scan/` is not a Go module** (owner decision 1). Nothing here depends on it being one:
   `tools-build` builds only `cmd/<name>` packages, `pin-check`'s Go check reads only `go.mod` and `go.sum`, and this
   directory has none of them. The architect's amendment after the merge records the exception.
2. **Files that are binary by content** (git sees a NUL byte) show as "Binary files differ" in every mode, so they
   aren't scanned. Accepted: no binaries are committed today, and `.gitignore` keeps build output out. Files made
   binary only by a `.gitattributes` entry are scanned (3.3, V3.11). Text files that only *start* like a binary
   format (`MZ`, `%PDF`, `{\rtf` and others), or a long single-line file with such bytes at a chunk start, may be
   skipped by `betterleaks dir` in the staged mode only [S35]. 3.4 step 6 turns each skip line into `the scan failed`;
   such a file can't be committed as it is (3.9 item 3 names the two ways out). If V0 g shows a skip without a
   line, that gap stays in the pre-commit layer only, and the push hook and CI, which
   read patch text, catch the value before it leaves the machine or merges.
3. **Detection is rule-based.** A credential with no known format and no keyword nearby can pass. GitHub push
   protection is the second engine.
4. **Betterleaks behaviour this plan relies on**, beyond its release notes, comes partly from secondary sources
   (DeepWiki, Chainguard's capture of the v1.10.1 help and its image page, a comparison article)
   [S8][S9][S14][S16]. V0 confirms each point on the pinned image: the flags in c, the suppression forms in h, the
   failure behaviour and log forms in g, S9's image user and `GIT_CONFIG_*` passthrough in j (measured: none), the
   scanner's layouts in f, the attribute layers in
   k, the overrides of the repository's settings in l, and the tips the private git directory reaches in m. Records
   that may differ for reasons that don't affect safety (for example what the private directory loads) are kept, not
   stopped on. V3 tests the result.
5. **Hooks fail open when they're absent:** git runs no hook when `core.hooksPath` points to a missing directory (a
   branch from before this package merged) or when a hook file isn't executable (CI step 2 guards the mode). CI and
   push protection then catch it after the push.
6. **Other worktrees' branches** are part of `make secret-scan` on the Mac. A false positive on another package's
   branch fails D1 here. QA reports it by branch, file, rule and commit, and 3.8 applies.
7. **Latency:** each hook starts one lightweight VM, and in the history and push modes `scan.sh` runs the git step
   twice (its own check, then the scanner's); the staged mode runs it once and scans the extracted lines. Estimated at 1 to 3 seconds per commit or push for this repository; V3.18 and V2.6 measure it. The
   first scan pulls the image, about 30 MB (estimated), so a first commit while offline is blocked.
8. **v2 migration:** Betterleaks v2 drops template reports, `--log-opts` and `--staged`, and changes the ignore format
   [S3]. When v2 is stable and v1 stops receiving fixes, a later package rewrites `scan.sh`, the template and any
   entries.
9. **Encrypted secrets in Git** (SEC-2), when a later package adds them, may look like credentials. The security
   engineer then adds a narrow rule for that format, through 3.8.
10. **The default for `SECRET_SCAN_COMMON_DIR`** in a linked worktree relies on `orchestrate`'s layout. Elsewhere make
    stops and names the value to pass. The hooks always pass git's own answer.
11. **Commit-less entries are broader** than commit entries (3.8). Accepted for branch work, because squash merges
    rewrite commit IDs; reviews prefer changing the text.
12. **Open design question: whole-history rewrite tools.** A filter-repo style tool isn't a host tool (design 2.1),
    a container can't write the repository back or push, and such tools can't sign rewritten commits (REPO-2). The
    runbook therefore rewrites only with git on the host. If a leak ever needs a whole-history rewrite, that needs a
    design decision first.
13. **`evidence/incidents/<id>/`** is named by the runbook before the design lists it; the architect's amendment after
    this merge adds it (owner decision 2).
14. **A refused rewrite leaves a branch unpushable** (owner decision 4). GitHub push protection blocks a push that
    still holds a supported secret, revoked or not, and clears only when the secret is gone from every commit or the
    push is bypassed [S22]. The bypass stays forbidden, so if the owner refuses a rewrite of unpushed commits, the
    branch stays local. Accepted.
15. **No count check** (3.4 step 9): v1.10.1 prints no commits-scanned line (measured; PR #585 to add one is open
    [S21]). The scan rests on step 6, the explicit tips, the exit code and the error-level check, which V0 g must show
    catch every one of its failure cases, and V3.16 tests that rule. A scanner that silently skipped part of a range
    with exit 0 and no error line would go unnoticed; V0 f and V0 m show it reaches every kind of commit.
16. **The staged scan runs `betterleaks dir` on extracted lines,** not `git --staged` (3.3). Only added lines are
    scanned, as before; a rule that needs context from unchanged lines nearby sees blank lines instead. Accepted:
    the history scan and CI read the committed file with its context. Binary-looking files: item 2. A staged path
    with a space, a non-ASCII byte or another character outside step 6's set is refused, not quoted or unescaped
    (brief, fix round 13): such a file can't be committed until renamed (3.9 item 3). The repository has none
    today. This is why `core.quotePath` stays `true`: every unusual path shows quoted and fails the same test.
17. **Rule allowlists hide by pattern, not by finding** (3.8, fix round 17). The manifest allowlist would hide a
    real password written as `passwd=<value>` with only version characters, on its own line in a generated
    manifest; the second hides only the values `65534:65534` and `65532:65532`. Accepted: the manifests are generated from package
    lists, every other rule still scans those lines, and the pattern was chosen so package bumps don't retrigger
    (owner decision 6). The bundled rules come with the pinned image, so a rule renamed in a later version would
    leave an allowlist naming nothing: the bump's `make secret-scan` shows it, since the 10 findings return.
18. **Header-prefix settings** (`diff.noprefix`, `diff.mnemonicPrefix`, `diff.dstPrefix`) in a repository's
    `.git/config` are overridden by step 1's entries, so they change nothing: both modes still find the fake (V0 l,
    measured in fix round 22). A future git setting that changes the headers in another way would make step 6 refuse
    the change (no `+++ b/` header), which fails closed.
19. **Policy source** (owner decisions 7 and 9). No scan reads a policy file from a branch, the work tree or the
    index: staged, push and history scans read local `refs/heads/main` (none if absent), CI the pushed commit. So
    no unreviewed change to a policy file applies to a local scan of the commits that carry it. The cost: a new
    entry or allowlist applies only once the orchestrator has landed it alone on local `main` (3.8 "Landing a
    policy change"), this package's own `betterleaks.toml` included; until then the branch's commits, pushes and
    `make secret-scan` keep reporting the finding, and a coder blocked mid-package uses 3.8's mid-package route
    (owner decision 10). A policy file that doesn't load would stop every scan once landed; 3.8's validation
    before landing and the runbook's broken-policy route (owner decision 11) cover it. **Residual, accepted by the owner:** CI reads the policy from
    the commit it scans, so a commit pushed past the hooks (`--no-verify`, another hooks path) that adds both a
    secret and a widened entry would pass CI. Every commit on `main` is a reviewed squash merge and pushes happen
    only when the owner asks, which is why the owner chose this over a `github.event.before` source.

**Decision requests:** none. The scanner choice is decided in section 4, with its reasons.

## Sources

Checked in December 2026, on or after 2026-12-10.

| Ref | Fact | Source |
|---|---|---|
| S1 | Betterleaks v1.10.1 published 2026-11-12, a dependency security fix; `checksums.txt.sigstore.json` attached | https://github.com/betterleaks/betterleaks/releases/tag/v1.10.1 |
| S2 | v1.10.0 (2026-11-04): local git scans isolate the repository's configuration by default (`--trust-local-git-config`); auto-loading `.betterleaks.toml` and `.gitleaks.toml` needs `--unsafe-auto-load-config`; custom `--log-opts` use one history worker; changelog lists "detect merge commits" (88e48e9) and #455 | https://github.com/betterleaks/betterleaks/releases/tag/v1.10.0 |
| S3 | Maintained by the Gitleaks authors; v1 on `v1.x`, v2 on `main` in release candidates; v2 removes `--log-opts`, `--staged`, `--report-template` and location fingerprints | https://github.com/betterleaks/betterleaks/blob/v1.10.0/README.md, https://github.com/betterleaks/betterleaks/blob/main/docs/v2_migration.md |
| S4 | Gitleaks is feature complete, security patches only; v8.30.1 published 2026-03-21 | https://github.com/gitleaks/gitleaks, https://github.com/gitleaks/gitleaks/releases/tag/v8.30.1 |
| S5 | Issue #540: three fixed High advisories in v1.10.1's indirect dependencies | https://github.com/betterleaks/betterleaks/issues/540 |
| S6 | Merge-only secrets missed by `git log -p` scans (Betterleaks #386, Gitleaks #1028); `-m` or `--diff-merges=first-parent` found it with Gitleaks 8.30.1, `--cc` didn't; TruffleHog has the gap and no option | https://github.com/betterleaks/betterleaks/issues/386, https://github.com/gitleaks/gitleaks/issues/1028, https://github.com/martinholovsky/sota-skills/blob/main/skills/sota-secrets-management/rules/04-detection-and-remediation.md |
| S7 | Release workflow on `v*` tags with keyless cosign signing of checksums and Docker images | https://github.com/betterleaks/betterleaks/pull/142 |
| S8 | v1.10.1's help: `--gitleaks-ignore-path` is a ".betterleaksignore or .gitleaksignore file or folder containing one" (default `.`); `--ignore-gitleaks-allow` ignores `gitleaks:allow` and `betterleaks:allow`; `--redact uint[=100]`; `--exit-code` (default 1); `--report-path` (`-` for stdout); `--report-format` includes `template`; `--no-banner`; auto-loaded config only with `--unsafe-auto-load-config`. Source at the tag: allow signatures and ignore-file fingerprints | https://man.cgr.dev/enterprise-packages/betterleaks/1.10.1-r0/help/usr/bin/betterleaks.txt (captured 2026-11-14), https://github.com/betterleaks/betterleaks/blob/v1.10.1/detect/detect.go, https://github.com/betterleaks/betterleaks/blob/v1.10.1/cmd/root.go |
| S9 | Upstream image runs as root; Betterleaks runs git with `GIT_CONFIG_GLOBAL=/dev/null` and passes `GIT_CONFIG_COUNT` variables through (Chainguard's page about its own image; checked by V0 j) | https://images.chainguard.dev/directory/image/betterleaks/overview |
| S10 | A relative `core.hooksPath` is relative to where hooks run, the worktree's root; the pre-push hook's arguments and stdin lines | https://git-scm.com/docs/git-config, https://git-scm.com/docs/githooks |
| S11 | `GIT_INDEX_FILE` in pre-commit: `.git/index`, `index.lock` with `commit -a`, a temporary index with `--only` | https://stackoverflow.com/questions/54352602, https://stackoverflow.com/questions/65639403 |
| S12 | `--diff-merges`; `--all` examines every worktree unless `--single-worktree`; `GIT_OPTIONAL_LOCKS` | https://git-scm.com/docs/git-log, https://git-scm.com/docs/git-rev-list, https://git-scm.com/docs/git |
| S13 | `fetch-depth: 0` fetches all history for all branches and tags | https://github.com/actions/checkout |
| S14 | Default history command `git log -p -U0 --full-history --all --diff-filter=tuxdb`; custom `--log-opts` appended; staged mode `git diff -U0 --no-ext-diff --staged .` (secondary, confirmed by V0) | https://deepwiki.com/betterleaks/betterleaks/3.2-scanning-git-repositories |
| S15 | Removing sensitive data from a repository: revoke first; a revoked secret generally needs no rewrite; the limits of a rewrite | https://docs.github.com/en/authentication/keeping-your-account-and-data-secure/removing-sensitive-data-from-a-repository |
| S16 | v1.10.1's `--validation` defaults to false | https://particula.tech/blog/gitleaks-vs-trufflehog-vs-betterleaks |
| S17 | v1.10.1 opens the repository once, honouring `--trust-local-git-config`, and runs a single git log worker for custom `--log-opts` | https://github.com/betterleaks/betterleaks/blob/v1.10.1/sources/git_history.go |
| S18 | Gitleaks can log a git failure, report 0 commits and no leaks, and exit 0 (Gitleaks #1981, #2129); Betterleaks exits 1 on scan errors that reach its summary, separate from `--exit-code` for findings (Betterleaks #347) | https://github.com/gitleaks/gitleaks/issues/1981, https://github.com/gitleaks/gitleaks/issues/2129, https://github.com/betterleaks/betterleaks/issues/347 |
| S19 | `--diff-filter`: lower-case letters exclude; `T` is a change in the type of the file (regular file, symbolic link or submodule) | https://git-scm.com/docs/git-diff |
| S20 | `safe.directory` is honoured from `-c` and `GIT_CONFIG_COUNT` only from git 2.38.0 | https://github.com/git/git/commit/6061601d9f1f1c95da5f9304c319218f7cc3ec75, https://code.googlesource.com/git/+/v2.38.2/t/t0033-safe-directory.sh |
| S21 | The commits-scanned count covers only commits that gave the scanner something to scan ("might be smaller than expected due to commits with no additions", Gitleaks `detect/detect.go`); Betterleaks PR #82 (merged 2026-04-08) is reported to have removed the counting, and PR #585, "log the number of commits scanned", was opened on 2026-12-08 | https://github.com/gitleaks/gitleaks/blob/master/detect/detect.go, https://github.com/betterleaks/betterleaks/pull/82, https://github.com/betterleaks/betterleaks/pull/585 |
| S22 | GitHub push protection blocks supported secrets in a push; a blocked push is resolved by removing the secret from every commit it appears in, or by a bypass | https://docs.github.com/en/code-security/secret-scanning/working-with-secret-scanning-and-push-protection/working-with-push-protection-from-the-command-line |
| S23 | A Go program exits with status 2 on an unrecovered panic or a runtime fatal error | https://github.com/golang/go/blob/master/src/runtime/panic.go |
| S24 | A job past its `timeout-minutes` is cancelled by GitHub; a step can have its own `timeout-minutes`; `failure()` is false and `cancelled()` true when the run is cancelled | https://docs.github.com/en/actions/reference/workflows-and-actions/workflow-syntax, https://docs.github.com/en/actions/reference/workflows-and-actions/expressions |
| S25 | A push updates remote-tracking refs only for a configured remote with a fetch refspec, not for a push to a URL or a path (git-push documentation; Jeff King on the git list, 2013-03-19) | https://git-scm.com/docs/git-push |
| S26 | The REST API returns workflow runs, jobs and their steps' conclusions for a public repository without authentication; job logs need a token | https://docs.github.com/en/rest/actions/workflow-runs, https://docs.github.com/en/rest/actions/workflow-jobs |
| S27 | Git consults `$GIT_DIR/info/attributes` (the highest precedence), then `.gitattributes` files, then `core.attributesFile` (default `$XDG_CONFIG_HOME/git/attributes`, else `$HOME/.config/git/attributes`), then the system file, which `GIT_ATTR_NOSYSTEM` skips; "When the `.gitattributes` file is missing from the work tree, the path in the index is used as a fall-back"; `-diff` and `binary` make a path diff as binary | https://git-scm.com/docs/gitattributes |
| S28 | For `pull_request`, `GITHUB_SHA` is the last merge commit on the `GITHUB_REF` branch (`refs/pull/<n>/merge`), which `actions/checkout` checks out | https://docs.github.com/en/actions/reference/workflows-and-actions/events-that-trigger-workflows |
| S29 | Configuration scopes: command-scope values (`-c`, `GIT_CONFIG_COUNT`) are read last and take precedence over the system, global, local and worktree files and their includes; `--includes` defaults to off with `--file`. `core.bigFileThreshold`: larger files are treated as binary and get no diff in `git log` and `git diff`. `attr.tree` (git 2.43): attributes from a tree instead of the work tree. `color.ui`, `color.diff`, `diff.noprefix`, `diff.mnemonicPrefix`, `diff.srcPrefix`, `diff.dstPrefix`, `log.showSignature`. `log.showRoot` (default `true`): with `false`, root commits in `git log -p` show no diff. `core.useReplaceRefs=false`: replace refs are ignored, as with `--no-replace-objects` | https://git-scm.com/docs/git-config, https://git-scm.com/docs/git-log |
| S30 | Betterleaks v1.10.1 `sources.GitOptions` (added in v1.10.0): by default git runs "against a private Git directory that shares the repository's objects"; only validated format and work-tree settings and sparse-checkout patterns are carried over; executable configuration, hooks and `.git/info/attributes` aren't loaded by scanning commands. Betterleaks PR #71 (merged 2026-04-01) sets git's environment per command | https://pkg.go.dev/github.com/betterleaks/betterleaks@v1.10.1/sources#GitOptions, https://github.com/betterleaks/betterleaks/pull/71 |
| S31 | Replacement references are used by default by all git commands except those doing reachability traversal (prune, pack transfer and fsck); `git replace --convert-graft-file` creates replace refs for every graft in `$GIT_DIR/info/grafts` and deletes that file | https://git-scm.com/docs/git-replace |
| S32 | Git still reads `<GIT_DIR>/info/grafts` on every commit parse (`prepare_commit_graft` in `commit.c`); `read_graft_file()` prints the deprecation hint as soon as the file opens, before reading any line, unless `advice.graftFileDeprecated` is false; blank and `#` lines are then skipped; grafts are marked for removal in Git 3.0 | https://github.com/git/git/blob/master/commit.c, https://git-scm.com/docs/BreakingChanges, https://git-scm.com/docs/git-config |
| S33 | Measured by the coder on the pinned v1.10.1 image (fix round 12): the shim refused with "unsupported worktree layout" (`sources/git_repo.go`, `populate`: without `--trust-local-git-config`, a linked worktree's git directory must be one of `<common>/worktrees/*`); the common directory itself, read-only, scans the history; inherited `GIT_*` variables are dropped; log levels carry colour codes; no commits-scanned line; a scan error exits 1 even with findings | https://github.com/betterleaks/betterleaks/blob/v1.10.1/sources/git_repo.go; `.work/secret-scanning/brief-security-engineer.md`, fix round 12 |
| S34 | Source-local ignore files: Betterleaks PR #59 (merged 2026-04-02) creates a detector per `dir` path so that each path's "source-local .betterleaksignore" is loaded, which shows v1 reads an ignore file at the scan source as well as at `--gitleaks-ignore-path`. Gitleaks' `cmd/root.go` (the code v1 comes from) loads `<source>/.gitleaksignore`, root only, as reported by the round-13 plan review; not checked at the v1.10.1 tag. For `git <common>`, and for which names and depths load, **to be confirmed by V0 h** | https://github.com/betterleaks/betterleaks/pull/59, https://github.com/betterleaks/betterleaks/commit/fe94b4a82d3658ca7546ecedbeec3007d8f6527d |
| S35 | Binary skip in Gitleaks' file source (8.30.1 and master): `fileFragments` runs `filetype.Match` while no newline has been read yet, and an `application/*` type ends the file with only a debug line `skipping binary file` (`mime_type`, `path`); Gitleaks #2328 (open) shows a long first line skipped from a chunk starting `MZ`, with "no leaks found" and exit 0. That Betterleaks v1.10.1's `dir` does the same is **to be confirmed by V0 g** | https://github.com/gitleaks/gitleaks/blob/5f6ec56cfa6f8c67648d863582c7ae2f206d5c1c/sources/file.go, https://github.com/gitleaks/gitleaks/issues/2328 |
