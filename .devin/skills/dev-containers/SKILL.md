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

   The host runs only git and signing, `make`, the Apple `container` CLI, colima with the Docker CLI, kind and
   talosctl (design 2.1). It never runs Terraform or a cloud CLI, and `make` targets call only those tools.
2. **A container gets only its worktree,** plus named cache volumes.
   - Never mount: the home directory, `~/.ssh`, `~/.gnupg`, `~/.aws`, `~/.azure`, `~/.config/gcloud`, `~/.kube`,
     `~/.docker`, the Docker socket, or any credentials file.
   - No credentials in environment variables either.
   - **The one exception is the deploy container,** one per run (0010, REPO-7). It gets short-lived cloud and
     GitHub credentials, held only inside it and deleted with it. Its mounts, and nothing else (design 3.10):
     - the run's worktree, **read-only**;
     - `evidence/runs/<run-id>/`, writable, and for a `close` run also the closed session's directory;
     - the state directories of the instances its run applies, writable (skill `terraform`);
     - in-memory tmpfs mounts at `/run/plans` and `/run/tf`.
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
- **Docker 29.5.2 on colima:** for local Kubernetes clusters (kind, Talos in Docker; skill `bare-metal`). Never for
  dev or lint containers: Docker on colima shares one VM, and that VM mounts `$HOME` writable by default (`Makefile`
  guard; repo-skeleton plan 3.2 and 8; colima's embedded default configuration). `make lint` uses the Apple
  `container` CLI on the Mac, and `docker` only on GitHub's runners.
  - Caveat: in colima 0.10.x a profile without a `mounts:` key mounts nothing (issue #1533, open), and open PR #1580
    would make it mount `$HOME` again. Either way the VM stays shared, so this doesn't make colima acceptable.

## Images

Decided in 0006 (design 2.10, 3.10):

- **`infra`:** Terraform, tflint, the AWS (2.32.0 or later), Azure, Google Cloud and GitHub CLIs, kubectl, helm and
  talosctl. It is also the deploy container's image.
- **`go`:** the Go toolchain for the project tools (0007).
- Later increments add one image per toolchain, in the first package that needs it.
- **Names:** `ghcr.io/<owner>/polycloud-<image>`. Consumers pin the multi-arch index digest in
  `containers/images.lock`.
- **Pins:** bases by digest and OS packages by exact version, in the Containerfiles; every downloaded tool in
  `containers/pins.yaml`, by version, release date and per-architecture checksum. `pin-check` proves them.
- **Fixtures that break a convention on purpose** live under `testdata/`. `pin-check` and `tools-build` skip it;
  secret scanning doesn't (design 3.1).
- **Visibility:** GHCR packages that a workflow publishes with `GITHUB_TOKEN` inherit the public repository's
  visibility (design S53).

## Gotchas

- The Apple `container` service may need `container system start` before first use (seen 2026-12-09).
- The `rhysd/actionlint:1.7.12` image is Alpine 3.23.3 with `USER guest` (Docker Hub layers). Busybox gives probes
  `sh`, and `make lint` runs it as `--user 65534:65534` anyway (`Makefile`; repo-skeleton plan V5.4).
- GNU Make 3.81, macOS's `/usr/bin/make`, limits every `Makefile` and `make/*.mk`: see "Checked facts" and
  "Gotchas" in skill `developer-platform`.
