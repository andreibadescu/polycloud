# Plan: cleanup-core

- **Owner:** finops-engineer. **Consulted:** security-engineer, sre.
- **Design:** [foundations](../architecture/foundations.md) sections 2.3, 2.7, 2.8, 2.12 item 10, 3.1, 3.4, 3.6 to
  3.8, 3.10, 3.11 and sections 4 to 7; decisions 0003, 0005, 0007, 0008, 0010, 0012 and 0013; naming-tags plan 3.3,
  3.4, 3.6, 3.7, 3.10 to 3.14 and 3.17; address-plan plan 3.2 and 3.5; dev-images plan 3.2, 3.7, 3.8, 3.14 and
  section 4; secret-scanning plan 3.8.
- **Facts checked** at the sources listed at the end, in December 2026.
- **Size:** four stages, one coder context each, in this worktree and in this order (3.1).

## 1. Goal, requirement IDs, done when

**Goal:** The cleanup core per section 3.8 (classes in their order, the idle wipe with its order and self-removal step,
warnings, run report and public-log rule, leftover mode including --all), contracts/inventory-record.schema.json,
contracts/cleanup.schema.json with an example (the switch, billable types, exclusions, and per-type refusal error
codes), fake adapters for tests under tools/cleanup/core/testdata/, and the scheduled workflow that builds without
credentials, runs with OIDC in the cleanup environment, reads the idle clock, and disables itself after a complete wipe

**Requirement IDs:** COST-3, COST-5, COST-8, CON-5, SEC-2, SEC-9, REPO-8

**Done when:**

- D1. in the go container, with the fake adapter, each hourly class of section 3.8 is handled as specified, including
  an excluded resource with a past expiry left untouched, an expires=idle resource kept, a malformed expiry treated as
  unmarked, and an unmarked resource of a non-billable type only reported
- D2. with the idle clock older than the idle period, or missing while lab resources exist, the fake adapter sees a
  wipe in the order of section 2.3 with guardrails and the identity last, retried each hour until only the cleanup
  identities remain, then the self-removal stage, after which the workflow's final job disables the workflow
- D3. nothing is deleted for a cloud whose delete_enabled is off or absent
- D4. the run fails on class 3 or 4 deletions, on failed deletions, and on the first run of a UTC day within a day of
  a due wipe
- D5. contracts/cleanup.schema.json accepts an example that lists refusal error codes per type, and rejects one that
  lists a code without its type
- D6. the report on a fixture inventory prints only lab names, counts and hashed IDs for other resources, and the
  workflow's only artefact is the build job's tar archive of binaries, with one-day retention, whose SHA-256 the run
  job checks against the build job's output before unpacking; a tampered archive makes the run job fail without
  running anything
- D7. a run fails when a cloud listed in LAB_ACTIVE_CLOUDS has no cleanup-<provider> executable next to the core
- D8. leftover mode exits non-zero on a fixture with one resource of the session in an unused region, and with --all
  on any non-excluded lab resource
- D9. the build job has no id-token permission, the run job executes only the built binaries in the cleanup
  environment, only the final job has actions write, and all use only actions pinned by full commit SHA
- D10. the core's main package is tools/cleanup/core/cmd/cleanup, and it finds adapters as the cleanup-<provider>
  executables in its own directory, shown by a test that builds two fake adapters from tools/cleanup/core/testdata/
  next to a test build of the core, without editing core files
- D11. the self-removal stage starts only in a run that found every listed cloud empty apart from the cleanup
  identities and class 1 objects; with one fake cloud's last call failing after another has removed itself, that run
  still disables the workflow and fails once, and no later run is scheduled
- D12. cleanup.yml has a concurrency group, so a dispatched run and a scheduled run never overlap
- D13. leftover --all reports, and never fails on, objects without the lab's marking of section 3.4, and fails on a
  lab-marked one
- D14. with the fake adapter holding, besides lab objects, one unmarked object of a fallback type, one unmarked
  non-billable object of a type no rule lists, and one provider-owned object, the wipe deletes only the lab objects,
  reports the other three in every run, sends no failure for them, reaches the self-removal stage, and disables the
  workflow
- D15. with the fake adapter refusing the deletion of an unmarked object with an error its fixture cleanup contract
  lists for that type, the object is reported and not counted against empty, only the first run of the UTC day fails,
  and the wipe still reaches self-removal and disables the workflow
- D16. with the fake adapter refusing the deletion of a lab-marked object with that same error, or any other, the
  object counts against empty, every run fails, and self-removal never starts while it exists
- D17. Cloud proof, needs the GitHub repository after the owner has enabled the workflow, spend $0, a deliberately
  failed scheduled-style run (a fixture input that forces failure, with deletion off) sends a failure email that
  reaches the owner (section 2.12 item 10)

**Paths this package may change:** `tools/cleanup/core/**`, `contracts/inventory-record.schema.json`,
`contracts/cleanup.schema.json`, `contracts/examples/cleanup/**`, `make/cleanup.mk`, `.github/workflows/cleanup.yml`,
`docs/runbooks/cleanup.md`, and this plan, `docs/plans/cleanup-core.md`. Nothing else.

## 2. Inputs relied on

- **Design 3.8, 2.3, 0008 and 0012:** the parts (core, one adapter module per cloud), the hourly classes, the wipe
  order of 2.3, refusals by type and error code, the self-removal stage and how each identity removes itself, the
  switch, the public-log rule, the archive between jobs, the failure list, leftover mode. Design 2.8 and 3.11: the
  `cleanup` environment's OIDC subject, `id-token: write` only in `cleanup.yml` (and `images.yml`), `actions: write`
  only in the final job. Design 2.8 and its source [S34] give the subject as
  `repo:<owner>/polycloud:environment:cleanup`. But the repository was created in December 2026, and GitHub gives
  every repository created after 2026-07-15 the immutable form, with the owner's and the repository's IDs [G18]. So
  the subject all three clouds must trust is `repo:<owner>@<owner-id>/polycloud@<repo-id>:environment:cleanup`
  (section 9 items 11 and 14). Design 2.12 item 10 and [S56]: failure emails. Section 7 (amendment 1): naming-tags owner
  decisions 2 and 5 (the `scope` label, and `Name`, which the marking check ignores), and dev-images owner decision
  2.12 (no network in dev containers, so every test here runs offline).
- **Design 3.4 and naming-tags plan 3.11:** the seven keys, the fallbacks (description, metadata, the `pc-` fallback
  name, resource-group coverage), and the marking check of live resources, which needs only the seven pairs and
  ignores every other key.
- **Contracts the core reads at run time:** `contracts/cost-policy.yaml` (`idle.period_days` 7,
  `idle.warning_hours` 24, `cleanup.grace_period_hours` 3); `infra/modules/naming/rules.yaml` (`patterns`,
  `tag_keys`, `description_prefix`); `contracts/sites.yaml` (site codes, `provider`, `slot`);
  `contracts/tenants.yaml` (tenant codes); `contracts/accounts/<cloud>.yaml` (only where a cleanup contract names an
  identifier, 3.5); `contracts/cleanup-<cloud>.yaml` (owned by the adapter packages, schema owned here).
- **naming-tags plan 3.4:** the JSON Schema profile and its error strings, which the Go checker here implements;
  3.6: the invalid fixtures and their exact errors, used as the Go checker's test corpus; 3.14:
  `contracts/tag-examples.yaml`, which the marking check is tested against (decision 0003).
- **address-plan plan 3.2 and 3.5:** a strict YAML subset parsed with the standard library, and the `check.sh` and
  make-target pattern.
- **dev-images:** the `go` image (Go 1.27.4, user 10001, `CGO_ENABLED=0`, `GOTOOLCHAIN=local`, `GOCACHE` in the
  image's own `/cache/go/build`, bash, GNU tar 1.35, coreutils 9.7; `containers/go/packages-*.txt`); `RO_RUN`,
  `GO_IMAGE`, `ARCHS`, `ARCH_FLAG.<arch>` and the flag allowlist (3.7, 3.14); the rule that a build whose output runs
  with credentials uses `POLYCLOUD_GO_IMAGE` from `containers/images.lock` with `$(origin …)` `file` and no volume
  (3.14); the action pins of section 4.
- **repo-skeleton:** the `Makefile` fragment and lexical rules, make 3.81, `make lint` (yamllint with `testdata/`
  ignored, actionlint).
- **secret-scanning:** every `git commit` passes `-c core.hooksPath=tools/secret-scan/hooks`.
- **Parallel packages, not merged:** `cloud-credentials` (`make tools-build` builds `cmd/cleanup` into
  `build/bin/linux-<arch>/cleanup`; `make deploy-exec`; writes `LAB_LAST_SESSION_AT` and `LAB_ACTIVE_CLOUDS`, whose
  formats 3.3 fixes); `github-settings` (the `cleanup` environment on the default branch).
- **The lab identity check (design 3.7, 0011, `cloud-credentials`):** `make deploy-exec TOOL=cleanup` runs only
  inside a run whose lab identity check has passed, with the lab-only CLI configuration (design 3.10). In the deploy
  container the core and its adapters use that run's sign-ins (as AWS root, the owner or the cleanup role), and the
  core can't tell which account an adapter reaches. Only that check keeps `destroy`, `leftover`, `stack` and the dry
  runs in the lab's accounts (SEC-9), and `destroy` deletes unmarked objects of billable types.
- **Owner decision 1 for this package (2026-12-11), option B:** a create run adds a cloud to `LAB_ACTIVE_CLOUDS`
  only once `cleanup-<cloud>` exists, so the hourly job never fails for a cloud nothing can clean yet.
  `cloud-credentials` takes this rule and the variable formats of 3.3 as inputs (3.19); the change to design 2.3 is
  recorded for the next design amendment.
- **Follow-ups in `.work/state.yaml`:** none belongs to this package.

## 3. Approach

### 3.1 Stages

| Stage | Delivers | Done-when it proves |
|---|---|---|
| 1 | The two schemas, the examples and invalid fixtures; the Go module with the YAML subset reader (3.6), the profile checker (3.6), contract loading (3.5, 3.6) and the marking check (3.7); `scripts/check.sh`; `make/cleanup.mk` with `cleanup-check` and `cleanup-evidence` | D5; the marking half of D1; `contracts.TestCommittedSetup` |
| 2 | The adapter protocol, discovery and call limits (3.4), the fake adapter and the test harness (3.15), the classes and hourly mode (3.8), the report (3.14), `leftover`, `stack` and `check-inventory` (3.12), the command line (3.3) | D1, D3 (hourly, no deletion by `leftover` and `stack`, and `leftover_all_empty_clouds`), D4 (classes 3 and 4, failed deletions, call timeouts and early stops), D6 (report and error paths but `github_api_500`), D7, D8, D10, D13 |
| 3 | The idle clock, warnings, the overdue-wipe and missing-clock checks and the first-of-day check (3.9), the run deadline (3.3), the wipe (3.10), self-removal and the step outputs (3.11), `destroy` (3.12) | D2, D3 (wipe, destroy, dry runs, and `run_dry_run_empty_clouds` and `destroy_empty_clouds`), D4 (warning), D6 (`github_api_500`), D11, D14, D15, D16 |
| 4 | `scripts/archive.sh` and `cleanup-archive`, `.github/workflows/cleanup.yml`, the workflow tests, `docs/runbooks/cleanup.md` | D6 (artefact, tamper), D9, D12; prepares D17 |

Each stage ends with `make cleanup-check` and `make lint` passing and is one commit (or more) on `wp/cleanup-core`.
If a stage's coder finds this plan wrong, they stop and report instead of improvising.

### 3.2 Files

Under `tools/cleanup/core/` (one Go module, standard library only; the `internal/` split is a suggestion, everything
else is fixed):

| Path | Stage | What |
|---|---|---|
| `go.mod` | 1 | `module github.com/andreibadescu/polycloud/tools/cleanup/core`, `go 1.27`, no `require` |
| `internal/yamlsubset/` | 1 | The strict YAML subset reader (3.6) |
| `internal/schema/` | 1 | The naming-tags profile checker in Go (3.6) |
| `internal/contracts/` | 1 | Loading and checking the contracts the core reads (3.5, 3.6) |
| `internal/marking/` | 1 | The marking check (3.7) |
| `internal/adapter/` | 2 | Discovery, running adapters, reading and checking their messages (3.4) |
| `internal/classify/` | 2 | The hourly classes (3.8) |
| `internal/report/` | 2 | The run report and `leftover.json` (3.14) |
| `internal/engine/` | 2, 3 | `run` (hourly 2, wipe, self-removal and the run deadline 3), `destroy` (3), `leftover`, `stack`, `check-inventory` (2), the failure rules (3.13); it reaches adapters through a Go interface, so its tests can use an in-memory adapter (3.15) |
| `internal/clock/`, `internal/ghapi/` | 3 | The idle clock, modes and windows; the first-of-day check (3.9) |
| `internal/cli/` | 2 | Flags, environment, exit codes (3.3) |
| `cmd/cleanup/main.go` | 2 | Calls the CLI and exits with its code; nothing else |
| `e2e/*_test.go` | 2, 3, 4 | Tests against a test build of the core and the fake adapters (3.15), and the workflow tests (3.17) |
| `testdata/fakeadapter/main.go` | 2 | The fake adapter, standard library only, importing nothing from the core (3.15) |
| `testdata/contracts/cleanup-fakea.yaml`, `cleanup-fakeb.yaml` | 2 | The fake clouds' cleanup contracts (3.15) |
| `testdata/invalid/cleanup/*.yaml`, `testdata/invalid/cleanup-semantic/*.yaml`, `testdata/invalid/records/*.json` | 1 | Invalid fixtures (3.4, 3.5) |
| `scripts/check.sh` | 1, 2 | The container script for `cleanup-check` and `cleanup-evidence` (3.16); stage 1 writes it without the `go vet ./testdata/fakeadapter` line, which stage 2 adds with the fake adapter |
| `scripts/archive.sh` | 4 | The container script for `cleanup-archive` (3.16) |

Outside it:

| Path | Stage | What |
|---|---|---|
| `contracts/inventory-record.schema.json` | 1 | The adapter messages and command line (3.4) |
| `contracts/cleanup.schema.json` | 1 | The per-cloud cleanup contract (3.5) |
| `contracts/examples/cleanup/aws.yaml` | 1 | A valid, illustrative cleanup contract (3.5) |
| `contracts/examples/cleanup/records/{record,end,delete,result,step}.json` | 1 | One valid message of each kind (3.4) |
| `make/cleanup.mk` | 1, 4 | 3.16 |
| `.github/workflows/cleanup.yml` | 4 | 3.17 |
| `docs/runbooks/cleanup.md` | 4 | 3.18 |

### 3.3 The core's command line

| Command | Run by | Does |
|---|---|---|
| `cleanup run --root R` | `cleanup.yml`, hourly and dispatched | Decides hourly or wipe from the idle clock (3.9), runs the hourly classes (3.8) or the wipe (3.10) and self-removal (3.11) in every listed cloud, reports (3.14), fails as 3.13 says |
| `cleanup run --root R --dry-run [--clouds L] [--clock T]` | Adapters' dry runs, in the deploy container | The same decisions, deleting nothing in any cloud and never entering self-removal. `--clouds` and `--clock` (a TS or the word `missing`) stand in for the two variables. Without `--dry-run` either one is a usage error (exit 2), found before any adapter is called |
| `cleanup run --root R --fail-test` | `cleanup.yml`'s `fail_test` dispatch (3.17, D17) | A dry run that always exits 1 |
| `cleanup destroy --root R --clouds L [--dry-run]` | `lab-lifecycle`'s `destroy-all` and `destroy CLOUD=`, as root on AWS and as the owner elsewhere | The wipe's order with steps 6 and 7 deleted like the others, no self-removal (3.12) |
| `cleanup leftover --root R --clouds L --session ID --out F` | `session-lifecycle`'s session end | 3.12 |
| `cleanup leftover --root R --clouds L --all --out F` | `lab-lifecycle`'s `destroy-all` proof | 3.12 |
| `cleanup stack --root R --cloud C --instance I` | `lab-lifecycle`'s reconcile (design 2.3 step 4) | 3.12 |
| `cleanup check-inventory --root R` | Adapter packages' tests | Reads one adapter's inventory output on stdin and checks it as `run` would (3.12) |

- **`--root`** is an absolute directory holding `contracts/` and `infra/modules/naming/rules.yaml`: `/work` in the
  deploy container, the unpacked archive in CI (3.17). The core reads nothing outside `--root`, and writes only `--out`
  and `$GITHUB_OUTPUT`.
- **Lists of clouds** (`--clouds`, `LAB_ACTIVE_CLOUDS`): cloud codes joined by `,`, each `^[a-z][a-z0-9]{1,11}$`
  (PROVIDER), no spaces, no duplicates; processed in sorted order. In `run`, `LAB_ACTIVE_CLOUDS` empty or unset means
  no clouds, and any other value that isn't such a list is malformed: `run` reports it and fails (3.13 row 1)
  without touching any cloud. `--clouds` holds at least one cloud: an empty or malformed value is a usage error
  (exit 2), found before any adapter call and before `--out` is written, with a stderr line that names the flag,
  never its value (3.14). So `leftover --all` and `destroy` can't pass without checking a cloud.
- **`LAB_LAST_SESSION_AT`:** a TS (naming-tags 3.5, `YYYY-MM-DDTHH:MM:SSZ`, UTC). Empty or unset means missing.
- **Other environment `run` reads:** `GITHUB_OUTPUT`, `GITHUB_TOKEN`, `GITHUB_REPOSITORY`, `GITHUB_RUN_ID`,
  `GITHUB_API_URL` (3.9, 3.11). The other commands read no environment variable of their own.
- **Time** is the real UTC clock. The binary has no time override; unit tests inject a clock, and end-to-end tests set
  the idle clock relative to the real time (3.15).
- **Run deadline** (`run` only, dry runs and `--fail-test` included): 45 minutes after the core starts, 5 minutes
  before its workflow step's limit (3.17). The core starts no adapter call whose limit (its timeout plus 10 seconds,
  3.4), and no GitHub API call (3.9) whose timeout, would end after the deadline. Such a call is reported
  `skipped: deadline`: a skipped inventory leaves that cloud without a complete inventory, so nothing is decided or
  deleted there and it isn't empty; a skipped `delete` call leaves its step's candidates in place, which stops the
  wipe at that step (3.10); a skipped first-of-day check counts as first (3.9). Self-removal starts only when the deadline leaves room for every listed cloud's `self-remove`
  (3.11). Any skipped call or postponed self-removal fails the run (3.13 row 12). The other commands run attended and
  have no deadline, only the per-call timeouts of 3.4.
- **Flags:** each at most once, in any order; anything else is a usage error. No positional arguments.
- **`leftover`** takes exactly one of `--session` and `--all`; neither or both is a usage error. The ID of
  `--session` must match `patterns.session_id` of `rules.yaml` and be a real date (3.7's key check), so
  `persistent`, an empty value and `s-20260230-01` are refused. **`stack`**'s `--cloud` must match PROVIDER and its
  `--instance` naming-tags' INSTANCE. Each of these is a usage error (exit 2), found before any adapter is called
  and before `--out` is written, and its stderr line names the flag, never its value (3.14).

**Exit codes:**

| Code | `run` | `destroy` | `leftover` | `stack` | `check-inventory` |
|---|---|---|---|---|---|
| 0 | success | every step done; with `--dry-run`, no failure of rows 1 to 3, whatever the would-delete lines and the switch | nothing left | nothing carries the stack | valid |
| 1 | the run failed (3.13) | a failure: 3.13 rows 1, 2, 3, 5 or 6 (in `destroy`, any cloud with deletion off); with `--dry-run`, rows 1 to 3 only | leftovers found | – | invalid |
| 2 | usage or setup error (flags, `--root`, the cost policy, `rules.yaml`, sites, tenants, the two schemas, `$GITHUB_OUTPUT` 3.11), one line on stderr (3.14), before any adapter call | same | same | same | same |
| 3 | – | deletions still pending: run it again (never with `--dry-run`) | – | resources carry the stack | – |
| 4 | – | – | the check couldn't complete (and nothing was found) | the check couldn't complete | – |

### 3.4 The adapter contract (`contracts/inventory-record.schema.json`)

**Discovery.** The core resolves its own path (`os.Executable`, then `filepath.EvalSymlinks`) and, for each listed
cloud `<c>`, uses `<that directory>/cleanup-<c>`, which must be a regular file (checked with `Lstat`, so a symlink is
refused) with an execute bit. Anything else fails that cloud: `no adapter cleanup-<c> next to the core`. There is no
registry: an adapter joins by being built next to the core (`make tools-build` on the Mac, the archive in CI).

**Invocation:**

| Subcommand | Arguments | stdin | stdout |
|---|---|---|---|
| `inventory` | `--root R --mode hourly\|full` | the null device | `record` lines, then one `end` with the number of records |
| `delete` | `--root R --mode hourly\|wipe\|destroy` | `delete` lines, all of one wipe step, then EOF | one `result` per request, any order, then one `end` with the number of results |
| `self-remove` | `--root R` | the null device | one `step` line per self-removal step, in order, then one `end` |

- **Modes:** `inventory --mode hourly` makes no billed API call (on AWS no `ce:` call, design 3.8); `full` lists
  everything, billed listings included. The core uses `hourly` for the hourly decision, `leftover --session` and
  `stack`, and `full` for the wipe, `destroy` and `leftover --all`. Why `hourly` for `stack`: `lab-lifecycle` runs
  it for every instance in every `create` run (design 2.3 step 4), and design 3.8 keeps `ce:` listings to wipe mode.
  An AWS state whose only remaining objects are its anomaly monitor and subscription (step 3) then counts as gone and
  is set aside; the stack's anomaly adopt lookups, which run while those two aren't in the state (design 2.7 and
  section 4), find and import them before the apply, so nothing is duplicated. `delete --mode` tells the adapter
  which run it is in: `hourly`, `wipe` (unattended, steps 1 to 5) or `destroy` (attended, steps 1 to 7).
  `self-remove` runs only in the unattended self-removal stage.
- **Exit status:** `inventory` and `self-remove` exit 0 only when complete and every step worked; `delete` exits 0
  when it answered every request, whatever the outcomes. Any other end (a non-zero exit, a timeout, an early stop or
  `exec.ErrWaitDelay`, below) discards an inventory, and makes every request without a result a failed deletion
  (`adapter stopped`); results already read stand.
- **Environment:** the core's environment minus `GITHUB_TOKEN`, `GH_TOKEN` and the runner's file-command variables
  `GITHUB_OUTPUT`, `GITHUB_ENV`, `GITHUB_PATH`, `GITHUB_STATE` and `GITHUB_STEP_SUMMARY`. So the OIDC request
  variables reach the adapters, while the job's token doesn't, and an adapter, or a library it uses, can't pick up
  the job's token or write the step outputs (`self_removal` among them), the public job summary or the later steps'
  environment by accident.
- **What the scrub doesn't stop: hostile adapter code.** Every adapter runs as the runner's own user, which has
  passwordless `sudo` on GitHub-hosted runners [G15]. Such code can still read the core's environment,
  `GITHUB_TOKEN` included, from `/proc/<core pid>/environ` [L1][L2]; append `self_removal=true` to the step's output
  file in `$RUNNER_TEMP/_runner_file_commands/` [G16], after which `disable` turns the workflow off while resources
  remain; and request OIDC tokens for any audience [G17], so act as every cloud's cleanup identity, since all three
  trust the one subject `repo:<owner>@<owner-id>/polycloud@<repo-id>:environment:cleanup` (section 2). What guards
  against it is code review and the standard-library-only rule (section 9 item 3), as with the Makefile text
  searches in skill `security`. `e2e.TestAdapterEnvironment` proves the scrub, and nothing more.
- **Running them:** a fresh empty working directory, removed afterwards; stderr read and discarded, only its line
  count reported (3.14); stdout at most 64 MiB, each line at most 1 MiB, read with `bufio.Reader`, never
  `bufio.Scanner`'s 64 KiB limit. Each call's duration is reported (3.14).
- **Standard streams:** `Cmd.Stdin` is nil (the null device) for `inventory` and `self-remove`, and for `delete` an
  in-memory reader holding the whole batch, never `StdinPipe`, so `exec`'s own goroutine writes the requests and
  `WaitDelay` (below) ends that goroutine even if a descendant holds stdin without reading. `Cmd.Stdout` and
  `Cmd.Stderr` are writers the core supplies (an `io.Pipe` it reads with `bufio.Reader`, whose writing end it closes
  once `Wait` returns, and a line counter that accepts every write without blocking), never `StdoutPipe` or
  `StderrPipe`, which must be read to the end before `Wait` is called.
- **Early stop:** whenever the core stops reading stdout before EOF, for any reason (a line over 1 MiB, more than
  64 MiB in all, a schema or protocol error, a line after `end`), it closes its reading end with
  `PipeReader.CloseWithError` and sends SIGKILL to the group at once. `exec`'s copying goroutine then fails on its
  next write and ends [GO4][GO6], the adapter dies, and `Wait` returns, at the latest `WaitDelay` after that death
  if a descendant outside the group still holds stdin. The call is reported `failed`: an inventory
  is discarded (row 3), in `delete` every request without a result is `adapter stopped` (row 5), and a
  `self-remove` fails (row 8). The core never stops reading without both steps, so `exec` is never left blocked on
  an unread pipe.
- **Timeouts and the call limit:** 10 minutes for `inventory` and for each `delete` call, 5 minutes for
  `self-remove`, each a context given to `exec.CommandContext`. Each adapter starts in its own process group
  (`SysProcAttr.Setpgid` [GO5]), and `Cmd.Cancel` sends SIGKILL to the whole group [L3] when the timeout ends.
  `Cmd.WaitDelay` is 10 seconds, so `Wait` closes the pipes and returns even while a descendant that left the group
  still holds them [GO4], since the core reads stdout to EOF or stops as above. So every call returns within its
  **limit**: its timeout plus 10 seconds. After every call, however it ended, the core sends SIGKILL to the group
  once more, so nothing left in the group outlives the call; a descendant that left the group runs on until the job
  or container ends, but nothing waits for it. A call that reached its timeout is reported `timeout`; one whose
  `Wait` returned `exec.ErrWaitDelay` (the adapter exited, but something kept its output open) is reported
  `failed`. In `run`, no call starts whose limit would pass the run deadline (3.3).
- **What adapters must do within those limits** (3.19): an `inventory` call and each `delete` call finish within
  10 minutes, and `self-remove` within 5. `delete` starts each deletion and answers `pending` for any that hasn't
  finished, or that can't start yet because it waits on another deletion of the batch, rather than waiting; the
  next inventory then reports it as `deleting: true`, as gone, or as still there, to be sent again. `self-remove`
  never waits on an asynchronous provider operation past its 5 minutes. Why: a call that runs out is killed, every
  request it hasn't answered becomes a failed deletion (row 5) and its run emails, and a killed `self-remove` leaves
  that cloud for `destroy-all`.
- **Messages:** JSON Lines, each line one JSON object valid against `contracts/inventory-record.schema.json` under the
  naming-tags profile, decoded with `UseNumber`.

**Patterns** (anchored, no backslash, the naming-tags 3.3 subset; TS and TOKEN are naming-tags 3.5's):

```text
TYPE      ^[A-Za-z0-9][-A-Za-z0-9_.:/]{0,199}$
CODE      ^[A-Za-z0-9][-A-Za-z0-9_.:]{0,127}$
REGION    ^[a-z0-9]([-a-z0-9]{0,62}[a-z0-9])?$
PROVIDER  ^[a-z][a-z0-9]{1,11}$
ATTR      ^[a-z][a-z0-9_]{0,31}$
PAIR_KEY  ^[a-z][-a-z0-9_]{0,62}$
```

**Properties** (every object closed with `additionalProperties: false`, or a node with `propertyNames` for maps):

| Property | Rule | Meaning |
|---|---|---|
| `version` | integer, `const` 1 | |
| `kind` | enum `record`, `end`, `delete`, `result`, `step` | |
| `id` | string, `minLength` 1, `maxLength` 4096 | The provider's full identifier (ARN, Azure resource ID, Google Cloud full resource name), unique in one inventory. Any characters; never printed, only hashed (3.14) |
| `type` | TYPE | The provider's type string; the cleanup contract uses the same strings |
| `region` | REGION | `global` for objects without one |
| `scope` | enum `session`, `persistent` | Which scope of design 3.6 the object sits in, by the adapter's rule for its cloud (AWS: `persistent` only for objects tagged `session=persistent`; Azure: the `pc-az0-*` resource groups and subscription-scope objects; Google Cloud: the project's `scope` label) |
| `name` | string, `maxLength` 1024 | The object's display name |
| `created_at` | TS | When the provider created it, where the API says |
| `step` | integer 1 to 7 | The wipe step of design 2.3 the adapter assigns by what the object is: 1 session resources, 2 persistent data and exports, 3 budgets, alerts and policies, 4 the inventory resources, 5 the other identities, 6 the cleanup's own trust, 7 its own identity |
| `deleting` | boolean | A deletion is already in progress |
| `marking` | object: `source` (enum `tags`, `metadata`, `description`, `name`, `none`, required), `pairs` (map, keys PAIR_KEY, values string `maxLength` 512), `text` (string, `maxLength` 4096) | Where the lab's marking would be: provider tags or labels (`tags`; the adapter includes only keys matching PAIR_KEY and string values, so `aws:`, `goog-`, `Name` and controller keys are dropped); an Azure policy assignment's string metadata entries (`metadata`); the whole description field (`description`); the name itself, for the fallback-name types (`name`); or none (`none`). For an Azure child resource or a type without tags, the adapter lists its resource group, not the child |
| `attributes` | map, keys ATTR, values string `maxLength` 1024 | Only what the cloud's exclusions match (3.5), such as `is_default`, `path`, `role_type`, `policy_type`, `principal_id`, `email`. Never printed |
| `count` | integer, `minimum` 0 | |
| `outcome` | enum `deleted`, `absent`, `pending`, `error`, `ok` | |
| `code` | CODE | The provider's error code, never its message |

**Conditionals** (`allOf` at the root):

| If | Then |
|---|---|
| `kind` `record` | `required` `id`, `type`, `region`, `scope`, `name`, `step`, `marking`; `not` `count`, `outcome`, `code` |
| `kind` `end` | `required` `count`; `not` every other property but `version` and `kind` |
| `kind` `delete` | `required` `id`, `type`, `region`, `step`; `not` `scope`, `name`, `created_at`, `deleting`, `marking`, `attributes`, `count`, `outcome`, `code` |
| `kind` `result` | `required` `id`, `outcome`; `outcome` `enum` `deleted`, `absent`, `pending`, `error`; `not` `type`, `region`, `scope`, `name`, `created_at`, `step`, `deleting`, `marking`, `attributes`, `count` |
| `kind` `step` | `required` `name`, `outcome`; `name` `pattern` TOKEN; `outcome` `enum` `ok`, `error`; `not` `id`, `type`, `region`, `scope`, `created_at`, `step`, `deleting`, `marking`, `attributes`, `count` |
| `kind` `result` and `outcome` `error`; `kind` `step` and `outcome` `error` | `required` `code` |
| `kind` `result` and `outcome` `deleted`, `absent` or `pending` (three conditionals); `kind` `step` and `outcome` `ok` | `not` `code` |

Inside `marking`: `source` `tags` or `metadata` requires `pairs` and `not` `text`; `description` requires `text` and
`not` `pairs`; `name` and `none` `not` `pairs`, `text`. The schema's `description` states the command line above, in
two or three sentences, so the contract is in one file.

**What the core checks beyond the schema** (a failure is a protocol error, 3.13): an inventory's last line is `end`,
nothing follows it, its `count` equals the records read, and no `id` repeats; every result answers a request of that
call exactly once; `self-remove` output is `step` lines then `end`.

**Who decides what.** The adapter: what exists, its type, scope, step and marking source, the exclusion attributes,
how to delete it (dependency order within a batch included) and how to remove itself. The core: exclusions, whether
the marking is valid, the class, which step runs, whether anything is deleted, failures, emptiness and the report.

**Examples** (`contracts/examples/cleanup/records/`): one valid document of each kind, a `record` with `tags` marking.
**Invalid fixtures** (`testdata/invalid/records/`), each with its exact errors:

| Fixture | Errors |
|---|---|
| `record-without-step.json` | `(root) required step` |
| `end-with-id.json` | `(root) not id` |
| `result-error-without-code.json` | `(root) required code` |
| `result-deleted-with-code.json` | `(root) not code` |
| `step-outcome-deleted.json` | `/outcome enum` |
| `bad-type.json` (`"ec2 instance"`) | `/type pattern` |
| `tags-without-pairs.json` | `/marking required pairs` |

### 3.5 The cleanup contract (`contracts/cleanup.schema.json`)

| Property | Rule | Required | Meaning |
|---|---|---|---|
| `version` | integer, `const` 1 | yes | |
| `provider` | PROVIDER | yes | Must equal `<c>` of `contracts/cleanup-<c>.yaml` |
| `delete_enabled` | boolean | no | The switch. Absent means off (design 3.8) |
| `billable_types` | array of TYPE, `uniqueItems` | no | The types that may be deleted when unmarked; absent means none |
| `exclusions` | array of objects, below | no | |
| `refusals` | array of objects: `type` TYPE and `codes` (array of CODE, `minItems` 1, `uniqueItems`), both required | no | The error codes, per type, that mark a provider default that can't be deleted, each recorded from a fixture |

An **exclusion** has `id` (TOKEN), `kind` (enum `pre-existing`, `provider-owned`, `provider-default`) and `type`
(TYPE), all required, and matchers that must all hold: `id_pattern` and `name_pattern` (a regular expression on the
record's `id` or `name`), and one `attribute` (ATTR) with exactly one of `equals` (array of strings, `minItems` 1,
`uniqueItems`), `pattern`, or `equals_account` (enum `account_id`, `tenant_id`, `subscription_id`,
`owner_object_id`, `billing_account_id`: the value in `contracts/accounts/<c>.yaml`). Patterns are strings of 2 to
512 characters.

**Semantic checks by the core** (the profile can't express them), each error `contract cleanup-<c>.yaml: <problem>`
from this list: `provider is not <c>`; `exclusion <id>: duplicate id`; `exclusion <id>: pattern not anchored` (not
starting with `^` and ending with `$`); `exclusion <id>: pattern holds a backslash`; `exclusion <id>: pattern does not
compile`; `exclusion <id>: attribute without equals, pattern or equals_account`; `exclusion <id>: more than one of
equals, pattern and equals_account`; `exclusion <id>: equals, pattern or equals_account without attribute`;
`exclusion <id>: <key> is missing or empty in contracts/accounts/<c>.yaml`; `refusal <type>: duplicate type`. Patterns
are Go regular expressions (RE2). A missing, unreadable, schema-invalid or semantically invalid contract fails that
cloud: nothing is deleted there and the run fails (3.13).

**Example** `contracts/examples/cleanup/aws.yaml`, with a two-line header saying it is illustrative and that
`cleanup-aws` writes the real values from its fixtures: `version: 1`, `provider: aws`, `delete_enabled: false`,
`billable_types` `"ec2:instance"`, `"ec2:natgateway"`, `"ec2:volume"`, `"ec2:elastic-ip"`,
`"elasticloadbalancing:loadbalancer"`; exclusions `default-vpc` (`provider-default`, `"ec2:vpc"`, `attribute:
is_default`, `equals: ["true"]`), `service-linked-roles` (`provider-owned`, `"iam:role"`, `attribute: path`,
`equals: ["/aws-service-role/"]`), `aws-managed-policies` (`provider-owned`, `"iam:policy"`, `id_pattern:
"^arn:aws:iam::aws:policy/.+$"`), `default-event-bus` (`provider-default`, `"events:event-bus"`, `id_pattern:
"^arn:aws:events:[a-z0-9-]+:[0-9]{12}:event-bus/default$"`); refusals `"athena:workgroup"` with
`"InvalidRequestException"`. Lists are block sequences in the file and every type, code and pattern is
double-quoted (3.6).

**Invalid fixtures** (`testdata/invalid/cleanup/`, each the example with one change, and its exact errors):

| Fixture | Change | Errors |
|---|---|---|
| `refusal-without-type.yaml` | the refusal's `type` removed | `/refusals/0 required type` |
| `refusal-without-codes.yaml` | the refusal's `codes` removed | `/refusals/0 required codes` |
| `string-switch.yaml` | `delete_enabled: "false"` | `/delete_enabled type` |
| `unknown-key.yaml` | `region: us-east-1` added | `/region additionalProperties` |
| `bad-billable-type.yaml` | the first billable type `"ec2 instance"` | `/billable_types/0 pattern` |
| `bad-kind.yaml` | the first exclusion's `kind: legacy` | `/exclusions/0/kind enum` |
| `bad-code.yaml` | the code `"Invalid Request"` | `/refusals/0/codes/0 pattern` |

`testdata/invalid/cleanup-semantic/` holds one fixture per semantic problem above that a file alone can show, each
schema-valid, with its exact error. If an error differs from these tables when coded, the coder stops and reports.

### 3.6 Reading contracts

**The YAML subset reader.** Decision: one small reader for every YAML file the core reads, standard library only,
which refuses anything outside the subset. Why: as address-plan plan 3.2 says, a YAML library would bring a third-party
module and a networked download line, and full YAML has readings that differ between versions; and the files the core
reads must mean the same to yamllint (YAML 1.1) and to every other reader. Address-plan's own parser can't be reused:
it is in another module and has no sequences, which `cost-policy.yaml`, `rules.yaml` and `tag-examples.yaml` use.

- **Bytes:** at most 1 MiB, printable ASCII and LF only (no tab, CR, NUL or byte-order mark); read whole and split on
  LF. No line ends in a space, and a line of spaces is refused.
- **Lines:** empty; a comment (`^ *#`); or an entry, at an even indent: `KEY:`, `KEY: SCALAR`, `- KEY:`,
  `- KEY: SCALAR` or `- SCALAR`, optionally followed by one or more spaces and a `#` comment.
- **Structure:** the root is a mapping. `KEY:` alone opens a child at exactly 2 more spaces: a mapping (`KEY…` lines)
  or a sequence (`- …` lines). A `- KEY…` item opens a mapping whose further keys sit at the dash's indent plus 2,
  and `- KEY:` alone opens a child at the dash's indent plus 4. Items of one sequence are all scalars or all mappings.
  A key repeats in no mapping. A key with neither a scalar nor a child is refused (it would be null).
- **Keys:** `[A-Za-z_][A-Za-z0-9_-]*`, and not `y`, `n`, `yes`, `no`, `on`, `off`, `true`, `false` or `null` in any
  case (YAML 1.1 reads an `on` key as true, naming-tags 3.3).
- **Scalars:** double-quoted strings of printable characters without `"` or `\` (no escapes); `true` and `false`
  (booleans) and `null`; plain scalars starting with a letter, which are strings, unless they are one of the words
  above in another case or `y`, `n`, `yes`, `no`, `on`, `off` (refused), and which may not hold `: `, ` #`, `"`, `'`,
  `[`, `]`, `{`, `}`, `\` or a backquote, or end in `:`; plain scalars starting with a digit only as a canonical
  integer `0|[1-9][0-9]*` (an integer, at most 2^53), a CIDR-like `[0-9][0-9.]*/[0-9]+` (a string, as in
  `sites.yaml`), or digits, a space and then text holding two consecutive letters (a string, such as `30 February` in
  `tag-examples.yaml`; no YAML 1.1 or 1.2 number, boolean, null or timestamp has that form). Any other first
  character (`-`, `.`, `/`, `~`, `!`, `&`, `*`, `|`, `>`, `%`, `@`, `?`, `'`, `,`, `[`, `{`) is refused: such values
  are double-quoted (naming-tags 3.3).
- **Errors:** the first offending line only, with its line, its column and a kind from a fixed list (`byte 0x..`,
  `tab`, `carriage return`, `trailing space`, `odd indent`, `unexpected indent`, `not a key`, `not a scalar`,
  `duplicate key (first on line N)`, `empty value`, `child under a scalar`, `mixed sequence`, `reserved word <w>`),
  never text from the line apart from a reserved word.
- **Tree:** mappings (keys in file order), sequences, strings, integers, booleans and null, with line numbers; turned
  into the generic values (`map[string]any`, `[]any`, `string`, integer, `bool`, `nil`) the profile checker reads.

The reader must accept, as they are committed, `contracts/cost-policy.yaml`, `sites.yaml`, `tenants.yaml`,
`tag-examples.yaml`, every file under `contracts/examples/` (runs, accounts, stacks, cleanup) and
`infra/modules/naming/rules.yaml`, and every fixture under `infra/modules/naming/testdata/invalid/`. If one of them
doesn't parse, the coder stops and reports.

**The profile checker.** A Go implementation of naming-tags plan 3.4: the same keywords, the same refusal of any
schema outside the profile, the same depth limit of four levels, and the same error strings, de-duplicated and sorted
in byte order. Its tests run it on naming-tags' own corpus, so the Go and Terraform checkers are shown to agree:
`contracts/run.schema.json`, `accounts.schema.json` and `stack.schema.json`, every example under
`contracts/examples/{runs,accounts,stacks}/` (no errors), and every fixture under
`infra/modules/naming/testdata/invalid/` with the exact errors of naming-tags plan 3.6's table; plus both schemas of
this package, their examples and invalid fixtures, and one case per profile refusal (`schema <pointer> <keyword>`).

**What the core reads, and checks** (a problem is a setup error, exit 2; all of it but the per-cloud files is read
and checked before any adapter call):

- `contracts/cost-policy.yaml`: `idle.period_days` an integer of at least 1, `idle.warning_hours` an integer from 0 to
  less than the period in hours, `cleanup.grace_period_hours` an integer of at least 0;
- `infra/modules/naming/rules.yaml`: `patterns` `tag_value`, `session_id`, `expires`, `token`, `qualifier`, `index`,
  each compiling; `tag_keys` exactly `project`, `session`, `site`, `tenant`, `package`, `stack`, `expires`, in that
  order (the description encoding depends on it); `description_prefix`; `limits.tag_value`;
- `contracts/sites.yaml`: every site code with its `provider` and `slot`; `contracts/tenants.yaml`: every tenant
  code;
- `contracts/cleanup.schema.json` and `contracts/inventory-record.schema.json`, each checked against the profile;
- per cloud, `contracts/cleanup-<c>.yaml` (3.5), and `contracts/accounts/<c>.yaml` only when an exclusion names an
  identifier. A per-cloud problem fails that cloud, not the run's setup.

`contracts.TestCommittedSetup` loads the committed files of this list, the per-cloud ones excepted, from the
repository root (found as the harness of 3.15 finds it) exactly as `run`'s setup does, and expects no error; on a
broken file it fails with the error text `run` would print. So `make cleanup-check` catches and reproduces a setup
error (3.18, 3.19).

### 3.7 The marking check

Decision 0003's "one parser" for the cleanup, tested against `contracts/tag-examples.yaml` (decision 0007: each tool
keeps its own copy, and the examples keep them consistent). A record is **lab-marked** when its marking is valid:

- **`tags` and `metadata`:** the seven keys are present, each value passes its key check, and the set passes the set
  check. Every other key is ignored (naming-tags 3.11).
- **`description`:** the text matches, in full, `^` + `description_prefix` + the seven keys in `tag_keys` order, each
  as `<key>=([a-z0-9-]+)`, joined by single spaces, + `$`, built at load time with the prefix quoted; then the same
  checks.
- **`name`:** the name decodes as the fallback form `pc-<site>-<stack>-<qualifier>` (naming-tags 3.10): the site ends
  at the first hyphen after `pc-` and is a code in `sites.yaml`; the qualifier is what follows the last hyphen, matches
  `patterns.qualifier` and isn't an `index`; the stack between them is a `token`. Such an object is lab-marked as
  persistent: `session=persistent`, `expires=idle`, its site, and the stack `<site>-<stack>`. Why persistent: the
  fallback name exists only for subscription- and billing-scope budgets and exports, which design 3.4 puts in baseline
  stacks, and the name carries no expiry, so only the wipe removes them.
- **`none`:** unmarked.

**Key checks** (naming-tags 3.12's tag probes, for the seven keys only): every value matches `patterns.tag_value` and
is at most `limits.tag_value` long; `project` is `polycloud`; `session` is `persistent` or a `session_id` that is a
real date; `site` is a code in `sites.yaml`; `tenant` a code in `tenants.yaml`; `package` a `token`; `stack` a
`token` starting with a site code from `sites.yaml` and `-`, or with `k8s-`; `expires` is `idle` or an `expires`
value that is a real date and time. **Set check:** `stack` starts with `<the site value>-` or `k8s-`, and `session`
is `persistent` exactly when `expires` is `idle`. A record whose marking fails any check is **unmarked**, which is how
a malformed expiry is treated (D1).

**Tests against `tag-examples.yaml`:** every `tags` entry for the seven keys gives the expected per-key result; an
entry for another key (`Name`, `scope`, `name`, `cost-center`), added to an otherwise valid set, leaves it lab-marked,
which shows other keys are ignored; every `descriptions` and `metadata` entry gives its expected result (metadata
`null` values ignored); every `fallback_names` entry gives its result, and each valid one decodes to its `site` and
`stack`. The `names` section is `plan-check`'s and isn't used.

### 3.8 The hourly classes

For each record, the first match wins (design 3.8):

| Order | Condition | Class and outcome in an hourly run |
|---|---|---|
| 1 | Matches an exclusion of its cloud (3.5), whatever its marking or expiry | Class 1 `excluded`: never deleted; reported with the rule's `id` |
| 2 | Unmarked, and its type isn't in `billable_types` | Class 1 `not-lab`: never deleted; reported |
| 3 | Lab-marked with `expires=idle` (name-marked included) | Class 2 `persistent`: kept |
| 4 | Lab-marked with a `utc-` expiry at or before now | Class 3 `expired`: deleted |
| 5 | Lab-marked with a `utc-` expiry after now | `live`: kept |
| 6 | Unmarked, billable, `scope: session`, and `created_at` absent or at least the grace period before now | Class 4 `unmarked-billable`: deleted |
| 7 | Unmarked, billable, `scope: session`, created less than the grace period ago | `unmarked-billable` within grace: kept, reported |
| 8 | Unmarked, billable, `scope: persistent` | `unmarked-billable` in the persistent scope: reported; the wipe deletes it |

- **No `created_at`** counts as older than the grace period. Why: it is the cost-safe direction the design takes for a
  missing clock (section 5), and a class 4 deletion fails the run anyway, so the owner hears of it. Adapters give
  `created_at` wherever the provider's API has it (3.19).
- **Hourly deletions** are classes 3 and 4 in one `delete --mode hourly` call (all are step 1, below), skipped for a
  record with `deleting: true`.
- **Effective step,** for the wipe and `destroy`: the record's `step` when it is lab-marked with
  `session=persistent`; step 1 for everything else (session-marked records and unmarked billable ones). So a session
  resource can never wait behind the guardrails, and an adapter's step 6 or 7 counts only on a persistent lab object.

### 3.9 The idle clock, the mode and warnings

- **Clock states:** a valid TS at most 10 minutes after now (clock skew); missing (empty or unset); malformed (anything
  else, or a time more than 10 minutes ahead). Due time = clock + `idle.period_days` days.
- **Mode:** wipe when the clock is valid and now − clock exceeds the idle period, or when the clock is missing and a
  complete hourly inventory of at least one listed cloud holds a non-excluded lab-marked record ("lab resources
  exist"). Otherwise hourly. A malformed clock fails the run (3.13) and the run stays hourly. Why not wipe: design 3.8
  wipes on a clock that is old or missing, and a writer's bug that garbles the value must not wipe a lab in use; the
  failure emails every hour until it is fixed. With a valid clock and a wipe due, the first inventory is already
  `full`; with a missing clock, an `hourly` inventory decides, and a wipe then lists again in `full` mode.
- **Warning window:** due − `idle.warning_hours` ≤ now < due. In it, the run that is the first of the UTC day in the
  window fails, with `idle wipe due at <due>: start a session or run make create-all before then` (D4).
- **Overdue wipe:** the clock is valid, now ≥ due + `idle.warning_hours`, and a listed cloud isn't empty in this run
  (3.10). Then the first run of the UTC day since that moment fails (3.13 row 13). Why: a `pending` result or
  `deleting: true` never fails a run, so a deletion that never finishes would otherwise keep the wipe retrying every
  hour with no email, breaking design 3.8's "within the idle period plus one run" in silence; a healthy wipe has
  self-removed long before. With a missing clock there is no due time, so this check can't apply; the next one
  covers that case.
- **Missing-clock wipe:** the mode is wipe because the clock is missing. Then every run fails (3.13 row 14), as row
  7 does for a malformed clock, with no GitHub API call. The emails stop once the wipe self-removes and the workflow
  is disabled, or once `make create-all` writes the clock again. Why: rows 9 and 13 need a due time, so this row is
  the only alert for such a wipe, the unexpected wipe behind design section 5's risk "the idle logic misfires". Why
  every run, not the first of the UTC day: the clock can go missing at any hour, and a run that failed earlier that
  day for another reason (row 3 or 4, a setup error) would count as that day's email. Then the run that starts the
  wipe, and every later one that day, would pass, and a wipe whose deletions succeed self-removes about two runs
  later (section 9 item 4), so the whole lab could go with no email.
- **First of the day.** The job keeps no state, so it asks GitHub. With `GITHUB_TOKEN`, `GITHUB_REPOSITORY`,
  `GITHUB_RUN_ID` and `GITHUB_API_URL`, the core calls `GET /repos/{repo}/actions/runs/{run_id}` (its own
  `created_at` and `head_branch`), then `GET /repos/{repo}/actions/workflows/cleanup.yml/runs?branch=<head_branch>&
  created=>=<earliest since>&per_page=100` [G1], once, and decides each daily condition from that list.
- **Which runs count:** the run is first for a condition when no other run listed has `status` `completed` and
  `conclusion` `failure` and was created at or after that condition's `since` and before this run (the core filters
  the list itself). Only failed runs count, because only they emailed: a run cancelled by hand or by a job timeout,
  or a pending run the concurrency group replaced [G4], sent nothing, so it can't stand in for that day's email.
- **`since`:** for the warning (row 9), the later of 00:00 UTC today and the window's start; for an overdue wipe
  (row 13), the later of 00:00 UTC today and due + `idle.warning_hours`; for listed refusals (row 10), 00:00 UTC
  today, as design 3.8 words it ("the first run of each UTC day"). So the emails of rows 9 and 13 come as soon as
  their condition starts, and at most once a UTC day. Row 10's comes at most once a UTC day, and not on a day when an
  earlier run failed for another reason; that is acceptable because a listed refusal blocks nothing (section 9 item
  7).
- **Where the token goes:** the calls are made only when a daily condition holds, each with a 30-second timeout and
  a 5 MiB response limit, through the core's own `http.Client`, with no proxy (`Transport.Proxy` nil) and no
  redirect followed (a redirect is an error). Requests are made, carrying the token, only when `GITHUB_API_URL` is
  exactly `https://api.github.com`, or exactly `http://127.0.0.1:<port>` with `<port>` matching
  `^[1-9][0-9]{0,4}$` and at most 65535 (the tests' fake). For any other value, such as `http://localhost:<port>`
  or either form with a trailing `/` or a path, the core makes no request at all.
- **When the check can't be made** (no token, another URL, an error, an answer other than 200, a response over the
  limit, or a call skipped for the run deadline), the run counts as first and fails: an extra email is the safe
  side. A run that failed for another reason, even before it read the clock, still emailed; for rows 9 and 13 it
  did so while the condition held, since their `since` is the moment the condition started.

### 3.10 The wipe

In a wipe run, for each listed cloud whose inventory and contract are good:

1. **Candidates:** every record not in class 1, with its effective step (3.8). Steps 6 and 7 are never sent to
   `delete` in a `run`; they wait for self-removal (3.11).
2. **Steps in order,** 1 to 5: send the step's candidates without `deleting: true` in one `delete --mode wipe` call.
   Each result is: `deleted` or `absent`, gone; `pending`, still there; `error` on an **unmarked** record whose code is
   listed in the contract's `refusals` for its type, class 1 `refused` for this run only (reported, never counted
   against empty, a daily failure); any other `error`, a failed deletion, lab-marked records always (D16).
3. **Stop at the first step that still holds anything** after its call (a `pending` result, a record with
   `deleting: true`, or a failed deletion): later steps wait for a later run. Why: design 2.3's order and "guardrails
   stay until everything billable is gone", while a run whose deletions all succeed still wipes steps 1 to 5 at once.
4. **Deletion off** (`delete_enabled` false or absent) or `--dry-run`: no `delete` or `self-remove` call; every
   candidate is printed as `would delete step <n> …` in step order. In a wipe, a cloud with deletion off that holds
   any candidate fails every run that isn't a dry run (3.13 row 6), because the wipe can't finish there.

A cloud is **empty** in a run when its inventory was complete, its contract valid, deletion on and not a dry run, it
had no record with `deleting: true`, no call of its was skipped for the run deadline (3.3), and every candidate at
steps 1 to 5 ended the run as class 1 `refused`, with no `deleted`, `absent` or `pending` result and no failed
deletion in that cloud. What is left is then only class 1 and the cleanup identities and trusts (steps 6 and 7). Why
"deleted nothing": the stage must start in a run that has *found* every cloud empty (design 3.8), and a fresh
inventory, not an adapter's report of success, is what finds it. So a wipe whose deletions all succeed self-removes
one run later.

### 3.11 The self-removal stage and the step outputs

- **Entry:** only in a `run` in wipe mode, not dry, with at least one listed cloud, when every listed cloud is empty
  (3.10). With one cloud not empty, no cloud self-removes (D11).
- **Time for it:** the core enters only when the time left before the run deadline (3.3) is at least 5 minutes
  10 seconds, the `self-remove` limit (3.4), times the number of listed clouds. Otherwise it doesn't write
  `self_removal=true` or call `self-remove`, reports `self-removal postponed: deadline`, and fails (row 12). The next
  run takes fresh inventories, finds the same clouds empty, and tries again. This is safe because nothing has been
  removed yet, and it means that once `self_removal=true` is written, every `self-remove` ends before the deadline,
  5 minutes before the step's limit, so the step isn't killed in the middle of the stage.
- **First,** the core writes `self_removal=true` to `$GITHUB_OUTPUT`, before any adapter call, so the workflow's
  final job disables the workflow even if a step or the core itself then fails (design 3.8). It is the only
  `self_removal` line the core ever writes; no run writes `self_removal=false`. An output never written reads as an
  empty string [G14], which isn't `'true'`, so `disable`'s condition (3.17) holds only after this write, and no rule
  for a repeated name is relied on. If the write fails, no `self-remove` is called and the run fails with
  `self-removal failed <c>` for every listed cloud (row 8); nothing has been removed, so the next run tries again.
- **Then,** for every listed cloud in sorted order, `self-remove`, continuing after a failure. Each step is reported.
  If any step, call or protocol check fails, the run fails once (3.13) and that cloud is left for `destroy-all`.
- The job keeps no state, and the disabled workflow schedules no later run (3.17).
- `--fail-test` writes `fail_test=true` to `$GITHUB_OUTPUT`, its only line there. Before any adapter call, `run`
  checks that `$GITHUB_OUTPUT`, when set, is an existing regular file (otherwise a setup error, exit 2), and writes
  nothing to it until one of those two lines; lines are appended as `name=value`.

### 3.12 `destroy`, `leftover`, `stack` and `check-inventory`

- **`destroy`** (REPO-8): a `full` inventory of each cloud in `--clouds`, then the wipe's steps of 3.10 with 1 to 7
  all sent to `delete --mode destroy`, the same stop-at-first-blocking-step rule, the same refusal rule, and the same
  switch: a cloud with deletion off deletes nothing and fails. No self-removal and no `$GITHUB_OUTPUT`. Exit 0 when
  every step's candidates were deleted, absent or refused with a listed code; 3 when something is pending or still
  deleting and there was no failure, so `lab-lifecycle` calls it again; 1 on any failure. `lab-lifecycle` then proves
  the accounts empty with `leftover --all` (design 3.8).
- **`destroy --dry-run`:** the same inventories and decisions, no `delete` call, every candidate printed as
  `would delete step <n> …` (3.10 step 4). Row 6 doesn't apply, as for any dry run (3.13), so a cloud with deletion
  off or absent passes; that is the dry run the runbook has before the switch is turned on (3.18). Exit 1 only on
  rows 1 to 3 (no adapter, a contract invalid, an inventory failed), otherwise 0; never 3, since nothing was sent.
- **`leftover --session ID`** (the ID checked as 3.3 says): an `hourly` inventory of each cloud in `--clouds`, in
  every region the adapter lists. It reports every non-excluded record lab-marked with `session=ID`, and every
  unmarked, non-excluded record of a billable type, and fails (exit 1) if there is any. Region plays no part (D8).
- **`leftover --all`:** a `full` inventory. It reports every non-excluded lab-marked record and fails if there is any;
  it reports every unmarked non-excluded record too, billable or not, and never fails on one (D13).
- **Both write `--out`** (`leftover.json`, 3.14), creating it through a temporary file in the same directory and a
  rename. A cloud without an adapter, a failed inventory or an invalid contract makes the check incomplete: exit 4
  unless leftovers were found elsewhere (exit 1).
- **`stack --cloud C --instance I`** (I matches naming-tags' INSTANCE): an `hourly` inventory of C (3.4, no billed
  call), counting the
  non-excluded lab-marked records whose `stack` is I (the decoded `<site>-<stack>` for name-marked ones). Exit 0 for
  none, 3 for some, 4 if incomplete. `lab-lifecycle` uses it to decide whether a state's resources are all gone
  (design 2.3 step 4).
- **`check-inventory`:** reads an inventory from stdin as `run` would (schema, protocol checks of 3.4, marking
  decoded) and prints each problem as `line <n>: <error>` with the profile's error strings, never values. Exit 0 when
  valid. Adapter packages' tests build the core into their own temporary directory with
  `go build -trimpath -o <test temp dir>/cleanup ./cmd/cleanup`, run with its working directory set to
  `tools/cleanup/core` under the repository root, which they find as the harness of 3.15 does, and with `check.sh`'s
  Go settings (`GOPROXY=off`, `GOWORK=off`, `GOFLAGS='-mod=readonly -buildvcs=false'`) in its environment. Nothing
  is written under `/work`, which is read-only in every container. They then pipe their fixtures' output through it,
  which proves their done-when "records validate against the schema".

### 3.13 When a run fails

A `run` exits 1 when any of these holds; the report's last line lists every reason that applied, by its phrase:

| # | Reason | Phrase | How often |
|---|---|---|---|
| 1 | `LAB_ACTIVE_CLOUDS` malformed, or a listed cloud has no adapter (D7) | `cloud list malformed`; `no adapter <c>` | every run |
| 2 | A listed cloud's contract missing or invalid (3.5) | `contract invalid <c>` | every run |
| 3 | An inventory failed: non-zero exit, timeout, output over its limits or left open (3.4), a protocol or schema error | `inventory failed <c>` | every run |
| 4 | A deletion request for a class 3 or 4 record got `deleted`, `absent` or `pending` (design 3.8: "a teardown missed it"); its failures fall under rows 5 and 10 | `teardown missed <c>` | every run that finds one |
| 5 | A failed deletion (3.10 step 2), on any record, lab-marked or unmarked with an unlisted code, including requests left unanswered | `deletion failed <c>` | every run |
| 6 | A wipe is due and a cloud with deletion off still holds candidates (in `destroy`: any cloud with deletion off) | `deletion off <c>` | every run |
| 7 | The idle clock is malformed | `idle clock malformed` | every run |
| 8 | A self-removal step or call failed, or `self_removal=true` couldn't be written (3.11) | `self-removal failed <c>` | that run |
| 9 | The warning window (3.9) | `idle wipe due at <due>: start a session or run make create-all before then` | the first run of the UTC day in the window |
| 10 | An unmarked record refused with a code its contract lists for its type | `listed refusal <c>` | the first run of the UTC day |
| 11 | `--fail-test` | `failure test` | always |
| 12 | The run deadline (3.3): a call skipped, or self-removal postponed (3.11) | `deadline reached` | every run it happens |
| 13 | An overdue wipe (3.9): a listed cloud still not empty at due + `idle.warning_hours` or later | `wipe overdue <c>` | the first run of the UTC day since that moment |
| 14 | A missing-clock wipe (3.9): the mode is wipe because the clock is missing | `idle clock missing: wiping` | every run |

- **The result line** is `cleanup: result success`, or `cleanup: result failure: ` followed by the phrases joined by
  `; `, in row order, and within a row one phrase per cloud in sorted order. `<c>` is a cloud code, printed only after
  it has passed PROVIDER; `<due>` is a TS. No other text goes into the line. `destroy` uses the same line and phrases.
- `run --dry-run` fails only on rows 1 to 3, 7, 9, 11, 12 and 14, and `destroy --dry-run` only on rows 1 to 3
  (3.12), since a dry run deletes nothing; row 6 applies to neither. Exclusions,
  `not-lab` objects and unmarked billable objects that are only reported never fail a run (D14).
- Rows 12 to 14 add to design 3.8's failure list (section 9).

### 3.14 The report and the public-log rule

Actions logs of a public repository are public (design 3.8, 0008), so the report, on stdout, holds only:

- **One header line:** the command, the time, the idle clock (`<TS>`, `missing`, `malformed`), the due time and the
  mode.
- **Per cloud:** a mode line (`cloud <c>: mode <hourly|wipe|destroy|leftover|stack>, deletion <on|off>[, dry run]`);
  the inventory's state and record count; one line per deletion, `delete step <n> <type> <region> <lab
  label|hash> <outcome>[ <code>]`, or per would-be deletion, `would delete step <n> <type> <region> <lab
  label|hash>`; one line per class 1 object and per reported unmarked billable object (`kept <excluded
  <rule>|not-lab|refused <code>|unmarked-billable <within grace|persistent scope>> <type> <region> <hash>`); counts
  per class, type and region; `adapter wrote <n> stderr lines, not shown` when it wrote any; one line per adapter
  call, `call <inventory|delete|self-remove>[ <mode>][ step <n>] <ok|failed|timeout|skipped: deadline>
  <seconds>s`, so a run nearing its deadline can be diagnosed; `empty` or `not empty: <n> objects at step <s>`;
  self-removal steps by name, with `ok` or the error code, or `self-removal postponed: deadline` (3.11).
- **The result line** of 3.13, last.
- **stderr** follows the same rule. The core writes nothing there but usage and setup errors (exit 2), each one line
  `cleanup: <error>` built only from fixed texts, flag names, paths relative to `--root`, line and column numbers, the
  YAML reader's error kinds (3.6) and the profile's error strings. Never a flag's value, an environment value, file
  content, or a Go error's text: errors from `strconv`, `time`, `os` and `encoding/json` are mapped to fixed kinds
  (`not a TS`, `cannot read`, `not JSON`) before printing.
- **A lab label** is `<name> site <site> expires <expires>`, where the name is printed only when it matches
  `^pc[-a-z0-9]{0,126}[a-z0-9]$`, the naming scheme's form, and `name withheld <hash>` otherwise. Why: a controller
  may name a lab resource after its address (Karpenter's `ip-10-…` nodes), and the rule prints no addresses.
- **A hash** is `h:` and the first 12 hexadecimal characters of SHA-256 over `<cloud>`, LF and the `id`.

Never printed, on either stream: any `id`, the name of anything that isn't lab-marked, `attributes`, marking pairs or
text, adapter stderr, malformed message text, the GitHub API's responses, the value of a malformed variable or flag.
Codes, types and regions are printed only after their schema patterns have passed. Account identifiers aren't secret
[S35], but the report has no reason to print them.

**`leftover.json`** (committed with the run's evidence, so the same rule): `version` 1, `kind` `leftover`,
`session` (the ID, or absent with `--all`), `all` (boolean), `checked_at` (TS), `result` (`clean`, `leftovers` or
`incomplete`), and `clouds`, each with `provider`, `inventory` (`complete` or `failed`), `lab` (type, region, the
printable name or `null`, its hash, site, session, expires), `unmarked` (type, region, hash, `billable`) and `counts`
(class, type, region, count). It has no schema: it is evidence for people, and the exit code is what tools read.

### 3.15 The fake adapter and the test harness

**`testdata/fakeadapter/main.go`** (package `main`, standard library only, importing nothing from the core, so it is
an independent implementation of the contract, which the tests then exercise):

- Its cloud is its executable's name without `cleanup-`. It keeps its state in `$FAKE_CLEANUP_DIR/<cloud>.json`:
  the records (whole `record` documents, printed as stored, so a test can store a schema-invalid one), `refuse`
  (id → code), `pending` (ids), `stuck` (ids), `self_steps` (names), `fail_step` (a name or empty), and test
  switches `inventory_fail` (boolean), `no_end` (boolean), `bad_line` (a string printed as a line before the
  records, or empty) and `stderr` (lines to write to stderr, such as a fake API error message holding an address).
- **Environment record:** on every subcommand, before anything else, it appends to `$FAKE_CLEANUP_DIR/<cloud>.env`
  one line `<subcommand> <name>` for each variable of this fixed list that is present in its environment, names
  only, never values: `GITHUB_TOKEN`, `GH_TOKEN`, `GITHUB_OUTPUT`, `GITHUB_ENV`, `GITHUB_PATH`, `GITHUB_STATE`,
  `GITHUB_STEP_SUMMARY`, `ACTIONS_ID_TOKEN_REQUEST_URL`, `ACTIONS_ID_TOKEN_REQUEST_TOKEN`. The call logs stay as
  they are.
- **`inventory`** appends `inventory <mode>` to `$FAKE_CLEANUP_DIR/<cloud>.calls`; first removes the records that an
  earlier `pending` answer moved to the state's `finishing` list (their deletion has finished); prints the records
  and `end`.
- **`delete`** reads the requests, appends `delete <mode> <step> <id>` per request; answers `error` with the code for
  ids in `refuse`; for ids in `pending`, answers `pending`, sets the record's `deleting: true` and moves the id from
  `pending` to `finishing`; for ids in `stuck`, answers `pending` and sets `deleting: true`, and the record never
  finishes; otherwise removes the record and answers `deleted`; saves the state.
- **`self-remove`** appends `self-remove`, prints a `step` per `self_steps` name, `error` with code `FakeFailure` for
  `fail_step` and `ok` for the others, removes the step 6 and 7 records when all were `ok`, and exits 1 after a
  failure.
- **Hangs and floods** (for `adapter.TestCallTimeout`): the state's `hang` maps a subcommand to `self`, `child`,
  `detached` or `detached_unread`. With the first three, that subcommand reads its input, prints at most its first
  output line (a record, a result or a step) unbuffered, and then, instead of finishing: with `self`, sleeps; with
  `child`, starts a copy of itself as `cleanup-<cloud> hold`, which inherits stdin, stdout and stderr and stays in
  the process group, then sleeps; with `detached`, the same, with the copy in a new session
  (`SysProcAttr.Setsid`), outside the group. With `detached_unread`, it starts the detached copy at once, before
  reading any input, and sleeps, so neither process reads stdin. `leave_child` (a subcommand name, or empty): that
  subcommand finishes normally, starts a detached copy, and exits 0. `big_line` (a subcommand name, or empty): that
  subcommand prints one line of 1 MiB and 1 byte, then valid records with no `end` until it is killed. `flood` (a
  subcommand name, or empty): after `bad_line`, if set, valid records with no `end` until it is killed. `hold`
  writes its PID to `$FAKE_CLEANUP_DIR/<cloud>.hold`, logs no call and sleeps; every sleep here ends after
  2 minutes, and the test kills the recorded PID when it ends, so nothing outlives the test for long.

**The harness** (`e2e/harness_test.go`):

- Builds, once per test binary, the core (`go build -trimpath -o <tmp>/bin/cleanup ./cmd/cleanup` from the module
  directory) and the fake adapter twice, as `<tmp>/bin/cleanup-fakea` and `<tmp>/bin/cleanup-fakeb`, offline
  (`GOPROXY=off`), with output only in temporary directories.
- Makes a root per test: copies of the committed `contracts/cost-policy.yaml`, `sites.yaml`, `tenants.yaml`, the two
  schemas and `infra/modules/naming/rules.yaml`, found under the repository root: the nearest ancestor of the test's
  working directory that holds `contracts/cost-policy.yaml`, `infra/modules/naming/rules.yaml` and
  `tools/cleanup/core/go.mod`. Plus the fixture `testdata/contracts/cleanup-fake{a,b}.yaml`, adjusted per test
  (switch on, off or absent; refusals). Times are computed from those files' values, so the tests follow the cost
  policy.
- Fake types, on real site codes: `fake:vm` and `fake:disk` (billable), `fake:export` (step 2), `fake:budget`
  (step 3, name-marked, the fallback-name type), `fake:index` (step 4), `fake:user` (step 5), `fake:trust` (step 6),
  `fake:identity` (step 7), `fake:role` (non-billable, listed by no rule) and `fake:service-role` (excluded by the
  contract's `provider-owned` rule on the attribute `path`).
- Runs the core with a controlled environment (`FAKE_CLEANUP_DIR`, `LAB_LAST_SESSION_AT` set relative to the real
  time, `LAB_ACTIVE_CLOUDS`, `GITHUB_OUTPUT` to a temporary file, and, for daily conditions, `GITHUB_TOKEN`,
  `GITHUB_REPOSITORY`, `GITHUB_RUN_ID` and `GITHUB_API_URL` pointing at an `httptest` server on 127.0.0.1). The fake
  GitHub API serves the two endpoints of 3.9 with the runs each test sets, each with `created_at`, `status` and
  `conclusion`; can instead answer 500 with a body the test sets; and records every request it receives, with
  whether it carried `Authorization`. The harness returns the exit code, stdout, stderr, the call logs, the `.env`
  records, the fake state, the outputs file and the fake API's requests.
- Unless a test says otherwise, `LAB_LAST_SESSION_AT` is now − 1 hour in hourly tests and now − `idle.period_days`
  days − 1 hour in wipe tests, so none of rows 9, 13 and 14 applies.
- Unit tests inject a clock and run the classes, the clock rules, the first-of-day check and the adapter runner
  (timeouts and `WaitDelay` set short, and the 64 MiB output cap set small, through an internal option the command
  line doesn't expose) without binaries, except `adapter.TestCallTimeout`, which needs real processes: it builds the
  fake adapter as the harness does, into its own temporary directory, and sets those values through that option.
  Engine tests also set the run deadline through that option and use an in-memory adapter whose calls advance the
  injected clock by set amounts, so the deadline rules of 3.3 and 3.11 are tested without waiting.

### 3.16 `make/cleanup.mk` and the container scripts

Follows the fragment and lexical rules of the `Makefile` header and dev-images plan 3.7 and 3.14: recipe lines only
run `$(CONTAINER_CLI) run` with flags from the allowlist, the worktree read-only, `--network none`, no volume and no
`--env`; nothing from the repository on the host command line. The fragment is read before `containers.mk` (sorted
order), so `RO_RUN`, `GO_IMAGE`, `ARCHS`, `ARCH_FLAG.*` and `POLYCLOUD_GO_IMAGE` appear only in recipes and in
recursively expanded (`=`) variables, which are expanded once every fragment has been read.

| Target | Line |
|---|---|
| `cleanup-check` | `$(CONTAINER_CLI) run $(RO_RUN) --network none --cpus 2 --memory 2G $(GO_IMAGE) sh tools/cleanup/core/scripts/check.sh check` |
| `cleanup-evidence` | the same with `evidence` |
| `cleanup-archive` | `$(CONTAINER_CLI) run $(RO_RUN) --network none --cpus 2 --memory 2G $(ARCH_FLAG.$(CLEANUP_ARCH)) $(CLEANUP_GO_IMAGE) sh tools/cleanup/core/scripts/archive.sh` |

```make
CLEANUP_GO_IMAGE = $(if $(and $(strip $(POLYCLOUD_GO_IMAGE)),$(filter file,$(origin POLYCLOUD_GO_IMAGE))),$(POLYCLOUD_GO_IMAGE),$(error cleanup-archive builds binaries that run with credentials, so it uses POLYCLOUD_GO_IMAGE from containers/images.lock only))
CLEANUP_ARCH = $(if $(filter 1,$(words $(ARCHS))),$(ARCHS),$(error cleanup-archive builds one architecture: set ARCHS to arm64 or amd64))
```

(`and` exists in make 3.81 [M1].) Why `POLYCLOUD_GO_IMAGE` with `origin` `file`: dev-images plan 3.14's rule for a
build whose output runs with credentials, since `:local` tags are shared by every worktree. Why no volume: the same
rule, and Go doesn't re-verify a build cache tests wrote. `HELP.cleanup-check`, `HELP.cleanup-evidence` and
`HELP.cleanup-archive` document the three; all are `.PHONY`.

**`scripts/check.sh <check|evidence>`** (as address-plan's): `set -eu`; `cd /work/tools/cleanup/core`;
`GOPROXY=off`, `GOWORK=off`, `GOFLAGS='-mod=readonly -buildvcs=false'`. `check`: `gofmt -l .` must print nothing
(it walks `testdata/` too), then `go vet ./...` and `go vet ./testdata/fakeadapter`, then `go test -count=1 ./...`.
`evidence`: `go test -count=1 -v ./...`. Nothing is written under `/work`. The fake adapter's `go vet` line arrives
in stage 2, with `testdata/fakeadapter/` (3.2): in stage 1 the directory doesn't exist yet and `go vet` would fail
on it. The line is never made conditional on the directory existing, so a deleted fake adapter fails the check.

**`scripts/archive.sh`** writes the archive, and only the archive, to stdout:

1. `set -eu`; send the script's own stdout to stderr and keep the original on another descriptor, so only `tar`
   writes there; the same Go settings as `check.sh`.
2. Build the core to `<tmp>/bin/cleanup`, and for each directory `tools/cleanup/<c>/` other than `core`, in sorted
   order, whose name matches PROVIDER and which holds `go.mod` and `cmd/cleanup-<c>/`, the adapter to
   `<tmp>/bin/cleanup-<c>`. A directory there without both fails the script. Every build uses
   `go build -trimpath -ldflags=-buildid= -o …`.
3. Copy every regular file under `contracts/` except `contracts/examples/`, and `infra/modules/naming/rules.yaml`,
   to the same relative paths under `<tmp>`; then set the binaries to mode 0755, the other files to 0644 and the
   directories to 0755, so the archive doesn't depend on the umask.
4. `tar --create --file=- --directory=<tmp> --sort=name --mtime=@0 --owner=0 --group=0 --numeric-owner --format=gnu
   bin contracts infra`, so two builds of the same commit give the same bytes [T1].

### 3.17 `.github/workflows/cleanup.yml`

- **Triggers:** `schedule` with one cron, `17 * * * *` (off the top of the hour, when GitHub's queue is busiest and
  schedules are most often delayed [S12]); `workflow_dispatch` with one input, `fail_test` (boolean, default false).
  Nothing else: no `push` or `pull_request` run would then share the concurrency group or count as a cleanup run.
- **Top level:** `permissions: {}`; `concurrency` with `group: cleanup` and `cancel-in-progress: false`, written as
  a block mapping (the workflow test reads it by indentation), one group for every run on every ref, so a dispatched
  and a scheduled run never overlap and a newer pending run replaces an older pending one [G4] (D12, design 2.3
  step 4); `defaults.run.shell: bash`.
- **Values reach scripts through `env:`,** never as `${{ … }}` inside a `run:` block (as `images.yml`).
- **Timeouts:** every job and every step has `timeout-minutes` (values in section 4). In each job the steps'
  timeouts add up to at most the job's minus 3 minutes, counting `cleanup` and `failtest` once, since their `if:`
  conditions exclude each other. Why: a step that reaches its limit is killed and fails, so the job and the run end
  `failure` and GitHub emails; a job that reaches its own limit is cancelled, and a cancelled run sends no email under
  the owner's "only failed workflows" setting [G10][G11][G12]. So a hang always meets a step's limit first; the
  3 minutes cover the runner's setup and the delay before it acts on a limit.
- **`build`** (`ubuntu-24.04`, 25 minutes, `permissions: { contents: read }`, no environment): `actions/checkout`
  with `persist-credentials: false` (5 minutes); then step `archive` (12 minutes): `make -s cleanup-archive
  CONTAINER_CLI=docker > "$RUNNER_TEMP/cleanup.tar"` (ARCHS follows `RUNNER_ARCH`); then step `pack` (2 minutes):
  checks that `tar -tf` lists `bin/cleanup` (so nothing else reached stdout), computes the SHA-256, checks it is 64
  hexadecimal characters and writes `sha256=<digest>`, which the job's `outputs` passes on; then
  `actions/upload-artifact` (3 minutes) of that one file as `cleanup-binaries`, `retention-days: 1`,
  `if-no-files-found: error`.
- **`run`** (`needs: build`, `ubuntu-24.04`, 60 minutes, `environment: cleanup`, `permissions: { id-token: write,
  actions: read }`, outputs `self_removal` from step `cleanup` and `fail_test` from step `failtest`), with no
  checkout, so no repository code is in the job that holds credentials:
  1. `actions/download-artifact` (3 minutes) of `cleanup-binaries` into `$RUNNER_TEMP/archive`;
  2. **Verify and unpack** (2 minutes), with `ARCHIVE_SHA256` from the build job's output in `env:`: refuse unless it
     is 64 hexadecimal characters; compute the downloaded file's SHA-256 and refuse unless it equals it; only then
     `mkdir "$RUNNER_TEMP/cleanup"` and `tar -x -f … -C "$RUNNER_TEMP/cleanup"`. The commands sit between the comment
     lines `# verify-unpack: begin` and `# verify-unpack: end`, which the test of 3.17 extracts. A failure here skips
     every later step, so nothing runs (D6);
  3. **Clean up** (`id: cleanup`, `if: inputs.fail_test != true`, 50 minutes, the core's run deadline plus 5):
     `"$RUNNER_TEMP/cleanup/bin/cleanup" run --root "$RUNNER_TEMP/cleanup"`, with `LAB_LAST_SESSION_AT:
     ${{ vars.LAB_LAST_SESSION_AT }}`, `LAB_ACTIVE_CLOUDS: ${{ vars.LAB_ACTIVE_CLOUDS }}` and `GITHUB_TOKEN:
     ${{ github.token }}` in `env:`;
  4. **Failure test** (`id: failtest`, `if: inputs.fail_test == true`, 50 minutes): the same with `--fail-test`. The
     `inputs` context keeps booleans as booleans, and is empty in a scheduled run [G7].

  The run job executes only the built binaries: its other steps are two pinned actions that move the archive and
  the runner's own `sha256sum` and `tar`.
- **`disable`**, the final job (`needs: run`, `if: always() && needs.run.outputs.self_removal == 'true'`,
  `ubuntu-24.04`, 15 minutes, `permissions: { actions: write }`, `GH_TOKEN: ${{ github.token }}`), two steps:
  1. **Disable** (8 minutes), between the comment lines `# disable: begin` and `# disable: end`: up to 5 attempts,
     20 seconds apart (`sleep 20`), each `timeout 30 gh api --method PUT
     "repos/$GITHUB_REPOSITORY/actions/workflows/cleanup.yml/disable"` [S45]. After a failed PUT, `timeout 30 gh api
     "repos/$GITHUB_REPOSITORY/actions/workflows/cleanup.yml" --jq .state` answering `disabled_manually` [G13] also
     counts as success, since a PUT can succeed and still time out on its answer. The step exits 0 at the first
     success and 1 after the fifth failed attempt, so a transient API error is ridden out and a lasting one fails the
     run and emails (runbook, 3.18). At most 5 × 60 + 4 × 20 seconds, inside the step's 8 minutes.
  2. **Cancel pending runs** (4 minutes, `continue-on-error: true`, best effort): lists this workflow's runs with
     status `queued`, `waiting` and `pending` and cancels each [G1], every `gh` call under `timeout 30`, because
     disabling a workflow doesn't cancel its existing runs [G20]. A pending run would otherwise start after the
     identities are gone; it would only fail and email, so the step stays best effort.

  A failed job's outputs still reach dependent jobs on GitHub-hosted runners [G5][G9], and `always()` runs it after
  a failed run job (D2, D11).
- **`output-probe`** (`needs: run`, `if: always() && needs.run.outputs.fail_test == 'true'`, `permissions: {}`,
  5 minutes): one step (2 minutes), one `run:` line that prints that the failed run job's output arrived. D17's
  dispatch shows, at $0, that the mechanism `disable` relies on works.
- **Actions,** each pinned by full commit SHA with its version comment, the pins `images.yml` already uses (dev-images
  plan section 4): `actions/checkout` v7.0.1 `3d3c42e5aac5ba805825da76410c181273ba90b1`, `actions/upload-artifact`
  v7.0.2 `cf430e030ddbb5b0abf93d22962f4752f3646cd9`, `actions/download-artifact` v8.0.2
  `9000827ccba6bdab643e8b6fd33ac0654aef8333`. No other action, and no secret.

**Workflow tests** (`e2e/workflow_test.go`, in `make cleanup-check`):

- `TestVerifyUnpackStep` extracts the lines between the markers, strips the block's indentation, and runs them with
  `bash --noprofile --norc -eo pipefail` (GitHub's bash [G8]), `RUNNER_TEMP` a temporary directory holding an archive
  built like `archive.sh` builds one, whose `bin/cleanup` is a script that would create a marker file. A matching
  digest unpacks it with its execute bits; a tampered archive (one byte changed), a digest that isn't 64 hexadecimal
  characters and an empty digest each exit non-zero, leave no `$RUNNER_TEMP/cleanup` and no marker.
- `TestWorkflowInvariants` reads the file as text: every `uses:` line is `<owner>/<repo>@<40 hex>  # v<version>`;
  `upload-artifact` appears once, followed in its step by `retention-days: 1`; `id-token: write` appears once and
  `actions: write` once; there is no `secrets.`, no `pull_request`, no `push:` and no `${{` inside any `run:` block.
  Triggers and concurrency (D12): the top-level `on:` block holds, at 2 spaces, exactly `schedule` and
  `workflow_dispatch`; `schedule` holds one item, `- cron: '17 * * * *'`; `workflow_dispatch` holds only `inputs`,
  which holds only `fail_test`; and the top-level `concurrency:` block holds exactly `group: cleanup` and
  `cancel-in-progress: false`. So removing or renaming the group, or adding a trigger, fails the test. Timeouts: every job and every step has `timeout-minutes`; in each job the steps' values add up to at most the
  job's minus 3, counting `cleanup` and `failtest` once; and those two steps' values equal the core's run deadline,
  read from `internal/engine`, plus 5 minutes. The test finds each job's and each step's `timeout-minutes` by
  indentation (job keys at 4 spaces, step keys at 8) and fails if the file doesn't keep that layout.
- `TestDisableStep` extracts the lines between the `disable` markers and runs them the same way, with `PATH` holding
  a fake `gh` that answers from a list the test sets and logs its calls, and a fake `sleep` that only logs, so the
  test doesn't wait. Cases: the first PUT succeeds (exit 0, one call); two PUTs fail with the state `active`, the
  third succeeds (exit 0, two sleeps); a PUT fails and the state is `disabled_manually` (exit 0, one PUT); every PUT
  fails with the state `active` (exit 1, five PUTs, four sleeps).

### 3.18 `docs/runbooks/cleanup.md`

An operational runbook (design 3.1: use and recovery, never setup steps; decision 0013), holding:

- what the hourly job does and when it wipes; how to read a run report (mode lines, call lines with durations,
  classes, hashes);
- each phrase of 3.13's result line and what to do: a malformed cloud list (`cloud list malformed`: fix the
  repository variable to 3.3's format), a missing adapter, an invalid contract, a failed inventory, a missed
  teardown, a failed deletion, a wipe with deletion off, a malformed clock, a failed self-removal step (after which
  `make destroy CLOUD=<c>` finishes that cloud; with no `call self-remove` line in the report, `self_removal=true`
  couldn't be written, nothing was removed and the next run tries again), the warning (a session or
  `make create-all` answers it), a listed refusal, the failure test, `deadline reached` (read the call lines'
  durations; one run that ran out of time continues an hour later, while a cloud skipped run after run needs its
  slow adapter call fixed), `wipe overdue <c>` (a deletion that never finishes: find the step and the `pending`
  objects in the report, find out in that cloud what blocks their deletion, then let the next run continue, or
  finish the cloud with `make destroy CLOUD=<c>`), and `idle clock missing: wiping` (find out why
  `LAB_LAST_SESSION_AT` is missing, deleted by hand or cleared by a writer's bug; if the lab is still wanted,
  `make create-all` writes it again and the next run is hourly; letting the wipe finish instead means one email a
  run until it self-removes and the workflow is disabled; once runs have failed for
  `cleanup.max_staleness_hours`, the session gate refuses, and `make create-all` is the way back);
- **stopping the cleanup** when it deletes the wrong thing (design section 5, "the cleanup job deletes the wrong
  thing"): disable the workflow on its Actions page, then cancel every run of `cleanup.yml` that hasn't completed,
  the queued, waiting and pending ones first and the one in progress last, and check that the Actions page lists
  none still to run. Disabling doesn't cancel existing runs [G20], and the concurrency group can hold a pending run
  behind the running one [G4], which would start as soon as that ends and delete again. A deletion request already
  sent to a provider can't be recalled. Every session start and `make create-all` enables the workflow again, so until a
  fix lands the lasting stop is that cloud's switch, turned off by a fast-path change (an incident exception to
  design 3.8's "stays on"). That cloud then deletes nothing, a due wipe fails every run there with
  `deletion off <c>`, and the session gate refuses sessions there. Keep the run, a UTC timeline and a blameless
  postmortem in `evidence/incidents/<id>/`, with the report's hashes and never IDs, as `secret-leak.md` does;
- failures outside 3.13:
  - setup errors (exit 2): such a `run` touches no cloud, prints one `cleanup: <error>` line on stderr and no result
    line, and happens again every hour, each time with an email, until fixed; after
    `cleanup.max_staleness_hours` the session gate refuses too. The usual cause is another package changing a file
    the core reads at run time (the cost policy, `rules.yaml`, sites, tenants, the two schemas) into something
    outside 3.6's subset or checks. `make cleanup-check` reproduces the error (`contracts.TestCommittedSetup`), and
    the fix lands on the default branch, which the next scheduled run builds;
  - the `build` job failing: nothing ran in any cloud; read the build log, fix, and let the next hourly run go;
  - the verify-and-unpack step refusing: a digest mismatch is a possible tampering signal, so don't re-run; check
    the build job's log and output, and hand it to the security engineer;
  - the `disable` job failing after self-removal: disable the workflow by hand on its Actions page, then run
    `make destroy CLOUD=<c>` for any cloud whose self-removal step failed in that run;
  - runs that time out or are cancelled: they send no email, and show only as grey (cancelled) runs on the Actions
    page or as the session gate's refusal of a stale last successful run, so check the page when the gate refuses;
- that the workflow disables itself after a wipe and `make create-all` enables it again;
- dry runs from the deploy container through `make deploy-exec TOOL=cleanup ARGS=…` (`run --dry-run --clouds <c>
  --clock <now>`, `destroy --dry-run --clouds <c>`), which pass (exit 0) with the switch still off, since a dry run
  never fails on `deletion off` (3.12, 3.13), and fail only when an adapter, a contract or an inventory is wrong (or,
  for `run`, its deadline is reached); the
  switch, set once by a fast-path change after the cloud's first dry run passes;
- how to check that failure emails arrive (dispatch with `fail_test`);
- what it never does (print properties or IDs, upload reports, read Terraform state).

It names no secret value and no account identifier.

### 3.19 Interfaces others rely on

- **Adapter packages** (`cleanup-aws`, `cleanup-azure`, `cleanup-gcp`): the module `tools/cleanup/<c>/` with its
  main package `cmd/cleanup-<c>/`; the command line, modes, messages and checks of 3.4; `--root` for their own
  contract and `contracts/accounts/<c>.yaml`; the steps they assign; `created_at` wherever the API gives it;
  `attributes` only for their exclusions; error codes, never messages, and refusal codes recorded from fixtures;
  nothing on stdout but messages (stderr is discarded); OIDC tokens requested with the job's
  `ACTIONS_ID_TOKEN_REQUEST_URL` and `ACTIONS_ID_TOKEN_REQUEST_TOKEN`, which the core passes through. They don't get
  `GITHUB_TOKEN`, `GH_TOKEN`, `GITHUB_OUTPUT`, `GITHUB_ENV`, `GITHUB_PATH`, `GITHUB_STATE` or `GITHUB_STEP_SUMMARY`
  (3.4), and need none of them; that scrub stops accidents, not hostile code (3.4, section 9 item 3). The time
  limits of 3.4: `inventory` and each `delete` call within 10 minutes, `self-remove` within 5, `delete` answering
  `pending` rather than waiting for a deletion to finish, `self-remove` never waiting on an asynchronous provider
  operation past its 5 minutes, and no helper process meant to outlive its call (the core kills the call's process
  group). `check-inventory` for
  their fixtures, with the core built as 3.12 says (`-trimpath`, `-o` into the test's temporary directory, from
  `tools/cleanup/core`, with `check.sh`'s Go settings). They build offline with `GOPROXY=off` in `archive.sh` and in
  `make tools-build` (section 9 item 3).
- **`session-lifecycle`:** `leftover --session` with `--out evidence/runs/<id>/leftover.json` and its exit codes;
  `delete_enabled` as a top-level boolean, absent meaning off, in `contracts/cleanup-<c>.yaml` at the run's
  `head_sha`; the workflow file `cleanup.yml` and a successful run's conclusion `success`, whether `schedule` or
  `workflow_dispatch`; the formats of the two variables (3.3).
- **`lab-lifecycle`:** `destroy` and its exit codes (call again on 3), `leftover --all`, `stack`; enabling, disabling
  and dispatching `cleanup.yml` with no inputs; the concurrency group `cleanup`.
- **`cloud-credentials`:** writes `LAB_LAST_SESSION_AT` as a TS and `LAB_ACTIVE_CLOUDS` as 3.3's list; `make
  tools-build` builds `tools/cleanup/core/cmd/cleanup` next to the adapters; the deploy container runs it with
  `--root /work`, and `make deploy-exec TOOL=cleanup` only inside a run whose lab identity check has passed
  (section 2), since the core can't tell which account an adapter reaches; waiting for or cancelling an
  in-progress run uses `cleanup.yml`; the cleanup identities' trusts name the immutable subject of section 2.
  **Owner decision 1:** a create
  run adds `<c>` to `LAB_ACTIVE_CLOUDS` only once `cleanup-<c>` exists, which means, with the same test as
  `archive.sh` step 2 (3.16): `<c>` matches PROVIDER, and `tools/cleanup/<c>/go.mod` is a file and
  `tools/cleanup/<c>/cmd/cleanup-<c>/` a directory at the head of the default branch, which the scheduled
  `cleanup.yml` checks out and builds, never in the local worktree. Otherwise a cloud listed from an unmerged
  worktree would fail every hourly run (D7, row 1), the email noise the decision removes. D7 stays as the backstop.
- **`github-settings`:** the `cleanup` environment limited to the default branch; the workflow uses no secrets and
  reads only the two repository variables.
- **Any package that changes a file the core reads at run time** (`contracts/cost-policy.yaml`,
  `infra/modules/naming/rules.yaml`, `contracts/sites.yaml`, `contracts/tenants.yaml`, `contracts/cleanup.schema.json`,
  `contracts/inventory-record.schema.json`): runs `make cleanup-check` before it merges, since a file outside 3.6's
  subset or checks makes every hourly run a setup error (3.18), and nothing outside this package runs that check
  (section 9 item 9).

## 4. Choices and values

| Choice | Value | Why |
|---|---|---|
| Go | the `go` image's 1.27.4 (released 2026-11-10, `containers/pins.yaml`), by the digest in `containers/images.lock`; `go 1.27` in `go.mod` | The project's toolchain (0007); no new pin. 1.27.5 (2026-12-08) fixes GO-2026-7038 in `encoding/json`, which doesn't block this package; the image moves to it as a follow-up (section 9 item 10) |
| Dependencies | none: standard library only, `GOPROXY=off` | No supply chain beyond the image, and every run offline (address-plan 3.2) |
| Actions | checkout v7.0.1 (2026-07-20), upload-artifact v7.0.2 (2026-10-07), download-artifact v8.0.2 (2026-10-07), at the SHAs of 3.17 | Already pinned and dated at their release pages by dev-images (section 4); upload-artifact's and download-artifact's dates and SHAs re-read at their release pages [A1][A2] |
| Runner | `ubuntu-24.04` for every job | As the other workflows; free for public repositories [S12] |
| Cron | `17 * * * *` | Hourly (`cleanup.cadence_minutes` 60), away from minute 0 |
| Concurrency | group `cleanup`, `cancel-in-progress: false` | D12; a running wipe is never cut off |
| Artefact | `cleanup-binaries`, one tar, `retention-days: 1` | Design 3.8 |
| Job timeouts | build 25, run 60, disable 15, output-probe 5 minutes | Each at least 3 minutes above the sum of its steps' timeouts (3.17), so a step's limit always comes first. The concurrency group, not the timeouts, keeps runs from overlapping |
| Step timeouts | build: checkout 5, `archive` 12, `pack` 2, upload 3 (22); run: download 3, verify 2, `cleanup` or `failtest` 50 (55); disable: disable 8, cancel 4 (12); output-probe: 2 | A hang fails its step, so the run fails and emails, instead of a cancelled job that emails nobody [G10][G11][G12] |
| Run deadline | 45 minutes after the core starts, 5 under its step's 50 | No adapter call (10 minutes 10 seconds at most, its limit) outlives the step, and self-removal starts only with 5 minutes 10 seconds per listed cloud left, so the stage is never cut off after `self_removal=true` is written (3.3, 3.11) |
| Adapter timeouts | inventory 10, each delete call 10, self-remove 5 minutes; the adapter's process group killed at the timeout, `WaitDelay` 10 seconds | Bounds a hang, helper processes included, so a call ends within its limit, the timeout plus 10 seconds (3.4). One run can't fit every worst case: per cloud, two inventories with a missing clock, five `delete` calls and a `self-remove` add up to 75 minutes, so the run deadline decides what starts, and a run that runs out of time fails with `deadline reached` and continues an hour later |
| Disable retries | 5 attempts, each call under `timeout 30`, 20 seconds apart | Rides out a transient API error within the step's 8 minutes; a lasting one fails the run |
| Adapter output limits | 64 MiB per call, 1 MiB per line; going over one stops the call at once (3.4) | Far above any lab inventory, and bounded; an early stop never leaves `exec` waiting on an unread pipe |
| Inventory mode | `hourly` for the hourly decision, `leftover --session` and `stack`; `full` for the wipe, `destroy` and `leftover --all` | Design 3.8: only wipe mode makes billed `ce:` listings; `stack` runs in every `create` run (section 7) |
| Clock skew allowed | 10 minutes | A clock written moments ago on another machine isn't "in the future" |
| Hash | first 12 hex characters of SHA-256 over cloud, LF and ID | Short in logs; collisions in one inventory are negligible (48 bits) |
| Printed names | `^pc[-a-z0-9]{0,126}[a-z0-9]$` | Only names in the scheme's form, never addresses |
| No `created_at` | counted as past the grace period | 3.8 |
| Name-marked objects | class 2, persistent | 3.7 |
| Self-removal | only in a run that deleted nothing, with 5 minutes 10 seconds per listed cloud left before the run deadline; signalled only by writing `self_removal=true`, never `false` | 3.10, 3.11 |
| First of the day | GitHub's run list, filtered by branch and time; only earlier runs that ended `failure` count | 3.9: only they emailed |
| Overdue wipe | a listed cloud not empty at due + `idle.warning_hours` (24 hours) fails the first run of each UTC day | 3.9: a stalled wipe can't stay silent |
| Missing-clock wipe | fails every run while it lasts | 3.9: the only alert for a wipe without a due time; a first-of-day rule could be silenced by an earlier failure that day |
| Malformed or future clock | fails every run, no wipe | 3.9 |
| Containers | 2 CPUs, 2 GiB; `--network none`; no volume | As `address-plan-check`; the module is standard library only |
| Archive | `bin/`, `contracts/` (without `examples/`), `infra/modules/naming/rules.yaml`; GNU tar, sorted, `mtime` 0, owner 0 | What the core and adapters read; reproducible |

**Before writing files, the coder confirms at the source** (V0), and stops and reports if any differs:

- (a) in the `go` image, `go build ./testdata/fakeadapter` builds a package under `testdata/` named explicitly, while
  `./...` skips it [GO1]; if it doesn't, the fake adapter gets its own `go.mod` in that directory and is built with
  `go -C`, and nothing else changes;
- (b) the image's GNU tar 1.35 accepts the flags of 3.16 step 4, and two `make -s cleanup-archive ARCHS=arm64` runs
  give the same SHA-256;
- (c) with the image already pulled, `container run` writes nothing to stdout but the container's own; under Docker,
  `docker run`'s pull messages go to stderr (the build job's `tar -tf` check catches anything else in CI);
- (d) each action SHA of 3.17 is the commit its version tag points to in the action's own repository, found through
  the commits API with `sha=<tag>` (skill `security`: imposter commits);
- (e) GitHub's documented bash invocation is `bash --noprofile --norc -eo pipefail {0}` [G8], and `inputs` keeps
  booleans [G7];
- (f) `make lint`'s actionlint accepts `permissions: {}` and the job-level `permissions` maps;
- (g) the GitHub CLI `gh`, which `disable` uses, is installed on the `ubuntu-24.04` runner image (the
  actions/runner-images readme for that image);
- (h) GitHub's docs and the runner's source still say that a step's `timeout-minutes` kills the step, whose failure
  fails the job, while a job's cancels it [G10][G11]; and the get-a-workflow answer's `state` enum still holds
  `disabled_manually` [G13].

## 5. Skills the coder must load

`dev-containers`, `developer-platform`, `finops`, `security`, `sre`.

## 6. Verification

QA runs, in this worktree, on the Mac:

| # | Check | Pass when |
|---|---|---|
| V1 | `make cleanup-check` | Exit 0: gofmt clean, vet clean, every test passes, offline in the go container |
| V2 | `make cleanup-evidence` | Every test named in the evidence table below appears as `--- PASS`, none as `FAIL` or `SKIP` |
| V3 | `make lint` | Exit 0, covering `cleanup.yml` (actionlint and yamllint) and `contracts/examples/cleanup/aws.yaml` |
| V4 | `make cleanup-check` first (it pulls the go image), then twice `make -s cleanup-archive ARCHS=arm64 \| container run --rm --interactive --network none --user 10001:10001 <go image digest from containers/images.lock> sh -c 'cat > /tmp/a.tar; sha256sum /tmp/a.tar; tar -tvf /tmp/a.tar'` | The same SHA-256 both times; `tar -tvf` lists exactly these entries, each with owner `0/0`: the directories `bin/`, `contracts/`, `infra/`, `infra/modules/` and `infra/modules/naming/`, each `drwxr-xr-x`; `bin/cleanup`, `-rwxr-xr-x`; and, each `-rw-r--r--`, every regular file of the worktree's `contracts/` outside `examples/` (at present the nine directly under it: `accounts.schema.json`, `cleanup.schema.json`, `cost-policy.yaml`, `inventory-record.schema.json`, `run.schema.json`, `sites.yaml`, `stack.schema.json`, `tag-examples.yaml`, `tenants.yaml`) and `infra/modules/naming/rules.yaml`. A subdirectory of `contracts/` other than `examples/`, if one exists by then, adds its `drwxr-xr-x` entry and its files. Nothing else, and nothing under `examples/` |
| V5 | (1) `make -n cleanup-archive ARCHS=arm64`; (2) `make -n cleanup-archive ARCHS=arm64 GO_IMAGE=polycloud-go:local`; (3) `make cleanup-archive ARCHS=arm64 POLYCLOUD_GO_IMAGE=<the go digest reference from containers/images.lock, copied whole>`; (4) `make cleanup-archive` | (1) and (2) each show one `container run` line with `--network none`, no volume but `$(ROOT):/work:ro`, and the lock's digest, so (2)'s `GO_IMAGE` changes nothing. (3) passes `make/containers.mk`'s format check, since the value is well formed, and stops with `cleanup-archive builds binaries that run with credentials, so it uses POLYCLOUD_GO_IMAGE from containers/images.lock only`, since its `origin` is `command line`. (4) stops with `cleanup-archive builds one architecture: set ARCHS to arm64 or amd64` |
| V6 | Reading `cleanup.yml`, with `grep -n 'uses:\|permissions\|id-token\|actions: \|environment\|concurrency\|retention-days\|cron\|timeout' .github/workflows/cleanup.yml` | 3.17 holds: triggers only `schedule` and `workflow_dispatch` with `fail_test`; top-level `permissions: {}` and the concurrency group; `build` has `contents: read` only and no `id-token`; `run` has `environment: cleanup`, `id-token: write` and `actions: read`, no checkout, and runs only the downloaded binary after the verify step; `disable` is the only job with `actions: write`; three `uses:`, each pinned by SHA; one artefact with `retention-days: 1`; no `secrets.`; every job and step has the `timeout-minutes` of section 4 |
| V7 | `make help` | Lists `cleanup-check`, `cleanup-evidence` and `cleanup-archive` |
| V8 | `git diff --name-only main...HEAD` | Only the paths of section 1 |
| V9 | Secret scan | Every commit was made with `-c core.hooksPath=tools/secret-scan/hooks` and passed; `make secret-scan` reports zero findings |
| V10 | Cloud proof, after the owner pushes and the workflow is enabled: the owner presses "Run workflow" on `cleanup` with `fail_test` ticked | QA, through the REST API without a token: the run's conclusion is `failure`, `build`, `run` and `output-probe` ran, `disable` was skipped, and the `run` job's failing step is "Failure test". Job logs need a token and run pages a sign-in (skill `sre`), so the owner, signed in on the run page, reads the `run` job's log and reports three facts next to the confirmation that the failure email arrived: every mode line says `dry run` (or no cloud is listed), no line starts with `delete step` or `call delete` (3.14), and the result line holds the phrase `failure test`. QA records the owner's report as the evidence |

**Evidence per criterion** (tests in V1 and V2; `e2e` tests run the built core with the fake adapters):

| Criterion | Evidence |
|---|---|
| D1 | `e2e.TestHourlyClasses` subtests `excluded_with_past_expiry_untouched`, `idle_kept`, `expired_deleted`, `future_expiry_kept`, `malformed_expiry_billable_deleted_as_unmarked`, `malformed_expiry_nonbillable_reported`, `unmarked_nonbillable_reported_only`, `unmarked_billable_within_grace_kept`, `unmarked_billable_persistent_scope_reported`, `unmarked_billable_no_created_at_deleted`; `classify.TestClasses`; `marking.TestTagExamples`, `marking.TestMalformedExpiryIsUnmarked` |
| D2 | `e2e.TestWipeOrder` (call log: steps 1 to 5 in order, no `delete` of steps 6 and 7, no `self_removal` line in the outputs file; every `call` line in stdout has its duration), `e2e.TestWipeMissingClock` subtests `wipe_starts_fails` (clock unset, lab records in `fakea`: `inventory hourly`, then `inventory full` and steps 1 to 5 in order in the call log, exit 1 with `idle clock missing: wiping`, and a second run, still wiping, exit 1 with the phrase again) and `earlier_failed_run_today_still_fails` (the same with an earlier failed run today in the fake GitHub API: still exit 1 with `idle clock missing: wiping`, and the fake API records no request), `e2e.TestWipeMissingClockNoLabResources` (hourly), `e2e.TestWipeRetriesHourly` (a `pending` step 1 holds steps 2 to 5 until the next run), `e2e.TestWipeSelfRemovalRun` (`self-remove` called, `self_removal=true` the outputs file's only line); `e2e.TestWipeOverdue` subtests `first_run_of_day_fails` (clock at now − period − `warning_hours` − 1 hour, a `stuck` step 1 record in `fakea`, no earlier failed run today: exit 1 with `wipe overdue fakea`), `later_run_same_day` (an earlier failed run since due + `warning_hours`: exit 0, `not empty`) and `not_yet_overdue` (clock at now − period − 1 hour: exit 0); `engine.TestRunDeadline` subtests `call_not_started` (an inventory whose limit would pass the deadline isn't started: `skipped: deadline`, the cloud not empty, `deadline reached`, exit 1), `self_removal_fits` and `self_removal_postponed` (D11); `e2e.TestDisableStep`, V6 for `disable` |
| D3 | `e2e.TestDeletionSwitch` subtests `off` and `absent`, each in hourly, wipe, `destroy` and `destroy --dry-run`: no `delete` or `self-remove` in the call log, `would delete` lines; hourly exits 0, wipe and `destroy` exit 1 with `deletion off fakea`, and `destroy --dry-run` exits 0 with no `deletion off` phrase (row 6 doesn't apply to a dry run). `e2e.TestNoDeleteCommands`, every case with the switch on in both fake contracts, each call log holding only `inventory <mode>` lines and the outputs file no `self_removal` line. Unless a subtest says otherwise, the fixture holds expired session-marked records, unmarked billable session-scope records past the grace period and persistent lab records at steps 2 to 7. Subtests: `run_dry_run_candidates` (a wipe due: `would delete` lines for steps 1 to 5); `run_dry_run_wipe_due` and `run_fail_test_wipe_due` (a wipe due, every cloud holding only class 1 and step 6 and 7 objects, so a run that isn't dry would self-remove); `destroy_dry_run` (exit 0, `would delete` lines for steps 1 to 7, never exit 3); `clouds_without_dry_run_refused` and `clock_without_dry_run_refused` (`run --clouds …` or `--clock …` without `--dry-run`: exit 2, no call log at all); `run_dry_run_empty_clouds`, `destroy_empty_clouds` and `leftover_all_empty_clouds` (`run --dry-run`, `destroy` and `leftover --all --out F`, each with `--clouds ""`: exit 2, one stderr line naming `--clouds`, no call log at all, no `--out` file); and the `leftover` and `stack` subtests under D8, D13 and REPO-8 |
| D4 | `e2e.TestFailures` subtests `class3`, `class4`, `failed_deletion`, `warning_first_run_of_day`, `warning_later_run_same_day` (an earlier failed run today: exit 0), `warning_earlier_cancelled_run_today` (an earlier run today that ended `cancelled`: still first, exit 1), `warning_window_opened_today` (an earlier failed run today before the window: exit 1), `api_unreachable_counts_as_first`, `token_not_sent_to_localhost` and `token_not_sent_with_path` (`GITHUB_API_URL` `http://localhost:<port>` and `http://127.0.0.1:<port>/x`, both reaching the fake: it records no request, the run counts as first, exit 1 with the warning phrase); `clock.TestModes`, `ghapi.TestFirstOfDay` (earlier runs today that ended `cancelled` or `success`, or are still `queued`: still first; one that ended `failure`: not first; each condition with its own `since`); `report.TestResultLine` (each row's exact phrase of 3.13, in row order, clouds sorted within a row). Call limits and early stops: `adapter.TestCallTimeout` (the built fake adapter, a 2-second timeout through the internal option unless a subtest says otherwise) subtests `inventory_hang_self` and `inventory_hang_child` (`WaitDelay` 30 seconds: the call returns within the timeout plus 2 seconds, which shows the group kill), `inventory_hang_detached` (`WaitDelay` 1 second: within the timeout plus 3 seconds, which shows `WaitDelay`), `delete_hang_after_first_result` and `self_remove_hang_child` (`WaitDelay` 1 second: within the timeout plus 3 seconds), each with outcome `timeout`, an inventory discarded, and in `delete` the first result kept and every other request `adapter stopped`; `exit_leaving_child` (`leave_child` on `inventory`, `WaitDelay` 1 second: the call returns within 3 seconds of the adapter's exit, outcome `failed`, the inventory discarded); `delete_detached_not_reading` (`hang` `detached_unread` on `delete`, a batch of over 64 KiB of requests, `WaitDelay` 1 second: within the timeout plus 3 seconds, outcome `timeout`, every request `adapter stopped`); and, with a 10-second timeout so that a wait for it would show, `line_over_limit` (`big_line` on `inventory`), `output_over_limit` (`flood` on `inventory`, the 64 MiB cap set to 256 KiB through the internal option) and `protocol_error_then_flood` (`bad_line` and `flood` on `inventory`), each returning within 3 seconds with outcome `failed` and the inventory discarded, which shows the early stop; `engine.TestCallTimeoutReported` (an in-memory adapter whose `fakea` inventory, and in a second case its `delete` call, ends in `timeout`: a `call … timeout <s>s` line, `inventory failed fakea` or `deletion failed fakea` for the unanswered requests, exit 1, and `fakeb` still inventoried and processed) |
| D5 | `schema.TestCleanupExamples` (no errors), `schema.TestCleanupInvalid` (each fixture's exact errors, `refusal-without-type.yaml` giving `/refusals/0 required type`), `contracts.TestCleanupSemantic`, `schema.TestNamingCorpus` |
| D6 | `e2e.TestReportPublicFields` (a fixture inventory whose IDs, non-lab names, attributes, pairs, descriptions and adapter stderr hold distinctive strings, an address and an email: stdout holds lab names, counts and hashes, and neither stdout nor stderr holds any of those strings), `e2e.TestPublicLogErrorPaths` (the same strings; neither stream holds any of them in any subtest: `schema_invalid_record`, a record with an unknown property whose `id` and `name` hold them, exit 1; `bad_line`, a non-JSON line holding them, exit 1; `no_end`, an inventory of records holding them without `end`, exit 1; `github_api_500`, in the warning window, the fake GitHub API answering 500 with them in the body, exit 1; `malformed_cloud_list`, `LAB_ACTIVE_CLOUDS` holding them, exit 1 with `cloud list malformed`; `flag_value_usage_error`, `run --dry-run --clouds` holding them, exit 2 with one stderr line), `e2e.TestAdapterStderrHidden`, `report.TestLabNames`; `e2e.TestVerifyUnpackStep`, `e2e.TestWorkflowInvariants`; V4, V6 |
| D7 | `e2e.TestMissingAdapter` (`LAB_ACTIVE_CLOUDS=fakea,fakec`: exit 1, the message, `fakea` still processed); `e2e.TestMalformedCloudList` |
| D8 | `e2e.TestLeftover` subtests `session_unused_region` (exit 1), `session_clean` (exit 0), `all_lab_resource` (exit 1); `leftover.json` content checked in each; `e2e.TestNoDeleteCommands` subtests `leftover_session` (switch on, the D3 fixture: exit 1, the call logs hold only `inventory hourly`), `leftover_session_malformed` (`--session` set to `persistent`, to an empty value, to `s-20260230-01` and to `s-2026123-01`, each: exit 2, one stderr line naming `--session` and holding none of those values, no call log at all, no `--out` file), and `leftover_session_and_all` and `leftover_neither` (both flags, then neither: exit 2, the same) |
| D9 | V6, `e2e.TestWorkflowInvariants` |
| D10 | `e2e.TestAdapterDiscovery`: the two fake adapters built next to the test build of the core are both called; a third copy added to the directory is called with no change to the core; a non-executable file and a symlink named `cleanup-<c>` are refused |
| D11 | `e2e.TestSelfRemoval` subtests `only_when_every_cloud_empty` (`fakeb` holds a step 3 object: no `self-remove` in either log) and `one_cloud_fails_after_another_removed` (both called in one run, `fakea` removed, `fakeb`'s last step `FakeFailure`, `self_removal=true` written before the first call, the outputs file's only `self_removal` line, exit 1); `engine.TestRunDeadline` subtests `self_removal_fits` (two empty clouds, at least 10 minutes 20 seconds left: `self-remove` on both) and `self_removal_postponed` (the same with less than 10 minutes 20 seconds left: no `self-remove`, no `self_removal` line, `self-removal postponed: deadline`, `deadline reached`, exit 1); `engine.TestSelfRemovalOutputWriteFails` (two empty clouds, an outputs writer that fails: no `self-remove`, `self-removal failed fakea; self-removal failed fakeb`, exit 1); `e2e.TestDisableStep`; V6 for `disable` and the cancelling of waiting runs |
| D12 | V6, `e2e.TestWorkflowInvariants` (its triggers-and-concurrency check: the group `cleanup`, `cancel-in-progress: false`, only `schedule` and `workflow_dispatch`) |
| D13 | `e2e.TestLeftover` subtests `all_unmarked_reported_not_failed` (exit 0, each reported with its hash) and `all_lab_marked_fails` (exit 1); `e2e.TestNoDeleteCommands` subtests `leftover_all` (switch on, the D3 fixture: exit 1, the call logs hold only `inventory full`) and `leftover_all_empty_clouds` (D3) |
| D14 | `e2e.TestWipeNotLabObjects`: over three runs, only lab objects in `delete` calls, the three others reported in every run's stdout, exit 0 throughout, `self-remove` in the last run, `self_removal=true` |
| D15 | `e2e.TestWipeListedRefusalUnmarked`: first run (fake API: no earlier failed run today) exit 1 with reason 10 (`listed refusal fakea`), a later run (an earlier failed run today) exit 0, the object reported as `refused`, `self-remove` reached, `self_removal=true` |
| D16 | `e2e.TestWipeRefusalLabMarked` subtests `listed_code` and `other_code`: every run exits 1 with reason 5 (`deletion failed fakea`), `not empty`, no `self-remove` in the log |
| D17 | V10 |
| COST-3 | D1 (expired session resources deleted hourly), D2 and D14 (everything else deleted after the idle period) |
| COST-5 | D1, D4 (warnings and failure emails; `adapter.TestCallTimeout`, a hung adapter can't stall the run), D8 and D13 (the leftover check), D2 (guardrails at step 3, after everything billable; `e2e.TestWipeOverdue`, a stalled wipe emails; `e2e.TestWipeMissingClock`, a missing-clock wipe emails every run), D3, D11, D15, D16; `contracts.TestCommittedSetup` (a committed file that would stop every run fails `make cleanup-check`) |
| COST-8 | Every criterion but D17 is proven with fakes before any account exists; D17 needs only the GitHub repository and opens no account |
| CON-5 | The core works from inventories alone and reads nothing outside `--root` (3.3); the workflow runs no Terraform (V6) |
| SEC-2 | V6: cloud access only through OIDC in the `cleanup` environment, no secrets, a build job without credentials. `e2e.TestAdapterEnvironment` (the scrub, which stops accidents, not hostile code: 3.4): the core's environment holds all nine variables of 3.15's list, with dummy values (`GITHUB_OUTPUT` a temporary file); over a two-run wipe that reaches self-removal, the `.env` records show, for each of `inventory`, `delete` and `self-remove`, exactly `ACTIONS_ID_TOKEN_REQUEST_URL` and `ACTIONS_ID_TOKEN_REQUEST_TOKEN`. `ghapi.TestTokenDestination`, with a recording fake on 127.0.0.1: the URL rule accepts exactly `https://api.github.com` (checked without a request) and `http://127.0.0.1:<port>` (the fake records the request, with `Authorization`); the fake records no request at all for `http://localhost:<port>`, `http://127.0.0.1:<port>/x`, `http://127.0.0.1:<port>/`, `http://127.0.0.1:0`, `http://127.0.0.1:65536`, `http://[::1]:<port>`, `https://api.github.com/`, `http://api.github.com`, `https://api.github.com.example.com` and `https://user@api.github.com`; a 302 from the fake is an error, and the server it points to records no request. `e2e.TestFailures` subtests `token_not_sent_to_localhost` and `token_not_sent_with_path` (D4) |
| SEC-9 | Two paths. In CI (`run`, hourly and dispatched): GitHub-hosted runners, which can't reach the homelab, and cleanup identities that exist only in the lab's accounts, whose only federated subject is the `cleanup` environment's (design 2.8, section 2); the AWS cleanup role also trusts the owner IAM user with MFA (design 2.8), which is in the lab's account. In the deploy container (`destroy`, `leftover`, `stack` and the dry runs): the core and adapters use the run's sign-ins, which the run's lab identity check limits to the lab's accounts (design 3.7, 0011, `cloud-credentials`, section 2); the core can't tell which account an adapter reaches. On both paths the core contacts only its adapters and, at the exact URL, `api.github.com` (3.9, `ghapi.TestTokenDestination`). V1 runs with `--network none` |
| REPO-8 | `e2e.TestDestroy` subtests `deletes_every_step_identity_last` (steps 1 to 7 in order through `delete --mode destroy`, exit 0), `pending_exits_3`, `failure_exits_1`; the same step logic as the idle wipe (3.10, 3.12). `e2e.TestNoDeleteCommands` subtests `destroy_dry_run` (D3; the call log holding only `inventory full`), `stack_none_exit_0`, `stack_some_exit_3` and `stack_incomplete_exit_4` (`inventory_fail`), each with the switch on and the call log holding only `inventory hourly`, so `stack` makes no billed listing, `destroy_empty_clouds` (D3), and `stack_malformed_flags` (`--cloud ../x`, then `--instance` with a space: exit 2, no call log at all) |

## 7. Cost

- **Billable:** nothing. The package is Go code, contracts, a make fragment, a workflow and a runbook, all tested
  offline against fakes.
- **Per hour:** $0 (estimate). GitHub Actions on standard runners is free for public repositories [S12]; an hourly
  run takes a few runner-minutes, and the job and step timeouts only bound a hang, at no cost. Once real adapters
  exist, the hourly mode and `stack` make no billed call. AWS `ce:` listings, at $0.01 a request (design section 4,
  [S36]), come only from `full` inventories: every wipe run, `destroy` and `leftover --all` in `destroy-all`, and a
  dry run with a wipe due. Design section 4 estimates about $0.10 a wipe (about four calls, plus two for each hourly
  retry); `destroy-all`'s `leftover --all` adds about two calls, $0.02 (estimate). `stack`, run for every instance
  in every `create` run, uses `hourly` (3.4), so the reconcile adds nothing to section 4's count for a create run.
- **Spend request:** none. D17 needs only the GitHub repository and opens no cloud account, so no credit clock
  starts (COST-8). It needs the owner to push, enable the workflow and dispatch the run.
- **Teardown:** none in any cloud. The artefact expires after one day. Locally the containers are `--rm` and use no
  volume; the image stays.

## 8. Security

- **Identities and permissions:** in the hourly job, the core holds no cloud credential; adapters obtain them
  through OIDC in the `cleanup` environment, whose subject,
  `repo:<owner>@<owner-id>/polycloud@<repo-id>:environment:cleanup` (section 2), is the only one each cloud trusts
  (design 2.8). In the deploy container, the core and its adapters use the run's sign-ins, which the run's lab
  identity check limits to the lab's accounts (section 2), as "No deletion where none is meant" below says.
  `GITHUB_TOKEN` scopes per job:
  `build` `contents: read`; `run` `id-token: write` and `actions: read` (the first-of-day list); `disable`
  `actions: write`; `output-probe` none; top level none. The core drops `GITHUB_TOKEN`, `GH_TOKEN` and the runner's
  file-command variables (`GITHUB_OUTPUT`, `GITHUB_ENV`, `GITHUB_PATH`, `GITHUB_STATE`, `GITHUB_STEP_SUMMARY`) from
  the adapters' environment, so an adapter, or a library it uses, can't pick up the job's token, write the public
  job summary or set `self_removal` by accident (`e2e.TestAdapterEnvironment`). That stops accidents, not hostile
  code: adapters run as the runner's user, with passwordless `sudo`, so hostile adapter code can read the core's
  `GITHUB_TOKEN` (`actions: read`) from `/proc`, append `self_removal=true` to the step's output file so that
  `disable` turns the workflow off while resources remain, and request OIDC tokens as every cloud's cleanup
  identity, since all three trust the one subject (3.4). Code review and the standard-library-only rule guard
  against it (section 9 item 3). In the deploy container such code would hold more: the run's sign-ins, any GitHub
  sign-in included, which the scrub doesn't reach (section 9 item 3). The core sends the token only to exactly
  `https://api.github.com` (or the tests' loopback fake), through its own client with no proxy and no redirect
  followed, and makes no request for any other URL (`ghapi.TestTokenDestination`).
- **Secrets:** none read, stored or printed; the workflow references no `secrets.`.
- **Exposure:** the public-log rule of 3.14 on stdout and stderr alike, tested on error paths as well as on a valid
  inventory (`e2e.TestPublicLogErrorPaths`); adapter stderr never shown, error codes instead of messages, no Go error
  text or input value echoed, no report or inventory uploaded, a name printed only in the scheme's form. Hashes
  aren't keyed: anyone can confirm a guessed ID, which reveals nothing that matters in an account that is the lab's
  alone (CON-2) and whose identifiers aren't secret [S35].
- **No deletion where none is meant:** `leftover`, `stack`, `run --dry-run`, `--fail-test` and `destroy --dry-run`
  run with credentials that can delete (as the cleanup role, the owner, or AWS root in the reconcile), so only the
  core stops them; `e2e.TestNoDeleteCommands` shows, with the switch on, that they make no `delete` or `self-remove`
  call and never write `self_removal=true`, and that `--clouds` and `--clock` without `--dry-run` call nothing.
- **Supply chain:** standard library only, built offline in the go image by digest with the `origin` rule; the build
  job has no credentials and the run job runs no repository code but the built binaries, checked by SHA-256 before
  unpacking; reproducible archives; three GitHub actions pinned by SHA, checked against their tags (V0 d); no third-
  party action, no `pull_request` trigger, values only through `env:`. Go 1.27.4 has the `encoding/json` advisory
  GO-2026-7038, fixed in 1.27.5 (section 9 item 10).
- **Untrusted input, as a tester would attack it:** `LAB_ACTIVE_CLOUDS` is pattern-checked, so a name like `../x`
  can't pick another executable; adapters are found only as regular files next to the core, never through `PATH` or
  a symlink; adapter output is size-bounded, schema-checked and never echoed; a forged lab marking needs rights in
  the lab's own accounts, and a Google Cloud project outside the pinned billing account isn't listed (naming-tags
  3.11). The contract's exclusions run first, unmarked non-billable objects are never deleted, refusal codes only
  ever move *unmarked* objects aside, and the Azure owner's assignments are excluded by identifier, besides the role
  condition (design 2.8).
- **Wipe triggers:** only an old or missing clock wipes; a malformed or future clock fails loudly instead (3.9).
  Anyone who can run the `cleanup` environment, or delete the repository variable, can make the lab wipe: only the
  owner can push or change variables (0012).

## 9. Risks and open questions

1. **Clouds without an adapter: closed by owner decision 1 (2026-12-11), option B.** A create run adds a cloud to
   `LAB_ACTIVE_CLOUDS` only once `cleanup-<c>` exists at the default branch's head (3.19, `cloud-credentials`), so
   the hourly job never fails for a cloud nothing can clean yet; the session gate already refuses unlisted clouds.
   D7 and row 1 stay as the backstop. The change to design 2.3 is recorded for the next design amendment.
2. **Variable formats: closed.** Design 2.3 names `LAB_LAST_SESSION_AT` and `LAB_ACTIVE_CLOUDS` but not their
   formats; 3.3 fixes them, and `cloud-credentials` takes them as inputs (owner decision 1).
3. **Adapters with third-party modules:** `archive.sh` and `make tools-build` build offline. An adapter that needs a
   cloud SDK needs a reviewed one-shot download step (dev-images 3.14) in `make/cleanup.mk`, a path of this package,
   and in `tools-build`; the orchestrator adds the path to that adapter package, or the adapters stay standard
   library only. Any third-party module in any adapter must be reviewed as code that holds all three clouds'
   cleanup rights, the job's `GITHUB_TOKEN` (`actions: read`) and the step outputs, which include the workflow
   switch `self_removal`: the core's environment scrub doesn't contain hostile code (3.4), so review is the guard.
   It holds more in the deploy container (`destroy`, `leftover`, `stack`, the dry runs), where adapter code runs with
   that run's sign-ins (section 2): AWS root, the owner on Azure and Google Cloud, and any GitHub sign-in the run
   holds. In a container with no credential store, `gh auth login` keeps that token in a plain-text file, with at
   least the `repo` scope [G19], which the scrub doesn't reach, so a hostile module could change the repository
   itself and the damage would outlast the run. A third-party module in an adapter is therefore the same risk as
   design section 5's "compromised provider plugin in the deploy container", and is reviewed as such.
4. **Self-removal one run after the last deletion** (3.10): a complete wipe ends about two runs after it starts, not
   one; only the free identities wait.
5. **Failed-job outputs:** `disable` relies on a failed run job's outputs reaching it, documented for job outputs
   [G5] and reported working on GitHub-hosted runners [G9]; V10's `output-probe` proves it before a wipe needs it.
   The run deadline keeps self-removal clear of the step's limit (3.11), and step timeouts make any hang a failed
   step rather than a cancelled job, so the run job ends `failure`, the case G5 and G9 cover.
6. **Pending runs after `disable`:** disabling a workflow doesn't cancel its existing runs [G20], so `disable`
   cancels them; if that call fails, one more run fails and emails, harmlessly. In an incident stop, the same fact
   is why the runbook cancels every run that hasn't completed, not only the running one (3.18).
7. **First of the day** depends on GitHub's API; when it can't answer, the run fails and emails (3.9). Only earlier
   runs that ended `failure` count. For rows 9 and 13, `since` is the moment the condition started, so a counted run
   that failed for another reason, such as a setup error or a failed build, failed while the condition held: it
   emailed without the row's phrase, and the condition reached the owner as a failed cleanup run. For row 10,
   `since` is 00:00 UTC, so a run that failed earlier that day, before the refusal, means that day's listed refusal
   sends no email of its own. That is design 3.8's "first run of each UTC day", and acceptable, since a listed
   refusal blocks nothing; the next UTC day's first run reports it if it still holds. Row 14 fails every run, so no
   earlier failure can silence it (3.9).
8. **Notifications:** D17's dispatched run emails the user who dispatched it; scheduled runs email the user who last
   enabled the workflow, which `create-all` and every session start do as the owner [S56].
9. **No CI test workflow:** the brief's paths hold only `cleanup.yml`, and its `push` runs would join the cleanup's
   concurrency group, so `make cleanup-check` runs locally only. A separate `cleanup-check.yml` would need a path.
10. **Go 1.27.5, a follow-up for `dev-images`.** Go 1.27.5 (released 2026-12-08 [GO2]) has six security fixes. One,
    GO-2026-7038 (CVE-2026-97050) [GO3], is in `encoding/json` decoding (`Decoder.Decode`, `Unmarshal`): crafted
    input builds a large number of error values, using CPU and memory out of proportion to its size. The core
    decodes adapter output (3.4) and GitHub's answers (3.9) with it, and runs with cloud credentials. It doesn't
    block this package: the input comes only from first-party adapters and `api.github.com`, lines are capped at
    1 MiB, calls at 64 MiB and API answers at 5 MiB, and the worst outcome is a run that fails or times out, which
    emails. The `net/http` proxy fix the security review names (CVE-2026-97053) doesn't apply, since the core's
    client uses no proxy (3.9). 1.27.4 stays now, under the 7-day rule. Follow-up: `dev-images` moves the `go` image
    to 1.27.5 once it is 7 days old (2026-12-15). CI rebuilds the binaries on every run from the lock's digest, so a
    new `containers/images.lock` entry is enough, with no change here.
11. **Additions for the next design amendment** (design 3.8's failure list): row 12, the run deadline, row 13, the
    overdue wipe, and row 14, the missing-clock wipe, which fails every run (3.9, 3.13); and the reading of "first run of each UTC day" as
    the first run that emailed (3.9). None changes what the design deletes or keeps. Also a correction: design 2.8
    and [S34] give the cleanup subject as `repo:<owner>/polycloud:environment:cleanup`, but this repository, created
    in December 2026, gets `repo:<owner>@<owner-id>/polycloud@<repo-id>:environment:cleanup` [G18] (item 14).
12. **A wipe with a missing clock: closed.** It has no due time, so rows 9 and 13 can't apply to it, and it would
    otherwise start, and could stall, without an email. Row 14 fails every run while it lasts, so no failure earlier
    that day can silence it; the emails stop when the wipe self-removes or `make create-all` writes the clock again
    (3.9, `e2e.TestWipeMissingClock`).
13. **The run deadline and cloud order:** clouds run in sorted order, so a cloud whose calls are slow every run can
    leave the next ones `skipped: deadline` every run. Each such run fails with `deadline reached`, and the call
    lines' durations show which adapter to fix (runbook, 3.18).
14. **The OIDC subject's form** (item 11): the cleanup identities' trusts are written by the identity packages and
    `cloud-credentials`, not here, and this package states no trust. A trust written in the old form of design 2.8
    matches no token, so that cloud's adapter gets no credentials, and every hourly run fails with
    `inventory failed <c>` and emails until the trust is fixed: loud, never a silent stop. The handback raises it for
    the design amendment and those packages. The two IDs are public: `id` and `owner.id` of
    `GET /repos/{owner}/{repo}`, and the token's `repository_id` and `repository_owner_id` claims [G18]. GitHub
    documents the immutable form with a branch example only, so the `environment:cleanup` ending is inferred from
    the same prefix; the cloud proof of the OIDC trust in `cloud-credentials` and the identity packages (design
    section 4) confirms it against a real token.

## Sources

Design sources [S*n*] are those of `docs/architecture/foundations.md`. Checked in December 2026:

| Ref | Fact | Source |
|---|---|---|
| G1 | List workflow runs for a workflow (the file name may replace the ID; `branch`, `created` with the search syntax, `per_page` up to 100; read access); get a run; cancel a run | https://docs.github.com/en/rest/actions/workflow-runs |
| G4 | A concurrency group allows one running and one pending run; a newer pending run cancels the older pending one | https://docs.github.com/en/actions/reference/workflows-and-actions/workflow-syntax#concurrency |
| G5 | Job outputs are evaluated on the runner at the end of each job and are available to every job that needs it; `always()` runs a job after a failed dependency | https://docs.github.com/en/actions/reference/workflows-and-actions/workflow-syntax#jobsjob_idoutputs, https://docs.github.com/en/actions/how-tos/write-workflows/choose-what-workflows-do/pass-job-outputs |
| G7 | The `inputs` context preserves booleans, and is empty for events other than `workflow_dispatch` and `workflow_call` | https://docs.github.com/en/actions/reference/workflows-and-actions/contexts#inputs-context |
| G8 | The default bash invocation is `bash --noprofile --norc -eo pipefail {0}` | https://docs.github.com/en/actions/reference/workflows-and-actions/workflow-syntax#jobsjob_idstepsshell |
| G9 | A step's `$GITHUB_OUTPUT` written before a non-zero exit is kept on GitHub-hosted runners (and lost only in the Kubernetes container hooks' no-volume mode) | https://github.com/actions/runner-container-hooks/issues/461 |
| G10 | `jobs.<job_id>.steps[*].timeout-minutes`: the maximum minutes to run the step before killing its process; `jobs.<job_id>.timeout-minutes`: the maximum minutes before GitHub automatically cancels the job | https://docs.github.com/en/actions/reference/workflows-and-actions/workflow-syntax |
| G11 | The runner merges a failed step's result into the job's result (so a killed step fails the job), and a job timeout ends the run `cancelled` (measured in the sre review's sources) | https://github.com/actions/runner/blob/main/src/Runner.Worker/StepsRunner.cs; sre review round 1, W3 |
| G12 | Workflow-run notifications can be limited to failed runs only, which leaves out cancelled runs | https://docs.github.com/en/actions/concepts/workflows-and-actions/notifications-for-workflow-runs |
| G13 | Get a workflow (the file name may replace the ID; Actions read); its `state` is one of `active`, `deleted`, `disabled_fork`, `disabled_inactivity`, `disabled_manually` | https://docs.github.com/en/rest/actions/workflows |
| G14 | "If you attempt to dereference a nonexistent property, it will evaluate to an empty string" | https://docs.github.com/en/actions/reference/workflows-and-actions/contexts |
| G15 | GitHub-hosted Linux and macOS runners use passwordless `sudo` (as checked in the security review, round 2, R1) | https://docs.github.com/en/actions/reference/runners/github-hosted-runners |
| G16 | The runner keeps the file-command files in `<runner temp>/_runner_file_commands/` and applies each `name=value` line in file order (security review round 2, R2; sre review round 2, X2) | https://github.com/actions/runner/blob/main/src/Runner.Worker/FileCommandManager.cs |
| G17 | An OIDC token is requested from `ACTIONS_ID_TOKEN_REQUEST_URL` with an `audience` the caller chooses (security review round 2, R5) | https://docs.github.com/en/actions/concepts/security/openid-connect |
| G18 | Repositories created after July 15, 2026 use an immutable default subject with the owner's and the repository's IDs: `repo:OWNER@OWNER-ID/REPO@REPO-ID:ref:refs/heads/BRANCH` (`@` because it can't appear in GitHub names) in place of `repo:OWNER/REPO:…`; the token also carries `repository_id` and `repository_owner_id`. The docs' immutable example is a branch subject; the environment form `repo:OWNER@OWNER-ID/REPO@REPO-ID:environment:NAME` is inferred from the same prefix (section 9 item 14) | https://docs.github.com/en/actions/reference/security/oidc, https://blog.github.com/changelog/2026-04-23-immutable-subject-claims-for-github-actions-oidc-tokens/ |
| G19 | `gh auth login` stores the token in the system credential store or, if none is found, in a plain-text file; its minimum scopes are `repo`, `read:org` and `gist` (security review round 4, R1) | https://cli.github.com/manual/gh_auth_login |
| G20 | "Disabling a workflow doesn't cancel its existing runs, but you can't re-run those runs or their jobs while the workflow is disabled" (sre review round 5, Z1; re-read 2026-12-11) | https://docs.github.com/en/actions/how-tos/manage-workflow-runs/disable-and-enable-workflows |
| L1 | Access to `/proc/<pid>/environ` is governed by a `PTRACE_MODE_READ_FSCREDS` check | https://man7.org/linux/man-pages/man5/proc_pid_environ.5.html |
| L2 | Yama's `ptrace_scope` restricts only `PTRACE_MODE_ATTACH` | https://github.com/torvalds/linux/blob/master/security/yama/yama_lsm.c |
| L3 | `kill` with a negative PID sends the signal to every process in that process group | https://man7.org/linux/man-pages/man2/kill.2.html |
| A1 | `actions/upload-artifact` v7.0.2 published 2026-10-07 at `cf430e0` | https://github.com/actions/upload-artifact/releases/tag/v7.0.2 |
| A2 | `actions/download-artifact` v8.0.2 published 2026-10-07 at `9000827` | https://github.com/actions/download-artifact/releases/tag/v8.0.2 |
| GO1 | Directories named `testdata` are ignored by package patterns such as `./...` | https://pkg.go.dev/cmd/go#hdr-Package_lists_and_patterns |
| GO2 | go1.27.5, released 2026-12-08, includes security fixes to `encoding/json`, `encoding/json/v2`, `mime`, `mime/multipart` and `net/http` | https://go.dev/doc/devel/release#go1.27.5, https://groups.google.com/g/golang-announce |
| GO3 | GO-2026-7038 (CVE-2026-97050): excessive memory from unused JSON errors in decoding, `encoding/json` `Decoder.Decode` and `Unmarshal`, introduced 1.27.0, fixed 1.27.5 | https://pkg.go.dev/vuln/GO-2026-7038, https://go.dev/issue/83251 |
| GO4 | `os/exec`: `Cmd.Cancel` runs when the command's context is done (by default `Process.Kill`, the process only); `Cmd.WaitDelay` bounds waiting for a child that doesn't exit or that exits leaving its I/O pipes open, then closes the pipes; `ErrWaitDelay` when a successful exit left them open; `StdoutPipe` must be read to the end before `Wait` | https://pkg.go.dev/os/exec |
| GO5 | `syscall.SysProcAttr` `Setpgid` starts the child in a new process group, `Setsid` in a new session | https://pkg.go.dev/syscall#SysProcAttr |
| GO6 | `os/exec`: a `Stdin` that isn't a file is copied by a goroutine, and `Wait` waits for it until EOF, a write error or `WaitDelay`; a `Stdout` that isn't a file is filled by a goroutine copying from an OS pipe, which `Wait` waits for even after `WaitDelay` closes the pipe. `io.Pipe` has no buffer, and `PipeReader.CloseWithError` makes pending and later writes fail (sre review round 3, Y1, Y2) | https://pkg.go.dev/os/exec, https://go.dev/src/os/exec/exec.go, https://pkg.go.dev/io#Pipe |
| T1 | GNU tar `--sort=name`, `--mtime`, `--owner`, `--group`, `--numeric-owner` | https://www.gnu.org/software/tar/manual/tar.html |
| M1 | GNU make 3.81 added the `and` and `or` functions | https://git.savannah.gnu.org/cgit/make.git/tree/NEWS |
