# Plan: naming-tags

- **Owner:** finops-engineer. **Consulted:** aws-engineer, azure-engineer, gcp-engineer, security-engineer, sre.
- **Design:** [foundations](../architecture/foundations.md), sections 2.3, 2.5, 2.7, 2.9, 3.1 to 3.4, 3.6 to 3.9, 4
  and 6; decisions 0001, 0002, 0003, 0005, 0008, 0011, 0012 and 0013; address-plan plan 3.2 and 3.3; dev-images plan
  3.2, 3.7, 3.8, 3.9 and 3.14; secret-scanning plan 3.8.
- **Facts checked** at the sources listed at the end, on or after 2026-12-08.
- **Size:** three stages, one coder context each, in this worktree and in this order (3.1).
- **Revised** on 2026-12-10 for `.work/naming-tags/owner-decisions-1.md` item 1: the stack.yaml examples are files
  under `contracts/examples/stacks/`, now in the package's paths.
- **Revised** in fix round 1 (2026-12-10) for the round-1 reviews of the plan reviewer, the security engineer, the
  SRE and the AWS, Azure and GCP engineers, and for owner-decisions-1 items 2 to 5: a `scope` label on Google Cloud
  projects (item 2), the providers' real budget cadence (item 3), S3 account regional names (item 4) and an AWS
  `Name` tag (item 5).
- **Revised** in fix round 2 (2026-12-10) for the six round-2 reviews: the FOCUS dataset's lowercase location, the
  S3 and provider checks in names and probes, project lookup bound to the billing account, placeholder failures,
  destroy under an expired record, Azure's pay-as-you-go alert delay, the AWS export granularity, harness account
  pins and literals, AKS and GKE controller tags, billing account IDs, custom role names and Google's own labels.
- **Revised** in fix round 3 (2026-12-10) for the six round-3 reviews: this plan in the path check, helpers'
  `versions.tf`, the Azure tenant pin and the Google harness's real limit, two Azure accounts fixtures, bare file names
  and `bq`'s first-run setup in checks, `plan-check`'s key-set rule without a `goog-` exception, the AWS marking rule,
  and Google Cloud as the usual first budget alert.
- **Revised** in fix round 4 (2026-12-10) for the round-4 reviews of the plan reviewer, the security engineer and the
  GCP engineer: file-level `account_scope` in three test files, HCSEC-2026-64 with a V0 stop condition and a lock
  match, `cleanup-gcp` handling any number of projects per scope, and no new generation for a lost state.
- **Revised** in fix round 5 (2026-12-10) for the round-5 reviews: the lost-state stop names the instance's own cloud,
  V0 and V5 require `(signed by HashiCorp)` on every provider install line, and the token-theft reports are attributed
  to Aikido and SafeDep, not to HCSEC-2026-64.
- **Revised** in fix round 6 (2026-12-10) for the round-6 reviews: the signer check reads only the 12 `- Retrieved`
  lines of `terraform-lock-patch`, V1 is out of it, section 8 names it, and each third-party report has its own claim.

## 1. Goal, requirement IDs, done when

**Goal:** The shared naming module that computes names and the mandatory tags and labels for AWS, Azure and Google
Cloud per sections 3.3 and 3.4 with the per-type limit table and the generation suffix, plus contracts/tenants.yaml,
contracts/cost-policy.yaml, contracts/tag-examples.yaml, and the schemas with examples that later packages fill in,
namely contracts/run.schema.json, contracts/accounts.schema.json and contracts/stack.schema.json

**Requirement IDs:** COST-1, COST-3, COST-5, COST-6, OBS-7, CON-5, PLAT-4

**Done when:**

- D1. terraform test with mocked aws, azurerm and google providers passes in the infra container, with no credentials
  and no state
- D2. tests prove every name and tag value meets sections 3.3 and 3.4 for every site in contracts/sites.yaml, and that
  every row of the per-type limit table holds at its longest case, with an over-long name failing rather than being
  truncated
- D3. tests prove globally unique names differ between two sessions and between two create runs, and are stable within
  one
- D4. tests prove a session expiry comes from the run record and is capped by the cost policy, that expires=idle is
  produced only for bootstrap and baseline classes, and that a missing or malformed input fails
- D5. the description encoding for Google Cloud types without labels round-trips in a test, and so do the section 3.4
  fallbacks for Azure role assignments and role definitions (description), policy assignments (metadata), and Azure
  and Google Cloud budgets and exports (the pc- name)
- D6. every example under contracts/examples validates against its schema, and an invalid example of each fails,
  including a stack.yaml example that declares a no-API step with its check and one with an adopt lookup, and an Azure
  accounts example that requires the tenant ID, subscription ID and the owner's user object ID, and a close run example
  without the session run it closes fails validation
- D7. contracts/cost-policy.yaml names the guardrail per cloud, with Azure accepting an active spending limit while on
  the Free Trial offer
- D8. contracts/cost-policy.yaml holds the idle period of 7 days, a credit treatment of gross for alerting, and net
  budgets adding up to at most 100 dollars, all checked by a test

**Paths this package may change:** `infra/modules/naming/**`, `contracts/tenants.yaml`, `contracts/cost-policy.yaml`,
`contracts/tag-examples.yaml`, `contracts/run.schema.json`, `contracts/examples/runs/**`,
`contracts/accounts.schema.json`, `contracts/examples/accounts/**`, `contracts/stack.schema.json`,
`contracts/examples/stacks/**`, plus this plan, `docs/plans/naming-tags.md`, which is on the branch too. Nothing
else: no make fragment, workflow, README or placeholder.

## 2. Inputs relied on

- **`contracts/sites.yaml`** (address-plan): the 24 site codes under `sites`, and for each `provider` (`az`, `aws`,
  `gcp`, `gh`, `bm`, `mac`), `slot` (0 to 4) and, where present, `region`. Read with `yamldecode`; nothing else in the
  file is used. Its strict subset (address-plan plan 3.2) means every value reads the same in Terraform and Go.
- **Design 3.2:** tenant codes `platform` (shared), `shop`, `stream`, `social`, `bank`.
- **Design 3.3 and 3.4, decisions 0002 and 0003:** the name scheme, the per-type table, the suffix, the seven keys and
  their formats, the 10-tag ceiling, the fallbacks, "only the naming module computes them".
- **Design 2.7, 3.1, 3.7, 3.8 and 3.9, decisions 0008 and 0012:** what `cost-policy.yaml` holds, the session gate's
  per-cloud guardrail, the hourly classes and the idle wipe that read `expires`.
- **Design 2.9, 3.6 and 3.7, decision 0005:** stack classes, `stack.yaml` content, run kinds and IDs, and "session stacks
  take `session_id`, `expires` and `package` from the run record; bootstrap and baseline stacks take their generation
  from the `create` run that builds them".
- **Decision 0011:** the identifiers in `contracts/accounts/{aws,azure,gcp}.yaml`, owned by the identity packages.
- **dev-images:** the `infra` image with Terraform 1.17.3 (`containers/pins.yaml`); `make terraform-init`,
  `terraform-fmt`, `terraform-validate`, `terraform-test`, `terraform-check` and `terraform-lock-patch`
  (`make/terraform.mk`, `containers/scripts/terraform.sh`): a module is any directory with a `*.tf` file outside
  `testdata/`, `test` runs where `tests/*.tftest.hcl` exists, validate and test run with `--network none` on a
  read-only worktree, and every module with `required_providers` commits a lock for darwin_arm64, linux_arm64 and
  linux_amd64. The patch-out procedure of dev-images plan 3.9 for lock files.
- **repo-skeleton:** `make lint` (yamllint `default` with `truthy`, 120 columns, `testdata/` ignored).
- **secret-scanning:** every `git commit` passes `-c core.hooksPath=tools/secret-scan/hooks` (`AGENTS.md`).

## 3. Approach

### 3.1 Stages

| Stage | Delivers | Done-when it proves |
|---|---|---|
| 1 | `schema-check` (a JSON Schema profile checker in Terraform), the three schemas, the examples, the invalid fixtures and their tests | D6 |
| 2 | `rules.yaml`, `tenants.yaml`, `cost-policy.yaml`, the naming module and its provider-free tests | D2, D3, D4, D7, D8, D5 (module side) |
| 3 | `tag-examples.yaml` and its test, the three mocked-provider harnesses with their lock files | D1, D5 (provider side) |

Each stage ends with `make terraform-check` and `make lint` passing, and is one commit (or more) on `wp/naming-tags`.
Stage 2 reads stage 1's `run.schema.json` and `schema-check`; stage 3 reads stage 2's module. If a stage's coder finds
this plan wrong, they stop and report instead of improvising.

### 3.2 Files

| Path | Stage | What |
|---|---|---|
| `infra/modules/naming/versions.tf` | 1 | `terraform { required_version = "1.17.3" }`, no providers |
| `infra/modules/naming/schema-check/{versions,main,outputs}.tf` | 1 | The profile checker (3.4), no providers, no resources |
| `infra/modules/naming/schema-check/tests/profile.tftest.hcl` | 1 | Its tests (3.16) |
| `contracts/run.schema.json`, `accounts.schema.json`, `stack.schema.json` | 1 | 3.5 |
| `contracts/examples/runs/{session,create,destroy,close}.yaml` | 1 | 3.6 |
| `contracts/examples/accounts/{aws,azure,gcp,aws-filled,azure-filled,gcp-filled}.yaml` | 1 | 3.6 |
| `contracts/examples/stacks/{aws0-account,gcp0-account,aws-network}.yaml` | 1 | 3.5 |
| `infra/modules/naming/testdata/invalid/{runs,accounts,stacks}/*.yaml` | 1 | 3.6 |
| `infra/modules/naming/tests/helpers/schemas/{versions,main}.tf` | 1 | Reads every schema, example and fixture and checks each (3.16); `versions.tf` holds `required_version` only, no providers, as in every helper |
| `infra/modules/naming/tests/schemas.tftest.hcl` | 1 | 3.16 |
| `infra/modules/naming/rules.yaml` | 2 | Patterns, components and per-type rules (3.7) |
| `contracts/tenants.yaml`, `contracts/cost-policy.yaml` | 2 | 3.13 |
| `infra/modules/naming/{variables,contracts,run,names,tags,checks,probes,outputs}.tf` | 2 | The module (3.8 to 3.12) |
| `infra/modules/naming/tests/helpers/{all-sites,limits,example-runs}/{versions,main}.tf` | 2 | 3.16 |
| `infra/modules/naming/tests/{names,names-persistent,suffix,tags,inputs,policy,sites,limits,examples}.tftest.hcl` | 2 | 3.16 |
| `contracts/tag-examples.yaml` | 3 | 3.14 |
| `infra/modules/naming/tests/helpers/tag-examples/{versions,main}.tf`, `tests/tag-examples.tftest.hcl` | 3 | 3.16 |
| `infra/modules/naming/harness/{aws,azure,gcp}/{versions,main}.tf`, `.terraform.lock.hcl`, `tests/mocked.tftest.hcl` | 3 | 3.15 |

Every directory above that holds a `.tf` file is a module to `terraform.sh`, so each is initialised, validated and
formatted; only the naming module, `schema-check` and the three harnesses hold tests. Helpers sit under
`tests/helpers/`, outside `testdata/`, so they are validated too.

### 3.3 Rules for every file

- **Terraform:** `required_version = "1.17.3"` (exact, the image's version) in each module's `versions.tf`. Only the
  harnesses declare providers. No resources outside the harnesses, no data sources, no `terraform_remote_state`.
  `terraform fmt` clean. Every expression that reads an input or a contract is total: it uses `try()` or `can()` so a
  bad value becomes an entry in the module's `errors`, never an evaluation error. Contract paths are built from
  `path.module` (`${path.module}/../../../contracts` in the naming module; six `..` from a helper).
- **YAML contracts and examples:** block mappings and block sequences only; plain or double-quoted scalars; no anchors,
  aliases, tags, flow collections, multi-line scalars or `---`. Every string that YAML 1.1 or 1.2 could read as another
  type is double-quoted: timestamps, identifiers made of digits, `"On"`, version-like strings, and strings that start
  with `-` or hold `[`, `]`, `{`, `}`, `: ` or ` #`. No backslash anywhere, so no escapes. A two-line header comment
  says what the file is and which design sections define it. yamllint passes.
- **Regular expressions** (in schemas and `rules.yaml`): the common subset of RE2 (Terraform, Go) and ECMA-262 (JSON
  Schema): `^ $ [ ] ( ) | ? * + {m,n}`, character classes and literals only; no backslash, no lookaround, no
  backreference; anchored with `^` and `$`, since both engines search unanchored.
- **No secrets or personal data** anywhere: example identifiers are the providers' documentation forms (AWS
  `123456789012`, GUIDs of repeated digits, Google Cloud `012345-567890-ABCDEF`).

### 3.4 The JSON Schema profile and `schema-check`

**Decision:** the schemas are JSON Schema draft 2020-12 [J1], restricted to a profile that a Terraform module can check
without recursion; `schema-check` checks a document against a schema of this profile and also refuses any schema outside
it. **Why:** the package may change only Terraform and contracts, the `infra` image has no JSON Schema validator, and
Terraform has no recursion. A closed profile also lets the Go consumers implement the same small subset with the
standard library and get the same answers. **Alternatives:** a validator in the image or a Go tool (outside this
package's paths); hand-written Terraform rules per contract (two sources of truth that drift).

**The profile:**

| Where | Allowed keywords |
|---|---|
| Root only | `$schema` (exactly `https://json-schema.org/draft/2020-12/schema`), `$id` |
| Every node | `type` (required; one of `object`, `array`, `string`, `integer`, `boolean`), `title`, `description`, `$comment` |
| `object` | `properties`, `required`, `additionalProperties` (required: `false`, or a node, which then needs `propertyNames` with a `pattern`), `propertyNames`, `minProperties`, `allOf` (conditionals only) |
| `array` | `items` (a node), `minItems`, `maxItems`, `uniqueItems` (`true`) |
| `string` | `pattern`, `enum`, `const`, `minLength`, `maxLength` |
| `integer` | `minimum`, `maximum`, `enum`, `const` |
| `boolean` | `const` |
| A conditional (an `allOf` item) | `if` = `{"properties": {<k>: {"const": <v>}, …}, "required": [<k>, …]}` with every const key listed in `required`; `then` and `else` may hold `required`, `not` = `{"anyOf": [{"required": [<k>]}, …]}`, and `properties`. An entry of those `properties` holds only `const`, `enum` or `pattern`; or `items` or `additionalProperties`, each holding either only `pattern` or `enum`, or only `properties` whose entries hold only `const`, `enum` or `pattern` |

A schema's *nodes* are its root and everything reached through `properties`, `items` and `additionalProperties`;
the parts of a conditional follow their own row, so they carry no `type`. Documents and schemas nest at most four
levels below the root.

**Semantics and the error strings.** `<p>` is the node's JSON Pointer: it starts as the empty string and gains
`/<key>` or `/<index>` (from 0) per level, so a root property is `/owner` and an array item `/sites/0`. In an error
string, a pointer that is still empty, the root's, is written `(root)`. A `<schema pointer>` is built the same way over
the schema document: `oneOf` at the schema's root gives `schema (root) oneOf`, and under `properties.a` it gives
`schema /properties/a oneOf`.

| Check | Error |
|---|---|
| The value's kind isn't `type` (`integer` is a number with no fraction; `null` matches no type) | `<p> type`; nothing else is checked at or under that node |
| A `required` property is missing | `<p> required <k>` |
| A property not in `properties` under `additionalProperties: false` | `<p>/<k> additionalProperties`; not descended |
| A key of a map object fails `propertyNames` | `<p>/<k> propertyNames`; not descended |
| `minProperties`, `pattern`, `enum`, `const`, `minLength`, `maxLength`, `minimum`, `maximum`, `minItems`, `maxItems`, `uniqueItems` fails | `<p> <keyword>` |
| A conditional's `if` holds (every const matches; `enum` and `const` compare `jsonencode` text) | its `then` applies, else its `else` |
| In `then` or `else`: `required` | `<p> required <k>` |
| In `then` or `else`: `not` | `<p> not <k>` for each listed property present |
| In `then` or `else`: `properties` | `<p>/<k> <keyword>`; through `items` or `additionalProperties`, `<p>/<k>/<i> <keyword>` (`<i>` an index or a map key), or `<p>/<k>/<i>/<k2> <keyword>` through their `properties`; skipped where a value is absent or of the wrong kind |
| A node deeper than four levels | `<p> depth` |
| A schema nested deeper than four levels | `schema <schema pointer> depth` |
| A schema keyword or value outside the profile | `schema <schema pointer> <keyword>` |

`errors` is the list of these strings, de-duplicated and sorted in byte order; `valid` is `length(errors) == 0`.

**Implementation (stage 1):** inputs `schema` and `document`, both `type = any`; outputs `errors` and `valid`. The
document is flattened level by level, unrolled to depth 4: each node records its pointer, its schema path (properties
by name; array items and map values as `*`), its kind and its value. Kind comes from the first character of its JSON
text, and children come from iterating a container:

```hcl
kinds    = { "{" = "object", "[" = "array", "\"" = "string", "t" = "boolean", "f" = "boolean", "n" = "null" }
kind     = lookup(local.kinds, substr(jsonencode(value), 0, 1), "number")
children = try({ for key, child in value : tostring(key) => child }, {})
```

The schema is flattened the same way into a map from schema path to node, and each document node is checked against
its node. A level's children are only taken from nodes that passed their `type` check and were allowed by their
parent. Mixed-type collections are kept as objects (never converted to maps), and module `for_each` iterates key sets,
because `for_each` can't take a map whose values differ in type.

### 3.5 The three schemas

Each schema has `$schema`, `$id` = `https://github.com/andreibadescu/polycloud/blob/main/contracts/<file>`, a `title`, a
`description` naming its design sections and "Polycloud JSON Schema profile (docs/plans/naming-tags.md 3.4)", and every
object closed (`additionalProperties: false`, or a node for maps). The patterns, by the names the tables below use:

```text
TS             ^20[0-9]{2}-(0[1-9]|1[0-2])-(0[1-9]|[12][0-9]|3[01])T([01][0-9]|2[0-3]):[0-5][0-9]:[0-5][0-9]Z$
TSM            ^20[0-9]{2}-(0[1-9]|1[0-2])-(0[1-9]|[12][0-9]|3[01])T([01][0-9]|2[0-3]):[0-5][0-9]:00Z$
ANY_ID         ^[rs]-20[0-9]{2}(0[1-9]|1[0-2])(0[1-9]|[12][0-9]|3[01])-(0[1-9]|[1-9][0-9])$
SESSION_ID     ^s-20[0-9]{2}(0[1-9]|1[0-2])(0[1-9]|[12][0-9]|3[01])-(0[1-9]|[1-9][0-9])$
RUN_ID         ^r-20[0-9]{2}(0[1-9]|1[0-2])(0[1-9]|[12][0-9]|3[01])-(0[1-9]|[1-9][0-9])$
TOKEN          ^[a-z][a-z0-9]*(-[a-z0-9]+)*$
SITE           ^(az|aws|gcp|gh|bm|mac)[0-4]$
INSTANCE       ^(az|aws|gcp|gh|bm|mac)[0-4]-[a-z][a-z0-9]*(-[a-z0-9]+)*$
ACCOUNT_ID     ^$|^[0-9]{12}$
GUID_OR_EMPTY  ^$|^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$
BILLING_ID     ^$|^[0-9A-Z]{6}-[0-9A-Z]{6}-[0-9A-Z]{6}$
DEPENDS        ^(aws|azure|gcp|github|baremetal|macbook)/[a-z][a-z0-9]*(-[a-z0-9]+)*$
ADOPT_VAR      ^adopt_[a-z0-9]+(_[a-z0-9]+)*$
RESOURCE       ^[a-z][a-z0-9_]*[.][a-z][a-z0-9_]*$
ARG            ^([^{}/@]|[{][{](account_id|tenant_id|subscription_id|billing_account_id|billing_account_id_underscored|persist_project|lab_project|region)[}][}])+$
```

ARG is one line in the schema; it allows no `/`, `@`, `{` or `}` except in the eight placeholders (3.5, stack schema).

**`contracts/run.schema.json`** (the record at `evidence/runs/<run-id>/run.yaml`, design 3.7):

| Property | Rule | Required |
|---|---|---|
| `version` | integer, `const` 1 | yes |
| `id` | ANY_ID | yes |
| `kind` | enum `session`, `create`, `destroy`, `close` | yes |
| `started_at` | TS | yes |
| `ended_at` | TS | no |
| `clouds` | array of enum `aws`, `azure`, `gcp`; `minItems` 1; `uniqueItems`. A session at `bm` or `mac` sites only has none | create, destroy |
| `sites` | array of SITE; `minItems` 1; `uniqueItems` | session |
| `planned_end`, `expires_at` | TSM | session |
| `closes` | SESSION_ID: the session run this close run closes | close |
| `instances` | map, `minProperties` 1, keys INSTANCE (`<site>-<stack>`), values objects of `class` (enum `bootstrap`, `baseline`, `session`), `package` (TOKEN, `maxLength` 63) and `generation` (ANY_ID), all three required | session, create |
| `timings` | map, keys TOKEN, values integer `minimum` 0 (seconds per phase, CON-4) | no |
| `checks` | map, keys TOKEN (a step's name, such as `export-check` or `activate-tags`), values enum `pending`, `passed`, `failed`: where a run's checks stand (design 3.9: `export-check` "reports in the run record"). No free text, because evidence is public | no |

Conditionals on `kind`:

- `session` requires `planned_end`, `expires_at`, `sites`, `instances`; gives `id` the pattern SESSION_ID; gives every
  `instances` value's `class` the `const` `session`; and `not` `closes`.
- `create` requires `clouds`, `instances`; gives `id` RUN_ID; gives every `instances` value's `class` the `enum`
  `bootstrap`, `baseline`; and `not` `planned_end`, `expires_at`, `sites`, `closes`, `checks`.
- `destroy` requires `clouds`; gives `id` RUN_ID; and `not` `planned_end`, `expires_at`, `sites`, `closes`,
  `instances`, `checks`.
- `close` requires `closes`; gives `id` RUN_ID; and `not` `planned_end`, `expires_at`, `sites`, `instances`.

Why `instances`: it lets every stack find its own package, class and generation in the record (design 3.6), lets the
deploy container know which state directories to mount, and gives persistent stacks a stable generation (3.9). The
class conditionals mean a record that would mount state its kind may not apply fails the schema, which the run
tooling checks before it starts the deploy container (3.17).

**`contracts/accounts.schema.json`** (the files `contracts/accounts/{aws,azure,gcp}.yaml`, decision 0011): `version`
(integer `const` 1, required), `provider` (enum `aws`, `azure`, `gcp`, required), `account_id` (ACCOUNT_ID: twelve
digits, as AWS gives an account ID [W1]), `tenant_id`, `subscription_id`, `owner_object_id` (GUID_OR_EMPTY),
`billing_account_id` (BILLING_ID: Google defines it as an 18-character alphanumeric value, such as
`010101-F0FFF0-10XX01` [G7][G4]). Conditionals on `provider`: `aws` requires
`account_id` and `not` the other four; `azure` requires `tenant_id`, `subscription_id`, `owner_object_id` and `not`
`account_id`, `billing_account_id`; `gcp` requires `billing_account_id` and `not` the other four. An empty string is
"not filled in yet": the identity packages' plans refuse to run while a value is empty (design 3.6).

**`contracts/stack.schema.json`** (each `infra/<provider>/<stack>/stack.yaml`, design 3.6):

| Property | Rule | Required |
|---|---|---|
| `version` | integer `const` 1 | yes |
| `class` | enum `bootstrap`, `baseline`, `session` | yes |
| `provider` | enum `aws`, `azure`, `gcp`, `github`, `baremetal`, `macbook` (the directory names of design 3.1) | yes |
| `package` | TOKEN, `maxLength` 63: the work package whose code owns the stack, the value of its `package` tag | yes |
| `sites` | array of SITE, `minItems` 1, `uniqueItems` | yes |
| `sign_in` | enum `aws-root`, `aws-baseline`, `aws-deploy`, `azure-owner`, `gcp-owner`, `gcp-deploy`, `github-owner`, `none` (design 2.8's chain) | yes |
| `depends_on` | array of DEPENDS (`<provider>/<stack>`), `uniqueItems` | no |
| `no_api_steps` | array of objects: `id` TOKEN, `item` integer 1–10 (the design 2.12 item), `position` enum `before`/`after`, `description` string 1–200 characters, and the check as `cli` (enum `aws`, `az`, `gcloud`, `bq`, `gh`) with `args` (array of ARG strings, `minItems` 1, `maxItems` 32); all six required | no |
| `adopt_lookups` | array of objects: `variable` ADOPT_VAR, `resource` RESOURCE, `per_region` boolean, `cli`, `args` as above; all five required | no |

Conditionals:

- On `provider`: `aws` gives `sites` items `^aws[0-4]$` and the `cli` of every `no_api_steps` and `adopt_lookups`
  item the `enum` `aws`; `azure` gives `sign_in` the `const` `azure-owner`, `^az[0-4]$` and `cli` `az`; `gcp` gives
  `^gcp[0-4]$` and `cli` `gcloud` or `bq`; `github` gives `sign_in` `github-owner`, `^gh0$` and `cli` `gh`;
  `baremetal` gives `sign_in` `none`, `^bm[1-4]$`, and `not` `no_api_steps`, `adopt_lookups`; `macbook` likewise with
  `^mac[1-4]$`.
- On `provider` and `class` together, the sign-in of design 2.8, as a `const`: `aws` with `bootstrap` gives
  `aws-root`, with `baseline` `aws-baseline`, with `session` `aws-deploy`; `gcp` with `bootstrap` or `baseline` gives
  `gcp-owner`, with `session` `gcp-deploy`. So no session or baseline stack can declare AWS root, and no session stack
  the Google Cloud owner (decision 0011).
- On `class`: `bootstrap` and `baseline` each give `sites` items `^[a-z]{2,3}0$`, because persistent resources live
  only at slot 0 (design 2.9, 3.6). Session stacks may use slot 0 too: Google Cloud's global VPC is named by `gcp0`
  (design 3.5).

**Checks and lookups.** `lab-lifecycle` runs `cli` with `args` as argv, with no shell, after replacing each
placeholder: `{{account_id}}`, `{{tenant_id}}`, `{{subscription_id}}` and `{{billing_account_id}}` from
`contracts/accounts/<provider>.yaml`; `{{billing_account_id_underscored}}`, the last with `-` replaced by `_`, as
Google writes it in the FOCUS dataset's name `gcp_billing_immutable_<billing account>_<location>` [G5];
`{{persist_project}}` and `{{lab_project}}`, the IDs of the active Google Cloud projects, resolved by the project rule
of 3.11 (linked to the pinned billing account, labelled `project=polycloud` and the matching `scope`, exactly one per
scope); and `{{region}}`, for a `per_region` lookup, which `lab-lifecycle` runs once per enabled region, building the
JSON map from region to output. A placeholder is never replaced by an empty string: the run stops, before running the
command, when a placeholder has no value for the stack's provider (such as `{{tenant_id}}` in an `aws` stack), doesn't
apply to that kind of entry (`{{region}}` outside a `per_region` lookup), resolves to an empty value, or, for the
project placeholders, matches no project or more than one. An empty value would otherwise make the CLI fall back to
its default account, subscription or project. `lab-lifecycle` runs every check and lookup in an empty working
directory with standard input closed, and `bq` with `BIGQUERYRC` set to an empty file, so `bq`'s first-run setup can't
prompt or print into a lookup's output (section 9 item 13). A check passes when it exits 0. A lookup's standard output is the ID to
adopt; empty output means there is nothing to adopt (design 3.6).

What the schema limits, and what it doesn't: it fixes the program to one of five CLIs of the stack's own provider,
passes argv with no shell, and keeps `/`, `@`, `{` and `}` out of arguments, so `file://`, `fileb://`, a leading `@`
and paths with a `/` can't be written. A bare file name still passes ARG, and the CLI resolves it against its working
directory (for example gcloud's `--flags-file=<file>`, which can set any flag, or `gh api --input <file>`). It doesn't
make a command read-only, and it can't stop arguments that pick another
identity or endpoint (`--profile`, `--account`, `--impersonate-service-account`, `--endpoint-url`, `az rest`), or
subcommands that install or configure code (`extension`, `alias`, `configure`, `config`, `components`). Those rules
go to `lab-lifecycle` (3.17, section 9 item 13).

**Stack examples** (`contracts/examples/stacks/`), each with `version: 1`, lists as block sequences, and every
argument that starts with `-` or holds `[` or `:` double-quoted (3.3):

1. `aws0-account.yaml`, a baseline stack: `class: baseline`, `provider: aws`, `package: aws-account`, `sites: [aws0]`,
   `sign_in: aws-baseline`, `depends_on: [aws/bootstrap]`, one no-API step (`id: cost-explorer`, `item: 5`,
   `position: before`, a description, `cli: aws`, `args: [ce, list-cost-allocation-tags, --max-results, "1"]`; this
   command only illustrates the schema: AWS doesn't document it as failing until Cost Explorer is on, so `aws-account`
   chooses the real one-call check and proves in its cloud proof that the first build pauses for it), and one
   adopt lookup (`variable: adopt_anomaly_monitor_arn`, `resource: aws_ce_anomaly_monitor.services`,
   `per_region: false`, `cli: aws`, `args: [ce, get-anomaly-monitors, --query,
   "AnomalyMonitors[?MonitorType=='DIMENSIONAL' && MonitorDimension=='SERVICE'].MonitorArn", --output, text]`). The
   query selects the AWS services monitor (design 2.7) and prints nothing when there is none.
2. `gcp0-account.yaml`, a baseline stack: `class: baseline`, `provider: gcp`, `package: gcp-account`, `sites: [gcp0]`,
   `sign_in: gcp-owner`, `depends_on: [gcp/bootstrap]`, one no-API step (`id: billing-exports`, `item: 6`,
   `position: after`, a description, `cli: bq`, `args: [show, --format=none,
   "{{persist_project}}:gcp_billing_immutable_{{billing_account_id_underscored}}_us"]`). `bq show` exits non-zero
   while the FOCUS linked dataset is missing (design 2.3). Google writes the dataset name with the billing account's
   letters in uppercase and the export location in lowercase, as in its example
   `gcp_billing_immutable_010101_F0FFF0_61C528_us` [G5], and BigQuery dataset names are case-sensitive; `us` stands for
   the location `gcp-account` chooses for the export.
3. `aws-network.yaml`, a session stack: `class: session`, `provider: aws`, `package: aws-network`,
   `sites: [aws1, aws2]`, `sign_in: aws-deploy`, `depends_on: [aws/account]`.

### 3.6 Examples and invalid fixtures

**Valid run examples** (`contracts/examples/runs/`):

| File | Content |
|---|---|
| `session.yaml` | `id: s-20261215-01`, `kind: session`, `started_at: "2026-12-15T18:00:00Z"`, `ended_at: "2026-12-15T22:41:07Z"`, `planned_end: "2026-12-15T23:00:00Z"`, `expires_at: "2026-12-16T02:00:00Z"`, `clouds: [aws, gcp]`, `sites: [aws1, gcp1]`, `instances` `aws1-network` (session, `aws-network`) and `gcp1-network` (session, `gcp-network`), both with generation `s-20261215-01`, `timings` `create: 1260`, `destroy: 840`, `leftover-check: 95`, `checks` `activate-tags: passed`, `export-check: pending` |
| `create.yaml` | `id: r-20261212-01`, `kind: create`, `started_at: "2026-12-12T09:00:00Z"`, `clouds: [aws]`, `instances` `gh0-repository` (bootstrap, `github-settings`, `r-20261210-01`), `aws0-bootstrap` (bootstrap, `aws-identity`, `r-20261210-01`), `aws0-account` (baseline, `aws-account`, `r-20261212-01`) |
| `destroy.yaml` | `id: r-20261220-01`, `kind: destroy`, `started_at: "2026-12-20T08:00:00Z"`, `ended_at: "2026-12-20T08:31:12Z"`, `clouds: [aws, azure, gcp]` |
| `close.yaml` | `id: r-20261216-01`, `kind: close`, `started_at: "2026-12-16T10:00:00Z"`, `clouds: [aws, gcp]`, `closes: s-20261215-01`, `checks` `export-check: passed` |

(Lists are written as block sequences in the files; the brackets above are shorthand.) All carry `version: 1`.

**Valid accounts examples** (`contracts/examples/accounts/`): `aws.yaml`, `azure.yaml`, `gcp.yaml` with every
identifier of their provider present and empty (`""`), which is the state before sign-up (design 3.1, "an empty
example"); and `aws-filled.yaml` (`account_id: "123456789012"`), `azure-filled.yaml` (`tenant_id`
`"11111111-1111-1111-1111-111111111111"`, `subscription_id` `"22222222-2222-2222-2222-222222222222"`,
`owner_object_id` `"33333333-3333-3333-3333-333333333333"`), `gcp-filled.yaml` (`"012345-567890-ABCDEF"`).

**Invalid fixtures** (`infra/modules/naming/testdata/invalid/<kind>/<name>.yaml`), each a copy of a valid example with
the changes listed, and the exact `errors` it must give:

| Fixture | From, change | Errors |
|---|---|---|
| `runs/close-without-closes` | `close.yaml`, `closes` removed | `(root) required closes` |
| `runs/session-without-expiry` | `session.yaml`, `expires_at` removed | `(root) required expires_at` |
| `runs/create-with-planned-end` | `create.yaml`, `planned_end: "2026-12-12T17:00:00Z"` added | `(root) not planned_end` |
| `runs/session-with-run-id` | `session.yaml`, `id: r-20261215-01` | `/id pattern` |
| `runs/bad-timestamp` | `session.yaml`, `started_at: "2026-12-15 18:00:00"` | `/started_at pattern` |
| `runs/unknown-key` | `session.yaml`, `owner: someone` added | `/owner additionalProperties` |
| `runs/bad-class` | `session.yaml`, `aws1-network`'s `class: persistent` | `/instances/aws1-network/class const`, `/instances/aws1-network/class enum` |
| `runs/destroy-with-instances` | `destroy.yaml`, `instances` with `aws0-account` (baseline, `aws-account`, `r-20261212-01`) added | `(root) not instances` |
| `runs/string-version` | `session.yaml`, `version: "1"` | `/version type` |
| `runs/session-with-baseline-instance` | `session.yaml`, `aws1-network`'s `class: baseline` | `/instances/aws1-network/class const` |
| `runs/create-with-session-instance` | `create.yaml`, `aws0-account`'s `class: session` | `/instances/aws0-account/class enum` |
| `runs/unknown-check-status` | `close.yaml`, `checks` `export-check: done` | `/checks/export-check enum` |
| `accounts/azure-without-owner` | `azure.yaml`, `owner_object_id` removed | `(root) required owner_object_id` |
| `accounts/azure-without-tenant` | `azure.yaml`, `tenant_id` removed | `(root) required tenant_id` |
| `accounts/azure-without-subscription` | `azure.yaml`, `subscription_id` removed | `(root) required subscription_id` |
| `accounts/aws-unquoted-id` | `aws-filled.yaml`, `account_id: 123456789012` unquoted | `/account_id type` |
| `accounts/aws-with-tenant` | `aws.yaml`, `tenant_id: ""` added | `(root) not tenant_id` |
| `accounts/gcp-bad-billing` | `gcp.yaml`, `billing_account_id: "0123456789AB"` | `/billing_account_id pattern` |
| `accounts/unknown-provider` | `aws.yaml`, `provider: oci` | `/provider enum` |
| `stacks/step-without-check` | `aws0-account.yaml`, `cli` and `args` removed from the no-API step | `/no_api_steps/0 required args`, `/no_api_steps/0 required cli` |
| `stacks/adopt-bad-variable` | `aws0-account.yaml`, the lookup's `variable: monitor_arn` | `/adopt_lookups/0/variable pattern` |
| `stacks/wrong-sign-in` | `aws-network.yaml`, `provider: azure`, `sites: [az1]` | `/sign_in const` |
| `stacks/baseline-on-region-site` | `aws0-account.yaml`, `sites: [aws1]` | `/sites/0 pattern` |
| `stacks/bad-cli` | `aws0-account.yaml`, the step's `cli: sh` | `/no_api_steps/0/cli enum` |
| `stacks/bad-position` | `aws0-account.yaml`, the step's `position: during` | `/no_api_steps/0/position enum` |
| `stacks/unknown-key` | `aws0-account.yaml`, `region: us-east-1` added | `/region additionalProperties` |
| `stacks/session-with-root` | `aws-network.yaml`, `sign_in: aws-root` | `/sign_in const` |
| `stacks/baseline-with-root` | `aws0-account.yaml`, `sign_in: aws-root` | `/sign_in const` |
| `stacks/gcp-session-as-owner` | `gcp0-account.yaml`, `class: session` (keeping `sign_in: gcp-owner`) | `/sign_in const` |
| `stacks/cli-not-of-provider` | `aws0-account.yaml`, the step's `cli: gh` | `/no_api_steps/0/cli enum` |
| `stacks/unknown-placeholder` | `aws0-account.yaml`, the step's second argument `{{project}}` | `/no_api_steps/0/args/1 pattern` |
| `stacks/macbook-with-lookup` | `aws-network.yaml`, `provider: macbook`, `sites: [mac1]`, `sign_in: none`, and `aws0-account.yaml`'s `adopt_lookups` added | `(root) not adopt_lookups` |

If a fixture's errors differ from this table when coded, the coder stops and reports rather than editing the
expectation: the difference means the checker or a schema doesn't match this plan.

### 3.7 `infra/modules/naming/rules.yaml`

**Decision:** the naming data (patterns, the component list and the per-type rules) is one YAML file next to the
module, read by the module and, later, by `plan-check`. **Why:** `plan-check` must refuse "a name outside the scheme or
its type's limit" on real plans (design 6), and one file read by both can't drift. Adding a component or a type is a
one-line fast-path change to this file.

**`patterns`, `tag_keys` and `description_prefix`,** exactly:

```yaml
patterns:
  tag_value: "^[a-z]([-a-z0-9]*[a-z0-9])?$"
  session_id: "^s-20[0-9]{2}(0[1-9]|1[0-2])(0[1-9]|[12][0-9]|3[01])-(0[1-9]|[1-9][0-9])$"
  run_id: "^r-20[0-9]{2}(0[1-9]|1[0-2])(0[1-9]|[12][0-9]|3[01])-(0[1-9]|[1-9][0-9])$"
  expires: "^utc-20[0-9]{2}(0[1-9]|1[0-2])(0[1-9]|[12][0-9]|3[01])-([01][0-9]|2[0-3])[0-5][0-9]$"
  token: "^[a-z][a-z0-9]*(-[a-z0-9]+)*$"
  component: "^[a-z][a-z0-9]{0,11}$"
  qualifier: "^(z[1-3]|0[1-9]|[1-9][0-9]|[a-z][a-z0-9]{0,9})$"
  index: "^(0[1-9]|[1-9][0-9])$"
  suffix: "^[0-9a-z]{4}$"
tag_keys: [project, session, site, tenant, package, stack, expires]
description_prefix: "polycloud: "
extra_keys:
  Name: aws
  scope: google_project
scopes: [persist, lab]
```

(`tag_keys` and `scopes` are block sequences in the file.) `extra_keys` are the two keys added to some entries'
tags only (3.11): `Name` on the entries of `aws_` types (owner-decisions-1 item 5), and `scope` on `google_project`
entries, whose value is one of `scopes` (item 2). `tag_value` is every tag value's form [S3], with `limits.tag_value`;
`token` is the form of stack names and `package`; `qualifier` is a zone, an index from 01 to 99, or a purpose of up to
10 characters. The description pattern is built from these, never written out, so no line passes yamllint's 120
columns: `^` + `description_prefix` + the `tag_keys`, in order, each as `<key>=([a-z0-9-]+)`, joined by single spaces,
+ `$`. Date validity beyond the patterns (no 30 February) is checked by building the RFC 3339 timestamp and requiring
`can(formatdate("YYYY", ts))` [T5].

**`limits`:** `tag_value: 63`, `stack: 24`, `lab_tags: 10`. Why 24 for stack names: it keeps `<site>-<stack>` and the
budget and export names far inside every limit (3.10), and the design's stack names are single words.

**`components`** (closed list, each 1–12 characters, none equal to a tenant code): `acr`, `aks`, `alerts`, `anomaly`,
`backup`, `baseline`, `bastion`, `billing`, `bucket`, `budget`, `cache`, `cleanup`, `controlplane`, `costread`,
`data`, `db`, `deploy`, `disk`, `dns`, `egress`, `eks`, `endpoint`, `export`, `exports`, `firewall`, `focus`,
`github`, `gke`, `igw`, `index`, `ingress`, `kv`, `lab`, `lb`, `locations`, `logs`, `metrics`, `monitoring`, `nat`,
`nodes`, `nsg`, `owner`, `peering`, `persist`, `policy`, `queue`, `registry`, `router`, `routes`, `sg`, `spot`,
`subnet`, `system`, `tags`, `tg`, `topic`, `tunnel`, `user`, `view`, `vm`, `vnet`, `vpc` (62). They cover this
increment's stacks (`owner`, `persist`, `lab`, `system` are design examples) and the next network and cluster
increments; `controlplane` (12) and `monitoring` (10) also give the tests their longest cases.

**`types`:** a type is a Terraform resource type, or `generic`. Fields: `form`, `min` (default 1), `max`, `global`
(default false), `node_resource_group_max` (AKS only), `forbidden` (substrings the provider refuses anywhere in the
name; default none). The provider is the type's prefix: `aws_` needs an `aws` site, `azurerm_` an `az` site, `google_`
a `gcp` site; `generic` fits any site, including `gh`, `bm` and `mac`. A prefixed type not listed uses `defaults`
(`form: hyphen`, `max: 32`, the design's default [S18]), which isn't global: so a package that brings in another
globally unique type (for example PostgreSQL Flexible Server, Cosmos DB, Service Bus or Event Hubs namespaces, all
global in [A1]) first adds its row with `global: true` through the fast path, and so does a package that brings in a
type whose characters or limits differ from `defaults` (3.17, section 9 item 11).

| Type | Form | Length | Global | Forbidden | Source |
|---|---|---|---|---|---|
| `generic` | hyphen | 1–32 | | | design 3.3 default [S18] |
| `aws_lb`, `aws_lb_target_group` | hyphen | 1–32 | | | [S18] |
| `aws_iam_role`, `aws_iam_user` | hyphen | 1–64 | | | [S31] |
| `aws_s3_bucket` | s3-account-regional | 3–63 | yes | | [S31], [W2]: the account regional namespace (owner-decisions-1 item 4) |
| `azurerm_storage_account` | alnum | 3–24 | yes | | [S2] |
| `azurerm_key_vault` | hyphen | 3–24 | yes | | [S2][S19] |
| `azurerm_container_registry` | alnum | 5–50 | yes | | [A1] (design 3.3 lists registries as globally unique) |
| `azurerm_resource_group` | resource-group | 1–90 | | | [S32] |
| `azurerm_kubernetes_cluster` | hyphen | 1–63, `node_resource_group_max: 80` | | | [S32] |
| `azurerm_kubernetes_cluster_node_pool` | node-pool | 1–12 | | | [S32] |
| `azurerm_consumption_budget_subscription` | fallback | 1–63 | | | [A1] |
| `azurerm_subscription_cost_management_export` | fallback | 3–64 | | | Unofficial: Microsoft publishes no rule; community modules validate `^[a-zA-Z0-9-]{3,64}$` [A6]; section 9 item 4 |
| `google_container_cluster` | hyphen | 1–40 | | | [S17] |
| `google_project` | hyphen | 6–30 | yes | `google`, `ssl`, `null`, `undefined` | [S19], [G6] |
| `google_service_account` | hyphen | 6–30 | | | [S33] |
| `google_project_iam_custom_role` | alnum | 3–64 | yes | | [G8]: role IDs take letters, digits, `_` and `.`, no `-`; a deleted ID stays reserved in its project for 7 to 37 days, so it gets the suffix, as Key Vault does (design 2.8's custom project roles) |
| `google_storage_bucket` | hyphen | 3–63 | yes | `google` | [G2] |
| `google_bigquery_dataset` | alnum | 1–1024 | | | [G3]: no hyphens allowed |
| `google_billing_budget` | fallback | 1–60 | | | [G1] (`display_name`) |

### 3.8 The naming module: inputs and outputs

**Inputs** (`variables.tf`):

| Variable | Type, default | Meaning |
|---|---|---|
| `run_record` | `any`, `null` | The decoded run record. A stack passes `yamldecode(file(var.run_record_path))` |
| `site` | `string`, `null` | The instance's site code |
| `stack` | `string`, `null` | The stack's name (its directory); the instance is `<site>-<stack>` |
| `account_scope` | `string`, `""` | The pinned account identifier of the site's provider (AWS account ID, Azure subscription ID, Google Cloud billing account ID), from `contracts/accounts/<provider>.yaml`; needed only for globally unique names, and for `aws_s3_bucket` it must be the 12-digit AWS account ID, which the name then contains (3.10) |
| `names` | `map(object({ type = string, component = optional(string), tenant = optional(string), qualifier = optional(string) }))`, `{}` | The names the stack needs, keyed by a local key matching `^[a-z][a-z0-9_]*$` |
| `probes` | `object({ tags = optional(list(object({ key = string, value = string })), []), names = optional(list(object({ type = string, name = string })), []), descriptions = optional(list(string), []), metadata = optional(list(string), []) })`, `{}` | Values to check without failing, for the contract tests (3.12) |

`null` defaults make a missing input an entry in `errors`, so a test can show that it fails (D4); a stack always sets
`run_record`, `site` and `stack`.

**Outputs** (`outputs.tf`):

| Output | Value |
|---|---|
| `names` | key → name. Its `precondition` is `length(local.errors) == 0`, with `error_message` `naming: <n> problems: <errors joined by "; ">`. This is the module's one failing check: Terraform evaluates every output in a plan, so the plan fails whatever the stack references [T3] |
| `tags` | key → the seven tags, with that entry's tenant, plus `Name` for an `aws_` entry and `scope` for a `google_project` entry (3.11) |
| `tags_by_tenant` | tenant code → the seven tags, for resources without a `names` entry |
| `controller_tags` | key → the seven tags with `stack = k8s-<name>`, for entries of type `aws_eks_cluster`, `azurerm_kubernetes_cluster` and `google_container_cluster`; never `Name`, since controllers name their own resources |
| `description_by_tenant` | tenant → the description encoding (3.11) |
| `metadata_by_tenant` | tenant → `jsonencode` of the seven pairs (3.11) |
| `session`, `expires`, `generation`, `package`, `class`, `stack_tag` | the values the tags use; every persistent stack outputs `generation` (3.9) |
| `errors` | the sorted list of problems (empty when valid), for diagnostics |
| `cost_policy` | `contracts/cost-policy.yaml`, decoded |
| `tenants` | the tenant codes |
| `probe_results` | `{ tags, names, descriptions, metadata }`, each a list of booleans in input order |

Every output value is computed with `try()`, so a bad input yields only the precondition's error.

### 3.9 Run record rules and expiry

`run.tf` checks the record with `module "run_record_schema" { source = "./schema-check" }` against
`contracts/run.schema.json` (each error prefixed `run_record `), then:

1. The instance `<site>-<stack>` must be in `run_record.instances`; its `class`, `package` and `generation` are used.
2. `kind` `session` allows only class `session`; `kind` `create` allows only `bootstrap` and `baseline`; `destroy` and
   `close` apply nothing, so the module refuses them.
3. Class `bootstrap` or `baseline` needs a slot-0 site (design 2.9, 3.6).
4. Class `session`: `site` must be in `run_record.sites`; if the site's provider is `aws`, `az` or `gcp`, `aws`,
   `azure` or `gcp` must be in `clouds`; `generation` must equal `id`. Then
   `started_at < planned_end <= expires_at <= min(planned_end + expiry_margin_hours, started_at + expiry_cap_hours)`,
   with both hours from `cost-policy.yaml` (`timecmp`, `timeadd` [T6]). So a planned end later than
   `started_at + expiry_cap_hours` fails, rather than letting resources expire mid-session and the hourly cleanup
   delete them as a missed teardown. Tags: `session = id`, `expires = formatdate("'utc-'YYYYMMDD'-'hhmm",
   expires_at)` [T5].
5. Class `bootstrap` or `baseline`: `generation` must match `patterns.run_id`, be a valid date, and be no later than
   `id` (compared as the number `YYYYMMDDNN`). Tags: `session = persistent`, `expires = idle`.

**Why the cap fails the plan rather than clamping:** the run record is the single source of the expiry, so a clamped
tag would silently disagree with it; `plan-check` refuses the same case (design 2.7). The session tooling writes
`expires_at = min(planned_end + margin, started_at + cap)`, rounded down to the whole minute (TSM needs `:00`
seconds, and rounding down keeps `<=`), and refuses at start a planned end later than that value (section 9 item 10).

**Why the generation is in the record:** a persistent instance's globally unique names must change after a wipe
(Google Cloud project IDs can never be reused [S19]) but not on every later `create` run, or the projects would be
replaced. `lab-lifecycle` writes, per persistent instance, the `generation` output of its existing state, or the
current run's ID only when the inventory finds nothing carrying the instance's `stack` tag (the check design 2.3
already uses to set a state aside). An empty state whose resources still exist, such as a lost `gcp0-bootstrap` state
(CON-5), doesn't start a new generation, which would otherwise create a second pair of never-reusable projects: the run
stops before the apply and directs the owner to `make destroy CLOUD=<the instance's cloud>` (`gcp` for
`gcp0-bootstrap`), as item 14 does. Section 9 item 6 hands this
to `lab-lifecycle`.
The generation is per instance, so it can't cover an instance that has lost only some of its never-reusable names:
section 9 item 14 gives `lab-lifecycle` and `gcp-identity` the rule for that case.

The module never compares a time with the clock, so its tests don't age, and session end can still destroy under the
session's own record after its expiry. Refusing a non-destroy apply under an expired record is the session tooling's
job (section 9 item 10).

### 3.10 Names

| Form | Name | Entry fields |
|---|---|---|
| hyphen | `pc-<site>[-<tenant>]-<component>[-<qualifier>][-<suffix>]` joined by `-` | `component` required; `tenant` and `qualifier` optional |
| alnum | the same parts joined with no separator | as hyphen |
| resource-group | `pc-<site>-<stack>` | none of `component`, `qualifier` |
| node-pool | `<component><qualifier>` | `component` required; `qualifier` required and an `index` |
| fallback | `pc-<site>-<stack>-<qualifier>` | no `component`; `qualifier` required and not an index |
| s3-account-regional | the hyphen name with its suffix, then `-<account_scope>-<region>-an` | as hyphen |

- **S3 account regional names** (owner-decisions-1 item 4): only the owning account can create a bucket in its
  namespace, and a deleted name stays reserved for it [W2]. The name must end with `-<12-digit account ID>-<region
  code>-an` and fit 63 characters; `account_scope` must match `^[0-9]{12}$`, and the region comes from `sites.yaml`
  (a site with no region fails). Both lab regions have 9-character codes, so the scheme part with its suffix is at
  most 37 characters. Stacks set `bucket_namespace = "account-regional"` (`hashicorp/aws` 6.37.0 or later [W2]) and
  create the bucket in its site's region from `sites.yaml` (an `aws0` bucket in `us-east-1`).
- **Google Cloud projects:** a `google_project` entry's `component` must be one of `scopes` (`persist`, `lab`), the
  two projects of design 2.9; it also sets the entry's `scope` label (3.11).

- `tenant` defaults to `tenants.yaml`'s `shared` (`platform`), which is omitted from names (design 3.3); it always
  sets the entry's `tenant` tag. A tenant must be a code in `tenants.yaml`.
- `<suffix>` only for `global` types: `h = sha256("<account_scope>/<generation>")`, `n = parseint(substr(h, 0, 8),
  16)`, and four base-36 digits of `n` (most significant first, alphabet `0123456789abcdefghijklmnopqrstuvwxyz`),
  `floor(n / pow(36, i)) % 36` for `i` = 3, 2, 1, 0. Why base 36: 1,679,616 values instead of hex's 65,536, so a
  rebuild colliding with a name still reserved (Key Vault up to 90 days, project IDs forever [S19]) is 25 times less
  likely. A global type needs a non-empty `account_scope`. The suffix's inputs are public (account IDs and dated run
  IDs), so anyone can compute a coming name: S3 escapes that through its account namespace; for the other global types
  a name taken first only fails a create, since consumers find resources by tag (design 3.3).
- The fallback form carries the stack, as design 3.4 requires for Azure budgets and exports and Google Cloud budgets,
  and decodes unambiguously: the site ends at the first hyphen after `pc-`, the qualifier has no hyphen, so the stack is
  what lies between.
- Checks on every composed name: the type's length range and form (hyphen, resource-group, fallback and
  s3-account-regional names match `^[a-z][a-z0-9]*(-[a-z0-9]+)*$`, alnum and node-pool names `^[a-z][a-z0-9]*$`); a
  prefixed type's provider equals the site's; an s3-account-regional name starts with `pc-<site>-` and ends with
  `-<12 digits>-<that site's region>-an`, since S3 accepts an account regional name only in the region it names [W2]; no substring of the type's `forbidden` list (a suffix such as `ssl4` or `null` hits one about once in
  23,000 generations; that plan fails, and the next run's ID gives a new suffix); for `azurerm_kubernetes_cluster`,
  `MC_<pc-site-stack>_<name>_<region>` within 80, with the region from `sites.yaml` (a site with no region fails). Too
  long fails; nothing is ever truncated.

### 3.11 Tags and fallbacks

| Key | Value |
|---|---|
| `project` | `polycloud` |
| `session` | 3.9 |
| `site` | `var.site` |
| `tenant` | the entry's tenant, or the map key for `tags_by_tenant` |
| `package` | the instance's `package` |
| `stack` | `<site>-<stack>`, or `k8s-<name>` in `controller_tags` |
| `expires` | 3.9 |
| `Name` | only in `tags` of an `aws_` entry: the entry's name (owner-decisions-1 item 5) |
| `scope` | only in `tags` of a `google_project` entry: its component, `persist` or `lab` (owner-decisions-1 item 2) |

The seven mandatory keys are on every tag map; an AWS entry adds `Name`, because many AWS types (VPCs, subnets, NAT
gateways, route tables, instances) have no name argument and the console shows the `Name` tag as their name; a Google
Cloud project adds `scope`, so stacks, `cleanup-gcp` and `cost-report` tell the `persist` project (persistent scope)
from the `lab` project (session scope, design 3.6) by label, never by reading the project ID. That is at most eight
lab-defined keys, inside the ceiling of 10 [S2]. `Name` is the one key that isn't lowercase, accepted on AWS only (the
design amendment records it); Google Cloud label keys can't hold uppercase letters [S3], and they never get it. One map
of the seven serves AWS tags, Azure tags and Google Cloud labels, because every value fits the strictest provider
[S3]. Every generated tag map is checked like a probe (3.12) and a failure is an error.

**`plan-check`'s key-set rule** applies to a planned resource's configured `labels` and `terraform_labels` (and
`tags` and `tags_all` on AWS and Azure), with no exception: the lab never sets a `goog-` key, since every Google
provider block, in stacks and in the `gcp` harness, sets `add_terraform_attribution_label = false` (the provider would
otherwise add `goog-terraform-provisioned = "true"` to every new labelled resource since 6.0.0 [G9]), so a `goog-` key
there, or a provider left adding the attribution label, fails. `goog-` keys are ignored in only two places:
`effective_labels` keys that aren't in `terraform_labels`, and the cleanup's marking check of live resources, where
Google adds its own (GKE's `goog-gke-node` on the VMs and disks it creates [G9]).

**The marking check of live resources** (cleanup, leftover check, cost report) asks only whether the seven pairs are
present and valid, and ignores every key the lab doesn't set:

- **Google Cloud:** `goog-` labels;
- **Azure:** the policy assignment metadata keys Azure adds (above);
- **AWS:** keys with the reserved `aws:` prefix (such as `aws:ec2launchtemplate:id`) and controller keys such as
  `kubernetes.io/cluster/…`, `karpenter.sh/…`, `karpenter.k8s.aws/…` and `eks:…`, which Karpenter and EKS add to the
  instances, volumes and launch templates they create [W5]. `Name` isn't part of the marking: Karpenter sets its own
  (a node name such as `ip-10-32-1-5.ec2.internal`), so the marking check ignores `Name`, and only `plan-check` checks
  it, on the Terraform-managed `aws_` entries the module names.

So a Karpenter node that carries the seven pairs through `controller_tags` is lab-marked, and `leftover --all` and the
wipe treat it so (design 3.8).

**Google Cloud projects are the lab's only when bound to the pinned billing account** (decision 0011). Without an
organization, anyone can grant the owner a non-owner role on a project of theirs, with no invitation, and label it
`project=polycloud` [G10]. So every consumer considers only active projects linked to the billing account in
`contracts/accounts/gcp.yaml` and labelled `project=polycloud`; only someone with rights on that billing account can
link a project to it. Where one project has to be chosen (stacks' lookups, `lab-lifecycle`'s placeholders and
`cost-report`'s `persist` dataset), exactly one such project must carry the matching `scope`, or they stop.
`cleanup-gcp`, in its hourly, wipe, leftover and reconcile inventories, instead uses every such project, however many
there are per scope, none included: `scope` orders the deletion (`lab` before `persist`) and marks the session scope
for class 4, and more than one project in a scope is reported, never a reason to stop. Zero is normal for it: after a
wipe both projects are pending deletion, and after a failed last call only `persist` is left (section 9 item 14).

- **Description encoding** (Google Cloud types without labels, Azure role assignments and custom role definitions):
  `polycloud: project=<v> session=<v> site=<v> tenant=<v> package=<v> stack=<v> expires=<v>`, exactly this order (the
  design's table order) with single spaces, and nothing else in the field. It holds the seven keys only and decodes
  by the description pattern built in 3.7. Typical length is about 150 characters. The module writes at most 210: 67
  characters of prefix, keys and separators, plus `polycloud` (9), a session ID (13), a site (4), `platform` (8), a
  63-character package, a 29-character `<site>-<stack>` and a 17-character expiry. The probe accepts at most 244,
  with a 63-character `k8s-` stack. Both fit Azure's role-assignment and custom-role descriptions (maximum 2,048,
  recommended at most 512 [A7]).
- **Metadata** (Azure policy assignments): the seven pairs as top-level keys of the metadata object. Azure adds its own
  keys (`createdBy`, `createdOn`, and `updatedBy`, `updatedOn`, which are `null` until an update) [A5], so an object is
  lab-marked when its seven pairs are present and valid; other keys, `null` values included, are ignored.
- **The `pc-` name** (Azure budgets and exports, Google Cloud budgets): the fallback form above.

### 3.12 Checks and probes

`checks.tf` builds `errors` from: missing `run_record`, `site` or `stack`; `site` not in `sites.yaml`; `stack` not a
`token` or longer than 24; `account_scope` not `^[0-9A-Za-z][-0-9A-Za-z]{0,62}$` when set; the schema and run rules of
3.9; per `names` entry, an unknown form, a provider mismatch, a component not in `components`, a tenant not in
`tenants.yaml`, a malformed or missing qualifier, a field the form doesn't take, a global type without
`account_scope`, an `aws_s3_bucket` whose `account_scope` isn't 12 digits, a `google_project` whose component isn't
in `scopes`, and the composed-name checks of 3.10; any generated tag map that fails the tag-set check. Each error is
`<input path>: <problem>`, for example `names.bucket: component logx is not in rules.yaml`.

`probes.tf` evaluates, without adding to `errors`:

- **tags:** per-key value checks: `tag_value` and 63 characters, then `project` = `polycloud`; `session` =
  `persistent` or a valid `session_id`; `site` in `sites.yaml`; `tenant` in `tenants.yaml`; `package` a `token`;
  `stack` a `token` starting with a site code or `k8s` followed by `-`; `expires` = `idle` or a valid `expires`;
  `scope` one of `scopes`; `Name` a value of the hyphen form, at most 64 characters (the longest AWS limit), starting
  with `pc-<site>-` for a site whose provider is `aws`, so `Name` is valid on AWS only. Any other key is false.
- **descriptions:** decoded by the description pattern (3.7), then the tag-set check: every pair valid, `stack`
  starting with `<site>-` or `k8s-`, and `session = persistent` exactly when `expires = idle`.
- **metadata:** `jsondecode`, the seven keys present, then the tag-set check; other keys ignored.
- **names:** the type's rule (or `defaults`), length range, form (the patterns of 3.10) and `forbidden` substrings;
  hyphen, resource-group, fallback and s3-account-regional names start with `pc-<known site>-`, alnum names with
  `pc<known site>`; for a prefixed type that site's provider must be the type's (`aws_lb pc-gcp1-ingress` is false);
  fallback names also match `^pc-<site>-<token>-<purpose>$`; `aws_s3_bucket` names end with
  `-<12 digits>-<the region of that same site>-an`. Component membership and suffixes aren't checked, because a name
  alone can't tell a component from a qualifier.

### 3.13 `contracts/tenants.yaml` and `contracts/cost-policy.yaml`

**`tenants.yaml`:** `version: 1`; `shared: platform`; `tenants`: a map from code to a one-line description:
`platform` (shared platform services, omitted from names), `shop`, `stream`, `social`, `bank` (APP-1).

**`cost-policy.yaml`** (US dollars a month unless the key says otherwise):

| Key | Value | Why |
|---|---|---|
| `version` | 1 | |
| `currency` | `USD` | COST-1 is in dollars. Azure and Google Cloud budgets are in the billing account's currency (section 9 item 8) |
| `budgets.aws` | `gross_monthly: 40`, `net_monthly: 40` | AWS runs most: opened first, longest credit, EKS and NAT fees (design section 4) |
| `budgets.gcp` | `gross_monthly: 35`, `net_monthly: 35` | Regional GKE always pays, and `us-east4` costs more |
| `budgets.azure` | `gross_monthly: 25`, `net_monthly: 25` | AKS Free tier has no control-plane fee, and the 30-day credit makes Azure the least used |
| net total | 100 | COST-1's cap, split so each cloud alerts on its share |
| gross per cloud | equal to net | A gross alert then means "this cloud is spending its share of $100, credits or not" |
| `alerts.actual_percent` | `[25, 50, 80, 100]` | The earliest useful thresholds; tighter ones can't beat the providers' cadence. A forgotten full topology (about $2 an hour, a third per cloud) reaches Azure's $6.25 in about 9.4 hours, but Azure evaluates budgets once every 24 hours against cost data 8–24 hours late (up to 72 hours for pay-as-you-go) and emails within an hour [S9][A8], and AWS refreshes budgets up to three times a day, 8–12 hours apart [W3]. Azure's own alert therefore takes about 58 hours where data arrives within 8–24 hours, and about 106 hours (9.4 + 72 + 24 + 1, about 4.4 days) on pay-as-you-go, which is when budgets are Azure's only guardrail after the trial's spending limit ends; AWS's takes about 51 hours. Google Cloud's third reaches 25% of its $35 budget ($8.75) in about 13.1 hours; Cloud Billing calculates actual spend "typically" within 24 hours and sends budget notifications several times a day [G11], so it usually alerts first, at about 38 hours (13.1 + 24 + 1), roughly $76 for the full topology (estimates). Google documents no upper limit on that delay ("can sometimes take more than 24 hours" [G11]), so the bound is the latest AWS's alert can arrive: about 2 days, roughly $100 at $2 an hour, not design section 4's "about $50". A forgotten Azure-only topology (about $0.67 an hour, with no Azure anomaly detection, design 2.7) costs about $71 by its first alert (estimate). See owner-decisions-1 item 3 and section 9 item 15. Once routine sessions have crossed 25% and 50% in a month, the next threshold is 80%, $7.50 to $12 further on |
| `alerts.forecast_percent` | `[100]` | Five notifications per budget in total: AWS allows five in `CreateBudget` [W1], and Azure five, actual and forecast together [A2]. 4 actual + 1 forecast = 5. AWS forecasts need about 5 weeks of data [W3], so the forecast alert only helps later |
| `credit_treatment.alerting` | `gross` | Net budgets see about $0 while credits last (decision 0008) |
| `credit_treatment.gross` | `aws_include_credit: false`, `gcp_credit_types_treatment: EXCLUDE_ALL_CREDITS`, `azure: native` | [S44] |
| `credit_treatment.net` | `aws_include_credit: true`, `gcp_credit_types_treatment: INCLUDE_ALL_CREDITS`, `azure: native` | Azure's cost data leaves credits out [S44], so Azure's net budget sees gross cost: it alerts early, never late |
| `session.expiry_margin_hours` | 3 | Design section 4's worst case: a forgotten session costs about $6 |
| `session.expiry_cap_hours` | 12 | A 5-hour game day with margin fits; a wrong planned end costs at most about $24 |
| `cleanup.cadence_minutes` | 60 | The hourly job (design 3.8) |
| `cleanup.grace_period_hours` | 3 | Unmarked billable session-scope objects live no longer than the expiry margin |
| `cleanup.max_staleness_hours` | 3 | The gate tolerates one or two delayed or dropped scheduled runs [S12] but not a broken job |
| `idle.period_days` | 7 | COST-3, COST-5, decision 0012 |
| `idle.warning_hours` | 24 | Design 3.8: the warning starts a day before |
| `cost_report.after_end_margin_hours` | `aws: 2`, `gcp: 2` | Design 3.9's settling margin, per provider: the hour a session ends can carry cost in hourly rows. Google Cloud's export is hourly [S6]. AWS's is hourly only if `aws-account` makes it so: FOCUS 1.0 is hourly, and FOCUS 1.2 offers hourly, daily or monthly granularity that can't be changed after creation [W4], so `aws-account` must create a FOCUS 1.0 export or a FOCUS 1.2 export with hourly granularity (3.17); otherwise `cost-report` needs the charge-period rule of section 9 item 16 for AWS too. Azure has no entry: its exports are daily or monthly only [A9], so an hour margin can't express its after-end check, which section 9 item 16 hands to `cost-report` |
| `guardrails.aws` | one alternative: `budgets: [gross, net]` | Design 3.7 |
| `guardrails.gcp` | one alternative: `budgets: [gross, net]` | Design 3.7 |
| `guardrails.azure` | two alternatives: `budgets: [gross, net]`; or `quota_id: FreeTrial_2014-09-01` with `spending_limit: "On"` | Design 3.7; the Free Trial offer's quota ID [A3]; `spendingLimit` values `On`, `Off`, `CurrentPeriodOff` [S47]. `"On"` is quoted because YAML 1.1 reads it as true |

`guardrails.<cloud>` is a list; the gate is satisfied by any one alternative, and every condition in an alternative
must hold. Lists are block sequences in the file; the brackets above are shorthand.

### 3.14 `contracts/tag-examples.yaml` (stage 3)

`version: 1` and five sections, each with `valid` and `invalid` lists; every invalid entry has a `why`. Every tool's
tests read it (design 3.1); the naming module's tests check that its probes agree with every entry.

- **`tags`** (`key`, `value`). Valid: `project polycloud`; `session` `s-20261215-01`, `persistent`, `s-20261231-99`;
  `site` `aws1`, `az0`, `gcp2`, `mac1`, `gh0`; `tenant` each of the five codes; `package` `aws-account`, `naming-tags`,
  and a 63-character value (`abcdefghij` five times joined by `-`, then `-abcdefgh`); `stack` `aws1-network`,
  `az0-bootstrap`, `k8s-pc-aws1-eks`; `expires` `utc-20261215-2300`, `utc-20261231-2359`, `idle`; `Name`
  `pc-aws1-vpc`; `scope` `persist`, `lab`. Invalid: `Name` `pc-gcp1-vpc` (not an AWS site); key `name` value
  `pc-aws1-vpc` (not a lab key); `scope` `session`; `project`
  `Polycloud` and `lab`; `session` `s-20261315-01` (month 13), `s-20260230-01` (30 February), `s-2026121-01` (seven-digit
  date), `s-20261215-00` (index 00), `r-20261215-01` (a run ID); `site` `aws9`, `AWS1`; `tenant` `retail`; `package`
  `aws_account`, `-aws`, `aws-`, and the 63-character value with one more letter (64); `stack` `network` (no site),
  `aws1--network`; `expires` `utc-20261215-2400`, `utc-20261215-2360`, `2026-12-15T23:00Z`, `never`; key `cost-center`
  value `x` (not a lab key).
- **`names`** (`type`, `name`). Valid: `generic pc-aws1-vpc`; `aws_lb pc-aws1-stream-controlplane-abcd` (32);
  `aws_s3_bucket pc-aws1-logs-k3x9-123456789012-us-east-1-an`; `azurerm_storage_account pcaz1shopexportsabcdk3x9` (24); `azurerm_key_vault
  pc-az1-shop-kv-abcd-k3x9` (24); `azurerm_kubernetes_cluster_node_pool system01`; `azurerm_resource_group
  pc-az0-bootstrap`; `azurerm_consumption_budget_subscription pc-az0-account-gross`; `google_billing_budget
  pc-gcp0-account-net`; `google_project pc-gcp0-persist-k3x9`; `google_bigquery_dataset pcgcp0billing`;
  `google_project_iam_custom_role pcgcp0cleanupk3x9`. Invalid:
  `generic` `pc-aws1--vpc`, `PC-aws1-vpc`, `pc-aws9-vpc`, `pc-aws1-vpc-`, `aws1-vpc`; `aws_lb
  pc-aws1-stream-controlplane-abcde` (33); `azurerm_storage_account` `pc-az1-exports-k3x9` (hyphens) and
  `pcaz1shopexportsabcdek3x9` (25); `azurerm_kubernetes_cluster_node_pool` `01system` and `monitoring001` (13);
  `google_project pc-gcp0-persist-abcdefghij-k3x9` (31); `azurerm_consumption_budget_subscription pc-az0-account` (no
  qualifier); `google_billing_budget budget-gross` (no `pc-`); `aws_s3_bucket pc-aws1-logs-k3x9` (not in the account
  regional namespace); `aws_s3_bucket logs-k3x9-123456789012-us-east-1-an` (no `pc-`); `aws_s3_bucket
  pc-aws2-logs-k3x9-123456789012-us-east-1-an` (`aws2` is `us-east-2`); `aws_lb pc-gcp1-ingress` (not an AWS site);
  `google_project pc-gcp0-persist-ssl-k3x9` (holds `ssl`); `google_storage_bucket pc-gcp1-google-k3x9` (holds
  `google`); `google_project_iam_custom_role pc-gcp0-cleanup-k3x9` (hyphens).
- **`descriptions`** (`value`). Valid: `polycloud: project=polycloud session=persistent site=gcp0 tenant=platform
  package=gcp-identity stack=gcp0-bootstrap expires=idle`; the same for `session=s-20261215-01 site=gcp1 tenant=shop
  package=gcp-network stack=gcp1-network expires=utc-20261216-0200`; and `polycloud: project=polycloud
  session=s-20261215-01 site=az1 tenant=platform package=azure-cluster stack=k8s-pc-az1-aks
  expires=utc-20261216-0200`. Invalid, each the first valid value with one change: no space after `polycloud:`;
  `site` before `session`; `expires` missing; an extra `owner=x` pair; two spaces between two pairs; `expires=` a
  `utc-` expiry while `session=persistent`; `tenant=Shop`; prefix `pc:`. Descriptions are longer than yamllint's
  120 columns, so each `value` line ends with `  # yamllint disable-line rule:line-length`; these are the package's
  only yamllint directives.
- **`metadata`** (`pairs`, a map, encoded with `jsonencode` by the test). Valid: the seven pairs (`project`
  `polycloud`, `session` `persistent`, `site` `az0`, `tenant` `platform`, `package` `azure-account`, `stack`
  `az0-account`, `expires` `idle`) plus Azure's keys as a new assignment returns them: `createdBy:
  "11111111-1111-1111-1111-111111111111"`, `createdOn: "2026-12-12T09:00:01Z"`, `updatedBy: null` and `updatedOn:
  null` [A5]. Invalid, each the valid entry with one change: `stack` removed; `project: other`;
  `expires: never`.
- **`fallback_names`** (`type`, `name`, `site`, `stack`). Valid: `azurerm_consumption_budget_subscription
  pc-az0-account-gross az0 account`; `azurerm_subscription_cost_management_export pc-az0-account-focus az0 account`;
  `google_billing_budget pc-gcp0-account-net gcp0 account`. Invalid: `pc-az0-account` (no qualifier), `az0-account-gross`
  (no `pc-`). Each valid entry decodes back to its `site` and `stack`.

### 3.15 Mocked-provider harnesses (stage 3)

**Decision:** three harness root modules, one per provider, each with `mock_provider` tests [T2]. **Why:** a
mocked provider still loads its schema, and AWS's alone is large, so one provider per test run keeps each inside the
3 GB `terraform-test` container. A mock also still sends the configuration to the real provider's validation
(Terraform's `internal/providers/mock.go`), so each harness proves the module's outputs pass that provider's argument
checks, and every other argument must be a value the pinned provider accepts.

Each harness: `versions.tf` (`required_version = "1.17.3"`, one provider pinned exactly, section 4), `main.tf` with a
provider block that pins documentation identifiers where the provider can, as decision 0011 requires (AWS
`region = "us-east-1"` and `allowed_account_ids = ["123456789012"]`, so a real `plan` refuses to run; azurerm
`features {}`, `tenant_id = "11111111-1111-1111-1111-111111111111"` and `subscription_id =
"00000000-0000-0000-0000-000000000000"`, an explicit tenant and subscription; google with no project and
`add_terraform_attribution_label = false`, 3.11). The Google provider has no account pin: the harness names only the
documentation billing account, so nothing can be billed, but a real apply with a Google sign-in could still create
one unlinked project before the billing link fails. Only the deploy container ever holds a Google sign-in, and QA runs
the harness only with mocks, run records as `locals` (HCL objects in the forms of 3.6), `module`
calls to `../..` with the provider's own `account_scope` form (AWS `"123456789012"`, Azure the subscription
`"00000000-0000-0000-0000-000000000000"`, Google Cloud `"012345-567890-ABCDEF"`), and resources that take the module's
outputs.
In the table, a resource's name comes from a `names` entry of its own type, written (component, tenant, qualifier),
and the argument after the semicolon takes the module output named:

| Harness | Naming calls | Resources |
|---|---|---|
| `aws` | `aws1`, stack `network`, session | `aws_s3_bucket` (`logs`, `shop`; `tags` from `tags`), `aws_iam_role` (`deploy`; `tags` from `tags`), `aws_lb` (`ingress`, qualifier `z1`; `tags` from `tags`), `aws_vpc` (`vpc`; `tags` from `tags`, which carry its `Name`) |
| `azure` | `az0`, stack `account`, create (baseline) | `azurerm_resource_group` (no fields; `tags` from `tags`), `azurerm_storage_account` (`exports`; `tags` from `tags`), `azurerm_role_definition` (`cleanup`; `description` from `description_by_tenant.platform`), `azurerm_role_assignment` (unnamed; `description` from `description_by_tenant.platform`), `azurerm_subscription_policy_assignment` (component `tags`; `metadata` from `metadata_by_tenant.platform`), `azurerm_consumption_budget_subscription` (qualifier `gross`), `azurerm_subscription_cost_management_export` (qualifier `focus`) |
| `gcp` | `gcp0`, stack `bootstrap`, create; `gcp0`, stack `account`, create; `gcp0`, stack `network`, session; `gcp1`, stack `storage`, session | `google_project` (`persist`; `labels` from `tags`, which carry `scope`; the bootstrap call also names a `lab` project entry, whose name the network and bucket use as `project`), `google_billing_budget` (qualifier `net`, as `display_name`), `google_bigquery_dataset` (`billing`, as `dataset_id`; `labels` from `tags`), `google_compute_network` (`vpc`; `description` from `description_by_tenant.platform`), `google_storage_bucket` (`logs`; `labels` from `tags`) |

Every other argument takes the literal below, in the form the pinned provider validates. No argument takes a mocked
resource's computed attribute (mocks return random strings [T2], which fail ID validation); a resource refers to
another only through a module output or a literal. V0 checks each against the pinned provider's documentation.
`<sub>` is `/subscriptions/00000000-0000-0000-0000-000000000000`.

| Resource | Literal arguments |
|---|---|
| `aws_s3_bucket` | `bucket_namespace = "account-regional"` |
| `aws_iam_role` | `assume_role_policy = jsonencode({ Version = "2012-10-17", Statement = [{ Effect = "Allow", Action = "sts:AssumeRole", Principal = { Service = "ec2.amazonaws.com" } }] })` |
| `aws_lb` | `internal = true`, `load_balancer_type = "application"`, `subnets = ["subnet-11111111111111111", "subnet-22222222222222222"]` (`hashicorp/aws` 6.74.0 validates `subnets` or `subnet_mapping` even under `mock_provider`) |
| `aws_vpc` | `cidr_block = "10.32.0.0/16"` (`aws1`'s node range in `sites.yaml`) |
| `azurerm_resource_group`, `azurerm_storage_account` | `location = "eastus2"`; the storage account also `resource_group_name` (the module's resource group name), `account_tier = "Standard"`, `account_replication_type = "LRS"` |
| `azurerm_role_definition` | `scope = "<sub>"`, `assignable_scopes = ["<sub>"]`, `permissions { actions = ["Microsoft.Resources/subscriptions/resourceGroups/read"] }` |
| `azurerm_role_assignment` | `scope = "<sub>"`, `role_definition_id = "<sub>/providers/Microsoft.Authorization/roleDefinitions/11111111-1111-1111-1111-111111111111"`, `principal_id = "33333333-3333-3333-3333-333333333333"` |
| `azurerm_subscription_policy_assignment` | `subscription_id = "<sub>"`, `policy_definition_id = "/providers/Microsoft.Authorization/policyDefinitions/00000000-0000-0000-0000-000000000000"` |
| `azurerm_consumption_budget_subscription` | `subscription_id = "<sub>"`, `amount = 25`, `time_grain = "Monthly"`, `time_period { start_date = "2026-12-01T00:00:00Z" }` (the first of a month, not more than 12 months ahead as the provider documents; a past date is an API rule, which a mock never calls [A11]), one `notification { enabled = true, threshold = 25, operator = "GreaterThan", threshold_type = "Actual", contact_emails = ["owner@example.com"] }` (a documentation address, never a real one) |
| `azurerm_subscription_cost_management_export` | `subscription_id = "<sub>"`, `recurrence_type = "Daily"`, `recurrence_period_start_date = "2030-01-01T00:00:00Z"`, `recurrence_period_end_date = "2031-01-01T00:00:00Z"`, `export_data_storage_location { container_id = "<sub>/resourceGroups/<the module's resource group name>/providers/Microsoft.Storage/storageAccounts/<the module's storage account name>/blobServices/default/containers/exports", root_folder_path = "focus" }`, `export_data_options { type = "ActualCost", time_frame = "MonthToDate" }` |
| `google_project` | `name` (the project ID), `billing_account = "012345-567890-ABCDEF"`, `auto_create_network = false`, `deletion_policy = "DELETE"` |
| `google_billing_budget` | `billing_account = "012345-567890-ABCDEF"`, `amount { specified_amount { currency_code = "USD", units = "35" } }` |
| `google_bigquery_dataset` | `project` (the `persist` project's name from the module), `location = "US"` |
| `google_compute_network` | `project` (the `lab` project's name from the module), `auto_create_subnetworks = false` |
| `google_storage_bucket` | `project` (the `lab` project's name), `location = "US"` |

The export's dates are in 2030, in the future, in case the provider refuses past recurrence dates; the budget's start
date isn't, because the provider documents a limit of 12 months ahead. If the pinned
provider rejects a literal, or requires an argument this table lacks, the coder stops and reports. Each harness's
`tests/mocked.tftest.hcl` has one `command = apply` run with `mock_provider` for its provider; its asserts are in
3.16. Lock files come from `make -s terraform-lock-patch`, applied with dev-images plan 3.9's procedure
(`--include='*.terraform.lock.hcl'`).

### 3.16 Tests

All runs are `command = plan` unless marked apply. "Fails" means `expect_failures = [output.names]` and exactly one
defect in the inputs. Records named here: **S1** is a session record (`s-20261215-01`, started
`2026-12-15T18:00:00Z`, planned end `23:00:00Z`, expires `2026-12-16T02:00:00Z`, `clouds` all three, `sites` `aws1`,
`az1`, `az2`, `gcp1`, `mac1`, and session instances `aws1-network`, `az1-network`,
`az1-abcdefghijklmnopqrstuvwx`, `az2-abcdefghijklmnopqrstuv`, `az2-abcdefghijklmnopqrstuvw`, `gcp1-network`,
`mac1-network`, package `naming-tags`, generation `s-20261215-01`); **C1** is a create record (`r-20261212-01`,
started `2026-12-12T09:00:00Z`, `clouds` all three, instances `aws0-bootstrap` and `gcp0-bootstrap` bootstrap with
generation `r-20261210-01`, `aws0-account`, `az0-account`, `gcp0-account` baseline with `r-20261212-01`). Records are
written inline as HCL objects, never built with functions in test files.

**`schema-check/tests/profile.tftest.hcl`** (inline schema and document per run; each asserts `output.errors` equals
an exact list): a valid document gives `[]`; `type` mismatch, and an integer with a fraction; a missing `required`; an
extra property; a map with `propertyNames` and an `additionalProperties` node; `minProperties`; `pattern`; `enum`;
`const`; `minLength` and `maxLength`; `minimum` and `maximum`; `items` with `minItems` and `maxItems`; `uniqueItems`; a
conditional's `then` `required`, its `else`, its `not`, its `properties` `pattern`, an `if` with two consts, a
`then` reaching array items' properties (`/list/1/cli enum`) and one reaching map values' properties
(`/map/a1/class const`); a `null` value; a depth-4 document passes and a depth-5 one gives `depth`; a schema nested five levels deep gives
`schema <schema pointer> depth` at its fifth-level node; `oneOf` under
`properties.a` gives exactly `schema /properties/a oneOf`, and `examples` at the root `schema (root) examples`.

**`tests/schemas.tftest.hcl`** runs `tests/helpers/schemas`, which reads the three schemas, every `*.yaml` under
`contracts/examples/runs`, `contracts/examples/accounts` and `contracts/examples/stacks` (`fileset`), and every
fixture under `testdata/invalid`, and checks each with `schema-check` (`for_each` over the document keys). Asserts:
each schema declares the 2020-12 `$schema` and checks clean as a schema; 4 run, 6 accounts and 3 stack examples, each
with `[]`; each of the 32 fixtures (12 runs, 7 accounts, 13 stacks) with exactly its errors from 3.6.

**`tests/names.tftest.hcl`** (S1, `account_scope = "123456789012"`):

| Run | Inputs | Expected |
|---|---|---|
| `scheme` | `aws1`/`network`; `vpc` (`aws_vpc`, `vpc`), `nat` (`aws_nat_gateway`, `nat`, `z2`), `ingress` (`aws_lb`, `ingress`, `01`), `logs` (`aws_s3_bucket`, `logs`, tenant `shop`) | `pc-aws1-vpc`, `pc-aws1-nat-z2`, `pc-aws1-ingress-01`, `logs` matches `^pc-aws1-shop-logs-[0-9a-z]{4}-123456789012-us-east-1-an$`; `tags.logs.tenant` `shop`, `tags.vpc.tenant` `platform`; `tags.vpc.Name` `pc-aws1-vpc` and `tags.nat.Name` `pc-aws1-nat-z2` |
| `longest_aws_lb` | `aws_lb` and `aws_lb_target_group`, `controlplane`, `stream`, `abcd` | both `pc-aws1-stream-controlplane-abcd` (32) |
| `overlong_aws_lb` | the same with `abcde` (33) | fails |
| `longest_iam` | `aws_iam_role`, `aws_iam_user`, `controlplane`, `stream`, `abcdefghij` | `pc-aws1-stream-controlplane-abcdefghij` (38, the scheme's longest; it can't exceed 64) |
| `longest_s3` | `aws_s3_bucket`, `controlplane`, `stream`, `abcd` | `^pc-aws1-stream-controlplane-abcd-[0-9a-z]{4}-123456789012-us-east-1-an$` (63) |
| `overlong_s3` | the same with `abcde` (64) | fails |
| `longest_storage` | `az1`/`network`, `azurerm_storage_account`, `exports`, `shop`, `abcd` | matches `^pcaz1shopexportsabcd[0-9a-z]{4}$` (24) |
| `overlong_storage` | the same with `abcde` (25) | fails |
| `longest_key_vault` | `az1`/`network`, `azurerm_key_vault`, `kv`, `shop`, `abcd` | `^pc-az1-shop-kv-abcd-[0-9a-z]{4}$` (24) |
| `overlong_key_vault` | `abcde` (25) | fails |
| `longest_registry` | `az1`/`network`, `azurerm_container_registry`, `controlplane`, `stream`, `abcdefghij` | 37 characters, alnum |
| `longest_resource_group` | `az1`/`abcdefghijklmnopqrstuvwx` (24), `azurerm_resource_group` | `pc-az1-abcdefghijklmnopqrstuvwx` (31 ≤ 90) |
| `longest_aks` | `az2`/`abcdefghijklmnopqrstuv` (22), `azurerm_kubernetes_cluster`, `controlplane`, `stream`, `abcdefghij` | `pc-az2-stream-controlplane-abcdefghij` (37); its node resource group is 80 |
| `overlong_aks` | stack `abcdefghijklmnopqrstuvw` (23) | fails: node resource group 81 |
| `node_pools` | `az1`/`network`, node pools `system` `01`, `monitoring` `01` | `system01`, `monitoring01` (12) |
| `overlong_node_pool` | node pool `controlplane` `01` (14) | fails |
| `longest_gke` | `gcp1`/`network`, `google_container_cluster`, `controlplane`, `stream`, `abcdefghij` | 38 ≤ 40 |
| `longest_gcs` | `gcp1`/`network`, `google_storage_bucket`, as above | 43 ≤ 63 |
| `longest_generic` | `mac1`/`network`, `generic`, `controlplane`, `stream`, `abcd` | `pc-mac1-stream-controlplane-abcd` (32) |
| `overlong_generic` | `abcde` (33) | fails |

**`tests/names-persistent.tftest.hcl`** (C1, `account_scope = "123456789012"`):

| Run | Inputs | Expected |
|---|---|---|
| `azure_account` | `az0`/`account`, `account_scope = "00000000-0000-0000-0000-000000000000"` (an Azure subscription ID): `rg` (`azurerm_resource_group`), `gross` (budget, `gross`), `focus` (export, `focus`), `exports` (storage, `exports`) | `pc-az0-account`, `pc-az0-account-gross`, `pc-az0-account-focus`, `^pcaz0exports[0-9a-z]{4}$` |
| `gcp_bootstrap` | `gcp0`/`bootstrap`: `persist`, `lab` (`google_project`), `cleanup` (`google_service_account`) | `^pc-gcp0-persist-[0-9a-z]{4}$`, `^pc-gcp0-lab-[0-9a-z]{4}$` with the same suffix, `pc-gcp0-cleanup`; `tags.persist.scope` `persist`, `tags.lab.scope` `lab`, and no `scope` in `tags.cleanup` |
| `longest_project` | `google_project`, `persist`, `abcdefghi` | `^pc-gcp0-persist-abcdefghi-[0-9a-z]{4}$` (30) |
| `overlong_project` | `abcdefghij` (31) | fails |
| `forbidden_project` | `google_project`, `persist`, `ssl` | fails: holds `ssl` |
| `longest_service_account` | `google_service_account`, `controlplane`, `stream`, `ab` | `pc-gcp0-stream-controlplane-ab` (30) |
| `overlong_service_account` | `abc` (31) | fails |
| `gcp_account` | `gcp0`/`account`: `net` (`google_billing_budget`, `net`), `billing` (`google_bigquery_dataset`, `billing`) | `pc-gcp0-account-net`, `pcgcp0billing` |
| `aws_owner` | `aws0`/`bootstrap`: `owner` (`aws_iam_user`, `owner`) | `pc-aws0-owner` (design 2.8) |
| `custom_role` | `gcp0`/`bootstrap`: `role` (`google_project_iam_custom_role`, `cleanup`) | `^pcgcp0cleanup[0-9a-z]{4}$` |

**`tests/suffix.tftest.hcl`** (file-level `account_scope = "123456789012"`, as in `names.tftest.hcl`; only
`scope_changed` sets its own): `session_one` (S1, `aws1`/`network`, an S3 name); `session_two` (S1 with `id` and
`aws1-network`'s generation `s-20261215-02`): different from `run.session_one`; `session_one_again` (S1): equal;
`scope_changed` (S1, `account_scope = "210987654321"`): its suffix (the four characters before `-<account>-<region>-an`)
differs; `create_first` (C1, `gcp0`/`bootstrap`, a project); `create_rebuilt`
(C1 with `gcp0-bootstrap`'s generation `r-20261212-01`): different; `create_later_same_generation` (C1 with `id
r-20261214-01`, `started_at 2026-12-14T09:00:00Z`, generation unchanged): equal. Every suffix matches `suffix`. If two
inputs chosen here collide by chance (about one in 1.7 million), the coder reports it.

**`tests/tags.tftest.hcl`** (S1, `aws1`/`network` and file-level `account_scope = "123456789012"` unless a run says
otherwise): `session_tags`:
`tags_by_tenant.platform` has exactly the seven keys, `session` `s-20261215-01`, `expires` `utc-20261216-0200`,
`site` `aws1`, `tenant` `platform`, `package` `naming-tags`, `stack` `aws1-network`, `project` `polycloud`;
`aws_name` (entries `vpc` of `aws_vpc` and `role` of `aws_iam_role`): each `tags` map has the seven keys plus `Name`
equal to its name, eight in all; `no_name_elsewhere` (`gcp1`/`network`, a `google_storage_bucket` entry): its `tags`
have exactly the seven keys; `baseline_idle` (C1, `aws0`/`account`) and `bootstrap_idle` (C1, `aws0`/`bootstrap`):
`session` `persistent`, `expires` `idle`, `generation` as in C1; `seconds_rounded` (S1 with `started_at`
`2026-12-15T18:00:37Z`, `planned_end` `2026-12-16T05:00:00Z` and `expires_at` `2026-12-16T06:00:00Z`, the cap
06:00:37 rounded down): `expires` `utc-20261216-0600`; `non_cloud_session` (S1 without `clouds`, with `sites` only
`mac1` and the one instance `mac1-network`; `mac1`/`network`): passes, with `site` `mac1`; `by_tenant`:
`tags_by_tenant` has the five codes with matching `tenant`; `controller` (an `aws_eks_cluster` entry `eks`):
`controller_tags.eks.stack` is `k8s-pc-aws1-eks` and it has no `Name`; `controller_aks` (`az1`/`network`, an
`azurerm_kubernetes_cluster` entry `aks`): `controller_tags.aks` has exactly the seven keys, with `stack`
`k8s-pc-az1-aks`; `controller_gke` (`gcp1`/`network`, a `google_container_cluster` entry `gke`):
`controller_tags.gke` has exactly the seven keys, with `stack` `k8s-pc-gcp1-gke`; `description_roundtrip`: for every tenant, decoding `description_by_tenant` (`split` on spaces
after `trimprefix("polycloud: ")`, then on `=`) equals `tags_by_tenant`; `metadata_roundtrip`: `jsondecode` of
`metadata_by_tenant` equals `tags_by_tenant`; `fallback_roundtrip` (C1, `az0`/`account` and `gcp0`/`account`): each
budget and export name, matched with `^pc-([a-z]{2,3}[0-9])-(.+)-([a-z][a-z0-9]{0,9})$`, gives back the site, the stack
and the qualifier, and `<site>-<stack>` equals the `stack` tag.

**`tests/inputs.tftest.hcl`** (S1 and file-level `account_scope = "123456789012"` unless the run changes them, so a
global-type run has only its own defect; the empty-scope, `"bad scope"` and GUID runs set their own; every run
fails): `run_record` null; `site` null;
`stack` null; `site` `aws9`; `stack` `Network`; a 25-character stack; S1 without `expires_at`; `expires_at
"2026-12-16 02:00"`; `expires_at` before `started_at`; over the cap (planned end `2026-12-16T05:00:00Z`, expires
`06:01:00Z`); over the margin (expires `2026-12-16T02:01:00Z`); planned end before the start (`17:00:00Z`, expires
`19:00:00Z`); planned end after the cap (planned end `2026-12-16T07:00:00Z`, expires `06:00:00Z`, so
`planned_end <= expires_at` fails); an instance missing from the record; a site missing from `sites`; `clouds` without `aws` for `aws1`;
`kind` `destroy` and `kind` `close` (valid records of those kinds); a create record listing a session-class instance;
a session record listing a baseline-class instance; a session instance whose generation isn't the run ID; a persistent
generation later than the run ID; C1 with an added `aws1-network` baseline instance, at `aws1`; tenant `retail`;
component `logx`; qualifier `Z1`; an `aws_s3_bucket` at `gcp1`; a global type with `account_scope = ""`;
`account_scope = "bad scope"`; an `aws_s3_bucket` with `account_scope = "00000000-0000-0000-0000-000000000000"` (not
12 digits); C1 at `gcp0`/`bootstrap` with a `google_project` of component `logs` (not in `scopes`); a node pool
without an index; a fallback without a qualifier; a resource group with a component.

**`tests/policy.tftest.hcl`** (S1; asserts on `output.cost_policy` and `output.tenants`): every key of 3.13 present
with its value; net budgets positive and summing to at most 100; `credit_treatment.alerting` `gross` and the gross
mapping as listed; `idle.period_days` 7; `guardrails.aws` and `.gcp` each exactly `[{budgets = [gross, net]}]`;
`guardrails.azure` has the budgets alternative and one with `quota_id` `FreeTrial_2014-09-01` and `spending_limit` `On`;
`expiry_cap_hours >= expiry_margin_hours > 0`; the count of `alerts.actual_percent` plus `alerts.forecast_percent` at
most 5, the per-budget limit that is tightest on Azure and in AWS's `CreateBudget`; `cost_report.after_end_margin_hours`
has exactly the keys `aws` and `gcp`; tenants exactly the five codes; no component equals a tenant code.

**`tests/sites.tftest.hcl`** runs `tests/helpers/all-sites`, which reads `sites.yaml` and calls the module for every
site (`for_each` over the site codes; stack `probe`), with one session record listing every site and a
`<site>-probe` session instance for each, and again for each slot-0 site with a create record and baseline instances.
Each call asks for two `generic` names: `vpc`, and `controlplane` with tenant `stream` and qualifier `abcd`. Asserts:
the covered sites equal the keys of `sites.yaml` (24 today, so a new site is covered automatically); every name
matches the hyphen form, starts with `pc-<site>-` and has at most 32 characters; every tag map has exactly the seven
keys, every value matches `tag_value` with at most 63 characters, `site` equals the site and `stack` equals
`<site>-probe`; session calls give a `utc-` expiry and baseline calls `idle`.

**`tests/limits.tftest.hcl`** runs `tests/helpers/limits`, which, for every type in `rules.yaml` and for `defaults`
(probed as `aws_vpc`), builds a name of exactly the maximum length in the type's form, padding with `a` (hyphen:
`pc-<site>-aaa…`; alnum: `pc<site>aaa…`; resource-group: `pc-<site>-aaa…`; fallback: `pc-<site>-aaa…-q`; node-pool:
`aaa…`; s3-account-regional: `pc-<site>-aaa…-123456789012-us-east-1-an`), at `aws1`, `az1`, `gcp1` or, for
`generic`, `mac1`, and one of the maximum plus one, and probes both.
Asserts: every maximum-length name is valid and every longer one invalid; and the design's table holds in
`rules.yaml`: maxima 32, 32, 64, 64, 63, 24, 24, 90, 63, 12, 40, 30, 30 and minima 3 (S3,
storage, Key Vault) and 6 (project, service account) for the 13 types of design 3.3, with `node_resource_group_max` 80
for AKS.

**`tests/examples.tftest.hcl`** runs `tests/helpers/example-runs`, which reads `contracts/examples/runs/session.yaml`
and `create.yaml` and calls the module for `aws1`/`network` (session) and for `aws0`/`account` and `aws0`/`bootstrap`
(create). Asserts: the session call's `expires` is `utc-20261216-0200`, the record's `expires_at` formatted, its
`session` `s-20261215-01` and `package` `aws-network`; `aws0-account` gives `persistent`, `idle`, generation
`r-20261212-01`; `aws0-bootstrap` generation `r-20261210-01`.

**`tests/tag-examples.tftest.hcl`** (stage 3) runs `tests/helpers/tag-examples`, which reads `tag-examples.yaml` and
passes every entry to the module's `probes` (metadata encoded with `jsonencode`) with S1. Asserts: every `valid` entry
gives true and every `invalid` one false, in each section; and every valid fallback name decodes to its `site` and
`stack`.

**`harness/*/tests/mocked.tftest.hcl`** (apply, mocked): `aws`: each resource's `tags` equals the module's tags for its
entry (the seven keys and `Name`), its name equals the module's name, the VPC's `Name` tag is `pc-aws1-vpc`, and the
bucket's `bucket_namespace` is `account-regional`; `azure`: the resource group's and storage account's `tags`
and names, the storage account's name matching `^pcaz0exports[0-9a-z]{4}$` with the subscription as `account_scope`; the role definition's and role assignment's `description` decode to `tags_by_tenant.platform`; the policy
assignment's `metadata` `jsondecode`s to it; the budget and export names decode to `az0` and `account`; `gcp`: the
project's `labels` (with `scope` `persist`) and `project_id`, the bucket's and dataset's `labels`, the network's `description` decoding to the
tags with `auto_create_subnetworks` false, and the budget's `display_name` decoding to `gcp0` and `account`.

### 3.17 Interfaces others rely on

- **Stacks:** call `module "naming" { source = "../../modules/naming" }` with `run_record =
  yamldecode(file(var.run_record_path))`, `site`, `stack` and `account_scope` from `contracts/accounts/<provider>.yaml`;
  take names from `names`, tags from `tags`, `tags_by_tenant` or `controller_tags`, and the fallbacks from
  `description_by_tenant` and `metadata_by_tenant`. Persistent stacks output `generation = module.naming.generation`.
  S3 buckets set `bucket_namespace = "account-regional"` and are created in their site's region from `sites.yaml`.
  Google provider blocks set `add_terraform_attribution_label = false` (3.11). A stack finds the active Google Cloud
  projects only by the project rule of 3.11: linked to the pinned billing account, labelled `project=polycloud` and the
  matching `scope`, exactly one per scope (decision 0011). Never write a tag or a name by hand (design 2.5).
- **Run tooling** (`cloud-credentials`, `session-lifecycle`, `lab-lifecycle`): write records per `run.schema.json`,
  listing every instance a run applies with its class and package from its `stack.yaml` and its generation (3.9);
  validate a record against the schema, whose class conditionals limit instances by kind, before starting the deploy
  container, so no state directory is mounted for an instance its kind may not apply; pass the record's path as
  `-var run_record_path=…`; record step results in `checks`.
- **`lab-lifecycle`:** resolves the placeholders in `stack.yaml` checks and lookups (3.5), and enforces at run time
  what the schema can't (section 9 item 13).
- **`plan-check`:** reads `infra/modules/naming/rules.yaml` for patterns, components, type rules, `forbidden`
  substrings and `extra_keys` (so it accepts `Name` on AWS only and `scope` on Google Cloud projects only), and is
  tested against `contracts/tag-examples.yaml`.
- **A package that adds a type** that isn't in `rules.yaml` and is globally unique, or whose characters or limits
  differ from `defaults`, first adds its row through the fast path, since `defaults` gives no suffix and the hyphen
  form.
- **Cleanup and cost report:** the seven keys, `Name` and `scope`, the description encoding, the metadata rule, the
  fallback form and the project rule of 3.11; the marking check of live resources of 3.11, which needs only the seven
  pairs and ignores `goog-` labels, Azure's metadata keys, and on AWS `aws:` and controller keys and `Name`. Both
  consider only projects linked to the pinned billing account and labelled `project=polycloud`: `cost-report` needs
  exactly one `persist` project, while `cleanup-gcp` handles every such project, any number per scope, none included,
  deleting `lab` before `persist` and reporting extra projects instead of stopping (3.11); `cost-policy.yaml`'s
  `cleanup`, `idle` and `cost_report` keys; `tenants.yaml`.
- **Account stacks:** `cost-policy.yaml`'s `budgets`, `alerts` and `credit_treatment`. `aws-account` creates its FOCUS
  export with hourly granularity (FOCUS 1.0, or FOCUS 1.2 set to hourly), which the AWS after-end margin needs (3.13).
- **Session gate:** `cost-policy.yaml`'s `guardrails`.
- **Go consumers of the schemas:** the profile of 3.4 and its error semantics.

## 4. Choices and values

**Versions** (exact; each release at least 7 days old, dated at its release page). HashiCorp's bulletin HCSEC-2026-64
(7 December 2026, updated 8 and 9 December) reports malicious activity in its CI from 5 December; third-party reports,
not the bulletin, say credentials left the provider repositories' CI: Aikido names the aws, azurerm and google
repositories [H2], and SafeDep the azurerm repository [H3]; the bulletin's 9 December update says HashiCorp's
providers "have been verified for release integrity", and the investigation is still open [H1]. Every HashiCorp
release below was published before 2026-12-05.

| Item | Version | Released | Source | Why |
|---|---|---|---|---|
| Terraform | 1.17.3 | 2026-12-02 | `containers/pins.yaml` | The `infra` image's version, required exactly |
| `hashicorp/aws` (harness `aws`) | 6.74.0 | 2026-11-23 | [P1] | The version the dev-images sample already pins |
| `hashicorp/azurerm` (harness `azure`) | 5.15.0 | 2026-11-24 | [P2] | 5.16.0 (2026-12-03) is too new to be sure of 7 days at planning; nothing in it is needed |
| `hashicorp/google` (harness `gcp`) | 8.12.0 | 2026-11-17 | [P3] | The latest release; 8.13.0's notes were still unmerged on 2026-12-08 |

**Other values** are given with their reasons where they are defined: the profile (3.4), schema fields (3.5), examples
(3.6), patterns, limits, components and types (3.7), inputs and outputs (3.8), expiry rules (3.9), forms and the
suffix (3.10), tag values and fallbacks (3.11), tenants and the cost policy (3.13).

**Before writing files, the coder confirms at the source** (V0): the three provider releases and dates above; that every
harness resource type and argument in 3.15 exists in its pinned provider's documentation, with each literal in the
form it documents (including `bucket_namespace` on `aws_s3_bucket`, `allowed_account_ids` on the AWS provider,
`tenant_id` on the azurerm provider in 5.15.0,
`add_terraform_attribution_label` on the Google provider in 8.12.0, and that the budget's `start_date` passes the
provider's validator); and, for Terraform 1.17,
output preconditions, `expect_failures` on outputs, `run` blocks with a `module` source, `mock_provider`, and the
functions `formatdate`, `timeadd`, `timecmp`, `parseint`, `fileset`, `trimprefix` and `strcontains` [T1–T6]. A
scratch module under `/tmp` in a `make dev-up` infra container (no network, no providers) also shows that a child
module's failing output precondition fails the plan when the root doesn't reference that output (3.8). Before running
`make -s terraform-lock-patch` in stage 3, the coder reads HCSEC-2026-64's latest update [H1] and stops and reports if
it names Terraform 1.17.3, any of the three provider releases, or any HashiCorp provider release as affected, or
changes its advice on releases already published. After it, the `hashes` of `hashicorp/aws` 6.74.0 in
`harness/aws/.terraform.lock.hcl` must equal those in `containers/infra/tests/terraform-sample/.terraform.lock.hcl`
(same version, same three platforms); any difference means the registry served different files for the same release,
and the coder stops and reports. The signer check reads only the `- Retrieved` lines that `terraform-lock-patch`
prints from `providers lock`, which downloads each package and skips the plugin cache. The lock writes cover four
modules with one provider each (the dev-images sample and the three harnesses), for three platforms each, so there
must be exactly 4 × 1 × 3 = 12 such lines, each ending `(signed by HashiCorp)`; any other count or signer stops the
coder. If any of this differs, the coder stops and
reports.

## 5. Skills the coder must load

`terraform`, `dev-containers`, `finops`, `aws`, `azure`, `gcp`, `security`.

## 6. Verification

QA runs, in this worktree, on the Mac:

| # | Check | Pass when |
|---|---|---|
| V1 | `make terraform-init` | Every module initialises against its committed lock: the naming module, `schema-check`, the five helpers, the three harnesses and the dev-images sample |
| V2 | `make terraform-fmt` and `make terraform-validate` | Both exit 0 |
| V3 | `make terraform-test` | Exit 0; the output shows every run of every file in 3.16 as `pass`, in `infra/modules/naming`, `infra/modules/naming/schema-check` and the three harnesses |
| V4 | `make lint` | Exit 0 over the new YAML |
| V5 | `make -s terraform-lock-patch > "$TMPDIR/lock.patch"`; then compare locks | The patch is empty: each harness lock holds hashes for darwin_arm64, linux_arm64 and linux_amd64. The `hashes` of `hashicorp/aws` 6.74.0 in `infra/modules/naming/harness/aws/.terraform.lock.hcl` equal those in `containers/infra/tests/terraform-sample/.terraform.lock.hcl`. The patch target's output has exactly 12 `- Retrieved` lines (4 lock files × 1 provider × 3 platforms), each ending `(signed by HashiCorp)` |
| V6 | No credentials, no state | V3's container is `terraform.mk`'s `-tf-test` run: `--network none`, the worktree read-only, no environment variables or credential mounts (`make -n terraform-test` shows the line); after V3, `git status --porcelain --ignored -- infra contracts` lists nothing new, so no `*.tfstate*` or `.terraform/` was written |
| V7 | Paths | `git diff --name-only main...HEAD` lists only paths in section 1, this plan (`docs/plans/naming-tags.md`) included |
| V8 | Reading | `rules.yaml` holds every row of design 3.3's table with its limits; every tag map has the seven keys of 3.4, plus only `Name` on AWS entries and `scope` on Google Cloud projects (owner-decisions-1 items 2 and 5); `cost-policy.yaml` matches 3.13; the schemas use only the profile; no example or fixture holds a secret or personal data (the budget contact is `owner@example.com`) |
| V9 | Secret scan | Every commit was made with `-c core.hooksPath=tools/secret-scan/hooks` and passed; `make secret-scan` reports zero findings |

**Evidence per criterion:**

| Criterion | Evidence |
|---|---|
| D1 | V1, V3 (`harness/{aws,azure,gcp}/tests/mocked.tftest.hcl`), V5, V6 |
| D2 | V3: `sites.tftest.hcl`; `limits.tftest.hcl`; the `longest_*`, `overlong_*` and `forbidden_project` runs of `names.tftest.hcl` and `names-persistent.tftest.hcl`; `tags.tftest.hcl` (`aws_name`, `no_name_elsewhere`) |
| D3 | V3: `suffix.tftest.hcl` |
| D4 | V3: `tags.tftest.hcl` (`session_tags`, `baseline_idle`, `bootstrap_idle`, `seconds_rounded`, `non_cloud_session`), `examples.tftest.hcl`, `inputs.tftest.hcl` |
| D5 | V3: `tags.tftest.hcl` round-trip runs; the three harnesses' description, metadata and name asserts; `tag-examples.tftest.hcl` |
| D6 | V3: `schemas.tftest.hcl`, `schema-check/tests/profile.tftest.hcl` |
| D7, D8 | V3: `policy.tftest.hcl`; V8 |
| COST-1 | D8: net budgets at most $100; gross alerts while credits last |
| COST-3 | D4: session expiry from the record, capped; `idle` only on persistent stacks |
| COST-5 | `expires` on every resource the module tags (D2, D4); per-cloud guardrails and the idle period in the policy (D7, D8); fallback marking for untaggable types (D5) |
| COST-6 | `session` and `site` tags on everything (D2); the run record's session window (D6) |
| OBS-7 | `site` and `tenant` tags (D2); `tenants.yaml` (`policy.tftest.hcl`) |
| CON-5 | `stack` and `expires` on everything, so the cleanup finds a lost state's resources (D2, D4) |
| PLAT-4 | The module and the stack schema, proven by D1 to D6 |

## 7. Cost

- **Billable:** nothing. The package is Terraform modules and files, tested offline with mocked providers.
- **Per hour:** $0 (estimate).
- **Spend request:** none; QA needs no account.
- **Teardown:** none in any cloud. Locally, the providers downloaded into the volume `polycloud-naming-tags-tf` (about
  1 GB, estimate) go with `make dev-clean` when the worktree is removed.

## 8. Security

- **Identities and permissions:** none. The module creates nothing and calls no API; the harnesses run only against
  mocks, offline.
- **Secrets:** none read or written. Account identifiers aren't secret [S35] (decision 0011): the module hashes
  `account_scope` into the suffix, and S3 bucket names contain the AWS account ID, as the account regional namespace
  requires (owner-decisions-1 item 4). Examples use documentation identifiers and `owner@example.com`.
- **Name squatting:** S3 names sit in the lab account's own namespace, so nobody else can take one first or after
  deletion [W2]. The other global names are computable from public inputs; one taken first only fails a create, since
  consumers find resources by tag (design 3.3).
- **Names and tags in public:** they appear in billing data, public CI logs and this repository (design 3.3). The
  module builds them only from closed sets (site codes, tenant codes, the component list) and pattern-checked tokens,
  so no personal data or free text can enter one; descriptions hold only the tag values.
- **Sign-in per stack:** the stack schema ties `sign_in` to provider and class (3.5), so a session or baseline stack
  can't declare AWS root and a Google Cloud session stack can't declare the owner (decision 0011, design 2.8).
- **Commands in `stack.yaml`:** the schema limits `cli` to the stack's own provider's CLIs, passes `args` as argv with no
  shell, and keeps `/`, `@`, `{` and `}` out of arguments except in eight closed placeholders, so no `file://`,
  `fileb://`, leading `@` or path with a `/` can be written; a bare file name still passes, resolved against the
  working directory, so `lab-lifecycle` runs checks in an empty one (item 13). It doesn't make a command read-only, and it can't stop arguments that
  switch identity or endpoint, or subcommands that install or configure code. `lab-lifecycle` enforces those (section
  9 item 13), with the security engineer consulted.
- **State mounts:** the run schema limits `instances` classes by kind, and the run tooling validates a record before it
  starts the deploy container, so no state directory is mounted for an instance its run may not apply (3.5, 3.17).
- **Cleanup safety:** the marking rules (3.11) decide what the cleanup may delete. Metadata accepts Azure's own keys,
  so a lab policy assignment is never mistaken for an unmarked one, and anything without a valid marking is only
  reported (design 3.8 class 1).
- **Supply chain:** three official HashiCorp providers, pinned exactly, verified against committed lock hashes at
  `init`; `validate` and `test` run with no network (dev-images 3.8). No third-party modules. HashiCorp's CI incident
  HCSEC-2026-64 is still under investigation [H1]: every HashiCorp release used here predates it (2026-12-05), V0 stops
  if a bulletin update names one as affected, the aws 6.74.0 hashes must match the dev-images sample's earlier lock
  (V5), and `terraform-lock-patch` must print exactly 12 `- Retrieved` lines, each `(signed by HashiCorp)` (V0, V5). The azurerm and google hashes are recorded here for the first time, so nothing earlier confirms them.
- **Commits** pass the secret-scan hooks; a finding stops the coder, who never adds a suppression unreviewed.

## 9. Risks and open questions

1. **Stack examples location:** resolved by owner-decisions-1 item 1 (option A). The three stack examples are files
   under `contracts/examples/stacks/` (3.5), read with `fileset` like the other examples (3.16).
2. **The HCL checker is the riskiest piece.** Its profile tests (3.16) cover every keyword. If Terraform can't express a
   step of 3.4 without recursion or an evaluation error, the coder stops and reports.
3. **Memory:** three mocked providers in one test could exceed the 3 GB `-tf-test` container, hence one harness per
   provider. If a harness test still exits 137, the coder reports it (the limit is dev-images').
4. **Azure export names:** Microsoft documents no character or length rule for Cost Management export names. The 3–64
   range comes from community modules, which word it "alphanumeric, without whitespace, 3 to 64 characters" but
   validate `^[a-zA-Z0-9-]{3,64}$`, hyphens included [A6]; hashicorp/terraform-provider-azurerm#20597 shows an export
   named `my-export` managed by azurerm [A10]. The fallback names here are at most 42 lowercase letters, digits and
   hyphens. `azure-account`'s cloud proof confirms a hyphenated name.
5. **Description length:** closed. The module writes at most 210 characters and the probe accepts at most 244 (3.11);
   Azure allows 2,048 for role-assignment and custom-role descriptions and recommends at most 512 [A7]; Google Cloud's
   description fields hold more than that (GCP review).
6. **Generation hand-off (design gap):** design 2.9 says persistent stacks take their generation from "the create run
   that builds them", but not how a later `create` run learns it. This plan puts it in the record (3.9);
   `lab-lifecycle` must read each persistent instance's `generation` output, and the identity and account packages
   must output it. Otherwise a second `create-all` would replace the Google Cloud projects. A new generation starts
   only when the inventory finds nothing with the instance's `stack` tag; an empty state whose resources still exist
   (a lost state, CON-5) stops the run before the apply and points to `make destroy CLOUD=<the instance's cloud>`
   (3.9).
7. **Package in `stack.yaml`:** design 3.6 doesn't list `package` among `stack.yaml`'s fields, but session stacks take
   `package` from the run record, and the tooling needs a source for it; the stack schema requires it (3.5).
8. **Billing currency:** Azure budget amounts and Google Cloud budgets (whose currency must match the billing
   account's `currencyCode` [G4]) are in the billing account's currency, not necessarily USD. The account packages
   should confirm each account's currency at sign-up and convert if it isn't USD.
9. **Functional Kubernetes tags** such as EKS subnet discovery tags (`kubernetes.io/role/elb` = `1`) break design 3.4's
   key and value rules. The cluster increment needs a named exception in `plan-check`, a design change.
10. **Session tooling rules** (for `session-lifecycle`): the module never reads the clock, so it would tag resources
    with an expiry already past if a record were reused. The tooling therefore refuses any apply that creates or
    changes resources (any non-destroy apply) under a record whose `expires_at` has passed. Session end always runs
    its destroy (`terraform destroy` is `apply -destroy` [T7]) and the leftover check under the session's own record,
    whatever its expiry, so a late `session-end` still records its leftovers, timings, cost and idle clock (design
    3.7); the module allows this. The tooling writes `expires_at` rounded down to the whole minute, and refuses at
    start a planned end later than `started_at + expiry_cap_hours` instead of letting the cap cut the session short
    (3.9).
11. **Closed lists in `rules.yaml`:** a later package that needs a new component, or brings in a type that is
    globally unique (`defaults` isn't global) or whose characters or limits differ from `defaults`, asks for a
    fast-path change to `rules.yaml` first.
12. **Label-less types without a description field:** Cloud NAT has none (GCP review); its router's description covers
    it. The network increment applies this.
13. **Checks and lookups at run time** (for `lab-lifecycle`, security engineer consulted): the schema can't make a
    command safe (3.5). `lab-lifecycle` must refuse a `cli` outside its stack's provider (the schema already does;
    defence in depth); run each check and lookup with only that stack's sign-in visible; allow only read-only
    operations, from an allowlist per CLI; refuse arguments that set identity, endpoint, file or configuration
    (`--profile`, `--account`, `--impersonate-service-account`, `--endpoint-url`, `--resource`, `--input`, and anything
    the schema's ARG pattern already rejects), and file-taking flags such as gcloud's `--flags-file`, which can set
    any flag from a file; refuse the `extension`, `alias`, `configure`, `config` and `components` subcommands; run
    each check and lookup in an empty working directory, so a bare file name reaches nothing, with standard input
    closed, so no CLI can wait for input, and for `bq` with `BIGQUERYRC` set to an empty file in the deploy container's
    generated CLI configuration (0011), because `bq` otherwise runs its first-run setup, which lists projects, may ask
    "Enter a selection" and prints to standard output (GCP review; reported behaviour, not measured); and stop before
    running a command when a placeholder has no value for the stack's
    provider, doesn't apply to that kind of entry, resolves to an empty value, or, for a project placeholder, matches
    no project or more than one under the project rule of 3.11. A placeholder is never replaced by an empty string.
14. **A persistent instance that lost one never-reusable name** (for `lab-lifecycle` and `gcp-identity`): the generation
    is per instance, and `gcp0-bootstrap` holds two project IDs. If a wipe's self-removal fails between deleting `lab`
    and `persist`, or a `create-all` cancels it there (design 2.3, 3.8), the state isn't set aside and the kept
    generation would recreate `lab` under its old, never-reusable ID, so the apply fails. Rule: when a refreshed
    persistent state no longer holds a resource whose name can't be reused, stop before the apply and direct the owner
    to `make destroy CLOUD=<the instance's cloud>` (`gcp` here), after which the instance is set aside and gets a new
    generation.
15. **Design worst case** (owner-decisions-1 item 3): the providers' budget cadence makes the "cleanup job down" worst
    case about 2 days, roughly $100 at $2 an hour, not design section 4's "about $50" (3.13). Google Cloud's alert
    usually comes first, at about 38 hours, roughly $76; but Google documents no upper limit on its cost-data delay
    [G11], so the bound is the latest AWS's alert can arrive, about 51 hours. Azure's own alert takes about 58 hours with data within 8–24 hours, and
    about 106 hours (4.4 days) on pay-as-you-go; so a forgotten Azure-only topology, which has no anomaly detection,
    costs about $71 by its first alert (estimates). The architect updates design section 4 and the section 5 risk row
    in the queued design amendment with these figures; this package states the real limits.
16. **Azure after-end check** (for `cost-report`): Azure exports are daily or monthly only [A9], so a session's Azure
    cost sits in one row for the whole UTC day and an hour margin can't express the after-end check. `cost-report`
    defines Azure's check in charge periods, for example by failing only on session-tagged cost in a day after the
    session's end day, read once that day's row is final.
17. **Design amendment items** recorded by owner-decisions-1 items 4 and 5 (for the architect): design 3.3 and decision
    0002 gain the S3 account regional form, and design 3.4 gains the `Name` tag on AWS and the `scope` label on Google
    Cloud projects (item 2).

## Sources

Design sources [S*n*] are those of `docs/architecture/foundations.md`. Checked on or after 2026-12-08:

| Ref | Fact | Source |
|---|---|---|
| T1 | Test files, `run` blocks with `module`, `expect_failures`, `variables` | https://developer.hashicorp.com/terraform/language/tests |
| T2 | `mock_provider` returns the provider's schema; no credentials | https://developer.hashicorp.com/terraform/language/tests/mocking |
| T3 | Output preconditions stop the plan | https://developer.hashicorp.com/terraform/language/block/output |
| T4 | `yamldecode` supports a subset of YAML 1.2; `!!timestamp` becomes an RFC 3339 string | https://developer.hashicorp.com/terraform/language/functions/yamldecode |
| T5 | `formatdate`, with literal text in single quotes | https://developer.hashicorp.com/terraform/language/functions/formatdate |
| T6 | `timecmp`, `timeadd` | https://developer.hashicorp.com/terraform/language/functions/timecmp, https://developer.hashicorp.com/terraform/language/functions/timeadd |
| T7 | `terraform destroy` is an alias for `terraform apply -destroy` (SRE review) | https://developer.hashicorp.com/terraform/cli/commands/destroy |
| H1 | HCSEC-2026-64: malicious activity in HashiCorp's CI from 5 December 2026; updated 8 December (signing key not exfiltrated, no unauthorized release signing found) and 9 December (HashiCorp's providers verified for release integrity); investigation open; precautions: lock files, official channels, no automated upgrades (security review) | https://discuss.hashicorp.com/t/hcsec-2026-64-security-update-regarding-hashicorp-ci-systems-updated-december-9-2026/78844 |
| H2 | Aikido's original report (7 December 2026), not HCSEC-2026-64: credentials left the CI of the aws, google and azurerm provider repositories (owner-decisions-1 item 6) | https://www.aikido.dev/blog/stolen-hashicorp-release-keys-users-at-risk |
| H3 | SafeDep's report, as relayed by The Hacker News: credentials left the azurerm provider repository's CI (round-6 reviews) | https://thehackernews.com/2026/12/hashicorp-urges-users-to-pause.html |
| J1 | JSON Schema draft 2020-12: core (`allOf`, `if`/`then`/`else`, `not`, `anyOf`, `properties`, `additionalProperties`, `propertyNames`, `items`) and validation (`type`, `enum`, `const`, `pattern` in ECMA-262, lengths, `required`) | https://json-schema.org/draft/2020-12/json-schema-core, https://json-schema.org/draft/2020-12/json-schema-validation |
| P1 | `hashicorp/aws` v6.74.0 published 2026-11-23 | https://github.com/hashicorp/terraform-provider-aws/releases/tag/v6.74.0 |
| P2 | `hashicorp/azurerm` v5.15.0 published 2026-11-24, v5.16.0 on 2026-12-03 | https://github.com/hashicorp/terraform-provider-azurerm/releases |
| P3 | `hashicorp/google` v8.12.0 published 2026-11-17 and latest on the registry; 8.13.0 release notes open on 2026-12-08 | https://github.com/hashicorp/terraform-provider-google/releases/tag/v8.12.0, https://github.com/hashicorp/terraform-provider-google/pull/31029 |
| A1 | Azure names: budgets 1–63 alphanumerics, hyphens, underscores; container registries 5–50 alphanumerics, global | https://learn.microsoft.com/en-us/azure/azure-resource-manager/management/resource-name-rules |
| A2 | Azure budgets: up to five notifications in total, actual and forecast together (Azure review, Budgets REST 2026-06-01 and the create-budgets tutorial) | https://learn.microsoft.com/en-us/rest/api/cost-management/budgets/get, https://learn.microsoft.com/en-us/azure/cost-management-billing/costs/tutorial-acm-create-budgets |
| A3 | Free Trial offer: quota ID `FreeTrial_2014-09-01` (MS-AZR-0044P) | https://learn.microsoft.com/en-us/azure/cost-management-billing/costs/understand-cost-mgt-data |
| A5 | Policy assignment metadata gains `createdBy`, `createdOn`, and `updatedBy`, `updatedOn` as `null` on a new assignment | https://learn.microsoft.com/en-us/azure/governance/policy/assign-policy-azurecli, https://learn.microsoft.com/en-us/azure/governance/policy/concepts/assignment-structure |
| A6 | Unofficial export name rule: community modules validate `^[a-zA-Z0-9-]{3,64}$` ("alphanumeric, without whitespace, 3 to 64 characters") | https://github.com/IAmFrench/terraform-azurerm-billing-export/blob/main/variables.tf |
| A7 | Azure descriptions: role assignments and custom roles allow 2,048 characters, recommended at most 512 | https://learn.microsoft.com/en-us/azure/role-based-access-control/conditions-faq, https://learn.microsoft.com/en-us/azure/role-based-access-control/custom-roles |
| A8 | Azure cost data for pay-as-you-go subscriptions can be up to 72 hours late (SRE review) | https://learn.microsoft.com/en-us/azure/cost-management-billing/costs/understand-cost-mgt-data |
| A9 | Azure export granularity is `Daily` or `Monthly` (SRE review) | https://learn.microsoft.com/en-us/rest/api/cost-management/exports/get?view=rest-cost-management-2026-06-01 |
| A10 | A Cost Management export named `my-export` exists and is managed by azurerm | https://github.com/hashicorp/terraform-provider-azurerm/issues/20597 |
| A11 | Subscription budget `start_date`: RFC 3339, the first of a month, "Future start date should not be more than twelve months"; a past date within the time grain is an API rule (Azure review) | https://registry.terraform.io/providers/hashicorp/azurerm/latest/docs/resources/consumption_budget_subscription, https://learn.microsoft.com/en-us/rest/api/cost-management/budgets/create-or-update |
| G1 | Budget `displayName` at most 60 characters | https://cloud.google.com/billing/docs/reference/budget/rest/v1/billingAccounts.budgets |
| G2 | Cloud Storage bucket names 3–63 characters, global, publicly visible | https://docs.cloud.google.com/storage/docs/buckets |
| G3 | BigQuery dataset IDs: letters, digits, underscores, up to 1,024 characters | https://docs.cloud.google.com/bigquery/docs/datasets |
| G4 | Billing account IDs have the form `012345-567890-ABCDEF`; a billing account has a `currencyCode` | https://docs.cloud.google.com/billing/docs/reference/rest/v1/billingAccounts |
| G5 | FOCUS export dataset `gcp_billing_immutable_<billing account with underscores>_<location in lowercase>`, for example `gcp_billing_immutable_010101_F0FFF0_61C528_us` (plan reviewer and GCP reviews) | https://docs.cloud.google.com/billing/docs/how-to/export-data-bigquery-tables/focus-export |
| G7 | A billing account ID is an 18-character alphanumeric value, for example `010101-F0FFF0-10XX01` (GCP review) | https://docs.cloud.google.com/billing/docs/how-to/find-billing-account-id |
| G8 | Custom role IDs: letters, digits, `_` and `.`, 3 to 64 characters, no `-`; a deleted ID stays reserved 7 to 37 days (GCP review) | https://docs.cloud.google.com/iam/docs/reference/rest/v1/projects.roles/create, https://registry.terraform.io/providers/hashicorp/google/latest/docs/resources/google_project_iam_custom_role |
| G9 | The Google provider adds `goog-terraform-provisioned` to new labelled resources since 6.0.0, unless `add_terraform_attribution_label = false`; GKE adds `goog-` labels to its VMs and disks (GCP review) | https://registry.terraform.io/providers/hashicorp/google/latest/docs/guides/version_6_upgrade, https://docs.cloud.google.com/kubernetes-engine/docs/how-to/creating-managing-labels |
| G10 | Without an organization, a project owner can grant others non-owner roles with no invitation; only Owner needs one (security review) | https://cloud.google.com/resource-manager/reference/rest/v1/projects/setIamPolicy, https://docs.cloud.google.com/iam/docs/granting-changing-revoking-access |
| G11 | Cloud Billing: calculating actual spend "typically takes up to 24 hours"; cost data "typically ... within a day, but can sometimes take more than 24 hours", delays that "also impact budget alerts"; budget notifications are sent "multiple times per day" (SRE and GCP reviews) | https://docs.cloud.google.com/billing/docs/how-to/budget-api-overview, https://docs.cloud.google.com/billing/docs/how-to/export-data-bigquery-tables/standard-usage, https://docs.cloud.google.com/billing/docs/how-to/budgets-programmatic-notifications |
| G6 | Project IDs can't contain restricted strings such as `google` and `ssl`; `projects.create` also refuses `null` and `undefined` (GCP review) | https://docs.cloud.google.com/resource-manager/docs/creating-managing-projects |
| W1 | AWS budgets: up to ten notifications per budget, five through `CreateBudget`; `AccountId` is 12 digits | https://docs.aws.amazon.com/aws-cost-management/latest/APIReference/API_budgets_Notification.html, https://docs.aws.amazon.com/aws-cost-management/latest/APIReference/API_budgets_CreateBudget.html |
| W2 | S3 account regional namespaces: only the owning account creates buckets in it and a deleted name stays reserved for it; names end `-<account ID>-<region code>-an` within 63 characters; `bucket_namespace = "account-regional"` from `hashicorp/aws` 6.37.0 (AWS review) | https://docs.aws.amazon.com/AmazonS3/latest/userguide/gpbucketnamespaces.html, https://docs.aws.amazon.com/AmazonS3/latest/userguide/bucketnamingrules.html, https://registry.terraform.io/providers/hashicorp/aws/latest/docs/resources/s3_bucket |
| W3 | AWS budgets refresh up to three times a day, 8–12 hours apart (SRE review); forecasts need about 5 weeks of data (AWS review) | https://docs.aws.amazon.com/cost-management/latest/userguide/budgets-managing-costs.html, https://docs.aws.amazon.com/cost-management/latest/userguide/budgets-best-practices.html |
| W4 | AWS FOCUS 1.0 exports are hourly; FOCUS 1.2 exports offer hourly, daily or monthly granularity, fixed at creation (SRE and AWS reviews) | https://docs.aws.amazon.com/cur/latest/userguide/table-dictionary-focus-1-2-migrating.html, https://docs.aws.amazon.com/cur/latest/userguide/dataexports-create-standard.html |
| W5 | Karpenter tags the instances, volumes and launch templates it creates with its own `Name`, `karpenter.sh/…`, `karpenter.k8s.aws/…`, `kubernetes.io/cluster/…` and `eks:eks-cluster-name` keys, merged with `spec.tags` (AWS review); the `aws:` prefix is reserved for AWS's own tags [S1] | https://karpenter.sh/docs/concepts/nodeclasses/ |
