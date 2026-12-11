# 0008. Cost guardrails: cleanup on GitHub Actions, gross budgets, FOCUS-based session cost

- **Status:** accepted (revised in fix rounds 8 and 12, 2026-12-09; amended in design amendment 1, December 2026:
  the cost-data lag on Azure pay-as-you-go and the budget alert delays it causes, from the `naming-tags` plan,
  section 3.13 and section 9 item 15)
- **Date:** December 2026
- **Design:** [foundations](../architecture/foundations.md), sections 2.7, 3.7, 3.8 and 3.9

## Context

- COST-5 asks for:
  - budgets and alerts in every cloud;
  - an expiry on every resource, with automatic deletion;
  - a leftover check after each teardown;
  - since O-1, deletion of everything after 7 idle days (decision 0012).

  COST-6 asks for cost per session and per site.
- A forgotten resource is most likely when the owner has closed the Mac. Cleanup must not depend on the Mac or
  on Terraform state (CON-5).
- Cost data lags by hours to a day, and up to 72 hours on Azure pay-as-you-go, so a budget alert can take about
  2 days for the full topology and up to about 4.4 days for Azure alone (design 2.7, section 4).
- Budgets include credits by default:
  - AWS `IncludeCredit` defaults to true;
  - Google Cloud includes all credits by default;
  - Azure's cost data doesn't factor in credits at all.

  While credits last, a net budget sees about $0.
- GitHub disables scheduled workflows after 60 days without activity in a public repository. Run logs are public.
- Free features:
  - GitHub's standard runners, for public repositories;
  - AWS Budgets without actions, AWS Cost Anomaly Detection and AWS Resource Explorer;
  - Azure Cost Management;
  - Google Cloud budgets and anomaly detection, and Cloud Asset Inventory.
- All three providers export cost data in FOCUS format. Google Cloud's FOCUS export is in Preview.

## Decision

- **Six layers:**
  1. prevent: the plan check, account pinning, Azure Policy, region limits;
  2. delete on time: the hourly cleanup;
  3. delete when idle: the wipe (0012);
  4. verify: the leftover check, and the next-day after-end check;
  5. detect: gross and net budgets, plus anomaly alerts on AWS (a services monitor in the baseline, deleted by the wipe like any alert) and
     Google Cloud (on by default). Azure has none: onboarding is a portal step, and its model needs 60 days of
     usage, longer than the trial credit;
  6. cap where offered: the trials' limits.
- **The cleanup job** is a Go core plus one adapter binary per cloud. The adapters implement `inventory` and
  `delete` per `contracts/inventory-record.schema.json`. A scheduled GitHub Actions workflow on the default branch
  runs them hourly.
  - One job builds the binaries without credentials. Another runs them in the GitHub environment `cleanup`, which
    is limited to the default branch.
  - Each cloud's federated trust is exactly that environment's OIDC subject. The AWS cleanup role also trusts the
    owner IAM user with MFA, for the leftover check.
  - The workflow has a concurrency group, so its runs never overlap.
- **Hourly classes,** in order:
  1. exclusions (what existed before the lab, or what the provider owns) first;
  2. then `expires=idle`, which is kept;
  3. then expired session resources, which are deleted;
  4. then resources with no expiry, which are deleted only if they are of a billable type in a session scope.
- **Deletion switch:** one per cloud, shipped off. It is set on once, after the adapter's first dry run against the
  real account passes.
- **The session gate** reads only run metadata (conclusion and time) and the switch at the run's `head_sha`, never
  logs.
  - Each session start, and each `create-all`, first enables the cleanup workflow through the API, which turns it
    back on if GitHub disabled it for inactivity. The gate then requires the workflow to be active.
  - No push is required. GitHub doesn't document whether this resets its 60-day timer.
- **Budgets:** one gross budget per cloud that alerts before credits (AWS `IncludeCredit=false`, Google Cloud
  `EXCLUDE_ALL_CREDITS`; Azure is gross by nature), plus a net budget for COST-1.
  - If the Azure Free Trial offer doesn't support budgets, its spending limit is the Azure guardrail during the
    trial.
- **Public logs:** only mode lines, counts, lab resource names, and hashed IDs for anything else. No reports or
  inventory data are uploaded. The only artefact is the build job's archive of binaries, kept for one day and
  checked by digest in the run job. A run fails if a listed cloud has no adapter.
- **Session cost** comes from each provider's FOCUS export, grouped by the `session`, `site` and `tenant` tags. For
  Google Cloud, the generally available standard export is the fallback.

## Alternatives

- **Cloud-native schedulers in each cloud:** independent of GitHub, but three implementations, and persistent
  compute that the idle wipe would then have to remove.
- **A cron job on the homelab:** it puts lab credentials next to personal services (SEC-9).
- **Net budgets only:** they stay silent for as long as credits last, which is exactly when the lab runs.
- **Reading the run's mode from its logs:** log downloads may need a token. Metadata and file contents don't.
- **One cleanup package for all three clouds:** too large for one coder.

## Consequences

- GitHub is a shared service for the cost guardrails. This is accepted, because it never affects serving traffic.
- Each cloud reaches enforced deletion once its adapter's switch is on, and sessions can't start in it before then.
- The cleanup identity on a public repository's CI can wipe the lab by design, but it can't create billable
  resources, and it can't grant or widen access to reach an identity that can. It changes no trust, its own
  included, and its Azure role assignment can never delete the owner's assignments (design 2.8).
- Cost Explorer API calls are billed per request. The hourly mode makes none. `activate-tags`, a `create` run
  that applies `aws0-account`, and the wipe make a few: under $0.10 a month, plus about $0.10 a wipe (design
  section 4).
- The cost report is final only a day or two after a session.
