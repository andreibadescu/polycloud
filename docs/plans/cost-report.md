# Plan: cost-report

- **Owner:** finops-engineer. **Consulted:** security-engineer, sre.
- **Status:** revised on 2026-12-11 for `owner-decisions-1.md` item 1: `activate-tags` asks AWS for a tag backfill
  when a session started before the tags' activation took effect (3.13). Revised again on 2026-12-11 for the three
  round-1 reviews (plan-reviewer, security-engineer, sre), then for the round-2 to round-5 reviews.
  Every design change the plan needs is listed in section 9 item 1 for the next design amendment.
- **Facts** were checked at the sources listed at the end, in December 2026. **No new version is pinned.** The tool is
  one Go module with no dependencies, built and tested in the `go` image already in `containers/images.lock` (Go
  1.27.4). Its workflow reuses the `actions/checkout` commit that `address-plan.yml` already pins. At run time it
  calls the cloud CLIs already pinned in the `infra` image: aws-cli 2.43.2, azure-cli 2.94.0 and google-cloud-cli
  594.0.1 (`containers/pins.yaml`).
- **Stages:** two, because the package is too big for one coder in one context (3.1).

## 1. Goal, requirement IDs, done when

**Goal:** The session cost report per section 3.9, reading each provider's FOCUS export (the Google Cloud dataset
found by its pattern in the active persist project, with the standard-export fallback) and writing per-site and
per-tenant cost before and after credits, the unattributed line, measured or estimated labels, and the after-end
check run in a close run.

**Requirement IDs:** COST-5, COST-6, OBS-7, COST-1.

**Done when:**

- D1. in the go container, FOCUS fixtures for the three providers and a Google Cloud standard-export fixture give the
  expected totals per site and per tenant, before and after credits, including the unattributed line
- D2. every figure in cost.md is labelled measured or estimated, with the data timestamp
- D3. the after-end check fails on a fixture with session-tagged cost after the session end plus margin, and passes
  otherwise
- D4. the activate-tags step, against a fake Cost Explorer API, retries while the keys haven't appeared and succeeds
  once they have, and makes only one status call per run once they are active
- D5. the export-check step, against fixture datasets, reports while either export table has no rows, passes once
  both have, and fails when neither has rows a day after the console step
- D6. Cloud proof, needs the AWS account at least 24 hours after its baseline was built, spend $0, a close run
  activates the mandatory cost allocation tags, and the next run finds them active
- D7. Cloud proof, needs the first approved session in that cloud, the report for that session matches the
  provider's console total for the session tag within one cent, and the after-end check passes

**How the plan meets D6.** D6 is the design's wording, kept as written. `activate-tags` behaves the same in a
`session` and a `close` run (3.13), so whichever run first finds the keys inactive activates them. A `close` run needs
a session to close, so in practice activation happens at the start of the first AWS session, in its `session` run
(3.19). That session's `close` run is then the one that checks them and finds them active. If the keys hadn't
appeared yet at the session's start, the `close` run is the one that activates them, and the next run finds them
active. C1 proves whichever path the account takes (section 6).

**Paths the package may change:** `tools/cost-report/**`, `make/cost-report.mk`, `.github/workflows/cost-report.yml`,
`docs/plans/cost-report.md`. Nothing else: no change to the `Makefile`, `contracts/`, `containers/` or another
package's fragment.

## 2. Inputs relied on

- **Design** (`docs/architecture/foundations.md`):
  - 3.9: the three inputs, how each is found, `activate-tags` and `export-check` in every `close` and `session` run,
    the output files and what they give, and the after-end check in the `close` run.
  - 3.7: the run kinds; session end writes the estimated report; the `close` run, the next day, writes the measured
    report and runs the after-end check, and changes nothing but cost reads and AWS tag activation.
  - 3.10: the deploy container, which runs only binaries that `make tools-build` built without credentials, through
    `make deploy-exec TOOL=<name> ARGS=…`, and mounts the closed session's `evidence/runs/<session-run-id>/` writable
    in a `close` run.
  - 2.3 (the idle wipe, which deletes the exports and the cost-read identities once the idle period has passed
    since the idle clock was last set at a session's start or end), 2.7 (session cost; gross and net budgets; the
    credit treatment of each provider), 2.8 (the cost-read identities:
    the AWS cost-read role, read-only apart from `ce:UpdateCostAllocationTagsStatus`; the owner on Azure; the owner
    impersonating the cost-read service account on Google Cloud), 2.9 (scopes; the `persist` project found by label),
    2.12 item 6 (the Google Cloud console step for both exports), 3.1 (one Go module per tool; `testdata/`), 3.2
    (sites and tenants), 3.4 (tags, the marking check, fallbacks), section 4 (Cost Explorer calls are billed; the
    BigQuery free tier [S26]; cost-report's proofs come after `session-lifecycle` and the cloud's account package),
    section 5 (the FOCUS Preview risk).
- **Decisions:** 0003 (one tag parser; `activate-tags` retries until the keys are active), 0007 (Go, recorded
  fixtures, binaries built without credentials), 0008 (session cost from FOCUS, grouped by `session`, `site` and
  `tenant`; Google's standard export as the fallback; the report is final a day or two after a session), 0013
  (`activate-tags` is code; the next `close` or `session` run checks that the Google exports deliver rows).
- **Owner decision** (`.work/cost-report/owner-decisions-1.md` item 1, option B, 2026-12-11): `activate-tags` asks
  AWS to backfill the cost allocation tags when the session started less than 24 hours after their activation, so
  the first AWS session after an activation is attributed too (COST-6), without changing the session gate. It adds a
  write permission (3.19) and changes design 3.9, which the next design amendment records.
- **`naming-tags` plan:** 3.3 (the YAML rules every contract follows), 3.5 and 3.6 (the run schema: `closes`, and
  `checks` as a map of step name to `pending`, `passed` or `failed`), 3.7 (`rules.yaml`: `tag_keys`,
  `patterns.session_id`), 3.11 (the marking check ignores `Name`, `aws:` and `goog-` keys; the project rule: exactly
  one active `persist` project linked to the pinned billing account), 3.13 (`cost_report.after_end_margin_hours`:
  aws 2, gcp 2, none for Azure), 3.17 (`aws-account` creates an hourly FOCUS export), section 9 items 8 (billing
  currency) and 16 (the Azure after-end rule, handed to this package).
- **`address-plan` plan 3.2:** the precedent for a standard-library tool with its own strict YAML-subset parser.
  `contracts/sites.yaml` gives each site's `provider` and `status`.
- **`dev-images` plan 3.2, 3.7 and 3.14 and the `Makefile` header (`repo-skeleton`):** `RO_RUN`, `GO_IMAGE`,
  `--network none`, the recipe flag allowlist, offline Go builds, `HELP.<target>`, and the lexical rules for GNU Make
  3.81.
- **`secret-scanning` plan:** every commit passes the hooks; a finding stops the coder, who never adds a suppression
  unreviewed (its 3.8).
- **Contracts read at run time:** `contracts/accounts/{aws,azure,gcp}.yaml`, `contracts/sites.yaml`,
  `contracts/tenants.yaml`, `contracts/cost-policy.yaml` and `infra/modules/naming/rules.yaml` (3.4).
- **Follow-ups taken from `.work/state.yaml`:** the Azure after-end rule (naming-tags section 9 item 16, here 3.9),
  and the billing-currency follow-up (naming-tags section 9 item 8): the report never adds amounts in different
  currencies (3.15).
- **Packages not merged yet** whose outputs this plan relies on: `cloud-credentials`, `session-lifecycle`,
  `aws-identity`, `aws-account`, `azure-account`, `gcp-identity`, `gcp-account`. What each must provide is in 3.19.

## 3. Approach

### 3.1 Stages

| Stage | Delivers | Proves |
|---|---|---|
| 1 | The module, `check.sh` (without the two build lines of 3.18), the YAML subset, contracts and record, money, rows, attribution, aggregation, labels, the after-end rule, the FOCUS CSV reader, the Google query text and row mapping, the renderers, the golden files, `make/cost-report.mk` and the workflow | D1, D2, D3 on fixture files |
| 2 | The CLI runner with its error codes and its fake, the cloud reads and identity checks for the three providers, `activate-tags` with its backfill and `aws-tags.json`, `export-check`, the four subcommands end to end, `cmd/cost-report`, the build lines of `check.sh` | D4, D5, and D1 to D3 again through the commands |

Each stage ends with `make cost-report-check` and `make lint` passing, and is its own commit (or more) on
`wp/cost-report`. Stage 2 reads stage 1's packages. A coder who finds this plan wrong stops and reports instead of
improvising.

### 3.2 Files

All under `tools/cost-report/` unless the path says otherwise. Every `.go` file but `main.go` has its `_test.go`.

| Path | Stage | What |
|---|---|---|
| `go.mod` | 1 | `module github.com/andreibadescu/polycloud/tools/cost-report`, `go 1.27`, no `require`, so no `go.sum` |
| `check.sh` | 1, 2 | `check` and `evidence` (3.18) |
| `internal/yamlsub/parse.go` | 1 | The strict YAML subset (3.4) |
| `internal/contracts/contracts.go`, `record.go` | 1 | Accounts, sites, tenants, cost policy, tag keys; the session record (3.4) |
| `internal/cost/money.go` | 1 | Decimal amounts and timestamps (3.5) |
| `internal/cost/row.go`, `attribute.go`, `aggregate.go`, `label.go`, `afterend.go` | 1 | The normalised row, attribution, sums, labels, the after-end rule (3.5 to 3.9) |
| `internal/source/focuscsv.go` | 1 | AWS and Azure FOCUS CSV to rows (3.10, 3.11) |
| `internal/source/gcpsql.go`, `gcprows.go` | 1 | The two Google queries as fixed text, and their JSON output to rows (3.12) |
| `internal/render/json.go`, `markdown.go` | 1 | `cost.json` and `cost.md` (3.15) |
| `internal/cli/runner.go`, `errcode.go` | 2 | The CLI runner, and the error code taken from a failed call's stderr (3.16) |
| `internal/cli/clitest/fake.go` | 2 | The fake runner and the fake Cost Explorer, for tests only (3.16) |
| `internal/cloud/aws.go`, `azure.go`, `gcp.go` | 2 | Finding and reading each export (3.10 to 3.12) |
| `internal/cloud/tags.go`, `exportcheck.go` | 2 | `activate-tags` with its backfill and `aws-tags.json` (3.13), and `export-check` (3.14) |
| `internal/app/app.go` | 2 | Subcommands, flags, exit codes, the clock (3.3) |
| `cmd/cost-report/main.go` | 2 | `os.Exit(app.Main(os.Args[1:], os.Stdout, os.Stderr))` |
| `testdata/**` | 1, 2 | Fixtures and golden files (3.17) |
| `make/cost-report.mk` | 1 | 3.18 |
| `.github/workflows/cost-report.yml` | 1 | 3.18 |

Only the standard library is used. `clitest` sits outside `testdata/` so `go vet` covers it; it isn't a `cmd/<name>`
package, so `make tools-build` never builds it into `build/bin/`.

### 3.3 The command line

```text
cost-report report        --repo <worktree> --record <session run.yaml> [--gcp-source auto|focus|standard]
cost-report after-end     --repo <worktree> --record <session run.yaml> [--gcp-source auto|focus|standard]
cost-report activate-tags --repo <worktree> --record <session run.yaml>
cost-report export-check  --repo <worktree>
```

- `--repo` is the worktree's path inside the deploy container. The tool reads `<repo>/contracts/…` and
  `<repo>/infra/modules/naming/rules.yaml` from it, and writes nothing there.
- `--record` is the session's `run.yaml`: in a `session` run its own, in a `close` run the closed session's. `report`
  writes `cost.json` and `cost.md` in the same directory (3.15), and `activate-tags` writes `aws-tags.json` there
  (3.13), which `report` and `after-end` read.
- `--gcp-source` defaults to `auto` (3.12).
- Flags are parsed with Go's `flag` package, `ContinueOnError`. An unknown subcommand or flag, a missing required one,
  or a repeated one exits 2.
- `report` and `after-end` read the providers in the record's `clouds`; a record without `clouds` (a session at `bm`
  or `mac` sites only) reads none. `activate-tags` is AWS only and `export-check` Google Cloud only: the caller runs
  each only when that cloud is in the run's `clouds` (3.19).

**Exit codes:**

| Code | `report` | `after-end`, `activate-tags`, `export-check` |
|---|---|---|
| 0 | Both files written | Passed |
| 1 | – | Failed: a finding (3.9, 3.13, 3.14) |
| 2 | Error. A shared input failed (usage, the record, a shared contract, writing the files): nothing written, earlier files kept. Or a provider couldn't be read: both files written, that provider with the status `error` (3.15) | Error: usage, a contract, an identity check, a CLI call, or a parse failed; for `after-end`, also a provider's `error` while no provider failed (3.9) |
| 3 | – | Pending: not decidable yet (3.9, 3.13, 3.14) |

**Provider errors.** In `report` and `after-end`, a failure that belongs to one provider (its account contract, its
identity check, its discovery, a CLI call, a download or a parse of its data) makes only that provider's result
`error`. The other providers are still read, decided and written or printed, so one cloud's broken read never hides
another's result. Where 3.10 to 3.12 say "exit 2", `report` and `after-end` record that provider's `error`, print
its line on stdout with the failed step, CLI and code (such as `report azure: error, az storage blob list failed,
code AuthorizationPermissionMismatch`), and go on; `activate-tags` and `export-check`, which read one provider only, exit 2. Usage, the record, the shared contracts
(`sites.yaml`, `tenants.yaml`, `cost-policy.yaml`, `rules.yaml`) and writing the outputs stay errors of the whole
command.

For `activate-tags`, codes 0, 1 and 3 reflect the tag keys only. The backfill's state is in its stdout and
`aws-tags.json`, and holds back AWS's measured label and after-end decision instead (3.8, 3.9). A failed backfill
call exits 2, like any failed CLI call (3.13 step 5).

**Output:** stdout has one line per step and provider, such as `after-end azure: pending, 0 findings, data-settling
until 2026-12-20T00:00:00Z`. It is built only from the closed vocabulary of 3.15, counts, timestamps, site codes and
the seven tag key names. stderr names the step and one of:

- a repository file by its path under `--repo` (or the record by its own path, which is already public), with the
  field and line;
- a downloaded file by provider, month and index only, such as `aws data file 2 of 3, 2026-12` or `azure manifest 1
  of 2, 2026-12`, with the column and row. Never by its S3 key, blob name or URI, which are values read from the
  cloud;
- the CLI and subcommand that failed, with its error code (3.16).

Each message is the tool's own fixed text, such as `row 14, column BilledCost: not a decimal amount`. The text of a
parser or library error (`time.Parse`, `strconv`, `encoding/json`, `os`, `os/exec`) is never printed, since such
errors quote their input or paths. Neither stream ever holds another value read from a cloud or a file. Both are
public evidence, since `session-lifecycle` keeps them in the run's evidence directory (3.19), and a test checks them
on the success and error paths (3.17, `TestPublicStreams`).

### 3.4 Contracts and the session record

**The YAML subset.** Every file the tool reads follows naming-tags plan 3.3. `internal/yamlsub` parses exactly that,
into a tree of mappings, sequences and string scalars with line numbers, and rejects everything else:

- **Lines:** ASCII only (no tab, CR, NUL or byte-order mark), each blank, a comment (`#` as the first non-space
  character), or content. A trailing space is an error.
- **Content:** `key: scalar`, `key:` followed by a more-indented block, `- scalar`, `- key: scalar` or `- key:`
  (a sequence item that is a mapping, its further keys aligned with the first). An inline comment needs at least one
  space before `#`. Siblings share one indentation; a child is indented more than its parent; a sequence may sit at
  its parent key's indentation or deeper, consistently within one sequence.
- **Keys:** `^[A-Za-z_][A-Za-z0-9_-]*$` (sites.yaml has `homelab-services`, rules.yaml has `Name`). A key repeated in
  one mapping is an error.
- **Scalars:** double-quoted with no backslash and no `"` inside (`""` is the empty string); or plain, which doesn't
  start with any of `-?:,[]{}#&*!|>'"%@` or a backtick and holds neither `: ` nor ` #`.
- **Booleans:** the plain scalars `true` and `false`, lowercase, are booleans, which YAML 1.1 and 1.2 both read the
  same way. The real files use them: `rules.yaml` has `global: true` under several types, and `cost-policy.yaml` has
  `aws_include_credit: false` and `true`. Naming-tags 3.3 quotes only strings that YAML could read as another type,
  and never forbids booleans.
- **Other ambiguous plain scalars** are errors: any other form that YAML 1.1 or 1.2 would read as something other
  than a string or an integer (`True`, `TRUE`, `y`, `n`, `yes`, `no`, `on`, `off`, `null`, `~`, `010`, `1e3`, `1.5`,
  `0x10`), as in the `address-plan` parser.
- **Rejected:** anchors, aliases, tags, flow collections, block scalars, single quotes, `---`, `...`, `%`, a key with
  neither a value nor children, and an empty file.

Scalars are strings, apart from those booleans; the readers below convert the fields they use. None of the fields
the tool reads is a boolean, so a reader that finds a boolean where it expects a string, an integer or a code
refuses it, giving the file and line. Errors give the file and line, never the text.

**What is read:**

| File | Fields | Checks |
|---|---|---|
| Session `run.yaml` | `id`, `kind`, `started_at`, `ended_at`, `expires_at`, `clouds`, `sites` | `id` matches `patterns.session_id`; `kind` is `session`; `started_at`, `ended_at` (optional) and `expires_at` (required, as in the schema's session branch) match the schema's patterns [naming-tags 3.5], and `ended_at` and `expires_at` are each later than `started_at`; `clouds` items in `aws`, `azure`, `gcp`, unique; `sites` items match SITE. Full schema validation is `session-lifecycle`'s, before the container starts (naming-tags 3.17) |
| `contracts/accounts/aws.yaml` | `account_id` | `^[0-9]{12}$`; empty is an error, only when AWS is used |
| `contracts/accounts/azure.yaml` | `tenant_id`, `subscription_id` | lowercase GUIDs; empty is an error, only when Azure is used |
| `contracts/accounts/gcp.yaml` | `billing_account_id` | `^[0-9A-Z]{6}-[0-9A-Z]{6}-[0-9A-Z]{6}$`; empty is an error, only when Google Cloud is used |
| `contracts/sites.yaml` | `sites.<code>.provider`, `.status` | the active sites per provider code `aws`, `az`, `gcp` |
| `contracts/tenants.yaml` | the keys of `tenants` | the tenant codes, in file order |
| `contracts/cost-policy.yaml` | `currency`, `cost_report.after_end_margin_hours.<provider>`, `cleanup.max_staleness_hours`, `idle.period_days` | margins and the staleness: integers 0 to 24; the idle period: an integer 1 to 30 |
| `infra/modules/naming/rules.yaml` | `tag_keys`, `patterns.session_id` | `tag_keys` must be exactly `project, session, site, tenant, package, stack, expires` (design 3.4), else exit 2 |

**The session's end** (`end`) is the record's `ended_at`. A record without one (a session that crashed or was
aborted before session end wrote it) uses its `expires_at` instead. Every session record has it (the schema's
session branch), and the cleanup deletes the session's resources once it has passed (design 3.8). `report` and
`after-end` say which one they used, in stdout, in `cost.json` (`window.end_source`) and in `cost.md` (3.15). The
**window end** is the earlier of `end` and the run's own time.

### 3.5 Rows, amounts and timestamps

Every source becomes the same normalised row: provider, charge period start and end (UTC), billing currency, the
values of the `session`, `site` and `tenant` tags as read (3.6), a **gross** amount (before credits) and a **credit**
amount (zero or negative).

- **Amounts** match `^-?[0-9]+(\.[0-9]+)?([eE][-+]?[0-9]+)?$` and are parsed into `math/big.Rat`, so sums are exact.
  Anything else (empty, `1/2`, `NaN`, `Inf`, a thousands separator) is a parse error. Rounding is half away from zero:
  to 2 decimal places in `cost.md`, to 10 in `cost.json`. A rounded negative zero prints as `0.00`.
- **Charge period timestamps** in CSV accept `YYYY-MM-DDTHH:MM:SS[.f{1,9}]Z` and `YYYY-MM-DD HH:MM:SS[.f{1,9}]`, read
  as UTC. **CLI metadata timestamps** (S3 and blob `LastModified`) accept RFC 3339 with any offset, converted to UTC.
  **Cost Explorer timestamps** (`LastUpdatedDate` [W6]; `RequestedAt`, `CompletedAt` and `BackfillFrom` [W14]) are
  date-times with an offset, `^[0-9]{4}-[0-9]{2}-[0-9]{2}T[0-9]{2}:[0-9]{2}:[0-9]{2}(Z|[+-][0-9]{2}:[0-9]{2})$`,
  converted to UTC. A malformed one gives the backfill state `error` (3.13 step 5), since only the backfill reads
  them; which history fields may be missing is in 3.13 step 5. BigQuery output is formatted by the query itself (3.12). An end not after its start is a parse error.
- **The billing currency** of every row, from every source, must match `^[A-Z]{3}$`, an ISO 4217 code as FOCUS
  specifies for `BillingCurrency` [C2]. Anything else is a parse error (exit 2), so only such a code can reach an
  output (3.15).
- **The read range** runs from the record's `started_at` to the run's own time. Rows whose charge period doesn't
  overlap it are skipped, in every source.
- Rows are streamed: only the sums and the after-end findings are kept.

### 3.6 Attribution

**Reading the three tag values of a row:**

| Provider | Keys accepted for `k` in `session`, `site`, `tenant` | Why |
|---|---|---|
| AWS | `k`, `user:k` and `user_k`, exact case | AWS documents no key form for FOCUS `Tags`. The FOCUS spec leaves a single user-defined scheme unprefixed [C1]; AWS's cost allocation report prefixes `user:` [W9]; CUR 2.0's map keys are reported as `user_<key>` [E2] |
| Azure | `k` in any case | Azure tag names are case-insensitive [S2] |
| Google Cloud | `k`, exact | Labels are lowercase [S3] |

When more than one accepted key is present with different values, that tag is a **conflict**. Values that aren't
strings are ignored.

**Classifying a row:**

1. **Session row:** its `session` value equals the record's `id`, with no conflict on `session`.
2. **Other:** its `session` value is `persistent` or another valid session ID. Ignored.
3. **Unattributed candidate:** anything else (no `session` value, a conflict on it, or a value matching neither
   `persistent` nor `patterns.session_id`).

**Session rows** count wherever they fall in the read range, including after the end, which the after-end check
judges (3.9). Their **site** is the value when it is an active site in `sites.yaml` of the row's provider (`aws`,
`az` or `gcp`), and `unknown` otherwise, a conflict included. Their **tenant** is the value when it is a code in
`tenants.yaml`, and `unknown` otherwise.

**Unattributed** rows are the candidates whose charge period overlaps the session window, `period start < window
end` and `period end > started_at` (the window end of 3.4), and lasts **at most one day**. Hourly rows count whole,
and Azure's daily rows count for the whole UTC day (3.15 says so in `cost.md`).

**Untagged period charges** are the candidates that overlap the window the same way but last **longer than a day**,
such as tax, fees or credits that a provider writes for a whole billing period. Each one overlaps every session in
that period, so counting it in each session's unattributed line would repeat the month-to-date amount in every
report, and in the `All providers` line. So they go on a line of their own per provider, which no total includes
(3.15). V0 (b) records which charge categories use such periods. Session rows longer than a day are still the
session's own cost, and count in its site and tenant like any session row.

The `Name` tag, `aws:` and `goog-` keys and every other key are ignored (naming-tags 3.11). Raw tag values never reach
an output (3.15).

### 3.7 Before and after credits

| Source | Gross (before credits) | Credit | After credits |
|---|---|---|---|
| AWS FOCUS | `BilledCost` of rows whose `ChargeCategory` isn't `Credit` | `BilledCost` of rows whose `ChargeCategory` is `Credit` | gross + credit |
| Azure FOCUS | the same | the same | gross + credit |
| Google Cloud FOCUS | `BilledCost` − Σ `x_Credits.Amount` | Σ `x_Credits.Amount` | `BilledCost` |
| Google Cloud standard | `cost` | Σ `credits.amount` | gross + credit |

- FOCUS's charge categories are `Usage`, `Purchase`, `Tax`, `Credit` and `Adjustment` [C2]. Everything but `Credit`
  is cost before credits, refunds and tax included.
- Google writes `BilledCost` as `cost + credits.amount`, and the credits themselves in `x_Credits` [G1], so its
  FOCUS export has no `Credit` rows.
- **Azure's cost data doesn't factor in credits** [S44], so the free account's credit isn't in the export and its
  after-credit figures equal its before-credit ones. `cost.md` says so under the Azure section (3.15). Any `Credit`
  rows Azure does write are handled as on AWS.
- **A credit row is attributed by its own tags, like any row.** An untagged credit of at most a day in the session
  window goes to the unattributed line, as a negative after-credit amount; a longer one goes to the untagged period
  charges (3.6). AWS applies credits at the bill level [E3], so its credits may all be unattributed: section 9
  item 6.

### 3.8 The data timestamp and the measured or estimated label

**Data timestamp (`data_as_of`), per provider:**

- AWS: the newest S3 `LastModified` of the manifests read (3.10);
- Azure: the newest blob `lastModified` of the manifests read (3.11);
- Google Cloud: `MAX(x_ExportTime)` of the FOCUS table, or `MAX(export_time)` of the standard table: the time of the
  latest append [G1][G2].

A provider with no manifest for any month read (AWS, Azure) or no row at all (Google Cloud) has the status
**no-data**: its section in `cost.md` says no export data has been delivered yet, and it has no figures.

**Label:** a provider's figures are **measured** when the run's time is past the session's `end` (3.4) and
`data_as_of ≥ end + settle`, and **estimated** otherwise. `settle` is the provider's documented data latency:

| Provider | Settle | Source |
|---|---|---|
| AWS | 24 h | Data Exports refresh at least once a day [S11][W2] |
| Google Cloud | 24 h | Cost data typically within a day, sometimes later, with no upper limit documented [S63] |
| Azure | 72 h | Pay-as-you-go cost data can be up to 72 hours late [S62]; budgets' data 8–24 hours [S9]. The tool can't tell the offers apart without another call, and a late "measured" is safe where an early one isn't |

**AWS also needs its tags final.** AWS cost data carries the session tags only once the keys are active and, for a
session that started before their activation took effect, once the backfill has reached the data (3.13). So AWS's
figures are measured only when, besides the rule above, `aws-tags.json` next to the record shows the seven keys
active and a backfill state of `not-needed`, or `completed` with `data_as_of ≥ completed_at + 24 h`, since Data
Exports take up to a day to refresh after a backfill [W11]. Otherwise they are estimated, with one reason from a
closed set, each with the earliest time it can clear where one is known (3.9 prints it while it is still ahead):

| Reason | When (3.13) | Earliest time |
|---|---|---|
| `no-tag-record` | the file is missing or unreadable | – |
| `keys-not-active` | a key isn't active | – |
| `backfill-deferred` | backfill state `deferred` | `effective_by`, when known |
| `backfill-waiting` | state `waiting`, with no failed request before it | `next_request_at` |
| `backfill-failed` | state `waiting` or `requested` after a failed request (`previous_failed`) | `next_request_at` while waiting |
| `backfill-requested` | state `requested`, with `previous_failed` false | – |
| `backfill-error` | state `error`: a backfill call failed | – |
| `backfill-settling` | state `completed`, with `data_as_of < completed_at + 24 h` | `completed_at + 24 h` |

So a session-end report is always estimated, as design 3.7 says, and a `close` run labels each provider by its own
data. **Totals across providers** are measured only when every provider in the record's `clouds` has data and is
measured; their data timestamp is the earliest provider's.

### 3.9 The after-end check

It uses the session's `end` (3.4): `ended_at`, or `expires_at` for a record without one. So a session that crashed
before its end was written is still checked, against the expiry past which the cleanup deletes its resources. When
`expires_at` stands in, stdout says so in one line, such as `after-end: no ended_at, end from expires_at
2026-12-16T02:00:00Z`.

**The cutoff** depends on each row's own length:

- rows of at most 1 hour: `cutoff = end + margin`, with the provider's `cost_report.after_end_margin_hours` from the
  cost policy (aws 2, gcp 2). A provider with hourly rows and no margin in the policy is an error, exit 2;
- longer rows (Azure's daily rows, naming-tags section 9 item 16): `cutoff = end`. A daily row starts at midnight, so
  any session-tagged cost on a UTC day after the end day fails, and cost on the end day itself doesn't;
- **when `expires_at` stands in,** both cutoffs also add the cost policy's `cleanup.max_staleness_hours` (3). The
  margin assumes a teardown that finished at `end`. A crashed session's resources are instead deleted by the hourly
  cleanup after `expires_at`, and the cost policy accepts cleanup runs up to that many hours apart, for delayed or
  dropped scheduled runs (naming-tags 3.13; design 3.8). So cost within that lag is the cleanup working as designed,
  not a finding.

**A finding** is a session row with gross > 0 and `start ≥ cutoff`. Zero-cost rows and credit rows never fail.

**Decidable** means the provider's data has settled past the first period that could hold a finding:
`check_end = ceil_to_period(cutoff) + period`, with `period` 1 hour on AWS and Google Cloud and 1 day on Azure (each
export's granularity is enforced in 3.10 to 3.12), and the provider is decidable when `data_as_of ≥ check_end +
settle`. AWS is decidable only when its tags are also final (3.8), since a finding is found by its session tag.

**Per provider:** `error` if its read failed (3.3); else failed if it has a finding; else passed if decidable; else
pending. stdout gives one line per provider: the state, the number of findings, the start of the earliest finding's
period and the findings' sites (the closed set of 3.6: active site codes and `unknown`), such as `after-end aws:
failed, 1 finding from 2026-12-16T01:00:00Z, sites aws1`. An `error` line names the failed step and its CLI, field
or file and error code by 3.3 and 3.16, such as `after-end azure: error, az storage blob list failed, code
AuthorizationPermissionMismatch`. A pending line adds every unmet condition, from this closed set:

| Reason | When | Printed |
|---|---|---|
| `data-stale` | the provider is pending, and the run's time is more than its `stale_after` past its `data_as_of`, or past `end` when it has no data. It replaces `no-data`, `data-settling` and `backfill-settling`, which wait for data that isn't coming | `data-stale, data as of <data_as_of>, check the export` or `data-stale, no data delivered, check the export` |
| `no-data` | the provider has no data (3.8), and isn't stale | `no-data, check again after 24 h` |
| AWS tags reasons | AWS's tags aren't final (the table of 3.8); `backfill-settling` only when not stale | the reason, with `until <time>` where 3.8 gives one |
| `data-settling` | `data_as_of < check_end + settle`, and not stale | `data-settling until <check_end + settle>` |

- **Stale means stopped.** `stale_after` is the longest gap a healthy export can leave between two deliveries, with
  room to spare:

  | Provider | `stale_after` | Why |
  |---|---|---|
  | AWS | 48 h | Data Exports refresh at least once and up to three times a day [W2] |
  | Google Cloud | 48 h | The export loads data automatically throughout the day, and cost data typically arrives within a day [G13][S63] |
  | Azure | 72 h | A daily export runs once in each UTC day, at a time that varies with load, and a run can take up to 24 hours to complete [A2]. One run that finishes early on a day and the next that starts late on the following day and runs long can land up to 72 hours apart |

  So a `data_as_of` that hasn't moved for longer than that, or no delivery that long after the end, means the export
  has stopped, whatever the provider's settle time. Waiting doesn't fix a stopped export, so the line says to check
  it (3.19's runbook). On Azure this fires well before `close by` in most cases, where a rule based on its 72-hour
  settle time would fire only after it. The exception is an Azure export that stops in roughly the last day before
  Azure becomes decidable: it may be named only after `close by`, and `beyond-close-by` then tells the owner.
- **No time that has passed is printed.** A reason whose time isn't later than the run's time prints `, check again
  after 24 h` instead of `until <time>`, such as `data-settling, check again after 24 h`: its condition still holds
  though its usual time has passed. A reason without a time does the same.

For example: `after-end aws: pending, 0 findings, backfill-deferred until 2026-12-18T00:00:00Z`, or
`after-end aws: pending, 0 findings, keys-not-active, check again after 24 h`.

**Overall:** failed if any provider failed (exit 1), so a finding is never masked by another cloud's error; else
error if any provider erred (exit 2); else pending if any is pending (exit 3); else passed (exit 0). Under 3.19 a
failed or error result fails the run either way. Whenever any provider is still undecided, pending or `error`, the
overall line adds times to it, whatever the overall state, such as `after-end: pending, next close after
2026-12-20T00:00:00Z, close by 2026-12-22T22:41:07Z`, `after-end: failed, next close after …, close by …` or
`after-end: error, close by …`. A pending provider's **time** is the latest time on its line, where `check again
after 24 h` and `check the export` count as the run's time plus 24 hours.

- **next close after,** when any provider is pending: the latest pending provider's time. An `error` provider adds
  no time: it needs a fix first (3.19);
- **close by,** when any provider is pending or `error`: `ended_at`, or `started_at` for a record without it, plus
  the cost policy's `idle.period_days`. The idle clock is set at every session's start and end and by every `create`
  run, but not by a `close` run (design 2.3, 3.7). So the idle wipe, which deletes the exports and the cost-read
  identities, may start as early as that if no session or `create` run sets the clock again. After the wipe, no
  `close` run can decide (section 9 item 16). An `error` provider needs its fix before then too. **`close by`
  counts this session only.** Any later session or `create` run moves the real deadline to the idle clock
  (`LAB_LAST_SESSION_AT`) plus `idle.period_days`. The tool can't see that clock, so a later `close` run keeps
  printing this session's `close by`, even once it has passed, and the runbook checks the clock before giving up any
  decision (3.19);
- **`beyond-close-by`:** when `next close after` isn't earlier than `close by`: counting this session only, the next
  close that serves every pending provider may come after the idle wipe. If some pending provider's time is earlier
  than `close by`, the line then also gives **last useful close after** with the latest such time, such as `next
  close after 2026-12-22T23:00:00Z, close by 2026-12-22T22:41:07Z, beyond-close-by, last useful close after
  2026-12-22T12:00:00Z`: a `close` between those two times still decides those providers. The flag is a warning,
  never a verdict: 3.19's runbook first compares `next close after` with the real deadline, which a later session may
  have moved, and says what to do in each case.

**Worked example** (the fixture of 3.17): `ended_at` 2026-12-15T22:41:07Z, margin 2 h, so `cutoff` is
2026-12-16T00:41:07Z. The 00:00–01:00 row passes and the 01:00–02:00 row fails. `check_end` is 02:00, so AWS is
decidable from 2026-12-17T02:00:00Z. On Azure a row for 2026-12-16 fails; `check_end` is 2026-12-17T00:00:00Z, so
Azure is decidable from 2026-12-20T00:00:00Z. Without `ended_at`, `end` is `expires_at` 2026-12-16T02:00:00Z, and
the cleanup's 3 hours are added: `cutoff` is 07:00 for AWS and Google Cloud, `check_end` 08:00, and they are
decidable from 2026-12-17T08:00:00Z; Azure's `cutoff` is 05:00 on 12-16, its `check_end` 2026-12-18T00:00:00Z, and it
is decidable from 2026-12-21T00:00:00Z.

### 3.10 Reading AWS

Every call adds `--output json --no-cli-pager`. In order:

1. **Identity:** `aws sts get-caller-identity`. `Account` must equal `account_id`, and `Arn` must be
   `arn:aws:sts::<account_id>:assumed-role/pc-aws0-costread/<name>` with `<name>` matching
   `^[A-Za-z0-9+=,.@_-]{2,64}$`: the cost-read role, named by the naming module (`pc-<site>-<component>`, component
   `costread`). Otherwise exit 2 before any other call.
2. **The export, found by tag:** `aws bcm-data-exports list-exports --region us-east-1`, then for each export
   `aws bcm-data-exports list-tags-for-resource --resource-arn <arn> --region us-east-1` [W5]. Exactly one export must
   carry `project=polycloud`, `stack=aws0-account`, `session=persistent` and `expires=idle`; otherwise exit 2, printing
   the count.
3. **Its definition:** `aws bcm-data-exports get-export --export-arn <arn> --region us-east-1` [W4]. Required, else
   exit 2 naming the field (these are `aws-account`'s settings, 3.19):
   - `S3OutputConfigurations`: `Format` `TEXT_OR_CSV`, `Compression` `GZIP`, `OutputType` `CUSTOM`, `Overwrite`
     `OVERWRITE_REPORT` [W4];
   - `DataQuery.QueryStatement` reads `FROM FOCUS_1_2_AWS` with `TableConfigurations.FOCUS_1_2_AWS.TIME_GRANULARITY`
     `HOURLY`, or reads `FROM FOCUS_1_0_AWS`, which is always hourly [W1]. Source name `focus-1.2` or `focus-1.0`;
   - `S3BucketOwner`, when present, equals `account_id`;
   - `Name` matches `^[A-Za-z0-9_-]{1,128}$`; `S3Bucket` `^[a-z0-9][a-z0-9.-]{1,61}[a-z0-9]$`; `S3Region`
     `^[a-z]{2}(-[a-z]+)+-[0-9]$`; `S3Prefix` empty or `/`-separated segments of `[A-Za-z0-9._-]`, none `.` or `..`.
4. **The bucket's marking:** `aws s3api get-bucket-tagging --bucket <b> --expected-bucket-owner <account_id> --region
   <r>`: `project=polycloud` and `stack=aws0-account`, else exit 2.
5. **Manifests:** for each billing period from the month of `started_at` to the month of the run, `aws s3api
   get-object --bucket <b> --key <p>/<name>/metadata/BILLING_PERIOD=<YYYY-MM>/<name>-Manifest.json
   --expected-bucket-owner <account_id> --region <r> <tmp file>` [W2]. `<p>/` is left out when the prefix is empty.
   A stderr holding `(NoSuchKey)` means no delivery for that month yet, not an error; any other failure exits 2. The
   stdout JSON gives `LastModified`.
6. **Data files:** every entry of the manifest's `dataFiles` [W3] must be
   `s3://<b>/<p>/<name>/data/BILLING_PERIOD=<YYYY-MM>/<file>`, `<file>` matching `^[A-Za-z0-9._-]+\.csv\.gz$`;
   anything else exits 2 before any download, naming the entry only by its index and month (3.3). Each is fetched
   with the same `get-object` form and read as gzip CSV. A file over 512 MiB exits 2.

**The CSV:** the header must hold each of `BilledCost`, `BillingCurrency`, `ChargeCategory`, `ChargePeriodStart`,
`ChargePeriodEnd` and `Tags` exactly once; other columns are ignored. `Tags` is a JSON object in the CSV [E1]. An
empty `Tags` is no tags, and a value that doesn't start with `{` is wrapped in braces before parsing (Azure's known
form, 3.11; harmless here). Rows outside the read range are skipped.

### 3.11 Reading Azure

Every call adds `--output json --only-show-errors`. In order:

1. **Identity:** `az account show`: `id` equals `subscription_id` and `tenantId` equals `tenant_id` (GUIDs compared in
   lowercase), else exit 2 before any other call.
2. **The storage account, found by tag:** `az storage account list`. Exactly one must carry `project=polycloud`,
   `stack=az0-account` and `session=persistent`, else exit 2; take its `id` and `name`.
3. **The export:** `az rest --method get --url
   https://management.azure.com/subscriptions/<subscription_id>/providers/Microsoft.CostManagement/exports?api-version=2025-03-01`
   [A1]. Exactly one entry of `value` must have a `name` matching `^pc-az0-account-[a-z0-9]+$` (the 3.4 fallback
   marking, with the stack in the name), `properties.definition.type` `FocusCost`,
   `properties.definition.dataSet.granularity` `Daily`, `properties.format` `Csv`, `properties.compressionMode` `gzip`
   or `none` (case-insensitive), and `properties.deliveryInfo.destination.resourceId` equal to the storage account's
   `id` (case-insensitive). Take `container` (`^[a-z0-9][a-z0-9-]{1,61}[a-z0-9]$`) and `rootFolderPath`, which must
   be **non-empty**, `/`-separated segments of `[A-Za-z0-9._-]`, none `.` or `..` (unlike `S3Prefix`, empty is
   refused: steps 4 and 5 confine every blob to `<root>/`, and `azure-account` sets a root, 3.19). Anything else exits
   2, naming the field.
4. **Manifests:** `az storage blob list --account-name <n> --container-name <c> --prefix <root>/ --auth-mode login
   --num-results * --output json --only-show-errors`. Every blob whose name ends with `/_manifest.json` or
   `/manifest.json` [A2][A3] is fetched with `az storage blob download --account-name <n> --container-name <c> --name
   <blob> --file <tmp file> --auth-mode login --no-progress --output none --only-show-errors`. Only manifests whose
   `exportConfig.exportName` is the export's name and `exportConfig.type` is `FocusCost` count. Per month of
   `runInfo.startDate`, the manifest with the newest `lastModified` wins, so overwritten and new-run exports both
   work. Months outside the read range are dropped.
5. **Data files:** every `blobs[].blobName` of a winning manifest [A3] must start with `<root>/`, hold no `..`, and end
   with `.csv.gz` when the export compresses with gzip, `.csv` otherwise; anything else exits 2 before any download,
   naming the entry only by its index and month (3.3). Each is fetched as in step 4. A file over 512 MiB exits 2.

**The CSV:** the columns of 3.10. A UTF-8 byte-order mark at the start is dropped. **`Tags` without outer braces**
(Cost Management omits them, a known bug [A5]) is wrapped in braces, then parsed as a JSON object.

`--auth-mode login` uses the signed-in owner; Owner alone gives no access to blob data [A4], so `azure-account`
grants the owner Storage Blob Data Reader on this storage account (3.19). Account keys are never used.

### 3.12 Reading Google Cloud

**Finding the project and datasets.** Every `gcloud` call adds `--format=json --quiet`; every `bq` call starts
`bq --format=json --headless --quiet --project_id=<persist>`, with the subcommand after these global flags. `<B>` is
`billing_account_id` with `-` replaced by `_`.

1. **Identity,** before any call to Google: `gcloud config get auth/impersonate_service_account` [G8], a local
   read. V0 (a) confirms its exact output and that the `CLOUDSDK_AUTH_IMPERSONATE_SERVICE_ACCOUNT` environment
   variable shows in it. `bq` takes its identity from the same gcloud property [G9], so one check covers both CLIs.
   The value must be a single account (no delegation chain) matching
   `^pc-gcp0-costread@([a-z][a-z0-9-]{4,28}[a-z0-9])\.iam\.gserviceaccount\.com$`: the cost-read service account,
   named by the naming module, in the `persist` project (3.19). Otherwise, unset included, exit 2 before any other
   call. Without this check, a run that forgot the impersonation would still read everything as the owner, and the
   cost-read grants would go untested.
2. `gcloud projects list --filter=labels.project=polycloud AND labels.scope=persist AND lifecycleState=ACTIVE` (the
   filter is one argument): the label-matched active projects. The listing returns only projects on which the caller
   holds `resourcemanager.projects.get` [G12], which for the cost-read account is `persist` alone (3.19), so no
   `resourcemanager.projects.list` is needed. Each `projectId` must match `^[a-z][a-z0-9-]{4,28}[a-z0-9]$`, else
   exit 2. Step 3's check against the pinned billing account stays the SEC-9 guard.
3. For each of them, `gcloud billing projects describe <projectId>` [G5]. A project is kept when its
   `billingAccountName` is `billingAccounts/<billing_account_id>` and `billingEnabled` is true. Exactly one project
   must remain (naming-tags 3.11's project rule); otherwise exit 2, printing the counts. It is `<persist>`, and the
   project in step 1's account must equal it, else exit 2. This call needs only `resourcemanager.projects.get` on the
   project [G5], so the cost-read identity needs no role on the billing account.
4. `bq … ls --max_results=1000`: the project's datasets. Every dataset name must match `^[A-Za-z0-9_]{1,1024}$`,
   BigQuery's naming rule [G11], before any further use; otherwise exit 2.
   - **FOCUS dataset:** the one named `gcp_billing_immutable_<B>_<location>`, `<location>` matching `^[a-z0-9_]+$`
     [G1]. None means FOCUS is missing; more than one exits 2. Its table is `gcp_billing_export_focus_<B>` [G1],
     read with `bq … show --schema <persist>:<dataset>.<table>`.
   - **Standard dataset:** each other dataset is read with `bq … show <persist>:<dataset>`; at most one may carry the
     labels `project=polycloud` and `stack=gcp0-account` (more exits 2; none means the standard export is missing).
     Its table, from `bq … ls --max_results=1000 <persist>:<dataset>`, is the one named `gcp_billing_export_v1_<B>`,
     or `gcp_billing_export_v1_` plus the billing ID as written [G2][G6]; more than one exits 2, none means the
     standard export is missing.

**Choosing the source.** `auto` uses FOCUS when its dataset and table exist and the schema holds, compared
case-insensitively, since BigQuery column names are case-insensitive [G3]: `ChargePeriodStart` and
`ChargePeriodEnd` TIMESTAMP, `BillingCurrency` STRING, `BilledCost` NUMERIC or BIGNUMERIC, `x_ExportTime` TIMESTAMP,
`x_Labels` RECORD REPEATED with `key` and `value` STRING, `x_Credits` RECORD REPEATED with `Amount` NUMERIC or
BIGNUMERIC [G1]. Otherwise it falls back to the standard export, recording the reason `focus-missing` or
`focus-schema-changed`, and exits 2 if that is missing too. `focus` and `standard` force a source and exit 2 if it
can't be used; the reason is then `forced`. The standard table's schema, read the same way, needs `usage_start_time`,
`usage_end_time` and `export_time` TIMESTAMP, `currency` STRING, `cost` FLOAT or NUMERIC, `labels.key` and
`labels.value` STRING, and `credits.amount` FLOAT or NUMERIC [G2]; otherwise it can't be used.

**The queries.** Each runs as `bq … query --use_legacy_sql=false --maximum_bytes_billed=1073741824 --max_rows=100000
--parameter=read_start:STRING:<TS> --parameter=read_end:STRING:<TS> '<sql>'` [G4]. `read_start` is `started_at` and
`read_end` is the run's time (the read range of 3.5). The names avoid `from` and `to`, which are GoogleSQL reserved
keywords and so can't name a parameter [G10]. The only identifiers in the SQL are the validated project, dataset and
table, in backticks; values come only through parameters, which can't replace identifiers [G4]. A result of exactly
100000 rows exits 2 (possibly truncated). The FOCUS row query, fixed text in `gcpsql.go`:

```sql
SELECT FORMAT_TIMESTAMP('%Y-%m-%dT%H:%M:%SZ', ChargePeriodStart) AS period_start,
  FORMAT_TIMESTAMP('%Y-%m-%dT%H:%M:%SZ', ChargePeriodEnd) AS period_end, BillingCurrency AS currency,
  (SELECT STRING_AGG(l.value, ',') FROM UNNEST(x_Labels) AS l WHERE l.key = 'session') AS session,
  -- site and tenant the same way
  CAST(SUM(BilledCost) AS STRING) AS net,
  CAST(SUM((SELECT IFNULL(SUM(c.Amount), 0) FROM UNNEST(x_Credits) AS c)) AS STRING) AS credits
FROM `<persist>.<dataset>.<table>`
WHERE ChargePeriodEnd > PARSE_TIMESTAMP('%Y-%m-%dT%H:%M:%SZ', @read_start)
  AND ChargePeriodStart < PARSE_TIMESTAMP('%Y-%m-%dT%H:%M:%SZ', @read_end)
GROUP BY period_start, period_end, currency, session, site, tenant
```

- The standard row query is the same shape over `usage_start_time`, `usage_end_time`, `currency` and `labels`, with
  `CAST(SUM(CAST(cost AS NUMERIC)) AS STRING) AS gross` and the credits summed as `CAST(c.amount AS NUMERIC)`, as
  Google's examples do [G7].
- The timestamp query is `SELECT FORMAT_TIMESTAMP('%Y-%m-%dT%H:%M:%SZ', MAX(x_ExportTime)) AS as_of FROM <table>`
  (`export_time` for the standard table), with no parameters.
- `STRING_AGG` turns a duplicated label into a value with a comma, which no tag pattern accepts, so it is invalid
  rather than a query error. Nulls (no such label) are no value.
- Both queries' exact text is golden-tested (3.17). Google pays for the FOCUS dataset's storage [S6]; the query bytes
  are billed to the `persist` project, within the free tier (section 7).

### 3.13 `activate-tags`

AWS only, with the cost-read role, for the session of `--record`. Steps 1 to 4 activate the keys, step 5 backfills
them for that session when needed (owner decision, section 2), and steps 6 and 7 record and print the state. When
step 1, 2 or 3 fails (exit 1 or 2), steps 5 and 6 don't run, and an earlier `aws-tags.json` stays as it was. When
step 5 fails, step 6 still runs, and the command then exits 2 (step 5).

1. The identity check of 3.10 step 1, then the record of 3.4.
2. **One status call:** `aws ce list-cost-allocation-tags --tag-keys project session site tenant package stack expires
   --type UserDefined --no-paginate --region us-east-1 --output json --no-cli-pager`. `--no-paginate` keeps it to one
   request; the seven keys fit the default page of 100 [W6]. Entries for other keys or types are ignored. Each of the
   seven is **active**, **inactive**, or **missing** (not returned: its key hasn't appeared yet, which takes up to
   24 hours after tagged resources exist [W8]).
3. **One update, only while a returned key is inactive:** `aws ce update-cost-allocation-tags-status
   --cost-allocation-tags-status TagKey=<k>,Status=Active … --region us-east-1 --output json --no-cli-pager`, with
   only the inactive keys (at most 7, under the limit of 20) [W7]. Missing keys are never sent. A non-empty `Errors`
   list is **failed**, exit 1, printing each entry's `TagKey` when it is one of the seven and its `Code` when it
   matches 3.16's code pattern (else `unrecognised`). A failed CLI call, such as `LimitExceededException`, exits 2.
4. **Keys result,** which sets the exit code unless a CLI call fails: any key still missing is **pending**, exit 3,
   listing those keys. Otherwise **passed**, exit 0: either every key was already active, or this run activated the
   rest.
5. **Backfill.** Activation can take up to 24 hours to reach the cost data [W8], so a session that started before
   then may be missing its tags there. A backfill copies the keys' current status back to the first day of a month,
   and Cost Explorer and Data Exports pick it up at their next daily refresh [W11]:
   - **`activated_at`:** when every key was already active at the status call, the latest `LastUpdatedDate` of the
     seven [W6]; when this run activated some, the run's time; when a key is missing, none yet.
   - **`effective_by`:** the start of `activated_at`'s UTC day plus 48 hours. `LastUpdatedDate` is a date-time with an
     offset (3.5), but AWS describes it only as "the last date that the tag was either activated or deactivated" [W6],
     and doesn't say that its time of day is the moment of activation. So only its UTC date is trusted: the
     activation is taken to be as late as the end of that day, plus the 24 hours it can take.
   - **`not-needed`** when every key is active and `started_at ≥ effective_by`: no further call.
   - **`deferred`** when a key is missing, when this run activated keys, or while the run's time is before
     `effective_by`: no further call. A backfill sent earlier could copy back a status that hasn't taken effect yet.
   - Otherwise **one history call:** `aws ce list-cost-allocation-tag-backfill-history --max-results 1000
     --no-paginate --region us-east-1 --output json --no-cli-pager` [W14]. A request **covers** the session when its
     `RequestedAt ≥ effective_by` and its `BackfillFrom` is no later than the first day of `started_at`'s month. In
     order, the first rule that applies decides:
     1. the newest covering request whose `BackfillStatus` is `SUCCEEDED` or `PROCESSING` gives **`completed`**
        (with its `CompletedAt`) or **`requested`**, with no further call;
     2. when the newest request of any status was made less than 24 hours before the run's time, **`waiting`**, with
        `next_request_at` its `RequestedAt` plus 24 hours, and no further call. AWS allows one request every 24
        hours [W11], so a request now would be refused;
     3. otherwise **one backfill request:** `aws ce start-cost-allocation-tag-backfill --backfill-from
        <YYYY-MM>-01T00:00:00Z --region us-east-1 --output json --no-cli-pager`, for the month of `started_at`
        [W11]: **`requested`**. A stderr holding `(BackfillLimitExceededException)` means another backfill is in
        progress [W11]. It gives **`waiting`**, with `next_request_at` the run's time plus 24 hours.

     Under rules 2 and 3, **`previous_failed`** is true when the newest covering request has `BackfillStatus`
     `FAILED`. 3.8 shows it as the reason `backfill-failed`, so the owner learns that AWS's backfill failed and
     whether a new one was sent.
   - **History fields:** the API documents every field of a backfill request as optional [W14], so the tool states
     what it needs from each entry of the history. `RequestedAt`, `BackfillFrom` and `BackfillStatus` (one of
     `SUCCEEDED`, `PROCESSING`, `FAILED`) are required. `CompletedAt` is required on a `SUCCEEDED` request, which
     `completed` and 3.8's `completed_at + 24 h` need, and ignored on the others, where AWS needn't write it.
     `LastUpdatedAt` is never read. A field that is present must be well formed (3.5) even where it is ignored.
   - **Errors:** a malformed Cost Explorer timestamp (3.5) in the status answer's `LastUpdatedDate` or in the history;
     a history entry missing a required field, or with another `BackfillStatus`; a `NextToken` in the history
     answer; or a failed history or backfill call other than the exception above (`LimitExceededException` and
     `AccessDenied` included), gives **`error`**. Steps 2 to 4 don't read those fields, so the keys' result stands. Step 6 still writes
     `aws-tags.json`, with the fresh keys and `backfill.state` `error`, so `report` and `after-end` show the reason
     `backfill-error` instead of an older state. Then the command exits 2, printing the failed subcommand and its
     error code (3.16). Under 3.19 the run fails, after all its other steps have run, and the next run tries again.

   Apart from such an error, the backfill's state never changes the exit code. It holds back AWS's measured label and
   after-end decision until its data has arrived (3.8, 3.9).
6. **`aws-tags.json`,** written next to the record (a temporary name, then renamed; a failure exits 2), `version: 1`:
   `written_at`; `keys` with the lists `active`, `inactive` and `missing`; `activated_at` and `effective_by`
   (timestamps or `null`); and `backfill` with `state` (`not-needed`, `deferred`, `waiting`, `requested`,
   `completed` or `error`), `from`, `requested_at`, `completed_at`, `next_request_at` (timestamps or `null` where they
   don't apply) and `previous_failed` (`true` or `false`). It holds only key names, closed words and timestamps, so it
   is safe as public evidence; a test checks it (3.17, `app`).
7. **stdout** gives two lines: the keys, such as `activate-tags aws: passed, 7 active, 0 inactive, 0 missing`, and the
   backfill, such as `activate-tags aws backfill: requested from 2026-12-01, 3 Cost Explorer requests in this run`,
   `activate-tags aws backfill: waiting, previous failed, next request after 2026-12-18T01:00:00Z` or
   `activate-tags aws backfill: error, ce start-cost-allocation-tag-backfill failed, code AccessDenied`.

There's no retry loop inside a run: the next `session` or `close` run is the retry (design 3.9). **Requests per run:**
one status call always; one update while a key is inactive; one history call and at most one backfill request only
for a session that started before `effective_by`, normally the first one after an activation, and only from
`effective_by` on. A backfill request is never sent within 24 hours of the last one. So for every other session, a
run with every key active makes exactly one Cost Explorer request (D4).

### 3.14 `export-check`

Google Cloud only, with the cost-read identity:

1. Steps 1 to 4 of 3.12: the identity check, then finding the project and both datasets. A missing FOCUS or standard
   dataset or table counts as a table without rows.
2. **Rows:** for each existing table, `bq … query` with the flags of 3.12 and `SELECT CAST(COUNT(*) AS STRING) AS n
   FROM <table>`.
3. **The console step's time** is the FOCUS dataset's `creationTime` from `bq … show <persist>:<dataset>` (epoch
   milliseconds): Google creates the dataset when the FOCUS export is turned on [G1]. Without a FOCUS dataset, it is
   unknown.
4. **Result,** naming each source only as `focus` or `standard`, never by its table or dataset name (3.15):
   - both have rows: **passed**, exit 0;
   - neither has rows, the FOCUS dataset exists, and the run's time is at least 24 hours after the console step:
     **failed**, exit 1, naming design 2.12 item 6;
   - neither has rows and there's no FOCUS dataset: **failed**, exit 1, naming design 2.12 item 6. The console
     step's time is unknown then, so the check can't wait a day from it. The console step creates the FOCUS dataset
     at once, and `create-all`'s check of that step passes only once it exists (design 2.3), so no dataset and no
     standard rows means the step was never done, or was undone;
   - otherwise **pending**, exit 3, naming the sources without rows yet. This includes a missing FOCUS dataset while
     the standard table has rows, as after a withdrawn or renamed Preview (section 9 item 4), when `report` falls
     back to the standard export.

### 3.15 Outputs: `cost.json` and `cost.md`

`report` reads every provider first. A provider whose read fails gets the status `error` (3.3), and the others are
reported as usual: so a broken Azure read, such as the missing blob data role of section 9 item 10, never holds back
AWS's or Google Cloud's measured figures, which C2 needs. The command then exits 2. A shared input that fails
(usage, the record, a shared contract) exits 2 with nothing written, so an earlier report stays. `report` writes both
files in the record's directory: each to a temporary name in that directory, then renamed over the old one; on any
failure the temporary files are removed and it exits 2. A record path that is a symlink is refused.

**An `error` provider's earlier figures aren't carried over.** They came from another read, so mixing them into this
report would give its totals and labels two different data times. The next run that reads the provider rewrites its
section, and the kept stdout and stderr of the run show what failed (3.19).

**`cost.json`** (`version: 1`), top level: `session`; `window` (`start`; `end`, the window end of 3.4; `ended`:
whether the record has `ended_at`; `end_source`: `ended_at`, `expires_at`, or `run-time` when the run's time is earlier
than the session's end); `written_at`; `providers`, in the order `aws`, `azure`, `gcp`, keeping only those in
`clouds`; and `totals`. Each provider has:

- `provider`; `status` (`data`, `no-data` or `error`; an `error` provider has no other field); and, with data,
  `source` (`focus-1.2`, `focus-1.0`, `focus` or
  `standard`) with `fallback_reason` for a standard source; `currency`; `label`; `data_as_of`; and `credits_in_data`
  (false for Azure); for AWS also `tags_final` and, when false, `tags_reason` (3.8);
- `sites` and `tenants`, lists of `{site|tenant, before_credits, after_credits}`; `total`, `unattributed` and
  `period_charges` (the untagged period charges of 3.6), each `{before_credits, after_credits}`.

`totals` has `currency`, `label`, `data_as_of`, `total` and `unattributed`, present only when no provider is `error`
and every provider with data shares one currency; otherwise `totals` is `{"omitted": "provider-error"}` or
`{"omitted": "currencies-differ"}`, in that order of precedence. Amounts are decimal strings with 10 places.

**`cost.md`:** a title with the session ID; one line with the window, whether the session has ended (or that the
record has no end and its expiry stands in for it, 3.4), and when the report was written; one line saying what before
and after credits mean; one line saying that untagged period charges are untagged charges for periods longer than a
day, such as monthly tax or fees, which every session in that period sees, so no total includes them. Then, per
provider, a section with its source (and the fallback reason), its currency, and two tables:

| Site | Before credits | After credits | Label | Data as of |
|---|---|---|---|---|

The first table lists the record's sites of that provider (zero when nothing was billed), then any other site seen,
then `unknown`, then `Session total`, then `Unattributed (session window)`, then `Untagged period charges`. The
second is the same by tenant, in
`tenants.yaml` order, then `unknown`, then `Session total`. **Every row that holds an amount carries a Label (`measured`
or `estimated`) and a Data as of timestamp** (D2). An Azure section adds that Azure's cost data leaves out credits
[S44], and that its unattributed line covers whole UTC days. An AWS section whose tags aren't final adds one sentence
for its reason, such as that the tag backfill hasn't reached the data yet. A no-data provider's section has one
sentence and no table. An `error` provider's section has one sentence and no table: its data couldn't be read in
this run, and the run's output says why. A last section, `All providers`, gives `Session total` and `Unattributed
(session window)` with their label and timestamp, or one sentence when a provider is `error` or currencies differ. A closing line says figures are rounded from exact sums, so
rows may not add up to the cent.

**Currency:** each provider's currency is the single `BillingCurrency` of its rows, a three-letter code checked in
3.5; two in one provider make that provider `error`. A currency other than the cost policy's `USD` is shown as is, with a sentence saying
COST-1's cap is in USD (the billing-currency follow-up).

**Evidence is public.** The two files hold only: provider names, site codes from `sites.yaml`, tenant codes from
`tenants.yaml`, `unknown`, amounts, currency codes (3.5), labels, timestamps, the session ID, source names, fallback
reasons, end sources and tag reasons. `aws-tags.json` holds only the seven key names, the closed words of 3.13 and
timestamps. Never account, subscription, project or billing IDs, bucket, storage account, dataset or table names,
resource IDs, service or SKU names, or raw tag values. stdout and stderr follow the same rule, plus the CLI error
codes of 3.16 (3.3).

### 3.16 The CLI runner

- **Interface:** `Run(ctx, name, args) (stdout []byte, stderr []byte, exitCode int, err error)`. `name` is one of
  `aws`, `az`, `bq`, `gcloud`, found with `exec.LookPath` in the deploy container's `PATH`. Arguments are an argv list,
  never a shell string. `err` is one of the runner's own endings below, or nil when the CLI ran to its end.
- **Execution:** standard input empty; the environment inherited (the run's generated CLI configuration lives there),
  plus `AWS_PAGER=` empty; a timeout of 120 seconds for metadata calls and 600 seconds for downloads and queries
  (parameters of the runner, so tests can shorten them); stdout capped at 64 MiB; stderr kept in memory only, to
  match `(NoSuchKey)` (3.10), `(BackfillLimitExceededException)` (3.13) and the error code below, and never printed.
- **The runner's own endings** print as fixed words in place of a stderr code, since a call the runner ended has no
  stderr in a known form: `timeout` when it killed the call at its time limit, the usual sign of a network problem;
  `output-over-cap` when stdout passed 64 MiB, the sign of a wrong table or export; `cli-missing` when the CLI isn't
  on `PATH`. 3.19's runbook gives the response to each.
- **Error codes** (`errcode.go`): when a call fails, one fixed pattern per CLI takes a candidate code from stderr, so
  a permission problem can be told from a missing resource or a network error without reproducing the call by hand.
  The candidate is printed only when it matches `^[A-Za-z_]{1,64}$`; anything else, or no match, prints as
  `unrecognised`. Each pattern reads a position that holds a code, never a name or ID:

  | CLI | Pattern, first match in stderr | Example |
  |---|---|---|
  | `aws` | `An error occurred \(([^)]*)\)` [W15] | `AccessDenied` |
  | `az` | `^ERROR: \(([^)]*)\)` on a line; else `ErrorCode:\s*(\S+)`; else `"code":\s*"([^"]*)"` [E5] | `AuthorizationFailed`, `AuthorizationPermissionMismatch` |
  | `gcloud` | `^ERROR: \(gcloud\.[a-z0-9._-]+\) ([A-Z][A-Z_]*):` [E4] | `PERMISSION_DENIED` |
  | `bq` | `^BigQuery error in [a-z_]+ operation: (Access Denied\|Not found):`, mapped to `access_denied` or `not_found` [E6] | `not_found` |

  `bq`'s message has no code field, and the text after its prefix can hold a name, so only those two phrases are
  mapped and every other form is `unrecognised`. C2 records the forms the real CLIs print.
- **Temporary files** go in one `os.MkdirTemp` directory in the container's own filesystem, removed when the command
  ends. Billing data never touches the worktree or `evidence/`.
- **The fake** (`clitest`): a table from an exact argv list (with each temporary path written as `<tmp>`) to stdout,
  stderr, exit code and, for downloads, a fixture file copied to the given path. It records every call; an argv not in
  the table fails the test. So the tests also pin every flag of 3.10 to 3.14 (`--expected-bucket-owner`,
  `--no-paginate`, `--maximum_bytes_billed`, `--auth-mode login`, the query parameters, `gcloud config get
  auth/impersonate_service_account`, `gcloud billing projects describe`, …).
- **The fake Cost Explorer** is a `clitest` helper holding the seven keys' state (missing, inactive, active, with
  each key's `LastUpdatedDate`) and a list of backfill requests with their status and times. It answers
  `list-cost-allocation-tags`, `update-cost-allocation-tags-status`, `list-cost-allocation-tag-backfill-history` and
  `start-cost-allocation-tag-backfill` in the API's response shape [W6][W7][W11][W14], which the CLI prints as is. It
  applies updates and requests, and can answer any call with a given error code on stderr in the CLI's form
  (`BackfillLimitExceededException`, `LimitExceededException`, `AccessDenied`), or the history with a `NextToken`. It
  counts calls per run.

### 3.17 Tests and fixtures

**The fixture session** (`testdata/records/s-20261215-01/run.yaml`, valid against `contracts/run.schema.json`):
`started_at` 2026-12-15T18:00:00Z, `ended_at` 2026-12-15T22:41:07Z, `planned_end` 2026-12-15T23:00:00Z,
`expires_at` 2026-12-16T02:00:00Z, `clouds` aws, azure, gcp, `sites` aws1, aws2, az1, gcp1, one session instance per
site. The run's time in tests is 2026-12-17T06:30:00Z. All amounts are USD. `S` below is `s-20261215-01`. Next to the
record, `aws-tags.json` shows the seven keys active, `activated_at` 2026-12-01T00:00:00Z, `effective_by`
2026-12-03T00:00:00Z and the backfill `not-needed`, so AWS's tags are final.

**AWS** (FOCUS CSV, hourly; manifest `LastModified` 2026-12-17T03:00:00Z):

| Row | Period (UTC) | Category | Tags | BilledCost | Effect |
|---|---|---|---|---|---|
| A1 | 12-15 18:00–19:00 | Usage | session=S site=aws1 tenant=platform | 1.20 | aws1, platform |
| A2 | 19:00–20:00 | Usage | user:session=S user:site=aws1 user:tenant=shop | 0.30 | aws1, shop (prefixed keys) |
| A3 | 20:00–21:00 | Usage | session=S site=aws2 tenant=shop | 0.25 | aws2, shop |
| A4 | 19:00–20:00 | Credit | session=S site=aws1 tenant=platform | -0.20 | credit, aws1, platform |
| A5 | 18:00–19:00 | Usage | none | 0.04 | unattributed |
| A6 | 21:00–22:00 | Credit | none | -0.01 | unattributed credit |
| A7 | 19:00–20:00 | Usage | session=persistent site=aws0 tenant=platform | 0.003 | ignored |
| A8 | 19:00–20:00 | Usage | session=s-20261214-01 site=aws1 tenant=shop | 0.50 | ignored |
| A9 | 10:00–11:00 | Usage | none | 0.07 | before the read range, skipped |
| A10 | 20:00–21:00 | Usage | session=S site=gcp1 tenant=marketing | 0.10 | site unknown (another provider's), tenant unknown |
| A11 | 21:00–22:00 | Usage | session=S user_session=s-20261214-01 site=aws1 tenant=platform | 0.05 | conflict: unattributed |
| A12 | 12-16 00:00–01:00 | Usage | session=S site=aws1 tenant=platform | 0.02 | aws1, platform, within the margin |
| A13 | 12-01 00:00 – 01-01 00:00 | Tax | none | 0.40 | untagged period charge |
| A14 | 12-01 00:00 – 01-01 00:00 | Credit | none | -0.15 | untagged period charge, credit |

**Azure** (FocusCost CSV, daily, gzip; winning manifest `lastModified` 2026-12-17T06:00:00Z):

| Row | Day | Tags | BilledCost | Effect |
|---|---|---|---|---|
| Z1 | 12-15 | `{"session":"S","site":"az1","tenant":"platform"}` | 0.80 | az1, platform |
| Z2 | 12-15 | `"session": "S","site": "az1","tenant": "stream"` (no braces) | 0.40 | az1, stream |
| Z3 | 12-15 | `{"Session":"S","Site":"az1","Tenant":"stream"}` | 0.10 | az1, stream (key case) |
| Z4 | 12-15 | empty | 0.06 | unattributed |
| Z5 | 12-14 | empty | 0.30 | before the read range, skipped |
| Z6 | 12-15 | `{"session":"persistent","site":"az0","tenant":"platform"}` | 0.01 | ignored |

**Google Cloud FOCUS** (query output; `as_of` 2026-12-16T21:00:00Z):

| Row | Period | session, site, tenant | net | credits | Effect |
|---|---|---|---|---|---|
| G1 | 12-15 18:00–19:00 | S, gcp1, platform | 0.90 | -0.30 | gcp1, platform; gross 1.20 |
| G2 | 19:00–20:00 | S, gcp1, social | 0.45 | 0 | gcp1, social |
| G3 | 18:00–19:00 | null, null, null | 0.02 | -0.01 | unattributed; gross 0.03 |
| G4 | 19:00–20:00 | persistent, gcp0, platform | 0.01 | 0 | ignored |
| G5 | 20:00–21:00 | S, aws1, shop | 0.05 | 0 | site unknown, shop |
| G6 | 12-01 00:00 – 01-01 00:00 | null, null, null | 0.12 | 0 | untagged period charge |

**Google Cloud standard:** the same six rows as standard query output, with `gross` 1.20, 0.45, 0.03, 0.01, 0.05,
0.12 and the same credits, and `as_of` 2026-12-16T21:00:00Z.

**Expected** (before / after credits):

| Provider | Sites | Tenants | Session total | Unattributed | Untagged period charges | Label |
|---|---|---|---|---|---|---|
| aws | aws1 1.52 / 1.32; aws2 0.25 / 0.25; unknown 0.10 / 0.10 | platform 1.22 / 1.02; shop 0.55 / 0.55; unknown 0.10 / 0.10 | 1.87 / 1.67 | 0.09 / 0.08 | 0.40 / 0.25 | measured, 2026-12-17T03:00:00Z |
| azure | az1 1.30 / 1.30 | platform 0.80 / 0.80; stream 0.50 / 0.50 | 1.30 / 1.30 | 0.06 / 0.06 | 0.00 / 0.00 | estimated, 2026-12-17T06:00:00Z |
| gcp (either source) | gcp1 1.65 / 1.35; unknown 0.05 / 0.05 | platform 1.20 / 0.90; social 0.45 / 0.45; shop 0.05 / 0.05 | 1.70 / 1.40 | 0.03 / 0.02 | 0.12 / 0.12 | estimated, 2026-12-16T21:00:00Z |
| All providers | – | – | 4.87 / 4.37 | 0.18 / 0.16 | – (in no total) | estimated, 2026-12-16T21:00:00Z |

`aws2`, from the record, appears even though only A3 billed it; a record site with nothing billed would show 0.00.
A13, A14 and G6 change neither the unattributed lines nor any total.

**After-end on this fixture:** aws passed (decidable from 2026-12-17T02:00:00Z); azure pending (`data-settling until
2026-12-20T00:00:00Z`); gcp pending, `data-settling, check again after 24 h`, since its time, 2026-12-17T02:00:00Z,
has passed while its data moved 9.5 hours ago; overall pending, `next close after 2026-12-20T00:00:00Z, close by
2026-12-22T22:41:07Z`, exit 3. **Variants:**

- an AWS row 12-16 01:00–02:00 tagged S at 0.01 fails, printing `sites aws1`, and so do an Azure row on 12-16 tagged
  S at 0.05 and a Google row 01:00–02:00 tagged S with net 0.01, each even while undecidable; the same AWS row at
  0.00, or as a `Credit` of -0.01, doesn't fail; with `ended_at` 2026-12-15T23:00:00Z a row at 01:00 fails and one at
  00:00 passes;
- with that AWS finding alone, the overall line is `after-end: failed, next close after 2026-12-20T00:00:00Z, close
  by 2026-12-22T22:41:07Z`, exit 1: Azure and Google Cloud are still pending;
- **passed times:** with the run's time 2026-12-17T01:59:59Z, gcp prints `data-settling until 2026-12-17T02:00:00Z`;
  at exactly 2026-12-17T02:00:00Z, `data-settling, check again after 24 h`. An `aws-tags.json` `deferred` with
  `effective_by` 2026-12-17T00:00:00Z gives, at the base run's time, `backfill-deferred, check again after 24 h`;
- with the run's time 2026-12-20T02:00:00Z, Azure's manifest at 2026-12-20T01:00:00Z and the Google `as_of` at
  2026-12-17T03:00:00Z, every provider is measured and after-end passes, exit 0, with no times on the overall line;
- **without `ended_at`**, at the base run's time (past `expires_at`): `end_source` `expires_at`, window end
  2026-12-16T02:00:00Z, and the same figures and labels as the base fixture. The cutoff is 07:00 on 12-16 for AWS and
  Google Cloud (margin and cleanup lag added) and 05:00 on 12-16 for Azure. So an AWS row 12-16 07:00–08:00 tagged S
  at 0.01 fails and one at 06:00–07:00 passes, and an Azure row on 12-17 tagged S at 0.05 fails and one on 12-16
  passes. Without them: aws and gcp `data-settling until 2026-12-17T08:00:00Z`, azure until 2026-12-21T00:00:00Z,
  overall `next close after 2026-12-21T00:00:00Z, close by 2026-12-22T18:00:00Z` (`started_at` plus 7 days), exit 3.
  stdout and `cost.md` say that `expires_at` stood in;
- **without `ended_at`**, with the run's time 2026-12-16T01:00:00Z (before `expires_at`): `end_source` `run-time`, the
  same figures, every provider estimated, after-end pending for each, exit 3;
- **stale data, Azure** (`stale_after` 72 h): with the data unchanged, at the run's time 2026-12-19T06:00:01Z, 48
  hours on, azure is still `data-settling until 2026-12-20T00:00:00Z`, since a healthy Azure export can leave such a
  gap. At exactly 2026-12-20T06:00:00Z it prints `data-settling, check again after 24 h`. At 2026-12-20T06:00:01Z it
  prints `data-stale, data as of 2026-12-17T06:00:00Z, check the export`, and gcp the same with
  2026-12-16T21:00:00Z; aws stays passed; the overall line is `pending, next close after 2026-12-21T06:00:01Z, close by
  2026-12-22T22:41:07Z`;
- **no data, Azure:** with no Azure manifest, azure prints `no-data, check again after 24 h` at 2026-12-18T22:41:07Z
  and `data-stale, no data delivered, check the export` at 2026-12-18T22:41:08Z;
- **stale data, AWS:** with AWS's manifest at 2026-12-16T01:00:00Z and the run's time 2026-12-18T01:00:01Z, aws
  prints `data-stale, data as of 2026-12-16T01:00:00Z, check the export`; at exactly 2026-12-18T01:00:00Z,
  `data-settling, check again after 24 h`;
- **no data, AWS:** with no AWS manifest, aws prints `no-data, check again after 24 h` at the base run's time and at
  2026-12-17T22:41:07Z, and `data-stale, no data delivered, check the export` at 2026-12-17T22:41:08Z;
- **beyond close by:** with the run's time 2026-12-22T00:00:00Z and the data unchanged, the overall line is
  `after-end: pending, next close after 2026-12-23T00:00:00Z, close by 2026-12-22T22:41:07Z, beyond-close-by`, with
  no `last useful close after`, since every pending provider's time is past `close by`;
- **a provider still decidable before close by:** with the run's time 2026-12-21T23:00:00Z, `aws-tags.json`
  `completed` at 2026-12-21T12:00:00Z, AWS's manifest at 2026-12-21T20:00:00Z, Azure's at 2026-12-19T23:00:00Z (48
  hours old, not stale) and the Google `as_of` at 2026-12-21T20:00:00Z: aws prints `backfill-settling until
  2026-12-22T12:00:00Z`, azure `data-settling, check again after 24 h`, gcp passed, and the overall line is
  `after-end: pending, next close after 2026-12-22T23:00:00Z, close by 2026-12-22T22:41:07Z, beyond-close-by, last
  useful close after 2026-12-22T12:00:00Z`, exit 3;
- **only an error left undecided:** the all-measured variant above (run's time 2026-12-20T02:00:00Z) with the fake's
  `az storage blob list` answering `AuthorizationPermissionMismatch` gives aws and gcp passed, azure `error`, and the
  overall line `after-end: error, close by 2026-12-22T22:41:07Z`, exit 2;
- **one provider's read fails:** with the fake's `az storage blob list` answering `AuthorizationPermissionMismatch`,
  `after-end` prints `after-end azure: error, az storage blob list failed, code AuthorizationPermissionMismatch`, aws
  passed and gcp `data-settling, check again after 24 h` as in the base case, and the overall line `after-end: error,
  next close after 2026-12-18T06:30:00Z, close by 2026-12-22T22:41:07Z`, exit 2. With the AWS finding added, the
  overall line starts `after-end: failed`, exit 1. `report` writes both files with azure's `status` `error` and no
  figures, aws and gcp as in the expected table, and `totals` `{"omitted": "provider-error"}`, exit 2.

**AWS tags not final** (3.8), each on the base fixture, AWS's data being settled there: no `aws-tags.json` gives AWS
estimated (`no-tag-record`) and its after-end `pending, 0 findings, no-tag-record, check again after 24 h`, the
overall `next close after` staying 2026-12-20T00:00:00Z (Azure's, later than the run's time plus 24 hours);
`deferred` with `effective_by` 2026-12-18T00:00:00Z gives `backfill-deferred until 2026-12-18T00:00:00Z`; `waiting`
with `next_request_at` 2026-12-18T01:00:00Z gives `backfill-waiting until 2026-12-18T01:00:00Z`, or `backfill-failed
until 2026-12-18T01:00:00Z` with `previous_failed`; `requested` gives `backfill-requested, check again after 24 h`,
or `backfill-failed, check again after 24 h` with `previous_failed`; `error` gives `backfill-error, check again after
24 h`; `completed` at 2026-12-16T12:00:00Z gives `backfill-settling until
2026-12-17T12:00:00Z` (the data, at 2026-12-17T03:00:00Z, is less than 24 hours after it); `completed` at
2026-12-16T02:00:00Z gives AWS measured and its after-end passed. An AWS finding fails even while the tags aren't
final.

**Backfill** (3.13), against the fake Cost Explorer, for the fixture session (`started_at` 2026-12-15T18:00:00Z):

| Keys at the status call | Run's time | History | Result | Requests |
|---|---|---|---|---|
| active, `LastUpdatedDate` 2026-12-01T00:00:00Z | any | – | `not-needed` | 1 |
| two missing | any | – | `deferred`, `effective_by` null | 1 |
| all inactive, activated by this run | 2026-12-15T18:01:00Z | – | `deferred`, `effective_by` 2026-12-17T00:00:00Z | 2 |
| active, `LastUpdatedDate` 2026-12-15T00:00:00Z (`effective_by` 2026-12-17T00:00:00Z) | 2026-12-16T10:00:00Z | – | `deferred` | 1 |
| active, `LastUpdatedDate` 2026-12-15T00:00:00Z | 2026-12-17T06:30:00Z | empty | `requested`, one request from 2026-12-01T00:00:00Z | 3 |
| the same | the same | a `PROCESSING` request at 2026-12-17T01:00:00Z from 2026-12-01, with no `CompletedAt` | `requested`, no new request | 2 |
| the same | the same | a `SUCCEEDED` one requested at 2026-12-17T01:00:00Z from 2026-12-01, `CompletedAt` 2026-12-17T04:00:00Z | `completed` | 2 |
| the same | the same | only a `FAILED` one, requested at 2026-12-17T01:00:00Z from 2026-12-01, with no `CompletedAt` | `waiting`, `next_request_at` 2026-12-18T01:00:00Z, `previous_failed` | 2 |
| the same | 2026-12-18T06:30:00Z | the same `FAILED` one | `requested`, a new request, `previous_failed` | 3 |
| the same | 2026-12-17T06:30:00Z | only a `SUCCEEDED` one requested at 2026-12-16T12:00:00Z, before `effective_by` | `waiting`, `next_request_at` 2026-12-17T12:00:00Z | 2 |
| the same | the same | only a `SUCCEEDED` one requested at 2026-12-16T05:00:00Z, before `effective_by` and over 24 hours ago | `requested`, a new request | 3 |
| the same | the same | empty, and the request answers `BackfillLimitExceededException` | `waiting`, `next_request_at` 2026-12-18T06:30:00Z, exit 0 | 3 |
| the same | the same | empty, and the request answers `AccessDenied` | `error`, exit 2, stdout naming the subcommand and `AccessDenied` | 3 |
| the same | the same | the history call answers `LimitExceededException` | `error`, exit 2 | 2 |
| the same | the same | an answer with `NextToken` | `error`, exit 2 | 2 |
| the same | the same | a request whose `RequestedAt` is `2026-12-17 01:00:00` | `error`, exit 2 | 2 |
| the same | the same | a request with no `RequestedAt`, or no `BackfillFrom`, or no `BackfillStatus` | `error`, exit 2 | 2 |
| the same | the same | a `SUCCEEDED` request at 2026-12-17T01:00:00Z from 2026-12-01 with no `CompletedAt` | `error`, exit 2 | 2 |
| active, `LastUpdatedDate` 2026-12-15T01:00:00+02:00 (UTC date 12-14) | 2026-12-15T20:00:00Z | – | `deferred`, `effective_by` 2026-12-16T00:00:00Z | 1 |
| active, one key's `LastUpdatedDate` `2026-12-15`, a date only | any | – | `error`, exit 2, the keys' result kept | 1 |

Each case also checks the `aws-tags.json` written, against a golden file: for an `error`, the fresh keys with
`backfill.state` `error`. It also checks the exit code: 0 or 3 by the keys alone, and 2 for an `error`.

**Golden files** (`testdata/golden/cost.json`, `cost.md`) hold the expected report above, written by hand from these
tables, never generated by the code under test.

**The public-output deny list** (`testdata/denylist.txt`, one string per line) holds every ID, name and personal
value in the fixtures, written by hand from them, so the public-output tests search for each one:

- **AWS:** the account ID; `get-caller-identity`'s `UserId`, `Arn` and role session name; the export's name and ARN;
  the bucket, the prefix, and every manifest and data file key and `s3://` URI;
- **Azure:** the tenant and subscription IDs as bare GUIDs; `az account show`'s `user.name`, an email address as in
  a real run; the storage account's name and resource ID; the export's name; the container, the root folder, and
  every manifest and data blob name;
- **Google Cloud:** the billing account ID, dashed and with underscores; the `persist` project ID and the other
  label-matched projects' IDs; the FOCUS and standard dataset and table names; the impersonated address;
- **tag values outside the closed sets:** `s-20261214-01` and `marketing`;
- **the identity-mismatch fixtures' values** (another account ID, ARN and session name, another subscription and
  tenant, another impersonated address). Each appears in no other fixture, so a message such as "expected X, got Y"
  is caught whichever side it echoes.

V6 checks by reading that the list covers every ID, name and personal value in `testdata/`.

**Tests, by package** (each a table-driven `Test…` with subtests). `go test` runs in each package's directory, so the
tests under `internal/<package>/` reach the repository's own files at `../../../../` (in the container,
`/work/tools/cost-report/internal/<package>/../../../../` is `/work`):

| Package | Tests | Proves |
|---|---|---|
| `yamlsub` | accepts every construct of 3.4 and the real files of the `contracts` row below; accepts plain `true` and `false` as booleans, as a mapping value and as a sequence item; rejects one case per rule, with its line, including `True`, `yes`, `on`, `null` and `~` | 3.4 |
| `contracts` | `TestRealContracts`: `../../../../contracts/{sites,tenants,cost-policy}.yaml`, `../../../../infra/modules/naming/rules.yaml`, every `../../../../contracts/examples/accounts/*.yaml` and `../../../../contracts/examples/runs/*.yaml` parse; `session.yaml` reads as a record, `close.yaml` is refused (kind), the empty account examples are refused when required; a session record without `expires_at` is refused; the real `rules.yaml` and `cost-policy.yaml`, with their booleans, read their fields; a test copy with `currency: true` or `idle.period_days: false` is refused, giving the line; field errors name the field only | 3.4 |
| `cost` | amounts (exponents, signs, rejects), timestamps, currency codes, attribution (each row of the fixture), unknown buckets, conflicts, window overlap, untagged period charges (A13, A14, G6; a row of exactly 24 hours stays unattributed; a session row longer than a day counts in its site and never fails after-end), the session's end and its fallback, labels and settle boundaries, after-end (every variant above, with its printed reasons, times, sites and overall line: the cleanup lag on an `expires_at` end, a printed time equal to the run's time, the stale and no-data boundaries at 48 hours and, on Azure, 72 hours, times on a failed or error overall line, `close by` with only an `error` undecided, `beyond-close-by` with and without `last useful close after`, a provider `error` beside decided providers), AWS tags not final (every case above) | D1, D2, D3 |
| `source` | each fixture CSV and query output to rows; missing column, mixed currency, a currency not matching `^[A-Z]{3}$`, bad number or timestamp, extra columns, BOM, braces; golden SQL text, with `@read_start` and `@read_end`; every parse error is the tool's fixed message naming the column and row, never the value or the library's error text | D1 |
| `render` | the fixture rows give the golden `cost.json` and `cost.md` byte for byte; `TestEveryFigureLabelled` parses the rendered `cost.md` and finds a label and a TS-pattern timestamp in every row holding an amount; `TestPublicOutput` finds no entry of the deny list in either file | D1, D2 |
| `cli` | with stub `aws` scripts in `t.TempDir()` on a test `PATH`: the runner passes argv as given, with empty stdin; a stdout over its cap ends as `output-over-cap`; a stub that sleeps past a timeout shortened to 1 second ends as `timeout`; a missing CLI ends as `cli-missing`; one error-code test per CLI (`aws`, `az`, `gcloud`, `bq`): a recognised form gives its code, an unrecognised form gives `unrecognised`, and a stderr holding deny-list entries never returns any of them | 3.16 |
| `cloud` | each provider's discovery against the fake: exactly-one rules, every refused configuration of 3.10 to 3.12 (daily or Parquet AWS export, `CREATE_NEW_REPORT`, Monthly Azure export, an empty Azure `rootFolderPath` exiting 2 and naming the field, a data file outside the prefix, a changed FOCUS schema falling back with its reason, forced sources, 100000 rows, a dataset name outside `^[A-Za-z0-9_]{1,1024}$`); the Google project rule: one label-matched project linked to another billing account, one with billing disabled, two matching (exit 2), none; identity mismatches exiting 2 with no further call, the Google one included: impersonation unset, another account, a delegation chain, or the cost-read account of a project other than `persist` | D1 |
| `cloud` (`tags`) | against the fake Cost Explorer, three runs in a row: no key has appeared (pending, 1 request, no update); all seven appeared, inactive (one status request and one update with exactly the seven, passed, backfill `deferred`); all active, for a session that started after `effective_by` (passed, exactly 1 request, backfill `not-needed`). Alone: three missing and four inactive gives one update with only the four, pending; four active and three inactive gives one update with only the three, passed; an `Errors` entry fails; a failed call exits 2; a wrong identity makes no Cost Explorer request; every backfill case of the table above | D4 |
| `cloud` (`exportcheck`) | both tables with rows: passed; one table without rows: pending, either way round; neither, console step 23 h 59 min 59 s ago: pending; neither, exactly 24 h ago: failed naming 2.12 item 6; no FOCUS dataset while the standard table has rows: pending, naming `focus`; no FOCUS dataset and no standard rows: failed naming 2.12 item 6; every message names only `focus` and `standard`; every query carries `--maximum_bytes_billed` | D5 |
| `app` | `report` end to end with the fake gives the golden files; a shared-input failure (a broken `sites.yaml`) exits 2 and leaves an existing `cost.json` unchanged; the provider-error case above, for `report` and `after-end`, with its files, lines and exit codes; `after-end` exit codes; flags and usage exit 2; `TestPublicStreams`: for every subcommand, on its success path and on these error paths, the captured stdout and stderr and any `aws-tags.json` written contain no entry of the deny list: an identity mismatch for each provider; a refused configuration; a failed CLI call whose stderr holds deny-list entries; one provider's read failing while the others are decided (its `error` line); a manifest entry outside the prefix (an AWS `dataFiles` URI naming another bucket, an Azure blob outside the root); a data file whose bad timestamp, bad amount or bad currency holds a fixture ID; and a malformed `Tags` value holding a fixture name. Each error message names a downloaded file only by provider, month and index (3.3) | D1, D2, D3 |

### 3.18 `make/cost-report.mk`, `check.sh` and the workflow

**`make/cost-report.mk`**, modelled on `make/address-plan.mk`: a header comment saying what it does and that
`RO_RUN` and `GO_IMAGE` appear only in recipes, then:

```make
HELP.cost-report-check := Run the cost report checks and tests, in the go image, offline
HELP.cost-report-evidence := Print every cost report test with its result, in the go image, offline

.PHONY: cost-report-check cost-report-evidence

cost-report-check:
	$(CONTAINER_CLI) run $(RO_RUN) --network none --cpus 2 --memory 2G $(GO_IMAGE) sh tools/cost-report/check.sh check

cost-report-evidence:
	$(CONTAINER_CLI) run $(RO_RUN) --network none --cpus 2 --memory 2G $(GO_IMAGE) sh tools/cost-report/check.sh evidence
```

Every word is on dev-images 3.14's allowlist. No volume, so the containers stay unnamed. No `#` outside whole-line
comments, no `define`, no line ending in `\` (the `Makefile` header).

**`check.sh <check|evidence>`**, like `tools/address-plan-check/check.sh`: POSIX `sh`, `set -eu`, one argument (else
usage on stderr, exit 2), `cd /work/tools/cost-report`, then `GOPROXY=off`, `GOWORK=off` and `GOFLAGS='-mod=readonly
-buildvcs=false'`, so an accidental dependency fails at once.

- `check`: `gofmt -l .` must print nothing (else list the files on stderr, exit 1); `go vet ./...`;
  `go test -count=1 ./...`; and, from stage 2, `CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -o
  /tmp/cost-report-amd64 ./cmd/cost-report` and the same for `arm64` (CON-1).
- `evidence`: `go test -count=1 -v ./...`.

Nothing is written under `/work`.

**`.github/workflows/cost-report.yml`**, modelled on `address-plan.yml`: `name: cost-report`; `push` and
`pull_request`, each with the paths `tools/cost-report/**`, `contracts/sites.yaml`, `contracts/tenants.yaml`,
`contracts/cost-policy.yaml`, `contracts/examples/runs/**`, `contracts/examples/accounts/**`,
`infra/modules/naming/rules.yaml`, `make/cost-report.mk`, `make/containers.mk`, `containers/images.lock`, `Makefile`
and `.github/workflows/cost-report.yml`; `permissions: contents: read`; one job, `cost-report`, `runs-on:
ubuntu-24.04`, `timeout-minutes: 15`, with two steps: `actions/checkout` at
`3d3c42e5aac5ba805825da76410c181273ba90b1  # v7.0.1` with `persist-credentials: false`, and `run: make
cost-report-check CONTAINER_CLI=docker IMAGES=lock`. No `${{ }}`, no secrets, no `id-token`, no
`pull_request_target`.

### 3.19 Interfaces others rely on

**What this package provides:**

- The binary `cost-report`, from `tools/cost-report/cmd/cost-report`, which `make tools-build` builds, and its four
  subcommands, flags, exit codes and outputs (3.3, 3.15).
- **For `session-lifecycle`:**
  - **Session start:** after the gate and the idle clock, and before the first apply, the `session` run runs
    `activate-tags` with `--record` its own record when `aws` is in its clouds, then `export-check` when `gcp` is.
    They are never part of the gate, and their result never stops or delays the apply. This is where the first
    activation normally happens (D6, section 1).
  - **Session end:** once the destroy of design 3.7's end step 1 has finished, whether or not it succeeded, session
    end writes that time into the record as `ended_at`, before `report` runs at end step 4 on the same record. So a
    failed teardown still has an end, and only a session whose end sequence never ran falls back to `expires_at`
    (3.4).
  - **Close run:** in this order, each on the closed session's record: `activate-tags` when `aws` is in its clouds,
    `export-check` when `gcp` is, then `report`, then `after-end`. `activate-tags` comes first so the other two read
    a fresh `aws-tags.json` (3.8).
  - **Nothing is skipped:** every cost-report step runs whatever an earlier one returned. A non-zero exit never skips
    the apply, the destroy, the leftover check, the timings, the idle clock, the deploy container's removal or
    another cost-report step.
  - **Checks:** each result goes into the `checks` of the run's own record, as `activate-tags`, `export-check`,
    `cost-report` (for `report`) and `after-end`: exit 0 `passed`, 1 `failed`, 3 `pending`, 2 `failed`.
  - **The run's result:** every exit 1 or 2 of a cost-report step fails the run; exit 3 never does. The result is
    decided once the session's end sequence, or the `close` run's last step, has finished. This gives design 3.9's
    "the run fails" for `export-check`, and makes an after-end finding or a failed activation fail the run, rather
    than leave one word in `run.yaml`.
  - **Output kept:** each step's stdout and stderr go into the run's own evidence directory as
    `cost-report-<subcommand>.txt`. They are public-safe by 3.3, tested by `TestPublicStreams` (3.17), and hold the
    detail the `checks` word lacks: provider, count, earliest period, sites, reasons, times and error codes.
  - **Runbook** (`docs/runbooks/session.md`), the response to each outcome. **The real deadline:** the printed `close
    by` counts the closed session only (3.9). Any session or `create` run since sets the idle clock again, so the
    real deadline is `LAB_LAST_SESSION_AT`, read from the repository's variables, plus `idle.period_days` (7), or
    later still once a session planned before it has run. Every row below that would record a provider as closed
    without a decision does so only once the real deadline has passed, and no `close` before it can decide that
    provider:

    | Step and result | Response |
    |---|---|
    | `after-end` failed | First check the session's own end, in its run record and kept output. **If its destroy or its leftover check failed** (session end exited non-zero, and the leftover report lists the resource, design 3.8), that incident is already recorded: the resource kept billing until the hourly cleanup deleted it after `expires_at`, which comes after the cutoff, so this failure is expected. Add the finding count, earliest period and sites to that incident and open no other. **If both passed,** it is a guardrail failure: session-tagged cost after the end plus margin, so a resource outlived the teardown and the leftover check (design 2.7). Run the leftover check for the session's clouds, starting with the printed sites; confirm that the cleanup deleted the resource, or have it deleted; record an incident from the kept output. Either way the failure persists for that session: its cost rows stay in the export, so every later `close` run fails `after-end` again, even once the resource is gone. Record it once. Later `close` runs serve the providers still pending; a finding count higher than the incident records means more cost has appeared, and goes into the same incident |
    | `after-end` printed `no ended_at, end from expires_at` | The session's end sequence never ran: it crashed or was aborted, and the incident is the crash. Neither the teardown nor the leftover check ran, so check that the cleanup runs after `expires_at` deleted its resources: run the leftover check for its clouds. An after-end failure on such a session means the cleanup was later than its accepted lag (3.9), and goes into the same incident |
    | `after-end` pending | Run `make session-close` again after the printed `next close after`, and before the real deadline (above) |
    | `after-end` with `beyond-close-by` | First check the real deadline (above). **If `next close after` is earlier than it,** the flag counted this session only: run `make session-close` after `next close after`, as for any pending result. **Otherwise,** take from the provider lines the latest pending provider time that is earlier than the real deadline, if there is one (`check again after 24 h` and `check the export` count as the run's time plus 24 hours, 3.9), and run `make session-close` after that time and before the real deadline; it decides the providers whose time comes first. The printed `last useful close after` is that time only when the real deadline is the printed `close by`. **In either remaining case,** record the providers still undecided as closed without a decision (below) only once the real deadline has passed; a session run before it sets the clock again, and the next `close` run then serves them |
    | A provider printed `data-stale` | Its export has stopped delivering, or never delivered. Waiting doesn't fix that: check the export (`aws-account`, `azure-account`, or `gcp-account` with `export-check`'s result) before running `make session-close` again |
    | `export-check` failed | Redo design 2.12 item 6 |
    | `activate-tags` failed (exit 1) | The printed `Errors` codes |
    | Any step failed with exit 2, or a provider printed `error` | The printed step, CLI and error code (3.16). `AccessDenied`, `AuthorizationPermissionMismatch` or `PERMISSION_DENIED` points at `contracts/roles.yaml`, the impersonation or the Azure blob data role; a refused configuration points at the package that owns the export. `timeout`: run `make session-close` again later; if every CLI timed out at once, check the deploy container's network first (VPN or exit node, skill `dev-containers`). `output-over-cap`: a wrong table or export, so check its configuration. `cli-missing`: the deploy image lacks the CLI. The other providers' results in the same run stand. Fix it and run `make session-close` again before the real deadline (above), which a session since the printed `close by` may have moved later; record that provider as closed without a decision (below) only once the real deadline has passed without the fix |
    | `activate-tags` or `export-check` pending | Nothing: the next `session` or `close` run checks again |

  - **The close deadline:** a decisive `close` run needs the exports and the cost-read identities, which the idle
    wipe deletes. So `close` runs must come before the real deadline: the idle clock (`LAB_LAST_SESSION_AT`) plus
    `idle.period_days`. The `close by` that `after-end` prints while any provider is pending or `error` (3.9) is that
    deadline when no session or `create` run has set the clock since this session; a later one moves it later.
    Only when the real deadline is missed do the last `cost.json` and `cost.md` stay as written, normally estimated,
    and those providers' after-end results stay pending or `error` for good. The runbook then records them as closed
    without a decision. The leftover check at session
    end and the cleanup job remain the guard for that session's resources (section 9 item 16).
  - `run.yaml` is written in naming-tags 3.3's YAML rules, which 3.4 parses.
- **For QA and people:** the golden files show the report's form.

**What this package needs from packages not yet merged** (each is also in section 9):

| Package | Needs |
|---|---|
| `cloud-credentials` | While `cost-report` runs, each cloud's default CLI identity is its cost-read one: AWS the role `pc-aws0-costread`; Google Cloud the owner impersonating `pc-gcp0-costread@<persist>.iam.gserviceaccount.com` through gcloud's `auth/impersonate_service_account` property, which `bq` follows too (3.12 step 1); Azure the owner. `BIGQUERYRC` points at an empty file (naming-tags section 9 item 13). `contracts/roles.yaml` grants: AWS `bcm-data-exports:ListExports`, `GetExport`, `ListTagsForResource`; `s3:GetObject`, `s3:GetBucketTagging` and `s3:ListBucket` on the export bucket (without `ListBucket`, S3 answers a missing manifest with `AccessDenied` instead of `NoSuchKey` [W13], which 3.10 step 5 relies on); `ce:ListCostAllocationTags`, `ce:UpdateCostAllocationTagsStatus`, and, for the owner decision's backfill (3.13), the write `ce:StartCostAllocationTagBackfill` and the read `ce:ListCostAllocationTagBackfillHistory`; Google Cloud, one project-level custom role holding exactly `resourcemanager.projects.get`, `bigquery.jobs.create`, `bigquery.datasets.get`, `bigquery.tables.list`, `bigquery.tables.get` and `bigquery.tables.getData`, **bound on `persist` at project level**. Not on the datasets: neither export dataset exists when `gcp0-bootstrap` creates the account and its role, the FOCUS linked dataset appears only at the console step, after `gcp0-account`'s apply and again after every wipe, and no later persistent apply is sure to come before the first `close` run. A binding on the standard dataset alone would also hide the FOCUS dataset, since `bq ls` lists only the datasets on which the caller holds `bigquery.datasets.get` [G14]; `report` would then fall back with `focus-missing` and `export-check` would stay `pending` naming `focus`, looking like a withdrawn Preview. No predefined role such as BigQuery Data Viewer or Viewer is needed. No `resourcemanager.projects.list`: a project-level custom role can't hold it, and `gcloud projects list` needs only `get` on each project it returns (3.12 step 2, [G12]). No role on the billing account: 3.12 step 3 needs only `resourcemanager.projects.get` [G5]. **Before this package's QA:** design section 6 says this package's cost-read role is "read-only except ce:UpdateCostAllocationTagsStatus". That criterion must be amended to allow the backfill write first (section 9 item 1), or its QA refuses the role, and `activate-tags` would then fail with `AccessDenied` (exit 2, a failed run) |
| `aws-identity` | The cost-read role is named by the naming module, `pc-aws0-costread`, and holds the AWS permissions above, the two backfill actions included |
| `aws-account` | The FOCUS export reads `FOCUS_1_2_AWS` with `TIME_GRANULARITY` `HOURLY` (or `FOCUS_1_0_AWS`), selects at least the six columns of 3.10, and uses `TEXT_OR_CSV`, `GZIP`, `CUSTOM` and `OVERWRITE_REPORT`; the export and its bucket carry the seven tags with `stack=aws0-account`; the bucket is in the lab account |
| `azure-account` | One FocusCost export at subscription scope, named `pc-az0-account-<qualifier>`, `Daily`, `Csv` with `gzip` or no compression, delivered to the storage account tagged with `stack=az0-account`, with a non-empty root folder (`rootFolderPath`, 3.11 step 3); a lab-marked role assignment giving the owner's object ID Storage Blob Data Reader on that storage account |
| `gcp-identity`, `gcp-account` | The cost-read service account named by the naming module, `pc-gcp0-costread`, in the `persist` project, so its address is `pc-gcp0-costread@<persist>.iam.gserviceaccount.com` (3.12 step 1); its custom role, with the permissions of the `cloud-credentials` row, bound on `persist` at project level by `gcp0-bootstrap`, which creates both the project and the role; the `persist` project labelled `scope=persist`; the standard export's dataset labelled with the seven labels, `stack=gcp0-account`; the Cloud Resource Manager, Cloud Billing and BigQuery APIs on in `persist`, the cost-read service account's project |

## 4. Choices and values

| Choice | Value | Why |
|---|---|---|
| Cloud access | The pinned CLIs in the deploy container, run as argv | No third-party Go modules: nothing to download, no `go.sum`, no new networked make line, offline builds (0007, dev-images 3.14). The CLIs are already pinned and verified in the `infra` image, and signed in with the run's own configuration. Alternative: the providers' Go SDKs, hundreds of modules for three clouds |
| YAML | Own strict subset, 3.4 | The `address-plan` precedent; no library; the subset means the same in YAML 1.1 and 1.2 |
| Record validation | The fields used, with the schema's patterns | Full validation is `session-lifecycle`'s before the container starts; a second profile validator here would duplicate it |
| AWS and Azure format | Gzip CSV | Parquet needs a third-party reader; gzip and CSV are in the standard library. Both providers offer CSV with gzip [W1][A2] |
| AWS export | `FOCUS_1_2_AWS` hourly (or 1.0), `OVERWRITE_REPORT` | Hourly rows for the 2-hour margin (naming-tags 3.13, 3.17); overwrite keeps one documented manifest path per month [W2] |
| Azure export | `FocusCost`, `Daily` | Its finest granularity [A1]; the day rule of 3.9 |
| Google source | FOCUS when its schema holds, else standard | Design 3.9 and section 5; Google says both schemas can change [G1][G2] |
| Cost column | `BilledCost` (Google standard: `cost`) | Cash basis, what the console and invoice show; the lab buys no commitments, so effective cost would be the same |
| Credits | 3.7 | Each source's documented representation |
| AWS tag keys | `k`, `user:k`, `user_k`, conflict rule | AWS documents no FOCUS form; accepting all three, with conflicts unattributed, can't misattribute. D7 records the form AWS writes |
| Settle | aws 24 h, gcp 24 h, azure 72 h | 3.8 |
| First AWS session after an activation | A tag backfill from `activate-tags`, sent once the activation has surely taken effect; AWS stays estimated until the backfill has reached the data | `owner-decisions-1.md` item 1, option B: attributes that session too (COST-6) without changing the session gate. The owner's figure, about $0.01, is the request itself; with the history calls that track it over that session's runs, it comes to about $0.06 once per activation (section 7); the backfill copies the keys' current status back, so it waits for the activation [W11] |
| `effective_by` | Start of `LastUpdatedDate`'s UTC day + 48 h | `LastUpdatedDate` is a date-time, but AWS describes it as "the last date" of the change [W6], so only its UTC date is trusted: up to a day of slack, plus activation's 24 hours [W8]. Too late costs at most a day's wait; too early would backfill an inactive status |
| Backfill state | `aws-tags.json` next to the record, read by `report` and `after-end` | Stateless runs: the next tool in the same run, and a later `close`, read the state there instead of making more Cost Explorer requests |
| Backfill limits | No request within 24 hours of the newest one, read from the history call already made; a failed backfill call is `error` with exit 2, and `aws-tags.json` is still written | AWS allows one request every 24 hours [W11], so a request inside that time would only fail the run. Exit 2 makes a real failure, such as a missing permission, fail the run where the owner sees it; the written state stops `report` from showing an older one |
| After-end cutoff | Margin for rows ≤ 1 h; the end for longer rows | The cost policy's margins; naming-tags section 9 item 16 |
| Session end without `ended_at` | `expires_at` stands in, for the window, the label and the after-end cutoff; the cutoff also adds `cleanup.max_staleness_hours` | A crashed or aborted session is the one most likely to leave resources behind; refusing it (exit 2) would leave its check undecided for good. Every session record has `expires_at`, and the cleanup deletes what is past it, within the lag the cost policy accepts between its runs, so cost tagged after the margin plus that lag is a finding. The run's time instead would sweep a day or more of untagged cost into the unattributed line |
| Stale data | `data_as_of` unmoved, or no data after the end, for longer than `stale_after`: 48 h on AWS and Google Cloud, 72 h on Azure (3.9) | Each is the longest gap a healthy export can leave: AWS refreshes one to three times a day, Google loads throughout the day, and Azure runs once per UTC day at a varying time, a run taking up to 24 hours. A shorter Azure limit would send the owner after a working export; a rule based on the settle time would fire on Azure only after `close by`. Only AWS and Azure lack another check (`export-check` covers Google) |
| Printed times | Never a time that has passed: `check again after 24 h` instead | A past time gives the owner no wait, and each needless repeat costs a Cost Explorer request |
| Untagged rows longer than a day | Their own line per provider, in no total | Monthly tax, fees and credits overlap every session window of their month. Counting them in each session's unattributed line would repeat the month-to-date amount in every report. Prorating them would spread a month-to-date amount over hours it didn't accrue in. A line of their own keeps them visible and keeps the totals right |
| Where the steps run in a `session` run | At its start, after the gate, never part of it; failures recorded, never skipping a step, the run failed at its end on exit 1 or 2 | Earliest activation for the session's own cost; a Cost Explorer throttle or an undelivered Google export must never block a session or skip the teardown, the idle clock or the container's removal. A failed guardrail check must still be seen |
| Google identity check | gcloud's `auth/impersonate_service_account` must be the cost-read service account, before any call | AWS and Azure refuse a wrong identity first; without this, Google reads would succeed as the owner and the cost-read grants would never be tested |
| Google project rule | `gcloud billing projects describe` for each label-matched project | Needs only `resourcemanager.projects.get` [G5]. Listing a billing account's projects needs a billing-account role, and without an organization only predefined ones can be granted there (design S49); the narrowest gives payment and pricing data for the whole account |
| CLI error codes | One fixed pattern per CLI, a strict code pattern, else `unrecognised` | Tells a permission problem from a missing resource without printing names or IDs; the deploy container is gone after the run, so reproducing a failure by hand is costly |
| Exit codes | 0, 1, 2, 3 | Three check states plus errors, one-to-one with `checks` |
| BigQuery caps | `--maximum_bytes_billed=1073741824`, `--max_rows=100000` | The lab's billing data is megabytes, so a query reaching 1 GiB is a wrong table; `bq` prints only 100 rows by default, so the cap is raised and a full page treated as truncation |
| Azure API version | Cost Management Exports `2025-03-01` | Documents the list call, `FocusCost`, `deliveryInfo.destination` and `compressionMode` [A1] |
| Limits | 512 MiB per data file, 64 MiB of stdout, 120 s and 600 s timeouts | Far above the lab's data, low enough to stop a runaway |
| Outputs | `cost.json`, `cost.md`, next to the record | Design 3.9 |
| Versions | Go 1.27 (image 1.27.4, released 2026-11-10); `actions/checkout` `3d3c42e5aac5ba805825da76410c181273ba90b1` (v7.0.1); no module | Already pinned and checked by earlier packages |

## 5. Skills the coder must load

`finops`, `dev-containers`, `security`, `aws`, `azure`, `gcp`, `developer-platform`.

## 6. Verification

**V0, the coder, before writing code** (stop and report on any difference):

- (a) In a `make dev-up DEV_IMAGE=infra` container (no network, no credentials), each subcommand and flag used in 3.10
  to 3.14 is in the pinned CLI's help: `aws <service> <operation> help` for `sts get-caller-identity`,
  `bcm-data-exports list-exports`, `list-tags-for-resource`, `get-export`, `s3api get-bucket-tagging`, `get-object`
  (with `--expected-bucket-owner`), `ce list-cost-allocation-tags` (with `--no-paginate`),
  `update-cost-allocation-tags-status`, `list-cost-allocation-tag-backfill-history` (with `--max-results` and
  `--no-paginate`) and `start-cost-allocation-tag-backfill` (with `--backfill-from`), plus the global
  `--no-cli-pager`; `az account show`, `az storage account list`, `az rest`, `az storage blob list` and `download`
  with `--help`; `gcloud config get --help`, `gcloud projects list --help` and `gcloud billing projects describe
  --help`; `bq --helpfull` for the global `--format`, `--headless`, `--quiet` and `--project_id`, and `bq help ls`,
  `bq help show`, `bq help query` for `--max_results`, `--schema`, `--use_legacy_sql`, `--maximum_bytes_billed`,
  `--max_rows` and `--parameter`. Also, offline, with `CLOUDSDK_CONFIG` pointing at an empty temporary directory:
  `gcloud config get auth/impersonate_service_account` shows the value unset (and on which stream and with which exit
  code), then after `gcloud config set auth/impersonate_service_account <a fixture address>`, then with
  `CLOUDSDK_AUTH_IMPERSONATE_SERVICE_ACCOUNT` set to another address, which must win. These are the forms the fake and
  3.12 step 1 use. If a help command needs the network or a sign-in, report it rather than working around it.
- (b) At the sources: Google's FOCUS schema page [G1] (the `x_Labels` subfields `key` and `value`, `x_Credits.Amount`,
  `BilledCost = cost + credits.amount`, `x_ExportTime`) and standard page [G2]; the AWS manifest [W3] and `GetExport`
  [W4] fields; `LastUpdatedDate` [W6] and the backfill request and history fields [W11][W14]; the Azure manifest
  fields `exportConfig.exportName`, `exportConfig.type`, `runInfo.startDate` and `blobs[].blobName` [A2][A3]. Also
  the charge periods that AWS's FOCUS 1.2 table dictionary [W1] and Google's two export pages [G1][G2] document for
  `Tax`, `Credit` and `Purchase` rows (Google's standard export: the `cost_type` values `tax` and `adjustment`). 3.6's
  rule doesn't depend on them, so this records, for the handback and the `finops` skill, which categories use periods
  longer than a day.
- (c) A unit test shows `big.Rat.SetString` accepting `1.0E-4` and `-0.5`, after the pattern check of 3.5.

**QA, in this worktree on the Mac:**

| # | Check | Pass when |
|---|---|---|
| V1 | `make cost-report-check` | Exit 0: gofmt clean, vet clean, every test passes, both architectures build |
| V2 | `make cost-report-evidence` | Every test and subtest shows `--- PASS`, and together they cover every row of 3.17's test table, the named tests included |
| V3 | `make -n cost-report-check` | The line has `--network none`, `$(RO_RUN)`'s read-only worktree, `$(GO_IMAGE)`, and no `--env`, `--volume` beyond `RO_RUN` or credential mount |
| V4 | `make lint` | Exit 0 over the new workflow |
| V5 | `make help` | Lists `cost-report-check` and `cost-report-evidence` |
| V6 | Reading | `go.mod` has no `require` and there's no `go.sum`; `testdata/golden/cost.md` and `cost.json` match 3.17's expected table; every figure row in `cost.md` has a label and a timestamp; the SQL and argv in the code match 3.10 to 3.14; no raw tag value, ID or name of 3.15 appears in any output path; `testdata/denylist.txt` covers every ID, name and personal value in `testdata/`; no message prints a downloaded file's key, blob name or URI, or a library error's text (3.3) |
| V7 | `make pin-check` | Passes, if `pin-check` has merged by then |
| V8 | Secret scan | Every commit made with `-c core.hooksPath=tools/secret-scan/hooks` passed; `make secret-scan` reports zero findings |
| V9 | Paths | `git diff --name-only main...HEAD` lists only the paths of section 1 |
| V10 | CI | After the owner pushes, the `cost-report` workflow passes. Deferred until a push |

**Cloud proofs** (need spend requests, section 7):

- **C1 (D6):** at least 24 hours after `aws0-account` was built, the first AWS session's runs. The run that activates
  is that session's `session` run at its start (3.19), or, if the keys hadn't appeared by then, its `close` run (how
  the plan meets D6's wording, section 1). In that run `activate-tags` exits 0 having sent one update, its backfill
  line says `deferred`, and the run records `activate-tags: passed`. The next run, normally that session's `close`
  run, checks them: its `activate-tags` exits 0, and its stdout shows 7 active keys and exactly one status call,
  plus, when the session started before `effective_by` and the run is past it, the history call and at most one
  backfill request (3.13 steps 5 and 7).
- **C2 (D7):** after the first approved session in a cloud, a `close` run decisive by 3.9 writes `cost.json` with
  that provider measured (for AWS also with its tags final, so after the first session's backfill has reached the
  data, 3.8), and `after-end` exits 0. QA compares the provider's `total.before_credits` with the console,
  filtered by the tag or label `session=<id>` over the UTC days of the session and after: AWS Cost Explorer,
  unblended cost, charge type without credits; Google Cloud Reports, cost without credits; Azure Cost analysis,
  actual cost. They differ by at most $0.01. QA also records which AWS tag key form appeared (3.6), and the error
  forms any failed CLI call printed (3.16).

**Evidence per criterion:**

| Criterion | Evidence |
|---|---|
| D1 | V1, V2: `cost`, `source`, `render` and `app` tests on 3.17's fixtures, both Google sources |
| D2 | V2: `TestEveryFigureLabelled`, the label tests; V6 |
| D3 | V2: the after-end tests and variants of 3.17 |
| D4 | V2: the `tags` tests with the fake Cost Explorer |
| D5 | V2: the `exportcheck` tests |
| D6 | C1, which meets D6's wording as section 1 explains: activation in the first session's `session` run (or its `close` run if the keys hadn't appeared), and the next run, normally that `close` run, finding the keys active |
| D7 | C2 |
| COST-5 | The after-end check (D3), a crashed session's included through `expires_at` (3.17's variants), `activate-tags` making AWS session tags visible in cost data (D4), `export-check` catching an undelivered Google export (D5) |
| COST-6 | Per-session, per-site cost from each provider's export (D1, D7), the first AWS session after an activation included, through the backfill (3.17's backfill cases, C2) |
| OBS-7 | Per-site and per-tenant lines (D1, D2) |
| COST-1 | Before- and after-credit figures per provider and in total, the after-credit one comparable with the net budgets, with month-level untagged charges kept out of the totals (D1) |

## 7. Cost

- **Billable in QA:** nothing. Every local check runs offline against fixtures. Estimated $0.
- **At run time** (estimates). Each session has one `session` run and, by the plan's own rules, **two or more
  `close` runs**: AWS and Google Cloud are decidable only once their data reaches `check_end + 24 h`, about 27 hours
  after the end for the fixture session, so the next-day `close` of design 3.7 is normally still pending and the
  owner runs another after its `next close after` (3.9). Azure decides about 4 to 5 days after the end; when the
  owner waits for that printed time, the second `close` covers every provider, otherwise a third is needed. The first
  AWS session after an activation needs about five `close` runs (`deferred`, then the request, then its completion
  and settling).
  - **AWS:** `activate-tags` makes one Cost Explorer request in every run with AWS once the keys are active, at $0.01
    each [S36]: **$0.01 per run**, so about $0.03 a session (one `session` and two `close` runs), $0.04 with a third
    `close`. Once per activation, one $0.01 update. For the first session after an activation only, the backfill
    adds a history call ($0.01) to each of its runs from `effective_by` on, and one backfill request ($0.01), with
    another only after a failed one and never within 24 hours: with its five `close` runs, about $0.12 for that
    session in all, of which about $0.06 is extra. The Data Exports, STS and S3 calls carry no Cost Explorer
    charge. S3 storage is billed at standard S3 rates [W12], and a few GET requests and megabytes of transfer cost
    well under $0.01.
  - **Azure:** management calls are free; a few blob reads and megabytes of transfer cost well under $0.01.
  - **Google Cloud:** about four queries in the `session` run and six in each `close` run, each capped at 1 GiB and
    in practice megabytes, within BigQuery's
    free 1 TiB of queries a month [S26]: $0. The identity check is local, and the Resource Manager and Cloud Billing
    reads are free.
  - **Total:** about $0.03 to $0.04 a session with AWS, and $0 without. So Cost Explorer comes to about $0.06 to $0.08
    a month at two sessions with AWS, and about $0.12 to $0.16 at four, plus about $0.07 once per activation (the
    update and the first session's backfill). Above about three sessions a month this passes design section 4's
    "under $0.10 a month" for Cost Explorer, so section 9 item 1 lists that figure for the design amendment. It stays
    far inside COST-1's budget.
- **Spend requests:** none for local QA. C1 needs the AWS account; besides opening it, it costs up to about $0.05 of
  Cost Explorer requests (status, update, then status, history and one backfill request), not exactly the $0 its
  criterion says (section 9 item 14). C2 runs inside the first approved session's own spend request, adding up to
  about $0.12 of Cost Explorer requests over that session's runs when it is the first AWS session after an
  activation, and about $0.03 otherwise.
- **Teardown:** nothing is created. Temporary files live in the deploy container and go with it; the outputs are
  evidence.

## 8. Security

- **Identities:** the cost-read identity of each cloud only, checked before any other call on AWS (account and role
  ARN), Azure (subscription and tenant) and Google Cloud (the impersonated account must be
  `pc-gcp0-costread@<persist>.iam.gserviceaccount.com`, which `bq` follows too, 3.12 step 1). Its writes are AWS's
  `ce:UpdateCostAllocationTagsStatus`, sent only for the seven lab keys and only while one is inactive, and, by the
  owner decision, `ce:StartCostAllocationTagBackfill`, sent for the session's month, normally once per activation and
  never within 24 hours of another request. Neither creates a resource or grants access, and the account is the lab's
  alone (CON-2), so a backfill touches only the lab's own tag history. On Google Cloud the identity needs no role on
  the billing account: the project rule uses `projects.getBillingInfo`, which needs only `resourcemanager.projects.get`
  [G5], instead of listing the billing account's projects, which would need a predefined billing-account role giving
  payment and pricing data for the whole account. Its project-level custom role holds `resourcemanager.projects.get`
  on `persist` and no `resourcemanager.projects.list`, which such a role can't hold and the listing doesn't need
  [G12], so no predefined role such as Viewer is needed either. That role is bound on `persist` at project level
  (3.19), so its BigQuery read permissions cover every dataset in `persist`. Today that is only the two billing
  exports (design 2.12 item 6), whose data the identity exists to read. A later package that puts other BigQuery
  data in `persist` must revisit this binding. The permissions needed are listed in 3.19 for
  `contracts/roles.yaml`. Design 2.8 and the `cloud-credentials` done-when in design section 6 say the cost-read role
  has one write; the second is for the design amendment (section 9 item 1).
- **The lab's accounts only (SEC-9):** account pins before any read; `--expected-bucket-owner` on every S3 call; the
  AWS export and bucket found by the lab's tags, the Azure storage account by its tags and the export by its marked
  name and destination; the Google project bound to the pinned billing account (naming-tags 3.11).
- **Secrets:** none read, written or logged. Azure uses `--auth-mode login`, never account keys. Billing data stays in
  temporary files inside the deploy container, removed when the command ends.
- **Injection:** argv only, never a shell. BigQuery values go only through query parameters; the three identifiers are
  validated against strict patterns before any use (the project, 3.12 step 2; every dataset name from `bq ls`,
  BigQuery's own rule, step 4; the table, built from validated parts or matched against them) and backticked. No SQL
  comes from input.
- **Untrusted input:** CLI output, manifests and CSV are parsed strictly, with size caps and timeouts. Paths listed in
  a manifest must stay inside the export's own prefix, checked before any download. Numbers, timestamps and currency
  codes are pattern-checked. A parse failure stops the command; nothing is guessed.
- **Public evidence:** `cost.json`, `cost.md`, `aws-tags.json` and the tool's stdout and stderr hold only the closed
  sets of 3.15, plus CLI error codes that pass a strict pattern (3.16), so no ID, name, personal value, resource or
  raw tag value reaches the public repository or a log. Messages are the tool's own fixed text, name downloaded files
  only by provider, month and index, and never repeat a parser's or library's error text (3.3). `TestPublicOutput`
  and `TestPublicStreams` check this against a deny list of every ID, name and personal value in the fixtures, on the
  success path and on the identity, configuration, CLI, manifest-path and parse error paths (3.17). Account IDs
  aren't secret [S35], but aren't needed either.
- **Supply chain:** the standard library only, `GOPROXY=off`, no `go.sum`; the images and action pinned already;
  `tools-build` builds the binary without credentials, and the deploy container runs only that binary (0007).
- **CI:** `contents: read`, no `id-token`, no secrets, `persist-credentials: false`, no network in the test container,
  no `pull_request_target`.
- **Dev containers:** no credentials and no network, as always.

## 9. Risks and open questions

1. **For the next design amendment.** Every design change this plan needs, so the orchestrator can amend them
   together. All but the cost estimate follow from `owner-decisions-1.md` item 1 (the backfill):
   - **2.8:** the cost-read role, "read-only, apart from one write", gains a second write,
     `ce:StartCostAllocationTagBackfill`, and the read `ce:ListCostAllocationTagBackfillHistory`. The AWS "Cost reads"
     cell of its table ("cost reads, plus AWS cost allocation tag activation") gains "and backfill";
   - **3.7:** the run table's `close` row ("Nothing. Cost reads, plus AWS cost allocation tag activation") gains the
     tag backfill request;
   - **3.9:** `activate-tags` also asks AWS to backfill the tags for a session that started before the activation
     took effect, keeps its state in `aws-tags.json` next to the record, and AWS's figures stay estimated until the
     backfill has reached the data. "One status check per run and an update only while keys are inactive" gains the
     history call and the backfill request, for that session only;
   - **section 4:** the list of Cost Explorer calls gains, under `activate-tags`, the history call in that session's
     runs from `effective_by` on, and normally one backfill request per activation;
   - **section 4's estimate, and section 1's COST-7 row** ("estimated at under $0.10 a month"): `activate-tags` makes
     one request in every run with AWS, and each session needs one `session` run and two or more `close` runs
     (section 7). So Cost Explorer costs about $0.03 to $0.04 a session with AWS: about $0.06 to $0.08 a month at two
     sessions and $0.12 to $0.16 at four, plus about $0.07 once per activation. The estimate becomes "about $0.04 per
     session with AWS, about $0.15 a month at four sessions";
   - **section 6, `cloud-credentials` done-when 2:** "the cost-read role is read-only except
     ce:UpdateCostAllocationTagsStatus on AWS" becomes "… except ce:UpdateCostAllocationTagsStatus and
     ce:StartCostAllocationTagBackfill on AWS". `cloud-credentials` runs in the same wave, so this must land before its
     QA (3.19).

   **Not changed:** D6's wording, which the plan meets as section 1 explains. The plan's other choices (the
   `expires_at` stand-in, the untagged period charges, where the steps run and how they fail a run, provider errors,
   the Google identity check, project rule and project-level binding) fill room the design leaves open, and need no
   amendment.
2. **AWS tags and the first session: decided** (`owner-decisions-1.md` item 1, option B). Keys appear up to 24 hours
   after tagged resources exist, and activation takes up to another 24 hours [W8]. A `close` run needs a session to
   close, so the first activation normally happens at the first session's start, in its own `session` run, and that
   session's AWS cost could miss its tags. `activate-tags` therefore backfills the tags for such a session once the
   activation has taken effect (3.13), and AWS's figures stay estimated until the backfill has reached the data (3.8).
   AWS documents no backfill duration, so the first session's AWS report and after-end check may stay estimated and
   pending for several days (item 16); the tool prints why, and when to come back.
3. **AWS's tag key form in FOCUS** is undocumented; 3.6 accepts three forms safely, and C2 records which one is real.
   It then becomes a proposed `finops` skill fact.
4. **Google's FOCUS export is in Preview,** and Google warns its schema can change [G1]. The schema check falls back
   to the standard export with a reason, and `--gcp-source` can force either. `export-check` then reports `focus` as
   pending rather than failing every run (3.14).
5. **Month boundaries:** AWS stops refreshing a billing period once it ends [W2], and an Azure month-to-date export
   moves to the new month. A session ending near midnight on a month's last day may miss late data for that month.
   Accepted for a short-lived lab; the label still shows the newest data timestamp.
6. **Untagged credits:** AWS applies credits at the bill level [E3], so its credits may land in the unattributed
   line, or, when written for a whole billing period, among the untagged period charges (3.6). Per-site after-credit
   figures may then equal the before-credit ones. The session totals stay right, and no month-level amount repeats
   in them.
7. **Azure credits are invisible** in its cost data [S44]: its after-credit figures are gross. Never under-reports.
8. **Cost without tags in cost data,** such as Azure child resources on an offer without tag inheritance [S5], or
   Google networking types without labels (design 3.4), lands in the unattributed line, which exists for this.
9. **Settle times are conservative,** so a next-day `close` may be estimated or pending; the tool prints the next
   useful `close` time, never one that has passed, and this session's `close by` deadline (3.9). Google documents no
   upper bound on its delay [S63]. An export that stops delivering, or never delivers, shows as `data-stale` once its
   `stale_after` has passed (48 hours, 72 on Azure), on AWS and Azure too, where no other check would notice it.
10. **The owner's blob data role on Azure** is `azure-account`'s to add (3.19); without it, Azure reads fail with exit
    2, printing Azure's error code (3.16).
11. **Choosing the cost-read identity** during a `session` or `close` run is `cloud-credentials`' and
    `session-lifecycle`'s (3.19). The tool refuses a wrong identity on every cloud, Google's impersonation included.
12. **Interfaces imposed on later packages:** the AWS export's format and overwrite mode; the Azure export's name,
    granularity, format, non-empty root folder and the owner's role; the dataset labels; the Google cost-read service
    account's name and project, its role's project-level binding on `persist`, and the APIs on in `persist`; and for
    `session-lifecycle`, where the steps run, the `ended_at` write, how results decide the run, the kept output and
    the runbook's responses (3.19). They fit the design, which leaves these open; the orchestrator passes them into
    those packages' briefs.
13. **The Google SQL can only run in the cloud.** Offline tests pin its text; V0 checks its columns at the source; C2
    runs it for real.
14. **C1's "spend $0"** is up to about $0.05 of Cost Explorer requests in practice (section 7).
15. **Size:** two stages (3.1).
16. **Close runs have a deadline.** A measured report and an after-end decision need the exports and the cost-read
    identities, which the idle wipe deletes once the idle period (7 days) has passed since the idle clock was last
    set, at a session's start or end or by a `create` run; `close` runs don't set it (design 2.3, 3.7). Meanwhile, the
    first AWS session after an activation needs about 4 to 5 days (`deferred` until `effective_by`, a backfill of
    undocumented duration, then 24 hours to settle); Azure is decidable about 4 days after the end (3.9's example:
    ended 12-15, decidable 12-20); and Google documents no upper bound. So `after-end` prints this session's `close
    by` while any provider is pending or `error` (3.9), adds `beyond-close-by` when the close that serves every
    pending provider falls after it, with `last useful close after` when some provider can still be decided before
    it. The tool can't see the idle clock, which any later session or `create` run moves, so `session-lifecycle`'s
    runbook works from the real deadline, `LAB_LAST_SESSION_AT` plus the idle period, and gives up a decision only
    once that has passed (3.19). Then the report stays as last written and the undecided after-end results stay
    pending or `error` for good. Passing the clock into the tool would need `session-lifecycle` to read it in every
    `close` run and a new flag; the runbook check is simpler and gives the same answer. Letting `close` runs set the
    idle clock would remove the deadline but keep the persistent resources longer (COST-4); not proposed.
17. **Untagged period charges** appear, month to date, on every report of that month, on their own line. A reader
    could take them for the session's own cost; `cost.md` says what they are, and no total includes them (3.15).

## Sources

Design sources [S*n*] are those of `docs/architecture/foundations.md`. Checked in December 2026:

| Ref | Fact | Source |
|---|---|---|
| C1 | FOCUS 1.2 `Tags`: KeyValueFormat; provider-defined keys prefixed; no prefix when a provider has only one user-defined tag scheme | https://focus.finops.org/docs/specification/v1-2/columns/tags/ |
| C2 | FOCUS 1.2 `BilledCost`, `ChargeCategory` and its values `Usage`, `Purchase`, `Tax`, `Credit`, `Adjustment`; `BillingCurrency` an ISO 4217 alphabetic code (security-engineer's round-1 review) | https://focus.finops.org/wp-content/uploads/2025/05/FOCUS-spec-v1_2.pdf |
| W1 | AWS FOCUS 1.2 and 1.0 tables `FOCUS_1_2_AWS`, `FOCUS_1_0_AWS`; output GZIP or Parquet; 1.2 `TIME_GRANULARITY` HOURLY, DAILY or MONTHLY, 1.0 hourly only; 1.2 `Tags` include cost category tags with the `aws:tags:CostCategory/` prefix | https://docs.aws.amazon.com/cur/latest/userguide/table-dictionary-focus-1-2-migrating.html |
| W2 | Data Exports paths `<prefix>/<export-name>/data/<partition>/` and `metadata/<partition>/<export-name>-Manifest.json`; the manifest is delivered after the data files; refresh at least once and up to three times a day; the current billing period refreshed until it ends; overwrite versus new files | https://docs.aws.amazon.com/cur/latest/userguide/dataexports-export-delivery.html, https://docs.aws.amazon.com/cur/latest/userguide/dataexports-create-standard.html |
| W3 | Manifest fields `executionId`, `exportArn`, `columns`, `dataFiles` (full S3 URIs) | https://docs.aws.amazon.com/cur/latest/userguide/dataexports-manifest.html |
| W4 | `GetExport`: `DataQuery`, `DestinationConfigurations.S3Destination` (`S3Bucket`, `S3BucketOwner`, `S3Prefix`, `S3Region`, `S3OutputConfigurations`), `ExportStatus`; `S3OutputConfigurations` `Format` `TEXT_OR_CSV`/`PARQUET`, `Compression` `GZIP`/`PARQUET`/`ZIP`, `OutputType`, `Overwrite` `CREATE_NEW_REPORT`/`OVERWRITE_REPORT` | https://docs.aws.amazon.com/aws-cost-management/latest/APIReference/API_DataExports_GetExport.html, https://docs.aws.amazon.com/aws-cost-management/latest/APIReference/API_DataExports_S3OutputConfigurations.html |
| W5 | `aws bcm-data-exports list-tags-for-resource` returns `ResourceTags` | https://docs.aws.amazon.com/cli/latest/reference/bcm-data-exports/list-tags-for-resource.html |
| W6 | `ListCostAllocationTags`: `TagKeys` up to 100, `Type`, `Status`, 100 results by default, and `LastUpdatedDate`, "the last date that the tag was either activated or deactivated", a string of 20 to 25 characters matching `^\d{4}-\d\d-\d\dT\d\d:\d\d:\d\d(([+-]\d\d:\d\d)\|Z)$` (`CostAllocationTag`); the CLI paginates unless `--no-paginate` | https://docs.aws.amazon.com/aws-cost-management/latest/APIReference/API_ListCostAllocationTags.html, https://docs.aws.amazon.com/cli/latest/reference/ce/list-cost-allocation-tags.html |
| W7 | `UpdateCostAllocationTagsStatus`: up to 20 entries, `Errors` per entry, same-status updates don't fail, `LimitExceededException` | https://docs.aws.amazon.com/aws-cost-management/latest/APIReference/API_UpdateCostAllocationTagsStatus.html |
| W8 | Tag keys can take up to 24 hours to appear after being applied, then up to 24 hours to activate | https://docs.aws.amazon.com/awsaccountbilling/latest/aboutv2/activating-tags.html |
| W9 | User-defined tag names have the prefix `user:` in the cost allocation report | https://docs.aws.amazon.com/awsaccountbilling/latest/aboutv2/custom-tags.html |
| W11 | `StartCostAllocationTagBackfill`: backfills the current activation status of all tag keys from `BackfillFrom` (the first day of a month, up to 12 months back) to the request; once every 24 hours; `BackfillLimitExceededException` while one is in progress; Cost Explorer, Data Exports and CUR pick it up at their once-a-day refresh | https://docs.aws.amazon.com/aws-cost-management/latest/APIReference/API_StartCostAllocationTagBackfill.html, https://docs.aws.amazon.com/awsaccountbilling/latest/aboutv2/cost-allocation-backfill.html |
| W12 | Export data in S3 is billed at standard S3 rates | https://docs.aws.amazon.com/cur/latest/userguide/dataexports-s3-bucket.html |
| W13 | `GetObject` on a missing key returns 404 (`NoSuchKey`) with `s3:ListBucket` on the bucket, and 403 (access denied) without it | https://docs.aws.amazon.com/AmazonS3/latest/API/API_GetObject.html |
| W14 | `ListCostAllocationTagBackfillHistory`: `MaxResults` up to 1000, `NextToken`; each request's `BackfillFrom`, `BackfillStatus` (`SUCCEEDED`, `PROCESSING`, `FAILED`), `RequestedAt`, `CompletedAt`, `LastUpdatedAt`, the four times with `LastUpdatedDate`'s pattern and length (W6), and every field "Required: No" | https://docs.aws.amazon.com/aws-cost-management/latest/APIReference/API_ListCostAllocationTagBackfillHistory.html, https://docs.aws.amazon.com/aws-cost-management/latest/APIReference/API_CostAllocationTagBackfillRequest.html |
| W15 | The AWS CLI reports a service error as `An error occurred (<code>) when calling the <operation> operation: …` | https://docs.aws.amazon.com/cli/latest/userguide/cli-chap-troubleshooting.html |
| E1 | Reported, not AWS: in a gzip CSV CUR 2.0 export, map columns are JSON strings and timestamps look like `2025-08-01T00:00:00.000Z` | https://www.elastic.co/docs/reference/integrations/aws_billing |
| E2 | Reported, not AWS: CUR 2.0 `resource_tags` keys carry a `user_` prefix | https://community.amazonquick.com/t/aws-cur-2-0-resource-tags/43240 |
| E3 | Reported, not AWS: credits apply at the bill level, and AWS decides which line items they offset | https://sentasity.com/insights/whitepaper/reading-the-aws-bill-field-guide |
| E4 | Reported, not Google: gcloud prints failures as `ERROR: (gcloud.<command>) PERMISSION_DENIED: …` | https://stackoverflow.com/questions/52167792/gcloud-projects-list-permission-denied |
| E5 | Reported, not Microsoft: az prints ARM failures as `ERROR: (AuthorizationFailed) …`, and blob data failures with `ErrorCode:AuthorizationPermissionMismatch` | https://github.com/Azure/azure-cli/issues/33091, https://stackoverflow.com/questions/78351027 |
| E6 | Reported, not Google: bq prints failures as `BigQuery error in ls operation: Not found: Dataset …` | https://stackoverflow.com/questions/50247293/weird-issue-bigquery-dataset-not-found |
| G1 | Google FOCUS export (Preview): dataset `gcp_billing_immutable_<billing account>_<location>`, table `gcp_billing_export_focus_<billing account>`; `BilledCost` NUMERIC = `cost` + `credits.amount`; `ListCost`; `ChargePeriodStart` TIMESTAMP; `x_Credits` RECORD REPEATED (`Id`, `Name`, `Amount` NUMERIC); `x_Labels` RECORD REPEATED (key, value); `x_ExportTime`; the schema can change | https://docs.cloud.google.com/billing/docs/how-to/export-data-bigquery-tables/focus-export (also its German version, `?hl=de`) |
| G2 | Google standard export: table `gcp_billing_export_v1_<billing account>`, hourly `usage_start_time` and `usage_end_time`, `export_time`, labels and credits; the schema can change | https://docs.cloud.google.com/billing/docs/how-to/export-data-bigquery-tables/standard-usage |
| G3 | BigQuery column names are case-insensitive | https://docs.cloud.google.com/bigquery/docs/schemas, https://docs.cloud.google.com/bigquery/docs/troubleshoot-schemas |
| G4 | Query parameters can't replace identifiers; `bq query --parameter=name:type:value` with `--use_legacy_sql=false` | https://docs.cloud.google.com/bigquery/docs/parameterized-queries |
| G5 | `gcloud billing projects describe <project>`; `projects.getBillingInfo` needs only `resourcemanager.projects.get` on the project (Project Viewer); `ProjectBillingInfo` `projectId`, `billingAccountName`, `billingEnabled` | https://docs.cloud.google.com/sdk/gcloud/reference/billing/projects/describe, https://docs.cloud.google.com/billing/docs/reference/rest/v1/projects/getBillingInfo, https://cloud.google.com/billing/docs/access-control |
| G6 | Reported, not Google: the standard table's billing account ID has its dashes replaced by underscores | https://brainagents.ai/blog/gcp-billing-export-bigquery-guide |
| G7 | Google's examples sum `CAST(cost AS NUMERIC)` and `CAST(c.amount AS NUMERIC)` over `UNNEST(credits)` | https://docs.cloud.google.com/billing/docs/how-to/bq-examples |
| G8 | `gcloud config get SECTION/PROPERTY`; `auth/impersonate_service_account` takes one account or a comma-separated delegation chain, and makes every API request as that account | https://cloud.google.com/sdk/gcloud/reference/config/get, https://docs.cloud.google.com/docs/authentication/use-service-account-impersonation |
| G9 | `bq` uses the service account set in gcloud's `auth/impersonate_service_account` (checked by the security-engineer's round-1 review, page updated 2026-12-09) | https://docs.cloud.google.com/bigquery/docs/reference/bq-cli-reference |
| G10 | A named query parameter is `@` and an identifier; a reserved keyword such as `FROM` or `TO` isn't an identifier unless quoted (reported failure: googleapis/google-cloud-node#2648) | https://docs.cloud.google.com/bigquery/docs/parameterized-queries, https://docs.cloud.google.com/bigquery/docs/reference/standard-sql/lexical |
| G11 | Dataset names: letters, digits and underscores, up to 1,024 characters | https://docs.cloud.google.com/bigquery/docs/datasets |
| G12 | `projects.list` returns the projects on which the caller holds `resourcemanager.projects.get`; `resourcemanager.projects.list` matters only on a parent folder or organization, and a project-level custom role can't hold permissions usable only at that level (reported refusal: terraform-google-modules/terraform-google-iam#158) | https://cloud.google.com/resource-manager/reference/rest/v1/projects/list, https://docs.cloud.google.com/iam/docs/roles-overview |
| G13 | Cloud Billing exports data to BigQuery automatically throughout the day | https://docs.cloud.google.com/billing/docs/how-to/export-data-bigquery |
| G14 | `datasets.list` returns only the datasets on which the caller holds `bigquery.datasets.get` (security-engineer's round-3 review) | https://docs.cloud.google.com/bigquery/docs/listing-datasets |
| A1 | Cost Management Exports `2025-03-01`: list at `/{scope}/providers/Microsoft.CostManagement/exports`; `definition.type` includes `FocusCost`; `deliveryInfo.destination` `container`, `resourceId`, `rootFolderPath`; `compressionMode` `gzip`, `none`, `snappy`; `format` | https://learn.microsoft.com/en-us/rest/api/cost-management/exports/list?view=rest-cost-management-2025-03-01, https://learn.microsoft.com/en-us/azure/templates/microsoft.costmanagement/2025-03-01/exports |
| A2 | Exports as CSV (gzip) or Parquet (snappy); partitioning always on; a manifest per run; daily exports overwrite by default; a daily export runs once in each UTC day, at times that vary with load, its data should be available within 4 hours of a run's start, and a run can take up to 24 hours to complete ("Understand schedule frequency") | https://learn.microsoft.com/en-us/azure/cost-management-billing/costs/tutorial-improved-exports |
| A3 | The manifest's `exportConfig`, `runInfo.startDate` and `blobs[].blobName`; the export path layout | https://learn.microsoft.com/en-us/cloud-computing/finops/toolkit/hubs/data-processing |
| A4 | Owner, Contributor and Reader give no access to blob data through Entra ID; Storage Blob Data Reader does | https://learn.microsoft.com/en-us/azure/storage/blobs/authorize-access-azure-active-directory |
| A5 | Cost Management writes `Tags` without its outer braces (a known bug) | https://learn.microsoft.com/en-us/cloud-computing/finops/toolkit/help/data-dictionary |
