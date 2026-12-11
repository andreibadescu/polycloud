# 0010. Credentials reach Terraform only in a deploy container, one per run

- **Status:** accepted. The owner chose option A of D-2 on 2026-12-09. Revised in fix rounds 2 to 11 for runs outside
  sessions, the identity chain, the start actions of every `create` run, and the mounts and tool binaries. Amended
  in design amendment 1, December 2026, for the owner's named exceptions of 2026-12-10.
- **Date:** December 2026
- **Design:** [foundations](../architecture/foundations.md), sections 2.8, 3.7 and 3.10

## Context

- REPO-7 keeps credentials out of containers. SEC-2 forbids long-lived credentials. CON-5 keeps state on the Mac,
  so `apply` can't run in CI.
- Some work happens outside a session:
  - building everything from empty accounts;
  - destroying everything;
  - reading cost the next day.

  That work needs credentials too, and it must not be blocked by the session gate.
- Repository settings, the idle clock and the cleanup workflow switch need a GitHub sign-in.
- On AWS, root can't assume roles, and without Organizations, IAM Identity Center can't grant account access.
  `aws login` turns a console sign-in (root or an IAM user) into short-lived credentials, refreshed for up to
  12 hours.

## Decision

- **One deploy container per run,** from the `infra` image. The run kinds are `create`, `session`, `destroy` and
  `close`, each with its own record and checks.
  - It installs no tools at run time. The only download is Terraform's providers at `init`, verified against
    the committed lock file's hashes, into the container's own filesystem (design 3.10).
  - It mounts only the run's worktree read-only (stack code, `contracts/` and the prebuilt tool binaries),
    `evidence/runs/<run-id>/` writable (for a `close` run, also the closed session's directory), and the state
    directories of the instances its run applies. Plan files and Terraform's working data go to in-memory tmpfs
    mounts. It never mounts SSH or signing keys or the host's CLI configuration (design 3.10).
  - It runs only tool binaries built beforehand in the `go` container with no credentials (0007).
  - It is removed when the run ends.
- **Sign-ins happen inside it, interactively,** through each CLI's cross-device or device-code flow:
  - AWS: `aws login --remote`;
  - Azure: a device code;
  - Google Cloud: `gcloud auth login --no-launch-browser` (a URL to open in any browser, and a code pasted back,
    unlike `--no-browser`, which needs gcloud on a second machine);
  - GitHub: `gh auth login`.

  Logins and tokens live only in the container's filesystem.
- **Identity chain:**
  - **AWS:** root only for the bootstrap stack and `destroy-all`. Otherwise an owner IAM user, which assumes the
    baseline, deploy, cleanup or cost-read role.
    - The bootstrap stack creates the user and its policies only.
    - A `cloud-credentials` step in the same run sets its password and MFA through the IAM API, from typed-in
      values. The Terraform provider would keep the MFA seed in state, and can't take a typed-in password.
  - **Azure:** the owner's user, with Azure Policy limiting locations for every principal.
  - **Google Cloud:** the owner's account, impersonating the deploy and cost-read service accounts.
  - **The cleanup job:** a federated identity per cloud.
- **REPO-7 and the `AGENTS.md` "Containers" rule** describe exactly this exception: one container per run,
  short-lived cloud and GitHub credentials held only inside it, and the state directories of every stack instance the run applies, and no others.
- **Named exceptions** (design 3.10). The owner allowed the first two on 2026-12-10 (the `pin-check` package's owner
  decisions 1, 3 and 4: item 3 is the orchestrator's, which the owner confirmed in item 4; and the `pin-check` plan,
  sections 3.14 and 8). The third isn't an owner's exception: it is existing merged behaviour of `images.yml`
  (`dev-images` plan, section 3.11), named in the `pin-check` plan, section 3.14, and recorded here unchanged:
  1. in CI only, the `make pin-check` container gets the job's own read-only `GITHUB_TOKEN` (`contents: read`,
     issued per job, never stored), which `pin-check` sends to `api.github.com` alone. Anonymous REST calls are
     limited per IP address, and GitHub's hosted runners share addresses;
  2. on the Mac, `make pin-check` gets no credential but a fenced network: the committed image by digest, no volume,
     no environment, HTTPS over IPv4 only to a fixed list of public hosts, and private, LAN and tailnet addresses
     refused. Its release-age check needs live data. This is an exception to the dev containers' no-network rule
     (decision 0006), not to the credentials rule;
  3. `images.yml`'s BuildKit builder container receives short-lived, push-scoped GHCR tokens from buildx, through
     the build session, to push the images.

  No other container gets a credential, and any further one needs the owner's own exception. REPO-7 and the
  `AGENTS.md` rule still name only the deploy container, until a separate documentation package rewords them.

## Alternatives

- **Plan and apply on the host:** provider plugins would run next to the SSH and signing keys.
- **Apply from CI with remote state:** this conflicts with CON-5.
- **Root for everything on AWS:** root can't be restricted by any policy.
- **An Azure service principal with a client secret,** for a narrower identity: that is a long-lived secret, which
  SEC-2 forbids.
- **An anonymous `pin-check` in CI:** no credential at all, but GitHub's anonymous limit of 60 requests an hour per
  IP address, shared by every job on a hosted runner's address, would fail the check now and then (design S64).

## Consequences

- Only the deploy container ever holds cloud credentials, and only for one run. Outside it, the only credentials a
  container gets are short-lived GitHub tokens in CI: `pin-check`'s read-only token and BuildKit's push tokens.
- The owner signs in once per cloud per run. On AWS, that is as root after a wipe, to rebuild the identities.
- A compromised provider plugin could use one run's credentials. The risk is reduced by official providers only,
  lock-file hashes, short lifetimes, and no keys in the container.
- A GitHub device-flow token may stay valid at GitHub after the container is gone. The `cloud-credentials` plan
  chooses the shortest-lived option and records how to revoke it.
