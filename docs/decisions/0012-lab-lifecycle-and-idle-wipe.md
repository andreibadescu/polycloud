# 0012. One command to build the lab, one to destroy it, and deletion after 7 idle days

- **Status:** accepted. These are the owner's decisions O-1 and O-2, 2026-12-09. Revised in fix rounds 4 to 11 to
  match the design, including the second known leftover the orchestrator accepted in round 7.
- **Date:** 2026-12-09
- **Design:** [foundations](../architecture/foundations.md), sections 2.3, 3.7 and 3.8

## Context

- The lab is short-term: it is finished once, then never touched again (O-1). Losing data is acceptable, because
  all data is synthetic.
- If no session has run for 7 days, everything the lab created at every provider is deleted, with nothing exempt.
  The cleanup job's own identity and trust go last.
- One command must build the whole lab from empty accounts, and one must destroy it (O-2, now REPO-8). The idle
  deletion uses the same destroy path.
- The idle deletion must run while nobody is at the Mac, without Terraform state, from GitHub Actions.
- A role or identity can't always remove itself:
  - AWS `DeleteRole` needs the role's policies gone first, and without them the role can't act.
  - Azure role assignments keep granting access while the deleted identity's token is valid.
  - Google Cloud deletes a project, with its identities, in one call.

## Decision

- **`make create-all`** builds everything, in the stacks' declared dependency order (design 2.3):
  1. it signs in to GitHub, sets the idle clock, updates `LAB_ACTIVE_CLOUDS`, and waits for or cancels any cleanup
     run in progress. Every `create` run starts this way, the first-time `make apply` runs included, and nothing
     is applied before;
  2. it applies the GitHub settings stack, so the `cleanup` environment's branch policy exists before any identity
     trusts it;
  3. for each cloud, it signs in, and on Google Cloud checks the project quota before creating projects;
  4. it takes the bootstrap, then the baseline stack. For each one, it runs the stack's `before` steps, then
     reconciles that instance's local state, signed in as its apply will be, then applies it, then runs its
     `after` steps. The local states stay on the Mac through a wipe:
     - a state whose resources are all gone is set aside as `terraform.tfstate.wiped-<run-id>`, and the instance
       starts empty;
     - any other state is refreshed by the normal plan.

     Reconciling each instance just before its apply matters on AWS: a wipe deletes the owner IAM user and the
     baseline role, and only the bootstrap apply and the owner-user step bring them back. Each no-API step (0013)
     pauses only if its check fails. AWS's Cost Explorer step comes before the baseline;
  5. it enables and dispatches the cleanup workflow through the GitHub API, and waits for it to succeed;
  6. it applies the session stacks of later increments.

  `make create CLOUD=… [SITE=…]` builds part of it.
- **`make destroy-all`** runs the cleanup tool's wipe from the deploy container (on AWS as root), and disables the
  cleanup workflow. It leaves the local states on the Mac.
- **`make destroy CLOUD=…`** destroys one cloud and removes it from the repository variable `LAB_ACTIVE_CLOUDS`.
  The cleanup job runs only the listed clouds, and stays on for the rest. Every `create` run adds its clouds to the
  list, or replaces the list with them when the lab is idle or wiped, so wiped clouds don't stay listed.
  `cleanup.yml` has a concurrency group, so its runs never overlap.
- **A wipe in progress** is derived from the idle clock: the lab is idle once the clock is older than the idle
  period. The session gate then refuses, and asks for `create-all`.
- **The idle clock** is the GitHub repository variable `LAB_LAST_SESSION_AT`, written at every session start and
  end. The cleanup workflow reads it.
- **The idle wipe:**
  - When the clock is older than the cost policy's idle period (7 days), or missing while lab resources exist, the
    hourly job runs the same wipe in every cloud, unattended.
  - Its order is: session resources, persistent data and exports, budgets, alerts and policies, the inventory
    (AWS Resource Explorer's local index and view in each region; there is no aggregator, because AWS refuses a
    new one for 24 hours after one is deleted, which would block a prompt rebuild), other identities, its own
    trust, then its own identity.
    On AWS, the other identities include the owner IAM user's login profile and virtual MFA device, which is
    deleted separately because it is in no Terraform state.
  - It retries each hour until every cloud is empty apart from its own identities and the objects it excludes:
    provider-owned objects and provider defaults, and any unmarked object of a non-billable type, which it
    reports but never deletes. An unmarked object whose deletion is refused with an error the cloud's cleanup
    contract lists for its type, as a provider default that can't be deleted, is treated the same way, and fails
    at most one run a day. None of these holds up self-removal, so an unlisted provider default can't stop it
    (design 3.8). A refused deletion of a lab-marked object always blocks self-removal and fails every run, so
    the guardrails and identities stay while it exists. Then, in one run, each cloud
    removes its own trust and identity, and the run disables the workflow even if a step failed. A failed step
    fails the run, which sends one email, and `destroy-all` finishes that cloud.
  - AWS's anomaly monitor and its subscription are deleted with the alerts, as nothing is exempt. The first build
    adopts the pair that opening Cost Explorer creates, since AWS allows only one services monitor, and a rebuild
    after a wipe creates them through the API (design 2.7).
  - On AWS, the wipe's inventory doesn't depend on Resource Explorer: IAM and everything else that outlasts the
    inventory step are listed directly (design 3.8). Resource Explorer's `Search` and `ListResources` are called
    only with a lab view ARN, so the cleanup never makes AWS create an index or view.
  - A warning email goes out from a day before. It, and every failure email, needs the owner's GitHub email
    notifications for Actions to be on, a personal setting with no API (design 2.12 item 10).
- **How each identity removes itself:**
  - Azure deletes the identity's resource group, `pc-az0-bootstrap`, which removes the identity, and then its own
    role assignment. Its custom role definition is left unassigned: Azure refuses to delete a definition that is
    still assigned, and once unassigned the identity can do nothing. Deleting it needs `roleDefinitions/delete`,
    which no built-in role grants without role writes, against the no-grant rule.
  - Google Cloud deletes the `persist` project as its last call. Nothing is left.
  - AWS has already deleted the owner IAM user. It deletes the OIDC provider and then its own inline policies,
    leaving one inert role with no permissions and a trust whose principals no longer exist. It never changes a
    trust.
- **The two known leftovers,** named in COST-5: that AWS role and that Azure role definition. Both are free and
  grant nothing. The orchestrator accepted the Azure one because no design leaves nothing while keeping the
  cleanup identity unable to grant access. `destroy-all` removes both, and `create-all` updates both in place.
- **Scope:**
  - **Covered:** every cloud provider.
  - **Kept:**
    - the GitHub repository, its settings and variables, and its images in GHCR. They are what the lab is rebuilt
      from, they cost nothing, and they hold no credentials;
    - local Terraform state on the Mac.
  - **Not reached:** the homelab and Mac sites.
- **Keeping the wipe on time:**
  - Every session start and every `create-all` enables the cleanup workflow through the GitHub API. That turns it
    back on if GitHub disabled it for 60 days without activity, and no push is ever required.
  - GitHub doesn't document whether enabling an active workflow resets that timer, so a wipe that falls due long
    after the last repository activity may wait for the next session. This is accepted.
  - Backups' immutable retention is no longer than the idle period (DR-3).

## Alternatives

- **An idle marker inside each cloud:** it needs a sign-in to every cloud at every session. One GitHub variable
  serves all clouds.
- **Terraform destroy for the idle path:** it needs the local state, which GitHub can't reach.
- **Exempting the guardrails:** O-1 rules this out. Deleting them last means no billable resource outlives them.
- **Wiping GitHub settings and images too:** they cost nothing, they hold no credentials, and they are needed to
  rebuild.

## Consequences

- A forgotten lab is gone within 7 days plus an hour, apart from the two known leftovers, while GitHub's schedule
  is enabled. Provider-owned objects, such as AWS service-linked roles, aren't lab resources: the wipe excludes
  them by a rule, and they don't count as leftovers.
- After a wipe, the next `create-all` needs a root sign-in on AWS, and the Google Cloud console step again (0013).
  The next session starts from fresh synthetic data (DR-4, DR-8).
- Anyone who can run the `cleanup` environment can wipe the lab. Only the owner can push.
