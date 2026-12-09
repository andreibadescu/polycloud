---
name: dev-containers
description: "Rules for doing development work in containers on the Mac (package installs, builds, tests, running apps), so malicious packages can't reach the host. Load before installing, building, testing or running anything."
---

# Development in containers

**Why:** package registries regularly publish compromised packages whose install scripts steal credentials. npm is
the worst, but PyPI, crates.io, Maven and NuGet have had them too.

- On the Mac, such a package could reach SSH and signing keys, cloud credentials and other projects.
- In a container, it reaches only the code it was given (REPO-7).

## Rules

1. **Nothing runs on the Mac itself.** Never install, build, test or run project code on the host:
   - no npm, pnpm, yarn, npx, pip, uv, cargo, go build/run/get, mvn, gradle or dotnet;
   - no builds of project code.

   The host runs only git, the container CLIs, and the cluster tools named in skill `bare-metal`.
2. **A container gets only its worktree,** plus named cache volumes.
   - Never mount: the home directory, `~/.ssh`, `~/.gnupg`, `~/.aws`, `~/.azure`, `~/.config/gcloud`, `~/.kube`,
     `~/.docker`, the Docker socket, or any credentials file.
   - No credentials in environment variables either.
3. **Commits and signing happen on the host**, with git, after the container has finished.
4. **Images:** official or well-known base images, pinned by digest. Rebuild them rather than patching them by hand.
5. **Dependencies:**
   - exact versions, lockfiles committed, frozen installs;
   - releases at least 7 days old. Use the package manager's release-age setting where it has one, for example
     pnpm's `minimumReleaseAge`.
   - install scripts disabled, unless a package truly needs them; then list it explicitly.
6. **One container per work package,** named `polycloud-<id>`.
   - It has CPU and memory limits, because the Mac has 24 GB.
   - It is removed with the worktree.
7. **Network:** only what the task needs. Never publish ports beyond localhost.

## Runtimes on the Mac (checked 2026-12-09)

- **Apple `container` CLI 1.7.1:** each container runs in its own lightweight VM. Use it for dev containers,
  because it isolates better. The owner's EnjoyDevOps repository works the same way (`make dev-up`).
- **Docker 29.5.2 on colima:** for local Kubernetes clusters (kind, Talos in Docker; skill `bare-metal`). Not for
  dev containers.

## Not decided yet

The dev images and their Containerfiles are designed in their first work package (owner: `bare-metal-engineer`;
consult: `security-engineer`). Add them here once they're decided.
