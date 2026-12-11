# Foundations

**Status:** proposed, revised in fix round 13 (2026-12-09), after the owner's decisions O-1 to O-4. Decision records
0009 to 0013 record all owner and delegated decisions. No decisions are pending. Amended in design amendment 1
(December 2026) with the decisions taken while planning and building the first packages, each with its source
(section 7).

The first architecture increment: the repository layout, names, tags, address plan, dev container images, identities,
the lab's lifecycle (one command to build, one to destroy, deletion after 7 idle days) and the cost guardrails that
every later increment builds on.

- The lab is short-term: it is finished once, then never touched again. This design is built for that horizon, not for
  years of operation.
- Nothing runs between sessions.
- Almost all of this increment can be built and proven before any cloud account exists (COST-8).

Facts that change are cited as [S*n*] and listed under [Sources](#sources), checked in December 2026.

## 1. Goal

### Covered

| ID | How this increment covers it |
|---|---|
| REPO-1 | CI, the scheduled cleanup job and the images live on GitHub. Pushing stays the owner's call. |
| REPO-3 | Everything with an API is code: account settings, budgets, identities and GitHub settings. The only manual steps are those with no API at all, listed with sources in 2.12. |
| REPO-4 | Images are pinned by digest, tools by version and checksum, GitHub Actions by commit SHA. `pin-check` proves every pin file named in its package, and the 7-day minimum release age. |
| REPO-5 | Secrets are scanned for in a container by a pre-commit hook (staged changes) and a pre-push hook (unpushed commits), which every `git commit` and `git push` passes as `-c core.hooksPath=tools/secret-scan/hooks` under the `AGENTS.md` commit rule, and by CI over the full history. GitHub's own secret scanning and push protection are on. `.gitignore` keeps state, plans and build output out. |
| REPO-7 | Dev containers get no credentials, no state and no network. The deploy container is the one exception for cloud credentials, one per run. On 2026-12-10 the owner allowed two more exceptions: `pin-check`'s read-only GitHub token in CI, and its fenced network on the Mac. The short-lived GHCR push tokens that `images.yml`'s BuildKit builder receives aren't an owner's exception: they are existing merged behaviour, named in the `pin-check` plan (section 3.14). All three are in 3.10. |
| REPO-8 | `make create-all` builds the whole lab from empty accounts. `make destroy-all` takes it back to empty accounts. The idle deletion uses the same destroy path (2.3). |
| PLAT-4 | Every cloud resource, and every GitHub setting with an API, is in a Terraform stack (3.6). |
| NET-5 | The top-level address plan (3.5), with no overlaps between sites or with the personal homelab. |
| TOP-1 | The site registry names all four providers (3.2). |
| TOP-2 | Two regions per cloud, three zones each, with room for four region slots (3.2, 3.5, 0009). |
| TOP-3 | The bare-metal site `bm1` and the edge site `mac1` get their own ranges, separate from the personal cluster. |
| COST-1 | Per-cloud monthly budgets that add up to at most $100 after credits, plus alerts on gross cost before credits. |
| COST-3 | Session stacks are destroyed at session end (3.7). Everything else goes in the idle deletion (2.3). |
| COST-4 | What persists is estimated at under $0.50 a month (section 4), and it exists for at most 7 idle days. |
| COST-5 | The guardrails in 2.7: <ul><li>budgets and alerts in every cloud;</li><li>an `expires` tag on every resource, deleted on time;</li><li>a leftover check after teardown, and a next-day cost check;</li><li>deletion of everything after 7 days without a session, with the guardrails and the cleanup identity last.</li></ul>COST-5 names its two exceptions, an inert AWS role and an unassigned Azure role definition, which are listed in 3.8. Provider-owned objects, such as AWS service-linked roles, aren't lab resources and aren't exceptions (3.8). |
| COST-6 | A session ID on every resource and a per-session, per-site cost report from each provider's cost export (3.9). |
| COST-7 | The guardrails use only free features. The few Cost Explorer API calls they make are billed, estimated at under $0.10 a month plus about $0.10 a wipe, and kept out of the hourly mode (section 4). |
| COST-8 | What can be proven before an account exists, and the order to open the accounts in (section 4). |
| OBS-7 | `site` and `tenant` tags on everything, and per-site and per-tenant lines in the cost report. |
| SEC-2 | No long-lived credentials. The identity chain in 2.8 combines GitHub OIDC for the cleanup job, short-lived interactive sign-ins inside the deploy container, and keyless image signing. |
| SEC-9 | The address plan excludes every homelab range. The lab's account identifiers are pinned and checked before every plan and apply, and its CLI configuration exists only inside the deploy container (0011). |
| CON-1 | Images are built for arm64 and amd64. Containers have CPU and memory limits. |
| CON-2 | One AWS account on the Paid plan, one Azure subscription, one Google Cloud billing account. |
| CON-3 | Nothing here runs on the homelab, and the lab's ranges never overlap the personal cluster's. |
| CON-5 | State stays per stack instance on the Mac, and only the deploy container mounts it. The `stack` and `expires` tags let the cleanup job find everything a lost state tracked. State survives a wipe, and the next build reconciles it with what still exists (2.3). |

### Requirements changed by the owner's decisions

These requirements were edited in `docs/requirements.md` (and principle 4 in `docs/objective.md`) to match O-1 to
O-3, keeping the active period as strict as before:

- **COST-3, COST-4 and COST-5:** everything is deleted after 7 idle days. COST-5 names its two exceptions, the inert
  AWS cleanup role and the unassigned Azure cleanup role definition, as decided by the orchestrator under the
  owner's agreement to these changes. No design leaves nothing on Azure (3.8). One clause also says that
  provider-owned objects aren't lab resources and aren't exceptions, as the orchestrator decided.
- **DR-3:** every backup copy is deleted with the lab, so the immutable copy's retention is no longer than the idle
  period.
- **DR-4 and DR-8:** after an idle deletion, the next session starts from fresh synthetic data.
- **REPO-3:** everything with an API is code.
- **REPO-7:** the deploy container's credentials and mounts.
- **REPO-8 (new):** one command to build everything, and one to destroy everything.

### Deferred in part

- **TOP-2, TOP-3:** the networks and clusters themselves come in the network and cluster increments. This
  increment fixes only the slots, regions, zones and ranges.
- **PLAT-4:** configuration as code for virtual machines comes with the older-estate increment (TOP-5). There are
  no VMs yet.
- **OBS-7:** splitting the cost of a shared cluster by tenant needs in-cluster allocation, so it comes with the
  observability increment. Here, only resources dedicated to a tenant are split.
- **COST-7:** spot capacity and per-test paid features come with the cluster and workload increments.
- **SEC-2:** workload identity and the secret manager come with the platform and security increments. Here, only
  the operator, CI and apply credentials.
- **NET-5:** per-zone subnets belong to the `address-plan` package below. The overlay's own addressing comes with
  the overlay increment, inside the range reserved here.
- **REPO-8:** in this increment, "the whole lab" is the identity, baseline and GitHub stacks. Each later increment
  registers its stacks with the same commands (3.6).
- **DR-3:** the immutable copy's short retention belongs to the DR increment. This design only fixes the limit.

## 2. Design

### 2.1 What runs where

| Where | What runs | When |
|---|---|---|
| Mac, host | Only these: git and signing, `make`, the Apple `container` CLI, colima with the Docker CLI, kind and talosctl. `make` targets only call these tools. Never Terraform, a cloud CLI or a cloud credential. | Always |
| Mac, dev containers (Apple `container` CLI) | Builds, tests, `terraform fmt`, `terraform init -backend=false`, `validate` and `test` with mocked providers, and the project tools against fixtures. No credentials, no state and no network: only the one-shot runs listed in 3.10 have one. | Per work package |
| Mac, deploy container (0010) | Interactive sign-ins, the lab identity check, `terraform plan`, `apply` and `destroy`, the leftover check, the cost report, and the wipe when the owner runs `destroy-all` | One container per run (3.7), removed when the run ends |
| GitHub Actions | CI checks, image builds for both architectures, and the hourly cleanup job, which runs the idle wipe when it is due | On push, and hourly |
| GitHub repository settings | The `cleanup` environment, secret scanning, Actions permissions, and the variable `LAB_LAST_SESSION_AT` (the idle clock) | Managed as code. Kept after a wipe. |
| GitHub Container Registry | The dev images. `images.yml` publishes them with its `GITHUB_TOKEN`, so they inherit the public repository's visibility [S53], and the Mac pulls them anonymously, with no GitHub token [S46]. | Free for public packages [S13]. Kept after a wipe. |
| Each cloud, persistent scope | Identities, budgets, alerts, anomaly detection, cost exports, and region and tag policies | From `create-all` until a wipe, at most 7 idle days |
| Each cloud, session scope | Nothing in this increment | Sessions only |
| Homelab | Nothing in this increment. Its ranges are reserved in the address plan. | Never |

### 2.2 Big choices

Each one has a decision record in `docs/decisions/`.

- **Layout by kind of artefact, one owner per path** (0001): packages that run in parallel never touch the same
  file. Shared entry points (the Makefile, CI) are split into one fragment or workflow per package.
- **Machine-readable contracts in `contracts/`, each schema owned by an early package** (0001): later packages
  only fill in values.
- **Site codes are provider plus slot, such as `aws1`** (0002): names, tags and addresses survive a change of
  region. Each resource type's own name limit is enforced.
- **One tag scheme that fits the strictest provider** (0003): lowercase values that start with a letter fit
  Google Cloud's project labels, so they fit everywhere.
- **Session resources expire with their session, everything else with the lab** (0003, 0012).
- **Only `10.0.0.0/8`, one `/12` per provider** (0004): no provider default and no homelab range can collide
  silently. Google Cloud's auto-mode range is ruled out by requiring custom-mode VPCs (3.5).
- **Stacks are classed as bootstrap, baseline or session, and each declares itself in a `stack.yaml`** (0005).
  Stacks find each other by name or tag, and only the deploy container sees state.
- **One image per toolchain, plus `infra`, with every pin checked** (0006).
- **Project tools are written in Go** (0007).
- **The cleanup job runs on GitHub Actions with OIDC, as a core plus one adapter per cloud** (0008). It deletes
  expired session resources hourly, and when there is no expiry it deletes only known billable types.
- **One command builds the lab, one destroys it, and the lab deletes itself after 7 idle days** (0012). The idle
  deletion and `destroy-all` run the same wipe.
- **No manual setup: anything with an API is code** (0013). Section 2.12 is the complete list of steps that have no
  API.
- **A per-cloud identity chain, with root only where AWS requires it** (0010, 0011).
- **Regions: slot 1 in Northern Virginia, slot 2 in the Midwest** (0009, decided).
- **Apply runs in a separate deploy container, one per run, with short-lived credentials** (0010, decided).

### 2.3 Lab lifecycle

- **`make create-all` builds the whole lab from empty accounts** (REPO-8). `make create CLOUD=<c>` does one cloud
  (and, from later increments, `SITE=<s>` does one site). The first-time `make apply` runs (section 4) are `create`
  runs too.
- **Every `create` run starts with the same actions, in this order,** owned by `cloud-credentials`:
  1. sign in to GitHub;
  2. set the idle clock `LAB_LAST_SESSION_AT`;
  3. update `LAB_ACTIVE_CLOUDS`. If the lab is idle or wiped, the list is replaced with the run's own clouds;
     otherwise the run's clouds are added;
  4. wait for any in-progress cleanup run to finish, or cancel it. `cleanup.yml` has a concurrency group, so
     runs never overlap.

  Nothing is applied before these four steps.
- **Then, once for all clouds,** `create-all` applies the GitHub settings stack `gh0-repository` before any
  bootstrap stack, so the `cleanup` environment's branch policy exists before any identity trusts it. A bootstrap
  apply refuses while that policy is missing.
- **Then, for each cloud:**
  1. refuse to start unless `contracts/accounts/<cloud>.yaml` holds the lab's identifiers;
  2. sign the owner in, interactively (2.8);
  3. on Google Cloud, check the remaining project quota *before* the bootstrap apply creates projects. It counts the
     account's projects, including those pending deletion, which still count [S19]. If a project can't be created,
     it stops and points to the request in 2.12 item 9;
  4. take each stack instance in turn, the bootstrap stack (identities) first, then the baseline stack (budgets,
     exports, policies). For each one:
     1. run its `before` steps: no-API steps and the adopt lookup, as its `stack.yaml` declares them (3.6);
     2. reconcile its local state with what still exists, signed in as its apply will be. So on AWS,
        `aws0-account` is reconciled with the baseline role only after `aws0-bootstrap` is applied and the
        owner-user step has run, which recreate that role and user after a wipe. The state stays on the Mac
        through a wipe (O-1), and it may still list deleted resources:
        - if none of the resources in a state still exist (checked by the inventory, using the `stack` tag), the
          state file is set aside next to it as `terraform.tfstate.wiped-<run-id>`, and the instance starts from
          empty state. Nothing is deleted, and the set-aside file follows the same rules as any state;
        - otherwise, the normal plan refreshes the state: Terraform drops the resources that are gone and creates
          them again. One example is AWS's inert role after an idle wipe, which is updated in place;
     3. apply it;
     4. run its `after` steps.

     `lab-lifecycle` pauses only for no-API steps whose check fails:
     - Cost Explorer comes *before* `aws0-account`, which needs it;
     - the two billing exports come *after* `gcp0-account`, whose dataset the standard export needs. Their check
       is one that passes at once: the FOCUS linked dataset exists in the `persist` project. Rows arrive only hours
       later, so whether both exports deliver is checked by the next `close` or `session` run (3.9).
- **Last,** `create-all` enables the cleanup workflow through the GitHub API [S45], dispatches one run and waits until
  it succeeds with deletion on for every cloud. Then it applies the session stacks of later increments, under a
  session run.
- **`make destroy-all` takes the lab back to empty accounts** (`make destroy CLOUD=<c>` does one cloud). It runs the
  cleanup tool in wipe mode (3.8) from the deploy container, with the owner signed in:
  - on AWS as root, so nothing is left;
  - on Azure and Google Cloud as the owner.

  Then it disables the cleanup workflow. It leaves the local states on the Mac, and the next `create-all`
  reconciles them (step 4).
- **The idle wipe:**
  - The cleanup job compares the idle clock `LAB_LAST_SESSION_AT` (a GitHub repository variable, written at every
    session start and end) with the cost policy's idle period of 7 days.
  - Once the period has passed, it runs the same wipe in every cloud, unattended, through its federated
    identities.
  - When every cloud is empty apart from the cleanup identities and the objects the cleanup excludes or only
    reports (3.8 class 1), one run removes the identities and disables its own
    workflow [S45], even if a removal step fails (3.8).
  - The wipe deletes everything the lab created, including customer-owned resources the providers made on the
    lab's behalf, such as `NetworkWatcherRG`. Objects a provider creates and owns itself, such as AWS
    service-linked roles, aren't lab resources: the wipe and the leftover check exclude them by a fixed rule, and
    self-removal never waits on them (3.8).
  - Its order is fixed:
    1. session resources;
    2. persistent data and exports;
    3. budgets, alerts and policies, including AWS's anomaly subscription and then its monitor. Google Cloud's
       anomaly alerts have no API (3.8), and the design sets none on Azure;
    4. the inventory resources the retries rely on: AWS Resource Explorer's local index and view in each region.
       They go this late so that hourly retries can still find what's left. The lab has no aggregator index,
       because AWS refuses a new one for 24 hours after one is deleted [S12a], which would break a rebuild soon
       after a wipe (3.8);
    5. the lab's other identities. On AWS this includes the owner IAM user's login profile and virtual MFA device:
       the device is deactivated, the user deleted, then `DeleteVirtualMFADevice` is called, since the device is
       its own IAM resource and in no Terraform state. Policies are detached from, and inline policies deleted on,
       every lab role and user before they are deleted;
    6. the cleanup job's own trust;
    7. last, its own identity.
- **Scope of the wipe:**
  - **Covered:** every cloud provider (AWS, Azure, Google Cloud, and any paid provider added later).
  - **Kept:**
    - the GitHub repository, its settings and variables, and its images in GHCR: they are what the lab is rebuilt
      from, they cost nothing, and they hold no credentials;
    - the local Terraform state on the Mac, which the next build reconciles (step 4 above).
  - **Not reached:** the homelab and the Mac, because GitHub can't reach them (SEC-9). Session end destroys their
    lab clusters anyway.
- **What persists between sessions,** and only for at most 7 idle days: identities, the baseline, backups (DR
  increment), and later DNS. After a wipe, the next session starts from fresh synthetic data (DR-4, DR-8).

### 2.4 Repository and conventions

- The repository is organised by kind of artefact: infrastructure, cluster definitions, GitOps, workloads,
  experiments, evidence and tools (3.1).
- Infrastructure code is per provider and stack. Sites are stack *instances*, not directories: adding a region is
  a new instance with values from `contracts/sites.yaml`, not new code.
- **Where conventions live:**
  - the reasons: this design and its decision records;
  - exact values: `contracts/` and the pin files in `containers/`, which the code reads, so the code stays the
    source of truth;
  - rules for agents: the skills (`terraform`, `finops`, `network`, `dev-containers`, `bare-metal`). Updates to
    them are proposed in the handback, for the orchestrator to apply.

### 2.5 Naming and tags

- One naming module (`infra/modules/naming`) computes every name and every tag for AWS, Azure and Google Cloud.
  Stacks never write tags by hand.
- **Names are for people. Tags are for machines:** the cleanup job, the leftover check and the cost report rely
  on tags, not on parsing names, wherever a type takes tags.
- Where a provider can't tag a resource, the fallback is fixed per type (3.4): containment in a tagged parent, the
  same pairs in a `description` or `metadata` field, or, for budgets and exports that have neither, the scheme's
  `pc-` name prefix. These are the only places names are read.

### 2.6 Address plan

- The lab uses only `10.0.0.0/8`. The homelab LAN (`192.168.1.0/24`), the Mac's container networks (in
  `172.16.0.0/12` and `192.168.0.0/16`) and the personal tailnet (`100.64.0.0/10`) lie outside it by
  construction.
- **Three `/12`s inside `10.0.0.0/8` are excluded:**
  - `10.0.0.0/12`, where many provider and tool defaults live;
  - `10.96.0.0/12`, the personal homelab's services;
  - `10.240.0.0/12`, which holds the personal homelab's pods.
- Every cluster sets its own pod and service ranges explicitly, so no default is ever used.
- **Each site slot gets a `/14`:** one `/16` each for nodes, pods and services, and one in reserve.
  - A `/16` of pods fits 256 nodes at a `/24` per node, the per-node size on AKS overlay and GKE [S16][S17].
- Pod and service ranges are unique across all sites, as Cilium Cluster Mesh and Istio multi-cluster expect.

### 2.7 Cost guardrails

Six layers, with the cheapest and fastest first:

1. **Prevent.**
   - The plan check refuses a plan with any of:
     - a missing tag or a bad name;
     - a session expiry past its cap, or `expires=idle` in a session stack;
     - bootstrap, baseline and session resources in one stack;
     - a provider without the lab's pinned identifiers.
   - The deploy container checks the signed-in identity before every plan and apply (0011).
   - Azure Policy denies resources without the mandatory tags, where the type supports tags [S24]. It exempts the
     resource groups Azure creates itself.
   - AWS's deploy role is limited to the chosen regions [S23], and Azure Policy limits locations for every principal.
2. **Delete on time.**
   - Each hourly cleanup run deletes expired session resources.
   - It also deletes session-scope resources with no expiry, but only those of known billable types.
3. **Delete when idle.** After 7 days without a session, the wipe removes everything (2.3).
4. **Verify.**
   - Session end runs destroy, then the leftover check, across every region of every account.
   - The next day, `session-close` runs the measured cost report and the after-end check.
5. **Detect.**
   - **Budgets:** per cloud, a monthly budget on *gross* cost before credits, so spend is visible while credits
     last, plus one on net cost for COST-1. The credit treatment is a field of the cost policy:
     - AWS budgets include credits by default, so they set `IncludeCredit=false` [S44];
     - Google Cloud budgets subtract all credits by default, so they set `EXCLUDE_ALL_CREDITS` [S44];
     - Azure's cost data doesn't factor in credits, so its budgets are already gross [S44].
   - **Azure Free Trial:** the offer is in Cost Management's supported list, but community answers say budgets
     can't be created on it. `azure-account` checks this. If they can't, the free account's spending limit is the
     Azure guardrail during the trial [S9].
   - **Anomaly detection:**
     - AWS: one AWS services monitor and its alert subscription, in `aws0-account` [S8]. Opening Cost Explorer
       (2.12 item 5) creates such a monitor and a daily subscription, and an account may have only one [S36]. So
       before the first `aws0-account` apply, `lab-lifecycle` finds them with the stack's anomaly adopt lookups (3.6) and imports them into
       the stack's state, and the apply then tags and configures them. After a wipe there are none, and the apply
       creates them through the API [S51].
     - Google Cloud: alerts on by default [S29].
     - Azure: none. Onboarding a subscription is documented as a portal step, and the model trains on 60 days of
       usage, which is longer than the 30-day credit [S9]. Azure relies on its budgets and spending limit instead.

     Detection needs some spend history
     before it can detect anything (estimate).
   - Cost data lags by hours to a day (Azure: 8–24 hours [S9], and up to 72 hours on pay-as-you-go [S62]), and
     budgets are evaluated at most a few times a day. So the full topology's first budget alert can take about
     2 days, and Azure's own alert up to about 4.4 days on pay-as-you-go (section 4).
6. **Cap where it's offered.**
   - During the trials, Azure's spending limit and Google Cloud's free trial stop spending at the credit.
   - The AWS Paid plan has no cap.
   - After the Google Cloud trial, budgets only alert. Its spend caps cover only one project and an eligible service
     each [S10], so they aren't used.

**Session cost:**

- Every resource carries `session` and `site`, and `tenant` where it is dedicated to one.
- Each provider exports its cost data in FOCUS format:
  - AWS: Data Exports to S3 [S11];
  - Azure: Cost Management exports to a storage account [S9];
  - Google Cloud: the FOCUS export to BigQuery, which is in Preview [S6].
- The cost report sums per session, site and tenant, both before and after credits. It adds an "unattributed"
  line for each provider's untagged cost during the session window.
- At session end, the figures are estimated. They are measured once the provider data is final.

**GitHub's 60-day rule:** GitHub disables a public repository's schedules after 60 days without "repository
activity" [S12].

- Every session start and every `create-all` calls the API to enable the cleanup workflow [S45]. If GitHub has
  already disabled it for inactivity (state `disabled_inactivity`), this turns it back on.
- The gate then requires the workflow's state to be `active`.
- No push is ever required.
- GitHub's documentation doesn't say whether enabling an already active workflow resets the 60-day timer, because
  it doesn't define "repository activity". So the design doesn't rely on that. The remaining gap is in section 5.

### 2.8 Identities and sign-in

The owner signs in interactively inside the deploy container for each run (2.12). Nothing is stored. Each cloud's
chain:

| Cloud | Bootstrap stack (identities) | Baseline stack | Session stacks | Leftover check, `destroy-all` | Cost reads | Cleanup job |
|---|---|---|---|---|---|---|
| **AWS** | Root, through `aws login --remote` [S28]. Root can't assume roles [S41], so it's used only here and for `destroy-all`. | The owner's IAM user, which assumes the baseline role. All enabled regions (Resource Explorer needs every region). | The IAM user assumes the deploy role. Only the regions of `aws1` and `aws2`, plus `us-east-1` for global services [S23]. | Leftover: the IAM user assumes the cleanup role in report mode, in all regions. `destroy-all`: root. | The IAM user assumes the cost-read role, in all regions: cost reads, plus AWS cost allocation tag activation | The cleanup role through the GitHub `cleanup` environment: list, read and delete in all regions, never create or grant, and change no trust |
| **Azure** | The owner's user, signed in with a device code [S40] | The owner's user | The owner's user. Azure Policy limits creation to the regions of `az1` and `az2` for every principal. Azure has no way to give the owner a narrower identity without a stored secret. | The owner's user | The owner's user | A managed identity with a federated credential for the `cleanup` environment |
| **Google Cloud** | The owner's Google account, through `gcloud auth login --no-launch-browser`: a URL to open in any browser, and a code pasted back, so no gcloud is needed anywhere else [S40] | The owner's account | The owner impersonates the deploy service account. With no organization, Google Cloud has no region policy; the plan check and the all-region scan cover it. | The owner's account | The owner impersonates the cost-read service account | A service account through workload identity federation for the `cleanup` environment |
| **GitHub** | The owner, through a `gh auth login` device sign-in [S40], for repository settings, the idle clock and the workflow switch | – | – | – | – | The job's own `GITHUB_TOKEN` disables the workflow after a complete wipe [S45] |

- **The AWS owner IAM user** (`pc-aws0-owner`):
  - The bootstrap stack creates only the user and its policies. Its only permissions are to sign in through
    `aws login` and to assume the lab's roles with MFA.
  - Its password and MFA can't be set from Terraform without landing in state:
    - the Terraform AWS provider keeps a virtual MFA device's seed and QR code in state;
    - no resource enables an MFA device;
    - its login profile can't take a typed-in password [S48].
  - So a `tools/credentials/` step (owned by `cloud-credentials`) runs in the same bootstrap `create` run, as
    root, straight after the stack. It calls:
    1. `CreateLoginProfile`, with a password typed in;
    2. `CreateVirtualMFADevice`, showing the seed to the owner once;
    3. `EnableMFADevice`, with two codes.

    Nothing from these steps is stored, logged or written to state, and the device is tagged like any lab
    resource. Because the device is in no state, the wipe and `destroy-all` delete it, and its login profile,
    directly (2.3 wipe step 5, 3.8).
- **The Google Cloud cleanup identity is the one that can create something.** Without an organization, custom
  roles can't be granted on a billing account [S49], so deleting budgets needs the predefined Billing Account Costs
  Manager role, which can also create budgets and change exports. Neither creates anything billable. Every cleanup
  identity can't create *billable* resources.
- **No cleanup identity can grant or widen access,** so it can't make itself, or another identity it controls,
  able to create billable resources. It may only remove access, plus change its own identity for self-removal:
  - **AWS:** removal actions only (`iam:Delete*`, `iam:Detach*`, `iam:DeleteRolePolicy`,
    `iam:DeactivateMFADevice` and the like), on every lab role and user (those with the lab's name prefix), its
    own role included. It has no `iam:UpdateAssumeRolePolicy`, so it can change no trust, its own included, and no
    `iam:Create*`, `iam:Attach*`, `iam:Put*`, `iam:PassRole`, `iam:UpdateLoginProfile` or `iam:CreateAccessKey`.
    It has no `iam:DeleteServiceLinkedRole` either: service-linked roles are provider-owned and excluded (3.8).
    Its own permissions are inline policies, which `DeleteRolePolicy` removes outright. A customer-managed policy
    can be deleted only once it is detached everywhere [S42], so the role couldn't delete one it relied on;
  - **The AWS baseline role** may call `iam:CreateServiceLinkedRole` only with `iam:AWSServiceName` equal to
    `resource-explorer-2.amazonaws.com`, because its first index creates Resource Explorer's service-linked role
    [S12a];
  - **Azure:** a custom role with `Microsoft.Authorization/roleAssignments/delete` but no `roleAssignments/write`,
    and no built-in role that includes it (Owner, User Access Administrator, Role Based Access Control
    Administrator). Its role assignment carries a condition that refuses `roleAssignments/delete` whenever the
    assignment's principal is the owner's object ID, from `contracts/accounts/azure.yaml` [S54]. So even a bug
    can't remove the owner's access, while lab-marked assignments of any stack, later increments included, can
    still be deleted. The adapter deletes only lab-marked assignments (3.4). The custom role definition can't be deleted while it is assigned, and once
    unassigned the identity has no permissions, so it is left after an unattended wipe (3.8);
  - **Google Cloud:** custom project roles of list, get and delete permissions only, with no Owner or Editor role,
    no `*.setIamPolicy`, and no `iam.serviceAccounts.actAs`, `getAccessToken` or `serviceAccountKeys.create`. The
    billing-account role above grants no IAM changes.
- **The cost-read role** is read-only, apart from one write: on AWS, `ce:UpdateCostAllocationTagsStatus`, for
  `activate-tags` (3.9).
- **The AWS cleanup role also trusts the owner IAM user, with MFA,** for the leftover check in report mode.
- **The cleanup identities' federated trust** is exactly the subject `repo:<owner>/polycloud:environment:cleanup`
  [S34], on all three clouds. The
  `cleanup` environment is restricted to the default branch.
- **`contracts/roles.yaml`** (owned by `cloud-credentials`) holds the catalogue: per cloud and role, the permissions,
  the trust, the regions and the maximum credential lifetime. The bootstrap stacks implement it.

### 2.9 Terraform stacks, state and scopes

- **Stack classes,** each declared in the stack's `stack.yaml`:
  - `bootstrap`: identities, applied with the bootstrap sign-in;
  - `baseline`: the account-level budgets, exports and policies;
  - `session`: everything else.

  Bootstrap and baseline are "persistent". A stack belongs to exactly one class.
- **Instances and state:**
  - Each stack instance (stack × site) has its own local state.
  - Only the deploy container mounts a state directory. Dev containers run `init -backend=false`, `validate` and
    `test` with mocked providers, and never see state.
- **Plans:**
  - Plan files, and their JSON, contain sensitive values in plain text [S30].
  - They are written only inside the deploy container, to its in-memory `/run/plans` (a tmpfs, never a host
    mount), and are gone when the container is removed. They are never printed, uploaded or committed. The
    `.gitignore` entries for plan files are only a second guard.
- **Scopes per cloud:**
  - **AWS:** one standalone account, without Organizations. Persistent resources are those of the `aws0-*`
    stacks.
  - **Azure:** one subscription. The persistent resource groups are `pc-az0-*`, and each session stack instance
    gets its own resource group.
  - **Google Cloud:** two projects under the billing account, `persist` and `lab`, with no organization and no
    default networks.
    - Their IDs carry the generation of the build that created them, because project IDs can never be reused
      [S19].
    - Stacks find the active projects by label, and tell them apart by the `scope` label (3.4).

### 2.10 Dev container images

- **Images:**
  - `infra` holds Terraform and the cloud tools. It is also the image of the deploy container.
  - `go` holds the Go toolchain for the project tools.
  - Later increments add one image per language toolchain when their first package needs it.
- **Builds:**
  - CI builds both architectures natively on GitHub's free arm64 and x64 runners for public repositories [S12].
    It signs the images keylessly and publishes them to GHCR.
  - On the Mac, images build natively for arm64, and for amd64 under Rosetta when needed [S14].
- **Pins:** every downloaded tool is pinned in `containers/pins.yaml`, and OS packages are pinned in the
  Containerfiles. `pin-check` proves all of them.

### 2.11 Regions

Decided by the orchestrator under the owner's delegation (D-1 and D-3, 0009):

- **Slot 1 is one metro, Northern Virginia:** AWS `us-east-1`, Azure East US 2 and Google Cloud `us-east4` (Ashburn).
  A cross-cloud round trip there is about 1–2 ms (estimate).
- **Slot 2 is not one metro:**
  - Azure Central US and Google Cloud `us-central1` (Council Bluffs) are both in Iowa, about 2–5 ms apart
    (estimate).
  - AWS `us-east-2` is in Ohio, about 15–20 ms from Iowa (estimate).
  - A majority quorum of three needs only its two nearest members, so slot 2 commits through its two Iowa
    members.
  - The data increment can revisit this cheaply, because only `contracts/sites.yaml` changes.
- Every chosen region has at least three zones [S21].
- **Known trade-off:** Google Cloud `us-east4` costs about 13% more on demand than `us-central1`. This figure comes
  from third-party price lists, to be confirmed on Google's pricing page in the Google Cloud network plan. The
  premium is accepted.
- `us-east-1` always stays in AWS's allowed regions, for global services such as IAM, Budgets and Cost Explorer
  [S23].

### 2.12 Steps with no API

This is the complete list (O-3). Everything else is code.

| # | Step | When | Why it can't be code |
|---|---|---|---|
| 1 | **Sign up for AWS,** choosing the Paid plan, with a payment method, phone verification and root MFA | Once per account | AWS can create an account by API only as a member of an organization [S38]. A standalone account comes only from sign-up. |
| 2 | **Sign up for Azure's free account,** with a payment method and identity verification | Once | Subscriptions can be created by API only under EA, MCA or MPA billing accounts [S38]. A free account comes from sign-up. |
| 3 | **Sign up for Google Cloud's free trial,** which creates the billing account with a payment method | Once | The Cloud Billing API can create only subaccounts under an existing billing account [S38]. |
| 4 | **Interactive sign-ins** in the deploy container. Each one shows a URL or code to open in any browser, so no CLI is needed outside the container. They are: AWS root (bootstrap and `destroy-all` only) or the owner's IAM user, Azure, Google Cloud and GitHub. During bootstrap, the owner also types the AWS owner user's new password and MFA codes, which the `tools/credentials/` step sends to the API. | At `create-all`, `destroy-all`, session start and close, for the clouds each run needs | Authentication is interactive by design, and doing it any other way would mean storing a credential (SEC-2) [S28][S40] |
| 5 | **As root, in the AWS console:** open Cost Explorer once. This also creates an AWS services anomaly monitor and a daily subscription, which `aws0-account` adopts (2.7). Not needed: AWS's "Activate IAM Access" setting, which controls billing console pages only [S50], while the design uses only APIs. The `aws-account` cloud proof shows the APIs work without it; if they don't, adding the setting here is a design change. | When the first `create` run that applies `aws0-account` pauses before that apply. Its check is one `ce:` call, which fails until Cost Explorer is on. The owner signs in to the console as root in any browser; the run stays signed in as the IAM user. Cost Explorer can't be turned off, so this is needed once per account. | "You can't enable Cost Explorer using the API" [S36] |
| 6 | **Turn on Google Cloud's two billing exports to BigQuery** in the console, for the `persist` project: FOCUS (Preview), and the standard usage cost export as the fallback. Both are on from the start, so the fallback has data if the Preview changes. | At the first `create-all`, and again after each wipe (the wipe deletes the project that holds them). `create-all` pauses for it after `gcp0-account`, until the FOCUS linked dataset exists. The next `close` or `session` run checks that both deliver rows (3.9). | Google documents only a console procedure, and the Cloud Billing API has no export method [S37] |
| 7 | **Only if a GHCR image package is still private after its first CI publish:** make it public in the package's settings. Not expected: a package that a workflow creates with `GITHUB_TOKEN` inherits the visibility of its repository, which is public [S53]. | Once per image, only if `dev-images`' visibility check finds it private. Packages stay public after that. | Visibility is changed only in the package's settings; the REST packages API has no visibility endpoint [S46]. |
| 8 | **If Azure must run past its 30-day credit,** upgrade the free account to pay-as-you-go. **If Google Cloud must run past its 90-day trial,** upgrade to a paid billing account. | Only if needed | Both providers document only a portal path [S39] |
| 9 | **If Google Cloud refuses a new project for quota,** ask Google for more project quota on its request form | Only if needed (see the project-quota risk in section 5) | The project quota is raised by request, not by API [S19] |
| 10 | **Only if it's off: turn on email notifications for GitHub Actions** in the owner's GitHub notification settings, at least "Only notify for failed workflows". The O-1 warning, failed-deletion alerts and the self-removal alert all depend on it. | Once, before the first `create-all` enables the cleanup workflow. No API reads it, so the first `create-all` reminds the owner, and the `cleanup-core` cloud proof confirms that emails arrive. | Notifications for scheduled workflows reach the user only if they have turned on email or web notifications for Actions; the REST API can't change personal notification settings [S56] |

Committing the lab's account identifiers into `contracts/accounts/` after sign-up is a code change, not a setup
step.

## 3. Contracts between teams

### 3.1 Repository layout

| Path | What belongs there | Owner |
|---|---|---|
| `README.md`, `AGENTS.md`, `LICENSE` | Entry documents and the index of this table | `repo-skeleton`, then the owner |
| `.editorconfig`, `.gitignore`, `.yamllint.yaml` | Editor settings, ignored paths, and the YAML lint configuration. The actionlint configuration is `.github/actionlint.yaml`. | `repo-skeleton` |
| `Makefile`, `make/<area>.mk` | Entry points. The Makefile includes every `make/*.mk`, and each package owns its own fragment. Targets only call the host tools in 2.1. | `repo-skeleton` (Makefile), each package (its fragment) |
| `.github/workflows/<area>.yml` | CI and scheduled jobs: one or more workflow files per package, never shared | Each package |
| `.devin/` | Agents and skills | Orchestrator |
| `docs/` | Objective, requirements, team. `architecture/` and `decisions/` (architect), `plans/` (engineers), `runbooks/` (DR-7, incident runbooks, and operational runbooks for the lab commands, which explain use and recovery. They never hold setup steps.) | As listed |
| `contracts/` | Machine-readable contracts between teams (the table below) | Per file |
| `containers/<image>/`, `containers/images.lock`, `containers/pins.yaml` | Containerfiles, image tests, pinned image digests and tool pins | `dev-images`, then the first package needing a new toolchain |
| `infra/modules/<module>/` | Terraform modules shared across providers | Per module |
| `infra/<provider>/<stack>/` | Terraform root modules (stacks), each with its `stack.yaml`. The providers are `aws`, `azure`, `gcp`, `github`, `baremetal` and `macbook`, with later ones by provider code. Modules for one provider go in `infra/<provider>/modules/`. | Per stack |
| `clusters/<site>/` | Cluster definitions not held in Terraform: Talos patches, Cluster API manifests, baseline values | Cluster increment |
| `gitops/` | Argo CD's desired state: platform add-ons, tenants, per-cluster overlays | Platform increment |
| `workloads/<tenant>/<service>/` | Service source code, its Containerfile and its tests | Workload increments |
| `experiments/{chaos,attacks,load}/<name>/` | Failure experiments (CH-1), attack simulations (SEC-6) and load tests (SC-1) | Later increments |
| `evidence/runs/<run-id>/`, `evidence/gamedays/<id>/`, `evidence/incidents/<id>/` | Run records; session cost and leftover reports; game-day results and postmortems (REPO-6); incident postmortems (OBS-5) | `session-lifecycle` (run format), each run, game day or incident (content) |
| `tools/<tool>/` | Project tools, one Go module each, except a tool made of git hooks (rules below). The cleanup tool is `tools/cleanup/core/` plus one module per adapter, `tools/cleanup/<provider>/`. | Per tool |

**Contracts:**

| File | Contents | Owner | Read by |
|---|---|---|---|
| `contracts/sites.yaml` | Sites, regions, zones, address blocks and per-zone subnets | `address-plan` | Naming module, stacks, address checker |
| `contracts/tenants.yaml` | Tenant codes | `naming-tags` | Naming module, cost report |
| `contracts/cost-policy.yaml` | Gross and net budgets per cloud, credit treatment, alert thresholds, session expiry margin and cap, grace period, idle period (7 days), idle warning, cleanup cadence, how stale a cleanup run may be, and the guardrail the session gate requires per cloud (3.7) | `naming-tags` | Naming module, account stacks, cleanup, session and lab tooling |
| `contracts/tag-examples.yaml` | Valid and invalid names and tag values | `naming-tags` | Every tool's tests |
| `contracts/run.schema.json`, `contracts/examples/runs/` | The run record's schema (kinds: `session`, `create`, `destroy`, `close`; for a `close` run, the session run it closes, required), with examples | `naming-tags` | `cloud-credentials`, cleanup, cost report, session and lab tooling |
| `contracts/accounts.schema.json`, `contracts/examples/accounts/` | The schema for the lab's identifiers, with an empty example | `naming-tags` | `cloud-credentials`, cleanup, cost report |
| `contracts/accounts/{aws,azure,gcp}.yaml` | The stable identifiers: AWS account ID; Azure tenant, subscription, and the owner's user object ID; Google Cloud billing account. Committed once after sign-up. | The matching `*-identity` package | Provider configuration, deploy container, cleanup, cost report |
| `contracts/stack.schema.json` | The schema of each stack's `stack.yaml`: class, provider, sites, sign-in, dependencies, its no-API steps, each with its check and position, and its adopt lookups (3.6) | `naming-tags` | Lab tooling, plan check |
| `contracts/roles.yaml` | The role catalogue (2.8) | `cloud-credentials` | Bootstrap stacks |
| `contracts/inventory-record.schema.json` | The normalised inventory record and the adapter command-line contract | `cleanup-core` | Cleanup core and adapters |
| `contracts/cleanup.schema.json`, `contracts/examples/cleanup/` | The schema of the per-cloud cleanup contract, including the per-type refusal error codes, with an example | `cleanup-core` | Cleanup core, session start gate |
| `contracts/cleanup-{aws,azure,gcp}.yaml` | The deletion switch, the billable types that may be deleted when unmarked, the exclusions, and the error codes, per type, that mark a provider default that can't be deleted (3.8) | The matching `cleanup-*` adapter | Cleanup core, session start gate |
| `contracts/pin-exceptions.yaml` | Exceptions to the 7-day rule for critical vulnerability fixes, each with its advisory | `pin-check` | `pin-check` |

**Rules:**

- A package's `paths` are whole subtrees or single files from these tables. Two packages never own the same file.
- Fixtures that break a convention on purpose (an unpinned image, a mismatched lock file) live under a `testdata/`
  directory inside the owning package's paths, such as `containers/testdata/` for `dev-images`. `pin-check` and
  `tools-build` skip `testdata/` directories, and everything outside them must pass. Secret scanning covers every
  path, `testdata/` included.
- A new top-level entry needs a change to this design.
- A directory appears with the first package that puts a file in it, so some rows above don't exist yet. No package
  adds a README or placeholder only to say what belongs in a directory: this table says it, and the `AGENTS.md`
  index links here rather than repeating the owners.
- `.gitignore` covers state (`*.tfstate*`), `.terraform/`, plan files and plan JSON, and build output. Only reports
  under `evidence/` are committed.
- **Git hooks are the one kind of tool that isn't a Go module** (0001, 0007). Git runs hooks on the host, where only
  the tools of 2.1 exist, so a hook is a POSIX shell script that uses only git, make and shell built-ins, and hands
  its work to a container through a make target. `tools/secret-scan/` is such a tool: its hooks, the script that runs
  inside the scanner's image, and the scanner's settings, with no `go.mod`, because the scanner is an upstream binary
  in its own image. Every other tool under `tools/` is a Go module. Source: the owner's decision 1 of 2026-12-10 in
  the `secret-scanning` plan (sections 2 and 3.1).
- **Incident postmortems go in `evidence/incidents/<id>/`,** next to the game days' `evidence/gamedays/<id>/`, so
  OBS-5's blameless postmortems of game days and real incidents sit in one tree. Each holds the timeline and never a
  secret value. Runbooks name it: the first is `docs/runbooks/secret-leak.md`. Source: the owner's decision 2 of
  2026-12-10 in the `secret-scanning` plan (section 2).

### 3.2 Sites and tenants

- **Site code:** provider code plus slot.
  - Provider codes: `az`, `aws`, `gcp`, `gh` (GitHub settings: no tags, no addresses), `bm` (bare metal on the
    homelab) and `mac` (the MacBook). A future provider gets a code of two or three letters, such as `oci`.
  - Slot 0 is the account level, for global services and persistent resources. Slots 1–4 are regions for a cloud,
    or sites for our own hardware.

| Site | Use | Region (0009) | Zones |
|---|---|---|---|
| `az0` | Subscription level, persistent | Home: as `az1` | – |
| `az1` | Azure region 1 | East US 2 (`eastus2`), Virginia | 3 of its 4 |
| `az2` | Azure region 2 | Central US (`centralus`), Iowa. A region pair with `eastus2`. | 3 |
| `aws0` | Account level and global services, persistent | `us-east-1` endpoints | – |
| `aws1` | AWS region 1 | `us-east-1`, N. Virginia | 3 of its 6, chosen by AZ ID [S21] |
| `aws2` | AWS region 2 | `us-east-2`, Ohio | 3 |
| `gcp0` | Billing account, projects, global VPC, persistent | – | – |
| `gcp1` | Google Cloud region 1 | `us-east4`, N. Virginia | a, b, c |
| `gcp2` | Google Cloud region 2 | `us-central1`, Iowa | 3 of a, b, c, f |
| `gh0` | GitHub repository settings | – | – |
| `bm1` | Talos lab cluster and VMs on the homelab | – | One machine |
| `mac1` | Development and edge site on the MacBook | – | One machine |
| `az3`–`az4`, `aws3`–`aws4`, `gcp3`–`gcp4`, `bm2`+, `mac2`–`mac4`, future providers | Reserved | – | – |

- **Zones:** zone indexes `z1`–`z3` map to provider zone names in `contracts/sites.yaml`.
- **Tenant codes:** `platform` (shared), `shop`, `stream`, `social` and `bank` (APP-1).

### 3.3 Names

```
pc-<site>[-<tenant>]-<component>[-<qualifier>]
```

- **Characters:** lowercase letters, digits and single hyphens. A name starts with a letter and ends with a
  letter or digit.
- **Length:** at most 32 characters by default. That is the AWS load balancer and target group limit [S18]. Types
  with a tighter limit follow the table below.
- **Tenant:** omitted for platform resources.
- **Component:** at most 12 characters, from the naming module's list.
- **Qualifier:** a zone (`z1`–`z3`), an index (`01`–`99`) or a short purpose.
- **Types that allow only letters and digits** use the same parts without hyphens.
- **Types scoped inside a named parent with very short limits,** such as AKS node pools, use only
  `<component><index>`, for example `system01`.
- **Globally unique names** (buckets, storage accounts, key vaults, registries, Google Cloud project IDs) carry a
  4-character suffix after the scheme's parts. It ends the name, except in S3 bucket names, where the namespace
  ending follows it (below):
  - The suffix is derived from a hash of the account scope, plus a generation:
    - for session resources, the session ID;
    - for persistent resources, the ID of the `create` run that built them.
  - So a rebuild after a wipe or a destroy never collides with a reserved or never-reusable name. Key Vault keeps
    names for up to 90 days [S19], and Google Cloud project IDs can never be reused [S19].
  - Consumers find these resources by tag or label, never by recomputing the name.
- **S3 buckets go in the lab account's regional namespace:** `<scheme name>-<suffix>-<account ID>-<region>-an`, at
  most 63 characters, where the region is that of the bucket's site in `contracts/sites.yaml`, and the bucket is
  created in that region. In the lab's regions this leaves 37 characters for the scheme name and its suffix.
  - Why: only the owning account can create a bucket in its namespace, and a deleted name stays reserved for it
    [S60]. The suffix's inputs (account IDs and dated run IDs) are public, so in the global namespace anyone could
    take a coming bucket name first, or a lab bucket's name after a wipe.
  - The name carries the AWS account ID, which isn't secret [S35] (0011).
  - Source: the `naming-tags` plan, section 3.10, from that package's owner decision 4.
- **The module fails the plan when a name exceeds its type's limit. It never truncates.**
- **Azure resource groups:** one per stack instance, named `pc-<site>-<stack>`.
- **No secrets or personal data in names.** Names and tags show up in billing data, in public CI logs and in this
  repository.

**Per-type limits the naming module enforces** (its tests cover every row at its longest case):

| Type | Length | Characters and scope | Source |
|---|---|---|---|
| AWS load balancer, target group | ≤ 32 | Letters, digits, hyphens | [S18] |
| AWS IAM role, IAM user | ≤ 64 | | [S31] |
| S3 bucket | 3–63 | Lowercase letters, digits, hyphens. The account regional namespace: ends with `-<account ID>-<region>-an`. | [S31][S60] |
| Azure storage account | 3–24 | Lowercase letters and digits only. Global. | [S2] |
| Azure Key Vault | 3–24 | Letters, digits, hyphens, starting with a letter, no consecutive hyphens. Global, and reserved during soft delete. | [S2][S19] |
| Azure resource group | 1–90 | | [S32] |
| AKS cluster | 1–63 | The generated node resource group `MC_<rg>_<cluster>_<region>` must stay within 80 | [S32] |
| AKS node pool (Linux) | 1–12 | Lowercase letters and digits, not starting with a digit | [S32] |
| GKE cluster | ≤ 40 | | [S17] |
| Google Cloud project ID | 6–30 | Global, never reusable | [S19] |
| Google Cloud service account ID | 6–30 | Lowercase letters, digits, hyphens | [S33] |

### 3.4 Tags and labels

**Mandatory on every resource and container that supports tags or labels:**

| Key | Value | Example | Used by |
|---|---|---|---|
| `project` | `polycloud` | `polycloud` | Every check: marks lab resources |
| `session` | A session ID `s-YYYYMMDD-NN`, or `persistent` | `s-20261215-01` | Cost report, leftover check |
| `site` | A site code (3.2) | `aws1` | Cost report (per site) |
| `tenant` | A tenant code (3.2) | `shop` | Cost report (per tenant) |
| `package` | The ID of the work package whose code owns it | `aws-account` | People, reviews |
| `stack` | `<site>-<stack>`, or `k8s-<cluster name>` for resources a cluster's controllers create | `aws1-network` | Recovering from a lost state (CON-5) |
| `expires` | `utc-YYYYMMDD-HHMM` for session resources, or `idle` for persistent ones (removed by the idle wipe or `destroy-all`) | `utc-20261215-2300` | Cleanup job |

**Added to some resources only,** by the naming module like the seven (source: the `naming-tags` plan, section 3.11,
from that package's owner decisions 5 and 2):

| Key | On | Value | Example | Why |
|---|---|---|---|---|
| `Name` | Every AWS resource the naming module names, never in the tags it hands to cluster controllers, which name their own resources | The resource's name (3.3) | `pc-aws1-vpc` | Many AWS types (VPCs, subnets, NAT gateways, route tables, instances) take no name argument, and the AWS console shows the `Name` tag as their name |
| `scope` | Google Cloud projects | `persist` or `lab` | `persist` | Stacks, `cleanup-gcp` and `cost-report` tell the `persist` project (persistent scope) from the `lab` project (session scope, 3.6) by label, never by reading the project ID |

`Name` isn't part of the lab's marking: the cleanup's and cost report's check of live resources ignores it, since
Karpenter sets its own `Name` on the nodes it creates. `plan-check` accepts `Name` on AWS only and `scope` on Google
Cloud projects only, and refuses both anywhere else.

**Rules:**

- **Values:** match `[a-z]([-a-z0-9]*[a-z0-9])?` and are at most 63 characters, the rule for Google Cloud project
  labels [S3].
- **Keys:** lowercase. Azure treats tag names case-insensitively [S2]. The one exception is `Name`, set on AWS only,
  whose tag keys allow it [S1]. Google Cloud label keys can't hold uppercase letters [S3].
- **At most 10 lab-defined tags per resource,** so the Azure types limited to 15 tags keep room for provider tags
  [S2]. The seven plus `Name` or `scope` make at most eight.
- **`expires` for session resources:** the session's planned end plus a margin, taken from the run record, and
  capped by the cost policy.
- **`expires=idle`** is allowed only in bootstrap and baseline stacks. The plan check enforces this.
- **Only the naming module computes them,** from the run record and `contracts/`.
- **Fallbacks:**
  - **Google Cloud types without labels** (VPC networks, subnets, firewall rules, routes, Cloud Router and Cloud
    NAT [S3]): the same pairs go in `description`, as `polycloud: key=value …`. These types exist only in the
    `lab` project.
  - **Azure child resources and types without tags:** covered by their resource group's tags.
  - **Azure objects at subscription scope that take no tags and sit in no resource group:**
    - budgets [S57] and Cost Management exports: the name follows the scheme (3.3), so it starts with `pc-` and
      carries the stack;
    - policy assignments: the tag pairs go in `metadata`;
    - role assignments and custom role definitions: the pairs go in `description`, as `polycloud: key=value …`.

    An object without that marking isn't the lab's. The cleanup only reports it, never deletes it, and never
    counts it against "empty" (3.8 class 1).
  - **Google Cloud budgets,** which take no labels: the `displayName` follows the scheme, starting with `pc-`. The
    billing account is the lab's own (CON-2), so any other budget is only reported, in the same way.
  - **AWS types that can't be tagged:** deleted with their parent. The leftover check lists them by type.
  - **Cloud resources created by Kubernetes controllers:** the cluster packages configure the controllers to apply
    the cluster's tags, with `stack=k8s-<cluster>`.

**How the tags map onto each provider's limits:**

| | AWS [S1] | Azure [S2] | Google Cloud [S3] |
|---|---|---|---|
| Per resource | 50 user tags | 50, but some types allow only 15 | 64 labels |
| Key length | 128 | 512 (storage accounts: 128) | 63 |
| Value length | 256 | 256 | 63 |
| Case | Case-sensitive | Names case-insensitive, values case-sensitive | Lowercase only |
| Characters | Letters, digits, spaces, `+ - = . _ : / @` | Names can't contain `< > % & \ ? /` | Lowercase letters, digits, `_`, `-`. Keys start with a letter. Project-label values also start with a letter. |
| Reserved | The `aws:` prefix | The prefixes `microsoft`, `azure`, `windows` | – |
| In cost data | After activation as cost allocation tags (up to 24 h to appear and 24 h to activate; backfill up to 12 months) [S4] | Where the type emits tags. Tag inheritance only for EA, MCA and MPA billing accounts [S5]. | In the billing export, from the time a label is applied [S6] |

### 3.5 Address plan

| Block | Use |
|---|---|
| `10.0.0.0/12` | **Excluded:** provider and tool defaults (for example, the service range `10.0.0.0/16` used in AKS's documentation [S16] and Talos in Docker's default `10.5.0.0/24` [S20]) |
| `10.16.0.0/12` | **Azure:** `az1` 10.16.0.0/14, `az2` 10.20.0.0/14, `az3` 10.24.0.0/14, `az4` 10.28.0.0/14 |
| `10.32.0.0/12` | **AWS:** `aws1` 10.32.0.0/14, `aws2` 10.36.0.0/14, `aws3` 10.40.0.0/14, `aws4` 10.44.0.0/14 |
| `10.48.0.0/12` | **Google Cloud:** `gcp1` 10.48.0.0/14, `gcp2` 10.52.0.0/14, `gcp3` 10.56.0.0/14, `gcp4` 10.60.0.0/14 |
| `10.64.0.0/12` | **Bare metal:** `bm1` 10.64.0.0/14, the rest reserved for future sites on our own hardware |
| `10.80.0.0/12` | **MacBook:** `mac1` 10.80.0.0/14, and `mac2`–`mac4` for further local clusters |
| `10.96.0.0/12` | **Excluded:** the personal homelab's services (also the Kubernetes and kind default) |
| `10.112.0.0/12` | **Future sites** (TOP-6), four `/14`s |
| `10.128.0.0/12` | **Cross-site:** overlay tunnel addresses and other ranges between sites, assigned by the network engineer |
| `10.144.0.0/12`–`10.224.0.0/12` | Unallocated reserve |
| `10.240.0.0/12` | **Excluded:** the personal homelab's pods `10.244.0.0/16` (also the AKS and kind default [S16][S20]) |
| `172.16.0.0/12`, `192.168.0.0/16`, `100.64.0.0/10` | **Never used by the lab:** the home LAN `192.168.1.0/24`, the Mac's container networks, and the personal tailnet (Tailscale's range [S20]) |

**Inside each site's `/14`** (for example, `aws1` = 10.32.0.0/14):

| Offset | Range for `aws1` | Use |
|---|---|---|
| +0 | 10.32.0.0/16 | Nodes and VMs: the VPC or VNet, with per-zone subnets, load balancers, endpoints and control-plane subnets |
| +1 | 10.33.0.0/16 | Pods |
| +2 | 10.34.0.0/16 | Services (the cluster's range is carved from it) |
| +3 | 10.35.0.0/16 | Reserve: a second cluster, VM growth, a secondary VPC range |

**Provider rules the plan meets:**

- An AWS VPC block is at most `/16` [S15].
- An EKS service range is between `/24` and `/12`, inside RFC 1918, and outside the VPC [S15].
- AKS ranges avoid `169.254.0.0/16`, `172.30.0.0/16`, `172.31.0.0/16` and `192.0.2.0/24`, and its service range
  is smaller than `/12` [S16].
- GKE takes one `/24` of the pod range per node at the default of 110 pods per node [S17].
- Google Cloud's VPC is global, so `gcp0` names the network, and each region slot's subnets come from that slot's
  `/14`.
- Google Cloud VPCs are custom mode (`auto_create_subnetworks = false`). An auto-mode network takes a subnet in
  every region from `10.128.0.0/9`, which covers the cross-site block, the reserve and an excluded block, and it is
  the Terraform resource's default [S52]. `plan-check` fails any other network.

**Bare metal and the Mac:**

- `bm1` nodes get addresses from 10.64.0.0/16 on a lab-only network, never on the home LAN.
- Kind and Talos-in-Docker clusters on the Mac set their node, pod and service ranges from `mac1`–`mac4` explicitly.

### 3.6 Stacks and state

- **Stack:** `infra/<provider>/<stack>/`, with a `stack.yaml` following `contracts/stack.schema.json`:
  - its class (`bootstrap`, `baseline` or `session`);
  - its sites;
  - the sign-in it needs;
  - the stacks it depends on;
  - its no-API steps (2.12), each with its check and its position, `before` or `after` the apply;
  - its adopt lookups, for resources a provider creates on the lab's behalf that the stack must take over. Each
    has a Terraform `variable`, the `resource` address it adopts, and a CLI `command` run in the deploy container
    with the stack's sign-in. `lab-lifecycle` runs the command before the apply, only while the address isn't in
    the state, and passes its output, or an empty value, as the variable. For per-region resources the address is
    a `for_each` resource, the lookup runs while any of its instances is missing from the state, and its output is
    a JSON map from region to ID. The stack's `import` blocks use `for_each` over that variable. `aws0-account`
    declares four:
    - `adopt_anomaly_monitor_arn` and `adopt_anomaly_subscription_arn` (2.7);
    - `adopt_resource_explorer_indexes` and `adopt_resource_explorer_views`, maps of the user-owned index and view
      that Resource Explorer may already have created in a region (3.8) [S12a].

  `create-all` orders the stacks by their dependencies, and teardown runs in the reverse order.
- **Instance:** `<site>-<stack>`, such as `aws0-bootstrap`, `aws0-account` or `aws1-network`. Its state is at
  `~/.polycloud/terraform/<site>-<stack>/terraform.tfstate`.
- **Only the deploy container mounts state directories:** those of the instances its run applies, and no others. A
  `create` or `session` run applies several instances, so it mounts several. The set-aside files of 2.3 are written
  in the same directories.
- **Inputs:**
  - Session stacks take `session_id`, `expires` and `package` from the run record.
  - Bootstrap and baseline stacks set `session=persistent` and `expires=idle`, and take their generation from the
    `create` run that builds them.
- **Account pinning:** every provider configuration pins the identifiers in `contracts/accounts/<provider>.yaml`:
  - AWS: `allowed_account_ids`;
  - Azure: an explicit tenant and subscription;
  - Google Cloud: the billing account, with the active projects found by label.

  A plan refuses to run while those identifiers are empty.
- **References between stacks** use provider data sources, by name or by tag, never `terraform_remote_state`.
- **Every stack and module has tests** in `tests/*.tftest.hcl`, with mocked providers, that run with no
  credentials and no state [S25].

| Cloud | Persistent scope | Session scope |
|---|---|---|
| AWS | The single account. Resources of the `aws0-*` stacks, tagged `session=persistent`. | The same account: everything else |
| Azure | The single subscription. Resource groups `pc-az0-*`. | One resource group per session stack instance |
| Google Cloud | Project `pc-gcp0-persist-<suffix>` | Project `pc-gcp0-lab-<suffix>` |

### 3.7 Runs and sessions

**Every use of the deploy container is a run, with a record** at `evidence/runs/<run-id>/run.yaml`, following
`contracts/run.schema.json`.

- Session IDs are `s-YYYYMMDD-NN`, and other runs are `r-YYYYMMDD-NN`.
- The deploy container lives for exactly one run, is named `polycloud-deploy-<run-id>`, and is removed at the run's
  end, which deletes its sign-ins.

| Kind | Started by | What it may change | Checks before it starts |
|---|---|---|---|
| `create` | `make create-all`, `make create …`, and the first-time `make apply` (section 4) | Bootstrap and baseline stacks, GitHub settings, the idle clock, the cleanup workflow switch. Then session stacks, under a session run it starts. | The lab identity check for every cloud. No cleanup or budget gate, because this run creates them. Its session part passes the full session gate. |
| `session` | `make session-start` | The session stacks of the sites in its record | The full session gate (below) |
| `destroy` | `make destroy-all`, `make destroy …` | It applies nothing. It runs the wipe (3.8) for its clouds, removes them from `LAB_ACTIVE_CLOUDS`, and disables the cleanup workflow when no listed cloud remains. Local states stay on the Mac. | The lab identity check, and the owner's confirmation |
| `close` | `make session-close` | Nothing. Cost reads, plus AWS cost allocation tag activation (3.9). | The lab identity check |

**The session gate** refuses to start a session when any of these holds:

- the signed-in identity in any cloud of the session isn't the lab's (0011);
- the last successful cleanup run on the default branch is older than the policy allows. A scheduled run or a
  dispatched run counts, so the run `create-all` dispatches counts too. The check uses only run metadata from the
  public GitHub API: its conclusion, event and time, not its logs;
- the lab is idle (`now − LAB_LAST_SESSION_AT` exceeds the idle period). This is the wipe-in-progress signal, derived
  from the idle clock. The session refuses and asks for `create-all`, which resets the clock;
- `delete_enabled` is false for any cloud of the session in `contracts/cleanup-<provider>.yaml`, as of that run's
  `head_sha`;
- any cloud of the session lacks its guardrail, as defined per cloud in `contracts/cost-policy.yaml`:
  - AWS and Google Cloud: budgets;
  - Azure: budgets, or, while the subscription's `quotaId` is the Free Trial offer, an active spending limit
    (`subscriptionPolicies.spendingLimit` is `On`) [S47];
- the cleanup workflow's state isn't `active` after the session start has enabled it through the API (2.7);
- a cloud of the session isn't listed in `LAB_ACTIVE_CLOUDS` (below).

**`LAB_ACTIVE_CLOUDS`** is a GitHub repository variable listing the clouds that are built:

- A `create` run adds its clouds to it. If the lab is idle or wiped when the run starts, it replaces the list with
  its own clouds instead, so wiped clouds aren't left in it. `destroy` runs remove their clouds.
- The cleanup job runs adapters only for the clouds it lists, so a destroyed cloud is left out cleanly.
- `destroy-all`, or destroying the last listed cloud, disables the workflow. Otherwise the workflow stays on for
  the other clouds.
- After an idle wipe the variable keeps its old value. The cleanup job can't write variables with its
  `GITHUB_TOKEN`, so the next `create` run replaces it (above).

**Every `create` run begins with the start actions in 2.3:** set the clock, update the list, then wait for or cancel any
in-progress cleanup run. `cloud-credentials` owns them, and this includes the first-time `make apply` runs. So a newly built
cloud is never taken for an idle one.

**Session flow:**

- **Start:** after the gate, set the idle clock `LAB_LAST_SESSION_AT` (the owner is signed in to GitHub).
- **End:**
  1. destroy the session stacks in reverse order;
  2. run the leftover check;
  3. record the timings (CON-4);
  4. write the estimated cost report;
  5. set the idle clock;
  6. remove the deploy container.
- **Close, the next day:** a `close` run writes the measured cost report and runs the after-end check (3.9).

### 3.8 Cleanup job, idle wipe and leftover check

- **Parts:**
  - `cleanup-core`: classes, order, wipe mode, reports, leftover mode and the workflow;
  - one adapter per cloud: its own Go module and binary, implementing `inventory` and `delete` as defined in
    `contracts/inventory-record.schema.json`.

  The workflow and the Make fragment find adapters by directory.
- **Runs:**
  - hourly from `.github/workflows/cleanup.yml`, which reads the idle clock from repository variables;
  - on demand from the deploy container: as the leftover check, or as the wipe in `destroy-all`.
- **Identity:** as in 2.8. In the hourly job, each cloud's identity trusts only the `cleanup` environment's
  subject. It can list, read and delete everything the lab made, but never create a billable resource. The one exception
  to "creates nothing" is Google Cloud's billing-account role, which can also create budgets and change exports (2.8).
- **Coverage:** every region enabled in each account.
  - AWS: Resource Explorer, through a user-owned local index and a view in every enabled region, managed by
    `aws0-account` [S12a]. Resource Explorer is on by default, and a first search in a region can create an index
    and view automatically, while each region allows only one user-owned index [S12a]. So `aws0-account` adopts
    any index and view it finds, through adopt lookups (3.6), as it does the anomaly monitor. AWS's automatic setup is
    triggered by either `Search` or `ListResources` [S12a]. So the adapter calls each of them only with a lab view
    ARN (the lab's own tagged views), and never calls either in a region without a lab view, where it relies on
    direct listing instead. It never causes an index or view to be created, even after wipe step 4. There is no aggregator index:
    after one is deleted, AWS refuses to promote another for 24 hours, so a rebuild within a day of a wipe would
    fail [S12a]. Local indexes have no such wait.
  - Azure: Resource Graph [S12b].
  - Google Cloud: Cloud Asset Inventory in both projects [S12c].
  - Each adapter also lists directly any billable type those services miss, and every type that takes no tags
    (3.4).
  - **Azure, directly:** budgets, Cost Management exports, policy assignments, role assignments and custom role
    definitions at subscription scope.
  - **AWS without Resource Explorer:** the adapter lists directly everything that can outlast wipe step 4, or exist
    before `aws0-account` is built: IAM users with their login profiles, virtual MFA devices, roles, policies and
    OIDC providers, budgets, anomaly monitors and subscriptions, data exports and their S3 buckets, and Resource
    Explorer itself. So its inventory works with no index, after a wipe and in the reconcile of 2.3.
  - **The reconcile inventory in a `create` run** runs just before each instance's apply, with that apply's
    sign-in (2.3 step 4): root for `aws0-bootstrap`; the baseline role for `aws0-account`, which exists by then
    because the bootstrap apply and the owner-user step come first; the owner on Azure and Google Cloud.
  - **`ce:` calls are billed** (section 4), so only wipe mode lists and deletes anomaly monitors and subscriptions.
    The hourly mode never calls `ce:`; those resources are `expires=idle` (class 2) anyway.
- **Hourly classes, evaluated in this order for each resource** (an earlier match wins):
  1. **Excluded:** things that existed before the lab, or that the provider owns, listed per cloud in
     `contracts/cleanup-<provider>.yaml`. For example:
     - AWS: default VPCs and their parts;
     - Azure: every role assignment of the owner's principal (its object ID is in `contracts/accounts/azure.yaml`).
       The cleanup identity's role-assignment condition also blocks deleting them (2.8);
     - Google Cloud: the Google-provided billing dataset;
     - every cloud: the account, subscription or billing account itself.

     **Provider-owned objects** are excluded by a rule per cloud, never by guessing from names. They are free, some
     can't be deleted at all, and they aren't lab resources, so they aren't COST-5 exceptions:
     - AWS: IAM roles under the path `/aws-service-role/` (service-linked roles) [S58]. Known ones:
       `AWSServiceRoleForSupport`, which every account has and which can't be deleted;
       `AWSServiceRoleForTrustedAdvisor`; and `AWSServiceRoleForResourceExplorer`, which the first index creates
       and AWS never removes. Also AWS-managed policies, whose ARNs are in the `aws` account (`arn:aws:iam::aws:`);
     - Azure: role and policy definitions Azure provides (`roleType` `BuiltInRole`; `policyType` `BuiltIn` or
       `Static`);
     - Google Cloud: Google-managed service agents, whose emails are in Google-owned domains such as
       `gcp-sa-*.iam.gserviceaccount.com`, and the role grants Google makes to them.

     **Provider defaults** are provider-owned too: objects a provider creates by itself in every account or region.
     Where the provider documents an attribute or a fixed ARN for them, the exclusion uses it. Known ones on AWS:
     default VPCs and their parts (`IsDefault`), the default EventBridge bus (`event-bus/default`), and Athena's
     `primary` workgroup (`workgroup/primary`). The last two can't be deleted [S59], and none needs to be. A default that isn't
     listed is still covered by the general rule below.

     **The general rule: anything unmarked and not billable isn't the lab's.** The lab marks everything it
     creates (tags, or the 3.4 fallback marking), so an object without the lab's marking, of a type that isn't on
     the cloud's billable list, wasn't made by the lab. Examples: an unlisted provider default; an unmarked Azure
     budget, export, policy assignment, role assignment or custom role definition at subscription scope; a Google
     Cloud budget whose `displayName` doesn't start with `pc-`; on AWS, an IAM user, role or customer-managed
     policy outside the lab's name prefix, which the cleanup role can't delete anyway (2.8). These are reported,
     never deleted.

     Excluded objects of every kind here are ignored even if they carry an `expires`, and never count against
     "empty": the self-removal stage never waits on them.
  2. **Persistent** (`expires=idle`): kept. Only the wipe deletes them.
  3. **Expired** (a valid timestamp in the past): deleted.
  4. **Unmarked billable** (no valid `expires`, a type on the cloud's billable list, in a session scope, older than
     the grace period): deleted. An unmarked billable object outside a session scope is only reported by the
     hourly runs, and the wipe deletes it. Anything unmarked and not billable is in class 1.
- **Idle wipe:**
  - It runs when `now − LAB_LAST_SESSION_AT` exceeds the idle period, or when the clock is missing while lab
    resources exist.
  - It deletes every object that isn't in class 1, in the order in 2.3: everything lab-marked (a lab-marked
    resource group or project takes its contents with it), and every unmarked object of a billable type. It
    retries each hour until every cloud is empty apart from the cleanup identities and class 1, then runs the
    self-removal stage (below). Guardrails stay until everything billable is gone.
  - **A refused deletion of an unmarked object** moves it to class 1 for the run only when the error is one that
    `contracts/cleanup-<provider>.yaml` lists for that type as a provider default that can't be deleted, by type
    and error code, recorded from fixtures. It is then reported, never counts against "empty", and fails only the
    first run of each UTC day, so it causes at most one email a day and never blocks self-removal. Any other
    refused deletion of an unmarked object fails every run.
  - **A refused deletion of a lab-marked object** always counts against "empty" and fails every run, whatever the
    error, like any other failed deletion. So a protected, locked or retained lab object keeps the guardrails and
    the cleanup identities in place until it is gone.
  - Objects reported as not the lab's appear in every run report.
  - **Warning:** from one day before a wipe is due, the first run of each UTC day fails, so GitHub emails the owner.
- **The self-removal stage** is entered only in a run that has found every listed cloud empty apart from the cleanup
  identities and their trusts, and class 1 objects, which never count. In that one run, each cloud removes its own trust and identity. The run then disables
  the workflow, whether or not every step worked. If any step failed, the run fails, so GitHub sends one email, and
  that cloud is left for `destroy-all`. The job keeps no state between runs, so it never retries against a cloud it
  can no longer sign in to.
- **How each identity removes itself, last:**
  - **Azure:** the managed identity deletes its own resource group, `pc-az0-bootstrap`, which removes the identity
    with it. Then it deletes its own subscription-scope role assignment. Assignments keep granting access while the
    deleted identity's token is still valid [S43]. That leaves its custom role definition, now unassigned: Azure
    refuses to delete a role definition while any assignment references it [S55], and once its own assignment is
    gone the identity has no permissions. Deleting it would need `roleDefinitions/delete`, which no built-in role
    grants without also allowing role writes, against 2.8's no-grant rule.
  - **Google Cloud:** the service account deletes the `lab` project, then, as its very last call, the `persist`
    project that contains it and its identity pool. Nothing is left.
  - **AWS:** a role can't be deleted while it still has a policy, and once its last policy is gone it can't act
    [S42]. So the unattended wipe:
    1. has already deleted the owner IAM user (wipe step 5);
    2. deletes the OIDC provider;
    3. deletes its own inline policies, the one that grants `iam:DeleteRolePolicy` last.

    That leaves one inert role whose trust names only principals that no longer exist. The trust isn't changed, so
    the role needs no `iam:UpdateAssumeRolePolicy` (2.8).
- **The two known leftovers,** after an unattended idle wipe, as COST-5 names them:
  - one AWS IAM role, with no permissions and a trust whose principals no longer exist [S42];
  - one Azure custom role definition, with no assignments [S55].

  Both cost nothing and grant nothing. `destroy-all` removes them, as root on AWS and as the owner on Azure. The
  next `create-all` updates both in place, since their states still hold them.
- **Not leftovers, but they outlast a wipe.** None of these is a resource that can bill or be used:
  - AWS Cost Explorer stays enabled, because it can't be disabled [S36]. Its anomaly monitor and subscription are
    deleted in wipe step 3;
  - Google Cloud's deleted projects stay in their 30-day pending deletion, with billing already stopped [S27];
  - Google Cloud's billing export settings have no API [S37], so they stay, pointing at the deleted project;
  - Google Cloud's anomaly alerts have no API. They stay on, as they are by default, sending to the Billing Account
    Administrators, which include the owner [S29]. The design relies on that default, so no step is needed;
  - AWS cost allocation tag activations stay active. They are account settings, not resources;
  - after an idle wipe, the billing account's IAM policy may keep `deleted:` entries for removed service accounts.
    They are inert, and `destroy-all` removes them as the owner.

- **Deletion switch:** one per cloud, `delete_enabled` in `contracts/cleanup-<provider>.yaml`.
  - It ships off.
  - It is set on once, by a fast-path code change, after the adapter's first dry run against the real account
    passes. It stays on from then on, so later builds don't touch it.
  - The session gate refuses sessions in a cloud while it is off.
- **Output and public logs.** Actions logs in a public repository are public, so the run report prints only:
  - a mode line for each cloud;
  - counts per class, type and region;
  - for lab resources: name, site and expiry;
  - for anything else: type, region and a short hash of its ID.

  It never prints properties, addresses or full inventories, and it uploads no reports or inventory data as
  artefacts. Account identifiers aren't secret [S35].
- **Binaries from the build job to the run job:** the build job, which has no credentials, packs the core and
  adapter binaries into one `tar` archive (which keeps their executable bits) and uploads it as the run's only
  artefact, with a retention of one day. It outputs the archive's SHA-256. The run job downloads the archive,
  checks that digest before unpacking it, and runs nothing else.
- **A run fails when a cloud listed in `LAB_ACTIVE_CLOUDS` has no adapter executable,** so a run that finds no
  adapters can never succeed and pass the session gate.
- **Failure and email.** GitHub emails the owner when a run fails. Scheduled-workflow notifications go to the user
  who last enabled the workflow, which every session start and `create-all` does with the owner's sign-in, but only
  if that user has email notifications for Actions turned on [S56]. That personal setting has no API, so it is
  2.12 item 10, and a `cleanup-core` cloud proof checks that a failed run's email arrives. A run fails when:
  - it deletes anything in class 3 or 4, because a teardown missed it;
  - a deletion fails. The one exception is an unmarked object refused with an error listed in its cloud's cleanup
    contract, which fails only the first run of each UTC day (Idle wipe, above);
  - a wipe is due within a day, on the first run of the UTC day.
- **What is guaranteed:**
  - **Session resources** are deleted within the expiry margin plus one run. The leftover check at every session
    end catches anything left behind.
  - **Everything else** is deleted within the idle period plus one run after the last session, except the two known
    leftovers above and the provider-owned objects, which aren't lab resources, provided GitHub's schedule is still enabled at that point. Every session start enables it
    again (2.7). Whether that also resets GitHub's 60-day timer isn't documented (section 5).
- **Leftover mode,** for a session ID:
  - It lists every resource carrying that session ID, and every unmarked resource of a billable type, in any
    region.
  - It exits non-zero if there are any, and writes `evidence/runs/<id>/leftover.json`.
  - With `--all`, it lists every non-excluded lab resource. `destroy-all` uses this to prove the accounts are
    empty.

### 3.9 Session cost report

- **Inputs,** read in a `session` or `close` run with each cloud's cost-read identity:
  - **AWS:** FOCUS through Data Exports, to the export bucket, found by tag [S11].
  - **Azure:** a FocusCost export from Cost Management, to the export storage account, found by tag [S9].
  - **Google Cloud:** the FOCUS export (Preview) in the active `persist` project. It writes to Google's immutable
    dataset `gcp_billing_immutable_<billing account>_<location>`, whose storage Google pays for [S6]. The report
    finds it by that pattern.
    - The fallback, if the Preview changes, is the generally available standard usage cost export, mapped onto
      FOCUS columns. It is turned on with the FOCUS export in the same console step (2.12 item 6), so it already
      has data.
  - **AWS cost allocation tags** can be activated only once their keys have appeared, which takes up to 24 hours
    after the first tagged resources exist [S4]. So the cost report's `activate-tags` step runs in every `close`
    and `session` run, and retries until the mandatory keys are active. A first `create-all` doesn't wait for it.
    Its Cost Explorer calls are billed, so it makes one status check per run and an update only while keys are
    inactive (section 4).
  - **Google Cloud export delivery:** the cost report's `export-check` step runs in every `close` and `session` run.
    It checks that the FOCUS and standard export tables in the `persist` project have rows, and reports in the run
    record until both do. If neither has rows a day after the console step, the run fails and names 2.12 item 6.
- **Output:** `evidence/runs/<session-run-id>/cost.json` and `cost.md`, in the session's own run directory. The
  session end writes them with estimated figures. The `close` run, whose record names that session, rewrites
  them with measured figures (3.10 mounts that directory for it). They give:
  - cost per site and per tenant, before and after credits;
  - one unattributed line per provider for the session window;
  - each figure labelled estimated or measured, with the time of the data.
- **After-end check,** in the `close` run: it fails when any cost tagged with the session's ID accrued after the
  session ended plus a settling margin.

### 3.10 Images, dev containers and the deploy container

- **Images:**
  - `infra`: Terraform, tflint, the three cloud CLIs (AWS CLI 2.32.0 or later, for `aws login` [S28]), the GitHub
    CLI, kubectl, helm and talosctl.
  - `go`: the Go toolchain.
  - Later, one image per toolchain, added by the first package that needs it.
- **Names:** `ghcr.io/<owner>/polycloud-<image>`. Consumers pin the multi-arch index digest listed in
  `containers/images.lock`.
- **Builds:**
  - from official upstream bases, pinned by digest;
  - OS packages at exact versions;
  - tools pinned in `containers/pins.yaml` by version, release date and checksum;
  - a non-root user;
  - in CI, built natively for both architectures, signed keylessly through GitHub OIDC, with an SBOM and
    provenance.
- **Dev containers on the Mac:** the Apple `container` CLI, one per package, named `polycloud-<id>`.
  - They mount only the package's worktree and named cache volumes. Never state, CLI configuration or keys.
  - They have CPU and memory limits.
  - Ports are published on localhost only.
  - They get no credentials.
  - **They never get a network,** and no variable or flag gives them one. Why: QA measured that the default network
    reaches the home router, the homelab on the LAN, the tailnet and the Mac's own services, while untrusted package
    code may run in a dev container (SEC-9, CON-3).
- **Container runs with a network,** apart from the deploy container (below), which needs it to reach the clouds,
  are only one-shot runs, each its own make target, in which only a pinned tool or a committed script runs and no
  downloaded code runs:
  - the four networked lines `dev-images` already allows: `terraform-init` and `terraform-lock-patch` (Terraform
    fetches providers and checks them against the lock file's hashes, but doesn't run them), `images-public` (the
    committed `containers/scripts/check-public.sh`, with curl) and `images-verify` (cosign's verifications);
  - the image builds' download steps (`apt-get update`, `apt-get install --download-only` and `fetch.sh`);
  - `make pin-check`, the second named exception below.

  Downloaded code is built, tested and run only in a container with no network. A later package installs its
  dependencies in a one-shot download target of its own, and each new networked line goes to the security engineer's
  review, like a new mount. Source: the owner's decision 2.12 of 2026-12-10, in the `dev-images` plan, sections 3.2
  item 4 and 3.14 (0006).
- **The named exceptions for credentials and network** (0010). The owner allowed the first two on 2026-12-10. The
  third isn't an owner's exception: it is existing merged behaviour of `images.yml`, which the `pin-check` plan
  (section 3.14) names, recorded here unchanged. Besides the deploy container and these three, no container gets a
  credential. Any further credential needs the owner's own exception, and so does any networked run that doesn't fit
  the one-shot rule above:
  1. **In CI only, the `make pin-check` container gets the job's own `GITHUB_TOKEN`,** read-only (`contents: read`),
     issued per job and never stored, which `pin-check` sends to `api.github.com` alone. Why: anonymous REST API
     calls are limited to 60 an hour per IP address, GitHub's hosted runners share addresses, and the job's token has
     a per-repository limit instead [S64]. Nothing long-lived is added (SEC-2). On the Mac it never gets a token.
  2. **On the Mac, `make pin-check` gets a fenced network,** because its 7-day release-age check reads live release
     data (its done-when in section 6: "run live in the go container"). The fence:
     - the committed `go` image by digest, no volume, no ports, the worktree read-only, and no credentials or
       environment;
     - only `pin-check` runs, built there offline from a module with no dependencies, so no downloaded code runs;
     - HTTPS over IPv4 only, to a fixed list of public hosts, refusing private, loopback, link-local, LAN and tailnet
       addresses, checked on the address actually dialled. IPv4 only, because Apple's `container` gives containers
       IPv6 [S66] and a home network's IPv6 addresses are global, so no private-range list catches them;
     - any change to its run line, its image or its egress controls goes to the security engineer's review.
  3. **`images.yml`'s BuildKit builder container** already receives short-lived, push-scoped GHCR tokens from buildx
     through the build session, to push the images [S65]. This is existing merged behaviour (`dev-images` plan,
     section 3.11), named in the `pin-check` plan, section 3.14. No owner decision covers it, and nothing here
     changes it.

  Sources for the first two: the `pin-check` package's owner decisions 1, 3 and 4 (2026-12-10: item 3 is the
  orchestrator's, which the owner confirmed in item 4), and the `pin-check` plan, sections 3.14 and 8. REPO-7 in
  `docs/requirements.md` and the `AGENTS.md` "Containers" rule still name only the deploy container. A separate
  documentation package rewords them to match.
- **The deploy container** (0010, 0011), one per run, from the `infra` image:
  - Its mounts, and nothing else:
    - the run's worktree, **read-only**: stack code, `contracts/`, and the prebuilt tool binaries;
    - `evidence/runs/<run-id>/`, **writable**, for the run record and its reports. A `close` run's record names
      the session it closes, and that session's `evidence/runs/<session-run-id>/` is mounted **writable** too, so
      the measured cost report lands next to the session's results (3.9);
    - the state directories of the instances its run applies, **writable**. REPO-7's "the stacks the run applies"
      means the same;
    - in-memory tmpfs mounts at `/run/plans`, for plan files and plan JSON (2.9), and at `/run/tf`, for
      Terraform's working data; its own filesystem holds sign-ins and the provider cache.
  - **Terraform in the read-only worktree:** `TF_DATA_DIR` is `/run/tf/<instance>`, so `.terraform/` is never
    written to the stack directory. `init` runs with `-lockfile=readonly` against the committed
    `.terraform.lock.hcl`. Providers are downloaded at `init` from the registry and verified against the lock
    file's hashes, into `TF_PLUGIN_CACHE_DIR` in the container's own filesystem. They are the only thing a run
    downloads, and they are gone with the container.
  - **Tool binaries** (`plan-check`, the cleanup core and adapters, `cost-report`, the lab and session tooling,
    `tools/credentials`) are built beforehand by `make tools-build` in the `go` container, with no credentials,
    into the gitignored `build/bin/linux-<arch>/` of the worktree. Every main package sits in a
    `cmd/<name>/` directory at any depth under `tools/`, in whichever module (`go.mod`) contains it, and
    `tools-build` builds each one to `build/bin/linux-<arch>/<name>`. Names are unique across `tools/`. Like
    Go's `./...`, it skips every `testdata/` directory, where test fakes live (such as `cleanup-core`'s fake
    adapters under `tools/cleanup/core/testdata/`), so no fake is ever built into `build/bin/` or reaches CI. The
    cleanup core is `tools/cleanup/core/cmd/cleanup/`, and each adapter is
    `tools/cleanup/<provider>/cmd/cleanup-<provider>/`. The core finds adapters as the executables named
    `cleanup-<provider>` in its own directory: `build/bin/linux-<arch>/` on the Mac, and the unpacked binaries
    archive in CI (3.8). The deploy container runs only those binaries,
    as 0007's rule for CI also requires: credentials only ever reach code built without them.
  - **How a package runs its tool there:** its make fragment calls `make deploy-exec TOOL=<name> ARGS=…`, which
    `cloud-credentials` owns. That target runs `tools-build` if needed, then runs the binary inside the run's
    deploy container, with the run's sign-ins.
  - It never mounts SSH or signing keys, or the host's CLI configuration.
  - Sign-ins happen inside it (2.8, 2.12). Lab-only CLI configuration is generated inside it from
    `contracts/accounts/`.
  - Tokens and logins (cloud and GitHub) live only in its own filesystem, and are deleted with it.

### 3.11 CI and GitHub settings

- **GitHub settings are code,** in the stack `infra/github/repository/` (instance `gh0-repository`), applied by
  `create-all`:
  - the `cleanup` environment, limited to the default branch;
  - secret scanning and push protection;
  - Actions permissions: a read-only default token, and approval for workflows from forks.

  The idle clock's value is written by the session tooling, not by the stack.
- **Workflows:**
  - One or more workflow files per package, never shared between packages.
  - `permissions` are least privilege. Only `cleanup.yml` and `images.yml` get `id-token: write`, and only
    `cleanup.yml` uses the `cleanup` environment.
  - Only the cleanup workflow's final job gets `actions: write`, to disable its own workflow after a complete wipe.
  - No `pull_request_target`.
- **Pins:** actions are pinned by full commit SHA, which `pin-check` proves. CI uses the same images, by digest, as
  the Mac.
- **No Terraform plan or apply in CI.** State is local (CON-5).

## 4. Cost

All figures are estimates unless a source is cited.

- **Per hour while running: about $0.**
  - Nothing billable runs in this increment.
  - GitHub Actions on standard runners and GHCR are free for public repositories [S12][S13].
  - These have no charge:
    - AWS Budgets without actions [S7];
    - AWS Cost Anomaly Detection [S8], though Cost Explorer API calls are billed (below);
    - AWS Resource Explorer [S12a] and Cloud Asset Inventory [S12c];
    - Azure's Cost Management features [S9];
    - Google Cloud budgets and anomaly detection [S29].
- **What persists between sessions,** and for at most 7 idle days:
  - identities and the baseline: free objects, plus megabytes of cost exports in S3 and Azure Storage;
  - Google Cloud's FOCUS dataset, whose storage Google pays for [S6];
  - the standard usage cost export dataset in the `persist` project. Its storage is billed to the lab, but stays well
    within BigQuery's free 10 GiB a month [S26];
  - outside the clouds: the repository, the images in GHCR, and the local state.

  The estimate is under $0.50 a month, against COST-4's $5. The idle wipe also caps how long it can last.
- **Cost Explorer API calls are billed,** at $0.01 per request [S36]. The hourly mode of the cleanup job never
  makes them. These do:
  - `activate-tags`, in a `close` or `session` run: one status check, plus one update until the keys are active;
  - a `create` run that applies `aws0-account`: the Cost Explorer check, the two anomaly adopt lookups while the monitor
    and subscription aren't in the state, and the plan's refresh of both, about five calls;
  - the wipe: listing and deleting the subscription and monitor, about four calls, plus two for each hourly retry
    after that.

  Estimated at under $0.10 a month, at a few sessions a month, and about $0.10 for each wipe.
- **One-off cloud proofs:**
  - The cleanup canaries use free resources. Estimated at $0.
  - Proving a gross budget alert end to end needs a small real spend. Estimated at no more than $1 per cloud.
- **Worst cases with the guardrails in place,** taking the full topology at about $2 an hour:
  - **Forgotten after a session:** deleted within the margin plus one run. About $6 with a 3-hour margin.
  - **The cleanup job down as well:** the full topology's first gross budget alert arrives after about 2 days at
    worst, even while credits last. About $100. Azure's own alert can take up to about 4.4 days on pay-as-you-go.
    Each provider's budget cadence sets its delay, at the cost policy's first threshold of 25% of each cloud's share
    (estimates):
    - Google Cloud usually alerts first, after about 38 hours (about $76). It calculates actual spend typically
      within 24 hours and sends budget notifications several times a day, but documents no upper limit on that
      delay [S63];
    - AWS after about 51 hours, because it refreshes budgets up to three times a day, 8–12 hours apart [S61]. Since
      Google's delay has no documented limit, this is the bound for the full topology;
    - Azure after about 58 hours, and about 106 hours (about 4.4 days) on pay-as-you-go, whose cost data can be up
      to 72 hours late [S9][S62]. A forgotten Azure-only topology, about $0.67 an hour with no anomaly detection
      (2.7), costs about $71 by its first alert.

    The worst case doesn't count on anomaly detection, which needs spend history first (2.7). Source: the
    `naming-tags` plan, section 3.13 and section 9 item 15, from that package's owner decision 3.
  - **A whole forgotten lab:** wiped within 7 days plus one run. Its persistent part costs cents.

**COST-8, what can be proven when:**

| Proof | Before any account | Needs an account, $0 | Needs spend |
|---|---|---|---|
| Naming, tags, schemas | `terraform test` with mocked providers, and schema examples | – | – |
| Plan check | Plan JSON fixtures | Real plans, in the deploy container | – |
| Address plan | The checker | – | – |
| Dev images, pins | Local builds of both architectures; `pin-check` | – | – (publishing needs a GitHub push) |
| Secret scanning | Local scan of the full history | – | – (CI needs a GitHub push) |
| Credentials, identities | Identity checks against fixtures; dev containers shown credential-free | Bootstrap applied, the sign-in chain, the OIDC trust, refusing a non-lab identity | – |
| GitHub settings | `validate` and mocked tests | – (needs the GitHub repository) | – |
| Account stacks | `validate` and mocked tests | `apply`: everything in them is free | A gross budget alert firing end to end, ≤ $1 |
| Cleanup core and adapters | Fixture tests, a dry run, and a wipe against a fake adapter | A dry run against the real account, then deleting a free canary | – |
| Cost report | FOCUS fixtures | The first delivery of an export (about 24 hours [S11]) | Comparing a real session with the console, and the after-end check |
| Lab lifecycle (REPO-8) | `create-all` and `destroy-all` against fixture stacks | `create-all` from empty accounts, then `destroy-all` back to empty, then an idle wipe triggered by setting the clock back | – |
| Session lifecycle | A dry run against a fixture stack | The gate against real cleanup runs | The first real session |

**First time per cloud, during development:**

1. Local proofs pass for every package that touches the cloud.
2. The owner approves the spend request and signs up (2.12).
3. A code change commits `contracts/accounts/<cloud>.yaml`.
4. `make apply` (from `cloud-credentials`) applies `gh0-repository` first, if it isn't applied yet, then the
   cloud's bootstrap instance, then its baseline instance. Each is a `create` run, so it begins with the start
   actions in 2.3 (clock, `LAB_ACTIVE_CLOUDS`, no cleanup run in progress), and its no-API steps run in their
   `stack.yaml` position. These are the identity and account packages' cloud proofs. On AWS, the cost allocation
   tags are activated by a later `close` run, at least 24 hours on (3.9). AWS's Resource Explorer then needs up
   to 36 hours to index everything [S12a]. Azure budgets can need up to 48 hours [S9].
5. The adapter's dry run against the real account passes.
6. The one-time fast-path change sets `delete_enabled: true`. It requires a successful `create` run that set the
   idle clock (3.7). Its QA is the canary deletion.
7. From then on, a full `make create-all` works, which is `lab-lifecycle`'s cloud proof.

**Cloud proofs that wait for later packages.** A package is accepted on its local proofs. Its cloud proofs run once the
packages they need exist, and QA records them against the package then. Until then, the package merges with its
cloud proofs marked pending in its handback.

| Package | Its cloud proof runs after |
|---|---|
| `cloud-credentials` | `github-settings` and the cloud's identity package (step 4 above) |
| `aws-identity`, `azure-identity`, `gcp-identity` | `github-settings`, whose stack is applied first (step 4 above) |
| `plan-check` | the cloud's identity and account packages |
| `cost-report` | `session-lifecycle` and the cloud's account package, at the first session's `close` |
| `cleanup-core` (its email proof) | `github-settings`, and the owner's first enabling of the cleanup workflow |
| `aws-account` (its second proof) | `lab-lifecycle`'s idle-wipe proof, and so `cleanup-aws` with its switch on |
| `lab-lifecycle` | `cleanup-aws`, `cleanup-azure` and `cleanup-gcp`, each with its switch on (step 6 above) |
| `session-lifecycle` | every package in steps 7 and 8 of the package order (section 6), at the first real session |

**The order to open the accounts in:**

- **AWS first,** once the local proofs pass. Its credits last longest: the FAQ says 6 months, while the terms and
  the launch post say 12 months on the Paid plan [S22], so plan on 6.
- **Google Cloud and Azure** only when the first increment that runs there is ready.
- **Azure:** at least 48 hours before its first session. Its 30-day credit is the shortest.

## 5. Risks

| Risk | Blast radius | Mitigation or acceptance |
|---|---|---|
| **Accepted (O-1):** an idle wipe deletes data and backups after 7 days without a session | A showcase restarts from fresh synthetic data | The warning email a day before. The data is synthetic (APP-7). Setting the idle clock is part of every session. |
| The cleanup job deletes the wrong thing (a bug) | Session resources, or the whole lab if the idle logic misfires | Dry run until the switch is set. A missing clock while lab resources exist triggers a wipe, which is the cost-safe direction. The warning email a day before every wipe. Fixture tests for every class and for the wipe order. |
| The cleanup job deletes something that existed before the lab | A broken account | Exclusions are evaluated first and cover what existed before, such as AWS default VPCs and the owner's Azure role assignments, and provider-owned objects by a rule per cloud (3.8). Unmarked objects of a non-billable type, unlisted provider defaults included, are only reported (3.8). The wipe deletes an unmarked object only if it is of a billable type, in an account that is the lab's alone (CON-2). The Azure cleanup assignment's condition refuses deleting the owner's assignments. Identities are deleted only in the wipe. |
| The cleanup job doesn't run (schedule dropped or disabled, OIDC broken) | Forgotten resources bill until the first gross budget alert: for the full topology after about 2 days at worst, about $100; for an Azure-only topology after up to about 4.4 days on pay-as-you-go, about $71 (section 4) | The leftover check at every session end. The gate refuses a session when the last run is stale, the switch is off, or the workflow isn't active after being enabled. Budgets. The Azure spending limit during the trial. |
| **Accepted, unverified:** GitHub doesn't document whether enabling an active workflow resets its 60-day inactivity timer | If the last repository activity was more than 60 days before a wipe falls due, the schedule may already be off, and the idle wipe doesn't run until the next session or `create-all` enables it again | Every session start and `create-all` enables the workflow (2.7). Gross budget alerts continue. No push is required. |
| **Accepted:** GitHub Actions is a single shared service for CI, cleanup and the idle clock (AV-5) | Cost guardrails delayed. Serving traffic is unaffected (AV-6). | Accepted, within budget. Leftover check and budgets as backstops. |
| A delete-capable identity is federated to a public repository's CI | Anyone who can run the `cleanup` environment can wipe the lab. It can't create billable resources, and can't grant or widen access to reach an identity that can (2.8), so it can't be used for crypto-mining. | The trust is the exact environment subject, the environment is limited to the default branch, and only the owner can push. `contracts/roles.yaml` is checked for grant and trust permissions, and a cloud proof shows the AWS cleanup role can't change the deploy role. Reviewed in `cloud-credentials`. |
| The GitHub token from a device sign-in may stay valid at GitHub after the container is gone | Repository settings, until the token is revoked | It lives only in the deploy container. The `cloud-credentials` plan picks GitHub's shortest-lived option and records how to revoke it. |
| Public cleanup logs leak inventory details | Resource details in public | Only lab names, counts and hashed IDs are printed, and no reports or inventory data are uploaded. The only artefact is the binaries archive, kept for one day (3.8). |
| A plan or apply reaches an employer's or another tenant's account (SEC-9) | Changes to an account that isn't the lab's | Identifiers are pinned in the provider configuration and checked by the deploy container. The host's CLI configuration is never mounted. (0011) |
| Root is used on AWS for bootstrap and `destroy-all`, and once in the console to open Cost Explorer | Unrestricted access, for that run or console session | Only for those two runs, through short-lived `aws login`, and the one console step of 2.12 item 5, all with root MFA. Everything else goes through the owner's IAM user and the lab's roles (2.8). |
| A compromised provider plugin in the deploy container uses the run's credentials | The lab's accounts, for one run | Official providers only, lock-file hashes, no third-party modules, short lifetimes, and no keys in the container (0010) |
| **Accepted (owner, 2026-12-10):** `make pin-check` runs project code with a network on the Mac, and with the job's read-only `GITHUB_TOKEN` in CI (3.10) | On the Mac, whatever its egress guard misses, since the guard is project code. In CI, read access to this public repository's contents until the job's token expires. | The fence of 3.10: the committed image by digest, no volume, no credentials on the Mac, a module with no dependencies built offline, IPv4 to fixed public hosts only, checked on the address dialled. The token goes to `api.github.com` alone and is never logged. Any change goes to security review. |
| **Accepted:** the two known leftovers after an unattended wipe, an inert AWS role and an unassigned Azure custom role definition (3.8) | None: neither grants anything or costs anything. The AWS role's trust names only principals that no longer exist. | `destroy-all` removes both, and `create-all` updates both in place |
| Local state still lists resources that a wipe deleted | A failed or confused `create-all` | `create-all` sets aside any state whose resources are all gone, and refreshes the rest (2.3). Proven with fixtures in `lab-lifecycle`. |
| Untagged or controller-created resources escape the tags | They bill until the grace period ends, or until the idle wipe | The unmarked-billable class, the leftover check, and the after-end cost check |
| Cost data lags 8–24 hours (up to 72 on Azure pay-as-you-go), budgets are evaluated at most a few times a day, and anomaly detection needs history | The full topology's first budget alert about 2 days late at worst, and Azure's own up to about 4.4 days on pay-as-you-go (section 4); silent anomaly alerts in the first weeks | Gross budgets. Deletion depends on tags and on the idle clock, not on cost data. |
| Azure budgets may not be creatable on the Free Trial offer | No Azure budget alert during the trial | The spending limit caps Azure at its credit during the trial, and the session gate accepts it in place of budgets while the offer is Free Trial (3.7). `azure-account` checks this. |
| Google Cloud's project quota runs out across rebuilds: every build makes two projects, and deleted ones count for 30 days [S19] | `create-all` can't create projects | `create-all` counts the projects first, and stops with the request in 2.12 item 9. Proofs that rebuild are spaced out by the orchestrator. |
| The Google Cloud cleanup identity can create budgets and change exports (Billing Account Costs Manager, with no custom role possible) | Changed budgets or exports. Nothing billable. | Its trust is the exact `cleanup` environment subject. Recorded in 2.8. |
| Google Cloud's FOCUS export is in Preview | Its schema or availability may change | The fallback is the generally available standard export (3.9). |
| Azure Policy's tag deny blocks resources Azure creates itself | Failed deployments | `azure-account` exempts the resource groups Azure is known to create. **For the cluster increment:** handle AKS's node resource group before the first AKS cluster. |
| Terraform replaces a resource because a tag changed | A slower session, or data loss | `expires` is fixed per session. The plan check flags replacements caused only by tag changes. |
| **Accepted:** all Terraform state is on one Mac (CON-5) | Losing it loses track of live resources | The tags and the cleanup job find them. Losing everything is acceptable here (O-1). |
| **Accepted:** the `us-east4` premium (about 13%, to be confirmed), and slot 2 spanning Ohio and Iowa | Google Cloud compute cost in slot 1; latency to the far member in slot 2 | Accepted (0009). The data increment can revisit slot 2. |
| A public Wi-Fi network uses `10.x` and collides with the Mac's routes | The edge site, while on that network | Accepted. No Tier 0 or Tier 1 journey depends on the Mac (TOP-3). |
| The lab-only node network for `bm1` needs a change on the personal homelab | Delays to the bare-metal site | Made in `~/p/homelab` through its own workflow, with the owner's agreement (skill `bare-metal`) |

## 6. Work packages

They run in this order:

1. `repo-skeleton`
2. `dev-images`
3. `address-plan`, `secret-scanning` and `pin-check`, in parallel
4. `naming-tags`
5. `cloud-credentials`, `plan-check`, `cleanup-core` and `cost-report`, in parallel
6. `aws-identity`, `azure-identity`, `gcp-identity`, `github-settings` and `session-lifecycle`, in parallel
7. `aws-account`, `azure-account`, `gcp-account` and `lab-lifecycle`, in parallel
8. `cleanup-aws`, `cleanup-azure` and `cleanup-gcp`, in parallel

Then come the per-cloud first-time steps (section 4) and the end-to-end REPO-8 proof in `lab-lifecycle`.

A done-when item that starts "Cloud proof" needs the named account or the GitHub repository. The orchestrator raises
a spend request for each cloud one, even when the expected spend is $0, because opening an account starts its credit
clock.

```yaml
- id: repo-skeleton
  goal: The shared files that every later package would otherwise edit or need first, each with this one owner, namely the Makefile that includes make/*.mk with a help target, the .gitignore, the .editorconfig, the lint configuration in .yamllint.yaml and .github/actionlint.yaml with a lint workflow, and the AGENTS.md index of section 3.1. It creates no other directory and no placeholder README, because each directory appears with the first package that puts a file in it (section 3.1)
  requirements: [REPO-1, REPO-3, REPO-5, REPO-7, CON-5]
  owner: developer-platform-engineer
  consult: [security-engineer]
  depends_on: []
  paths: [README.md, AGENTS.md, Makefile, .editorconfig, .gitignore, .yamllint.yaml, .github/actionlint.yaml, .github/workflows/lint.yml]
  done_when:
    - git check-ignore confirms that sample paths for state files, .terraform/, plan files, plan JSON and build output are ignored, and that a sample report under evidence/ is not
    - make help succeeds while no make/ directory exists, lists the targets of every make/*.mk fragment, including a test fragment added in a scratch branch, and the Makefile calls only the host tools listed in section 2.1
    - the lint workflow passes actionlint and yamllint in a container, uses only actions pinned by full commit SHA, and declares read-only permissions with no id-token
    - AGENTS.md names every top-level entry of section 3.1 and links to that section for the detail and the owners, without repeating the owners
    - the change adds no README and no empty-directory marker such as .gitkeep outside the listed paths, and git status shows no top-level entry outside section 3.1

- id: dev-images
  goal: The infra and go images (Containerfiles with pinned bases and OS packages, tool pins in containers/pins.yaml, image tests), containers/images.lock, make targets to build images and to start and stop a dev container with the Apple container CLI, make/terraform.mk for fmt, init without backend, validate and test in the infra container, and CI that builds both architectures natively, signs and publishes to GHCR
  requirements: [REPO-4, REPO-7, CON-1, SEC-2]
  owner: bare-metal-engineer
  consult: [security-engineer, sre]
  depends_on: [repo-skeleton]
  paths: [containers/**, make/containers.mk, make/terraform.mk, .github/workflows/images.yml, .github/workflows/terraform.yml]
  done_when:
    - both images build on the Mac for arm64 natively and for amd64 under Rosetta, from an empty build cache
    - every FROM is pinned by digest, every OS package by exact version, and every downloaded tool appears in containers/pins.yaml with version, release date and per-architecture checksum, and the build fails on a deliberately unpinned fixture under containers/testdata/
    - make dev-up starts polycloud-<id> whose inspected mounts are only the worktree and named cache volumes (no state, CLI configuration or keys), with CPU and memory limits, no ports beyond localhost, and no credential variables in its environment
    - in the infra image, terraform, tflint, aws (2.32.0 or later), az, gcloud, gh, kubectl, helm and talosctl report their pinned versions, and in the go image a sample module builds for both architectures
    - make terraform-test runs init without a backend and terraform test with mocked providers for a sample module in the infra container, with no credentials and no state
    - both workflows use only actions pinned by full commit SHA
    - after the owner pushes to GitHub, CI publishes a multi-arch index to GHCR with the workflow's GITHUB_TOKEN, and its signature, SBOM and provenance verify with cosign
    - a make target shows an anonymous pull of every image working after its first CI publish; as a safeguard, it pauses with the exact package-settings step (section 2.12 item 7) only if a package is still private

- id: address-plan
  goal: contracts/sites.yaml with every site from section 3.2 (provider, slot, region and zone names per decision 0009, and address blocks with per-zone subnets inside the section 3.5 split), plus a checker that proves it
  requirements: [NET-5, TOP-1, TOP-2, TOP-3, TOP-6, SEC-9, CON-3]
  owner: network-engineer
  consult: [security-engineer, bare-metal-engineer, kubernetes-platform-engineer, mesh-engineer]
  depends_on: [dev-images]
  paths: [contracts/sites.yaml, tools/address-plan-check/**, make/address-plan.mk, .github/workflows/address-plan.yml]
  done_when:
    - the checker passes on contracts/sites.yaml in the go container, and fails on fixtures with an overlap, a range outside its site block, and a range inside each homelab exclusion
    - sites az1, az2, aws1, aws2, gcp1 and gcp2 each have node subnets in three distinct zones inside their node block, and slots 3 to 4 are reserved but not allocated
    - the checker enforces the provider rules in section 3.5, each shown failing on a fixture
    - 192.168.1.0/24, 10.244.0.0/16, 10.96.0.0/12 and 100.64.0.0/10 are listed as exclusions, and no allocation overlaps them

- id: secret-scanning
  goal: Secret scanning in a container at three points, namely a pre-commit hook that scans the staged changes, a pre-push hook that scans the commits not yet pushed, and CI on every push with the full history, plus make secret-scan for the full history and a runbook for a leaked secret. The hooks live in tools/secret-scan/hooks, and every git commit and git push passes -c core.hooksPath=tools/secret-scan/hooks, as the AGENTS.md commit rule requires, so no git configuration is changed
  requirements: [REPO-5, REPO-1, SEC-2]
  owner: security-engineer
  consult: [sre]
  depends_on: [dev-images]
  paths: [tools/secret-scan/**, make/secret-scan.mk, .github/workflows/secret-scan.yml, docs/runbooks/secret-leak.md]
  done_when:
    - make secret-scan scans the full history of every branch in a container and reports zero findings
    - in a throwaway repository outside this one, a planted fake credential is detected, and the repository is deleted afterwards
    - in that throwaway repository, git -c core.hooksPath=<path to tools/secret-scan/hooks> commit with a staged fake credential is stopped, and git push with that flag is stopped when an unpushed commit (made without the hook) holds one, each naming the file and rule without printing the value
    - both hooks run their scan in a container, need nothing installed on the host beyond section 2.1, and pass on a clean staged change and clean unpushed commits
    - after the owner pushes to GitHub, the CI scan runs on push with the full history and uses only actions pinned by full commit SHA

- id: pin-check
  goal: A tool and CI check proving REPO-4 across the repository, outside testdata/ directories (section 3.1), with its own failing fixtures under tools/pin-check/testdata/, for each of these pin kinds, namely GitHub Actions by full commit SHA, container bases by digest, OS packages in Containerfiles by exact version, tools in containers/pins.yaml by version and checksum, Go modules in every go.mod and go.sum, and Terraform and providers in every required_version, required_providers and .terraform.lock.hcl, with every pinned release at least 7 days old when the check runs, except entries in contracts/pin-exceptions.yaml that cite a critical vulnerability advisory
  requirements: [REPO-4, SEC-2]
  owner: security-engineer
  consult: [developer-platform-engineer, bare-metal-engineer]
  depends_on: [dev-images]
  paths: [tools/pin-check/**, contracts/pin-exceptions.yaml, make/pin-check.mk, .github/workflows/pin-check.yml]
  done_when:
    - in the go container, with recorded release metadata, it fails on one fixture per pin kind named in the goal (an action pinned by tag, a base without a digest, an unversioned OS package, a tool without a checksum, a go.mod release younger than 7 days, a provider version younger than 7 days or missing from the lock file) and on an exception without an advisory, naming the file and the pin each time
    - it passes on the repository as it stands, run live in the go container, skipping testdata/ directories as section 3.1 says
    - a non-compliant fixture placed under a testdata/ directory in another package's path is skipped, and the same file outside testdata/ fails
    - after the owner pushes to GitHub, its workflow runs on every push and fails the build on a violation

- id: naming-tags
  goal: The shared naming module that computes names and the mandatory tags and labels for AWS, Azure and Google Cloud per sections 3.3 and 3.4 with the per-type limit table and the generation suffix, plus contracts/tenants.yaml, contracts/cost-policy.yaml, contracts/tag-examples.yaml, and the schemas with examples that later packages fill in, namely contracts/run.schema.json, contracts/accounts.schema.json and contracts/stack.schema.json
  requirements: [COST-1, COST-3, COST-5, COST-6, OBS-7, CON-5, PLAT-4]
  owner: finops-engineer
  consult: [aws-engineer, azure-engineer, gcp-engineer, security-engineer, sre]
  depends_on: [address-plan]
  paths: [infra/modules/naming/**, contracts/tenants.yaml, contracts/cost-policy.yaml, contracts/tag-examples.yaml, contracts/run.schema.json, contracts/examples/runs/**, contracts/accounts.schema.json, contracts/examples/accounts/**, contracts/stack.schema.json]
  done_when:
    - terraform test with mocked aws, azurerm and google providers passes in the infra container, with no credentials and no state
    - tests prove every name and tag value meets sections 3.3 and 3.4 for every site in contracts/sites.yaml, and that every row of the per-type limit table holds at its longest case, with an over-long name failing rather than being truncated
    - tests prove globally unique names differ between two sessions and between two create runs, and are stable within one
    - tests prove a session expiry comes from the run record and is capped by the cost policy, that expires=idle is produced only for bootstrap and baseline classes, and that a missing or malformed input fails
    - the description encoding for Google Cloud types without labels round-trips in a test, and so do the section 3.4 fallbacks for Azure role assignments and role definitions (description), policy assignments (metadata), and Azure and Google Cloud budgets and exports (the pc- name)
    - every example under contracts/examples validates against its schema, and an invalid example of each fails, including a stack.yaml example that declares a no-API step with its check and one with an adopt lookup, and an Azure accounts example that requires the tenant ID, subscription ID and the owner's user object ID, and a close run example without the session run it closes fails validation
    - contracts/cost-policy.yaml names the guardrail per cloud, with Azure accepting an active spending limit while on the Free Trial offer
    - contracts/cost-policy.yaml holds the idle period of 7 days, a credit treatment of gross for alerting, and net budgets adding up to at most 100 dollars, all checked by a test

- id: cloud-credentials
  goal: The identity chain of section 2.8 and the deploy container of section 3.10 with its mounts and the make tools-build and make deploy-exec targets, covering run kinds and their checks (section 3.7), interactive sign-ins inside the container for every cloud and GitHub (root on AWS only for bootstrap and destroy-all), lab-only CLI configuration generated from contracts/accounts, the identity check before every plan and apply, removal at the end of each run, the interactive AWS owner-user password and MFA step of section 2.8 run in the bootstrap create run, the start actions of every create run and the GitHub-settings-first order of section 2.3, and contracts/roles.yaml with every role's permissions, trust, regions and lifetime
  requirements: [SEC-2, SEC-9, REPO-7, CON-5]
  owner: security-engineer
  consult: [aws-engineer, azure-engineer, gcp-engineer, sre]
  depends_on: [naming-tags]
  paths: [tools/credentials/**, contracts/roles.yaml, make/credentials.mk, docs/runbooks/credentials.md]
  done_when:
    - contracts/roles.yaml covers every row of the section 2.8 table, with the AWS deploy role limited to the aws1 and aws2 regions plus us-east-1, and the AWS baseline, cleanup and cost-read roles spanning all enabled regions, and every cleanup identity unable to create billable resources, with the Google Cloud billing-account exception of section 2.8 recorded
    - in contracts/roles.yaml, the cost-read role is read-only except ce:UpdateCostAllocationTagsStatus on AWS, every cleanup identity's federated trust is exactly the cleanup environment subject, and the AWS cleanup role additionally trusts only the owner IAM user with MFA
    - a check over contracts/roles.yaml fails if any cleanup identity holds a permission that grants or widens access, as section 2.8 lists them per cloud, allowing only removal actions (iam:Detach*, iam:DeleteRolePolicy and the like) on every lab role and user; it fails a fixture that adds iam:UpdateAssumeRolePolicy on any role, the cleanup role's own included, roleAssignments/write, or a project Editor role, one where the AWS cleanup role's permissions are not inline policies, and one that gives the cleanup role iam:DeleteServiceLinkedRole or any IAM action on /aws-service-role/; it also checks that the baseline role's only iam:CreateServiceLinkedRole is conditioned on iam:AWSServiceName resource-explorer-2.amazonaws.com, and that the Azure cleanup assignment's condition names the owner's object ID
    - against a fake GitHub API, every create run, make apply included, sets LAB_LAST_SESSION_AT, then updates LAB_ACTIVE_CLOUDS, then waits for or cancels an in-progress cleanup run, all before its first apply; on a fixture idle or wiped lab, make create CLOUD=aws replaces the list with aws only, and otherwise adds to it
    - a bootstrap apply refuses while the cleanup environment's branch policy is missing, and make apply applies gh0-repository first when it isn't applied yet
    - make apply refuses to run without a valid run record of a kind that allows the stack's class, with empty account identifiers, or when a fixture identity is not the lab's, and the AWS root identity is refused for any stack class except bootstrap
    - each run kind starts a fresh deploy container that is removed at the end of the run, whose inspected mounts are exactly the section 3.10 list (the worktree read-only, evidence/runs/<run-id>/ writable, for a close run also the closed session's evidence/runs/<session-run-id>/ writable, the state directories of exactly the instances the run applies, and tmpfs mounts at /run/plans and /run/tf), with no SSH or signing keys and no host CLI configuration, while a container from make dev-up holds no credentials
    - after a plan in the deploy container, no plan file or plan JSON exists anywhere on the host, and a write to the worktree from inside the container fails
    - init and plan of a fixture stack with a committed lock file succeed in the deploy container with the read-only worktree, with TF_DATA_DIR under /run/tf and init run with -lockfile=readonly; the stack directory gains no .terraform/ and its lock file is unchanged, and init fails on a provider whose hash doesn't match the lock file
    - make tools-build builds every cmd/<name> main package at any depth under tools/, across modules, in the go container with no credentials into build/bin/linux-<arch>/, shown by running it against a fixture tree under tools/credentials/testdata/ that holds a nested cmd/<name> package in a second module and a testdata/ directory, where the nested package is built and nothing under the inner testdata/ is; and make deploy-exec TOOL=<name> runs only a binary from there inside the run's deploy container, refusing when it is missing
    - every sign-in flow works with only a browser outside the container, including gcloud auth login --no-launch-browser, and no lab sign-in, token or lab CLI configuration exists on the host after any run
    - with a fake IAM endpoint, the owner-user step calls CreateLoginProfile, CreateVirtualMFADevice and EnableMFADevice with typed-in values, and neither the password nor the MFA seed appears in any state file, plan JSON, log or file left in the container
    - Cloud proof, needs each account and the GitHub repository, spend $0, every sign-in in the chain works for its run kind, sign-ins are gone once the container is removed, an OIDC token for another environment or branch is refused, and the AWS cleanup role is denied when it tries to change the deploy role's trust or attach a policy to any role

- id: plan-check
  goal: A tool that reads Terraform plan JSON inside the deploy container and fails on a taggable resource without the mandatory tags, a name outside the scheme or its type's limit, a session expiry past the cap, expires=idle outside bootstrap and baseline stacks, mixed stack classes, a provider without the pinned lab identifiers, a Google Cloud network that isn't custom mode (section 3.5), or a replacement caused only by a tag change
  requirements: [COST-5, PLAT-4, REPO-3, SEC-9, NET-5]
  owner: finops-engineer
  consult: [security-engineer]
  depends_on: [naming-tags]
  paths: [tools/plan-check/**, make/plan-check.mk, .github/workflows/plan-check.yml]
  done_when:
    - in the go container, it passes compliant synthetic plan JSON fixtures for all three providers and fails each non-compliant fixture with a message naming the resource and the rule, without printing attribute values
    - it validates every example in contracts/tag-examples.yaml as the file says
    - it fails a fixture google_compute_network with auto_create_subnetworks true or unset, and passes one with false
    - Cloud proof, needs each account, spend $0, it passes on a real plan of that cloud's bootstrap and account stacks inside the deploy container

- id: cleanup-core
  goal: The cleanup core per section 3.8 (classes in their order, the idle wipe with its order and self-removal step, warnings, run report and public-log rule, leftover mode including --all), contracts/inventory-record.schema.json, contracts/cleanup.schema.json with an example (the switch, billable types, exclusions, and per-type refusal error codes), fake adapters for tests under tools/cleanup/core/testdata/, and the scheduled workflow that builds without credentials, runs with OIDC in the cleanup environment, reads the idle clock, and disables itself after a complete wipe
  requirements: [COST-3, COST-5, COST-8, CON-5, SEC-2, SEC-9, REPO-8]
  owner: finops-engineer
  consult: [security-engineer, sre]
  depends_on: [naming-tags]
  paths: [tools/cleanup/core/**, contracts/inventory-record.schema.json, contracts/cleanup.schema.json, contracts/examples/cleanup/**, make/cleanup.mk, .github/workflows/cleanup.yml, docs/runbooks/cleanup.md]
  done_when:
    - in the go container, with the fake adapter, each hourly class of section 3.8 is handled as specified, including an excluded resource with a past expiry left untouched, an expires=idle resource kept, a malformed expiry treated as unmarked, and an unmarked resource of a non-billable type only reported
    - with the idle clock older than the idle period, or missing while lab resources exist, the fake adapter sees a wipe in the order of section 2.3 with guardrails and the identity last, retried each hour until only the cleanup identities remain, then the self-removal stage, after which the workflow's final job disables the workflow
    - nothing is deleted for a cloud whose delete_enabled is off or absent
    - the run fails on class 3 or 4 deletions, on failed deletions, and on the first run of a UTC day within a day of a due wipe
    - contracts/cleanup.schema.json accepts an example that lists refusal error codes per type, and rejects one that lists a code without its type
    - the report on a fixture inventory prints only lab names, counts and hashed IDs for other resources, and the workflow's only artefact is the build job's tar archive of binaries, with one-day retention, whose SHA-256 the run job checks against the build job's output before unpacking; a tampered archive makes the run job fail without running anything
    - a run fails when a cloud listed in LAB_ACTIVE_CLOUDS has no cleanup-<provider> executable next to the core
    - leftover mode exits non-zero on a fixture with one resource of the session in an unused region, and with --all on any non-excluded lab resource
    - the build job has no id-token permission, the run job executes only the built binaries in the cleanup environment, only the final job has actions write, and all use only actions pinned by full commit SHA
    - the core's main package is tools/cleanup/core/cmd/cleanup, and it finds adapters as the cleanup-<provider> executables in its own directory, shown by a test that builds two fake adapters from tools/cleanup/core/testdata/ next to a test build of the core, without editing core files
    - the self-removal stage starts only in a run that found every listed cloud empty apart from the cleanup identities and class 1 objects; with one fake cloud's last call failing after another has removed itself, that run still disables the workflow and fails once, and no later run is scheduled
    - cleanup.yml has a concurrency group, so a dispatched run and a scheduled run never overlap
    - leftover --all reports, and never fails on, objects without the lab's marking of section 3.4, and fails on a lab-marked one
    - with the fake adapter holding, besides lab objects, one unmarked object of a fallback type, one unmarked non-billable object of a type no rule lists, and one provider-owned object, the wipe deletes only the lab objects, reports the other three in every run, sends no failure for them, reaches the self-removal stage, and disables the workflow
    - with the fake adapter refusing the deletion of an unmarked object with an error its fixture cleanup contract lists for that type, the object is reported and not counted against empty, only the first run of the UTC day fails, and the wipe still reaches self-removal and disables the workflow
    - with the fake adapter refusing the deletion of a lab-marked object with that same error, or any other, the object counts against empty, every run fails, and self-removal never starts while it exists
    - Cloud proof, needs the GitHub repository after the owner has enabled the workflow, spend $0, a deliberately failed scheduled-style run (a fixture input that forces failure, with deletion off) sends a failure email that reaches the owner (section 2.12 item 10)

- id: cost-report
  goal: The session cost report per section 3.9, reading each provider's FOCUS export (the Google Cloud dataset found by its pattern in the active persist project, with the standard-export fallback) and writing per-site and per-tenant cost before and after credits, the unattributed line, measured or estimated labels, and the after-end check run in a close run
  requirements: [COST-5, COST-6, OBS-7, COST-1]
  owner: finops-engineer
  consult: [security-engineer, sre]
  depends_on: [naming-tags]
  paths: [tools/cost-report/**, make/cost-report.mk, .github/workflows/cost-report.yml]
  done_when:
    - in the go container, FOCUS fixtures for the three providers and a Google Cloud standard-export fixture give the expected totals per site and per tenant, before and after credits, including the unattributed line
    - every figure in cost.md is labelled measured or estimated, with the data timestamp
    - the after-end check fails on a fixture with session-tagged cost after the session end plus margin, and passes otherwise
    - the activate-tags step, against a fake Cost Explorer API, retries while the keys haven't appeared and succeeds once they have, and makes only one status call per run once they are active
    - the export-check step, against fixture datasets, reports while either export table has no rows, passes once both have, and fails when neither has rows a day after the console step
    - Cloud proof, needs the AWS account at least 24 hours after its baseline was built, spend $0, a close run activates the mandatory cost allocation tags, and the next run finds them active
    - Cloud proof, needs the first approved session in that cloud, the report for that session matches the provider's console total for the session tag within one cent, and the after-end check passes

- id: aws-identity
  goal: The aws0-bootstrap stack, applied as root, with the owner IAM user and its policies only (its password and MFA are set by the cloud-credentials step of section 2.8), the baseline, deploy, cleanup and cost-read roles from contracts/roles.yaml, the GitHub OIDC provider with trust for the cleanup environment subject, its stack.yaml, and contracts/accounts/aws.yaml filled once after sign-up
  requirements: [SEC-2, SEC-9, PLAT-4, REPO-3, CON-2]
  owner: aws-engineer
  consult: [security-engineer, finops-engineer, sre]
  depends_on: [naming-tags, cloud-credentials]
  paths: [infra/aws/bootstrap/**, contracts/accounts/aws.yaml]
  done_when:
    - terraform validate and terraform test with a mocked provider pass in the infra container, and the plan refuses to run while contracts/accounts/aws.yaml is empty or when not signed in as the pinned account's root
    - the stack defines no login profile, virtual MFA device or password, shown by a test on the plan
    - a mocked plan test shows the baseline role's only iam:CreateServiceLinkedRole is conditioned on iam:AWSServiceName = resource-explorer-2.amazonaws.com, and the cleanup role has no iam:DeleteServiceLinkedRole and only inline policies (section 2.8)
    - every taggable resource gets the mandatory tags with session=persistent and expires=idle
    - Cloud proof, needs the AWS account, spend $0, apply as root succeeds, the owner IAM user can sign in through aws login and assume each role only with MFA, the deploy role is denied outside its regions, and the cleanup role can be assumed only from the cleanup environment or by the owner

- id: azure-identity
  goal: The az0-bootstrap stack with the cleanup managed identity, its federated credential for the cleanup environment subject, its custom role and its role assignment with the section 2.8 condition, the subscription-wide Azure Policy limiting locations to the az1 and az2 regions, its stack.yaml, and contracts/accounts/azure.yaml filled once after sign-up with the tenant ID, subscription ID and the owner's user object ID. The owner reads costs as itself (section 2.8), so the stack grants no cost-read access.
  requirements: [SEC-2, SEC-9, PLAT-4, REPO-3, CON-2]
  owner: azure-engineer
  consult: [security-engineer, finops-engineer, sre]
  depends_on: [naming-tags, cloud-credentials]
  paths: [infra/azure/bootstrap/**, contracts/accounts/azure.yaml]
  done_when:
    - terraform validate and terraform test with a mocked provider pass in the infra container, and the plan refuses to run while contracts/accounts/azure.yaml is empty
    - every taggable resource gets the mandatory tags with session=persistent and expires=idle
    - the cleanup identity's role assignment carries the section 2.8 condition, refusing roleAssignments/delete for the owner's object ID from contracts/accounts/azure.yaml, and every role assignment and the custom role definition carry the lab's description marking (section 3.4)
    - Cloud proof, needs the Azure subscription, spend $0, apply succeeds, creating a resource in another location is denied for the owner, the managed identity can be federated only from the cleanup environment, and with that identity, deleting the owner's role assignment is denied by the condition

- id: gcp-identity
  goal: The gcp0-bootstrap stack with the persist and lab projects (IDs carrying the create run's generation, no default networks, Cloud Asset API on), the deploy, cleanup and cost-read service accounts with owner impersonation where section 2.8 says so, workload identity federation for the cleanup environment subject, its stack.yaml, and contracts/accounts/gcp.yaml filled once after sign-up
  requirements: [SEC-2, SEC-9, PLAT-4, REPO-3, CON-2]
  owner: gcp-engineer
  consult: [security-engineer, finops-engineer, sre]
  depends_on: [naming-tags, cloud-credentials]
  paths: [infra/gcp/bootstrap/**, contracts/accounts/gcp.yaml]
  done_when:
    - terraform validate and terraform test with a mocked provider pass in the infra container, and the plan refuses to run while contracts/accounts/gcp.yaml is empty
    - tests show project IDs differ between two create runs and are found by label
    - every labelled resource gets the mandatory labels with session=persistent and expires=idle
    - Cloud proof, needs the Google Cloud billing account, spend $0, apply succeeds, neither project has a default network, the owner can impersonate only the service accounts section 2.8 allows, and federation works only from the cleanup environment

- id: github-settings
  goal: The gh0-repository stack per section 3.11 with the cleanup environment limited to the default branch, secret scanning and push protection, and Actions permissions, applied in the deploy container with the owner's GitHub sign-in, and its stack.yaml
  requirements: [REPO-1, REPO-3, REPO-5, SEC-2]
  owner: developer-platform-engineer
  consult: [security-engineer]
  depends_on: [cloud-credentials]
  paths: [infra/github/repository/**]
  done_when:
    - terraform validate and terraform test with a mocked provider pass in the infra container
    - the stack manages no secrets and does not manage the value of LAB_LAST_SESSION_AT
    - Cloud proof, needs the GitHub repository, spend $0, apply succeeds, the environment accepts only the default branch, secret scanning and push protection show as enabled, and a second apply shows no changes

- id: session-lifecycle
  goal: The run and session tooling per section 3.7, covering run IDs and records per contracts/run.schema.json, the expiry passed to stacks, the session gate (identity, scheduled or dispatched cleanup run metadata and delete_enabled at its head_sha, the per-cloud guardrail, the cleanup workflow enabled through the API and active, the lab not idle, each cloud listed in LAB_ACTIVE_CLOUDS), the idle clock written at start and end, the end sequence, and the close run
  requirements: [COST-3, COST-5, COST-6, CON-4, CON-5]
  owner: sre
  consult: [finops-engineer, security-engineer, azure-engineer]
  depends_on: [cleanup-core, cost-report, cloud-credentials]
  paths: [tools/session/**, make/session.mk, .github/workflows/session.yml, docs/runbooks/session.md]
  done_when:
    - make session-start issues an ID matching the scheme and writes evidence/runs/<id>/run.yaml that validates against contracts/run.schema.json, with the expiry from the cost policy
    - the gate refuses a session when, in fixtures, the identity is not the lab's, the last cleanup run is too old, delete_enabled is off at that run's head_sha, a budget is missing, the workflow is not active after the enable call, or a wipe is in progress, reading only run metadata, workflow state and file contents, never logs
    - session start calls the enable-workflow API before the gate, shown against a fixture API that returns disabled_inactivity first and active after
    - fixtures show the gate accepting a successful dispatched run as well as a scheduled one, accepting an Azure Free Trial subscription with spendingLimit On and no budgets, refusing an idle lab, and refusing a cloud missing from LAB_ACTIVE_CLOUDS
    - session start and end each set LAB_LAST_SESSION_AT, shown against a fixture API
    - a dry run of make session-end against a fixture stack destroys in reverse order, runs the leftover check, records timings, sets the clock, removes the deploy container and exits non-zero when the leftover check fails
    - make session-close starts a close run whose record names the session it closes, writes the measured cost report into that session's evidence/runs/<session-run-id>/, and runs the after-end check
    - nothing runs on the host except the tools listed in section 2.1
    - Cloud proof, needs the first approved session, the record, leftover report and cost report of a real session are complete

- id: aws-account
  goal: The aws0-account baseline stack, applied with the baseline role, with gross and net monthly budgets with forecast alerts, a FOCUS data export to S3, a Resource Explorer user-owned local index and a view in every enabled region, with no aggregator index (section 3.8), one AWS services anomaly monitor with an alert subscription to the owner's email (section 2.7), and its stack.yaml declaring the Cost Explorer no-API step of section 2.12 item 5, positioned before the apply, with its one-call check. The monitor and subscription that Cost Explorer creates are adopted through import blocks with for_each over adopt_anomaly_monitor_arn and adopt_anomaly_subscription_arn, declared as adopt lookups in its stack.yaml per section 3.6 and contracts/stack.schema.json, which lab-lifecycle runs; with none to adopt, the stack creates them. Any user-owned index and view that Resource Explorer created by itself are adopted the same way, through adopt_resource_explorer_indexes and adopt_resource_explorer_views. Cost allocation tag activation belongs to cost-report (section 3.9).
  requirements: [COST-1, COST-5, COST-6, COST-8, OBS-7, PLAT-4, REPO-3, TOP-1]
  owner: aws-engineer
  consult: [finops-engineer, security-engineer, sre]
  depends_on: [aws-identity]
  paths: [infra/aws/account/**]
  done_when:
    - terraform validate and terraform test with a mocked provider pass in the infra container, and tests show the gross budget sets IncludeCredit false as the cost policy says
    - every taggable resource gets the mandatory tags with session=persistent and expires=idle, and none is billed by the hour
    - tests with a mocked provider show the plan importing a given monitor and subscription when the adopt variables are set, and creating them when they are empty
    - tests with a mocked provider show that, with adopt_resource_explorer_indexes and adopt_resource_explorer_views holding an index and view for one region, the plan imports those and creates the rest
    - "Cloud proof, needs the AWS account, spend $0, on a new account the first build pauses for the Cost Explorer step before the apply, then apply with the baseline role succeeds, plan-check passes, a Resource Explorer local index and view exist in every enabled region, tagged as the lab's, including any that the root console session created and the stack adopted, and no aggregator index exists, exactly one AWS services anomaly monitor exists (the adopted one, now tagged) with the stack's subscription, and the baseline and cost-read roles' ce: and budgets: calls succeed without AWS's Activate IAM Access setting"
    - tests with a mocked provider show every Resource Explorer index planned with type LOCAL, a view in each enabled region, and no aggregator
    - Cloud proof, needs the lab-lifecycle idle wipe, spend $0, the wipe leaves no anomaly monitor or subscription, and a rebuild started within an hour of the wipe applies without the pause, recreates every local index and view, and creates exactly one monitor and its subscription through the API
    - Cloud proof, needs a spend request of at most 1 dollar, a canary gross budget alert reaches the owner's email while credits cover the spend

- id: azure-account
  goal: The az0-account baseline stack with its resource group, gross and net monthly budgets with forecast alerts and an action group where the offer supports them (no anomaly alert, section 2.7), a FocusCost export to storage, tag inheritance where the billing account supports it, Azure Policy denying untagged resources with exemptions for resource groups Azure creates, and its stack.yaml
  requirements: [COST-1, COST-5, COST-6, COST-8, OBS-7, PLAT-4, REPO-3, TOP-1]
  owner: azure-engineer
  consult: [finops-engineer, security-engineer, sre]
  depends_on: [azure-identity]
  paths: [infra/azure/account/**]
  done_when:
    - terraform validate and terraform test with a mocked provider pass in the infra container
    - every taggable resource gets the mandatory tags with session=persistent and expires=idle, and none is billed by the hour
    - Cloud proof, needs the Azure subscription at least 48 hours old, spend $0, apply succeeds, plan-check passes, creating an untagged resource is denied while NetworkWatcherRG creation is not blocked, and the plan records whether budgets, exports and tag inheritance work on this offer, with the spending limit shown active if budgets do not
    - Cloud proof, needs a spend request of at most 1 dollar, a canary budget alert reaches the owner's email, or the plan shows budgets are unsupported on the trial offer

- id: gcp-account
  goal: The gcp0-account baseline stack with gross and net budgets on the billing account using EXCLUDE_ALL_CREDITS for the gross one, a dataset for the standard usage cost export, and its stack.yaml declaring the no-API step for both billing exports, positioned after the apply, with a check that the FOCUS linked dataset exists (lab-lifecycle runs it; cost-report checks delivery later, section 3.9). Anomaly alerts rely on Google's default, so the stack configures none.
  requirements: [COST-1, COST-5, COST-6, COST-8, OBS-7, PLAT-4, REPO-3, TOP-1]
  owner: gcp-engineer
  consult: [finops-engineer, security-engineer, sre]
  depends_on: [gcp-identity]
  paths: [infra/gcp/account/**]
  done_when:
    - terraform validate and terraform test with a mocked provider pass in the infra container, and tests show the gross budget excludes all credits
    - every labelled resource gets the mandatory labels with session=persistent and expires=idle, and none is billed by the hour
    - Cloud proof, needs the Google Cloud billing account, spend $0, apply succeeds, plan-check passes, after the console step both the FOCUS and the standard exports deliver their first rows to the persist project, and QA sees in the console that anomaly alerts are on and go to the Billing Account Administrators
    - Cloud proof, needs a spend request of at most 1 dollar, a canary gross budget alert reaches the owner's email while credits cover the spend

- id: lab-lifecycle
  goal: make create-all, make destroy-all and their per-cloud forms per section 2.3, which discover stacks by their stack.yaml and order them, run each phase in the right run kind and sign-in, pause for the no-API steps of section 2.12, run the stack.yaml adopt lookups of section 3.6 generically, reconcile each instance's stale local state just before its apply with that apply's sign-in as section 2.3 step 4 says, enable or disable and dispatch the cleanup workflow through the GitHub API, call cloud-credentials' create-run start actions, and run the wipe for destroy-all through the cleanup tool while leaving local states on the Mac
  requirements: [REPO-8, REPO-3, COST-3, COST-5, CON-5, DR-8]
  owner: developer-platform-engineer
  consult: [sre, security-engineer, finops-engineer, aws-engineer, gcp-engineer]
  depends_on: [cloud-credentials, cleanup-core, session-lifecycle, github-settings]
  paths: [tools/lab/**, make/lab.mk, .github/workflows/lab.yml, docs/runbooks/lab.md]
  done_when:
    - against fixture stacks with mocked providers, create-all applies stacks in dependency order with the class-appropriate run kind and sign-in, and destroy-all wipes them through the cleanup tool and leaves their local states in place
    - create-all runs each stack.yaml's no-API checks in their before or after position and pauses only for steps not done, applies gh0-repository before any bootstrap stack, and counts the Google Cloud account's projects, including those pending deletion, before the bootstrap apply creates any
    - with a fixture FOCUS linked dataset present but no export rows yet, create-all continues past the Google Cloud export step without waiting
    - for a fixture stack.yaml with adopt lookups, the lookup command runs only while its resource address isn't in the state, and its output, or an empty value, is passed as the declared variable; with fixture outputs for aws0-account, an existing AWS services monitor and subscription are passed as adopt_anomaly_monitor_arn and adopt_anomaly_subscription_arn, and none gives empty variables
    - with a fixture AWS account where the owner IAM user and baseline role don't exist until the bootstrap apply and owner-user step have run, create-all after a wipe reconciles aws0-bootstrap as root, applies it, runs the owner-user step, and only then reconciles aws0-account with the baseline role, and never signs in as root for aws0-account
    - create and create-all begin with cloud-credentials' start actions, and destroy runs update LAB_ACTIVE_CLOUDS. With a fixture wipe run in progress when create-all starts, the clock is set first and nothing is applied until that run has ended or been cancelled. After a fixture idle wipe, make create CLOUD=aws leaves only aws in the list, and the next cleanup run uses only the AWS adapter. A fixture destroy of one cloud leaves the workflow on for the others and drops that cloud from the cleanup job, and destroying the last cloud disables the workflow
    - with a fixture state whose resources are all gone, create-all sets it aside as terraform.tfstate.wiped-<run-id> and succeeds from empty state, and with a fixture state where some resources remain, it refreshes and succeeds, deleting no state file in either case
    - create-all refuses to start while any contracts/accounts file it needs is empty, and pauses with the exact console step for each applicable item of section 2.12
    - Cloud proof, needs all three accounts with their adapters enabled and the GitHub repository, spend at most a few cents, create-all builds every registered stack from empty accounts and ends with a successful cleanup run in delete mode for every cloud
    - Cloud proof, same accounts, destroy-all then leaves no lab resource, as leftover --all and each provider's inventory show, disables the cleanup workflow, and leaves the local states on the Mac; a create-all started within an hour of it succeeds
    - Cloud proof, same accounts, after a fresh create-all, setting LAB_LAST_SESSION_AT back beyond the idle period makes the scheduled job wipe every cloud in the section 2.3 order, leave only the two known leftovers of section 3.8 besides the excluded provider-owned objects, such as AWSServiceRoleForResourceExplorer, which don't delay self-removal, and disable its workflow
    - Cloud proof, same accounts, a create-all started within an hour of that idle wipe succeeds with the stale local states, setting aside each state whose resources are all gone and updating the inert AWS role and the unassigned Azure role definition in place

- id: cleanup-aws
  goal: The AWS adapter for the cleanup tool, implementing inventory across every enabled region by calling Search and ListResources only with the ARN of the lab's own tagged Resource Explorer view in each region, with no aggregator and neither call where no lab view exists, plus the direct listing of section 3.8, which works with no index, and delete in dependency order for every type the hourly classes and the wipe need, including budgets, exports, policies, the lab's IAM users with their login profiles and virtual MFA devices, roles, the OIDC provider and the self-removal of section 3.8, plus contracts/cleanup-aws.yaml with delete_enabled false, the billable types and the exclusions, including the provider-owned rule of section 3.8 (the /aws-service-role/ path and AWS-managed policies)
  requirements: [COST-5, COST-3, CON-5, REPO-8]
  owner: aws-engineer
  consult: [finops-engineer, security-engineer, sre]
  depends_on: [cleanup-core, aws-account]
  paths: [tools/cleanup/aws/**, contracts/cleanup-aws.yaml]
  done_when:
    - in the go container, recorded AWS API fixtures produce inventory records that validate against contracts/inventory-record.schema.json, including a resource in an unused region and every excluded type
    - delete on fixtures follows dependency order, refuses excluded types, and in wipe mode deactivates the owner's MFA device, deletes the login profile and the user, then calls DeleteVirtualMFADevice, and ends with the OIDC provider deleted, the role's inline policies deleted (the one granting iam:DeleteRolePolicy last), its trust unchanged, no lab-created managed policy remaining, and the inert role left; the recorded calls include no iam:UpdateAssumeRolePolicy
    - a contracts/roles.yaml fixture where the cleanup role's permissions are a customer-managed policy fails the adapter's self-check, since that policy would outlast self-removal
    - the hourly mode makes no Cost Explorer (ce:) calls, shown by the recorded fixtures, and wipe mode deletes every anomaly subscription and then every anomaly monitor in the account, at step 3 of section 2.3
    - with no Resource Explorer index in the fixtures, the inventory still returns the tagged inert role and the lab's IAM users, login profiles, virtual MFA devices, roles, policies and OIDC provider, budgets, anomaly monitors and subscriptions, data exports and their buckets
    - with fixtures holding AWSServiceRoleForSupport, AWSServiceRoleForTrustedAdvisor and AWSServiceRoleForResourceExplorer under /aws-service-role/, and AWS-managed policies, the wipe leaves them untouched, makes no iam:DeleteServiceLinkedRole call, and still reaches and completes the self-removal stage
    - with fixtures where one region has no lab view and another has an index and view without lab tags, the adapter makes no Search or ListResources call in either region, lists both directly, and never calls Search or ListResources without a lab view ARN, including in a fixture run after wipe step 4
    - Cloud proof, needs the AWS account, spend $0, a dry run against the real account lists the free canaries as would-delete and nothing outside the session scope and the billable list
    - with a recorded fixture of a new account's inventory in every enabled region (default VPCs, the default event bus, Athena's primary workgroup, the service-linked roles, and one unlisted unmarked non-billable default), wipe mode deletes nothing, sends no failure, and reaches the self-removal stage
    - contracts/cleanup-aws.yaml lists, per type, each error code that marks a provider default that can't be deleted, each taken from a recorded fixture; with a fixture where deleting an unmarked object returns a listed code, the wipe reports it, still reaches self-removal, and fails only the first run of a UTC day, while the same code on a lab-marked object fails every run and blocks self-removal
    - Cloud proof, needs the AWS account before its first build, spend $0, a wipe-mode dry run against the real account lists nothing as would-delete

- id: cleanup-azure
  goal: The Azure adapter for the cleanup tool, implementing inventory through Resource Graph plus direct listing of the subscription-scope types of section 3.8 identified by the section 3.4 fallbacks, and delete for every type the hourly classes and the wipe need (whole session resource groups, budgets, exports, policies, lab-marked role assignments, NetworkWatcherRG, then the pc-az0-bootstrap resource group, which removes the managed identity, and its role assignment last, leaving its custom role definition unassigned), plus contracts/cleanup-azure.yaml with delete_enabled false, the billable types and the exclusions, including the owner's role assignments
  requirements: [COST-5, COST-3, CON-5, REPO-8]
  owner: azure-engineer
  consult: [finops-engineer, security-engineer, sre]
  depends_on: [cleanup-core, azure-account]
  paths: [tools/cleanup/azure/**, contracts/cleanup-azure.yaml]
  done_when:
    - in the go container, recorded Azure API fixtures produce inventory records that validate against contracts/inventory-record.schema.json, including every excluded type
    - delete on fixtures removes an expired session resource group whole, refuses excluded types, and in wipe mode deletes the pc-az0-bootstrap resource group and then the identity's role assignment as the final calls, leaving no resource group behind and only the unassigned custom role definition
    - with fixtures holding the owner's Owner assignment, an unmarked role assignment, an unmarked budget and lab-marked ones, the wipe deletes only the lab-marked objects, reports the unmarked ones, and never deletes the owner's assignment
    - destroy-all mode, signed in as the owner, also deletes the unassigned custom role definition, leaving nothing
    - Cloud proof, needs the Azure subscription, spend $0, a dry run against the real subscription lists the free canaries as would-delete and nothing outside the session scope and the billable list

- id: cleanup-gcp
  goal: The Google Cloud adapter for the cleanup tool, implementing inventory through Cloud Asset Inventory in both projects plus description metadata for types without labels, and delete for every type the hourly classes and the wipe need (budgets, the lab project, then the persist project as the final call), plus contracts/cleanup-gcp.yaml with delete_enabled false, the billable types and the exclusions
  requirements: [COST-5, COST-3, CON-5, REPO-8]
  owner: gcp-engineer
  consult: [finops-engineer, security-engineer, sre]
  depends_on: [cleanup-core, gcp-account]
  paths: [tools/cleanup/gcp/**, contracts/cleanup-gcp.yaml]
  done_when:
    - in the go container, recorded Google Cloud API fixtures produce inventory records that validate against contracts/inventory-record.schema.json, including a network described only by its description metadata and every excluded type
    - delete on fixtures refuses excluded types and in wipe mode deletes budgets, then the lab project, then the persist project as the final call
    - a fixture budget whose displayName lacks the pc- prefix is only reported, never deleted
    - Cloud proof, needs the Google Cloud billing account, spend $0, a dry run against the real projects lists the free canaries as would-delete and nothing outside the lab project's billable list
```

## 7. Pending decisions

None. The owner's decisions are recorded as follows:

- D-1 and D-3 (regions), decided by the orchestrator under the owner's delegation: 0009.
- D-2 (apply credentials): 0010.
- O-1 and O-2 (idle deletion; one command to build, one to destroy): 0012.
- O-3 (no manual setup): 0013.
- O-4 (slot-2 regions): 0009.

Decisions taken while planning and building the first packages, recorded in design amendment 1:

- `secret-scanning` owner decisions 1 and 2 (git hooks aren't a Go module; incident postmortems): 3.1, 0001, 0007.
- `naming-tags` owner decisions 2 to 5 (the `scope` label, budget alert delays, S3 account regional names, the AWS
  `Name` tag): 2.7, 3.3, 3.4, sections 4 and 5, 0002, 0008.
- `dev-images` owner decision 2.12 (dev containers never have a network): 2.1, 3.10, 0006.
- `pin-check` owner decisions 1, 3 and 4 (the fenced network on the Mac, the read-only token in CI), and the
  BuildKit builder's push tokens, existing merged behaviour named in the `pin-check` plan, section 3.14: section 1,
  2.1, 3.10, section 5, 0010.

## Sources

Checked in December 2026.

| Ref | Fact | Source |
|---|---|---|
| S1 | AWS tags: 50 per resource, key 128, value 256, allowed characters, `aws:` reserved | https://docs.aws.amazon.com/AWSEC2/latest/UserGuide/Using_Tags.html |
| S2 | Azure tags: 50 per resource, some types 15; name 512 (storage 128), value 256; names case-insensitive; reserved prefixes; storage account 3–24, Key Vault 3–24, AKS node pool 1–12 | https://learn.microsoft.com/en-us/azure/azure-resource-manager/management/tag-resources, https://learn.microsoft.com/en-us/azure/architecture/aws-professional/resources, https://learn.microsoft.com/en-us/azure/azure-resource-manager/management/resource-name-rules |
| S3 | Google Cloud labels: 64 per resource, 63 characters, lowercase; project-label values start with a letter; networking types without labels | https://docs.cloud.google.com/resource-manager/docs/labels-overview, https://docs.cloud.google.com/resource-manager/reference/rest/v3/projects, https://cloud.google.com/resource-manager/docs/labels-supported-services, https://docs.cloud.google.com/compute/docs/labeling-resources |
| S4 | AWS cost allocation tags: up to 24 h to appear and 24 h to activate; backfill up to 12 months | https://docs.aws.amazon.com/awsaccountbilling/latest/aboutv2/activating-tags.html, https://docs.aws.amazon.com/awsaccountbilling/latest/aboutv2/cost-allocation-backfill.html |
| S5 | Azure tag inheritance only for EA, MCA and MPA | https://learn.microsoft.com/en-us/azure/cost-management-billing/costs/enable-tag-inheritance |
| S6 | Google Cloud billing export to BigQuery; FOCUS export in Preview, to the Google-provided immutable dataset `gcp_billing_immutable_<billing account>_<location>` with storage paid by Google; labels from the time applied | https://docs.cloud.google.com/billing/docs/how-to/export-data-bigquery, https://docs.cloud.google.com/billing/docs/how-to/export-data-bigquery-tables/focus-export, https://docs.cloud.google.com/billing/docs/how-to/export-data-bigquery-tables/standard-usage |
| S7 | AWS Budgets free without actions | https://aws.amazon.com/aws-cost-management/aws-budgets/pricing/ |
| S8 | AWS Cost Anomaly Detection at no additional charge | https://docs.aws.amazon.com/prescriptive-guidance/latest/aws-startup-security-baseline/acct-16.html |
| S9 | Azure budgets (8–24 h data, evaluated every 24 h; up to 48 h after a new subscription); anomaly detection free, onboarded by opening a Cost Analysis smart view, trained on 60 days of usage; spending limit; FOCUS exports | https://learn.microsoft.com/en-us/azure/cost-management-billing/costs/tutorial-acm-create-budgets, https://learn.microsoft.com/en-us/azure/cost-management-billing/costs/quick-create-budget-template, https://learn.microsoft.com/en-us/azure/cost-management-billing/understand/analyze-unexpected-charges, https://learn.microsoft.com/en-us/azure/cost-management-billing/manage/spending-limit, https://learn.microsoft.com/en-us/azure/cost-management-billing/costs/tutorial-improved-exports |
| S10 | Google Cloud budgets alert but don't cap; spend caps limited to one project and an eligible service | https://docs.cloud.google.com/billing/docs/how-to/budgets, https://docs.cloud.google.com/billing/docs/how-to/budget-api-spend-cap |
| S11 | AWS Data Exports (including FOCUS) refresh at least daily; first delivery up to 24 h | https://docs.aws.amazon.com/cur/latest/userguide/dataexports-create.html, https://docs.aws.amazon.com/cur/latest/userguide/billing-cur-limits.html |
| S12 | GitHub schedules: may be delayed or dropped, disabled after 60 days without activity in public repositories; standard runners free for public repositories, including `ubuntu-24.04-arm` | https://docs.github.com/en/actions/reference/workflows-and-actions/events-that-trigger-workflows, https://docs.github.com/en/actions/reference/runners/github-hosted-runners |
| S12a | AWS Resource Explorer free; user-owned local indexes per region (one per region), each searchable through a view in its region; on by default since October 2025, creating an index and view on the first `Search` or `ListResources` call in a region without a user-owned index, directly or through Unified Search, once its service-linked role exists; the first index creates the service-linked role, which Resource Explorer never deletes; after an aggregator index is deleted, another can't be promoted for 24 hours; up to 36 h to index | https://aws.amazon.com/resourceexplorer/pricing/, https://docs.aws.amazon.com/resource-explorer/latest/userguide/welcome.html, https://docs.aws.amazon.com/resource-explorer/latest/apireference/API_CreateIndex.html, https://docs.aws.amazon.com/resource-explorer/latest/userguide/manage-service-turn-off.html, https://docs.aws.amazon.com/resource-explorer/latest/userguide/manage-aggregator-region.html, https://docs.aws.amazon.com/resource-explorer/latest/apireference/API_DeleteIndex.html, https://aws.amazon.com/blogs/aws/introducing-aws-resource-explorer-quickly-find-resources-in-your-aws-account/ |
| S12b | Azure Resource Graph queries all resources across subscriptions | https://learn.microsoft.com/en-us/azure/governance/resource-graph/overview |
| S12c | Cloud Asset Inventory free of charge | https://cloud.google.com/asset-inventory/pricing |
| S13 | GitHub Packages free for public packages; secret scanning free on public repositories | https://docs.github.com/en/billing/concepts/product-billing/github-packages, https://docs.github.com/en/code-security/concepts/secret-security/secret-scanning |
| S14 | Apple `container build --arch arm64 --arch amd64`, amd64 under Rosetta | https://github.com/apple/container/blob/main/docs/multiplatform-images.md |
| S15 | AWS VPC blocks `/16` to `/28`; EKS service range rules | https://docs.aws.amazon.com/vpc/latest/userguide/vpc-cidr-blocks.html, https://docs.aws.amazon.com/eks/latest/APIReference/API_KubernetesNetworkConfigRequest.html |
| S16 | AKS reserved ranges, overlay `/24` per node and default pod range `10.244.0.0/16`, service range smaller than `/12`, example service range `10.0.0.0/16` | https://learn.microsoft.com/en-us/azure/aks/concepts-network-cni-overview, https://learn.microsoft.com/en-us/azure/aks/concepts-network-azure-cni-overlay, https://learn.microsoft.com/en-us/azure/aks/use-byo-cni, https://learn.microsoft.com/en-us/cli/azure/aks |
| S17 | GKE ranges and `/24` per node at 110 pods; cluster names up to 40 characters | https://docs.cloud.google.com/kubernetes-engine/docs/concepts/alias-ips, https://docs.cloud.google.com/kubernetes-engine/docs/troubleshooting/vpc-clusters, https://docs.cloud.google.com/kubernetes-engine/docs/reference/rest/v1/projects.locations.clusters |
| S18 | AWS load balancer and target group names up to 32 characters | https://docs.aws.amazon.com/elasticloadbalancing/latest/APIReference/API_CreateLoadBalancer.html |
| S19 | Key Vault names 3–24 and reserved during soft delete (7–90 days); Google Cloud project IDs 6–30 characters and never reusable | https://learn.microsoft.com/en-us/azure/key-vault/general/soft-delete-overview, https://learn.microsoft.com/en-us/azure/key-vault/general/quick-create-cli, https://docs.cloud.google.com/resource-manager/docs/creating-managing-projects |
| S20 | Talos in Docker default `10.5.0.0/24`; kind default pods `10.244.0.0/16`; Tailscale uses `100.64.0.0/10` | https://docs.siderolabs.com/talos/v1.14/platform-specific-installations/local-platforms/docker, https://kind.sigs.k8s.io/docs/user/configuration, https://tailscale.com/docs/reference/reserved-ip-addresses |
| S21 | Zones and locations: AWS `us-east-1` 6 (Virginia), `us-east-2` 3 (Ohio), AZ IDs; Azure East US 2 4 (Virginia), Central US 3 (Iowa), paired; Google Cloud `us-east4` a–c (Ashburn), `us-central1` a, b, c, f (Council Bluffs, Iowa) | https://docs.aws.amazon.com/global-infrastructure/latest/regions/aws-regions.html, https://docs.aws.amazon.com/global-infrastructure/latest/regions/aws-availability-zones.html, https://learn.microsoft.com/en-us/azure/reliability/regions-list, https://docs.cloud.google.com/storage/docs/locations, https://docs.cloud.google.com/compute/docs/regions-zones/gpu-regions-zones |
| S22 | AWS Free Tier credits: 6 months (FAQ) vs 12 months (Terms, launch post) | https://aws.amazon.com/free/free-tier-faqs/, https://aws.amazon.com/free/terms/, https://aws.amazon.com/blogs/aws/aws-free-tier-update-new-customers-can-get-started-and-explore-aws-with-up-to-200-in-credits/ |
| S23 | AWS region restriction with `aws:RequestedRegion`, excluding global services (IAM, Budgets, Cost Explorer and others) | https://docs.aws.amazon.com/prescriptive-guidance/latest/aws-startup-security-baseline/acct-17.html |
| S24 | Azure Policy built-in tag definitions with deny | https://learn.microsoft.com/en-us/azure/azure-resource-manager/management/tag-policies |
| S25 | Terraform test mocks (v1.7+), no credentials needed | https://developer.hashicorp.com/terraform/language/tests/mocking |
| S26 | BigQuery free tier: 10 GiB storage, 1 TiB queries a month | https://cloud.google.com/bigquery/pricing |
| S27 | Google Cloud project shutdown: billing stops at once, 30-day recovery period | https://docs.cloud.google.com/resource-manager/docs/delete-restore-projects |
| S28 | `aws login`: root, IAM user or federated console sign-in to short-lived credentials, refreshed for up to 12 h, AWS CLI 2.32.0 or later, `--remote` for cross-device | https://docs.aws.amazon.com/cli/latest/userguide/cli-configure-sign-in.html, https://docs.aws.amazon.com/signin/latest/userguide/command-line-sign-in.html, https://docs.aws.amazon.com/sdkref/latest/guide/feature-login-credentials.html |
| S29 | Google Cloud budgets and anomaly detection free; anomaly detection generally available and on by default since late 2025 | https://cloud.google.com/billing/v1/pricing, https://docs.cloud.google.com/billing/docs/release-notes, https://cloud.google.com/blog/topics/cost-management/announcing-ga-of-cost-anomaly-detection |
| S30 | `terraform show -json` displays sensitive values in plain text | https://developer.hashicorp.com/terraform/cli/commands/show |
| S31 | S3 bucket names 3–63; IAM role names up to 64 | https://docs.aws.amazon.com/AmazonS3/latest/userguide/bucketnamingrules.html, https://docs.aws.amazon.com/IAM/latest/UserGuide/reference_iam-quotas.html |
| S32 | AKS cluster names 1–63, node resource group up to 80; resource groups up to 90; node pools 1–12 | https://learn.microsoft.com/en-us/troubleshoot/azure/azure-kubernetes/create-upgrade-delete/aks-common-issues-faq, https://learn.microsoft.com/en-us/rest/api/aks/managed-clusters/create-or-update, https://learn.microsoft.com/en-us/azure/azure-resource-manager/management/resource-name-rules |
| S33 | Google Cloud service account IDs 6–30 | https://docs.cloud.google.com/iam/docs/service-accounts-create |
| S34 | Entra federated credentials match the subject exactly; GitHub's environment subject `repo:<owner>/<repo>:environment:<name>`; environments can be limited to selected branches | https://learn.microsoft.com/en-us/entra/workload-id/workload-identity-federation-create-trust, https://docs.github.com/en/actions/how-tos/secure-your-work/security-harden-deployments/oidc-in-aws, https://docs.github.com/en/actions/reference/workflows-and-actions/deployments-and-environments |
| S35 | AWS account IDs are not considered secret | https://docs.aws.amazon.com/accounts/latest/reference/manage-acct-identifiers.html |
| S36 | Cost Explorer can't be enabled by API, and can't be disabled. Enabling it creates an AWS services anomaly monitor and a daily subscription, and an account may have only one AWS-managed services monitor. Each Cost Explorer API request costs $0.01. | https://docs.aws.amazon.com/cost-management/latest/userguide/ce-enable.html, https://docs.aws.amazon.com/cost-management/latest/userguide/ce-what-is.html, https://docs.aws.amazon.com/cost-management/latest/userguide/getting-started-ad.html, https://docs.aws.amazon.com/cost-management/latest/userguide/management-limits.html, https://aws.amazon.com/aws-cost-management/aws-cost-explorer/pricing/ |
| S37 | Google Cloud billing export to BigQuery is set up in the console; the Cloud Billing API has no export method | https://docs.cloud.google.com/billing/docs/how-to/export-data-bigquery-setup, https://docs.cloud.google.com/billing/docs/reference/rpc/google.cloud.billing.v1 |
| S38 | No API for standalone accounts: AWS `CreateAccount` makes only organization members; Azure creates subscriptions by API only for EA, MCA and MPA; Cloud Billing `billingAccounts.create` makes only subaccounts | https://docs.aws.amazon.com/organizations/latest/APIReference/API_CreateAccount.html, https://learn.microsoft.com/en-us/azure/cost-management-billing/manage/programmatically-create-subscription, https://docs.cloud.google.com/billing/docs/reference/rest/v1/billingAccounts/create |
| S39 | Upgrades from trials: Azure free account in the portal; Google Cloud trial to a paid billing account in the console | https://learn.microsoft.com/en-us/azure/cost-management-billing/manage/upgrade-azure-subscription, https://docs.cloud.google.com/free/docs/free-cloud-features |
| S40 | Interactive CLI sign-ins: Azure device code; `gcloud auth login --no-launch-browser` (URL in any browser, code pasted back, unlike `--no-browser`, which needs gcloud on the other machine); `gh auth login` | https://learn.microsoft.com/en-us/cli/azure/authenticate-azure-cli-interactively, https://docs.cloud.google.com/sdk/gcloud/reference/auth/login, https://docs.cloud.google.com/sdk/docs/authenticate, https://cli.github.com/manual/gh_auth_login |
| S46 | GHCR packages published from the command line are private at first; visibility is set in the package settings; public container packages can be pulled anonymously | https://docs.github.com/en/packages/working-with-a-github-packages-registry/working-with-the-container-registry, https://docs.github.com/en/packages/learn-github-packages/configuring-a-packages-access-control-and-visibility, https://docs.github.com/en/packages/learn-github-packages/about-permissions-for-github-packages |
| S47 | Azure subscription `subscriptionPolicies.quotaId` and `spendingLimit` | https://learn.microsoft.com/en-us/rest/api/resources/subscriptions/get |
| S48 | Terraform AWS provider: the virtual MFA device's seed and QR code are kept in state; enabling MFA needs `EnableMFADevice`; the login profile can't take a given password | https://registry.terraform.io/providers/hashicorp/aws/latest/docs/resources/iam_virtual_mfa_device, https://registry.terraform.io/providers/hashicorp/aws/latest/docs/resources/iam_user_login_profile |
| S49 | Billing-account custom roles need an organization | https://docs.cloud.google.com/billing/docs/how-to/custom-roles |
| S41 | The AWS root user can't assume a role | https://docs.aws.amazon.com/IAM/latest/UserGuide/id_roles_use_switch-role-cli.html |
| S42 | `DeleteRole` requires removing the role's inline and managed policies first; a customer-managed policy can be deleted only once detached from every principal | https://docs.aws.amazon.com/IAM/latest/APIReference/API_DeleteRole.html, https://docs.aws.amazon.com/IAM/latest/APIReference/API_DeletePolicy.html |
| S54 | Azure role-assignment conditions can limit `roleAssignments/delete` by the assignment's principal ID | https://learn.microsoft.com/en-us/azure/role-based-access-control/conditions-authorization-actions-attributes, https://learn.microsoft.com/en-us/azure/role-based-access-control/delegate-role-assignments-examples |
| S55 | An Azure custom role can't be deleted while any role assignment uses it; deleting needs `roleDefinitions/delete` | https://learn.microsoft.com/en-us/azure/role-based-access-control/custom-roles, https://learn.microsoft.com/en-us/azure/role-based-access-control/custom-roles-rest |
| S56 | GitHub sends notifications for scheduled workflows to the user who created, last changed the cron of, or re-enabled the workflow, and only if that user has turned on email or web notifications for Actions in their notification settings | https://docs.github.com/en/actions/concepts/workflows-and-actions/notifications-for-workflow-runs, https://docs.github.com/en/subscriptions-and-notifications/how-tos/managing-github-actions-notifications |
| S58 | AWS service-linked roles sit under the path `/aws-service-role/` and are deleted only with `iam:DeleteServiceLinkedRole`; `AWSServiceRoleForSupport` exists in every account and can't be deleted through the console, API or CLI | https://docs.aws.amazon.com/IAM/latest/UserGuide/using-service-linked-roles.html, https://docs.aws.amazon.com/awssupport/latest/user/using-service-linked-roles-sup.html |
| S59 | AWS defaults that can't be deleted: an account's default event bus (EventBridge `DeleteEventBus`), and Athena's `primary` workgroup (`DeleteWorkGroup`) | https://docs.aws.amazon.com/eventbridge/latest/APIReference/API_DeleteEventBus.html, https://docs.aws.amazon.com/athena/latest/APIReference/API_DeleteWorkGroup.html |
| S57 | Azure budgets (`Microsoft.Consumption/budgets`) have no `tags` property | https://learn.microsoft.com/en-us/azure/templates/microsoft.consumption/budgets |
| S43 | Azure role assignments aren't removed with their principal, and keep granting access while its tokens are valid | https://learn.microsoft.com/en-us/azure/role-based-access-control/role-assignments |
| S44 | Budget credit treatment: AWS `IncludeCredit` defaults to true; Google Cloud `creditTypesTreatment` defaults to `INCLUDE_ALL_CREDITS`; Azure Cost Management costs don't factor in credits, and the Free Trial offer is listed | https://docs.aws.amazon.com/aws-cost-management/latest/APIReference/API_budgets_CostTypes.html, https://docs.cloud.google.com/billing/docs/reference/budget/rest/v1beta1/billingAccounts.budgets, https://learn.microsoft.com/en-us/azure/cost-management-billing/costs/understand-cost-mgt-data |
| S45 | GitHub workflows can be enabled and disabled through the REST API, and a workflow's state shows `disabled_inactivity` | https://docs.github.com/en/rest/actions/workflows |
| S50 | AWS "Activate IAM Access" to billing information is set once per account by the root user, in the console, and controls access to the Billing and Cost Management console pages | https://docs.aws.amazon.com/awsaccountbilling/latest/aboutv2/control-access-billing.html |
| S51 | Cost Anomaly Detection monitors are created by API (`CreateAnomalyMonitor`, type `DIMENSIONAL` with dimension `SERVICE` for an AWS-managed services monitor) and deleted with `DeleteAnomalyMonitor`; subscriptions likewise | https://docs.aws.amazon.com/aws-cost-management/latest/APIReference/API_CreateAnomalyMonitor.html, https://docs.aws.amazon.com/aws-cost-management/latest/APIReference/API_DeleteAnomalyMonitor.html, https://docs.aws.amazon.com/aws-cost-management/latest/APIReference/API_DeleteAnomalySubscription.html |
| S53 | A package that a workflow creates with `GITHUB_TOKEN` inherits the visibility and permissions model of the repository where the workflow runs | https://docs.github.com/en/packages/managing-github-packages-using-github-actions-workflows/publishing-and-installing-a-package-with-github-actions |
| S52 | Google Cloud auto-mode VPC networks create a subnet in each region from `10.128.0.0/9`; the Terraform `google_compute_network` resource defaults `auto_create_subnetworks` to true | https://docs.cloud.google.com/vpc/docs/subnets, https://registry.terraform.io/providers/hashicorp/google/latest/docs/resources/compute_network |
| S60 | S3 account regional namespaces: only the owning account creates buckets in it, and a deleted name stays reserved for it; names end with `-<account ID>-<region code>-an`, within 63 characters | https://docs.aws.amazon.com/AmazonS3/latest/userguide/gpbucketnamespaces.html, https://docs.aws.amazon.com/AmazonS3/latest/userguide/bucketnamingrules.html |
| S61 | AWS budgets refresh up to three times a day, 8–12 hours apart | https://docs.aws.amazon.com/cost-management/latest/userguide/budgets-managing-costs.html, https://docs.aws.amazon.com/cost-management/latest/userguide/budgets-best-practices.html |
| S62 | Azure cost data for pay-as-you-go subscriptions can be up to 72 hours late | https://learn.microsoft.com/en-us/azure/cost-management-billing/costs/understand-cost-mgt-data |
| S63 | Google Cloud calculates actual spend typically within 24 hours, can sometimes take longer, and those delays also affect budget alerts; budget notifications are sent several times a day | https://docs.cloud.google.com/billing/docs/how-to/budget-api-overview, https://docs.cloud.google.com/billing/docs/how-to/export-data-bigquery-tables/standard-usage, https://docs.cloud.google.com/billing/docs/how-to/budgets-programmatic-notifications |
| S64 | GitHub REST API rate limits: 60 requests an hour per originating IP address unauthenticated, 1,000 an hour per repository for `GITHUB_TOKEN` in GitHub Actions | https://docs.github.com/en/rest/using-the-rest-api/rate-limits-for-the-rest-api |
| S65 | BuildKit asks the buildx client over the build session for registry tokens, and the client hands the daemon a push-scoped token | https://github.com/moby/buildkit/blob/master/session/auth/authprovider/authprovider.go |
| S66 | Apple `container` gives containers IPv6, with NAT66 | https://github.com/apple/container/issues/460, https://github.com/apple/container/pull/975 |
