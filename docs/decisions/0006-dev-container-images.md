# 0006. Dev container images and pin checking

- **Status:** accepted (revised in fix round 1, in fix round 2 for the GHCR visibility step of O-3, in fix round 6,
  which made that step conditional, and in fix round 13, which put the unpinned-image fixture under
  `containers/testdata/`, where `pin-check` skips it (design 3.1), 2026-12-09; amended in design amendment 1,
  December 2026: dev containers never have a network)
- **Date:** December 2026
- **Design:** [foundations](../architecture/foundations.md), sections 2.10 and 3.10

## Context

- REPO-7 and skill `dev-containers`: every install, build and test runs in a container that gets only its
  worktree.
- CON-1: the Mac is arm64 with 24 GB of memory, and images are built for both arm64 and amd64.
- REPO-4: versions are pinned to releases at least 7 days old. SEC-3 expects signed images with an SBOM and
  provenance.
- APP-2 will eventually bring seven language toolchains. Putting them all in one image would make it several
  gigabytes, and every container would carry every package manager.
- GitHub's standard runners, including arm64, are free for public repositories, and so is GHCR for public
  packages. Apple's `container` CLI builds multi-platform images, running amd64 under Rosetta.

## Decision

- **Images:**
  - `infra` holds Terraform, tflint, the AWS (2.32.0 or later), Azure, Google Cloud and GitHub CLIs, kubectl, helm
    and talosctl. It is also the image of the deploy container (decision 0010);
  - `go` holds the Go toolchain for the project tools (decision 0007);
  - later increments add one image per toolchain when their first package needs it.
- **Builds:**
  - from official upstream bases, pinned by digest;
  - OS packages pinned at exact versions in the Containerfiles;
  - every downloaded tool pinned in `containers/pins.yaml` by version, release date and per-architecture
    checksum;
  - a non-root user;
  - rebuilt rather than patched.
- **CI builds** each architecture natively on GitHub's free runners and merges them into one index. It signs
  keylessly through GitHub OIDC, attaches an SBOM and provenance, and publishes to
  `ghcr.io/<owner>/polycloud-<image>`.
- **On the Mac,** images build natively for arm64. amd64 builds under Rosetta, for testing.
- **The images are public from their first publish.** `images.yml` publishes them with its `GITHUB_TOKEN`, and a
  package a workflow creates that way inherits the visibility of its repository, which is public. The Mac and CI
  pull them anonymously, with no GitHub token on the host. A visibility check stays as a safeguard: only if a
  package is still private does it pause for the settings step, item 7 of the design's list of steps with no API,
  since GHCR has no API to change visibility.
- **Consumers,** on the Mac and in CI, pin the index digest from `containers/images.lock`.
- **Dev containers on the Mac** run with the Apple `container` CLI, one per package, named `polycloud-<id>`:
  - they mount only the worktree and named caches. Never state, CLI configuration or keys;
  - they have CPU and memory limits;
  - ports are published on localhost only;
  - they get no credentials;
  - they never get a network, and no variable or flag gives them one (the owner's decision 2.12 of 2026-12-10, in
    the `dev-images` plan, sections 3.2 item 4 and 3.14). QA measured that the default network reaches the home
    router, the homelab on the LAN, the tailnet and the Mac's own services, while untrusted package code may run in a
    dev container (SEC-9, CON-3).
- **Networked container runs** are only one-shot runs, each its own make target, in which only a pinned tool or a
  committed script runs and no downloaded code runs (`dev-images` plan, section 3.14):
  - `terraform-init`, `terraform-lock-patch`, `images-public` and `images-verify`, and the image builds' download
    steps;
  - `make pin-check`, whose fenced network on the Mac the owner allowed on 2026-12-10 (design 3.10, exception 2).

  Code they download is built, tested and run only with no network. Each new networked line is reviewed by the
  security engineer like a mount. The deploy container (decision 0010) is outside this rule: it needs the network to
  reach the clouds.
- **A `pin-check` tool proves REPO-4 across the repository,** outside `testdata/` directories, where fixtures
  that break a pin on purpose live (design 3.1), with a fixture for each kind of pin:
  - actions are pinned by full commit SHA;
  - container bases are pinned by digest;
  - OS packages are pinned by exact version;
  - tools in `containers/pins.yaml` are pinned by version and checksum;
  - Go modules are pinned in every `go.mod` and `go.sum`;
  - Terraform and its providers are pinned in `required_version`, `required_providers` and `.terraform.lock.hcl`;
  - every pinned release was at least 7 days old when the check ran;
  - the only exceptions are listed in `contracts/pin-exceptions.yaml`, each with its critical vulnerability
    advisory.

## Alternatives

- **One large image with every toolchain:** a simpler pin file, but slow builds, a large attack surface, and every
  package manager in every container.
- **amd64 by QEMU emulation in CI:** slower than native runners, and there's no cost benefit.
- **Docker Desktop or colima for dev containers:** skill `dev-containers` reserves Docker on colima for local
  clusters, because Apple's VM-per-container isolation is stronger.
- **Signing with a stored key:** a long-lived secret, contrary to SEC-2.
- **An update bot with a minimum-age setting:** its commits would break REPO-2's single-author rule. A check that
  only reports keeps the author human.
- **A network for dev containers when a package opts in:** convenient for installing dependencies, but QA showed
  the opt-in reaching the LAN, the tailnet and the Mac's services, so the owner removed it (decision 2.12).

## Consequences

- Publishing and verifying signatures waits until the owner pushes to GitHub. Before then, images are built and
  tested locally.
- Local builds aren't bit-for-bit identical to CI builds. Only the CI digests are pinned.
- Each new toolchain image is one small package of its own, and its pins are checked automatically.
- A later package installs its dependencies in its own one-shot download target, on its own volume, then builds and
  tests offline.
