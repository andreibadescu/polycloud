# Runbook: the cleanup

How to read and answer the hourly cleanup: its run reports, its failures and their emails, stopping it when it
deletes the wrong thing, and its dry runs. The workflow is `.github/workflows/cleanup.yml`, the core is
`tools/cleanup/core/` with one adapter module per cloud in `tools/cleanup/<cloud>/`, and the values it works with are
in `contracts/cost-policy.yaml` and `contracts/cleanup-<cloud>.yaml`. The code is the source of truth for the exact
behaviour; the design is `docs/architecture/foundations.md` section 3.8 and the plan `docs/plans/cleanup-core.md`.

## 1. What it does

- **When:** every hour at minute 17, and whenever it is dispatched. Only one run goes at a time: a run that starts
  while another is running waits, and a newer waiting run replaces an older one.
- **The jobs:** `build` builds the core and the adapters, with no credentials, into one archive. `run` checks the
  archive against the build's SHA-256, unpacks it and runs the core, whose adapters get their cloud credentials
  through OIDC in the `cleanup` environment. `disable` runs only after a self-removal (below). `output-probe` runs
  only in a failure-test dispatch (section 8).
- **Which clouds:** those listed in the repository variable `LAB_ACTIVE_CLOUDS`. A create run lists a cloud only once
  its adapter exists on the default branch; a destroy run takes it off.
- **Hourly mode:** in each listed cloud it deletes lab resources whose `expires` time has passed, and unmarked
  resources of a billable type in a session scope once they are older than the grace period. It keeps what the
  cloud's contract excludes, what isn't the lab's, persistent resources (`expires=idle`) and live ones.
- **The idle wipe:** when the idle clock `LAB_LAST_SESSION_AT` is older than the idle period (`idle.period_days`), or
  missing while lab resources exist, it deletes everything the lab created, in the order of design 2.3: session
  resources, persistent data and exports, budgets, alerts and policies, the inventory, the other identities. A run
  stops at the first step that still holds something, and the next run continues. In the `idle.warning_hours` before
  the wipe is due, the first run of the UTC day fails, so an email warns.
- **Self-removal:** in a run that finds every listed cloud empty apart from the cleanup's own identities and what it
  never deletes, the core removes each cloud's cleanup trust and identity, and the `disable` job then disables the
  workflow, so nothing runs against a lab that is gone. `make create-all` and every session start enable it again.
- **The switch:** each cloud's `delete_enabled` in `contracts/cleanup-<cloud>.yaml`. Off or absent, nothing is deleted
  in that cloud; the report prints what would be deleted instead.

## 2. Reading a run report

The `run` job's "Clean up" step (or "Failure test") prints the report. Actions logs of this public repository are
public, so the report holds only lab names, types, regions, counts, codes and hashes.

- **The header line:** the command, the time, the idle clock (a time, `missing` or `malformed`), the due time and the
  mode (`hourly` or `wipe`).
- **Per cloud:**
  - `cloud <c>: mode …, deletion on|off[, dry run]`, then `inventory complete, <n> records` or
    `inventory failed: <reason>`;
  - `delete step <n> <type> <region> <who> <outcome>[ <code>]` for each deletion, or `would delete step …` when
    nothing is deleted (the switch off, or a dry run);
  - `kept <why> <type> <region> <hash>` for what is never deleted (`excluded <rule>`, `not-lab`, `refused <code>`)
    and for unmarked billable objects only reported (`unmarked-billable within grace` or `… persistent scope`);
  - `count <class> <type> <region> <n>` lines;
  - `call <inventory|delete|self-remove> … <ok|failed|timeout|skipped: deadline> <seconds>s`, one per adapter call,
    and `call github …` for the first-of-day check. The durations show which adapter is slow;
  - `adapter wrote <n> stderr lines, not shown`: an adapter's error output is never printed;
  - in a wipe, `empty` or `not empty: <n> objects at step <s>`, and the self-removal steps by name with `ok` or an
    error code.
- **The last line,** `cleanup: result success`, or `cleanup: result failure: ` and the reasons (section 3).
- **Who:** a lab resource prints as `<name> site <site> expires <expires>`, with the name only when it has the naming
  scheme's form (otherwise `name withheld <hash>`). Anything else prints only as a hash.
- **Hashes:** `h:` and the first 12 hexadecimal characters of the SHA-256 of the cloud code, a line feed and the
  object's full identifier (ARN, Azure resource ID, Google Cloud full resource name). To find the object behind a
  hash, list that type in that region of the cloud from the deploy container, and hash each identifier the same way,
  there too: `printf '%s\n%s' <cloud> '<identifier>' | sha256sum | cut -c 1-12`. Write hashes, never identifiers,
  into issues and incident notes.

## 3. The result line, reason by reason

A failed run emails the owner. Each reason in the result line, and what to do:

- **`cloud list malformed`:** `LAB_ACTIVE_CLOUDS` isn't a list of cloud codes. No cloud was touched, and every run
  fails. Fix the variable: cloud codes (a lowercase letter, then 1 to 11 lowercase letters or digits) joined by `,`,
  no spaces, no duplicates; empty means none.
- **`no adapter <c>`:** `<c>` is listed, but the build has no `cleanup-<c>`, because `tools/cleanup/<c>/` with its
  `go.mod` and `cmd/cleanup-<c>/` isn't on the default branch. The other clouds were still processed. Merge the
  adapter, or, if nothing of the lab is left in `<c>`, take `<c>` off the variable.
- **`contract invalid <c>`:** `contracts/cleanup-<c>.yaml` is missing, or fails its schema or its checks, so nothing
  was deleted there. The lines under `cloud <c>: contract invalid` name each problem. Fix the file on the default
  branch.
- **`inventory failed <c>`:** the adapter's listing failed, timed out, broke its output limits or wrote something
  invalid, so nothing was decided or deleted there. Read `inventory failed: <reason>` and the call line. A
  credential problem, such as an OIDC trust that doesn't match, fails every run until the identity is fixed.
- **`teardown missed <c>`:** an hourly run deleted something expired, or unmarked and billable, that a teardown left
  behind. Find what from the `delete step` lines (a lab label names its site and expiry; an unmarked object shows
  only its type, region and hash), and fix the teardown that missed it.
- **`deletion failed <c>`:** a deletion was refused, or the adapter stopped before answering it. Read the code on the
  `delete step` line, find out in that cloud why, and let the next run retry. While a lab object can't be deleted,
  a wipe can't finish.
- **`deletion off <c>`:** a wipe is due, and `<c>` holds something to delete, but its switch is off. Turn the switch
  on (section 7), or finish that cloud with `make destroy CLOUD=<c>`.
- **`idle clock malformed`:** `LAB_LAST_SESSION_AT` isn't a valid time, or is more than 10 minutes ahead. The run
  stays hourly and never wipes on it. Find out who wrote it; `make create-all` or a session start writes it again.
- **`self-removal failed <c>`:** a self-removal step or call failed, or `self_removal=true` couldn't be written. With
  a `call self-remove` line in the report, the workflow is being disabled: finish that cloud with
  `make destroy CLOUD=<c>`. With no such line, nothing was removed, and the next run tries again.
- **`idle wipe due at <due>: start a session or run make create-all before then`:** the warning, once a UTC day:
  the lab wipes at `<due>`. If the lab is still wanted, start a session or run `make create-all` before then.
- **`listed refusal <c>`:** an unmarked object was refused with a code its contract lists, for its type, as a
  provider default that can't be deleted. Once a UTC day. Nothing to do if the object is that default: it blocks
  nothing.
- **`failure test`:** a `fail_test` dispatch (section 8). Confirm that the email arrived.
- **`deadline reached`:** a call was skipped, or self-removal postponed, because it wouldn't end before the run's
  deadline. Read the call lines' durations. One run that ran out of time continues an hour later; a cloud skipped run
  after run needs its slow adapter call fixed.
- **`wipe overdue <c>`:** `<c>` still isn't empty `idle.warning_hours` after the wipe was due, so a deletion never
  finishes. Once a UTC day. Find the step and the `pending` objects in the report, find out in that cloud what blocks
  their deletion, then let the next run continue, or finish the cloud with `make destroy CLOUD=<c>`.
- **`idle clock missing: wiping`:** the clock is missing while lab resources exist, so the lab is wiping. Every run
  fails. Find out why `LAB_LAST_SESSION_AT` is missing: deleted by hand, or cleared by a writer's bug. If the lab is
  still wanted, `make create-all` writes it again and the next run is hourly. Letting the wipe finish instead means
  one email a run until it self-removes and the workflow is disabled.

Once runs have failed for `cleanup.max_staleness_hours`, the session gate refuses new sessions until a run succeeds.
After a missing-clock wipe, `make create-all` is the way back.

## 4. Stopping the cleanup when it deletes the wrong thing

Design section 5, "the cleanup job deletes the wrong thing":

1. Disable the workflow on its Actions page.
2. Cancel every run of `cleanup.yml` that hasn't completed: the queued, waiting and pending ones first, the one in
   progress last. Disabling doesn't cancel runs that already exist, and a pending run waiting behind the running one
   would start as soon as that ends and delete again.
3. Check that the Actions page lists no run of it still to run.
4. A deletion request already sent to a provider can't be recalled.
5. Every session start and `make create-all` enables the workflow again, so until a fix lands, the lasting stop is that
   cloud's switch, turned off by a fast-path change (an incident exception to design 3.8's "stays on"). That cloud then
   deletes nothing, a due wipe fails every run there with `deletion off <c>`, and the session gate refuses sessions
   there.
6. Keep the run, a UTC timeline and a blameless postmortem in `evidence/incidents/<id>/`, with the report's hashes and
   never identifiers, as `secret-leak.md` does.

## 5. Failures without a result line

- **A setup error (exit 2):** the run touched no cloud, and its log has one `cleanup: <error>` line and no result line.
  It happens every hour, each time with an email, until fixed, and after `cleanup.max_staleness_hours` the session
  gate refuses too. The usual cause is another package changing a file the core reads at run time (the cost policy,
  `infra/modules/naming/rules.yaml`, the sites, the tenants or the two schemas) into something the core's reader or
  checks refuse. `make cleanup-check` reproduces it, and the fix lands on the default branch, which the next scheduled
  run builds.
- **The `build` job failed:** nothing ran in any cloud. Read the build log, fix, and let the next hourly run go.
- **The verify-and-unpack step refused:** the downloaded archive doesn't match the digest the build job gave, or the
  digest is malformed. That can be tampering: don't re-run. Check the build job's log and output, and hand it to the
  security engineer.
- **The `disable` job failed after a self-removal:** disable the workflow by hand on its Actions page, then run
  `make destroy CLOUD=<c>` for any cloud whose self-removal step failed in that run.
- **Runs that timed out or were cancelled** send no email. They show only as grey (cancelled) runs on the Actions page,
  or as the session gate refusing because the last successful run is too old. So check the page whenever the gate
  refuses.

## 6. After a wipe

The workflow disables itself once the wipe has removed the cleanup's own identities. The repository, its variables
and the local Terraform states stay. `make create-all` builds the lab again and enables the workflow.

## 7. Dry runs and the switch

Dry runs go through the deploy container, with `make deploy-exec`, which runs the cleanup only inside a run whose
lab identity check has passed, since the core can't tell which account an adapter reaches:

- `make deploy-exec TOOL=cleanup ARGS='run --dry-run --clouds <c> --clock <now>'`, with `<now>` the current time
  in the form `2026-12-11T09:00:00Z`, shows what an hourly run would delete there. A `--clock` older than the idle
  period, or `--clock missing` while lab resources exist, shows the wipe's decisions instead;
- `make deploy-exec TOOL=cleanup ARGS='destroy --dry-run --clouds <c>'` shows what `make destroy` would delete.

Both pass (exit 0) with the switch still off, since a dry run never fails on `deletion off`. They fail only when an
adapter, a contract or an inventory is wrong, or, for `run`, when its deadline is reached; a `run` with another
`--clock` also fails on the reasons that clock would give a scheduled run (a malformed clock, the warning, a
missing-clock wipe). Each cloud's switch is set once, by a fast-path change, after that cloud's first dry run passes,
and stays on.

## 8. Checking that failure emails arrive

On the workflow's Actions page, "Run workflow" with `fail_test` ticked. That run is a dry run that always fails:

- the run ends `failure`, and its failing step is "Failure test" in the `run` job;
- `output-probe` runs, which shows that a failed run job's outputs reach a later job, as `disable` needs; `disable`
  is skipped;
- the log's mode lines all say `dry run` (or no cloud is listed), no line starts with `delete step` or `call delete`,
  and the result line holds `failure test`;
- the failure email reaches the owner. Scheduled runs email the user who last enabled the workflow, which
  `make create-all` and every session start do as the owner; a dispatched run emails whoever dispatched it.

## 9. What it never does

- Print identifiers, names of anything that isn't the lab's, object properties, adapter error output or API answers.
- Upload a report or an inventory: its only artefact is the archive of binaries, kept for one day.
- Read Terraform state, or anything outside its archive and its environment.
- Delete in a cloud whose switch is off, delete what its contract excludes, or delete an unmarked object of a type
  that isn't billable.
