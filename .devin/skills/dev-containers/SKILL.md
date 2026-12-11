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
   - The worktree is mounted **read-only** at `/work`, named volumes `polycloud-<id>-<purpose>` at `/cache`, and
     nothing else is writable but the container's own filesystem. Source changes leave as a git patch
     (`containers/scripts/patch.sh`) that the host applies with `git apply --include` (dev-images plan 3.2, 3.9).
   - Never mount: the home directory, `~/.ssh`, `~/.gnupg`, `~/.aws`, `~/.azure`, `~/.config/gcloud`, `~/.kube`,
     `~/.docker`, the Docker socket, or any credentials file.
   - No credentials in environment variables either.
   - **Recipe flags:** a `$(CONTAINER_CLI)` line in a make recipe uses only dev-images plan 3.14's allowlist; any
     other flag is reviewed like a mount. Left out, for example: `run --ssh` and `build --ssh` forward the Mac's SSH
     agent; `build --secret`, `--env-file`, a bare `--env NAME` and Docker's bare `--build-arg NAME` copy host
     values, and build arguments stay in the image's config, history and provenance; `run --cidfile`,
     `--publish-socket` (which deletes a non-socket file at its path) and `build`'s hidden `--cache-in` and
     `--cache-out` touch host paths. Both CLIs read `build` flags after the context, so the context is the last word,
     while `run` and `exec` pass everything after the image to the container (host-integration.md,
     `BuildOptions.swift`, `Parser.swift`, docs.docker.com; 2026-12-10).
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
7. **Network:** an interactive dev container never has one. `make dev-up` always uses `--network none`, and no
   variable or flag changes that, because the default network reaches the home router, the homelab on the LAN and
   the tailnet, and every Mac service listening beyond localhost, at the gateway address (dev-images plan 3.2 item 4
   and section 8; host-integration.md). Never publish ports beyond localhost.
   - **Dependencies** come only through a one-shot, pinned download step in which no downloaded code runs: its own
     make target and fixed-name container, on the package's own volume, since a volume attaches to one running
     container at a time and the dev container holds `-dev`. It first deletes the fixed names that use the volume
     and empties the download cache, checking it's gone: offline code could have planted files there, Go checks a
     module's hash only when it enters the cache, and code can clear a directory's write bit so `rm -rf` fails (Go's
     own cache is read-only: use `go clean -modcache`). Builds, tests and runs then happen offline (dev-images plan
     3.2 item 4, 3.14; golang/go#37242, #27161).

## Runtimes on the Mac (checked 2026-12-09)

- **Apple `container` CLI 1.7.1:** each container runs in its own lightweight VM. Use it for dev containers,
  because it isolates better. The owner's EnjoyDevOps repository works the same way (`make dev-up`).
- **Docker CLI 29.10.0 on colima** (checked 2026-12-10): for local Kubernetes clusters (kind, Talos in Docker;
  skill `bare-metal`). Never for dev or lint containers: Docker on colima shares one VM, and that VM mounts `$HOME`
  writable by default (`Makefile` guard; repo-skeleton plan 3.2 and 8; colima's embedded default configuration).
  `make lint` uses the Apple `container` CLI on the Mac, and `docker` only on GitHub's runners.
  - Caveat: in colima 0.10.x a profile without a `mounts:` key mounts nothing (issue #1533, open), and open PR #1580
    would make it mount `$HOME` again. Either way the VM stays shared, so this doesn't make colima acceptable.
- **Keep `container` at 1.6.0 or later.** Before it, a pull by digest wasn't checked against the digest
  (GHSA-vgrw-36j7-r93w), so pull again anything pulled earlier; 1.6.0 also fixed a build-context symlink flaw
  (GHSA-fqxg-rrf3-358v). The host sends the build context to the builder as a tar, so a context is in effect a read
  mount (`BuildFSSync.swift`). Before 1.2.0 a bare-name `Config.Env` entry copied the host's value
  (GHSA-xwgf-4rc5-p4m4). GHSA-44v5-vx46-ghv6 (High: a cluster container's kubeconfig could run commands on the Mac
  through `container k8s`) was fixed in 1.5.0, so the 1.6.0 floor covers it.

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
  - An image pin's date is tied to its digest: the later of the release that produced it and the newest `created`
    of its linux/amd64 and linux/arm64 configs. Docker Hub's `tag_last_pushed` and `last_pushed` move on identical
    re-pushes, so they never date a pin; Debian's images set `created` to their debuerreotype epoch (dev-images plan
    section 4; docker/hub-feedback#2498, debuerreotype `examples/oci-image.sh`).
  - The APT snapshot timestamp in `containers/apt/80polycloud-snapshot` is the release date of every OS package,
    dependencies included (dev-images plan 3.3).
- **Containerfiles:** every line is one of the pin gate's exact forms, and every networked `RUN` one of its fixed
  templates; a new form is a reviewed change to `containers/scripts/pin-gate.sh` (skill `security`; dev-images plan
  3.5, 3.14). In each stage, no networked `RUN` comes after a `COPY --from=`, or after a `RUN --network=none` that
  does anything other than `apt-get install --no-download` of versioned snapshot packages with no local `.deb`
  (Debian's signed packages, trusted like the base). So other downloaded code can't leave a hook or a replacement
  tool for a later networked step. The gate doesn't check that order; review does (dev-images plan 3.3).
- **Fixtures that break a convention on purpose** live under `testdata/`. `pin-check` and `tools-build` skip it;
  secret scanning doesn't (design 3.1).
- **Visibility:** GitHub's docs disagree on a first publish with `GITHUB_TOKEN`: the Container registry page says
  private, the Actions page that it inherits the public repository's visibility (design S53; docs.github.com,
  2026-12-10). So treat private as possible: `make images-public` checks an anonymous pull and shows the
  package-settings step (dev-images plan 3.13).

## Gotchas

- The Apple `container` service may need `container system start` before first use (seen 2026-12-09).
- The `rhysd/actionlint:1.7.12` image is Alpine 3.23.3 with `USER guest` (Docker Hub layers). Busybox gives probes
  `sh`, and `make lint` runs it as `--user 65534:65534` anyway (`Makefile`; repo-skeleton plan V5.4).
- GNU Make 3.81, macOS's `/usr/bin/make`, limits every `Makefile` and `make/*.mk`: see "Checked facts" and
  "Gotchas" in skill `developer-platform`.
- Docker Hub answered anonymous requests with `ratelimit-limit: 100;w=3600`: 100 pulls in a one-hour window, not
  in 6 hours (measured 2026-12-10).
- `make images-verify` runs six cosign containers, one per check, each taking 2 to 3 minutes on the Mac: about
  17 minutes in all (measured 2026-12-10). Plan QA time and timeouts for it.

Checked 2026-12-10, with Apple `container` 1.7.1:

- **Mounts:** a bind source must be an existing directory, never a file (`Parser.swift`), and nested mounts aren't
  dependable (#1890, #2148), so nothing nests. `:ro` binds are enforced by the hypervisor's shared directory, so
  root in the guest can't remount them (containerization sources).
- **Named volumes:** `--volume <name>:<path>` creates a missing volume, with a warning (PR #769). A volume attaches
  to one running container at a time, and an interrupted `--rm` run stays as a stopped container that keeps it
  attached (#1133), so every container that mounts one has a fixed name that its target deletes first. Even after a
  clean exit, `--rm` leaves the container listed for a few seconds (measured). `volume delete` refuses a volume
  that a running or stopped container uses. Volumes are sparse ext4 up to 512 GiB (volumes.md).
- **`delete --force`** (alias `rm`) also deletes a running container, which then exits 137, so 137 alone isn't an
  OOM kill. It reports a missing container as an error, `--force` or not, so recipes prefix it with `-` (PR #878,
  #1250).
- **Memory and CPUs:** memory freed inside a container isn't returned to macOS until the container is deleted, so
  a limit counts as held until then, and a volume doesn't return blocks freed inside it (technical-overview.md,
  resource-usage.md). `container stats` shows current memory only, never the peak. A container needs at least
  200 MiB, and `--cpus` at most the host's core count (`ContainerConfiguration+Resources.swift`); inside, `nproc`
  reports `--cpus` plus 1 (measured).
- **`exec` and `--tty`:** `container exec` runs as the container's init user unless `--user` is given, and `--tty`
  without a terminal fails to start (measured).
- **Platforms:** `image pull` with no flag fetches every platform; `--arch` limits it and wins over
  `CONTAINER_DEFAULT_PLATFORM`, which sets the default. `image inspect` then lists only the platforms held locally
  (#913, #592, PR #1286, #1534).
- **The builder** is a long-running container from `ghcr.io/apple/container-builder-shim/builder:<tag>`, the tag set
  by the CLI release (#1240). Its CPUs and memory (defaults 2 and 2 GB) apply only when it starts, and in 1.7.x
  every `container build` recreates it when its own flags differ, so pass the size on every build line.
  `builder delete` discards its layer cache, and `builder stop` gives its memory back (resource-usage.md,
  `Builder+Start.swift`).
- **BuildKit cache mounts:** the default `id` is the target path, shared by every platform of a build, and
  `apt-get update` deletes list files it didn't fetch, so name the architecture in the `id`. `--no-cache` resets
  cache mounts too (moby/buildkit#2598, #1673; apt `update.cc`).
- **apt snapshots:** apt names its list files after the snapshot URI, so every apt command needs the same snapshot
  settings, not only `update`. The images read them from `containers/apt/80polycloud-snapshot`, which also fetches
  the snapshot over HTTP, since the base has no CA certificates (measured). A source's own `Snapshot:` line
  overrides `APT::Snapshot`, and `Snapshot: disable` uses the live archive, so `debian.sources` stays the only
  source (apt-get(8), sources.list(5); dev-images plan 3.3). apt reads an `apt.conf.d` file only when its name has
  no extension or `.conf`, holds only letters, digits, `-`, `_` and `.`, and doesn't start with `.`; it skips any
  other, at most with a notice (apt.conf(5), apt `fileutl.cc`).
- **VPNs:** a container on the default network doesn't reliably reach what the Mac routes through a VPN, the
  tailnet included, and a Tailscale exit node can break container egress until fixed by hand (#1307, #1519, #1881,
  #2529). Every upstream failing at once while the Mac is online is this, not an outage: stop and report
  (dev-images plan section 9 item 14).
