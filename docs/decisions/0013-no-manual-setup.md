# 0013. No manual setup: anything with an API is code

- **Status:** accepted. This is the owner's decision O-3, 2026-12-09. Revised in fix rounds 4 to 7 to match the
  design.
- **Date:** 2026-12-09
- **Design:** [foundations](../architecture/foundations.md), section 2.12

## Context

- O-3: anything with an API is code. That covers account-level settings, budgets, identities, and GitHub repository
  settings and environments. Onboarding is the create-everything command, not a runbook of steps.
- The only allowed exceptions are steps with no API at all, each listed with an official source, and the list kept
  as short as possible.

## Decision

- **Everything with an API is code,** under the stack and tool rules:
  - the AWS owner user's password and MFA are set through API calls during bootstrap, from values typed in, never
    stored;
  - GitHub settings are a Terraform stack;
  - budgets, the AWS and Azure exports, and the policies are in the baseline stacks;
  - AWS cost allocation tags are activated by the cost report's retried `activate-tags` step, once their keys
    appear;
  - AWS's anomaly monitor and subscription are in `aws0-account`, which adopts the pair Cost Explorer creates and
    creates them again after a wipe. Google Cloud's alerts are on by default, and Azure has none (design 2.7).
- **The Google Cloud billing exports are a console step** (item 6 below). The baseline stack creates the dataset
  they write to. `create-all` waits only until the FOCUS linked dataset exists; the next `close` or `session` run
  checks that rows arrive.
- **AWS's "Activate IAM Access" isn't a step.** It controls billing console pages only, and the lab uses only APIs.
  The `aws-account` cloud proof confirms the APIs work without it.
- **The complete list of steps with no API** is in section 2.12 of the design:
  1. AWS sign-up;
  2. Azure sign-up;
  3. Google Cloud sign-up;
  4. interactive sign-ins, each through a URL or code in any browser;
  5. as root, opening AWS Cost Explorer once, when the first `aws0-account` apply pauses for it;
  6. turning on Google Cloud's two billing exports (FOCUS and standard) after each build from empty;
  7. only if a GHCR image package is still private after its first CI publish, making it public. It isn't
     expected, because packages published with the workflow's `GITHUB_TOKEN` inherit the public repository's
     visibility;
  8. if the lab must outlive a trial, upgrading the Azure or Google Cloud trial;
  9. if Google Cloud refuses a project for quota, requesting more project quota;
  10. if it's off, turning on the owner's GitHub email notifications for Actions, which the cleanup job's warning
      and failure emails depend on. No API reads or sets it; the first `create-all` reminds the owner, and a
      `cleanup-core` cloud proof confirms the emails arrive.
- **Each stack declares its no-API steps,** with the check for each and whether it comes before or after the
  stack's apply, in its `stack.yaml`. `lab-lifecycle` runs the checks, and pauses only for steps that aren't done. `dev-images` does the same for item 7.
- **Google Cloud's anomaly alerts need no step:** they are on by default for the Billing Account Administrators.
- **There are no setup runbooks.** `docs/runbooks/` holds DR and incident runbooks, and operational runbooks for the
  lab commands. None of them holds setup steps.

## Alternatives

- **Click-through runbooks for awkward settings:** they drift from the code, and REPO-3 now forbids them.
- **Dropping AWS anomaly detection, to avoid the Cost Explorer step:** it would lose a free detector. The step
  happens once per account and survives wipes.
- **Dropping the Google Cloud billing export, to avoid its console step:** COST-6 would then have no Google Cloud
  cost data.

## Consequences

- Each item on the list is re-checked when its provider adds an API. Any item that gains one moves into code.
- Committing the account identifiers after sign-up is a code change, not a setup step.
