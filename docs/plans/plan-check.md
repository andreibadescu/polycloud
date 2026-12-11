# Plan: plan-check

- **Owner:** finops-engineer. **Consulted:** security-engineer.
- **Design:** [foundations](../architecture/foundations.md), sections 2.5, 2.7 to 2.9, 3.1, 3.3 to 3.7, 3.10, 3.11, 5
  and 6; decisions 0002 to 0005, 0007, 0010 and 0011; naming-tags plan 3.3, 3.7, 3.10 to 3.12, 3.14, 3.17 and section
  9; address-plan plan 3.1 to 3.6; dev-images plan sections 2 and 3.2, 3.7, 3.8 and 3.14; secret-scanning plan 3.8.
- **Owner decisions** (`.work/plan-check/owner-decisions-1.md`, 2026-12-11) and the round-1 fix brief are applied:
  `cloud-credentials`' `make apply` runs plan-check (3.3, 3.15); Azure pins are literals plan-check compares; the
  GitHub provider is pinned to the repository's owner and its changes to the repository (3.8.3).
- **Facts checked** at the sources listed at the end, in December 2026. **No new version is pinned:** the tool is a Go
  module with no dependencies, built and tested in the `go` image already in `containers/images.lock` (Go 1.27.4), and
  its workflow reuses the `actions/checkout` commit that `lint.yml` and `address-plan.yml` pin.
- **Size:** five stages, one coder context each, in this worktree and in this order (3.1).
- **Follow-up taken from `.work/state.yaml`:** "plan-check: refuse local-exec/remote-exec provisioners and the external
  data source in stacks". Terraform runs data sources during the plan, before check mode can read the plan JSON, so
  prevention is the pre-init check (3.16), run before every `init` and `plan`: it keeps every provider off the list
  (3.9), `hashicorp/external` included, out of the committed lock files, and refuses any `provisioner` block in the
  configuration's source, `removed` blocks included. Check mode (3.8.1) detects the same things in the plan, and
  Terraform 1.14's actions, which can run local commands too.

## 1. Goal, requirement IDs, done when

**Goal:** A tool that reads Terraform plan JSON inside the deploy container and fails on a taggable resource without
the mandatory tags, a name outside the scheme or its type's limit, a session expiry past the cap, expires=idle outside
bootstrap and baseline stacks, mixed stack classes, a provider without the pinned lab identifiers, a Google Cloud
network that isn't custom mode (section 3.5), or a replacement caused only by a tag change

**Requirement IDs:** COST-5, PLAT-4, REPO-3, SEC-9, NET-5

**Done when:**

- D1. in the go container, it passes compliant synthetic plan JSON fixtures for all three providers and fails each
  non-compliant fixture with a message naming the resource and the rule, without printing attribute values
- D2. it validates every example in contracts/tag-examples.yaml as the file says
- D3. it fails a fixture google_compute_network with auto_create_subnetworks true or unset, and passes one with false
- D4. Cloud proof, needs each account, spend $0, it passes on a real plan of that cloud's bootstrap and account stacks
  inside the deploy container

**Paths this package may change:** `tools/plan-check/**`, `make/plan-check.mk`, `.github/workflows/plan-check.yml`,
`docs/plans/plan-check.md`. Nothing else: no change to the `Makefile`, `containers/`, `contracts/`, `infra/` or another
package's fragment, and no README or placeholder.

## 2. Inputs relied on

- **Design 2.7 and 3.4, decision 0003:** the seven mandatory keys and their formats; `expires` from the run record,
  capped by the cost policy; `expires=idle` only in bootstrap and baseline stacks; the fallbacks for types without tags
  (Google Cloud networking types in `description`, Azure role assignments and custom role definitions in
  `description`, policy assignments in `metadata`, Azure budgets and exports and Google Cloud budgets by the `pc-`
  name); `Name` accepted on AWS only and `scope` on Google Cloud projects only; values of at most 63 characters.
- **Design 3.3, decision 0002:** the name scheme, the per-type limits, "fails when a name exceeds its type's limit,
  never truncates", one resource group per instance named `pc-<site>-<stack>`.
- **Design 3.5, decision 0004:** Google Cloud VPCs are custom mode; auto mode is the Terraform resource's default
  [S52]; "`plan-check` fails any other network"; the VPC is global, so `gcp0` names it, and each region slot's subnets
  come from that slot's `/14`.
- **Design 2.7 and 2.8:** AWS's deploy role and Azure Policy limit session resources to the regions of slots 1 and 2;
  Google Cloud session stacks, run as the deploy service account, have no region policy because there is no
  organization, and "the plan check and the all-region scan cover it" (3.8.9).
- **Design 2.9, 3.6 and 3.7, decisions 0005 and 0011:** stack classes in `stack.yaml`; instances `<site>-<stack>`;
  session stacks take `session_id`, `expires` and `package` from the run record; every provider configuration pins the
  identifiers in `contracts/accounts/<provider>.yaml` (AWS `allowed_account_ids`, an explicit Azure tenant and
  subscription, the Google Cloud billing account); "the plan check also verifies that providers carry the pins";
  stacks reference each other through provider data sources, "never `terraform_remote_state`".
- **Design 2.9 and 3.10, decisions 0007 and 0010:** plan JSON holds secrets in plain text and lives only in the deploy
  container's in-memory `/run/plans`; the deploy container mounts the worktree read-only at `/work` and runs only
  binaries `make tools-build` built in the `go` container without credentials, at `build/bin/linux-<arch>/<name>`,
  from a main package in `cmd/<name>/`; a package runs its tool there with `make deploy-exec TOOL=<name> ARGS=…`
  (`cloud-credentials`); `init` runs with `-lockfile=readonly` against the stack's committed `.terraform.lock.hcl`,
  and providers are the only thing a run downloads.
- **Owner decision 1 (2026-12-11):** `cloud-credentials`' `make apply`, the single apply path, runs plan-check between
  `terraform plan` and `apply`; the identity and account briefs carry the stack conventions of 3.15.
- **Owner decision 2.2 (dev-images plan section 2):** the repository is `andreibadescu/polycloud`, owned by a user
  account (also `POLYCLOUD_REPOSITORY` in `make/containers.mk`).
- **Round-1 fix brief:** Azure tenant and subscription pins are literals that plan-check compares; `integrations/github`
  is pinned to the owner's account and repository, as decision 0011 pins the clouds.
- **Design 5:** "Terraform replaces a resource because a tag changed … The plan check flags replacements caused only by
  tag changes."
- **naming-tags (merged):**
  - `infra/modules/naming/rules.yaml` (its 3.7): `patterns`, `tag_keys`, `description_prefix`, `extra_keys`
    (`Name: aws`, `scope: google_project`), `scopes`, `limits`, `components`, `defaults`, `types` (form, min, max,
    global, forbidden, `node_resource_group_max`);
  - the forms and checks of its 3.10, the description encoding, metadata rule and fallback form of its 3.11, the
    probes of its 3.12, and "`plan-check`'s key-set rule" of its 3.11 (no `goog-` key in `labels` or
    `terraform_labels`; `goog-` keys ignored only in `effective_labels` outside `terraform_labels`);
  - `contracts/tag-examples.yaml` (its 3.14): five sections, each with `valid` and `invalid` lists;
  - `contracts/tenants.yaml`, `contracts/cost-policy.yaml` (`session.expiry_margin_hours` 3,
    `session.expiry_cap_hours` 12), `contracts/run.schema.json` and its examples, `contracts/accounts.schema.json`
    and its examples, `contracts/stack.schema.json` and its examples;
  - the YAML rules of its 3.3 for contracts: block mappings and sequences, plain or double-quoted scalars, no anchors,
    aliases, tags, flow collections, multi-line scalars, `---` or backslash;
  - its 3.17: "`plan-check` reads `rules.yaml` … and is tested against `contracts/tag-examples.yaml`".
- **address-plan (merged):** `contracts/sites.yaml`: `sites.<code>.provider`, `.region` and `.zones`; the tool
  layout, CLI, `check.sh`, fragment and workflow pattern of its 3.1 and 3.4 to 3.6, followed here.
- **dev-images (merged):** the `go` image (uid 10001, `GOTOOLCHAIN=local`, `CGO_ENABLED=0`, build cache in its own
  `/cache/go/build`); `RO_RUN`, `GO_IMAGE`; the mount rule and flag allowlist of its 3.14; `testdata/` skipped by
  `pin-check` and `tools-build`.
- **repo-skeleton (merged):** the `Makefile` header's fragment, host-tool and lexical rules (GNU Make 3.81); `make
  lint`; `.gitignore` ignores `*.tfplan.json`, so no fixture uses that suffix.
- **secret-scanning (merged):** every `git commit` passes `-c core.hooksPath=tools/secret-scan/hooks`.

## 3. Approach

### 3.1 Stages

| Stage | Delivers | Proves |
|---|---|---|
| 1 | The module, the YAML subset parser, the contract readers, the probes, `-examples` mode, `check.sh`, `make/plan-check.mk`, the workflow, the stage-1 input-error tests | D2 |
| 2 | The plan reader and configuration walker, the registry, plan-level, configuration, instance and provider rules (3.8.1 to 3.8.3), check mode with every later rule wired in as a stub (3.2), the seven compliant fixtures, the case runner, `TestGrammar` and the stage-2 cases | part of D1 |
| 3 | Marking, class and expiry rules (3.8.4, 3.8.5) and their cases | part of D1 |
| 4 | Name rules, Google Cloud network mode, tag-only replacement, Google Cloud regions (3.8.6 to 3.8.9) and their cases | D1, D3 |
| 5 | The pre-init check (3.16), its tests, and its run in `check.sh` | REPO-3, SEC-9 (prevention before `init`) |

Each stage ends with `make plan-check` and `make lint` passing, and is one commit or more on `wp/plan-check`. The seven
compliant fixtures are written in stage 2 exactly as 3.11 specifies, including the tags, names and regions that stages
3 and 4 check; a later coder corrects a fixture only where it departs from 3.11, and says so in the handback. Stages 3
and 4 fill in the rule stubs that stage 2 wired into `check.go`, in their own files.
`TestGrammar` holds the whole reason table of 3.10 from stage 2, so every later case is checked against it. If a coder
finds this plan wrong, they stop and report instead of improvising.

### 3.2 Files

| Path | Stage | What |
|---|---|---|
| `tools/plan-check/go.mod` | 1 | Module `github.com/andreibadescu/polycloud/tools/plan-check`, `go 1.27`, no `require`, so no `go.sum` |
| `tools/plan-check/yaml.go`, `yaml_test.go` | 1 | The contract YAML subset (3.4) |
| `tools/plan-check/contracts.go`, `contracts_test.go` | 1 | Reading `rules.yaml` and the contracts (3.5) |
| `tools/plan-check/probe.go`, `probe_test.go` | 1 | The probes and the tag-examples check (3.6) |
| `tools/plan-check/cli.go` | 1, 2, 5 | `Run(args []string, stdout, stderr io.Writer) int` (3.3, 3.10): `-examples` in stage 1, check mode in stage 2, `-preinit` in stage 5 |
| `tools/plan-check/cli_test.go` | 1, 2, 3, 5 | Usage and input-error tests (3.13); each stage adds its own |
| `tools/plan-check/cmd/plan-check/main.go` | 1 | `os.Exit(plancheck.Run(os.Args[1:], os.Stdout, os.Stderr))` |
| `tools/plan-check/check.sh` | 1, 5 | The container entry script, run with `sh`, mode 100644 (3.14); stage 5 adds the `-preinit` run |
| `make/plan-check.mk`, `.github/workflows/plan-check.yml` | 1 | 3.14 |
| `tools/plan-check/plan.go`, `plan_test.go` | 2 | Plan JSON reading, typed access, the configuration walk, module addresses (3.7) |
| `tools/plan-check/registry.go`, `registry_test.go` | 2 | plan-check's own fixed tables (3.9), the provider list included |
| `tools/plan-check/check.go`, `report.go` | 2 | Running the rules, the class-rule gate of 3.8, findings and output (3.8, 3.10). Stage 2 wires in every rule function of 3.8, those of stages 3 and 4 as stubs in their own files that return no findings, and `report.go` holds the whole reason table of 3.10, so later stages don't change these two files |
| `tools/plan-check/rules_plan.go` | 2 | 3.8.1 to 3.8.3 |
| `tools/plan-check/rules_marking.go` | 2 (stubs), 3 | 3.8.4 and 3.8.5 |
| `tools/plan-check/rules_names.go`, `rules_resources.go` | 2 (stubs), 4 | 3.8.6 to 3.8.9 |
| `tools/plan-check/check_test.go` | 2, 3, 4 | Compliant fixtures, cases and the grammar test (3.13) |
| `tools/plan-check/preinit.go`, `preinit_test.go` | 5 | The pre-init check (3.16) and its tests, on trees built in `t.TempDir()` and on the real `infra/` |
| `tools/plan-check/testdata/repo/**`, `testdata/runs/*.yaml`, `testdata/accounts/*.yaml`, `testdata/stacks/*.yaml` | 2 | Fixture contracts, stacks and run records (3.11) |
| `tools/plan-check/testdata/plans/*.json` | 2 | The seven compliant plans (3.11) |
| `tools/plan-check/testdata/cases/*.json` | 2, 3, 4 | One file per case (3.12) |

The Go package at the module root is `plancheck`. Only the standard library is used: `bytes`, `encoding/json`,
`errors`, `flag`, `fmt`, `io`, `io/fs` (for `filepath.WalkDir`), `os`, `path/filepath`, `regexp`, `sort`, `strconv`,
`strings`, `time`, `unicode/utf8`, and `testing` in tests. No `bufio` (address-plan plan 3.2's reason: its line
limit would stop a read early), no `os/exec`, `net`, `net/http`, `os.Getenv`, `unsafe` or `plugin`: the tool reads
files and prints text.

### 3.3 Where it runs, and its command line

```text
plan-check -repo <dir> -examples
plan-check -repo <dir> -preinit
plan-check -repo <dir> -stack <provider>/<stack> -site <site> -run <run.yaml> <plan.json>
```

- **In the deploy container,** in every Terraform run that can change anything: `cloud-credentials`' `make apply`,
  the single apply path (owner decision 1), and `session-lifecycle`'s session-end destroys (3.15), for every stack
  instance:
  - the pre-init check (3.16) before every `terraform init` and every `terraform plan`, which go ahead only on exit 0;
  - check mode after `terraform plan -out=<file>` (with `-destroy` for a destroy) and `terraform show -json <file>`
    have written the plan JSON to `/run/plans/`, and before `terraform apply <file>`. The apply goes ahead only on
    exit 0. `-repo /work` (the read-only worktree), `-run` the run's `evidence/runs/<run-id>/run.yaml`.
- **In the `go` container** (tests, `-examples` and `-preinit`, locally and in CI), with no network and no
  credentials.
- `flag.FlagSet` in `ContinueOnError` mode, its output set to `io.Discard`, so Go's own messages, which repeat an
  unknown flag's name, are never printed; plan-check prints only its usage line. `-repo` is required and must be a
  directory. Check mode needs `-stack`, `-site`, `-run` and exactly one argument; `-examples` and `-preinit` each take
  none of them, not each other, and no argument. Anything else is a usage error.
- `-stack` must match `^(aws|azure|gcp|github|baremetal|macbook)/[a-z][a-z0-9]*(-[a-z0-9]+)*$` (stack.schema.json's
  `depends_on` form, so no `..` or `/` can reach the path), with the stack part at most `limits.stack` (24) long.
  `-site` must be a site code in `contracts/sites.yaml`. The instance is `<site>-<stack>`.
- Files read, all under `-repo` at fixed relative paths, except the plan and the run record: `contracts/sites.yaml`,
  `contracts/tenants.yaml`, `contracts/cost-policy.yaml`, `infra/modules/naming/rules.yaml`,
  `infra/<provider>/<stack>/stack.yaml`, and `contracts/accounts/{aws,azure,gcp}.yaml` for the provider families the
  plan uses (3.8.3); `-examples` reads `contracts/tag-examples.yaml` instead of the plan, run record, stack and
  accounts; `-preinit` reads only the lock and configuration files under `infra/` (3.16).
- Size limits: the plan at most 64 MiB (`maxPlanBytes`), every YAML file at most 1 MiB (`maxYAMLBytes`), every lock
  or configuration file at most 1 MiB (`maxSourceBytes`), all read through `io.LimitReader` with one byte to spare;
  package variables, so tests can lower them.
- Exit 0 when nothing is found, 1 with findings, 2 on a usage or input error (3.10). `Run` recovers from any panic,
  prints only `plan-check: internal error` on stderr and returns 2, so no value reaches a panic message.

### 3.4 The contract YAML subset

**Decision:** plan-check parses every YAML file with its own small parser for the subset naming-tags 3.3 fixes for
contracts, and rejects everything else. **Why:** the same as address-plan plan 3.2: a YAML library is a third-party
module, with a `go.sum`, a networked download target to review and a supply chain; and a strict subset reads the same
in Terraform's `yamldecode`, YAML 1.1 and YAML 1.2. address-plan's parser has no sequences, which `rules.yaml`,
`tag-examples.yaml` and run records need, and modules don't import each other (decision 0007's "a little parsing code
is duplicated"). **Alternatives:** `go.yaml.in/yaml/v3` (supply chain, download target, YAML's ambiguities stay open);
converting the contracts to JSON (outside this package's paths).

**Grammar:**

- **Bytes:** valid UTF-8, LF line ends; no byte-order mark, tab, CR, NUL or other control character; no trailing space
  on any line, a line of spaces included.
- **Lines:** blank; a comment (any spaces, then `#`); or an entry. Indents are multiples of two spaces.
- **Mapping entry:** `<key>:` followed by a nested block, or `<key>: <scalar>`. Keys match
  `^[A-Za-z][A-Za-z0-9_-]*$` and are not one of `y`, `n`, `yes`, `no`, `on`, `off`, `true`, `false`, `null` in any
  case. One or more spaces after the colon before a scalar.
- **Comments after an entry:** any entry may end with one or more spaces and a `#` comment.
- **Sequence entry:** `- <scalar>`, `- <key>: <scalar>` or `- <key>:`. The last two open a mapping whose further keys
  sit at the dash's indent plus two.
- **Nesting:** a key's nested block (a mapping or a sequence) starts on the next entry line at the key's indent plus
  two; in a sequence item, the item's keys are at the dash's indent plus two and their nested blocks at plus four. A
  block holds entries of one kind. At most 16 levels.
- **Double-quoted scalars:** `"…"` with no `\` and no `"` inside; any UTF-8 printable text; always strings.
- **Plain scalars:** run to the end of the line or to the first ` #`, with trailing spaces dropped. They don't start
  with any of `- ? : , [ ] { } # & * ! | > ' " % @` or a backtick, and hold no `: `, no `\`, and don't end with `:`.
  `null` is null, `true` and `false` are booleans, `^(0|[1-9][0-9]*)$` is an integer (int64; the contracts hold no
  negative number, and a leading `-` is refused above), and anything else is a
  string, except these ambiguous forms, which are errors ("quote it"): `y`, `n`, `yes`, `no`, `on`, `off`, `true`,
  `false`, `null` in any other case, and `~`; `^[-+]?[0-9][0-9_]*$` with a `+` or `_`, or with a leading zero and more
  digits; `^[-+]?0[oxb]`; `^[-+]?([0-9][0-9_]*)?\.[0-9_]*([eE][-+]?[0-9]+)?$` and `^[-+]?[0-9][0-9_]*[eE][-+]?[0-9]+$`
  (floats); `^[-+]?\.(inf|Inf|INF)$`, `^\.(nan|NaN|NAN)$`; `^[-+]?[0-9][0-9_]*(:[0-5]?[0-9])+(\.[0-9_]*)?$`
  (sexagesimal); anything starting `^[0-9]{4}-[0-9]{1,2}-[0-9]{1,2}` (timestamps); `=` and `<<`.
- **Rejected:** `---`, `...`, `%` directives, anchors, aliases, tags, flow collections, block scalars, single quotes,
  an entry with no value and no nested block, a duplicate key, a sequence directly in a sequence (`- - x`), and any
  indent other than the ones above.
- **Errors:** `<path>: line <l>, column <c>: <kind>`, with `<kind>` from a fixed list (for example `tab`, `trailing
  space`, `flow collection`, `ambiguous plain scalar; quote it`, `duplicate key`, `unexpected indent`). An error never
  repeats text from the file.
- **Tree:** `Node{Kind, Line, Col, Keys (in file order), Map, Items, Str, Int, Bool}`, with kinds map, sequence,
  string, integer, boolean and null.

Every file the tool reads today is in this subset: `sites.yaml` (address-plan's stricter subset), `tenants.yaml`,
`cost-policy.yaml`, `tag-examples.yaml`, `rules.yaml` and the run, accounts and stack examples (3.13 tests each).

### 3.5 Contracts read

Each reader fails with exit 2 and `<path>: <key path> <fixed reason>` (for example `contracts/cost-policy.yaml:
session.expiry_cap_hours is missing or not a positive integer`) on a file that doesn't parse or lacks what it needs.
Paths in messages are the fixed relative paths, or the `-run` path as given. Key paths are built only from the key
names the reader expects, `-stack`, `-site` and the instance, and indexes; a key the reader doesn't expect is reported
by its parent's key path and its line (`infra/modules/naming/rules.yaml: limits holds an unknown key at line 12`),
never by its own name, and a value is never quoted (3.10).

- **`rules.yaml`**, strictly, so a change plan-check doesn't understand fails loudly: top-level keys exactly
  `patterns`, `tag_keys`, `description_prefix`, `extra_keys`, `scopes`, `limits`, `components`, `defaults`, `types`;
  `patterns` exactly the nine of naming-tags 3.7, each anchored with `^` and `$` and compiling with Go's `regexp`;
  `tag_keys` seven strings; `extra_keys` a map of key to a provider code (`aws`, `az`, `gcp`: every type with the
  matching prefix, `aws_`, `azurerm_`, `google_`) or a Terraform type (holding `_`: that type only); `limits` with
  positive integers `tag_value`, `stack`, `lab_tags`; `components` a list of strings; `defaults` and every `types`
  entry with `form` one of `hyphen`, `alnum`, `resource-group`, `node-pool`, `fallback`, `s3-account-regional`,
  integer `max`, and optional integer `min` (default 1), boolean `global`, list `forbidden`, integer
  `node_resource_group_max`. Any other key is an error.
- **`sites.yaml`:** for every code under `sites`, its `provider`, optional `region` and optional `zones` (a mapping
  of zone keys to strings; only the values are used, for Google Cloud sites, 3.8.9); nothing else is read.
- **`tenants.yaml`:** the codes under `tenants`.
- **`cost-policy.yaml`:** `session.expiry_margin_hours` and `session.expiry_cap_hours`, positive integers, cap at
  least the margin.
- **`contracts/accounts/<p>.yaml`:** AWS `account_id` (`^[0-9]{12}$`), Azure `tenant_id` and `subscription_id` (lower-case
  GUIDs), Google Cloud `billing_account_id` (`^[0-9A-Z]{6}-[0-9A-Z]{6}-[0-9A-Z]{6}$`), the forms of
  `accounts.schema.json`. A missing file, or a missing, empty or malformed value, is a finding (3.8.3), not an input
  error, since a plan must refuse to run while they're empty (design 3.6).
- **`stack.yaml`:** `class` (`bootstrap`, `baseline`, `session`), `provider`, `package` (the `token` pattern) and
  `sites` (a list of site codes).
- **The run record:** `kind`, `id`, `started_at`, `planned_end`, `expires_at`, and `instances.<instance>.class` and
  `.package`. Fields the rules don't need are ignored; the run tooling validates the record against its schema
  (naming-tags 3.17). The split between stopping and reporting:
  - **Input errors (exit 2),** a record plan-check can't interpret: the file can't be read, is too large or isn't in
    the subset of 3.4; its top level isn't a mapping; `kind` is missing or isn't one of `session`, `create`,
    `destroy` and `close` (run.schema.json), reason `kind is missing or not a run kind`; `instances` is present but
    isn't a mapping; or the instance's entry is present but isn't a mapping.
  - **Findings (3.8.2),** everything else the rules compare: the instance missing from `instances` (or `instances`
    absent); its `class` or `package` missing, not a string or different from `stack.yaml`'s; and, for a session
    stack, `id`, `started_at`, `planned_end` or `expires_at` missing, not a string or malformed (`id` not
    `patterns.session_id`; a timestamp not RFC 3339 in UTC with a `Z`, checked with `time.Parse(time.RFC3339, …)`
    and the `Z` suffix). These name the field and the stack, and as `instance` findings they stop the class rules,
    so `expiry-record` and `expiry-cap` never read a missing or malformed time.

  So `<kind>` in a reason is always one of the four kinds; `<id>` and `<package>` are printed only by class rules,
  which run only after 3.8.2 has checked them (3.10).
- **`tag-examples.yaml`** (`-examples` only): `version` 1, the five sections of naming-tags 3.14 and their fields;
  `why` is ignored; an unknown section or field is an input error.

### 3.6 Probes, and the tag-examples check

The probes answer, for a value alone, what naming-tags 3.12's probes answer, so plan-check and the naming module agree
on every entry of `tag-examples.yaml` (D2). The plan rules (3.8) reuse them and add what only a plan can tell.

- **Tag value** (`key`, `value`): the key is one of `tag_keys` or `extra_keys`; for every key but `Name`, the value
  matches `patterns.tag_value` and is at most `limits.tag_value` (63) long, while `Name` has its own rule below
  (naming-tags 3.12; owner decision 3); then per key: `project` is `polycloud`; `session` is `persistent` or matches
  `session_id` with a real date (`time.Parse("20060102", …)` on its eight digits, so `s-20260230-01` fails); `site` is
  a code in `sites.yaml`; `tenant` a code in `tenants.yaml`; `package` matches `token`; `stack` matches `token` and
  starts with a site code followed by `-`, or with `k8s-`; `expires` is `idle` or matches `expires` with a real time
  (`time.Parse("20060102-1504", …)`); `scope` is one of `scopes`; `Name` is in the hyphen form, at most 64 characters
  (the longest AWS limit), and starts with `pc-<site>-` for a site whose provider is `aws`.
- **Name** (`type`, `name`, and in plan mode the pinned AWS account): the type's rule from `types`, or `defaults` for a
  prefixed type not listed. Checks, in this order, the first failure being the reason (3.10): (1) the form's pattern:
  hyphen, resource-group, fallback and s3-account-regional `^[a-z][a-z0-9]*(-[a-z0-9]+)*$`, alnum and node-pool
  `^[a-z][a-z0-9]*$`; (2) the prefix: `pc-<site>-` for the hyphen-like forms, `pc<site>` for alnum, none for node-pool,
  with `<site>` a code in `sites.yaml`; (3) for a prefixed type, that site's provider is the type's (`aws_`→`aws`,
  `azurerm_`→`az`, `google_`→`gcp`); (4) at most `max`; (5) at least `min`; (6) no substring from `forbidden`; (7) the
  form's own rule: s3-account-regional names end with `-<12 digits>-<region of that site>-an` (in plan mode the 12
  digits are the pinned account when it is filled in); fallback names match `^pc-<site>-<token>-<purpose>$`, where
  `<purpose>` is `[a-z][a-z0-9]{0,9}` and not an index, and decode as naming-tags 3.10 says (the site ends at the first
  hyphen after `pc-`, the purpose has none, the stack is between, a `token` of at most `limits.stack`). Component
  membership and suffixes aren't checked: a name alone can't tell a component from a qualifier (naming-tags 3.12).
- **Description:** matches `^` + `description_prefix` + the `tag_keys` in order, each as `<key>=([a-z0-9-]+)`, joined
  by single spaces, + `$`, built from `rules.yaml`, never written out; then the tag-set check: every pair passes the
  tag-value probe, `stack` starts with `<site>-` (the decoded site) or `k8s-`, and `session` is `persistent` exactly
  when `expires` is `idle`.
- **Metadata** (a map): the seven keys present with string values, then the same tag-set check; other keys, `null`
  values included, are ignored.
- **Fallback name** (`type`, `name`, `site`, `stack`): the name probe passes and the name decodes to that site and
  stack.

**`-examples` mode** runs every entry: each `valid` entry must probe true and each `invalid` entry false, and every
valid fallback name must decode to its `site` and `stack`. Output (3.10) gives the counts per section, or the section,
list and index of each entry that disagrees, never its value.

### 3.7 Reading the plan

- **Input:** the output of `terraform show -json <saved plan>` [TF1]. `encoding/json` with `UseNumber`, into `any`;
  exactly one top-level object and nothing but white space after it. `format_version` must match `^1\.[0-9]+$` (the
  format's major version promises compatibility; minor versions add fields [TF1]).
- **Fields read:** `errored` (false when absent), `complete` (true when absent), `deferred_changes`,
  `action_invocations` (each entry's `address` and `provider_name`), `deferred_action_invocations` (empty when
  absent), `resource_changes` (`address`, `module_address`, `mode`, `type`, `name`, `provider_name`,
  `change.actions`, `change.before`, `change.after`, `change.after_unknown`, `change.replace_paths`), and
  `configuration` (`provider_config` with each entry's `full_name`, `module_address` and `expressions`; `root_module`
  and nested `module_calls.<name>`, each call's `source` and `module`, each module with `resources`: `address`,
  `mode`, `type`, `name`, `provider_config_key`, the keys of `expressions`, and `provisioners[].type`). From
  `prior_state`, which holds the data sources read during the plan [TF12], only the resources of `values.root_module`
  and its nested `child_modules` (at most 32 levels) with `mode` `data` and `type` `google_project`, and of those only
  `values.project_id` and `values.billing_account` (3.8.3, `gcp-project`). Everything else, `planned_values`, the
  rest of `prior_state` and `variables` included, is never read.
- **Typed access:** every field goes through helpers that check its JSON type. A field of an unexpected type is an
  input error, `plan: <field path>: unexpected type`, where the path is built from fixed field names, attribute names
  from the registry, `resource_group_name` and `node_resource_group` (3.8.6) or `auto_create_subnetworks` (3.8.7),
  and indexes only (for example
  `resource_changes[3].change.after.tags`). It ends at that attribute: a key inside a map from the plan (a tag key, a
  module call's name) is never part of it.
- **Unknown values:** a value is unknown when `after_unknown` holds `true` at its path, or an object or array there
  containing `true` [TF1]; `after` omits unknown values.
- **Which changes are checked:** `mode` `managed` only. `change.actions` must be one of `[no-op]`, `[create]`,
  `[read]`, `[update]`, `[delete]`, `[forget]`, `[delete, create]`, `[create, delete]`, `[create, forget]`,
  `[forget, create]` [TF2]; anything else is an `action` finding, and no other rule looks at that change. A change is
  checked when its list holds `create` or `update`, or is `[no-op]`: the resources the plan leaves in place must comply
  too. Deletes and forgets are skipped. The provider rules `provider-denied` and `provider-family` (3.8.3) look at
  every resource change instead, of any mode and action, since a delete or a deferred read runs the provider too.
- **The configuration walk:** the root module and every module call, recursively (at most 32 levels). In Terraform
  1.17.3 a configuration resource's `address` is relative to its module, for example `aws_s3_bucket.x` in
  `module_calls.extra.module` (measured at V0, owner decision 4). So the walk carries each module's path, `module.extra`
  here, joined by `.` for nested calls and empty for the root, and a configuration resource's absolute address is
  that path, a `.`, then its `address` (`module.extra.aws_s3_bucket.x`), or just its `address` in the root module;
  this absolute address is the one findings print. A checked resource change finds its configuration resource by its
  `module_address` with instance keys removed, which must equal the walk's module path, then its `mode`, `type` and
  `name`. Module addresses parse as `module.<name>`, `<name>` matching `[A-Za-z_][A-Za-z0-9_-]*`, optionally
  followed by `[<number>]` or `["<string>"]` (Go-quoted, `\"` and `\\` escapes), joined by `.`; anything else, or a
  checked change with no configuration resource, is an input error.
  Each module's directory is tracked for `module-source` (3.8.1): `infra/<provider>/<stack>` for the root, and for a
  call, its `source` resolved from its caller's directory. A module call's name must match `[A-Za-z_][A-Za-z0-9_-]*`,
  Terraform's identifier form, else it is an input error (`not a module address`), since it appears in subjects.

### 3.8 Rules

Each rule has an ID, used in the output and the tests. "Cloud types" are resource types starting `aws_`, `azurerm_` or
`google_`. Rules marked "class rule" run only when no `instance` finding exists, because they compare with the
instance and the run record.

#### 3.8.1 Plan-level and configuration rules (stage 2)

| ID | Fails when |
|---|---|
| `plan-errored` | `errored` is true |
| `plan-incomplete` | `complete` is false, or `deferred_changes` or `deferred_action_invocations` is non-empty |
| `action` | a managed change's action list isn't one of 3.7's |
| `action-invocation` | `action_invocations` is non-empty: one finding per invocation, by its `address`. Terraform 1.14 actions run provider code at apply outside the resource model, and `hashicorp/local`'s `local_command` runs a local program with the deploy container's environment [TF5][TF6] |
| `provisioner` | a configuration resource, in any module, has a provisioner. `local-exec` would run a command in the deploy container with the run's sign-ins; `remote-exec` and `file` need a connection the lab never uses. None is needed. A `removed` block's destroy-time provisioner isn't in the configuration JSON [TF8], so 3.16's `provisioner-block` refuses it before `init` |
| `external-data` | a configuration data resource has type `external`. Detection only: Terraform reads data sources during the plan, so the program has already run with the run's sign-ins when plan-check starts. Prevention is 3.16: `hashicorp/external` is off the provider list, so no lock file may hold it, and `init -lockfile=readonly` can't install it |
| `remote-state` | a configuration data resource has type `terraform_remote_state`: design 3.6 has stacks reference each other through provider data sources, "never `terraform_remote_state`", which would read another instance's state, secrets in plain text included. Detection only, like `external-data` |
| `module-source` | a module call's `source` doesn't start with `./` or `../`, or resolves, from its caller's directory, outside `infra/`. A registry, Git or URL source, or a local one elsewhere in the repository, would load code outside `infra/`, and design 5 and 0010 allow no third-party modules. 3.16 refuses such a source in the files before `init`; this rule is the second net, on what Terraform actually loaded. One finding per call, by its address (`module.<name>`, nested calls joined by `.`) |

A data source inside a `check` block is in the configuration JSON (measured at V0 with Terraform 1.17.3, owner
decision 4), so `external-data`, `remote-state` and `provider-key` see it like any other configuration resource, and
3.8.3 and 3.16 cover its provider as well.

#### 3.8.2 Instance rules (stage 2)

In this order; the first two stop the rest:

1. The run's `kind` isn't `session` or `create` (`destroy` and `close` runs apply nothing, design 3.7), or a `session`
   run with a class other than `session`, or a `create` run with class `session` (the class is `stack.yaml`'s).
2. The instance isn't a key of the record's `instances`, or `instances` is absent.
3. The record's class or package is missing, not a string or different from `stack.yaml`'s; `stack.yaml`'s
   `provider` isn't `-stack`'s provider; `-site` isn't one of `stack.yaml`'s `sites`; for a session class, any of
   `id` (`patterns.session_id`), `started_at`, `planned_end`, `expires_at` is missing, not a string or malformed,
   with `<field>` that field's name. Each is its own finding.

All of these are `instance` findings. A `kind` outside the four run kinds never gets here: the reader stops with exit
2 (3.5).

#### 3.8.3 Providers and pins (stage 2)

**Deny by default:** a plan may use only the providers on the registry's list (3.9): the four families below and
three named utilities that reach no cloud. Anything else is refused, so a provider the pins don't cover, such as
`hashicorp/awscc`, `azure/azapi`, a fork serving `aws_` types under another namespace, or `hashicorp/local`, can't
pass by being unknown; this is also 0010's "official providers only".

**Families** by `full_name`: `registry.terraform.io/hashicorp/aws` is AWS; `…/hashicorp/azurerm` is Azure;
`…/hashicorp/google` and `…/hashicorp/google-beta` are Google Cloud; `registry.terraform.io/integrations/github` is
GitHub. Resource types starting `aws_`, `azurerm_`, `google_` and `github_` belong to those families. Every
`provider_config` entry is checked, in the root module or any other. Terraform lists an entry for every provider a
module requires or implies, with no `expressions` when it has no `provider` block, and points module resources at the
configuration they really use [TF3]; so an implicit configuration shows as an entry without its pin. An argument is
*configured* when it is a key of the entry's `expressions`, and a *literal* when its expression has a
`constant_value`.

| ID | Fails when |
|---|---|
| `provider-denied` | a `provider_config` entry's `full_name`, a resource change's `provider_name`, or an action invocation's `provider_name` isn't on the list |
| `provider-family` | a resource change of a family's type, or a configuration resource of one through its `provider_config_key`, uses a provider that isn't its family's |
| `provider-key` | a configuration resource, of any type, has a `provider_config_key` that isn't a key of `provider_config`; so the list and the pins also reach data sources read during the plan, which have no resource change |
| `provider-pin` | AWS: `allowed_account_ids` isn't configured, or is a literal other than a one-element list of the pinned `account_id`; or `insecure` (which turns off TLS verification) is configured. Azure: `tenant_id` or `subscription_id` isn't configured, isn't a literal, or isn't the pinned value; or `auxiliary_tenant_ids` (which reaches other tenants), `metadata_host` or `environment` (which load the API endpoints from elsewhere [AZ2]), or `oidc_request_url` or `msi_endpoint` (which fetch tokens from the host they name) is configured. Google Cloud: `add_terraform_attribution_label` isn't configured with `constant_value` `false` (naming-tags 3.11); or `universe_domain` or any argument whose name ends `_custom_endpoint` is configured (they send the OAuth token to the host they name [G3]). GitHub: `owner` isn't configured, isn't a literal, or isn't the repository's owner; or `organization` (which overrides `owner`), `base_url` (which sends the sign-in to another host) [GH1], `insecure` (which turns off TLS verification) or `cache_path` (which writes API responses to disk, where a writable mount could keep them) is configured. Each refused argument gives `<arg> is set`; the lab signs in through the CLIs, so none is needed (owner decision 4). AWS's `endpoints` stay allowed: the lab's AWS sign-ins are `aws login` and STS role assumption (design 2.8, 0010), whose requests SigV4 signs with no reusable secret. Only `endpoints.sso` would carry a bearer token, in IAM Identity Center's `GetRoleCredentials`, which the lab never uses; a package that adds Identity Center sign-in adds `endpoints.sso` to this row |
| `provider-pin` | for a family with a contract (AWS, Azure, Google Cloud) that the plan uses (a `provider_config` entry or a resource change of its types), its `contracts/accounts/<p>.yaml` is missing or a needed value is missing, empty or malformed |
| `billing-account` | a checked change of a `google_` type has a top-level `billing_account` or `billing_account_id` that is unknown, or not the pinned `billing_account_id` (or `billingAccounts/<id>`); or a `google_project` has none (design 3.6, naming-tags 3.11: projects are the lab's only when linked to the pinned billing account) |
| `gcp-project` | a checked change of a `google_` type other than `google_project` has a top-level `project` (a key of `after` or `after_unknown`) that is unknown, null, or not the ID, alone or as `projects/<id>`, of a project linked to the pinned billing account. A project is linked when this plan shows it so: a checked `google_project` change, whose `billing_account` the `billing-account` rule holds to the pin (so a wrong one is reported once, there), or a `google_project` data source in `prior_state` whose `billing_account` is the pinned one, alone or as `billingAccounts/<id>` (3.7) |
| `github-repository` | a checked change of a `github_` type isn't scoped to the repository by name: a `github_repository` whose `name` is unknown or isn't `polycloud`; another type whose top-level `repository` is unknown or isn't `polycloud`; or a type with no top-level `repository` at all (neither a key of `after` nor of `after_unknown`) |

**Google Cloud projects are pinned through the billing account (decision 0011):** stacks find the active `persist`
and `lab` projects by label, and "the check confirms they belong to the pinned billing account". With no
organization, anyone can grant the owner's account a role on their own project and label it `project=polycloud`
(naming-tags 3.11), and bootstrap and baseline stacks run as that account (design 2.8). So `gcp-project` holds every
resource with a `project` to one that the plan itself shows linked to the pin: a project the stack creates, or one it
resolves through a `google_project` data source (3.15). A project that only a label lookup names fails. Types with no
`project`, such as billing budgets, are held by `billing-account` instead. In google 8.12.0 an unset
`google_storage_bucket.project` is unknown at plan time, not filled in from the provider's default (measured at V0,
owner decision 4), so it fails `gcp-project`; 3.15 has stacks set `project` on every resource that takes it.

**GitHub is pinned like the clouds (decision 0011):** the provider to the account that owns the repository, the user
account `andreibadescu`, and every change to the repository `polycloud` (owner decision 2.2; round-1 fix brief). The
owner's `gh` sign-in reaches every repository and organization that account can, the personal homelab's included
(SEC-9), so neither may come from the environment or a reference. Both are registry constants (3.9), like
`POLYCLOUD_REPOSITORY` in `make/containers.mk` and the module path in `go.mod`; a transfer or rename changes all
three. `github_` types are deny by default: only those that name the repository are allowed. So types scoped to the
signed-in user, such as `github_user_ssh_key`, which would give a key access to every repository the account reaches,
are refused, and so are types that name the repository only by `repository_id`, such as `github_branch_protection`:
the field takes a name or a GraphQL node ID, and a node ID reaches a repository whatever `owner` says [GH2].
`github_branch_protection_v3` and `github_repository_ruleset` take `repository` instead.

**What the pin check can and can't see:** plan JSON shows an argument's value only when the expression is a literal
[TF1][TF4]; one that reads a local, a variable or a function shows references or nothing. So:

- **Azure and GitHub pins must be literals,** compared with `contracts/accounts/azure.yaml` and the registry
  constant. azurerm asks the Azure CLI for a token in whatever tenant and subscription its configuration names [AZ1],
  so a user who is also a guest in another tenant can reach it, and the deploy container's identity check of the CLI
  sign-in doesn't stop that. The GitHub provider checks no account at all. The identifiers aren't secret (0011), so
  the cost is two GUIDs per Azure stack and the owner's name per GitHub stack.
- **AWS `allowed_account_ids` may be a reference:** its presence is checked always and its value when literal. The
  AWS provider itself refuses credentials of any account outside it [P1], and the deploy container checks the
  signed-in identity before every plan (0011).
- **No value is compared with an unfilled contract;** that is its own finding.
- **The environment isn't in the plan JSON,** and some variables override or widen the configuration: `GITHUB_OWNER`
  and `GITHUB_ORGANIZATION` take precedence over `owner`, `GITHUB_BASE_URL` sets the host [GH1],
  `ARM_AUXILIARY_TENANT_IDS` adds tenants, `ARM_METADATA_HOSTNAME` and `ARM_ENVIRONMENT` set Azure's endpoints [AZ2],
  `ARM_OIDC_REQUEST_URL`, `ACTIONS_ID_TOKEN_REQUEST_URL` and `SYSTEM_OIDCREQUESTURI` (all three read for
  `oidc_request_url`) and `ARM_MSI_ENDPOINT` set Azure's token hosts [AZ2], each `GOOGLE_<SERVICE>_CUSTOM_ENDPOINT`
  sets a Google endpoint [G3], and `GITHUB_CACHE_PATH` sets GitHub's `cache_path` [GH1]. AWS and GitHub `insecure`
  have no environment variable, so the configuration check covers them fully. The apply path sets none of the
  variables named here (3.15). The Azure provider needs the subscription explicitly, so an Azure configuration that
  left it to `ARM_SUBSCRIPTION_ID` fails here.

#### 3.8.4 Markings (stage 3)

**Which attributes:**

- **Tag maps** of cloud types. The *effective* map is checked: AWS `tags_all` when the type has it, else `tags`; Azure
  `tags`; Google Cloud `terraform_labels` when the type has it, else `labels`, else `resource_labels` (GKE clusters
  [G2]). A type has an attribute when it is a key of `after` or `after_unknown`. The effective map holds the configured
  one (`tags_all` merges provider default tags, `terraform_labels` provider default labels [G1]), so checking it covers
  naming-tags 3.11's key-set rule on `tags`, `tags_all`, `labels` and `terraform_labels`.
- **Descriptions** of the registry's description types (3.9), decoded by 3.6's description pattern alone. 3.6's
  tag-set check isn't applied here: `tag-value` checks each pair, and 3.8.5 compares them with the instance, which
  covers `session` and `expires` agreeing.
- **Metadata** of the registry's metadata types: the attribute is a JSON string; it must decode to an object holding
  the seven keys, checked like a tag map; other keys, `null` values included, are ignored.
- **Fallback names** of `fallback` types in `rules.yaml`, through their registry attribute (class rule only, and only
  when the name passes the name probe of 3.6).

| ID | Fails when |
|---|---|
| `tags-missing` | an effective map is null or lacks a `tag_keys` key, or `scope` on a `google_project`; metadata lacks one of the seven |
| `tags-unknown` | an effective tag map, a description or metadata is unknown at plan time |
| `tag-key` | an effective map holds a key outside `tag_keys` and `extra_keys`, `Name` on a type outside its `extra_keys` scope, or `scope` on a type other than `google_project`; one finding per attribute and kind |
| `label-external` | a known `effective_labels` holds a key that is neither in `terraform_labels` nor starts with `goog-` (Google adds its own `goog-` labels, naming-tags 3.11) |
| `tag-value` | the value of a key allowed on that type fails the tag-value probe (3.6), in a tag map, a decoded description or metadata; a key `tag-key` refuses isn't checked further. `Name` is checked by 3.8.6 instead |
| `marking-missing` | a description is null, absent or empty (`is not set`) or doesn't decode; metadata is null, absent or empty (`is not set`) or not a JSON object |

#### 3.8.5 Classes and expiry (stage 3, class rules)

For every marking of a checked change (an effective tag map, a decoded description, metadata, and for `stack` the
fallback name), comparing only values that passed `tag-value`:

| ID | Fails when |
|---|---|
| `stack-mismatch` | `stack` isn't the instance, or a fallback name doesn't decode to the instance. One stack instance's state tracks the resource, so the tag must name it (CON-5); a resource of another instance or class in this plan is "mixed classes" (design 2.7) |
| `site-mismatch` | `site` isn't `-site` |
| `package-mismatch` | `package` isn't the record's package for the instance |
| `session-mismatch` | session class: `session` isn't the record's `id`. Bootstrap or baseline: `session` isn't `persistent` |
| `idle-in-session` | session class: `expires` is `idle` (design 3.4, decision 0003) |
| `expiry-in-persistent` | bootstrap or baseline: `expires` isn't `idle` |
| `expiry-record` | session class, `expires` a `utc-` value: it isn't the record's `expires_at` formatted as `utc-YYYYMMDD-HHMM` in UTC (design 3.4: taken from the run record; design 5: fixed per session) |
| `expiry-cap` | session class, `expires` a `utc-` value: read as a UTC time, it is later than `min(planned_end + expiry_margin_hours, started_at + expiry_cap_hours)` from the record and the cost policy (design 2.7, naming-tags 3.9) |

The rules never read the clock, so the tests don't age, and a destroy plan at session end passes (deletes are
skipped). `tenant` may be any code; `project` is checked by `tag-value`.

#### 3.8.6 Names (stage 4)

| ID | Fails when |
|---|---|
| `name` | a name fails the name probe (3.6), with the first failing check as the reason; or, once the probe passes, an `azurerm_resource_group` isn't exactly `pc-<instance>` (design 3.3: one per instance), or an `azurerm_kubernetes_cluster`'s node resource group, `node_resource_group` when known and set, else `MC_<resource_group_name>_<name>_<location>`, is longer than its `node_resource_group_max`. One finding per name at most |
| `name-unknown` | a name to check is null, absent or unknown |

**Which names:**

- A type in `rules.yaml` (except `generic`): its registry name attribute (3.9), configured or not, so a type whose
  name the provider would generate fails.
- Any other cloud type whose configuration sets `name` (the key is in the configuration resource's `expressions`),
  unless the registry lists it as unnamed: that planned value, under `defaults`. Configured, because some Google types
  compute `name` as a full resource name (`google_service_account`'s is `projects/…/serviceAccounts/…`, V0), which
  isn't a lab name.
- On `aws_` types, the effective map's `Name`, when the map is known and holds it, under the type's rule or
  `defaults`: the naming module sets it to the entry's name (naming-tags 3.11).
- An `azurerm_kubernetes_cluster` needs `resource_group_name`, `name` and `location` known for the node resource group
  check, else `name-unknown`.

#### 3.8.7 Google Cloud network mode (stage 4)

| ID | Fails when |
|---|---|
| `gcp-network-mode` | a checked `google_compute_network` has `auto_create_subnetworks` anything but the JSON value `false`: `true`, null, absent (unset, which the provider plans as its default `true` [S52]) or unknown |

#### 3.8.8 Replacement caused only by a tag change (stage 4)

| ID | Fails when |
|---|---|
| `tag-replace` | the action list holds `create` and `delete` or `forget`, `replace_paths` is a non-empty array, and the first step of every path is a tag attribute of that type: `tags`, `tags_all`, `labels`, `resource_labels`, `terraform_labels`, `effective_labels`, plus `description` on description types and `metadata` on metadata types |

`replace_paths` lists the attribute paths that forced the replacement, and is omitted when nothing in the
configuration did, for example a tainted resource [TF2]; those aren't flagged. A replacement that a tag and another
attribute both force isn't "caused only by a tag change" and passes. Google Cloud's networking types keep their marking
in a `description` that can't change in place, so a changed marking there replaces the network; within a session the
expiry is fixed, so this catches a changed `package`, `stack` or a hand-written expiry.

#### 3.8.9 Google Cloud regions (stage 4, class rule)

Design 2.8 gives Google Cloud session stacks no region policy, since there is no organization, and says "the plan
check and the all-region scan cover it". AWS's deploy role and Azure Policy allow, per account, the regions of slots 1
and 2 (design 2.7, 2.8); plan-check does the same for Google Cloud, so a resource elsewhere is refused before it
exists instead of found by the cleanup scan afterwards. The allowed set is per provider, not per site, because the
`gcp0` session stack holds the global network, whose subnets sit in both slots' regions (design 3.5).

| ID | Fails when |
|---|---|
| `gcp-region` | session class: a checked change of a `google_` type has a top-level `region`, `zone` or `location` (a key of `after` or `after_unknown`) that is unknown, or a string outside the allowed set: for `region`, the `region` of a `gcp` site in `sites.yaml` (`us-east4` and `us-central1` today); for `zone`, one of those sites' `zones` values; for `location`, either of those or `global`. Strings are compared without regard to case: the provider stores a bucket's `location` in upper case (V0). A non-string is an input error (3.7) |

A null value passes: the attribute isn't set and the type doesn't place the resource by it. Types with none of the
three attributes are global (networks, firewalls, routes, service accounts) and pass. A multi-region or dual-region
`location` such as `US` fails: it isn't one of the lab's regions.

### 3.9 The registry (`registry.go`)

plan-check's own fixed tables, each with its source:

- **Name attributes** of every `rules.yaml` type: `name` for `aws_lb`, `aws_lb_target_group`, `aws_iam_role`,
  `aws_iam_user`, every `azurerm_` type listed and `google_container_cluster`, `google_storage_bucket`; `bucket` for
  `aws_s3_bucket`; `project_id` for `google_project`; `account_id` for `google_service_account`; `role_id` for
  `google_project_iam_custom_role`; `dataset_id` for `google_bigquery_dataset`; `display_name` for
  `google_billing_budget` (naming-tags 3.15's harness arguments). A `rules.yaml` type without an entry is an input
  error, so a fast-path addition to `rules.yaml` also adds its attribute here.
- **Unnamed types**, whose configured `name` isn't a lab name: `azurerm_role_assignment` (a GUID) and
  `azurerm_resource_provider_registration` (a provider namespace).
- **Description types:** `google_compute_network`, `google_compute_subnetwork`, `google_compute_firewall`,
  `google_compute_route`, `google_compute_router` (design 3.4; Cloud NAT has no description and its router covers it,
  naming-tags section 9 item 12); `azurerm_role_assignment`, `azurerm_role_definition`.
- **Metadata types:** `azurerm_subscription_policy_assignment`, `azurerm_resource_group_policy_assignment`,
  `azurerm_management_group_policy_assignment`, `azurerm_resource_policy_assignment`.
- **Attributes:** the tag attributes of 3.8.4 and 3.8.8; `billing_account` and `billing_account_id`; `project` on
  `google_` types; `repository` on `github_` types and `name` on `github_repository`; `region`, `zone` and `location`
  (3.8.9).
- **Pin arguments** per family (3.8.3): AWS `allowed_account_ids`, `insecure`; Azure `tenant_id`, `subscription_id`,
  `auxiliary_tenant_ids`, `metadata_host`, `environment`, `oidc_request_url`, `msi_endpoint`; Google Cloud
  `add_terraform_attribution_label`, `universe_domain`, and the suffix `_custom_endpoint`; GitHub `owner`,
  `organization`, `base_url`, `insecure`, `cache_path`.
- **GitHub constants:** owner `andreibadescu` and repository `polycloud` (owner decision 2.2, 3.8.3).
- **Providers**, the list of 3.8.3 and 3.16, each with why it is on it:

  | Full name | Family | Why it is allowed |
  |---|---|---|
  | `registry.terraform.io/hashicorp/aws` | AWS | Pinned to the account (3.8.3) |
  | `registry.terraform.io/hashicorp/azurerm` | Azure | Pinned to the tenant and subscription |
  | `registry.terraform.io/hashicorp/google`, `registry.terraform.io/hashicorp/google-beta` | Google Cloud | Attribution label off; projects linked to the pinned billing account; regions (3.8.9) |
  | `registry.terraform.io/integrations/github` | GitHub | Pinned to the owner and repository |
  | `registry.terraform.io/hashicorp/random` | – | Makes values inside Terraform; no network, files or programs |
  | `registry.terraform.io/hashicorp/time` | – | Timestamps and waits inside Terraform; no network, files or programs |
  | `terraform.io/builtin/terraform` | – | Built into Terraform, so never in a lock file: `terraform_data`; its `terraform_remote_state` is refused by `remote-state` |

  Off the list on purpose: `hashicorp/external` (runs a program during the plan), `hashicorp/local` (reads and writes
  files, and runs programs through its action), `hashicorp/http` (requests during the plan), `hashicorp/null` (exists
  for provisioners), and `hashicorp/awscc` and `azure/azapi` (reach a cloud past the families' pins). An entry is
  added by a fast-path change to `registry.go`, with security-engineer consulted (3.15). The pre-init check (3.16)
  uses every entry whose address starts `registry.terraform.io/`.

### 3.10 Output

- **Findings**, on stdout, one per line, de-duplicated and sorted in byte order, then a summary:

  ```text
  plan-check: <instance>: <subject>: <rule>: <reason>
  plan-check: <instance>: failed, findings: <n>
  ```

  On success, one line: `plan-check: <instance>: ok, <r> resource changes and <p> provider configurations checked`,
  where `<r>` counts the checked changes and `<p>` the entries of `provider_config`.
- **Subjects:** a resource change's `address`; a configuration resource's address; an action invocation's address; a
  module call's address (`module.<name>`); `provider_config <key>`; `plan`; `run record`; `stack.yaml`;
  `contracts/accounts/<p>.yaml`.
- **Reasons** come only from this table. A placeholder is filled only from closed lists or values that aren't
  attribute values: `<attr>` a registry attribute name, `resource_group_name` (for `name-unknown`'s AKS node resource
  group check, 3.8.6), or `<map> Name` for the tag; `<key>` and `<keys>` (comma and
  space separated, in `tag_keys` order then `scope`) from `tag_keys` and `extra_keys`; `<arg>` a pin argument; `<field>`
  a record or contract field name; `<type>`, `<form>`, numbers; `<instance>`, `<site>`, `<provider>` from the command
  line; `<kind>` one of the four run kinds and `<class>` one of the three classes, both checked by their readers
  (3.5); `<id>` and `<package>` from the run record, printed only by class rules after 3.8.2 has checked them.

| Rule | Reasons |
|---|---|
| `plan-errored` | `the plan reports an error` |
| `plan-incomplete` | `the plan is incomplete or defers changes` |
| `action` | `unknown planned action` |
| `action-invocation` | `the plan invokes an action` |
| `provisioner` | `has a <local-exec\|remote-exec\|file> provisioner`; `has a provisioner of another type` |
| `external-data` | `the external data source runs a local program` |
| `remote-state` | `terraform_remote_state reads another instance's state` |
| `module-source` | `the module source is not a local path under infra/` |
| `instance` | `a <kind> run can't apply a <class> stack`; `<instance> is missing from its instances`; `class is not the run record's`; `package is not the run record's`; `provider is not <provider>`; `sites don't include <site>`; `<field> is missing or malformed` |
| `provider-denied` | `uses a provider outside plan-check's list` |
| `provider-family` | `uses a provider outside its type's family` |
| `provider-key` | `uses a provider configuration missing from provider_config` |
| `provider-pin` | `<arg> is not set`; `<arg> is not a literal`; `<arg> is not the value in contracts/accounts/<p>.yaml`; `owner is not the repository's owner`; `<arg> is set`; `a custom endpoint argument is set`; `add_terraform_attribution_label is not the constant false`; `<field> is not filled in` |
| `billing-account` | `<attr> is not set`; `<attr> is unknown at plan time`; `<attr> is not the value in contracts/accounts/gcp.yaml` |
| `gcp-project` | `<attr> is unknown at plan time`; `<attr> is not a project linked to the pinned billing account` |
| `github-repository` | `<attr> is not polycloud`; `<attr> is unknown at plan time`; `is not scoped to a repository by name` |
| `tags-missing` | `<attr> lacks <keys>` |
| `tags-unknown` | `<attr> is unknown at plan time` |
| `tag-key` | `<attr> holds a key outside the lab's keys`; `<attr> holds Name, allowed on AWS types only`; `<attr> holds scope, allowed on google_project only` |
| `label-external` | `effective_labels holds a label outside terraform_labels` |
| `tag-value` | `<attr> <key> is not valid` |
| `marking-missing` | `<attr> is not set`; `<attr> is not the lab's description encoding`; `metadata is not a JSON object` |
| `stack-mismatch` | `<attr> stack is not <instance>`; `<attr> doesn't carry <instance>` (a fallback name) |
| `site-mismatch` | `<attr> site is not <site>` |
| `package-mismatch` | `<attr> package is not <package>` |
| `session-mismatch` | `<attr> session is not <id>`; `<attr> session is not persistent` |
| `idle-in-session` | `<attr> expires is idle in a session stack` |
| `expiry-in-persistent` | `<attr> expires is not idle in a <class> stack` |
| `expiry-record` | `<attr> expires is not the run record's expires_at` |
| `expiry-cap` | `<attr> expires is past the cost policy's cap` |
| `name` | `<attr> is not in the <form> form for <type>`; `<attr> doesn't start with pc and a site`; `<attr> names a site of another provider`; `<attr> is longer than <n> for <type>`; `<attr> is shorter than <n> for <type>`; `<attr> holds a substring <type> forbids`; `<attr> is not in this account's S3 namespace for its site's region`; `<attr> is not pc-<instance>`; `the AKS node resource group is longer than <n>` |
| `name-unknown` | `<attr> is not set`; `<attr> is unknown at plan time` |
| `gcp-network-mode` | `auto_create_subnetworks is not false` |
| `tag-replace` | `replaced only because of a tag change` |
| `gcp-region` | `<attr> is outside the lab's Google Cloud regions`; `<attr> is unknown at plan time` |

The fallback form's structural failure (check 7 of 3.6) uses `is not in the fallback form for <type>`, like check 1.

- **`-examples`:** `plan-check: contracts/tag-examples.yaml: ok, tags <v> valid and <i> invalid, names …, descriptions
  …, metadata …, fallback_names …` in that order; or one line per disagreeing entry,
  `plan-check: contracts/tag-examples.yaml: <section> <valid|invalid> entry <index> disagrees` (index from 0), then
  `plan-check: contracts/tag-examples.yaml: failed, findings: <n>`, exit 1.
- **`-preinit`:** the lines of 3.16.
- **Errors and usage**, on stderr, exit 2, with nothing on stdout: exactly one line, in one of these forms only, the
  closed error grammar that `cli_test.go` checks (3.13). A JSON syntax error gives only its byte offset, never Go's
  message, which quotes input characters; `strconv`, `time.Parse` and `fmt` errors are never printed either, since
  they quote their input.

  | Form | Placeholders |
  |---|---|
  | `plan-check: <file>: <file reason>` | `<file>` a fixed relative path of 3.3, a path under `infra/` (3.16) or a command-line path; `<file reason>` one of `cannot be read`, `is not a regular file`, `is larger than <n> bytes`, `not valid JSON at byte <n>`, `holds data after the JSON value`, `is not a JSON object` |
  | `plan-check: <file>: line <l>, column <c>: <kind>` | YAML (3.4), `<kind>` from its fixed list |
  | `plan-check: <file>: line <l>: not in the lock file form` | Lock files (3.16) |
  | `plan-check: <file>: <key path> <contract reason>` | Contract readers (3.5): `<key path>` as 3.5 builds it; `<contract reason>` a fixed phrase of the reader, such as `is missing or not a positive integer` or `holds an unknown key at line <l>` |
  | `plan-check: plan: <field path>: <plan reason>` | 3.7: `<field path>` as 3.7 builds it; `<plan reason>` one of `unexpected type`, `is missing`, `unsupported version`, `not a module address`, `has no configuration resource`, `modules nested deeper than 32` |
  | `plan-check: infra: a path holds a character outside A-Z, a-z, 0-9, '.', '_' and '-'` | 3.16 |
  | `plan-check: internal error` | A recovered panic |
  | `usage: plan-check -repo <dir> -examples \| plan-check -repo <dir> -preinit \| plan-check -repo <dir> -stack <provider>/<stack> -site <site> -run <run.yaml> <plan.json>` | – |

- **Never printed:** any attribute value, any provider expression, any part of the plan JSON or the run record beyond
  the placeholders above. Resource addresses carry instance keys, which can't hold sensitive values: Terraform refuses
  them as `for_each` keys [TF7].

### 3.11 Fixtures

The tests build a temporary repository in `t.TempDir()`: the real `contracts/sites.yaml`, `tenants.yaml`,
`cost-policy.yaml`, `tag-examples.yaml` and `infra/modules/naming/rules.yaml`, read from `../../`, plus the tree under
`testdata/repo/`, then a case's `files` overrides. So a contract change re-runs every case against the new contract.
Every cloud identifier is a documentation form (naming-tags 3.3): no secret, no real account. The GitHub owner and
repository are the public repository's own (3.9).

**`testdata/repo/`:**

- `contracts/accounts/aws.yaml` (`account_id: "123456789012"`), `azure.yaml` (`tenant_id:
  "11111111-1111-1111-1111-111111111111"`, `subscription_id: "22222222-2222-2222-2222-222222222222"`,
  `owner_object_id: "33333333-3333-3333-3333-333333333333"`), `gcp.yaml` (`billing_account_id: "012345-567890-ABCDEF"`),
  each with `version: 1` and `provider`.
- `infra/<provider>/<stack>/stack.yaml`, each `version: 1`, per stack.schema.json: `aws/bootstrap` (bootstrap,
  `aws-identity`, `[aws0]`, `aws-root`); `aws/account` (baseline, `aws-account`, `[aws0]`, `aws-baseline`,
  `depends_on: [aws/bootstrap]`); `aws/network` (session, `aws-network`, `[aws1, aws2]`, `aws-deploy`); `azure/account`
  (baseline, `azure-account`, `[az0]`, `azure-owner`); `gcp/bootstrap` (bootstrap, `gcp-identity`, `[gcp0]`,
  `gcp-owner`); `gcp/network` (session, `gcp-network`, `[gcp0]`, `gcp-deploy`); `github/repository` (bootstrap,
  `github-settings`, `[gh0]`, `github-owner`). (Brackets are shorthand; files use block sequences.)

**`testdata/runs/`:** `create.yaml` (`r-20261212-01`, create, started `2026-12-12T09:00:00Z`, clouds all three,
instances `gh0-repository` bootstrap `github-settings`, `aws0-bootstrap` bootstrap `aws-identity` and
`gcp0-bootstrap` bootstrap `gcp-identity`, all three generation `r-20261210-01`, `aws0-account` baseline
`aws-account` and `az0-account` baseline `azure-account`, both `r-20261212-01`); `session.yaml` (`s-20261215-01`,
session, started `2026-12-15T18:00:00Z`, planned end `2026-12-15T23:00:00Z`, expires `2026-12-16T02:00:00Z`, clouds
`aws`, `gcp`, sites `aws1`, `gcp0`, instances `aws1-network` `aws-network` and `gcp0-network` `gcp-network`, both
session, generation `s-20261215-01`);
`session-early-start.yaml` (`session.yaml` started `2026-12-15T13:00:00Z`, so the cap is 01:00 and the expiry 02:00 is
past it); `session-without-expiry.yaml` (`session.yaml` without `expires_at`); `create-wrong-class.yaml`
(`create.yaml` with `aws0-account` class bootstrap); `create-wrong-package.yaml` (`create.yaml` with `aws0-account`
package `aws-other`); `create-without-instance.yaml` (`create.yaml` without `aws0-bootstrap`); `close.yaml`
(`contracts/examples/runs/close.yaml`'s content).

**`testdata/accounts/aws-empty.yaml`** (`version: 1`, `provider: aws`, `account_id: ""`); **`testdata/stacks/`**:
`aws-bootstrap-azure.yaml` (`aws/bootstrap`'s file with only `provider: azure` changed), `aws-network-aws2.yaml`
(`aws/network`'s file with only `sites: [aws2]` changed).

**The seven compliant plans** (`testdata/plans/<base>.json`). Each holds `format_version` `"1.2"`, `terraform_version`
`"1.17.3"`, `applyable` true, `complete` true, `errored` false, `configuration` (`provider_config` and
`root_module.resources`, one entry per resource below with its `provider_config_key`, managed resources sorted by
address, then data resources sorted by address, as Terraform writes them (`jsonconfig.marshalModule`; owner decision
8), and `expressions` holding the name argument where the table says "configured") and `resource_changes`; `gcp-network` also holds `prior_state` with
its data source (below). Shape of one change:

```json
{"address": "aws_iam_role.deploy", "mode": "managed", "type": "aws_iam_role", "name": "deploy",
 "provider_name": "registry.terraform.io/hashicorp/aws",
 "change": {"actions": ["create"], "before": null,
            "after": {"name": "pc-aws0-deploy", "tags": {"…": "…"}, "tags_all": {"…": "…"}},
            "after_unknown": {"arn": true, "id": true}}}
```

**Markings.** `T(<instance>)` is the seven pairs: `project` `polycloud`; for a persistent instance `session`
`persistent` and `expires` `idle`, for a session instance `session` `s-20261215-01` and `expires`
`utc-20261216-0200`; `site` the instance's site; `tenant` `platform`; `package` the instance's package; `stack` the
instance. `+Name` adds `Name` equal to the resource's name. AWS changes carry the map in both `tags` and `tags_all`;
Google Cloud changes in `labels`, `terraform_labels` and `effective_labels`. `D(<instance>)` is the description
encoding of `T(<instance>)`, for example `polycloud: project=polycloud session=persistent site=az0 tenant=platform
package=azure-account stack=az0-account expires=idle`. `M(<instance>)` is `jsonencode` of `T(<instance>)`.

| Base (instance, run) | `provider_config` | Resource changes (action; attributes; tags) |
|---|---|---|
| `aws-bootstrap` (`aws0-bootstrap`, `create.yaml`) | `aws`: `region` constant `"us-east-1"`, `allowed_account_ids` references `["local.account.account_id", "local.account"]` | `aws_iam_user.owner` create, `name` `pc-aws0-owner` configured, T+Name; `aws_iam_role.deploy` create, `pc-aws0-deploy` configured, T+Name; `aws_iam_role.cleanup` no-op (`before` equal to `after`), `pc-aws0-cleanup` configured, T+Name; `aws_iam_role_policy.deploy` create, `name` `pc-aws0-deploy` configured, `role`, `policy` `"{}"`, no tag attributes; `aws_iam_openid_connect_provider.github` create, `url` `https://token.actions.githubusercontent.com`, T. The configuration also lists `data.aws_iam_policy_document.trust` (data, key `aws`), with no change |
| `aws-account` (`aws0-account`, `create.yaml`) | `aws`: `region` `"us-east-1"`, `allowed_account_ids` constant `["123456789012"]` | `aws_s3_bucket.exports` create, `bucket` `pc-aws0-exports-k3x9-123456789012-us-east-1-an` configured, `bucket_namespace` `account-regional`, T+Name; `aws_budgets_budget.gross` create, `name` `pc-aws0-budget-gross` configured, T+Name; `aws_resourceexplorer2_index.us_east_1` create, `type` `LOCAL`, T; `aws_ce_anomaly_monitor.services` update, `name` `pc-aws0-anomaly` configured, `before` with empty tags, `after` T+Name |
| `aws-network` (`aws1-network`, `session.yaml`) | as `aws-bootstrap` | `aws_vpc.main` create, `cidr_block` `10.32.0.0/16`, no name argument, T+Name `pc-aws1-vpc`; `aws_lb.ingress` `[delete, create]`, `replace_paths` `[["internal"]]`, `name` `pc-aws1-ingress-z1` configured, `internal` false before and true after, T+Name; `aws_lb_target_group.ingress` create, `pc-aws1-ingress-01` configured, T+Name |
| `azure-account` (`az0-account`, `create.yaml`) | `azurerm`: `features` `[{}]`, `tenant_id` constant `"11111111-1111-1111-1111-111111111111"`, `subscription_id` constant `"22222222-2222-2222-2222-222222222222"` | `azurerm_resource_group.account` create, `pc-az0-account` configured, `location` `eastus2`, T; `azurerm_storage_account.exports` create, `pcaz0exportsk3x9` configured, `resource_group_name` `pc-az0-account`, T; `azurerm_role_definition.cleanup` create, `pc-az0-cleanup` configured, `description` D; `azurerm_role_assignment.cleanup` create, `name` not configured and unknown, `principal_id` `33333333-3333-3333-3333-333333333333`, `description` D; `azurerm_subscription_policy_assignment.tags` create, `pc-az0-tags` configured, `metadata` M; `azurerm_consumption_budget_subscription.gross` create, `pc-az0-account-gross` configured; `azurerm_subscription_cost_management_export.focus` create, `pc-az0-account-focus` configured |
| `gcp-bootstrap` (`gcp0-bootstrap`, `create.yaml`) | `google`: `add_terraform_attribution_label` constant `false` | `google_project.persist` create, `project_id` and `name` `pc-gcp0-persist-k3x9` configured, `billing_account` `012345-567890-ABCDEF`, `auto_create_network` false, T plus `scope` `persist`; `google_project.lab` the same with `pc-gcp0-lab-k3x9` and `scope` `lab`; `google_service_account.cleanup` create, `account_id` `pc-gcp0-cleanup` configured, `name` unknown, `project` `pc-gcp0-persist-k3x9`; `google_project_service.asset` create, `service` `cloudasset.googleapis.com`, `project` `pc-gcp0-lab-k3x9`; `google_project_iam_custom_role.cleanup` create, `role_id` `pcgcp0cleanupk3x9` configured, `name` unknown, `project` `pc-gcp0-lab-k3x9` |
| `gcp-network` (`gcp0-network`, `session.yaml`) | as `gcp-bootstrap` | `google_compute_network.vpc` create, `pc-gcp0-vpc` configured, `project` `pc-gcp0-lab-k3x9`, `auto_create_subnetworks` false, `description` D; `google_compute_subnetwork.nodes` create, `pc-gcp0-subnet-01` configured, `project` `pc-gcp0-lab-k3x9`, `region` `us-east4`, `ip_cidr_range` `10.48.0.0/19`, `description` D; `google_compute_firewall.deny` create, `pc-gcp0-firewall` configured, `project` `pc-gcp0-lab-k3x9`, `description` D; `google_storage_bucket.logs` create, `pc-gcp0-logs-k3x9` configured, `project` `pc-gcp0-lab-k3x9` (also configured, as 3.15 requires), `location` `US-EAST4`, T. The configuration also lists `data.google_project.lab` (data, key `google`), with no change; `prior_state.values.root_module.resources` holds it: `{"address": "data.google_project.lab", "mode": "data", "type": "google_project", "name": "lab", "provider_name": "registry.terraform.io/hashicorp/google", "values": {"project_id": "pc-gcp0-lab-k3x9", "billing_account": "012345-567890-ABCDEF"}}` |
| `github-repository` (`gh0-repository`, `create.yaml`) | `github`: `owner` constant `"andreibadescu"` | `github_repository.lab` no-op (`before` equal to `after`), `name` `polycloud` configured, `visibility` `public`; `github_repository_environment.cleanup` create, `repository` `polycloud`, `environment` `cleanup`. No tag attributes: `github_` types aren't cloud types |

Expected success lines: `aws-bootstrap` 5 changes, `aws-account` 4, `aws-network` 3, `azure-account` 7,
`gcp-bootstrap` 5, `gcp-network` 4, `github-repository` 2; one provider configuration each.

### 3.12 Cases

A case is `testdata/cases/<name>.json`:

```json
{"base": "aws-network", "run": "session-early-start.yaml", "stack": "", "site": "", "files": {},
 "set": [{"path": "/resource_changes/2/change/after/tags_all/tenant", "value": "zzcanaryzz"}],
 "delete": ["/resource_changes/2/change/after_unknown/name"],
 "exit": 1, "want": ["<subject>: <rule>: <reason>"], "secrets": ["zzcanaryzz"]}
```

`base` picks the plan, stack, site and run record of 3.11; `run`, `stack`, `site` override them when non-empty; `files`
maps a repository path to a `testdata/` file copied over it. `set` (create or replace; a final `-` appends to an array)
and then `delete` apply RFC 6901 JSON Pointers to the base plan, in order. The runner checks the exit code, that the
finding lines are exactly `want` (each prefixed with `plan-check: <instance>: `) followed by the summary, and that no
output line holds any string in `secrets`. A case changes one thing; where the change sits in both `tags` and
`tags_all`, or in all three Google label attributes, it is applied to each, and a resource or provider a case adds
comes with the configuration entries it needs. Cases with exit 0 prove an exception holds.

**Stage 2:**

| Case | Base | Change | Exit and findings |
|---|---|---|---|
| `pin-aws-missing` | aws-bootstrap | delete `allowed_account_ids` from `aws` | 1: `provider_config aws: provider-pin: allowed_account_ids is not set` |
| `pin-aws-constant` | aws-account | `allowed_account_ids` constant `["999999999999"]`; secrets that ID | 1: `provider_config aws: provider-pin: allowed_account_ids is not the value in contracts/accounts/aws.yaml` |
| `pin-aws-implicit` | aws-bootstrap | add entry `aws.west` (`name` aws, `full_name` the AWS one, `alias` west, no `expressions`) | 1: `provider_config aws.west: provider-pin: allowed_account_ids is not set` |
| `pin-aws-insecure` | aws-account | add `insecure` constant `true` to `aws` | 1: `provider_config aws: provider-pin: insecure is set` |
| `pin-azure-tenant` | azure-account | delete `tenant_id` | 1: `provider_config azurerm: provider-pin: tenant_id is not set` |
| `pin-azure-tenant-reference` | azure-account | `tenant_id` with `references` `["local.account.tenant_id", "local.account"]` and no `constant_value` | 1: `provider_config azurerm: provider-pin: tenant_id is not a literal` |
| `pin-azure-tenant-other` | azure-account | `tenant_id` constant `"66666666-6666-6666-6666-666666666666"`; secrets it | 1: `provider_config azurerm: provider-pin: tenant_id is not the value in contracts/accounts/azure.yaml` |
| `pin-azure-subscription` | azure-account | `subscription_id` constant `"44444444-4444-4444-4444-444444444444"`; secrets it | 1: `provider_config azurerm: provider-pin: subscription_id is not the value in contracts/accounts/azure.yaml` |
| `pin-azure-auxiliary` | azure-account | add `auxiliary_tenant_ids` constant `["55555555-5555-5555-5555-555555555555"]` | 1: `provider_config azurerm: provider-pin: auxiliary_tenant_ids is set` |
| `pin-google-missing` | gcp-bootstrap | delete `add_terraform_attribution_label` | 1: `provider_config google: provider-pin: add_terraform_attribution_label is not the constant false` |
| `pin-google-true` | gcp-bootstrap | that constant `true` | 1: the same line |
| `pin-google-endpoint` | gcp-bootstrap | add `compute_custom_endpoint` constant `"https://zzcanaryzz.example/compute/v1/"`; secrets `zzcanaryzz` | 1: `provider_config google: provider-pin: a custom endpoint argument is set` |
| `pin-google-universe` | gcp-bootstrap | add `universe_domain` constant `"zzcanaryzz.example"`; secrets `zzcanaryzz` | 1: `provider_config google: provider-pin: universe_domain is set` |
| `pin-azure-metadata-host` | azure-account | add `metadata_host` constant `"zzcanaryzz.example"`; secrets `zzcanaryzz` | 1: `provider_config azurerm: provider-pin: metadata_host is set` |
| `pin-azure-environment` | azure-account | add `environment` constant `"usgovernment"` | 1: `provider_config azurerm: provider-pin: environment is set` |
| `pin-azure-oidc-url` | azure-account | add `oidc_request_url` constant `"https://zzcanaryzz.example/token"`; secrets `zzcanaryzz` | 1: `provider_config azurerm: provider-pin: oidc_request_url is set` |
| `pin-azure-msi-endpoint` | azure-account | add `msi_endpoint` constant `"http://zzcanaryzz.example/msi"`; secrets `zzcanaryzz` | 1: `provider_config azurerm: provider-pin: msi_endpoint is set` |
| `pin-github-missing` | github-repository | delete `owner` | 1: `provider_config github: provider-pin: owner is not set` |
| `pin-github-reference` | github-repository | `owner` with `references` `["local.owner"]` and no `constant_value` | 1: `provider_config github: provider-pin: owner is not a literal` |
| `pin-github-other` | github-repository | `owner` constant `"zzcanaryzz"`; secrets it | 1: `provider_config github: provider-pin: owner is not the repository's owner` |
| `pin-github-organization` | github-repository | add `organization` constant `"andreibadescu"` | 1: `provider_config github: provider-pin: organization is set` |
| `pin-github-base-url` | github-repository | add `base_url` constant `"https://zzcanaryzz.example/"`; secrets `zzcanaryzz` | 1: `provider_config github: provider-pin: base_url is set` |
| `pin-github-insecure` | github-repository | add `insecure` constant `true` | 1: `provider_config github: provider-pin: insecure is set` |
| `pin-github-cache-path` | github-repository | add `cache_path` constant `"/tmp/zzcanaryzz"`; secrets `zzcanaryzz` | 1: `provider_config github: provider-pin: cache_path is set` |
| `pin-contract-empty` | aws-bootstrap | `files` `contracts/accounts/aws.yaml` from `accounts/aws-empty.yaml` | 1: `contracts/accounts/aws.yaml: provider-pin: account_id is not filled in` |
| `provider-key` | aws-bootstrap | configuration `aws_iam_role.deploy` key `aws.east` | 1: `aws_iam_role.deploy: provider-key: uses a provider configuration missing from provider_config` |
| `provider-denied-config` | aws-bootstrap | add entry `awscc` (`name` awscc, `full_name` `registry.terraform.io/hashicorp/awscc`, no `expressions`) | 1: `provider_config awscc: provider-denied: uses a provider outside plan-check's list` |
| `provider-denied-change` | aws-bootstrap | append a change `local_file.out` (managed, create, `provider_name` `registry.terraform.io/hashicorp/local`, `after` `{"filename": "zzcanaryzz"}`), its configuration resource (key `local`) and entry `local` (`full_name` that provider); secrets `zzcanaryzz` | 1: `local_file.out: provider-denied: uses a provider outside plan-check's list`; `provider_config local: provider-denied: uses a provider outside plan-check's list` |
| `provider-denied-fork` | aws-bootstrap | `aws_iam_role.deploy`'s `provider_name` `registry.terraform.io/zzcanaryzz/aws`; secrets `zzcanaryzz` | 1: `aws_iam_role.deploy: provider-denied: uses a provider outside plan-check's list`; `aws_iam_role.deploy: provider-family: uses a provider outside its type's family` |
| `provider-family` | aws-bootstrap | `aws_iam_role.deploy`'s `provider_name` `registry.terraform.io/hashicorp/google` | 1: `aws_iam_role.deploy: provider-family: uses a provider outside its type's family` |
| `provider-random` | aws-bootstrap | add entry `random` (`name` random, `full_name` `registry.terraform.io/hashicorp/random`, no `expressions`) | 0 |
| `github-repository-other` | github-repository | `github_repository_environment.cleanup` `repository` `zzcanaryzz`; secrets it | 1: `github_repository_environment.cleanup: github-repository: repository is not polycloud` |
| `github-repository-unknown` | github-repository | delete the environment's `after.repository`; `after_unknown.repository` true | 1: `github_repository_environment.cleanup: github-repository: repository is unknown at plan time` |
| `github-user-key` | github-repository | append a `github_user_ssh_key.owner` create (`title` `owner`, `key` `"ssh-ed25519 zzcanaryzz"`) and its configuration resource (key `github`); secrets `zzcanaryzz` | 1: `github_user_ssh_key.owner: github-repository: is not scoped to a repository by name` |
| `github-repository-id` | github-repository | append a `github_branch_protection.main` create (`repository_id` `"zzcanaryzz"`, `pattern` `main`) and its configuration resource (key `github`); secrets `zzcanaryzz` | 1: `github_branch_protection.main: github-repository: is not scoped to a repository by name` |
| `gcp-project-other` | gcp-network | `google_storage_bucket.logs` `project` `zzcanaryzz-other`; secrets `zzcanaryzz` | 1: `google_storage_bucket.logs: gcp-project: project is not a project linked to the pinned billing account` |
| `gcp-project-unknown` | gcp-network | delete the bucket's `after.project`; `after_unknown.project` true | 1: `google_storage_bucket.logs: gcp-project: project is unknown at plan time` |
| `gcp-project-unlinked` | gcp-network | the `prior_state` data source's `billing_account` `000000-000000-000000`; secrets it | 1: the line `<address>: gcp-project: project is not a project linked to the pinned billing account` for `google_compute_firewall.deny`, `google_compute_network.vpc`, `google_compute_subnetwork.nodes` and `google_storage_bucket.logs`, in that order |
| `gcp-project-prefixed` | gcp-network | the bucket's `project` `projects/pc-gcp0-lab-k3x9` | 0 |
| `gcp-project-bootstrap` | gcp-bootstrap | `google_project_service.asset` `project` `pc-gcp0-other-k3x9` | 1: `google_project_service.asset: gcp-project: project is not a project linked to the pinned billing account` |
| `billing-other` | gcp-bootstrap | `google_project.persist` `billing_account` `000000-000000-000000`; secrets it | 1: `google_project.persist: billing-account: billing_account is not the value in contracts/accounts/gcp.yaml` |
| `billing-unset` | gcp-bootstrap | delete `google_project.lab`'s `billing_account` | 1: `google_project.lab: billing-account: billing_account is not set` |
| `provisioner` | aws-bootstrap | configuration `aws_iam_role.deploy` gets `provisioners` `[{"type": "local-exec", "expressions": {"command": {"constant_value": "zzcanaryzz"}}}]`; secrets `zzcanaryzz` | 1: `aws_iam_role.deploy: provisioner: has a local-exec provisioner` |
| `provisioner-module` | aws-bootstrap | add `module_calls.extra` (`source` `./extra`) whose module's `resources` hold one with `address` `terraform_data.run`, relative to the module as Terraform 1.17.3 writes it (managed, type `terraform_data`, name `run`, key `terraform`), with a `remote-exec` provisioner, and entry `terraform` (`name` terraform, `full_name` `terraform.io/builtin/terraform`, no `expressions`) | 1: `module.extra.terraform_data.run: provisioner: has a remote-exec provisioner` |
| `external-data` | aws-bootstrap | add configuration resource `data.external.probe` (data, type `external`, key `external`) and entry `external` (`full_name` `registry.terraform.io/hashicorp/external`) | 1: `data.external.probe: external-data: the external data source runs a local program`; `provider_config external: provider-denied: uses a provider outside plan-check's list` |
| `remote-state` | aws-bootstrap | add configuration resource `data.terraform_remote_state.other` (data, key `terraform`) and entry `terraform` (`full_name` `terraform.io/builtin/terraform`) | 1: `data.terraform_remote_state.other: remote-state: terraform_remote_state reads another instance's state` |
| `module-source-registry` | aws-bootstrap | add `module_calls.vpc` (`source` `terraform-aws-modules/vpc/aws`, a module with no resources) | 1: `module.vpc: module-source: the module source is not a local path under infra/` |
| `module-source-climb` | aws-bootstrap | add `module_calls.tools` (`source` `../../../tools/plan-check`, a module with no resources), which resolves to `tools/plan-check` | 1: `module.tools: module-source: the module source is not a local path under infra/` |
| `action-invocation` | aws-bootstrap | `action_invocations` `[{"address": "action.local_command.run", "type": "local_command", "name": "run", "provider_name": "registry.terraform.io/hashicorp/local", "lifecycle_action_trigger": {"triggering_resource_address": "aws_iam_role.deploy", "action_trigger_event": "AfterCreate", "action_trigger_block_index": 0, "actions_list_index": 0}}]` | 1: `action.local_command.run: action-invocation: the plan invokes an action`; `action.local_command.run: provider-denied: uses a provider outside plan-check's list` |
| `plan-errored` | aws-bootstrap | `errored` true | 1: `plan: plan-errored: the plan reports an error` |
| `plan-incomplete` | aws-bootstrap | `complete` false | 1: `plan: plan-incomplete: the plan is incomplete or defers changes` |
| `plan-deferred` | aws-bootstrap | `deferred_changes` `[{"reason": "provider_config_unknown"}]` | 1: the same line |
| `unknown-action` | aws-bootstrap | `aws_iam_role.deploy` actions `["teleport"]` | 1: `aws_iam_role.deploy: action: unknown planned action` |
| `instance-missing` | aws-bootstrap | run `create-without-instance.yaml` | 1: `run record: instance: aws0-bootstrap is missing from its instances` |
| `instance-class` | aws-account | run `create-wrong-class.yaml` | 1: `stack.yaml: instance: class is not the run record's` |
| `instance-close` | aws-network | run `close.yaml` | 1: `run record: instance: a close run can't apply a session stack` |
| `instance-session-run` | aws-bootstrap | run `session.yaml` | 1: `run record: instance: a session run can't apply a bootstrap stack` |
| `instance-provider` | aws-bootstrap | `files` `infra/aws/bootstrap/stack.yaml` from `stacks/aws-bootstrap-azure.yaml` | 1: `stack.yaml: instance: provider is not aws` |
| `instance-site` | aws-network | `files` `infra/aws/network/stack.yaml` from `stacks/aws-network-aws2.yaml` | 1: `stack.yaml: instance: sites don't include aws1` |
| `instance-package` | aws-account | run `create-wrong-package.yaml` | 1: `stack.yaml: instance: package is not the run record's` |
| `instance-session-field` | aws-network | run `session-without-expiry.yaml` | 1: `run record: instance: expires_at is missing or malformed` |

**Stage 3:**

| Case | Base | Change | Exit and findings |
|---|---|---|---|
| `tags-missing-expires` | aws-bootstrap | remove `expires` from `aws_iam_role.deploy` | 1: `aws_iam_role.deploy: tags-missing: tags_all lacks expires` |
| `tags-null` | azure-account | `azurerm_storage_account.exports` `tags` null | 1: `azurerm_storage_account.exports: tags-missing: tags lacks project, session, site, tenant, package, stack, expires` |
| `labels-missing-site` | gcp-bootstrap | remove `site` from `google_project.persist` | 1: `google_project.persist: tags-missing: terraform_labels lacks site` |
| `scope-missing` | gcp-bootstrap | remove `scope` from `google_project.lab` | 1: `google_project.lab: tags-missing: terraform_labels lacks scope` |
| `tags-unknown` | aws-network | delete `aws_vpc.main`'s `after.tags_all`; `after_unknown.tags_all` true | 1: `aws_vpc.main: tags-unknown: tags_all is unknown at plan time` |
| `tag-key-unknown` | azure-account | add `owner` `zzcanaryzz` to `azurerm_storage_account.exports` tags; secrets `zzcanaryzz`, `owner` | 1: `azurerm_storage_account.exports: tag-key: tags holds a key outside the lab's keys` |
| `name-tag-off-aws` | azure-account | add `Name` `pc-az0-exports` to the storage account's tags | 1: `azurerm_storage_account.exports: tag-key: tags holds Name, allowed on AWS types only` |
| `scope-off-project` | gcp-network | add `scope` `lab` to `google_storage_bucket.logs` | 1: `google_storage_bucket.logs: tag-key: terraform_labels holds scope, allowed on google_project only` |
| `goog-label` | gcp-bootstrap | add `goog-terraform-provisioned` `true` to `google_project.persist`'s `terraform_labels` and `effective_labels` | 1: `google_project.persist: tag-key: terraform_labels holds a key outside the lab's keys` |
| `label-external` | gcp-network | add `team` `zzcanaryzz` to the bucket's `effective_labels`; secrets `zzcanaryzz`, `team` | 1: `google_storage_bucket.logs: label-external: effective_labels holds a label outside terraform_labels` |
| `goog-effective-ignored` | gcp-network | add `goog-gke-node` `""` to the bucket's `effective_labels` | 0 |
| `tag-value-tenant` | aws-network | `aws_lb_target_group.ingress` `tenant` `zzcanaryzz`; secrets it | 1: `aws_lb_target_group.ingress: tag-value: tags_all tenant is not valid` |
| `tag-value-project` | aws-bootstrap | `aws_iam_openid_connect_provider.github` `project` `polycloud2`; secrets it | 1: `aws_iam_openid_connect_provider.github: tag-value: tags_all project is not valid` |
| `tag-value-session-date` | aws-network | `aws_vpc.main` `session` `s-20260230-01` | 1: `aws_vpc.main: tag-value: tags_all session is not valid` |
| `stack-mismatch` | aws-account | `aws_budgets_budget.gross` `stack` `aws0-bootstrap` | 1: `aws_budgets_budget.gross: stack-mismatch: tags_all stack is not aws0-account` |
| `site-mismatch` | aws-network | `aws_vpc.main` `site` `aws2` | 1: `aws_vpc.main: site-mismatch: tags_all site is not aws1` |
| `package-mismatch` | azure-account | `azurerm_resource_group.account` `package` `aws-account` | 1: `azurerm_resource_group.account: package-mismatch: tags package is not azure-account` |
| `session-in-persistent` | aws-account | `aws_s3_bucket.exports` `session` `s-20261215-01` and `expires` `utc-20261216-0200` | 1: `aws_s3_bucket.exports: expiry-in-persistent: tags_all expires is not idle in a baseline stack`; `aws_s3_bucket.exports: session-mismatch: tags_all session is not persistent` |
| `idle-in-session` | aws-network | `aws_lb_target_group.ingress` `expires` `idle` | 1: `aws_lb_target_group.ingress: idle-in-session: tags_all expires is idle in a session stack` |
| `idle-in-session-description` | gcp-network | `google_compute_firewall.deny` description with `expires=idle` | 1: `google_compute_firewall.deny: idle-in-session: description expires is idle in a session stack` |
| `session-other` | aws-network | `aws_vpc.main` `session` `s-20261215-02` | 1: `aws_vpc.main: session-mismatch: tags_all session is not s-20261215-01` |
| `expiry-record` | aws-network | `aws_lb.ingress` `expires` `utc-20261216-0100` | 1: `aws_lb.ingress: expiry-record: tags_all expires is not the run record's expires_at` |
| `expiry-cap` | aws-network | run `session-early-start.yaml` | 1: `aws_lb.ingress: expiry-cap: tags_all expires is past the cost policy's cap`, and the same for `aws_lb_target_group.ingress` and `aws_vpc.main` |
| `expiry-description` | gcp-network | `google_compute_subnetwork.nodes` description with `expires=utc-20261216-0300` | 1: `google_compute_subnetwork.nodes: expiry-cap: description expires is past the cost policy's cap`; `google_compute_subnetwork.nodes: expiry-record: description expires is not the run record's expires_at` |
| `description-null` | gcp-network | `google_compute_network.vpc` `description` null | 1: `google_compute_network.vpc: marking-missing: description is not set` |
| `description-order` | gcp-network | the subnetwork's description with `site=` before `session=` | 1: `google_compute_subnetwork.nodes: marking-missing: description is not the lab's description encoding` |
| `metadata-missing-key` | azure-account | the policy assignment's metadata without `stack` | 1: `azurerm_subscription_policy_assignment.tags: tags-missing: metadata lacks stack` |
| `metadata-not-object` | azure-account | its metadata `zzcanaryzz`; secrets it | 1: `azurerm_subscription_policy_assignment.tags: marking-missing: metadata is not a JSON object` |
| `metadata-azure-keys` | azure-account | its metadata plus `createdBy` `11111111-1111-1111-1111-111111111111`, `createdOn` `2026-12-12T09:00:01Z`, `updatedBy` null, `updatedOn` null | 0 |
| `role-description-empty` | azure-account | `azurerm_role_assignment.cleanup` `description` `""` | 1: `azurerm_role_assignment.cleanup: marking-missing: description is not set` |
| `fallback-stack` | azure-account | export `name` `pc-az0-bootstrap-focus` | 1: `azurerm_subscription_cost_management_export.focus: stack-mismatch: name doesn't carry az0-account` |

**Stage 4:**

| Case | Base | Change | Exit and findings |
|---|---|---|---|
| `name-too-long` | aws-network | `aws_lb.ingress` `name` `pc-aws1-stream-controlplane-abcde` (33); secrets it | 1: `aws_lb.ingress: name: name is longer than 32 for aws_lb` |
| `name-alnum` | azure-account | storage account `name` `pc-az0-exports-k3x9`; secrets it | 1: `azurerm_storage_account.exports: name: name is not in the alnum form for azurerm_storage_account` |
| `name-forbidden` | gcp-bootstrap | `google_project.persist` `project_id` `pc-gcp0-persist-ssl-k3x9` | 1: `google_project.persist: name: project_id holds a substring google_project forbids`; `google_service_account.cleanup: gcp-project: project is not a project linked to the pinned billing account` (its `project` still names `pc-gcp0-persist-k3x9`, which no `google_project` change in the plan now holds, so it is no longer linked; owner decision 5) |
| `name-other-provider` | aws-network | `aws_lb_target_group.ingress` `name` `pc-gcp1-ingress-01` | 1: `aws_lb_target_group.ingress: name: name names a site of another provider` |
| `name-s3-account` | aws-account | `aws_s3_bucket.exports` `bucket` `pc-aws0-exports-k3x9-210987654321-us-east-1-an`; secrets it | 1: `aws_s3_bucket.exports: name: bucket is not in this account's S3 namespace for its site's region` |
| `name-default-type` | aws-bootstrap | `aws_iam_role_policy.deploy` `name` `deploy-inline`; secrets it | 1: `aws_iam_role_policy.deploy: name: name doesn't start with pc and a site` |
| `name-unnamed-type` | azure-account | `azurerm_role_assignment.cleanup` gets a known `name` `11111111-1111-1111-1111-111111111111` (and `after_unknown.name` removed), and `/configuration/root_module/resources/2/expressions`, the role assignment's entry, since entries are sorted by address (3.11), is set to `{"name": {"constant_value": "11111111-1111-1111-1111-111111111111"}}`, so the `name` is configured and a broken unnamed-type exception fails the case (owner decisions 6 and 7) | 0 |
| `name-unknown` | aws-network | delete `aws_lb_target_group.ingress`'s `after.name`; `after_unknown.name` true | 1: `aws_lb_target_group.ingress: name-unknown: name is unknown at plan time` |
| `name-tag-too-long` | aws-network | `aws_vpc.main` `Name` `pc-aws1-vpc-abcdefghijklmnopqrstu` (33) | 1: `aws_vpc.main: name: tags_all Name is longer than 32 for aws_vpc` |
| `resource-group-name` | azure-account | resource group `name` `pc-az0-other` | 1: `azurerm_resource_group.account: name: name is not pc-az0-account` |
| `fallback-form` | azure-account | budget `name` `pc-az0-account` | 1: `azurerm_consumption_budget_subscription.gross: name: name is not in the fallback form for azurerm_consumption_budget_subscription` |
| `aks-node-group` | azure-account | append an `azurerm_kubernetes_cluster.main` create (`name` `pc-az0-stream-controlplane-abcdefghijklmnopqrstuvwxyzab`, 55, configured; `resource_group_name` `pc-az0-account`; `location` `eastus2`; `node_resource_group` null; T) and its configuration resource | 1: `azurerm_kubernetes_cluster.main: name: the AKS node resource group is longer than 80` (3 + 14 + 1 + 55 + 1 + 7 = 81) |
| `gcp-network-auto-true` | gcp-network | `auto_create_subnetworks` true | 1: `google_compute_network.vpc: gcp-network-mode: auto_create_subnetworks is not false` |
| `gcp-network-auto-unset` | gcp-network | delete `auto_create_subnetworks` | 1: the same line |
| `tag-replace` | aws-network | `aws_lb.ingress` `replace_paths` `[["tags", "expires"]]` | 1: `aws_lb.ingress: tag-replace: replaced only because of a tag change` |
| `tag-replace-description` | gcp-network | `google_compute_network.vpc` actions `["delete", "create"]`, `replace_paths` `[["description"]]` | 1: `google_compute_network.vpc: tag-replace: replaced only because of a tag change` |
| `tag-replace-mixed` | aws-network | `aws_lb.ingress` `replace_paths` `[["tags", "expires"], ["internal"]]` | 0 |
| `gcp-region-location` | gcp-network | `google_storage_bucket.logs` `location` `US` | 1: `google_storage_bucket.logs: gcp-region: location is outside the lab's Google Cloud regions` |
| `gcp-region-subnet` | gcp-network | `google_compute_subnetwork.nodes` `region` `europe-west1` | 1: `google_compute_subnetwork.nodes: gcp-region: region is outside the lab's Google Cloud regions` |
| `gcp-region-unknown` | gcp-network | delete the subnetwork's `after.region`; `after_unknown.region` true | 1: `google_compute_subnetwork.nodes: gcp-region: region is unknown at plan time` |
| `gcp-region-other-slot` | gcp-network | the bucket's `location` `us-central1` (`gcp2`'s region, in lower case) | 0 |
| `gcp-region-zone` | gcp-network | append a `google_compute_disk.data` create (`name` `pc-gcp0-data` configured, `zone` `us-east4-b`, `project` `pc-gcp0-lab-k3x9`, T) and its configuration resource | 0 |
| `gcp-region-zone-other` | gcp-network | as `gcp-region-zone`, with `zone` `europe-west1-b` | 1: `google_compute_disk.data: gcp-region: zone is outside the lab's Google Cloud regions` |

D3's passing half is the compliant `gcp-network` fixture, whose network has `auto_create_subnetworks` false.

### 3.13 Tests

- **`yaml_test.go`** (stage 1), inline documents: `TestYAMLAccepts`: comments whole and inline, a bare `#`, mappings
  and sequences three levels deep, sequence items with keys and nested blocks, a double-quoted scalar with `:`, `#`,
  `'`, `[` and `&&` inside, plain scalars with spaces, commas and parentheses, `10.0.0.0/8`, integers, `true`,
  `false`, `null`, giving the expected tree, kinds and lines; `TestYAMLRejects`, one subtest each with its expected
  line and kind: tab, CR, NUL, byte-order mark, invalid UTF-8, a line of spaces, a trailing space after a scalar,
  comment or key, an odd indent, an indent of plus four, an indented first entry, `[a]`, `{a: b}`, `&a`, `*a`,
  `<<: *a`, `!!str x`, `|`, `>`, `---`, `...`, `%YAML 1.2`, `'single'`, `"a\"b"`, `key:value`, `my key: a`, a
  duplicate key, an empty value, `- - x`, a child under a scalar, each ambiguous form of 3.4 (`yes`, `On`, `~`, `NULL`,
  `+1`, `1_000`, `010`, `0x1F`, `1.5`, `1e3`, `.inf`, `1:30`, `2026-12-15`), a plain scalar starting `-x`, one holding
  `: `, and 17 levels of nesting; `TestYAMLRealFiles`: `contracts/{sites,tenants,cost-policy,tag-examples}.yaml`,
  `infra/modules/naming/rules.yaml`, every file in `contracts/examples/{runs,accounts,stacks}/` and any in
  `contracts/accounts/` parse.
- **`contracts_test.go`** (stage 1): the real `rules.yaml` reads, with its 21 types (`generic` included) and its
  patterns compiled; a copy with an unknown top-level key, an unknown type field, an unknown form, a missing pattern or
  an unanchored one is refused, each naming the key path; the real sites, tenants and cost policy read (24 sites, 5
  tenants, margin 3, cap 12, and the Google Cloud regions `us-east4` and `us-central1` with their six zones); the
  run, accounts and stack examples read; an accounts file with an empty value reads as "not filled in".
- **`probe_test.go`** (stage 1): `TestTagExamples` reads the real `contracts/tag-examples.yaml` and asserts every entry
  agrees, as `-examples` does; table tests for each probe check of 3.6, including `Name` on `pc-gcp1-vpc`, a 64-character
  package, `stack` `k8s-pc-aws1-eks`, every form at its limits, each fallback decode.
- **`cli_test.go`** (stages 1, 2, 3 and 5): every test here expects exit 2, nothing on stdout, and exactly one line on
  stderr that matches `errorGrammar`, the forms of 3.10's error table written in the test as its own regular
  expressions. Every input that carries plan, run-record, contract or lock-file content puts the canary
  `zzcanaryzz` in the offending content (an unknown key's name, a malformed value, the bytes around a syntax error),
  and stderr must not hold it.
  - Stage 1: usage errors (no flags; an unknown flag `-zzcanaryzz`; `-examples` with an argument; `-examples` with
    `-stack`; check mode without `-run`; `-stack aws/../x`; `-stack aws/abcdefghijklmnopqrstuvwxy` (25); an unknown
    `-site`); a missing file; a file over the limits (lowered for the test); `cost-policy.yaml` with
    `expiry_cap_hours: zzcanaryzz`; `rules.yaml` with an unknown top-level key `zzcanaryzz`; `tag-examples.yaml`
    with an unknown section `zzcanaryzz`; `tenants.yaml` with a flow collection `[zzcanaryzz]`.
  - Stage 2: a plan that isn't JSON (`{"zzcanaryzz` cut short), whose stderr matches
    `^plan-check: .+: not valid JSON at byte [0-9]+$`; trailing data (`{} zzcanaryzz`); `format_version`
    `"zzcanaryzz"`; `resource_changes` the string `"zzcanaryzz"`; a `module_address` `module.zzcanaryzz[`; a checked
    change `aws_iam_role.zzcanaryzz` with no configuration resource; a run record holding
    `kind: "zzcanaryzz\x"` (a backslash in a double-quoted scalar); a run record with `kind: zzcanaryzz` (valid
    YAML, not a run kind), whose stderr ends `kind is missing or not a run kind`; a run record whose `instances` is
    the string `zzcanaryzz`; a `stack.yaml` with `class: zzcanaryzz`; a `google_project` data source in `prior_state`
    whose `values` is the string `"zzcanaryzz"`.
  - Stage 3: a change's `after.tags` the string `"zzcanaryzz"`.
  - Stage 5: `-preinit` with `-run`; `-preinit` with `-examples`; a lock file with a line `zzcanaryzz`; a directory
    under `infra/` named `zz canaryzz` (a space); a `.tf.json` file holding `{"zzcanaryzz` cut short.
- **`registry_test.go`** (stage 2): every `rules.yaml` type but `generic` has a name attribute; a `rules.yaml` copy with
  an extra type is refused; every provider address matches `^registry\.terraform\.io/[a-z0-9-]+/[a-z0-9-]+$` or is
  `terraform.io/builtin/terraform`, and `hashicorp/external`, `local`, `http`, `null`, `awscc` and `azure/azapi`
  aren't on the list; every family's prefix maps to its providers.
- **`plan_test.go`** (stage 2): module address parsing (`module.a`, `module.a[0].module.b`, `module.a["x.y"]`,
  `module.a["q\"]"]`, and refusals); unknown detection; the action lists; `google_project` data sources found in
  `prior_state`'s root module and in a nested child module, and other data sources and managed resources there
  ignored.
- **`check_test.go`** (stages 2, 3 and 4): `TestCompliant` runs the seven bases and expects exit 0 with their success
  lines (3.11); `TestCases` runs every case file as a subtest named after it and logs its output lines;
  `TestGrammar` runs all of them and checks every output line against the reason table of 3.10, written in the test
  as its own regular expressions from stage 2, with placeholders limited to the closed lists (so a value printed in
  place of a key fails); its `<attr>` list is the registry's attributes of 3.9 plus `resource_group_name`, which
  `name-unknown` can name for the AKS node resource group check of 3.8.6 (owner decision 5); every case file name in
  `testdata/cases/` is run, and none is left out.
- **`preinit_test.go`** (stage 5), on trees built in `t.TempDir()` unless named: the real repository (`-repo ../..`,
  so its `infra/`) exits 0; a lock holding `registry.terraform.io/hashicorp/external`, and one holding
  `…/hashicorp/awscc`, each give `lock-provider`; a lock with a `/* */` comment, a one-line block, an unquoted label,
  a `${` in a string or an extra attribute each exit 2 at its line; a `.tf` with `provisioner "local-exec"` inside a
  `removed` block, one with an indented provisioner in a `resource`, and a `.tf.json` holding `"provisioner"` each
  give `provisioner-block`; the same text in a `.tftest.hcl` file, and a lock listing `hashicorp/external` under a
  `.terraform/` directory, pass; a symbolic link (made with `os.Symlink`) to a directory, and one to a `.tf` file,
  each give `symlink`; a `.tf` module block with `source` `"terraform-aws-modules/vpc/aws"`, one with
  `"git::https://zzcanaryzz.example/m.git"`, one with `"../../../tools/x"` from `infra/aws/bootstrap`, and a
  `.tf.json` `module` whose `source` is a registry address each give `module-source` (not a local path); a one-line
  `module "x" { source = "./a" }`, a module block with no `source` line, and an indented `  module "x" {` with a
  local `source` each give `module-source` (layout); a `required_providers` block's `source = "hashicorp/aws"`, an
  `aws_s3_object`'s `source = "x"` and `    module.naming,` in a `depends_on` list pass; a `.tf.json` with two
  top-level `"module"` keys, the first holding a call with source `"git::https://zzcanaryzz.example/m.git"` and the
  second a local one, gives `duplicate-key` and nothing else; so do one with two `"source"` keys in one module
  object and one with `"module"` and `"modul\u0065"` at the top level, each with the non-local source first and a
  local one last; a `.tf.json` whose root is the array `[{"module": {"a": {"source":
  "git::https://zzcanaryzz.example/m.git"}}}, {"module": {"b": {"source": "./b"}}}]` exits 2 with exactly one stderr
  line, `plan-check: <path>: is not a JSON object`; a `.tf.json` whose `"module"` is an array of name objects, and one
  whose module name maps to an array of bodies, each holding that git source, give `module-source` (layout). Each
  test asserts the exact output lines and that a canary placed in the offending content isn't printed.

### 3.14 `check.sh`, `make/plan-check.mk` and the workflow

**`check.sh`** (POSIX `sh`, `set -eu`, two-space indent), as address-plan plan 3.5's:

- `cd /work/tools/plan-check`; export `GOPROXY=off`, `GOWORK=off`, `GOFLAGS='-mod=readonly -buildvcs=false'`.
- `check`: `gofmt -l .` must print nothing (else the script lists the files and exits 1); `go vet ./...`;
  `go test -count=1 ./...`; `go run ./cmd/plan-check -repo /work -examples`; and from stage 5
  `go run ./cmd/plan-check -repo /work -preinit`, so CI checks the committed lock files and configuration on every
  push that touches `infra/`.
- `evidence`: `go test -count=1 -v ./...` (a `--- PASS` line for every test and subtest, each case's logged output),
  then the same `-examples` and `-preinit` runs.
- Anything else: a usage line on stderr, exit 2. Nothing is written under `/work`.

**`make/plan-check.mk`** follows the `Makefile` header in full: two documented targets in `.PHONY`, one recipe line
each, whole-line comments only, no `define`, `$(MAKE)`, `shell` or trailing `\`, no variables besides the two `HELP.*`
lines, and `RO_RUN` and `GO_IMAGE` used only in recipes (the header comment says why: fragments are read in sorted
order).

```make
plan-check:
	$(CONTAINER_CLI) run $(RO_RUN) --network none --cpus 2 --memory 2G $(GO_IMAGE) sh tools/plan-check/check.sh check

plan-check-evidence:
	$(CONTAINER_CLI) run $(RO_RUN) --network none --cpus 2 --memory 2G $(GO_IMAGE) sh tools/plan-check/check.sh evidence
```

`HELP.plan-check := Run plan-check's tests and its checks of the repository, in the go image, offline`;
`HELP.plan-check-evidence := Print every plan-check test, fixture and case with its output, in the go image`. Every
flag is on dev-images plan 3.14's allowlist; no volume, so the containers stay unnamed.

**`.github/workflows/plan-check.yml`:** `name: plan-check`; `push` and `pull_request`, each with `paths`
`tools/plan-check/**`, `infra/**` (`rules.yaml`, and every lock and configuration file the pre-init check reads),
`contracts/sites.yaml`, `contracts/tenants.yaml`, `contracts/cost-policy.yaml`, `contracts/tag-examples.yaml`,
`contracts/examples/**`, `contracts/accounts/**`, `make/plan-check.mk`, `make/containers.mk`,
`containers/images.lock`, `Makefile`, `.github/workflows/plan-check.yml`;
top-level `permissions: contents: read` only; one job `plan-check`, `runs-on: ubuntu-24.04`, `timeout-minutes: 15`,
steps `actions/checkout@3d3c42e5aac5ba805825da76410c181273ba90b1  # v7.0.1` with `persist-credentials: false`, then
`run: make plan-check CONTAINER_CLI=docker IMAGES=lock`. No `id-token`, `secrets.`, `${{ }}` in `run:`,
`pull_request_target`, `workflow_run` or `workflow_dispatch`.

### 3.15 Interfaces others rely on

- **The checked path,** for every Terraform run in a deploy container that can change anything: `cloud-credentials`'
  `make apply`, which `lab-lifecycle` and `session-lifecycle` use (owner decision 1), and `session-lifecycle`'s
  `make session-end`, whose destroys go through the same steps. Both planners get this section as an input. For every
  instance, with the binary from `make tools-build` (through `make deploy-exec TOOL=plan-check ARGS=…` or the same
  binary directly):
  1. run `plan-check -repo /work -preinit` before every `terraform init -lockfile=readonly` and before every
     `terraform plan`, and go on only on exit 0. The session's deploy container runs for hours over a live,
     read-only bind of the worktree, so a file changed since the last check, such as a destroy-time `local-exec` in a
     `removed` block, is checked again before the plan that would run it;
  2. plan to a file in `/run/plans`, with `-destroy` for a destroy, `terraform show -json` it to
     `/run/plans/<instance>.tfplan.json`, run `plan-check -repo /work -stack <provider>/<stack> -site <site> -run
     <record> <that file>`, and `terraform apply <that file>` only on exit 0. Never `terraform destroy` or
     `terraform apply` without a checked saved plan, `-auto-approve` included.

  Print plan-check's output as is; never print or copy the plan JSON. Exit 1 means findings; exit 2 means it couldn't
  check, which also refuses. A refused session-end destroy leaves the instance's resources in place: they carry their
  `expires` tags, so the leftover check reports them and the hourly cleanup deletes them once expired (design 3.8),
  and the session end reports the refusal. The deploy container's environment sets none of `GITHUB_OWNER`,
  `GITHUB_ORGANIZATION`, `GITHUB_BASE_URL`, `ARM_AUXILIARY_TENANT_IDS`, `ARM_METADATA_HOSTNAME`, `ARM_ENVIRONMENT`,
  `ARM_OIDC_REQUEST_URL`, `ACTIONS_ID_TOKEN_REQUEST_URL`, `SYSTEM_OIDCREQUESTURI`, `ARM_MSI_ENDPOINT`, any
  `GOOGLE_<SERVICE>_CUSTOM_ENDPOINT` and `GITHUB_CACHE_PATH` (owner decision 4; AWS and GitHub `insecure` have no
  variable), since they would override or widen pins that plan-check reads from the configuration (3.8.3). Its
  Terraform CLI configuration has no `dev_overrides`, which would run a provider without the lock file's version and
  checksum checks [TF11] and so bypass 3.16.
- **Every stack** (identity, account and later packages, carried by their briefs under owner decision 1):
  - each provider configuration sets AWS `allowed_account_ids` (a reference or a literal, from
    `contracts/accounts/aws.yaml`), never `insecure`; Azure `tenant_id` and `subscription_id` as literal GUIDs equal
    to `contracts/accounts/azure.yaml`, never `auxiliary_tenant_ids`, `metadata_host`, `environment`,
    `oidc_request_url` or `msi_endpoint`; Google `add_terraform_attribution_label = false` as a literal, never
    `universe_domain` or a `_custom_endpoint` argument; GitHub `owner = "andreibadescu"` as a literal, never
    `organization`, `base_url`, `insecure` or `cache_path` (decision 0011; round-1 fix brief; owner decision 4);
  - only providers on the list of 3.9; a stack that needs another asks for a fast-path change to `registry.go`, with
    security-engineer consulted;
  - every `google_project` links to the pinned billing account; every `google_` resource that takes a `project` sets
    it explicitly, never leaving it to the provider's default (google 8.12.0 leaves an unset
    `google_storage_bucket.project` unknown at plan time, which `gcp-project` refuses; owner decision 4), to a
    project the stack creates or one it resolves through a `google_project` data source (a label lookup chooses the
    ID; the data source reads its `billing_account` during the plan, and `gcp-project` compares it); every Azure
    resource group is `pc-<site>-<stack>`; every Google Cloud session resource with a `region`, `zone` or `location`
    sits in a `gcp` site's region or zone;
  - only `github_` types that name the repository: `github_repository` named `polycloud`, or types with a top-level
    `repository` of `polycloud`. So branch protection uses `github_branch_protection_v3` or
    `github_repository_ruleset`, not `github_branch_protection`, and no `github_user_*` type is used;
  - every name in a registry attribute, every configured `name` of another cloud type and every AWS `Name` tag comes
    from the naming module, adopted objects included (renamed in place, or the stack reports a type that can't be);
  - every taggable resource gets its tags from the naming module with the instance's `stack`, `site` and `package`;
    the fallback types get their description, metadata or `pc-` name from it;
  - no `provisioner` block anywhere, in a `resource` or a `removed` block; no actions; no `external` or
    `terraform_remote_state` data source; only `./` or `../` module sources that stay under `infra/`, in module
    blocks laid out as `terraform fmt` writes them; no symbolic links under `infra/`.
- **Run tooling:** run records are written in the YAML subset of 3.4, the one naming-tags 3.3 sets for contracts, with
  the instance's class and package from its `stack.yaml`; plan-check refuses any other form with exit 2.
- **Fast-path changes:** a type added to `rules.yaml` adds its name attribute to `registry.go`; a type whose provider
  dictates its `name` joins the unnamed list; a new label-less, description or metadata fallback type joins its list;
  a new provider joins the list with its reason; a change to `tag-examples.yaml` keeps `make plan-check` passing.

### 3.16 The pre-init check (stage 5)

`plan-check -repo <dir> -preinit` checks the configuration under `<dir>/infra` before every `terraform init` and
`terraform plan` (3.15).
**Why:** check mode reads the plan JSON after `terraform plan`, and by then Terraform has read the data sources whose
arguments were known and called the provider functions, so an `external` program, an `http` request or a
`local_file` read has already run with the run's sign-ins (root, on `aws0-bootstrap`). A `removed` block's
destroy-time `local-exec` runs at apply but isn't in the configuration JSON at all [TF8]. What runs before both is
`init`, and with `-lockfile=readonly` it installs only providers the stack's committed lock file lists and fails on
any other [TF9] (design 3.10). So a lock file that holds only listed providers, and source text with no `provisioner`
block, prevent what check mode can only detect.

- **The walk:** `filepath.WalkDir` over `<dir>/infra`, which doesn't follow symbolic links. Directories named
  `.terraform` are skipped: they hold downloaded providers and modules, are gitignored, and the deploy container keeps
  its own in `/run/tf`. Every path segment must match `^[A-Za-z0-9._-]+$`, else exit 2 without the name (3.10).
  Each file read is at most `maxSourceBytes`.
- **`symlink`:** any symbolic link under `infra/`, whatever it names: Terraform would follow it, the walk doesn't.
- **Lock files** (`.terraform.lock.hcl`, at any depth): every line is one of the forms Terraform writes [TF10], else
  exit 2 with `line <l>: not in the lock file form`:
  - a blank line, or `#` in column 1 followed by anything (the generated header);
  - outside a block, `provider "<address>" {`, `<address>` matching `^registry\.terraform\.io/[a-z0-9-]+/[a-z0-9-]+$`;
  - inside it, in this order: `^  version += "[0-9A-Za-z.+-]+"$`; optionally
    `^  constraints += "[0-9A-Za-z.,~<>=! +-]*"$` (Terraform aligns the `=` signs with spaces); `  hashes = [`; any
    number of `^    "(h1:[A-Za-z0-9+/]+=*|zh:[0-9a-f]{64})",$`; `  ]`; and `}`, which closes the block.

  So a `/* */` or `//` comment, a one-line block, an unquoted label, a template or any other attribute fails rather
  than hiding a block. **`lock-provider`:** a block's address isn't one of the list's `registry.terraform.io/` entries
  (3.9).
- **Configuration files** (`*.tf` and `*.tf.json`, at any depth; `*.tftest.hcl` files aren't loaded by plan or apply
  and are skipped). **`provisioner-block`:** a `.tf` line whose first word is `provisioner`
  (`^[ \t]*provisioner([ \t"{]|$)`), or a `.tf.json` file holding the string `"provisioner"`; in a `resource` or a
  `removed` block alike. This is a lexical check: it catches mistakes, such as following the `removed` block
  reference in good faith, not tricks (skill `security`), and a heredoc line starting with the word fails too, which
  is accepted.
- **`module-source`,** in the same files, so a registry or Git module in a stack's configuration is never downloaded by
  `init` or evaluated by `plan` with the run's sign-ins. (`init` also installs modules named in `.tftest.hcl` `run`
  blocks, which this check skips, hashicorp/terraform#34372; plan and apply never evaluate those, and their
  providers still pass the lock gate.)
  - in a `.tf` file, every line whose first word is `module`, whatever its indentation
    (`^[ \t]*module([ \t"{]|$)`, so `module.naming,` in a `depends_on` list doesn't match), starts a module check:
    HCL ignores indentation, so Terraform loads an indented block too. The line must be exactly
    `module "<name>" {`, matching `^module "[A-Za-z_][A-Za-z0-9_-]*" \{$` (top-level, as `terraform fmt` writes
    it); any other form, an indented one included, is the layout finding. Up to the next line that is exactly `}`,
    the first line matching `^  source +=` is the source, and must match `^  source += "(\./|\.\./)[^"\\$%]*"$` and
    resolve, from the file's directory, to a path under `infra/`;
  - in a `.tf.json` file, parsed with `encoding/json`, the top-level value must be an object, else exit 2 with
    `is not a JSON object` (3.10): HCL also reads a root array of objects as one body, element after element, so a
    module call in a later element would otherwise skip the check. A top-level `module` must be an object of names
    to objects; a `module` that is an array (or any other non-object), or a name whose value is an array (or any
    other non-object), is the layout finding, since HCL turns each array element into its own block. Each call needs a
    string `source` that passes the same test.

  **`duplicate-key`:** a `.tf.json` file with a key repeated in one object, at any level, found by a token scan with
  `encoding/json`'s `Decoder.Token`, which compares keys after unescaping them (owner decision 9). `encoding/json`
  keeps only the last of a repeated key, while HCL's JSON reader turns each repeated top-level `"module"` into its
  own block, so without this a first set of module calls would skip the check above. It fails closed: any repeat is a
  finding, wherever it is.

  A source that fails, a module block in another layout, or one with no `source` line is a finding. Only module
  blocks are read, so `required_providers`' `source` and `aws_s3_object`'s `source` never match; today's `infra/`
  passes. Check mode's `module-source` (3.8.1) stays as the second net.
- **Output,** sorted in byte order like 3.10's:

  ```text
  plan-check: preinit: <path>: <rule>: <reason>
  plan-check: preinit: failed, findings: <n>
  plan-check: preinit: ok, <l> lock files and <f> configuration files checked
  ```

  `<path>` is relative to `-repo`. Reasons: `symlink` `is a symbolic link`; `lock-provider` `locks a provider outside
  plan-check's list`; `provisioner-block` `holds a provisioner block`; `module-source` `holds a module source that
  is not a local path under infra/` and `holds a module block in a layout plan-check doesn't read`; `duplicate-key`
  `holds a key repeated in one JSON object`. Exit 0, 1 or 2 as in check mode; a `.tf.json` file that isn't valid JSON
  exits 2 with the byte offset only (3.10).

## 4. Choices and values

**Versions:** none new. Go 1.27.4 from the `go` image at the digest in `containers/images.lock`, `go 1.27` in
`go.mod` like `address-plan-check`; `actions/checkout` v7.0.1 at the commit `lint.yml` pins, which `pin-check`
checks. The JSON format facts are those of Terraform 1.17.3, the `infra` image's version (`containers/pins.yaml`); this
package downloads nothing from HashiCorp, so HCSEC-2026-64 (skill `security`) needs no action here.

**Decisions** (each with its reason where it is defined):

| # | Decision | Why | Alternative |
|---|---|---|---|
| C1 | A Go module with only the standard library, run offline | Decision 0007; no supply chain beyond the pinned image; the deploy container runs only binaries built without credentials | A YAML or JSON-schema library (a `go.sum`, a networked download target to review) |
| C2 | Its own YAML subset parser (3.4) | address-plan plan 3.2's reasons; sequences are needed | Reuse address-plan's parser (no sequences, no cross-module imports) |
| C3 | Check every managed change that creates, updates or stays, `[no-op]` included (3.7) | A plan should leave nothing non-compliant; a drifted or adopted resource is caught | Only creates and updates (a non-compliant resource left in place passes forever) |
| C4 | Check the effective tag map (3.8.4) | It is what the provider applies, and it holds the configured map | Check `tags` and `tags_all` separately (duplicate findings for one defect) |
| C5 | Pins (3.8.3): Azure's tenant and subscription and GitHub's owner must be literals that plan-check compares; AWS `allowed_account_ids` is checked for presence always and compared when literal | Plan JSON shows only literal values [TF4]. azurerm takes a token for whatever tenant its configuration names [AZ1], and the GitHub provider checks no account, so only a compared literal pins them (round-1 fix brief). The AWS provider itself refuses any other account [P1], so a reference loses nothing there | Literals for AWS too (the account ID copied into every AWS stack for no added protection); `-var` inputs or pin data sources (conventions for stacks and run tooling that the design doesn't have) |
| C6 | Names: the registry attribute for `rules.yaml` types, a configured `name` under `defaults` for the rest (3.8.6) | Covers new types without a plan-check change, and skips the full-path names Google computes | A closed list of every type (each new type unchecked until listed) |
| C7 | Fail closed on unknown tags, names and markings | A value plan-check can't see may be wrong | Skip unknowns (an unknown expiry would pass) |
| C8 | Reasons from a closed table; values never printed; canary strings in cases (3.10, 3.12) | D1; plan JSON holds secrets [S30]; output reaches terminals and logs | Print the offending value (faster to debug, leaks) |
| C9 | Size limits 64 MiB for plans and 1 MiB for YAML, lock and configuration files | This increment's plans are well under 1 MiB (estimate); later cluster stacks stay far inside 64 MiB; decoding takes several times the file's size in memory (estimate); lock and configuration files are a few KiB each (estimate) | No limit |
| C10 | `-examples` mode as well as the test | QA sees D2 as one line with the counts | Only the Go test |
| C11 | A deny-by-default provider list (3.8.3, 3.9) | A provider the pins don't know passes every pin rule; listing what may run is closed, and adding one is a reviewed fast-path change | Check only the families (`awscc`, `azapi`, forks and `local` pass unchecked) |
| C12 | Prevention before `init` in plan-check itself, as `-preinit` (3.16) | Plan-time code has run before check mode starts; `init -lockfile=readonly` makes the lock file the gate, and it fits this package's paths and its provider list. The apply path is already plan-check's caller (owner decision 1) | A follow-up for the package that owns stack locks (none does; `pin-check` checks versions and ages, not which providers) |
| C13 | Google Cloud regions as one per-provider set (3.8.9) | Matches the per-account region limits AWS and Azure have (design 2.7, 2.8), and lets the `gcp0` network stack hold both slots' subnets | Each instance's own site (would refuse `gcp0`'s subnets); a decision request to amend design 2.8 |

## 5. Skills the coder must load

`dev-containers`, `developer-platform`, `terraform`, `finops`, `security`, `aws`, `azure`, `gcp`.

## 6. Verification

QA runs, in this worktree, on the Mac:

| # | Check | Pass when |
|---|---|---|
| V0 | The coder, before writing code, at the sources: Terraform's source at tag `v1.17.3` (`internal/command/jsonplan/plan.go`, `action_invocations.go`, `internal/command/jsonconfig/config.go`): the format's major version 1, the action lists of 3.7, `replace_paths` omitted when nothing in the configuration forced the replacement, `errored`, `complete`, `deferred_changes`, `action_invocations` and `deferred_action_invocations`, `provider_config` entries without `expressions` for required and implied providers, module resources pointing at their real configuration, configuration addresses relative to their module (3.7), `provisioners[].type`, `constant_value` only for literals, `resource_changes[].provider_name`, `action_invocations[].provider_name`, `module_calls.<name>.source`; that the configuration JSON has no `removed` entries, so a `removed` block's provisioner is absent from it, while a `check` block's data source is in it (3.8.1); that a `removed` block may hold a destroy-time provisioner [TF8]; that `init -lockfile=readonly` fails on a provider missing from the lock file (`internal/command/init.go`) and the lock file holds only `provider` blocks with `version`, `constraints` and `hashes` (`internal/depsfile/locks_file.go`) [TF9][TF10]; that `prior_state` holds the data sources read during the plan, under `values.root_module` and `child_modules`, with `mode` `data` and their `values` [TF12]. The provider documentation at naming-tags' pins (aws 6.74.0, azurerm 5.15.0, google 8.12.0): `allowed_account_ids`; `tenant_id`, `subscription_id`, `auxiliary_tenant_ids` and `ARM_AUXILIARY_TENANT_IDS`; `add_terraform_attribution_label`, `labels`, `terraform_labels`, `effective_labels`, `google_container_cluster.resource_labels`; `google_service_account.name` is a computed full resource name; the five Google networking types have `description` and no `labels`; `auto_create_subnetworks` defaults to true; `google_storage_bucket.location` is stored in upper case, and `google_compute_subnetwork.region` and `google_compute_disk.zone` are top-level strings; the `google_project` data source exports `project_id` and `billing_account` [G4]; `project` on every Google type in 3.11 and 3.12 is a top-level string, and an unset `google_storage_bucket.project` is unknown at plan time (3.15). Every argument and environment variable that sets a host a provider sends its credentials to: Google's `<service>_custom_endpoint` arguments with their `GOOGLE_<SERVICE>_CUSTOM_ENDPOINT` variables and `universe_domain` [G3]; azurerm's `metadata_host` (`ARM_METADATA_HOSTNAME`) and `environment` (`ARM_ENVIRONMENT`) [AZ2]; the variables behind azurerm `oidc_request_url` and `msi_endpoint`, AWS and GitHub `insecure`, and GitHub `cache_path`, which 3.8.3 refuses (owner decision 4); any other one, at these versions, that 3.8.3 and 3.15 don't name stops the coder. The `integrations/github` documentation at its latest release (no stack pins it yet; `github-settings` pins it): `owner`, `organization`, `base_url`, the precedence of `GITHUB_OWNER` and `GITHUB_ORGANIZATION` over `owner` [GH1], `github_repository.name` and `github_repository_environment.repository`; that `github_branch_protection.repository_id` takes a name or a node ID, `github_user_ssh_key` has no `repository`, and `github_branch_protection_v3` and `github_repository_ruleset` take `repository` [GH2] | Each holds; any difference stops the coder, who reports it |
| V1 | `make plan-check` | Exit 0; `gofmt` lists nothing; `go vet` silent; `ok  github.com/andreibadescu/polycloud/tools/plan-check` and `?   github.com/andreibadescu/polycloud/tools/plan-check/cmd/plan-check  [no test files]`; then `plan-check: contracts/tag-examples.yaml: ok, tags 26 valid and 24 invalid, names 12 valid and 20 invalid, descriptions 3 valid and 8 invalid, metadata 1 valid and 3 invalid, fallback_names 3 valid and 2 invalid`; last line `plan-check: preinit: ok, <l> lock files and <f> configuration files checked`, with the counts of `infra/` in the worktree (3 and 28 at this plan's base, `infra/modules/naming` only) |
| V2 | `make plan-check-evidence` | Every test and subtest `--- PASS`: `TestCompliant` with the seven success lines of 3.11, `TestCases` with every case of 3.12 logging exactly its lines, `TestGrammar`, the input-error tests of `cli_test.go`, the `preinit_test.go` tests, `TestTagExamples`, `TestYAMLRealFiles` and the rest |
| V3 | Reading `tools/plan-check` | `go.mod` has no `require` and there is no `go.sum`; imports only those of 3.2; no `os/exec`, `net`, `net/http`, `os.Getenv`, `unsafe` or `plugin`; `Run` recovers panics with only `plan-check: internal error`; every finding is built from the reason table; the FlagSet's output is `io.Discard`; no fixture holds a real cloud identifier or a secret |
| V4 | `make help`; `make -n plan-check plan-check-evidence` | Both targets listed with their help lines; exactly two `container run` lines, each `--rm --user 10001:10001 --volume <worktree>:/work:ro --workdir /work --network none --cpus 2 --memory 2G <go digest from containers/images.lock> sh tools/plan-check/check.sh check` or `evidence` |
| V5 | `make lint` | Exit 0 |
| V6 | `git diff --name-only main...HEAD`; `git check-ignore tools/plan-check/testdata/plans/*.json` | Only the paths of section 1; no fixture is ignored |
| V7 | Secret scan | Every commit was made with `-c core.hooksPath=tools/secret-scan/hooks` and passed; `make secret-scan` reports zero findings |
| V8 | CI, after the owner pushes (pending until then) | The `plan-check` workflow passes on the push, with only SHA-pinned actions and `contents: read` |
| V9 | Cloud proof, per cloud, after its identity and account packages and `cloud-credentials`' `make apply` exist (pending until then), with an approved spend request | In a `create` run's deploy container for that cloud, `make apply` runs `plan-check -repo /work -preinit` before each `init` and `plan`, then plans `<c>0-bootstrap` and `<c>0-account` (`aws0`, `az0`, `gcp0`) of the built lab and runs check mode on each plan JSON, as 3.15 says. Each run exits 0, with `plan-check: preinit: ok, …` and `plan-check: <instance>: ok, …`; QA records those lines, nothing from the plan, and confirms no plan file or plan JSON is left on the host. The following apply, if the path runs one, changes nothing |

**Evidence per criterion:**

| Criterion | Evidence |
|---|---|
| D1 | V1, V2: `TestCompliant` (aws-bootstrap, aws-account, aws-network, azure-account, gcp-bootstrap, gcp-network, github-repository), `TestCases` (every non-compliant case fails with its subject and rule), `TestGrammar`, each case's `secrets` and the canary input-error tests (no value printed); V3 |
| D2 | V1's `contracts/tag-examples.yaml` line; `TestTagExamples` |
| D3 | V2: `gcp-network-auto-true`, `gcp-network-auto-unset` fail; the compliant `gcp-network` passes with `false` |
| D4 | V9 (pending) |
| COST-5 | `tags-missing` with `expires` on every taggable resource, `idle-in-session`, `expiry-cap`, `expiry-record`, `tag-replace`, and the `gcp-region` cases, which keep Google Cloud session resources in the regions the cleanup expects (cases of 3.12); the guardrail runs before every apply (3.15) |
| PLAT-4 | Plans of all three providers are checked against the naming module's names and tags (`TestCompliant`, the `name` and marking cases) |
| REPO-3 | The checks are code, run by make and CI on every push that touches `infra/` or the tool (V1, V8). Before `init`, the pre-init check keeps every provider off the list out of the lock files, refuses any `provisioner` block, `removed` blocks included, and refuses any module source that isn't a local path under `infra/` (`preinit_test.go`, V1's last line), so `init -lockfile=readonly` can't install `external`, `local` or `http`, and no downloaded module runs. After the plan, check mode detects provisioners, actions, `external` and `terraform_remote_state` data sources and non-local module sources (stage-2 cases) |
| SEC-9 | `provider-denied`, `provider-family`, `provider-pin` (Azure and GitHub literals compared, endpoint overrides refused), `github-repository` (including `github-user-key` and `github-repository-id`), `gcp-project` and `billing-account` cases; `lock-provider` and `module-source` in `preinit_test.go`; V9 |
| NET-5 | `gcp-network-mode` (D3): no auto-mode network can take `10.128.0.0/9` |

## 7. Cost

- **Billable:** nothing locally or in CI. The tests use fixtures in the `go` container; the workflow runs on free
  standard runners for a public repository [S12].
- **Per hour:** $0 (estimate).
- **Spend request:** none for stages 1 to 5. V9 needs one per cloud, as design section 6 asks for every cloud proof
  even at $0. A plan creates nothing, but refreshing `aws0-account` reads its anomaly monitor and subscription and
  their tags through the Cost Explorer API, at $0.01 a request [CE1], so about $0.04 per AWS plan (estimate, if AWS
  bills those reads like other Cost Explorer requests). The AWS request should allow up to $0.10 (estimate), not $0
  (section 9 item 3). Azure and Google Cloud reads are free.
- **Teardown:** none. Plans create nothing; plan files and plan JSON are in the deploy container's tmpfs and go with
  it. Locally, nothing persists: no volume, unnamed `--rm` containers.

## 8. Security

- **Identities and permissions:** none of its own. In the deploy container it runs beside the run's sign-ins, but it
  imports no network package and starts no process, so it can't use them; it only reads files.
- **Secrets:** plan JSON holds secrets in plain text [S30]. plan-check reads it only from the path given (the tmpfs
  `/run/plans`), writes no file, and prints no attribute value, provider expression or input byte: reasons come from a
  closed table, JSON errors give only an offset, YAML errors only a line, column and fixed kind, panics only "internal
  error", the flag parser's own messages are discarded, and every input error is one line from a closed grammar.
  Tests prove it with canary strings and grammar checks, for findings and for exit-2 errors alike (3.12, 3.13).
- **Untrusted input:** the plan, the run record, every contract, lock file and configuration file are parsed strictly,
  with size limits, typed access and fail-closed handling of unknown values; `-stack` is pattern-checked, so no path
  climbs out of `-repo`; the pre-init walk follows no symbolic link and refuses any under `infra/`.
- **Exposure:** none: no listener, no network. CI has `contents: read`, no `id-token`, `persist-credentials: false`,
  actions pinned by commit.
- **Supply chain:** the standard library only, no `go.sum`, `GOPROXY=off`, the `go` image by digest; the deploy
  container runs the binary `make tools-build` made without credentials (0007).
- **What it guards:**
  - SEC-9: the deny-by-default provider list; each family's pins (Azure tenant and subscription and the GitHub owner
    as compared literals), with every endpoint override refused; `github_` types deny by default, each scoped to the
    repository by name; and the Google billing account, the projects linked to it, and the regions.
  - **Before every `init` and `plan` (prevention),** session-end destroys included (3.15), the pre-init check keeps
    every provider off the list, `external`, `local` and `http` included, out of the committed lock files, so
    `init -lockfile=readonly` can't install them; refuses any `provisioner` block, `removed` blocks included; and
    refuses any module source that isn't a local path under `infra/`, so no downloaded module is evaluated. It is
    lexical: it catches mistakes, not tricks.
  - **After the plan (detection):** provisioners, Terraform actions, `external` and `terraform_remote_state` data
    sources and non-local module sources. Data sources and provider functions have already run by then, so these
    rules are a second net behind the pre-init check, not a prevention of plan-time effects.
- **What it can't see:** environment variables and the Terraform CLI configuration, which the apply path must keep
  clear (3.15); and files read at plan time by Terraform's built-in functions such as `file` and `templatefile`,
  which code review covers.
- **Fixtures:** documentation identifiers only for the clouds (naming-tags 3.3), and the public repository's own
  GitHub owner and name; every commit passes the secret-scan hooks.

## 9. Risks and open questions

1. **Who runs plan-check: decided** (owner decision 1, 2026-12-11). `cloud-credentials`' `make apply`, the single
   apply path, runs it between `terraform plan` and `apply`. The pre-init check before every `init` and `plan` and
   the environment rule of 3.15 belong to the same path, so they go to the `cloud-credentials` planner with 3.15.
   `session-lifecycle` is the other consumer: `make session-end` destroys in reverse order (design section 6), and
   those destroys follow 3.15's checked path, a checked `plan -destroy` and never `terraform destroy`, so its planner
   gets 3.15 too. V9 waits on `make apply`.
2. **Stack conventions:** under owner decision 1 the identity and account briefs carry 3.15: pins in every provider
   block (Azure and GitHub as literals), the Google attribution label off as a literal, only listed providers,
   resource groups named `pc-<site>-<stack>`, Google session resources in the slots' regions, names and tags from the
   naming module, adopted objects renamed to the scheme, no provisioner, `external` or `terraform_remote_state`, local
   module sources only, no endpoint overrides, and every Google project created in the stack or resolved through a
   `google_project` data source (`gcp-identity` and `gcp-account` in particular). `github-settings` gets the GitHub
   part: the owner, and only types that name the repository (`github_branch_protection_v3` or
   `github_repository_ruleset` for branch protection).
3. **The AWS cloud proof isn't quite $0:** about $0.04 per `aws0-account` plan in Cost Explorer reads (estimate, [CE1]).
   Its spend request (up to $0.10) goes to the owner with the account packages' cloud proofs (owner decision 2). The
   same holds for `aws-account`'s own cloud proof.
4. **What the pins leave open** (3.8.3): an AWS `allowed_account_ids` behind a reference is checked only for
   presence, which the AWS provider backs; and environment variables and `dev_overrides`, which the plan JSON doesn't
   show, depend on the apply path keeping them clear (3.15). A `google_` type with no `project`, such as a budget, is
   held by `billing-account` through its billing attribute; one with neither, such as an IAM binding on a bucket or a
   service account named by ID, is tied to a lab project only through the resource it names.
5. **The pre-init check is lexical** (3.16): a `provisioner` block written to dodge a line pattern, a JSON escape in
   a `.tf.json` key, or a module block hidden from the `fmt` layout by a heredoc passes it. It catches mistakes, such
   as following the `removed` block reference or adding a registry module in good faith; code review catches tricks.
   A heredoc line starting with `provisioner` or `module` fails, which is accepted.
6. **A new provider needs a registry change** (3.9): the cluster increment's `kubernetes` and `helm` providers, for
   example, join the list by the fast path, with their reasons and security-engineer consulted.
7. **Two places know a type's name attribute:** `registry.go` here and the naming module's callers. Folding an
   `attribute` field into `rules.yaml` later, through naming-tags' fast path, would make it one.
8. **Tags outside top-level maps** (AWS Auto Scaling groups' `tag` blocks, launch template tag specifications, Cloud
   Run's `metadata.labels`) aren't seen as taggable. The increments that add those types extend the registry.
9. **Functional Kubernetes tags** such as `kubernetes.io/role/elb` fail `tag-key`; the cluster increment needs a named
   exception, a design change (naming-tags section 9 item 9).
10. **A label set outside Terraform** on a Google resource blocks every plan of its stack (`label-external`) until it
    is removed: deliberate, since only lab keys are allowed.
11. **Azure custom policy definitions** aren't among design 3.4's subscription-scope fallbacks; plan-check checks none.
    The `azure-account` plan says whether it creates any.

## Sources

Design sources [S*n*] are those of `docs/architecture/foundations.md`. Checked in December 2026:

| Ref | Fact | Source |
|---|---|---|
| TF1 | Plan JSON: `format_version` and compatibility, `applyable`, `complete`, `errored`, `resource_changes` with `change.actions`, `before`, `after` (unknown values omitted), `after_unknown`, `configuration.provider_config` (`full_name`, `module_address`, `expressions`), expression representation with `constant_value` and `references` | https://developer.hashicorp.com/terraform/internals/json-format, https://github.com/hashicorp/web-unified-docs/blob/main/content/terraform/v1.17.x/docs/internals/json-format.mdx |
| TF2 | Action lists including `["forget"]` and `["create", "forget"]`; `replace_paths`, omitted when no path caused the replacement (a tainted resource); `ForgetThenCreate` on `main` | https://github.com/hashicorp/terraform/blob/main/internal/command/jsonplan/plan.go, https://github.com/hashicorp/terraform/blob/main/internal/plans/action.go |
| TF3 | `provider_config` entries for required and implied providers without a configuration block; module resources' keys normalised to the source configuration (resource addresses are relative to their module in 1.17.3, measured at V0; 3.7) | https://github.com/hashicorp/terraform/blob/v1.5.4/internal/command/jsonconfig/config.go, https://github.com/hashicorp/terraform/pull/30138 |
| TF4 | Only strictly constant expressions have a `constant_value`; anything needing evaluation, even known at plan time, doesn't | https://developer.hashicorp.com/sentinel/docs/features/terraform/tfconfig-v2 |
| TF5 | Terraform 1.14 actions: `action_invocations` and `deferred_action_invocations` in plan JSON | https://github.com/hashicorp/terraform/blob/8d3a8b76/internal/command/jsonplan/action_invocations.go, https://github.com/oocx/tfplan2md/releases/tag/v1.43.0 |
| TF6 | `hashicorp/local`'s `local_command` action runs a local executable with Terraform's environment | https://registry.terraform.io/providers/hashicorp/local/latest/docs/actions/command |
| TF7 | Sensitive values can't be `for_each` arguments, so they never become instance keys | https://discuss.hashicorp.com/t/sensitive-values-or-values-derived-from-sensitive-values-cannot-be-used-as-for-each-arguments/28095 |
| TF8 | A `removed` block may hold `connection` and `provisioner` blocks with `when = destroy`, and is the documented way to run destroy-time steps (Terraform 1.9, hashicorp/terraform#35230); the configuration JSON's module holds outputs, resources, module calls, variables and actions only (commit 8d3a8b76) | https://developer.hashicorp.com/terraform/language/block/removed, https://developer.hashicorp.com/terraform/language/resources/destroy, https://github.com/hashicorp/terraform/pull/35230, https://github.com/hashicorp/terraform/blob/8d3a8b76/internal/command/jsonconfig/config.go |
| TF9 | `init -lockfile=readonly` verifies against the recorded lock and doesn't change it; a provider dependency missing from the lock fails `init` ("Provider dependency changes detected … the lock file is read-only") | https://developer.hashicorp.com/terraform/cli/commands/init, https://www.ibm.com/support/pages/terraform-init-fails-cicd-when-using-read-only-dependency-lock-file |
| TF10 | The dependency lock file: one `provider "<address>"` block per provider with `version`, `constraints` and `hashes`, written by Terraform | https://developer.hashicorp.com/terraform/language/files/dependency-lock; `infra/modules/naming/harness/aws/.terraform.lock.hcl` |
| TF11 | `dev_overrides` in a CLI configuration's `provider_installation` disables version and checksum verification for the overridden providers | https://developer.hashicorp.com/terraform/cli/config/config-file, https://github.com/hashicorp/terraform/issues/27459 |
| TF12 | Plan JSON's `prior_state` holds the data sources read during the plan, with `mode` `data` and their `values` | https://github.com/hashicorp/terraform/issues/33597, https://developer.hashicorp.com/terraform/internals/json-format |
| GH1 | GitHub provider: `owner`, `organization` (deprecated) and `base_url`; `organization`, `GITHUB_ORGANIZATION` and `GITHUB_OWNER` take precedence over `owner`; `base_url` defaults to the GitHub API and can come from `GITHUB_BASE_URL`; with no token argument it falls back to `gh auth token` | https://registry.terraform.io/providers/integrations/github/latest/docs, https://github.com/integrations/terraform-provider-github/blob/main/github/provider.go |
| GH2 | `github_branch_protection.repository_id` takes the name or node ID of the repository; `github_user_ssh_key` manages keys on the signed-in user's account; `github_branch_protection_v3` and `github_repository_ruleset` take `repository` | https://registry.terraform.io/providers/integrations/github/latest/docs/resources/branch_protection, https://registry.terraform.io/providers/integrations/github/latest/docs/resources/user_ssh_key, https://registry.terraform.io/providers/integrations/github/latest/docs/resources/branch_protection_v3, https://registry.terraform.io/providers/integrations/github/latest/docs/resources/repository_ruleset |
| AZ1 | `az account get-access-token --tenant` returns a token for a named tenant, which azurerm's Azure CLI authentication requests for its configured tenant | https://learn.microsoft.com/en-us/cli/azure/account#az-account-get-access-token |
| AZ2 | azurerm `metadata_host` (`ARM_METADATA_HOSTNAME`) gives the host the cloud environment, its API endpoints included, is loaded from; `environment` comes from `ARM_ENVIRONMENT` | https://registry.terraform.io/providers/hashicorp/azurerm/latest/docs, https://github.com/hashicorp/terraform-provider-azurerm/blob/main/internal/provider/provider.go |
| G1 | Google provider: `add_terraform_attribution_label` defaults to true; default labels appear in `terraform_labels` and `effective_labels` | https://registry.terraform.io/providers/hashicorp/google/latest/docs/guides/provider_reference |
| G2 | Google provider 6.0: `labels` non-authoritative, `terraform_labels` (configured plus provider defaults), `effective_labels` (all labels in Google Cloud); `google_container_cluster` uses `resource_labels` | https://registry.terraform.io/providers/hashicorp/google/6.24.0/docs/guides/version_6_upgrade |
| G3 | Google provider: each `<service>_custom_endpoint` argument, also `GOOGLE_<SERVICE>_CUSTOM_ENDPOINT`, sets the endpoint that service's API calls, with the provider's token, go to; `universe_domain` sets the domain of every endpoint | https://registry.terraform.io/providers/hashicorp/google/latest/docs/guides/provider_reference |
| G4 | The `google_project` data source exports the `google_project` resource's attributes, `billing_account` included | https://registry.terraform.io/providers/hashicorp/google/latest/docs/data-sources/project |
| CE1 | Cost Explorer API: $0.01 per request; `GetAnomalyMonitors` and `GetAnomalySubscriptions` are Cost Explorer API operations | https://aws.amazon.com/aws-cost-management/aws-cost-explorer/pricing/, https://docs.aws.amazon.com/aws-cost-management/latest/APIReference/API_Operations_AWS_Cost_Explorer_Service.html |
| P1 | AWS provider `allowed_account_ids`; azurerm provider `tenant_id`, `subscription_id`, `auxiliary_tenant_ids` (confirmed at the pinned versions in V0) | https://registry.terraform.io/providers/hashicorp/aws/latest/docs, https://registry.terraform.io/providers/hashicorp/azurerm/latest/docs |
