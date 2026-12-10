# Plan: dev-images

- **Owner:** bare-metal-engineer. **Consulted:** security-engineer, sre.
- **Design:** [foundations](../architecture/foundations.md), sections 2.1, 2.10, 2.12 item 7, 3.1, 3.6, 3.10, 3.11 and 6;
  decisions 0005, 0006, 0007 and 0010; `.work/dev-images/owner-decisions-1.md` and `owner-decisions-2.md`
  (both 2026-12-10).
- **Revised** in fix rounds 1 to 32 (rounds 25 and 27 from the coder's measured V0 results), with 4b (2026-12-10), for the plan reviewer's, the security engineer's and the
  SRE's findings and owner-decisions-2 items 1 to 13, with item 6's addendum on the orchestrator's `gh` scopes.
- **Facts checked** at the sources at the end, on 2026-12-10. The 7-day cutoff for every pin in this plan is
  **2026-12-03**: nothing released after that date is pinned.

## 1. Goal, requirement IDs, done when

**Goal:** The infra and go images (Containerfiles with pinned bases and OS packages, tool pins in containers/pins.yaml,
image tests), containers/images.lock, make targets to build images and to start and stop a dev container with the Apple
container CLI, make/terraform.mk for fmt, init without backend, validate and test in the infra container, and CI that
builds both architectures natively, signs and publishes to GHCR

**Requirement IDs:** REPO-4, REPO-7, CON-1, SEC-2

**Done when:**

- D1. both images build on the Mac for arm64 natively and for amd64 under Rosetta, from an empty build cache
- D2. every FROM is pinned by digest, every OS package by exact version, and every downloaded tool appears in
  containers/pins.yaml with version, release date and per-architecture checksum, and the build fails on a deliberately
  unpinned fixture under containers/testdata/
- D3. make dev-up starts polycloud-<id> whose inspected mounts are only the worktree and named cache volumes (no state,
  CLI configuration or keys), with CPU and memory limits, no ports beyond localhost, and no credential variables in its
  environment
- D4. in the infra image, terraform, tflint, aws (2.32.0 or later), az, gcloud, gh, kubectl, helm and talosctl report
  their pinned versions, and in the go image a sample module builds for both architectures
- D5. make terraform-test runs init without a backend and terraform test with mocked providers for a sample module in
  the infra container, with no credentials and no state
- D6. both workflows use only actions pinned by full commit SHA
- D7. after the owner pushes to GitHub, CI publishes a multi-arch index to GHCR with the workflow's GITHUB_TOKEN, and its
  signature, SBOM and provenance verify with cosign
- D8. a make target shows an anonymous pull of every image working after its first CI publish; as a safeguard, it pauses
  with the exact package-settings step (section 2.12 item 7) only if a package is still private

**Owner rule O1** (owner-decisions-1, which refines D3): nothing a dev container writes may reach anything the host runs,
except through git on the host. That covers `Makefile`, `GNUmakefile`, `makefile`, `make/`,
`tools/secret-scan/hooks/`, the worktree's `.git` file, `.devin/`, and files that don't exist yet. It is enforced by
mounts, not discipline, and proved by an inspection of the mounts and a write probe. Dev containers and image builds
use the Apple `container` CLI on the Mac, never colima.

**Owner decisions 2:**

- **2.1:** recipes may call `$(CONTAINER_CLI)` with any subcommand; every other `Makefile` rule stays. This is a
  **prerequisite, met:** the worktree's `Makefile` header already carries the merged `makefile-container-subcommands`
  change (checked 2026-12-10). It adds that a subcommand writing to the host outside named volumes (`cp`,
  `build --output`, `image save --output`) is reviewed like a mount. This package uses none of those, and 3.14
  extends the rule to flags: a recipe uses only the flags on 3.14's allowlist, and any other is reviewed like a
  mount.
- **2.2:** the repository is `andreibadescu/polycloud`, owned by a user account, public, default branch `main`. So the
  images are `ghcr.io/andreibadescu/polycloud-infra` and `ghcr.io/andreibadescu/polycloud-go`.
- **2.3:** the Mac is on a Tailscale tailnet when working on Polycloud, so the reach probe also covers tailnet
  addresses (`100.64.0.0/10`), and QA tests with Tailscale on. QA's probe showed the old opt-in network mode reaching
  them, so owner decision 2.12 removed it: the dev container never has a network (3.2 item 4).
- **2.12:** no interactive dev container ever gets a network. Network exists only in one-shot, pinned download steps
  in which no downloaded code runs, and later packages install dependencies that way (3.2 item 4, 3.14).
- **2.4:** the reach probe's targets (the home router, the homelab node's LAN address and the homelab's two tailnet
  addresses) are in owner-decisions-2 item 4, a local file. This plan and every committed file name them only by that
  reference, because the repository is public; QA's report under `.work/` may use them.
- **2.5:** no owner steps in QA. The probe's host-side controls (which port answers, that each target answers, that
  the homelab is up) are run by QA from the Mac with tools macOS ships, read-only. Since owner decision 2.12 the probe
  only proves that the dev container reaches no target. Any target it does reach fails V4.4 and goes to the owner
  through the orchestrator. An inconclusive target is listed in QA's handback and doesn't fail V4.4 while the
  no-network checks pass (owner decision 2.13).

**Paths this package may change:** `containers/**`, `make/containers.mk`, `make/terraform.mk`,
`.github/workflows/images.yml`, `.github/workflows/terraform.yml`. Nothing else.

**Coder stages.** The package is planned in full but codes in two stages in the same worktree, each fitting one fresh
coder context:

- **Stage 1, local:** everything under `containers/` except `scripts/check-public.sh`, `make/terraform.mk`, and
  `make/containers.mk` without `images-public` and `images-verify`. Verified by V0 to V7.
- **Stage 2, CI and publish:** both workflows, `scripts/check-public.sh`, `images-public` and `images-verify`. Verified
  by V8 and V9 locally and V10 after the owner pushes.

## 2. Inputs relied on

- **`repo-skeleton` and `makefile-container-subcommands` (merged):**
  - the `Makefile`: `ROOT`, `CONTAINER_CLI` (`container` on the Mac, `docker` only when `GITHUB_ACTIONS=true`), the
    fragment convention (repo-skeleton plan 3.3, rules 1 to 9, with owner decision 2.1's widening), the lexical rules,
    the cancelled built-in rules, `$(MAKEFILE_LIST): ;` right after the include, and the comment line above each image
    reference (tag and release date) that `pin-check` reads;
  - `.gitignore`: `.terraform/`, `/build/`, state, plans, CLI homes;
  - `.yamllint.yaml` (strict, 120 columns, `testdata/` ignored) and `make lint`/`lint.yml`, which every new YAML file
    and workflow must pass. actionlint 1.7.12 knows the GitHub-hosted labels that existed by March 2026 (repo-skeleton
    plan 3.12), which includes `ubuntu-24.04-arm`; V9.1 confirms it.
- **Design 2.1:** the Mac runs only git and signing, `make`, the Apple `container` CLI, colima with the Docker CLI, kind
  and talosctl. `make` targets call only those.
- **Design 2.10 and 3.10:** the two images and their contents; names `ghcr.io/<owner>/polycloud-<image>`; consumers pin
  the index digest from `containers/images.lock`; dev containers get only the worktree and named caches, CPU and memory
  limits, localhost ports only, no credentials. The deploy container uses the `infra` image with
  `TF_DATA_DIR=/run/tf/<instance>`, `init -lockfile=readonly`, and the provider cache in the container's own
  filesystem; `make tools-build` writes `build/bin/linux-<arch>/`.
- **Design 2.12 item 7:** the package-settings step, only if a package is still private [S34].
- **Design 3.1:** these paths are this package's; fixtures that break a convention go under `containers/testdata/`.
- **Design 3.6:** every stack and module has `tests/*.tftest.hcl` with mocked providers, run with no credentials and
  no state.
- **Design 3.11:** least-privilege `permissions`; only `images.yml` and `cleanup.yml` get `id-token: write`; actions
  pinned by full commit SHA; CI uses the same images, by digest, as the Mac; no plan or apply in CI.
- **Design section 6:** up to five packages run in parallel (step 6), which the memory budget in section 4 has to
  allow for.
- **0005:** dev containers run `init -backend=false`, `validate` and `test` with mocked providers. **0006:** the
  decision this package implements. **0007:** the `go` image builds the project tools, and credentials reach only code
  built without them. **0010:** the `infra` image is the deploy container's image and installs nothing at run time.
- **Section 6 consumers:** `address-plan`, `secret-scanning`, `pin-check`, `plan-check`, `cleanup-*`, `cost-report`,
  `session-lifecycle` and `lab-lifecycle` run in the `go` image; `naming-tags`, every `*-identity`, `*-account` and
  `github-settings` stack runs `terraform test` in the `infra` image; `cloud-credentials` builds the deploy container
  from `infra` and `tools-build` from `go`.

## 3. Approach

### 3.1 Files

| File | What |
|---|---|
| `containers/pins.yaml` | Every downloaded tool: version, release date, source, and per-architecture URL and SHA-256 (3.4) |
| `containers/keys/aws-cli.asc` | The AWS CLI team's public key, copied from AWS's install guide (3.4) |
| `containers/apt/80polycloud-snapshot` | The apt settings every apt command reads: the snapshot, `Valid-Until`, the HTTP override if needed (3.3) |
| `containers/images.lock` | The published index digests, in make syntax (3.10). Empty until the first CI publish |
| `containers/infra/Containerfile` | The `infra` image (3.3) |
| `containers/infra/packages-amd64.txt`, `packages-arm64.txt` | The full OS package manifest per architecture (3.6) |
| `containers/infra/tests/run.sh` | Image test: versions, user, manifest, `az` extensions off (3.6) |
| `containers/infra/tests/terraform-sample/` | `versions.tf`, `main.tf`, `tests/sample.tftest.hcl`, `.terraform.lock.hcl` (3.8) |
| `containers/go/Containerfile` | The `go` image (3.3) |
| `containers/go/packages-amd64.txt`, `packages-arm64.txt` | As for `infra` |
| `containers/go/tests/run.sh` | Image test: version, user, manifest, sample built for both architectures |
| `containers/go/tests/sample/` | `go.mod`, `main.go`, `main_test.go`, no dependencies |
| `containers/scripts/fetch.sh` | Build time: download one tool from `pins.yaml`, verify its SHA-256 and, where pinned, its signature (3.4). Mode 100755 |
| `containers/scripts/pin-gate.sh` | Before every build: refuse unpinned bases, image references, packages, tools and raw downloads (3.5) |
| `containers/scripts/cache-init.sh` | Copied into both images: creates the cache directories on a fresh volume (3.7). Mode 100755 |
| `containers/scripts/patch.sh` | Copy in, patch out: run a command on a copy and print a git patch (3.9) |
| `containers/scripts/terraform.sh` | Module discovery and fmt, init, validate, test, lock (3.8) |
| `containers/scripts/check-public.sh` | Stage 2: anonymous-pull check with the visibility pause (3.13) |
| `containers/testdata/<fixture>/` | Eight deliberately broken fixtures (3.5) |
| `containers/testdata/.editorconfig` | A `[loose-grammar/Containerfile]` section with `trim_trailing_whitespace = false`, so an editor keeps the trailing space one case needs; the closer file takes precedence over the root `.editorconfig` |
| `containers/testdata/pin-exceptions-empty-list.yaml`, `pin-exceptions-empty-key.yaml` | The two empty exceptions forms, `exceptions: []` and `exceptions:`, which the gate must accept (3.5, 3.7 `images-pin-test`); not fixtures |
| `make/containers.mk` | Image and dev-container targets (3.7) |
| `make/terraform.mk` | Terraform targets (3.8) |
| `.github/workflows/images.yml` | Stage 2: gate, native builds, tests, SBOMs, merge, sign, attest, publish (3.11) |
| `.github/workflows/terraform.yml` | Stage 2: `make terraform-check` in the `infra` image (3.12) |

No README, placeholder or other file outside these paths.

### 3.2 The isolation mechanism (O1)

**Decision: a read-only worktree, named volumes outside it, copy in and patch out for source changes with git's path
filter on the host, and no network unless a pinned tool needs it for its own verified download.**

1. Every container this package starts, and every dev container a later package starts, mounts the worktree
   **read-only at `/work`**. Nothing in the worktree, existing or not yet created, is writable through any mount. That
   covers every path O1 lists, `containers/images.lock` (which the host's make includes, 3.10) and any new top-level
   file. The read-only flag is enforced by the hypervisor's shared directory, not only by the guest's mount option, so
   root in the guest can't remount it (security review, "checked, no finding").
2. Writable storage is only:
   - **named volumes**, mounted at `/cache`, never under `/work`. They live in the container system's storage, not in
     any host path the host runs;
   - the container's own filesystem (`/tmp`, `$HOME`), gone with the container.
3. **Source changes** (formatting, lock files, package manifests, and later `go mod tidy` or generated files) are made
   on a copy inside the container and printed as a git patch on stdout (`patch.sh`, 3.9). Each patch target declares
   the only paths it may change. The host applies it with `git apply --include=<those paths>`, after checking that the
   filter drops nothing and that the patch changes no mode, symlink, rename or deletion (3.9). So git itself writes
   only those paths, whatever the container printed. Without `--unsafe-paths` git also refuses anything outside the
   working tree [S35], and it refuses `.git` (V6).
4. **Network.** Every container runs with `--network none` except where a pinned tool does its own verified download
   and no downloaded code runs: `terraform-init` and `terraform-lock-patch` (Terraform fetches providers and checks
   them against the lock file's hashes; it doesn't run them), `images-public` and `images-verify`. In image builds,
   only the download steps have the network (`apt-get update`, `apt-get install --download-only` and `fetch.sh`).
   They reach `snapshot.debian.org`, `deb.debian.org`, whose live indexes `update` also fetches but nothing resolves
   from (V0 (g)), and the pinned tool URLs. Every `RUN` that executes downloaded code, such as package installs and
   their maintainer scripts (`az`'s `dpkg -i` included), the AWS CLI
   installer, `gcloud` and `go`, runs with `RUN --network=none` (3.3). `validate`, `test`, image tests, the gate,
   `cache-init` and **`dev-up`, always,** have no network.
   - **No interactive dev container ever gets a network** (owner decision 2.12). QA showed that the default network
     reaches the home router, the homelab on the LAN and the tailnet, and services on the Mac, while untrusted
     package code may run in a dev container (SEC-9, CON-3). So `dev-up` always runs with `--network none`, and no
     variable or flag changes that. `container exec` works without a network [S2].
   - **How a later package installs dependencies:** in a one-shot, pinned download step, its own make target in the
     form of `terraform-init`, on the package's own volume `polycloud-<id>-<purpose>`, never the dev container's
     `-dev` volume (a volume attaches to one running container at a time, and the dev container holds `-dev` for its
     whole life). The target first deletes the fixed names that use that volume, then empties the download cache on
     it, as `terraform-init` empties its data directories, because offline code could have written there and, for
     example, Go doesn't re-verify its extracted module cache (3.14). Then a fixed-name container does only the
     verified download, for example `go mod download` with `GOPROXY` and `GOSUMDB`. No downloaded code runs there.
     The package's own offline runs on that volume, with `--network none` and fixed names, then build, test and run
     the code.
5. **Build output for the deploy container** is not this package's: `cloud-credentials`' `tools-build` must write
   `build/bin/linux-<arch>/` (design 3.10). Under this rule it may mount `<worktree>/build` writable as a **separate
   bind outside `/work`** (`build/` holds nothing the host runs and is gitignored). The `container` CLI refuses a bind
   whose source doesn't exist or isn't a directory [S4], so that package must create `build/` first, or build into a
   named volume and copy out with `container cp`, which owner decision 2.1 reviews like a mount. 3.14 adds the rules
   for builds whose output runs with credentials.

**Why not a read-only worktree with writable build subtrees under it:** nested mounts aren't dependable in the
`container` CLI. Mount-over-mount layering is an open request (#1890), and a file mounted inside a directory mount
replaces the parent share (#2148, reproduced on 1.2.2) [S5]. A writable subtree under a read-only `/work` would also
need its mount point to exist on the host first. Nothing in this design nests.

**Why not a writable worktree with read-only overlays:** files that don't exist yet, such as a new `GNUmakefile`,
can't be overlaid, and single-file binds aren't supported [S4].

Evidence the CLI supports this: read-only binds (`--volume <src>:<dst>:ro`, `--mount ...,readonly`) [S2][S7], named
volumes and tmpfs [S3], `--network none` [S2]; V0 confirms each on 1.7.1 before any code is written. If V0 finds one
missing, the coder stops and reports.

### 3.3 Images

Both images:

- **Base:** `docker.io/library/debian:trixie-20261123-slim` (Debian 13.8), pinned by its index digest (section 4),
  with the comment line `# docker.io/library/debian:trixie-20261123-slim released 2026-11-23` directly above each
  `FROM`. The date is the image's `created`, by section 4's rule, not its Docker Hub push date. Official Docker
  library image, multi-arch, minimal [S9].
- **Every line fits one of 3.5's exact forms** (owner decision 2.9). Each instruction is one physical line, with no
  continuation, so a long `apt-get install` stays on one line. Comments have no `=`, so there is no parser
  directive and the builder's built-in frontend is used. Every networked `RUN` is byte-identical to one of 3.5's
  six templates.
- **Two stages.** A `download` stage installs `ca-certificates`, `curl` and `unzip`, fetches every tool with
  template 6 (`fetch.sh <tool> /out/<tool>`) and unpacks it from `/out/`. The final stage starts again from the
  same base and copies only the results. `curl` and `unzip` never reach the final image. Every `--from=` names the
  earlier `download` stage, never an image (3.5 allows nothing else).
- **Downloaded code runs offline.** A `RUN` with the builder's network is one of 3.5's templates: the apt update and
  download lines, `rm -f /etc/apt/apt.conf.d/docker-clean` (below) and `fetch.sh`. None of them runs downloaded
  code, and the gate enforces it (3.5, `network-run`). Everything else, including `apt-get
  install --no-download` and `dpkg -i` of the `az` `.deb` (which run the packages' maintainer scripts, `az`'s
  included), unpacking, the AWS CLI
  installer, `gcloud config set --installation` and `go telemetry off`, is a `RUN --network=none` [S40]. So a
  compromised package or installer has no network at build time, the same rule as `validate` and `test` (3.8).
  - **Order:** an offline step that runs downloaded code could leave something a later networked `RUN` executes (an
    apt hook, or a replacement `curl`, `rm` or `apt-get` earlier on the `PATH`). So in each stage, no networked `RUN`
    comes after a `COPY --from=` or after a `RUN --network=none` that holds anything other than `apt-get install
    --no-download` of versioned snapshot packages with no local `.deb` (Debian's signed packages, trusted like the
    base). In the download stage: the apt download, the offline install of `ca-certificates`, `curl` and `unzip`,
    then every `fetch.sh`, and only then the unpacking and installer steps. In the final stage: the networked apt
    steps first, then the offline install of the pinned packages (for `infra`, `az`'s dependencies included), then
    `dpkg -i` of the verified `az` `.deb` through the bind mount `M_AZ`, and every `COPY --from=`. The gate doesn't check this order; V1.3 does, by reading.
  - In the final stage, the download `RUN` and the install `RUN` share `--mount=type=cache` mounts for
    `/var/lib/apt/lists` and `/var/cache/apt` (with Debian's `docker-clean` apt hook removed first, as it deletes the
    downloaded archives), so neither the lists nor the archives land in a layer. The download stage isn't shipped,
    so it needs no cache mount.
  - **One cache per architecture:** a cache mount's default `id` is its target path, so the two platforms of the Mac's
    two-architecture build would share one cache at the same time, contend for apt's lock, and delete each other's
    list files at `apt-get update` [S51]. Each mount therefore has `id=apt-lists-$TARGETARCH` or
    `id=apt-cache-$TARGETARCH` and `sharing=locked`, with `ARG TARGETARCH` in the final stage. Nothing removes the
    lists afterwards, since they are on that architecture's mount, not in a layer. These are 3.5's exact mount
    forms `M_LISTS` and `M_CACHE`. CI builds one architecture per runner and is unaffected.
  - If V0 (i) shows the `container` builder ignores `--network=none`, the coder stops and reports; the fallback is to
    correct 3.2 item 4 and section 8 to say that checksum-verified vendor code runs during builds with the network.
- **APT from a frozen snapshot,** `20261123T000000Z`, the timestamp the base image was built from (debuerreotype
  epoch 1795392000). The stock sources default to `Snapshot: enable` [S10], so apt resolves packages from
  `snapshot.debian.org` for both `debian` and `debian-security` (`update` also fetches the live indexes, below). Why: Debian keeps only the current version of a package in stable and security,
  so exact pins would break at the next update. In the snapshot every pinned version stays installable, and
  dependencies resolve to the same versions every time. **The timestamp is a dated pin:** it is the release date of
  every OS package, dependencies included, so the gate's `age` rule reads it from the settings file below (3.5).
  `debian.sources` is the only apt source (V1.3), and apt takes every package from the snapshot, which V0 (g)
  measured and V2.5 checks in every build log.
  - **Every apt command in both stages uses the same settings,** because apt names its list files after the source
    URI the snapshot settings produce, so an `install` or `apt-cache policy` without them would look for lists that
    don't exist [S10]. So each stage `COPY`s the committed `containers/apt/80polycloud-snapshot` to
    `/etc/apt/apt.conf.d/` before its first apt command, and `update`, `install --download-only`,
    `install --no-download` and `apt-cache policy` all read it. It sets these and nothing else, each line in this
    exact form, because the gate reads it strictly (3.5):
    - `APT::Snapshot "20261123T000000Z";`
    - `Acquire::Check-Valid-Until "false";`, because an old snapshot's `Release` files are past their `Valid-Until`
      by design. apt still verifies their signatures;
    - three snapshot URI overrides, so apt fetches the snapshot over HTTP, since the base has no CA certificates
      [S10]. V0 (g) measured that the two `Label` lines alone fail on a fresh image: before any `Release` file
      exists, apt uses the per-host setting, whose default is HTTPS. Exactly:
      - `Acquire::Snapshots::URI::Host::deb.debian.org "http://snapshot.debian.org/archive/@PATH@/@SNAPSHOTID@/";`
      - `Acquire::Snapshots::URI::Override::Label::Debian "http://snapshot.debian.org/archive/debian/@SNAPSHOTID@/";`
      - `Acquire::Snapshots::URI::Override::Label::Debian-Security
        "http://snapshot.debian.org/archive/debian-security/@SNAPSHOTID@/";` (one line in the file)

      Integrity comes from the signed `Release` files, not TLS. The values are what tie each source to
      snapshot.debian.org, so the gate accepts these three lines only with exactly these values (3.5).
  - **`update` also reads the live archive's indexes.** V0 (g) measured that `apt-get update` also downloads the
    live indexes from `deb.debian.org`, the base's own source, but that packages resolve only from the snapshot. So
    the networked apt steps reach both `snapshot.debian.org` and `deb.debian.org`. With `--error-on=any`, an outage
    of either fails the step. The live indexes choose nothing: V0 (g) measured, and V2.5 checks in each build log,
    that every package is downloaded from the snapshot, whose date is the one `age` checks.
  - The final stage's last apt `RUN` (offline) deletes that file, so the shipped image keeps no apt setting that
    skips `Valid-Until`.
  - `--no-install-recommends`, `DEBIAN_FRONTEND=noninteractive` as a build `ARG` only. `--download-only` and
    `--no-download` take the same package list [S45].
  - apt retries failed downloads 3 times by default [S38]. Every `apt-get update` passes `--error-on=any`, because
    without it a failed index download only prints a warning and exits 0, and later steps then fail as if a pin
    were wrong [S70].
- **OS packages:** every package named in an `apt-get install` carries `=<exact version>`, taken from that snapshot
  (section 4, measured in V0). The full installed set, dependencies included, is the committed manifest (3.6). With
  `D` = `ca-certificates=20250419+deb13u1 curl=8.14.1-2+deb13u7 unzip=6.0-29+deb13u1`, `A` = `az`'s seven pinned
  dependencies from section 4, `I` and the mounts as in 3.5, the apt lines are exactly:
  - download stage: template 1; `RUN I D` (template 2); then `RUN --network=none apt-get install --no-download -q -y
    --no-install-recommends D`;
  - `go` final stage: template 3; template 4; `RUN M_LISTS M_CACHE I ca-certificates=20250419+deb13u1` (template 5);
    then `RUN --network=none M_LISTS M_CACHE apt-get install --no-download -q -y --no-install-recommends
    ca-certificates=20250419+deb13u1 && rm -f /etc/apt/apt.conf.d/80polycloud-snapshot`;
  - `infra` final stage: the same, with `ca-certificates=20250419+deb13u1 A` in both the template 5 line and the
    offline install, followed by `RUN --network=none M_AZ dpkg -i /tmp/azure-cli.deb`.

  Each is one physical line in the Containerfile (3.5).
- **User:** `polycloud`, uid and gid `10001`, home `/home/polycloud`, shell `/bin/bash`; `USER 10001:10001`. No sudo.
- **Cache directories:** `/cache`, `/cache/terraform`, `/cache/terraform/plugins`, `/cache/terraform/data`,
  `/cache/go`, `/cache/go/mod` and `/cache/go/build`. **Every one of them, from `/cache` down to each leaf, is owned by
  10001**, both in the image (so the deploy container, which mounts no volume, and one-shot runs without a volume
  work) and after `cache-init` on a fresh volume (3.7). `cache-init.sh` is copied to
  `/usr/local/libexec/polycloud/cache-init` (root-owned, mode 0755).
- **No ENTRYPOINT**; `CMD ["bash"]`. `WORKDIR /work`.
- **Labels:** `org.opencontainers.image.source=https://github.com/andreibadescu/polycloud` and a one-line
  `org.opencontainers.image.description`.
- **Environment:** `LANG=C.UTF-8` and the variables below. No credential, token, profile or config-path variable.

**`infra`:**

- Tools in `/usr/local/bin`: `terraform`, `tflint`, `gh`, `kubectl`, `helm`, `talosctl`; `aws` through its installer
  (`--install-dir /usr/local/aws-cli --bin-dir /usr/local/bin`, run in the download stage, both directories copied);
  `gcloud` unpacked at `/opt/google-cloud-sdk` with its bundled Python [S15].
- `az`: Microsoft's **bookworm** `.deb` for 2.94.0, installed in the final stage in two offline steps. First its
  dependencies, each listed from the `.deb`'s `Depends` (V0 (h)) and pinned from the snapshot, go through template 5
  and the offline `apt-get install --no-download`. Then the `.deb` itself is installed with `dpkg -i`, because apt
  3.0.4 refuses a local `.deb` with `--no-download` (V0 (h), measured). `dpkg` fetches nothing, and it fails if a
  dependency is missing. Microsoft
  publishes no trixie package and its apt repository key is rejected by Debian 13's verifier, but the `.deb` is fetched
  by URL and checked against `pins.yaml`, so the repository signature isn't used. Microsoft's own installer maps trixie
  to bookworm (#32069, #32731) [S14]. The `.deb`, fetched to `/out/azure-cli`, reaches the final stage only through
  3.5's bind mount `M_AZ` at `/tmp/azure-cli.deb`, on the offline line `RUN --network=none M_AZ dpkg -i
  /tmp/azure-cli.deb`, so it adds no layer and 3.3's order holds. If V0 (i) shows the builder lacks bind-from
  mounts, the coder stops and reports, as the V0 stop list says.
- **No `az` extensions at run time,** because this is the deploy container's image (0010):
  `AZURE_EXTENSION_USE_DYNAMIC_INSTALL=no` turns off the dynamic install that otherwise offers to install an extension
  when a command needs one, and `AZURE_EXTENSION_DIR=/usr/local/lib/azure-cli-extensions`, an empty root-owned
  directory, makes an explicit `az extension add` fail too [S36]. An extension a later package needs is added to the
  image, pinned.
- `gcloud` installation properties, set at build time with `gcloud config set --installation`:
  `component_manager/disable_update_check true` and `core/disable_usage_reporting true`. No user configuration.
  `/opt/google-cloud-sdk` is root-owned, so no component can be installed at run time.
- `ENV` (one variable per line, `PATH` written out in full, 3.5): `PATH` adds `/opt/google-cloud-sdk/bin`; `TF_PLUGIN_CACHE_DIR=/cache/terraform/plugins`;
  `CHECKPOINT_DISABLE=1`; `AZURE_CORE_COLLECT_TELEMETRY=false`; the two `AZURE_EXTENSION_*` above;
  `GH_NO_UPDATE_NOTIFIER=1`; `AWS_PAGER=` (empty, as there's no pager in the image).

**`go`:**

- Go unpacked at `/usr/local/go`.
- `ENV`: `PATH` adds `/usr/local/go/bin`; `GOTOOLCHAIN=local` (Go never downloads another toolchain);
  `GOPROXY=https://proxy.golang.org` (no `direct`, so no VCS fetches and no git needed); `GOSUMDB=sum.golang.org`;
  `GOFLAGS=-buildvcs=false` (the worktree's `.git` points at a host path that doesn't exist in the container);
  `CGO_ENABLED=0`; `GOMODCACHE=/cache/go/mod`; `GOCACHE=/cache/go/build`.
- `go telemetry off` is run as the image user at build time.

### 3.4 `pins.yaml` and `fetch.sh`

**Layout,** fixed so that `fetch.sh` and `pin-gate.sh` can read it with POSIX `sh` and `awk`, and fail closed on
anything else: two-space indents, no quotes, no flow style, keys in this order, every line within 120 columns
(yamllint).

```yaml
tools:
  terraform:
    image: infra
    version: 1.17.3
    released: 2026-12-02
    source: https://github.com/hashicorp/terraform/releases/tag/v1.17.3
    amd64:
      url: https://releases.hashicorp.com/terraform/1.17.3/terraform_1.17.3_linux_amd64.zip
      sha256: <64 lowercase hex>
      checksum_source: https://releases.hashicorp.com/terraform/1.17.3/terraform_1.17.3_SHA256SUMS
```

`arm64` follows `amd64` with the same keys. `checksum_source` is where the publisher states that file's checksum,
as section 4 names it for each tool (for `gcloud`, Google's storage object record of its MD5 and size).
Every `url` and `signature_url`, the files `fetch.sh` downloads, is `https://` and contains the version. A
`checksum_source` only has to be `https://`, since some sources, such as Microsoft's `Packages` index and Go's JSON
list, serve every version at one URL. Section 4 lists the ten tools and their URLs.

**Signed tools.** The AWS CLI publishes no checksum, only a PGP signature, so its authenticity is checked **in every
build**, not once by the coder:

- its entry adds, after `source`, `pgp_key: keys/aws-cli.asc` and `pgp_fingerprint: <40 hex>`, and under each
  architecture `signature_url` (the archive URL plus `.sig`) and `signature_sha256`;
- `containers/keys/aws-cli.asc` is the public key from the "verify the integrity and authenticity" section of AWS's
  install guide, and `pgp_fingerprint` the fingerprint the guide prints for it [S13];
- `checksum_source` for the AWS CLI is its `.sig` URL.

**How the coder records a checksum:** inside a container, never on the host, from the `checksum_source` that
section 4 names for each tool, so every value can be re-checked there and none rests on memory. For the AWS CLI, the
SHA-256 is recorded after the signature verifies. For `az`, it is the one in the bookworm `Packages` index for that
architecture. For `gcloud`, whose published SHA-256 values belong to another archive (section 4), the coder
downloads each archive over HTTPS from `dl.google.com` and sends a `HEAD` to its exact `checksum_source` (section 4).
It decodes the `x-goog-hash: md5=` value from base64 to hex and compares it with `md5sum`, compares
`x-goog-stored-content-length` with the file's size in bytes, checks that the SHA-256 it measures equals the value
Homebrew's `gcloud-cli` cask records at commit `0e8433d9d5a0fd5fdf1670ec0bcb9c7518b84bcf` (`x86_64_linux` and
`arm64_linux`, [S15]), never at `main`, and then writes that SHA-256. This is the standing method for every `gcloud`
pin and bump (owner decision 2.11): a bump cites the cask at the commit that brought in its version, after
confirming anonymously that the commit is on homebrew-cask's `main` (the commits list for `sha=main` and the cask's
path includes it), not only in a fork.

**`fetch.sh <tool> <output file>`**, copied with `pins.yaml` and `keys/` into `/usr/local/libexec/polycloud/` in
the download stage only, by 3.5's `COPY` lines 2 to 4 (the pins file is always the one the gate checked), and
always called as 3.5's template 6, with the output file `/out/<tool>`. Template 6 runs
it directly and `COPY` keeps the mode it has in the build context, so it is committed with mode 100755 (as is
`cache-init.sh`, run directly too; V1.3). It creates its output file's directory (`mkdir -p /out`) before
downloading, since no offline step may come before the fetches (3.3). It runs with
`set -eu` and **leaves no output file after any failure**: it downloads to `<output file>.part` with curl's
`--remove-on-error` (curl 7.83.0 and later; trixie's is 8.x [S70]), and renames that to the output path only after
every check below has passed. So a download that fails after its last retry can't leave a partial, unchecked file
in the layer.

- picks the architecture with `dpkg --print-architecture` (`amd64` or `arm64`; anything else fails);
- fails if the tool, the version, the date, the URL, a 64-hex checksum or, for a signed tool, any signature field is
  missing;
- downloads with `curl --fail --location --proto =https --proto-redir =https --tlsv1.2 --connect-timeout 20
  --speed-limit 10240 --speed-time 60 --retry 5 --retry-all-errors --retry-delay 5 --retry-max-time 600
  --remove-on-error`. A stalled
  transfer (under 10 KB/s for a minute) or a reset is retried, and a bad source fails within about ten minutes instead
  of hanging the build [S39];
- checks the `.part` file with `sha256sum -c`; on a mismatch it deletes it and prints
  `fetch.sh: checksum mismatch: <tool> <arch>` with both sums, then fails;
- for a signed tool, downloads the signature the same way, checks its `signature_sha256`, then runs
  `sqv --keyring <pgp_key> <signature> <file>` and requires the signer fingerprint `sqv` prints to equal
  `pgp_fingerprint`. It prints `fetch.sh: signature ok: <tool> <arch> <fingerprint>` or
  `fetch.sh: signature check failed: <tool> <arch>` and fails. `sqv` is the verifier Debian 13's apt uses, so it is
  in the base, as V0 (m) measured, so the download stage doesn't install it.

### 3.5 Pin gate and fixtures

**`pin-gate.sh <Containerfile> <pins file> <exceptions file>`** runs before every build, in a container from the
base image digest (no network, user 65534, worktree read-only). **It matches lines exactly and parses nothing**
(owner decision 2.9). Mirroring BuildKit's and the shell's parsers can't be made complete, so every physical line
must be one of the forms below, byte for byte. The only variable parts are tokens from a closed character set. The
gate checks each line on its own, reports each violation as `file:line: rule: detail`, and exits non-zero if there
is any. On success it prints `pin-gate: ok: <Containerfile>`.

**Bytes and lines.** Only printable ASCII and the space, so no tab, CR or byte-order mark. No line ends in a space.
**No line ends in `\`**, with or without trailing whitespace, so every instruction is one physical line and nothing
is ever joined. A line is empty, a comment, or one instruction.

**Tokens,** the only variable parts. None holds a quote, `\`, `$`, `#`, `;`, `|`, `&` or whitespace.

| Token | Exactly |
|---|---|
| `<pkg>=<ver>` | `<pkg>` is `[a-z0-9][a-z0-9.+-]*` and `<ver>` is `[a-z0-9.+:~-]+`, both non-empty (so `=no` and `-o...` fail) |
| `<tool>` | `[a-z0-9][a-z0-9-]*`, naming an entry in the pins file |
| `<image>` | `[a-z0-9][a-z0-9./-]*`, then `@sha256:` and 64 lowercase hex |
| `<stage>` | `[a-z]+` |
| `<path>` | `[A-Za-z0-9._/-]+`, absolute, never containing `..` (only `WORKDIR` uses it) |
| `<NAME>=<value>` | `<NAME>` is `[A-Z][A-Z0-9_]*` and not `APT_CONFIG`; `<value>` is `[A-Za-z0-9._/:=+-]*` |

**Line forms.** Anything that isn't one of them fails `grammar`: another instruction (`ADD`, `SHELL`, `ONBUILD`,
...), a lowercase or indented one, extra spaces, or flags in another order or case. No template is in JSON form, so
a networked JSON-form `RUN` fails `network-run`.

| Line | Exactly | Rule |
|---|---|---|
| empty | nothing | |
| comment | `#` alone, or `# ` then text with no `=`, so no parser directive can be written in any form | `grammar` |
| `FROM` | `FROM <image>` or `FROM <image> AS <stage>`, with `# <image name>:<tag> released <YYYY-MM-DD>` on the line directly above | `from-digest` |
| `ARG` | `ARG TARGETARCH` or `ARG DEBIAN_FRONTEND=noninteractive` | `grammar` |
| `ENV` | `ENV <NAME>=<value>`, one per line; `PATH` is written out in full, since `$` isn't allowed | `grammar` |
| `LABEL` | `LABEL <key>="<text>"`, with `<key>` `[a-z0-9.]+` and `<text>` holding no `"`, `\` or `$` | `grammar` |
| `USER`, `WORKDIR`, `CMD` | `USER <digits>:<digits>`, `WORKDIR <path>`, `CMD ["bash"]` | `grammar` |
| `COPY` | byte-identical to one of the `COPY` lines below (owner decision 2.10). There are no rules on where a `COPY` may write, so no spelling of a path (`//`, `/./`) and no parent directory can get round the list | `grammar` |
| networked `RUN` | a `RUN` whose first word isn't exactly `--network=none` is networked, and must be byte-identical to one of the templates below | `network-run` |
| offline `RUN` | `RUN --network=none`, then zero or more of the mount forms below, each once and each after a single space, then a single space and the command. The command's first character is neither `-` nor a space, so BuildKit can't read any further word as a flag; quotes and `\` don't help, because the first character is checked as written. The command then passes the offline checks | `grammar` |

**`COPY` lines,** the complete list: the lines the two images need, and one line only a fixture uses. `<P>` is the
gate's own pins-file argument, relative to `/work/containers`: `pins.yaml` for the real images, and
`testdata/<fixture>/pins.yaml` for a fixture. So the build fetches with exactly the pins file the gate checked, and
template 6 runs exactly the committed `fetch.sh`.

1. `COPY apt/80polycloud-snapshot /etc/apt/apt.conf.d/80polycloud-snapshot` (both stages of both images)
2. `COPY scripts/fetch.sh /usr/local/libexec/polycloud/fetch.sh` (download stages)
3. `COPY <P> /usr/local/libexec/polycloud/pins.yaml` (download stages)
4. `COPY keys /usr/local/libexec/polycloud/keys` (download stages)
5. `COPY scripts/cache-init.sh /usr/local/libexec/polycloud/cache-init` (final stages)
6. `COPY --from=download /usr/local/bin /usr/local/bin` (`infra`: the six tools, and `aws` and `aws_completer`
   from the AWS CLI installer)
7. `COPY --from=download /usr/local/aws-cli /usr/local/aws-cli` (`infra`)
8. `COPY --from=download /opt/google-cloud-sdk /opt/google-cloud-sdk` (`infra`)
9. `COPY --from=download /usr/local/go /usr/local/go` (`go`)
10. `COPY testdata/young-pin/80polycloud-snapshot /etc/apt/apt.conf.d/80polycloud-snapshot` (only `young-pin`; its
    2099 snapshot fails `age` wherever it is used)

`age` reads the snapshot from the settings file that line 1 or line 10 names.

**Mount forms,** with lowercase keys in this order:

- `M_LISTS` = `--mount=type=cache,id=apt-lists-$TARGETARCH,target=/var/lib/apt/lists,sharing=locked`
- `M_CACHE` = `--mount=type=cache,id=apt-cache-$TARGETARCH,target=/var/cache/apt,sharing=locked`
- `M_AZ` = `--mount=type=bind,from=download,source=/out/azure-cli,target=/tmp/azure-cli.deb`

**Networked templates,** the complete list. `F` stands for `/usr/local/libexec/polycloud/fetch.sh`, and `I` for
`apt-get install --download-only -q -y --no-install-recommends`. `<pkg>=<ver>...` is one or more tokens, separated by
single spaces:

1. `RUN apt-get update -q --error-on=any`
2. `RUN I <pkg>=<ver>...`
3. `RUN rm -f /etc/apt/apt.conf.d/docker-clean`
4. `RUN M_LISTS M_CACHE apt-get update -q --error-on=any`
5. `RUN M_LISTS M_CACHE I <pkg>=<ver>...`
6. `RUN F <tool> /out/<tool>`

None of them runs downloaded code. `--error-on=any` makes a failed index download fail the step instead of exiting 0
with a warning [S70]. No template handles the `az` `.deb`: its pinned dependencies come through template 5, and the
`.deb` itself is installed offline with `dpkg -i` (3.3; V0 (h) measured that apt 3.0.4 refuses a local `.deb` with
`--no-download`).

**Offline checks,** on the command after an offline `RUN`'s flags. These are the only checks offline lines need:

- `raw-download`: a space-separated word of the command is `curl` or `wget`, or ends in `/curl` or `/wget`. A
  `<pkg>=<ver>` token such as `curl=<v>` isn't such a word, so the download stage's offline install of `curl` passes.
  Downloads go through template 6 only.
- `apt-version`: an `apt-get` in it isn't `apt-get install --no-download -q -y --no-install-recommends`, followed
  only by `<pkg>=<ver>` tokens up to the next ` && ` or the end; or a space-separated word of the command is `dpkg`
  or ends in `/dpkg`, and the text from that word up to the next ` && ` or the end isn't exactly
  `dpkg -i /tmp/azure-cli.deb`, the verified `.deb` that `M_AZ` mounts. So `/usr/bin/dpkg ...`, extra arguments or
  another `.deb` fail.
- `grammar`: it starts with `[` (JSON form), holds `;`, `||` or `<<`, or names `/etc/apt` other than in
  `rm -f /etc/apt/apt.conf.d/80polycloud-snapshot`.

**Order within a stage,** checked line by line, since every line now has an exact form. A stage runs from its
`FROM` to the next one:

- `grammar`: a line holding `M_AZ`, or one of `COPY` lines 6 to 9, fails unless an earlier line is
  `FROM <image> AS download`. Otherwise BuildKit would read `download` as an image name [S40].
- `tool-pin`: a template 6 fails unless its stage has already copied `fetch.sh`, the pins file and `keys` with
  `COPY` lines 2 to 4.
- `age`: an apt line fails unless it comes after that stage's `COPY` line 1 or 10,
  and after no line that deletes that file (a line may install and then delete it). The apt lines are templates 1,
  2, 4 and 5, and every offline `apt-get`. Without that `COPY`, `APT::Snapshot` is unset in the stage, and apt
  reads the live archive, whose dates nothing checks [S10].

**One violation per line:** the gate reports at most one violation for each line, from the first check it fails, so
the counts below are exact.

**Why these forms** (the rules of earlier rounds that they replace, each in one line):

- No continuations: BuildKit joins lines with no separator, keeps the next line's indent and skips comment lines
  inside a continuation, so a gate that joins differently can be steered [S69].
- No `=` in comments: `# syntax=` in any spelling, `escape` and `check` are parser directives. `#!` and `//` lines
  fail as non-forms.
- Exact case and column 1: BuildKit accepts lowercase and indented instructions.
- No `;` or `||`: `sh -c` returns only the last command's status, which would hide a failed download.
- No other apt option on a networked line: `-o`, `-c`, `-S`, `--snapshot` and `-t` override the settings file, so
  they could pick a younger snapshot, add a source, run a command (`APT::Update::Pre-Invoke`) or undo
  `--download-only` [S68].
- No quotes, `\`, `$` or `#` in a token: the shell removes or expands them before apt sees the word, as in
  `'-oAPT::Get::Download-Only=false'` or `1$IFS-o...`, and `#` starts a shell comment.
- Fixed flags and mounts: BuildKit reads `--` words in any order after the keyword, mount keys in any case, and
  `COPY --link --from=<image>`, and it pulls any image those name [S40][S71].
- An exact `COPY` list instead of rules on destinations: a destination can be spelled many ways (`//`, `/./`), and
  a directory copied to a parent (`COPY rootfs /`) drops files into the restricted places (owner decision 2.10).
- No `ADD`: BuildKit's lexer can assemble a URL out of quoted pieces.

| Rule | Fails when |
|---|---|
| `from-digest` | a `FROM` line isn't one of its two forms, or the line above it isn't its comment line. `COPY --from=` appears only in the four exact `COPY` lines from `download`, the mounts are fixed, `M_AZ` and those lines need an earlier `download` stage, and an offline command can't start with `-`, so `FROM` is the only place an image can be named |
| `grammar` | a byte, a line ending, a comment or a non-`RUN` line isn't one of the forms above; an offline `RUN`'s flags aren't `--network=none` and the mount forms, or its command starts with `-` or a space; its command fails the `grammar` offline check; a `COPY` isn't one of the ten exact lines; or `M_AZ` or `COPY` lines 6 to 9 come before a `download` stage |
| `network-run` | a networked `RUN` isn't byte-identical to one of the six templates. So a networked `pip install`, `npm install`, `go install`, `git clone`, a plain `apt-get install` (which runs maintainer scripts), any other apt option or a new apt source is refused (3.3), in this package's images and in every later image that reuses the gate |
| `apt-version` | the offline check above |
| `tool-pin` | a template 6 comes before `COPY` lines 2 to 4 in its stage (above); template 6's `<tool>` has no complete entry (3.4) in the pins file, a signed entry lacks a signature field or its `pgp_key` file is missing under `containers/`; for `containers/infra` and `containers/go`, also when an entry with that `image:` is never fetched |
| `raw-download` | the offline check above |
| `age` | a `released` date in the pins file, or in an image comment line, or the date of the `APT::Snapshot "<YYYYMMDD>T<hhmmss>Z"` timestamp in the settings file that `COPY` line 1 or 10 names (read from the context, `/work/containers`; every OS package's release date, 3.3), is less than 7 days before the run's UTC date, or after it: a date in the future counts as too young. The one exception is a pin listed in the exceptions file (below). Also an apt line out of order in its stage (above), which no exception exempts |

With `--expect <rule> <violations> <exceptions>`, it exits 0 only if every violation it finds is that rule, there
are exactly `<violations>` of them, and it printed exactly `<exceptions>` exception lines. `images-pin-test` passes
each fixture's numbers from the table below as fixed values in its recipe. So CI's `pins` job checks every case of
every fixture on each change, not just one of them, and an edit to the gate that loosens any case turns `pins` red.

**The settings file is read strictly,** as `pins.yaml` is (3.4), because apt's own syntax is looser than a text
match: names match regardless of case, and apt accepts `{ }` scopes and `//`, `#` and `/* */` comments. So a later
`apt::snapshot "<younger>";` line would win over the one the gate dates [S68]. The file the Containerfile copies to
`/etc/apt/apt.conf.d/80polycloud-snapshot` may hold only the lines 3.3 names, each in its exact form and on its own
line:
`APT::Snapshot "<YYYYMMDD>T<hhmmss>Z";` exactly once, `Acquire::Check-Valid-Until "false";`, and the three snapshot
URI overrides with exactly 3.3's values (V0 (g) measured that they are needed), since any other URI would point apt at
another host and bypass the snapshot's date. Anything else fails `age`, naming the file and line.

**The critical-fix exception (REPO-4, decision 0006).** Exceptions to the 7-day rule live in
`contracts/pin-exceptions.yaml`. The later `pin-check` package owns that file and creates it; this package doesn't
create it, but defines the layout its gate reads (owner decision 2.8).

- **Which file:** the third argument. For the real images it is `/work/contracts/pin-exceptions.yaml`, read-only like
  the rest of the worktree. For a fixture it is the fixture's own file, so no fixture depends on the real one.
- **If the file doesn't exist,** nothing is exempt. If it exists, the gate reads it under the same layout rules as
  `pins.yaml` (3.4), and anything else fails the gate:

  ```yaml
  exceptions:
    - pin: docker.io/library/debian@sha256:<64 hex>
      advisory: https://<the critical advisory>
  ```

- **The empty form,** with no exceptions, must be accepted: a file whose only line is `exceptions: []` (the form
  `pin-check` writes). A lone `exceptions:` line is accepted as the same. `[]` there is the only flow style the
  reader accepts; any other form fails the gate. `images-pin-test` runs the gate on both forms (3.7).
- **What it exempts:** a date that is too young passes `age` only if an entry matches it exactly. `pin` is
  `<tool>@<version>` for a `pins.yaml` entry, `<image>@sha256:<64 hex>` for the reference under an image comment
  line, or `apt-snapshot@<YYYYMMDD>T<hhmmss>Z` for an `APT::Snapshot` timestamp, and `advisory` must be an `https://`
  URL. The gate then prints `pin-gate: age exception: <pin> <advisory>`.
  An entry exempts only `age`; every other rule still applies.
- **Other pin kinds:** the file also holds `pin-check`'s exceptions for the kinds the gate doesn't read (actions, Go
  modules, Terraform and providers). `pin-check` defines their `pin` forms within this layout. The gate ignores an
  entry whose `pin` isn't one of its three forms, or matches no pin it reads. Such an entry must still meet the layout
  rules: `pin` is one token with no spaces or quotes, and `advisory` is an `https://` URL.
- **Keeping the two checks in step:** `pin-check` creates the file in this layout, the empty form included, and keeps
  it, so the gate and `pin-check` accept the same exceptions (3.14, section 9 item 7). It doesn't edit
  `containers/scripts/pin-gate.sh`, which stays in this package's paths. If the layout ever has to change, that is a
  separate package that owns both files (owner decision 2.8).

**Fixtures,** under `containers/testdata/`, each breaking one rule, everything else pinned like the real images and
written in the exact forms (each one `COPY`s its settings file before any apt line, unless a case breaks that).
They prove the exact-match rule: a template with one changed byte fails, a continuation fails, and a quoted or `$`
token fails. The last column is what `images-pin-test` passes to `--expect`.

| Fixture | What it breaks | Fails at | `--expect` |
|---|---|---|---|
| `unpinned-base` | `FROM docker.io/library/debian:trixie-slim`, a tag only | gate, `from-digest` | `from-digest 1 0` |
| `loose-grammar` | one stage, not named `download`, with seventeen cases that fit no form. Six are `COPY` lines outside the list: another pins file, `COPY testdata/young-pin/pins.yaml /usr/local/libexec/polycloud/pins.yaml`; another script, `COPY scripts/patch.sh /usr/local/libexec/polycloud/fetch.sh`; the right line spelled with `//`, `COPY scripts/fetch.sh /usr/local/libexec//polycloud/fetch.sh`; with `/./`, `COPY scripts/fetch.sh /usr/local/./libexec/polycloud/fetch.sh`; a directory copied to a parent, `COPY testdata/loose-grammar /usr/local/libexec`; and line 9, `COPY --from=download /usr/local/go /usr/local/go`, with no `download` stage. The other eleven: `# syntax=docker/dockerfile:1`; `RUN --network=none true \`, then `&& true` (two lines); `RUN --network=none true \` followed by a space, which `containers/testdata/.editorconfig` keeps; a lowercase `run --network=none true`; `COPY --link --from=docker.io/library/busybox:1.37 /bin/busybox /tmp/`; `RUN --network=none --mount=type=bind,from=docker.io/library/busybox:1.37,target=/b true`, an extra flag; the same with the flag quoted, `RUN --network=none --"mount=type=bind,from=docker.io/library/busybox:1.37,target=/b" true`; `ADD ht"tp"s:/""/example.com/tool /tmp/tool`; an offline JSON-form `RUN --network=none ["true"]`; `RUN --network=none true ; true`; and `RUN --network=none M_AZ true`, with no `download` stage | gate, `grammar`, at eighteen lines | `grammar 18 0` |
| `unpinned-package` | `RUN --network=none apt-get install --no-download -q -y --no-install-recommends ca-certificates`, with no version; and `RUN --network=none dpkg -i /var/cache/apt/archives/x.deb`, a `dpkg` that isn't the exact form (no `M_AZ`, so it needs no `download` stage) | gate, `apt-version`, at two lines | `apt-version 2 0` |
| `unpinned-tool` | template 6 for a tool whose entry in its own `pins.yaml` has no `arm64` `sha256` | gate, `tool-pin` | `tool-pin 1 0` |
| `unpinned-download` | `RUN --network=none curl -fsSL https://example.com/tool -o /tmp/tool` | gate, `raw-download` | `raw-download 1 0` |
| `networked-install` | seven networked lines that match no template: `RUN pip install requests==2.32.3`; template 1 with one byte changed, `RUN apt-get update -Q --error-on=any`; template 1 plus `--snapshot 20990101T000000Z`; template 2 with a quoted token, `'-oAPT::Get::Download-Only=false'`, before `ca-certificates=<v>`; template 2 with the `$` token `ca-certificates=1$IFS-o`; template 2 with the empty-name token `=no`; and `RUN pip install requests==2.32.3 && true --network=none`, where the flag isn't the first word | gate, `network-run`, at each of the seven | `network-run 7 0` |
| `young-pin` | three dates in the future: the `FROM` comment line above the base digest (`2099-01-01`); the `released` of the tool its own `pins.yaml` pins and the Containerfile fetches (`fixture-file`, as in `bad-checksum` but with its correct checksum, `2099-01-01`); and its own settings file, `COPY`'d to `/etc/apt/apt.conf.d/80polycloud-snapshot`, with `APT::Snapshot "20990101T000000Z";`. That settings file also holds a `Host` override with another value, `Acquire::Snapshots::URI::Host::deb.debian.org "http://snapshot.debian.org/archive/@PATH@/20991231T000000Z/";`, which the strict reading refuses. Also one apt line out of order: template 1 before that `COPY`. Its own `pin-exceptions.yaml` lists the base digest and `apt-snapshot@20990101T000000Z`, each with an advisory URL, and one entry the gate ignores (`pin: example.com/module@v1.2.3`) | gate, `age`: five times without its exceptions file; with it, three times (the tool, the `Host` line and the out-of-order line, which no exception exempts) plus two exception lines | `age 5 0`, then `age 3 2` |
| `bad-checksum` | its own `pins.yaml` pins a small real file, `fixture-file` (the `kubectl.sha256` file of 1.37.3), with a well-formed but wrong checksum | **the build**, in `fetch.sh` | none: the gate must pass |

`bad-checksum` passes the gate on purpose: it proves the build itself refuses a download that doesn't match its pin.
The fixture `pins.yaml` files are under `testdata/`, so yamllint skips them and so will `pin-check` (design 3.1).

### 3.6 Image tests and package manifests

`containers/<image>/tests/run.sh <arch>` runs in the built image, user 10001, no network, worktree read-only. It reads
the expected versions from `/work/containers/pins.yaml` and fails on any difference:

- **`infra`:** `terraform version`, `tflint --version`, `aws --version`, `az version`, `gcloud version`,
  `gh --version`, `kubectl version --client`, `helm version --template '{{.Version}}'` and `talosctl version
  --client` each print the pinned version; the AWS CLI is also at least 2.32.0. `uname -m` matches the architecture.
  With stdin from `/dev/null`, a command from an extension that isn't installed (`az devops --help`) exits non-zero
  with the not-installed message and doesn't prompt.
- **`go`:** `go version` prints the pinned version and the architecture; `go env GOTOOLCHAIN` is `local`; in a copy
  of `tests/sample` under `/tmp`, `go test ./...` passes, and `GOOS=linux GOARCH=amd64` and `GOARCH=arm64` builds
  each produce a binary whose `go version -m` shows that `GOARCH`. The sample has no dependencies, so nothing is
  downloaded.
- **Both:** `id -u` is 10001; every cache directory of 3.3 exists and is owned by 10001;
  `dpkg-query -W -f '${Package}=${Version}\n' | sort` equals `containers/<image>/packages-<arch>.txt`. On a difference
  it prints the diff and fails.

**Why the manifest:** together with the snapshot, it makes "every OS package by exact version" true of the whole image,
dependencies included, and any change shows in review. `make -s images-manifest-patch` prints a git patch that
rewrites the manifests from the built images (the patch-out channel, 3.9); the coder creates them that way.

### 3.7 `make/containers.mk`

Follows the fragment convention and lexical rules in full (repo-skeleton plan 3.2 and 3.3, with owner decision 2.1).
Recipe lines only run `$(CONTAINER_CLI) <subcommand>` with fixed arguments, `$(info)`, or `@:`. No recipe uses a file
name or other string listed from the repository; the only variable strings are `$(ROOT)` and the validated variables
below. No recipe uses `cp`, `build --output` or `image save --output`, and every flag on a recipe line is on 3.14's
allowlist.

**Variables, each validated at parse time with `$(error)`:**

| Variable | Default | Allowed |
|---|---|---|
| `ID` | `$(notdir $(ROOT))`, the worktree name | `a-z`, `0-9` and `-` only |
| `IMAGE` | `all` | `all`, `infra`, `go` |
| `ARCHS` | `arm64 amd64` under `container`; under `docker`, `amd64` if `RUNNER_ARCH` is `X64` and `arm64` if it is `ARM64` (GitHub sets it on every runner [S41]); otherwise make stops and asks for `ARCHS` | words from `arm64 amd64` |
| `IMAGES` | `auto` (the lock digest if present, else the local build) | `auto`, `lock`, `local` |
| `INFRA_IMAGE`, `GO_IMAGE` | from `IMAGES`; what consumers run | a command-line override; characters `a-z 0-9 . / : @ _ -` only |
| `BUILT_INFRA_IMAGE`, `BUILT_GO_IMAGE` | `polycloud-infra:local`, `polycloud-go:local`; what `images-test` and `images-manifest-patch` check | as above (CI passes the pushed digest) |
| `FIXTURE` | none | the eight fixture names |
| `DEV_IMAGE` | `infra` | `infra`, `go` |
| `DEV_CPUS`, `DEV_MEMORY` | `4`, `3G` | `2 4 6`; `2G 3G 4G 6G` |
| `PAUSE` | `yes` | `yes` (`images-public` runs with a terminal and waits; without a terminal its `--tty` container fails to start, V0 (k)), `no` (no terminal: print the step and exit 1) |

There is no cache switch: on the Mac every `images-build` starts on a new builder and passes `--no-cache` (below), and
CI runners start empty.

The lock values `POLYCLOUD_INFRA_IMAGE` and `POLYCLOUD_GO_IMAGE` must be empty or match the same character set and
start with `ghcr.io/andreibadescu/polycloud-infra@sha256:` and `ghcr.io/andreibadescu/polycloud-go@sha256:`. Make 3.81
has no regular expressions, so a character set is checked by removing each allowed character with nested `$(subst)`
and requiring nothing left, split over a few assignments, never through `$(eval)`:

```make
ID ?= $(notdir $(ROOT))
ID_LEFT := $(subst a,,$(subst b,,$(subst c,,$(subst d,,$(subst e,,$(subst f,,$(subst g,,$(ID))))))))
ID_LEFT := $(subst h,,$(subst i,,$(subst j,,$(subst k,,$(subst l,,$(subst m,,$(subst n,,$(ID_LEFT))))))))
...
ifneq ($(strip $(ID_LEFT)),)
$(error ID may use only a-z, 0-9 and -; set ID= to the package id)
endif
```

**Image references:** `INFRA_IMAGE` is `$(POLYCLOUD_INFRA_IMAGE)` with `IMAGES=lock`, `polycloud-infra:local` with
`IMAGES=local`, and with `auto`, the lock value if it isn't empty, else the local tag. `lock` with an empty value stops
with a message to run `make images-build` and use `IMAGES=local`. `GO_IMAGE` likewise. `images-test` and
`images-manifest-patch` use `BUILT_*` instead, so after the lock is filled they still check the image `images-build`
just made, which is what a pin bump needs.

**Shared run flags,** for this fragment, `terraform.mk` and later fragments:

- `RO_RUN := --rm --user 10001:10001 --volume $(ROOT):/work:ro --workdir /work`, plus explicit `--cpus` and
  `--memory` at each call;
- `--network none` wherever no download is needed (3.2 item 4);
- the arch flag: `--arch <a>` for `container`, `--platform linux/<a>` for `docker`.

**Pinned helper images** (section 4), each with its comment line: `PIN_GATE_IMAGE` (the Debian base digest),
`CURL_IMAGE` and `COSIGN_IMAGE`. `POLYCLOUD_REPOSITORY := andreibadescu/polycloud`.
`include $(ROOT)/containers/images.lock` comes before the image variables.

**Fixed names** for every container that mounts a volume, so an interrupted run can't leave an unnamed container
holding it: the dev container `polycloud-<id>`, its `cache-init` run `polycloud-<id>-cache-dev`, and the Terraform runs
`polycloud-<id>-cache-tf`, `-tf-init`, `-tf-validate` and `-tf-test`. Each target first deletes its own names
(`terraform-init` deletes all four `-tf` names, since any of them left stopped would block the volume) with
`-$(CONTAINER_CLI) rm --force <name>` (one name per line; "not found" is ignored, as the CLI reports it even with
`--force` [S42]), then runs with `--name <name> --rm`. Runs without a volume stay unnamed. Every container delete in
both fragments uses `rm`, never `delete`: Docker has no `delete`, and Apple's CLI accepts `rm` as its alias (skill
`developer-platform`), so the same lines work when CI runs `terraform-check` under `docker` (V7). The `dev-*` targets
and the `builder` lines run only on the Mac.

**Targets** (each documented with `HELP.<target>`, all in `.PHONY`; one internal target per image or per image and
architecture, because phony targets get no pattern-rule search and the lexical rules ban `define`):

| Target | Does |
|---|---|
| `images-build` | First the gate for each image in `IMAGE` (`--network none --user 65534:65534 --cpus 1 --memory 512M`, worktree read-only), so a gate failure never starts the builder. Then, under `container`: `-builder stop`, `-builder delete`, `builder start --cpus 4 --memory 8G`, so the build starts on a new, empty builder of the planned size [S43]. Then, for each image, `build --no-cache --cpus 4 --memory 8G --file $(ROOT)/containers/<image>/Containerfile --tag polycloud-<image>:local $(ROOT)/containers`, with `--arch` for each of `ARCHS`. The `--cpus 4 --memory 8G` on every build line matters: in 1.7.1 each `container build` starts the builder with its own flags and recreates it if they differ, so a build line without them would replace the 8 GB builder with a 2 GB one [S53]. `--no-cache` keeps the second image from reusing steps it shares with the first on the new builder, so every step of both images runs. Last line: `builder stop`, which gives its memory back. Under `docker`: the gates, then, for each image, `build --no-cache --platform linux/<arch> --file $(ROOT)/containers/<image>/Containerfile --tag polycloud-<image>:local $(ROOT)/containers`, with no builder lines and no `--cpus`, `--memory` or `--arch`, which `docker build` doesn't take [S59] |
| `images-builder-stop` | `-builder stop`, for after a failed or interrupted build, and after `images-build-fixture` |
| `images-test` | For each selected image and architecture: `run` with `RO_RUN --network none --cpus 2 --memory 2G` and the arch flag on `BUILT_<image>_IMAGE`, then `sh containers/<image>/tests/run.sh <arch>` |
| `images-manifest-patch` | For each selected image and architecture: `run` with `RO_RUN --network none --cpus 2 --memory 2G` and the arch flag on `BUILT_<image>_IMAGE`, printing a git patch that rewrites `packages-<arch>.txt` (3.9). No `$(info)`, so `make -s` output is the patch alone |
| `images-pin-test` | The gate on both real images (must pass, with `/work/contracts/pin-exceptions.yaml`), on the seven gate fixtures with `--expect <rule> <violations> <exceptions>` and each fixture's fixed numbers from 3.5's table, and on `bad-checksum` (must pass). `young-pin` runs twice: once with a path that doesn't exist, then with its own `pin-exceptions.yaml` (3.5). Two more gate runs on `bad-checksum`, with `containers/testdata/pin-exceptions-empty-list.yaml` and `pin-exceptions-empty-key.yaml`, must pass, so CI's `pins` job proves both empty forms on every image change |
| `images-build-fixture` | The gate then the build for `containers/testdata/$(FIXTURE)/Containerfile` with its own pins and exceptions files. Every fixture is expected to fail. Seven fixtures stop at the gate. `bad-checksum`'s small build passes no `--cpus` or `--memory`, so it runs on a builder at the defaults (2 CPUs, 2 GB), which `container build` creates or recreates for it [S53]. It counts as a build for the one-build-at-a-time rule below, since recreating the builder would kill another worktree's build. Because its build fails by design, the builder is left running: follow it with `make images-builder-stop` |
| `dev-up` | Deletes the names `polycloud-$(ID)` and `polycloud-$(ID)-cache-dev` (ignored if missing, which also clears a stopped container left by a restart); `cache-init` as root on `polycloud-$(ID)-dev` (`--network none --user 0:0 --cpus 1 --memory 256M`, no worktree); then `run --detach --name polycloud-$(ID) --cpus $(DEV_CPUS) --memory $(DEV_MEMORY) --user 10001:10001 --volume $(ROOT):/work:ro --volume polycloud-$(ID)-dev:/cache --workdir /work --network none`, always, on the `DEV_IMAGE` reference, running `sleep infinity`. No variable changes the network (owner decision 2.12). No `--publish`, no `--env` |
| `dev-shell` | `exec --interactive --tty polycloud-$(ID) bash` |
| `dev-down` | `-rm --force polycloud-$(ID)`. The volume stays, as a cache. Deleting the container gives its memory back to macOS, which a running container never does [S44] |
| `dev-clean` | Deletes every fixed name above, one `-`-prefixed line each, then `-volume delete polycloud-$(ID)-dev` and `-volume delete polycloud-$(ID)-tf`, one per line, so a missing container or a never-created volume doesn't stop it. For when the worktree is removed (skill `dev-containers` rule 6) |
| `images-public` | Stage 2, 3.13 |
| `images-verify` | Stage 2, 3.13 |

**Why a root `cache-init`:** a named volume mounts as a root-owned directory with no copy-up of the image's ownership
[S6] (V0 (b) measured `0:0`, mode 755), so the non-root user couldn't write it. `cache-init` runs `mkdir -p` on every cache directory of 3.3 and a
non-recursive `chown 10001:10001` on each of them, `/cache`, `/cache/terraform` and `/cache/go` included, in a container
with no network and no worktree. Under `docker` it is harmless.

**Why one volume per purpose:** a named volume attaches to one running container at a time [S6]. `dev-up` uses
`polycloud-<id>-dev`, the Terraform targets `polycloud-<id>-tf`. Volumes are per worktree, so one package can't
poison another's cache. Because `terraform-init` first deletes all four `-tf` containers with `--force`, which deletes
a running container too [S2], a Terraform target kills any Terraform run still going in its worktree. So Terraform
targets in one worktree run one at a time, and never while another runs in the background; that is accepted.

**One build at a time:** there is one builder per Mac, shared by every worktree, and `images-build` and
`images-build-fixture` both restart it, which would kill another worktree's build. Only one worktree runs either at a
time, and the building package runs `make dev-down` first (section 4, memory budget).

**Every local build is cold, on purpose.** Deleting the builder also deletes its layer cache [S43], and `--no-cache`
stops the second image from reusing the first's shared steps. That trade-off is accepted: the builder always has the
planned size, and D1's "from an empty build cache" holds for both images of every build. The cost
is that each build downloads every tool and package again, from every upstream, so one failing upstream fails the
build. A full `make images-build` is estimated at 20 to 40 minutes for both images and both architectures (amd64
under Rosetta is the slow part); V2 measures it. While iterating, the coder builds one image and one architecture
(`IMAGE=go ARCHS=arm64`). Long builds run in the background with their output in a log under `$TMPDIR`; if a build is
interrupted, `make images-builder-stop` follows.

### 3.8 `make/terraform.mk` and `terraform.sh`

**Discovery,** inside the container: every directory under `/work` that holds a `*.tf` file, skipping `.terraform/`,
`testdata/`, `.work/` and `build/`, in sorted order. Today that finds only the sample; later stacks and modules join
automatically. Every module that declares `required_providers` must commit `.terraform.lock.hcl` (skill
`terraform`); with `-lockfile=readonly`, `init` fails without one, naming the directory.

**Per module,** `TF_DATA_DIR=/cache/terraform/data/<module path with / as _>`, so `.terraform/` is never written into
the read-only worktree (the same idea as the deploy container's `/run/tf`, design 3.10). For `terraform-lock-patch`,
which has no volume, the data directory is under `/tmp`, and the plugin cache is the image's own
`/cache/terraform/plugins`, owned by 10001 (3.3).

**Each `init` starts from an empty data directory.** `terraform.sh init` deletes each module's data directory before
its `init`. Why: the offline `validate` and `test` runs can write into it, and `init -backend=false` still reads a
backend stored there and contacts it, `-reconfigure` included [S61]. So without the wipe, a provider running offline
could plant a backend that the next networked `init` sends a request to. The plugin cache stays, because Terraform
checks every cached package against the lock file's hashes before using it, and `init` doesn't run it.

**The wipe fails closed.** An offline provider owns these directories (uid 10001) and could make one read-only so the
delete fails. So `terraform.sh` runs with `set -eu`; before deleting, it restores the owner's permissions on
`/cache/terraform/data` alone, recursively (`chmod -R u+rwX`; that directory always exists after `cache-init`, it
holds every module's data directory, and every entry there belongs to uid 10001);
and it runs a module's `init` only if that module's data directory no longer exists afterwards. Otherwise it stops
non-zero before any `init`, with a message naming the directory.

| Target | Container | `terraform.sh` |
|---|---|---|
| `terraform-fmt` | `RO_RUN --network none --cpus 2 --memory 1G`, no volume | `fmt-check`: `terraform fmt -check -diff <dir>` per module; fails if any differ |
| `terraform-fmt-patch` | same | `fmt-patch`: through `patch.sh`, `terraform fmt <dir>` per module on the copy |
| `terraform-lock-patch` | `RO_RUN --cpus 2 --memory 3G`, network | `lock-patch`: through `patch.sh`, `init -backend=false` then `providers lock -platform=darwin_arm64 -platform=linux_arm64 -platform=linux_amd64` per module with providers |
| `terraform-init` | First deletes all four names that mount the `-tf` volume, `polycloud-$(ID)-cache-tf`, `-tf-init`, `-tf-validate` and `-tf-test`, one `-`-prefixed line each, because a stopped leftover from an interrupted run keeps the volume attached and would block every run [S60]. Then `polycloud-$(ID)-cache-tf` (`cache-init` as root, `--network none`, only the volume), then `polycloud-$(ID)-tf-init`: `RO_RUN --cpus 2 --memory 3G --volume polycloud-$(ID)-tf:/cache`, network | `init`: restore permissions on `/cache/terraform/data` recursively; then per module, delete its data directory, stop if it still exists, then `init -backend=false -lockfile=readonly -input=false` |
| `terraform-validate` | needs `terraform-init`; `polycloud-$(ID)-tf-validate`, same mounts, `--network none` | `validate` per module |
| `terraform-test` | needs `terraform-init`; `polycloud-$(ID)-tf-test`, same mounts, `--network none` | `test` in every module with `tests/*.tftest.hcl` |
| `terraform-check` | needs `terraform-fmt`, `terraform-validate`, `terraform-test` | |

**Why two phases:** `init` only downloads providers, verified against the lock file's hashes, into the volume.
`validate` and `test` run provider plugins with no network at all, so a compromised plugin has nowhere to send
anything (V5.3 measures it), and nothing it writes steers the next `init`, which starts from an empty data directory
and trusts only hash-checked plugins (V5.8). A single `make terraform-check` runs `terraform-init` once.

**The sample module,** `containers/infra/tests/terraform-sample/`, outside `testdata/` so `pin-check` checks its pins:

- `versions.tf`: `required_version = "1.17.3"`; `hashicorp/aws` at exactly `6.74.0`;
- `main.tf`: a `provider "aws"` with `region = "us-east-1"`; a variable `name` with a validation (lowercase, 3 to 63
  characters); an `aws_s3_bucket` named by it, with a `stack = "sample"` tag; an output of the bucket's ID;
- `tests/sample.tftest.hcl`: `mock_provider "aws" {}`; a `command = apply` run asserting the tag and that the output is
  set; a `command = plan` run with `name = "Bad_Name"` and `expect_failures = [var.name]`;
- `.terraform.lock.hcl` with hashes for darwin_arm64, linux_arm64 and linux_amd64, produced by
  `make -s terraform-lock-patch` and applied with the procedure of 3.9, which proves the patch-out channel too.

Mocked providers still install the provider for its schema, hence `init` [S22]; no credentials are used, and no state is
written (test state stays in memory).

### 3.9 The patch-out channel

**`patch.sh`:** `sh /work/containers/scripts/patch.sh [--chdir <dir>] <command...>`, in any image:

1. copies `/work` twice, to `/tmp/pc/a` and `/tmp/pc/b`, skipping `.git`, `.terraform/`, `build/` and `.work/`;
2. runs the command in `b` (or `b/<dir>`), with its output on stderr;
3. prints `diff -ruN --no-dereference a b` (paths `a/...` and `b/...`, which `git apply` takes with its default
   `-p1`) on stdout, and exits with the command's status;
4. fails, printing nothing on stdout, if a binary file or a symlink differs, because `git apply` can't take those from
   a plain diff.

`patch.sh` runs as the same user as the command, and the command could write to its stdout, so the container side is
**not** trusted to limit the patch. The limit is enforced on the host, by git.

**Allowed paths per patch target** (git's `--include` patterns; `*` also matches `/`, which V6.6 confirms):

| Target | `--include` patterns | New files allowed |
|---|---|---|
| `terraform-fmt-patch` | `*.tf`, `*.tftest.hcl`, `*.tfvars` | none |
| `terraform-lock-patch` | `*.terraform.lock.hcl` | `.terraform.lock.hcl`, as a plain file (100644) |
| `images-manifest-patch` | `containers/*/packages-*.txt` | `packages-<arch>.txt`, as a plain file (100644) |

A later patch target declares its own row in its plan, for example `go.mod` and `go.sum` for `go mod tidy`.

**The host procedure,** run with git by whoever applies the patch, for patch file `P` and the target's patterns `I`
(`--include=<pattern>` for each):

1. `make -s <target> > "$P"`, with `P` outside the worktree (for example under `$TMPDIR`);
2. `git apply --numstat "$P"` and `git apply --numstat $I "$P"` must print the same lines; if not, the patch touches a
   path outside its set, and it is refused;
3. `git apply --summary "$P"` must print nothing, except, for the targets that may create files, lines that are
   exactly ` create <path>` or ` create mode 100644 <path>` with the path matching `I`. Any other line refuses the
   patch: another mode (`120000` is a symlink, `100755` an executable), `mode change`, `delete`, `rename` or `copy`.
   `patch.sh`'s plain diff carries no mode, so a file it creates shows as ` create <path>`, and git creates it as
   100644 (`apply.c` fills in that default only when checking or applying) [S35]. A patch that carries a mode has been
   written by something other than `patch.sh`, and only this step stops one whose path is inside the set;
4. `git apply --check $I "$P"`, then `git apply $I "$P"`. Never `git apply` without `--include` on a container's
   patch, and never `--unsafe-paths`.

So whatever the container prints, git writes only the declared paths, as plain files. Nothing O1 lists can be created
or changed through this channel. The usual code review of the commit still follows.

### 3.10 `images.lock`

Make syntax, included by `containers.mk`, so the host reads the digests without `$(shell)` (banned) or `$(file)` (not
in make 3.81). The include happens while the `Makefile` reads the fragments, so its `$(MAKEFILE_LIST): ;` covers
`images.lock` and make never tries to remake it. It follows the lexical rules (comments only as whole lines with `#` in
column 1, no `define`, no line ending in `\`). Because make runs it, it is covered by O1's read-only mount, and it
changes only through git.

Before the first publish:

```make
# ghcr.io/andreibadescu/polycloud-infra: not published yet
POLYCLOUD_INFRA_IMAGE :=
# ghcr.io/andreibadescu/polycloud-go: not published yet
POLYCLOUD_GO_IMAGE :=
```

After it, each comment line becomes `# ghcr.io/andreibadescu/polycloud-<image>:<tag> built <YYYY-MM-DD> from <40-hex
commit>`, with the tag of 3.11, and each value `ghcr.io/andreibadescu/polycloud-<image>@sha256:<64 hex>`. The keyword
is `built`, not `released`, because these are the project's own images: `pin-check` should require the digest but not
the 7-day age (section 9). `images.yml` prints the exact lines to the `publish` job's log and its job summary, but the
values the host commit uses are read anonymously (owner decision 2.6, V10.1): the digest from GHCR, the date and
commit from the run in the public REST API. Only while a package is still private (D8) does the orchestrator relay
the lines from that job's log instead (V10.1); a relayed value gets no extra trust.

**A lock update is committed only after verification:** `make images-public`, run in a terminal (its default
`PAUSE=yes` container needs one, V0 (k)), then `make images-verify`, each with the new values on the command line
(`POLYCLOUD_INFRA_IMAGE=... POLYCLOUD_GO_IMAGE=...`), must pass first. `images-public`
comes first because `images-verify` reads anonymously and would fail on a package that is still private before D8's
pause could show the settings step. So the committed
lock only ever names indexes whose signature, provenance and SBOMs verified, never a per-architecture image or an index
a failed `publish` left behind (V10).

### 3.11 `.github/workflows/images.yml` (stage 2)

- **Triggers:** `push` to `main` and `pull_request`, both with `paths` `containers/**`, `!containers/images.lock`,
  `make/containers.mk`, `contracts/pin-exceptions.yaml` and `.github/workflows/images.yml`; `workflow_dispatch`.
  Excluding the lock stops a lock update from rebuilding images whose new digests would at once be out of date. The
  exceptions file is included so that a change to it alone, which `pin-check` makes and which can't touch this
  workflow, re-runs the gate in `pins` (orchestrator decision, round 16). On `main` that run also builds and
  publishes. The lock moves only through 3.10's verified update, so new digests left unlocked are harmless.
- **Top level:** `permissions: contents: read`; `concurrency: images-${{ github.ref }}` without cancelling;
  `env: REGISTRY: ghcr.io/andreibadescu`. No `pull_request_target`, no `workflow_run`, no `secrets.` other than
  `GITHUB_TOKEN`, no `${{ }}` inside any `run:` (values pass through `env:`). Every checkout has
  `persist-credentials: false`. Every job has `timeout-minutes`.
- **"On `main`"** below means `github.ref == 'refs/heads/main'` and an event other than `pull_request`.
- **Job `pins`** (`ubuntu-24.04`, 10 min):
  1. `make images-pin-test CONTAINER_CLI=docker`;
  2. `make images-build-fixture FIXTURE=bad-checksum CONTAINER_CLI=docker` with its output saved to a log. The step
     passes only if the command fails **and** the log has `pin-gate: ok:` for the fixture **and**
     `fetch.sh: checksum mismatch: fixture-file amd64`. Any other failure, such as a snapshot outage or a moved URL,
     fails the step.
- **Job `build-pr`** (needs `pins`; only on `pull_request`; 60 min; `permissions: contents: read` only), matrix
  `image` × `arch`, `amd64` on `ubuntu-24.04` and `arm64` on `ubuntu-24.04-arm`: step 1 of `build`; step 3 with
  `--load --tag polycloud-$IMAGE:local` instead of the push output; step 4 on that local tag (the `BUILT_*` default).
  No sign-in, no push.
- **Job `build`** (needs `pins`; only on `main`; 60 min; `permissions: contents: read, packages: write`), the same
  matrix; both runners are free for public repositories (design S12):
  1. `docker buildx create --use --driver docker-container --driver-opt image=$BUILDKIT_IMAGE`, with the BuildKit image
     pinned by digest in `env:` and the comment line above it. Why: the default would pull an unpinned BuildKit. The
     gate already ran for both images in `pins`.
  2. `docker login ghcr.io` with `GITHUB_TOKEN` on stdin.
  3. `docker buildx build --platform linux/$ARCH --file containers/$IMAGE/Containerfile --no-cache --provenance=false
     --sbom=false` with context `containers` (the step's last word, V9.3), `--output
     type=image,name=$REGISTRY/polycloud-$IMAGE,push-by-digest=true,name-canonical=true,push=true` and
     `--metadata-file`, the digest read from it [S23]. BuildKit's own unsigned attestations are off so the index holds
     just the two images; signed ones are added below.
  4. `make images-test IMAGE=$IMAGE ARCHS=$ARCH CONTAINER_CLI=docker BUILT_INFRA_IMAGE=$REF BUILT_GO_IMAGE=$REF`, with
     `REF` the pushed digest.
  5. The digest uploaded as a one-file artifact `digest-$IMAGE-$ARCH`, `retention-days: 7`, long enough to outlast a
     weekend outage of GHCR or Sigstore.
- **Job `sbom`** (needs `build`; only on `main`; `ubuntu-24.04`, 20 min; `permissions: contents: read, packages:
  read`), matrix `image`. Separate from `publish` so that no third-party code runs where OIDC tokens can be minted:
  1. download both digests; `docker login` with the read-only token;
  2. for each architecture: `docker pull` the platform digest, `docker save` it to a tar under `$RUNNER_TEMP`, then run
     the Syft image, pinned by digest with its comment line (section 4), with `--network none`, the tar mounted
     read-only and an output directory writable: `docker-archive:<tar> -o spdx-json@2.3=<out>/sbom-$IMAGE-$ARCH.spdx.json`.
     SPDX 2.3 is set explicitly because Syft's default is now the newest version it supports [S37]. The run sets
     `SYFT_SOURCE_NAME=polycloud-$IMAGE-$ARCH`, so each document's `name` says which architecture it describes
     (both are attested to the same index digest). It also sets
     `SYFT_FILE_METADATA_SELECTION=none` and `SYFT_RELATIONSHIPS_PACKAGE_FILE_OWNERSHIP=false` [S46]. Why:
     `actions/attest` refuses an SBOM over 16 MiB [S25], and by default Syft lists every file a package owns, with
     digests and one relationship each; `az` and `gcloud` each bring a whole bundled Python, so the `infra` SBOM would
     probably exceed it. Without file metadata and file-ownership relationships (the first setting alone still lists
     owned files, syft#2989) the SBOM still names every package with its version, type and identifier, which is what
     SEC-3's vulnerability scanning reads. The coder confirms both setting names for Syft 1.57.2 (V9.5);
  3. a check that each file's `spdxVersion` is `SPDX-2.3` and that each file is smaller than 16 MiB, printing its size
     either way. A failure here stops the run before `publish` tags or signs anything;
  4. both files uploaded as artifact `sbom-$IMAGE`, `retention-days: 7`.
- **Job `publish`** (needs `build` and `sbom`; only on `main`; `ubuntu-24.04`, 20 min), matrix `image`;
  `permissions: contents: read, packages: write, id-token: write, attestations: write`. It runs only GitHub's own
  actions and cosign from `sigstore/cosign-installer`:
  1. download both digests and the SBOMs; `docker login` as in `build`;
  2. `docker buildx imagetools create --tag $REGISTRY/polycloud-$IMAGE:<tag>` from the two digests, with
     `--metadata-file` for the index digest [S23]. The tag is `git-<first 12 hex of the commit>-<run id>-<run
     attempt>`, unique per attempt, so a re-run never moves a tag. The attempt is the one this job ran in, so after
     "Re-run failed jobs" the two images' tags can end in different numbers (V10.1 picks per image);
  3. `cosign sign --yes --recursive` on the index digest: the index and both images, keyless through GitHub OIDC
     (cosign v3.1.6);
  4. each SBOM attested to the **index** digest with `actions/attest` `sbom-path`, `push-to-registry: true`. For SPDX
     2.3 the predicate type is `https://spdx.dev/Document/v2.3` [S25];
  5. build provenance for the index digest with `actions/attest` (`subject-name` without a tag, `subject-digest`,
     `push-to-registry: true`, `create-storage-record: false`);
  6. `cosign verify`, `cosign verify-attestation --type slsaprovenance1` and `cosign verify-attestation --type
     https://spdx.dev/Document/v2.3` on the index digest, with the workflow's identity, as CI evidence. cosign's
     `spdxjson` alias means the unversioned `https://spdx.dev/Document` and wouldn't match [S28];
  7. last, the job's two `images.lock` lines (3.10), the comment and the value, printed to the step's log and appended
     to `$GITHUB_STEP_SUMMARY` (`tee -a`). The log copy is what V10.1's relay reads, since summaries have no API;
     digests, the tag, the date and the commit are all public anyway.

  Why everything is attached to the index digest: it is the one value consumers pin, so one verification covers it.
  Why `create-storage-record: false` and no `artifact-metadata` permission: storage records exist only for
  organisation-owned repositories [S25], and leaving the permission out keeps the token narrower.

- **If a publish fails halfway:** the lock lines are written only by a fully successful `publish`, so the lock is never
  affected. An attempt that failed after step 2 leaves a tagged index that is unsigned or partly attested; it is never
  copied into the lock, and `images-verify` would reject it.
  - Within 7 days, "Re-run failed jobs" reuses the same digests and SBOMs, and gives the same index digest a new tag.
  - After that, "Re-run all jobs" or a dispatch on `main` rebuilds with new digests and a new tag.
  - Either way, the lock values come from V10.1's anonymous reads (or, for a private package, its relay from the job
    log), with the attempt chosen per image: the one in which that image's `publish` succeeded. Not from the job
    summary, which has no API.

### 3.12 `.github/workflows/terraform.yml` (stage 2)

- **Triggers:** `push` (all branches) and `pull_request`, `paths` `infra/**`, `containers/**`, `make/terraform.mk`,
  `make/containers.mk` and `.github/workflows/terraform.yml`.
- `permissions: contents: read` only; no `id-token`; one job `terraform` on `ubuntu-24.04`, 30 min; checkout with
  `persist-credentials: false`.
- **Steps:** a step that sets `published=true` if `containers/images.lock` has a full `POLYCLOUD_INFRA_IMAGE` digest;
  only if not, `make images-build IMAGE=infra CONTAINER_CLI=docker` (the bootstrap before the first publish; `ARCHS`
  comes from `RUNNER_ARCH`); then `make terraform-check CONTAINER_CLI=docker`. After the first publish, CI pulls the
  lock digest anonymously, the same image the Mac uses (design 3.11).

### 3.13 `images-public` and `images-verify` (stage 2)

**Both need both values.** When `MAKECMDGOALS` names either target (`$(filter)`, at parse time, as 3.7 checks its
other variables), make stops before any container runs if `POLYCLOUD_INFRA_IMAGE` or `POLYCLOUD_GO_IMAGE` is empty,
as it is before the first publish (3.10). The message is: `images-public and images-verify need POLYCLOUD_INFRA_IMAGE
and POLYCLOUD_GO_IMAGE; pass the digests V10.1 read on the command line`.

**`images-public`:**

1. `run --rm --user 65534:65534 --cpus 1 --memory 256M`, worktree read-only, `CURL_IMAGE` with
   `--entrypoint /bin/sh`, plus `--interactive --tty` when `PAUSE=yes`, running `containers/scripts/check-public.sh`
   with the two lock references as arguments. For each, an anonymous token from
   `https://ghcr.io/token?scope=repository:andreibadescu/<name>:pull`, then a `GET` of the manifest by digest with the
   OCI index and Docker manifest-list `Accept` types. Every request uses `--connect-timeout 10 --max-time 30 --retry 3
   --retry-all-errors --retry-max-time 90`. The answers are classified:

   | Answer | Meaning | What the script does |
   |---|---|---|
   | 200 | Public | Prints `public: <name>` |
   | 401, 403 or 404, from the token or the manifest request | Private or missing | Prints the status and the step below. With a terminal it waits for Enter, then checks again; Ctrl-C stops it. Without one (`[ -t 0 ]` false), it exits 1 |
   | Anything else: another status, a DNS failure, a timeout | Registry or network problem | After the retries, prints the status or curl error and `registry or network error, not visibility`, and exits 2 |

2. Then, on the host, `image pull --arch arm64` (the flag V0 (j) records) of each lock reference, the Mac's
   architecture only: a real anonymous pull, since the host has no GHCR sign-in (design 2.1). Without the flag, 1.7.1
   pulls every platform. `images-public` runs only on the Mac.

The step it prints (repository owned by the user account `andreibadescu`, owner decision 2.2), wording to be confirmed
against GitHub's page [S34]:

```
<name> is not public yet. In any browser, signed in to GitHub as andreibadescu:
  1. Open https://github.com/users/andreibadescu/packages/container/<name>/settings
  2. Under "Danger Zone", click "Change visibility".
  3. Choose "Public", type <name> to confirm, and click
     "I understand the consequences, change package visibility".
Press Enter to check again, or Ctrl-C to stop.
```

**`images-verify`:** for each lock reference, three runs of `COSIGN_IMAGE` (`--rm --user 65532:65532 --cpus 1
--memory 512M`, no mounts): `verify`, `verify-attestation --type slsaprovenance1` and `verify-attestation --type
https://spdx.dev/Document/v2.3`, each with `--certificate-identity
https://github.com/andreibadescu/polycloud/.github/workflows/images.yml@refs/heads/main` (from
`POLYCLOUD_REPOSITORY`) and `--certificate-oidc-issuer https://token.actions.githubusercontent.com`.
`--new-bundle-format` is added if cosign 3.1.6's help shows it isn't already the default [S28].

### 3.14 Interfaces others rely on

- **Mount rule** (3.2), for every later fragment that starts a container: the worktree read-only at `/work`, named
  volumes `polycloud-<id>-<purpose>` at `/cache` after `cache-init`, nothing writable under `/work`, no host path
  besides the worktree (and, for `tools-build` only, `<worktree>/build` outside `/work`), `--network none` unless a
  pinned tool does its own verified download there **and no downloaded code runs in that container** (3.2 item 4; so
  downloaded code is built, tested and run only with `--network none`, for example `go mod download` with the
  network, then `go test` offline). There is no exception: an interactive dev container never has a network (owner
  decision 2.12). The only networked lines are this package's four one-shot runs, listed in the allowlist below, in
  which only a pinned tool or a committed script runs. A later package installs its dependencies in its own
  one-shot, pinned download target on its own volume, which empties its cache first, as 3.2 item 4 describes; that
  new networked line goes to security review. Every container that mounts a volume has a fixed name. A networked run never reads, from
  a volume, anything an offline run could have written, except what the tool checks by hash (Terraform's plugin
  cache, against the lock file); so `terraform-init` wipes each data directory first (3.8).
- **Flag allowlist,** for every `$(CONTAINER_CLI)` recipe line in a fragment, under both CLIs. A line uses only the
  subcommands, flags and other words below, which are the ones this package uses, with the values shown. Every word
  of a line is checked, except the tail of `run` and `exec`: the words after the image (or, for `exec`, the
  container name) are the container's command, because Apple's `run` passes them through and Docker's stops reading
  flags at the image. On every other subcommand nothing is unchecked. In particular, both CLIs read `build` flags
  that come after the context, so the context must be the line's last word. Any other flag or word, or a listed one
  with another kind of value, is reviewed by the security engineer like a mount (owner decision 2.1) before a
  fragment uses it. This replaces the per-flag bans of earlier rounds.

  | Subcommand | Allowed flags and words |
  |---|---|
  | `run` | `--rm`; `--name` with a fixed name (3.7); `--detach`; `--interactive`, `--tty`; `--user <uid>:<gid>`; `--workdir /work`; `--entrypoint /bin/sh`; `--cpus`, `--memory`; the arch flag (`--arch <a>` or `--platform linux/<a>`); `--network none` on every line, except this package's four networked lines, which leave `--network` out (the default network): `terraform-init`'s `polycloud-<id>-tf-init` run, `terraform-lock-patch`, `images-public`'s curl run and `images-verify`'s cosign runs. Any other networked line, such as a later package's download target, is reviewed like a mount before a fragment uses it. A networked line has `--rm` and no `--detach`, and it has `--interactive --tty` only on `images-public`'s `PAUSE=yes` line, whose command is the committed `check-public.sh`; `--volume` with only `$(ROOT):/work:ro` or a named volume `polycloud-<id>-<purpose>:/cache`. Then the image: a validated image variable (3.7) or a pinned helper image |
  | `exec` | `--interactive`, `--tty`, then only `polycloud-<id>`, the dev container, which always has `--network none` |
  | `build` | `--file` with a Containerfile under `$(ROOT)/containers/`; `--tag` with a `polycloud-<name>:local` tag; `--no-cache`; the arch flag; under `container` also `--cpus`, `--memory`. Then the context, `$(ROOT)/containers`, as the last word. Another context (a directory outside the worktree, a URL or `-`) would hand that directory to every build step, in effect a read mount |
  | `builder start` | `--cpus`, `--memory` |
  | `rm` | `--force`, then fixed names |
  | `image pull` | under `container` only, the arch flag `--arch arm64` (V0 (j)), then a lock reference as the last word |
  | `volume delete` | a named volume `polycloud-<id>-<purpose>` |
  | `builder stop`, `builder delete` | nothing |

  **Why some common flags aren't on the list** (notes for that review, kept from earlier rounds):
  - **Host values into a container or a build:** `--env`/`-e` with a bare name copies the host's value, and with a
    credential leaks it; `--env-file` copies host values; `run --ssh` and `build --ssh` forward the Mac's SSH agent,
    with the owner's keys, and `build --secret` passes a host variable or file [S56]. Under `docker`, `--build-arg`
    with a bare name copies the runner's value, and every build argument is kept in the image config, its history
    and max-mode provenance, in public images [S66].
  - **Host paths written or read outside the mounts:** `run --cidfile` writes a host file. `run --publish-socket`
    creates a host socket, deleting a non-socket file already at that path, and opens a channel into the container.
    `build --output`, `image save --output` and `cp` write host files. `container build`'s hidden `--cache-in` and
    `--cache-out`, and `docker`'s `--cache-from type=local` and `--cache-to type=local`, read or write host
    directories; an imported cache would put another container's layers into an image past the gate and the
    checksums. `--iidfile` and `--metadata-file` write host files [S67].
  - **Isolation:** `--publish` (only `127.0.0.1:...` would be considered), `--cap-add`, `--virtualization`, and under
    `docker` `--privileged`, `--device`, `--security-opt`, host `--pid`, `--ipc` or `--userns`, and `--network host`.
    A privileged container that runs downloaded code on a CI runner can reach the runner, and the `build` job holds
    `packages: write` [S67].
- **Credentials-bearing consumers:**
  - a build whose output runs with credentials (`cloud-credentials`' `tools-build`) uses no volume, or a volume of its
    own that no dev or test container ever mounts. Go doesn't re-verify its build cache or extracted module cache, so
    a cache that tests wrote could carry planted code into those binaries (0007);
  - that build also uses `POLYCLOUD_GO_IMAGE` directly, never `GO_IMAGE`, with the same check as the next item:
    `$(error)` unless the value is set and `$(origin POLYCLOUD_GO_IMAGE)` is `file`. Why: the `:local` tags live in
    the Mac's single image store, shared by every worktree, so `polycloud-go:local` is whatever any worktree built
    last, possibly from an unreviewed Containerfile, and the deploy container runs those binaries with credentials;
  - a target that hands credentials to a container (the deploy container) uses `POLYCLOUD_INFRA_IMAGE` directly, never
    `INFRA_IMAGE`, and stops with `$(error)` unless that value is set and `$(origin POLYCLOUD_INFRA_IMAGE)` is `file`.
    A command-line or environment value beats a makefile assignment in GNU make, so this check is what keeps the image
    to the committed lock; `origin` exists in make 3.81 [S47]. With 3.10's rule, that is always a digest verified
    before it was committed, never a local build or an unverified digest.
- **Make variables:** `ID`, `INFRA_IMAGE`, `GO_IMAGE` (what consumers run), `BUILT_INFRA_IMAGE`, `BUILT_GO_IMAGE`
  (what image tests check, the local build by default), `RO_RUN`, and the arch-flag convention.
- **Source changes:** `containers/scripts/patch.sh`, applied on the host only with the procedure of 3.9 and the
  target's declared path patterns.
- **Images:** user 10001, `HOME=/home/polycloud`, the cache paths and `ENV` of 3.3, no ENTRYPOINT, no `az`
  extensions. The deploy container sets its own `TF_DATA_DIR`; `TF_PLUGIN_CACHE_DIR` resolves to its own filesystem
  because nothing is mounted at `/cache` there.
- **Terraform:** every module with providers commits a lock for darwin_arm64, linux_arm64 and linux_amd64
  (`make -s terraform-lock-patch`); tests live in `tests/*.tftest.hcl`; CI form `make terraform-check
  CONTAINER_CLI=docker`.
- **For `pin-check`:** the `pins.yaml` layout (3.4), signed entries included; the `FROM`, `--from` and helper-image
  comment lines in the existing form, dated by section 4's rule; the APT snapshot timestamp, `APT::Snapshot` in
  `containers/apt/80polycloud-snapshot`, a dated pin for every OS package (3.3); the `images.lock` form with `built`
  (3.10); the BuildKit and Syft images in `images.yml`'s `env:`, with their comment lines. Also the layout of
  `contracts/pin-exceptions.yaml` that the gate reads (3.5, owner decision 2.8): `pin-check` creates that file and
  keeps that layout, each entry with `pin` and `advisory`. With no exceptions, it writes the single line
  `exceptions: []`, which the gate accepts. For pin kinds the gate doesn't read, `pin-check` defines the `pin` form
  (one token, no spaces or quotes) within this layout, and the gate ignores those entries. `pin-check` doesn't edit
  `containers/scripts/pin-gate.sh`, which isn't in its paths; a layout change is a separate package that owns both
  files. A change to the exceptions file alone re-runs the gate on the real images in `images.yml`'s `pins` job
  (3.11).
- **New toolchain images** add `containers/<image>/` and `image: <image>` entries in `pins.yaml`, and reuse
  `fetch.sh`, the gate, the tests' manifest check and `images.yml`'s matrix.
  - **Same forms and templates:** every line fits 3.5's forms, and every networked `RUN` is one of its six
    templates, so a language package manager runs only in a `RUN --network=none`, on files `fetch.sh` fetched.
  - **A new template or form** is added to `containers/scripts/pin-gate.sh` and to 3.5's lists in one change that
    the security engineer reviews, like a mount (owner decision 2.1). It has to be one exact line whose variable
    parts are closed-set tokens. That change needs this package's path for `pin-gate.sh`, so the orchestrator adds
    it to that package. The same change adds a fixture case for every new form, and keeps every fixture's
    `--expect` numbers in `images-pin-test` exact, so CI's `pins` job proves each case.
  - **Exact `COPY` lines:** every `COPY` is one of 3.5's list (owner decision 2.10). A later image adds the lines it
    needs to that list, and to `pin-gate.sh`, in the same reviewed change as a new template.
  - **What the gate checks in order:** in each stage, `M_AZ` and `COPY --from=download` only after a `download`
    stage, every apt line only after that stage's `COPY` of the settings file, and template 6 only after `COPY`
    lines 2 to 4 (3.5). A later image's tools are therefore fetched only through the pins file the gate reads, by
    the committed `fetch.sh`.
  - **What only reading checks:** 3.3's order (no networked `RUN` after an offline step that runs downloaded code,
    or after a `COPY --from=`) and the base's `debian.sources` as the only apt source. Each such package's QA checks
    both by reading, as V1.3 does.

## 4. Choices and values

### Base and helper images

| Image | Pin | Released | Source |
|---|---|---|---|
| Debian base (both images, gate) | `docker.io/library/debian:trixie-20261123-slim`, index `sha256:8aa5a7bf5a1955bddbe7d74fcdd0b91ab30e74362a8b73af672b0481b35b44a0`, Debian 13.8 | 2026-11-23: the image is built from epoch `@1795392000` (2026-11-23T00:00:00Z), which its `created` is expected to show (the coder confirms); Debian 13.8 was released 2026-11-21 | [S9] |
| APT snapshot | `20261123T000000Z`, the base's build timestamp | 2026-11-23 | [S9][S10] |
| curl (`images-public`) | `docker.io/curlimages/curl:8.23.0`, the curl team's official image; the coder records the index digest the tag points to now and its date by the rule below | curl 8.23.0 released 2026-10-14. The image was rebuilt as curl-container release `8.23.0_2` on 2026-10-28 (alpine 3.24.3), so its date is expected to be 2026-10-28. 8.24.0 is too new | [S32][S48][S64] |
| cosign (`images-verify`) | `ghcr.io/sigstore/cosign/cosign:v3.1.6`; the coder records its index digest | 2026-11-25 | [S27] |
| BuildKit (`images.yml`) | `docker.io/moby/buildkit:v0.35.1`; the coder records its index digest | 2026-11-19 | [S24] |
| Syft (`images.yml`, job `sbom`) | `docker.io/anchore/syft:v1.57.2`; the coder records its index digest | 2026-11-16 | [S29] |

**The date in an image's comment line** (`# <image>:<tag> released <YYYY-MM-DD>`, which the gate's `age` rule and
`pin-check` read) is tied to the digest (owner decision 2.7). It is the later of two dates: the release in this
table that produced the digest (for curl, the image release `8.23.0_2`; for the base, Debian 13.8), and the newest
`created` among the pinned index's linux/amd64 and linux/arm64 image configs. `created` is read
anonymously from the registry by digest (index, then each platform manifest, then its config blob). A `created` that
is missing or before 2000-01-01 is a reproducible-build placeholder and counts as absent. Docker Hub's
`tag_last_pushed` and `last_pushed` are never the date, because they change when identical content is pushed again
[S65]; at most they are recorded as a supporting signal. For curl that gives the rebuild's date, not 2026-10-14.
Every such date must be on or before 2026-12-03. The coder and V1.5 use the same source.

### Tools in `pins.yaml`

| Tool | Version | Released | amd64 / arm64 file | `checksum_source` (where the coder reads the SHA-256, and QA re-checks it) | Newer, not taken (younger than 7 days) |
|---|---|---|---|---|---|
| terraform | 1.17.3 | 2026-12-02 | `releases.hashicorp.com/terraform/1.17.3/terraform_1.17.3_linux_{amd64,arm64}.zip` | `https://releases.hashicorp.com/terraform/1.17.3/terraform_1.17.3_SHA256SUMS` | none |
| tflint | 0.66.0 | 2026-11-08 | `github.com/terraform-linters/tflint/releases/download/v0.66.0/tflint_linux_{amd64,arm64}.zip` | `https://github.com/terraform-linters/tflint/releases/download/v0.66.0/checksums.txt` | none |
| aws-cli | 2.43.2 | 2026-12-02 | `awscli.amazonaws.com/awscli-exe-linux-{x86_64,aarch64}-2.43.2.zip` | no published checksum: the archive's `.sig` (`<archive URL>.sig`) with the key and fingerprint from AWS's install guide [S13], verified in every build; the SHA-256 is recorded after the signature verifies | 2.43.3 to 2.43.6 |
| azure-cli | 2.94.0 | 2026-12-01 | `packages.microsoft.com/repos/azure-cli/pool/main/a/azure-cli/azure-cli_2.94.0-1~bookworm_{amd64,arm64}.deb` | the `SHA256` field of that file's entry in `https://packages.microsoft.com/repos/azure-cli/dists/bookworm/main/binary-{amd64,arm64}/Packages` | 2.94.1 (CVE fixes, 2026-12-07) |
| google-cloud-cli | 594.0.1 | 2026-11-21 | `dl.google.com/dl/cloudsdk/channels/rapid/downloads/google-cloud-cli-594.0.1-linux-{x86_64,arm}.tar.gz` | exactly `https://storage.googleapis.com/cloud-sdk-release/google-cloud-cli-594.0.1-linux-{x86_64,arm}.tar.gz`, Google's storage record of the same object (116 and 113 columns in `pins.yaml`). A `HEAD` there returns its MD5, base64, in `x-goog-hash: md5=`, and its size, in decimal, in `x-goog-stored-content-length`. The SHA-256 is the one the coder measures on the archive downloaded over HTTPS from `dl.google.com`, after the MD5 and size match. It is expected to be x86_64 `8fc798fd0638428551f80277a568112d08afcf9cafd967d1cf39ae0918df2a1d`, arm `ab9d36381e5e1de6efb4969ffa71d5c9b4765b7d4a534542dcb0360c062fbbe6`, the values Homebrew's `gcloud-cli` cask records at commit `0e8433d9d5a0fd5fdf1670ec0bcb9c7518b84bcf` [S15] | 595.0.0 (2026-12-08) |
| gh | 2.106.0 | 2026-11-25 | `github.com/cli/cli/releases/download/v2.106.0/gh_2.106.0_linux_{amd64,arm64}.tar.gz` | `https://github.com/cli/cli/releases/download/v2.106.0/gh_2.106.0_checksums.txt` | 2.106.1 (2026-12-04) |
| kubectl | 1.37.3 | 2026-11-25 | `dl.k8s.io/release/v1.37.3/bin/linux/{amd64,arm64}/kubectl` | `https://dl.k8s.io/release/v1.37.3/bin/linux/{amd64,arm64}/kubectl.sha256` | 1.37.4 (2026-12-08) |
| helm | 4.3.2 | 2026-11-13 | `get.helm.sh/helm-v4.3.2-linux-{amd64,arm64}.tar.gz` | `https://get.helm.sh/helm-v4.3.2-linux-{amd64,arm64}.tar.gz.sha256sum` | 4.3.3 (security, 2026-12-06) |
| talosctl | 1.14.7 | 2026-11-24 | `github.com/siderolabs/talos/releases/download/v1.14.7/talosctl-linux-{amd64,arm64}` | `https://github.com/siderolabs/talos/releases/download/v1.14.7/sha256sum.txt` | 1.14.8 (2026-12-09) |
| go | 1.27.4 | 2026-11-10 | `go.dev/dl/go1.27.4.linux-{amd64,arm64}.tar.gz` | the `sha256` of each file in `https://go.dev/dl/?mode=json&include=all` | 1.27.5 (security, 2026-12-08) |

**The `gcloud` checksum (orchestrator decision, round 27, option A).** The SHA-256 values an earlier round put here,
`c6fdba4c…` and `af2086c0…`, don't belong to the versioned 594.0.1 archives (V0, measured). Google's install page is
headed "Install gcloud CLI version 594.0.1", but its table gives those values for the *unversioned*
`google-cloud-cli-linux-{x86_64,arm}.tar.gz`, and the versioned-archives page gives the same values for "the latest
release" [S15]. So the 594.0.1 heading doesn't apply to the versioned archive that this plan pins, and Google's
published gcloud checksums have been wrong before [S15]. V0 (o) records which archive those two values do belong to.
594.0.1 stays, and its trust rests on three things:

- the download over HTTPS from Google's own host;
- Google's storage record of the same object, its MD5 and size, which the coder and QA both compare. MD5 alone would
  be weak; here it only confirms that the HTTPS download is the object Google stores;
- Homebrew's `gcloud-cli` cask at commit `0e8433d9d5a0fd5fdf1670ec0bcb9c7518b84bcf` (2026-11-22, "gcloud-cli
  594.0.1"), cited at that full commit and never at `main`, which moves on with each bump. It records the same
  SHA-256 values for these `dl.google.com` URLs, so these exact bytes were served on 2026-11-22, before the 2026-12-03
  cutoff [S15] (owner decision 2.11, checked by the orchestrator).

The SHA-256 in `pins.yaml` then pins that exact file for every build, and a later re-upload under the same name fails
closed in `fetch.sh`. **This is the standing method for every `gcloud` pin and bump** (owner decision 2.11), since
Google publishes SHA-256 values only for the latest release's unversioned archives. A bump measures the SHA-256,
checks the storage record's MD5 and size for that version, and cites the cask at the full commit that brought in that
version, once an anonymous read of homebrew-cask's commits for `sha=main` and the cask's path shows that commit
(owner decision 2.11, addendum; section 9 item 1).

**Fixtures:** `bad-checksum` pins `fixture-file`, the `kubectl.sha256` file of 1.37.3 from `dl.k8s.io`, with a
wrong checksum on purpose. `young-pin` pins the same file with its correct SHA-256, which the coder measures over
HTTPS; it never builds, because it stops at the gate.

Sources: [S11] to [S20]. kubectl 1.37 matches the Kubernetes of Talos 1.14 (1.37.1 in 1.14.7) [S19]. tflint 0.66.0
supports Terraform 1.17 [S12]. The AWS CLI is above design 3.10's 2.32.0. None of the newer security releases qualifies
for the critical-fix exception (security review): each is a fast-path bump once it is 7 days old (section 9). A pin
that did qualify would be listed with its advisory in `contracts/pin-exceptions.yaml`, which the gate reads (3.5).

### OS packages

The versions are what snapshot `20261123T000000Z` holds for trixie, measured by the coder in V0 (g) and (h) with
3.3's settings in place, on both architectures. The timestamp is the decision, so the versions follow from it.

| Stage | Packages, exactly as the template and the offline install name them |
|---|---|
| `download` (both images) | `ca-certificates=20250419+deb13u1 curl=8.14.1-2+deb13u7 unzip=6.0-29+deb13u1`. `sqv` is already in the base (V0 (m)), so it isn't named |
| final, `go` | `ca-certificates=20250419+deb13u1` |
| final, `infra` | `ca-certificates=20250419+deb13u1`, and `az`'s dependencies, the same `Depends` on both architectures (V0 (h)): `libbz2-1.0=1.0.8-6 libc6=2.41-12+deb13u5 libffi8=3.4.8-2 libgcc-s1=14.2.0-19 libssl3t64=3.5.9-1~deb13u1 libuuid1=2.41.5-0+deb13u1 zlib1g=1:1.3.dfsg+really1.3.1-1+deb13u1`. `az`'s `libssl3` is a virtual package that `libssl3t64` provides, so the pin is on `libssl3t64` |

Every other installed package, dependencies included, comes from the same snapshot (V2.5) and appears in the
manifest (3.6).

### Terraform sample

`required_version = "1.17.3"`; `hashicorp/aws` `6.74.0`, released 2026-11-23 [S21].

### Actions (all pinned by full commit SHA with a version comment)

| Action | Used in | Version | Released | Commit |
|---|---|---|---|---|
| `actions/checkout` | every job | v7.0.1 | 2026-07-20 | `3d3c42e5aac5ba805825da76410c181273ba90b1` (as in `lint.yml`) |
| `actions/upload-artifact` | `build`, `sbom` | v7.0.2 | 2026-10-07 | starts `cf430e0` |
| `actions/download-artifact` | `sbom`, `publish` | v8.0.2 | 2026-10-07 | starts `9000827` |
| `actions/attest` | `publish` | v4.2.2 | 2026-08-04 | starts `1e69f48` |
| `sigstore/cosign-installer` | `publish`, with `cosign-release: v3.1.6` | v4.1.4 | 2026-11-24 (cosign 2026-11-25) | starts `881c63b` |

Sources: [S25] to [S30]. No other action: Syft runs from its pinned image in `sbom` (3.11), so `anchore/sbom-action`
and its run-time script download aren't used. Docker Buildx and the Docker CLI are the runner image's own
(`ubuntu-24.04`); the BuildKit daemon is pinned above.

### Names and settings

- Images: `polycloud-infra` and `polycloud-go`; local tags `polycloud-<image>:local`; published
  `ghcr.io/andreibadescu/polycloud-<image>`, tag `git-<12 hex>-<run id>-<run attempt>`, never moved.
- Containers: dev `polycloud-<id>`; the fixed one-shot names of 3.7. Volumes `polycloud-<id>-dev` and
  `polycloud-<id>-tf`.
- uid and gid 10001 in the images; 65534 for the gate and curl; 65532, the cosign image's own user.

### Memory budget on the Mac (24 GB)

Memory a container VM touches isn't returned to macOS until the container is deleted [S44], so the budget counts each
limit as held until then. Apple advises leaving headroom, because beyond physical memory macOS swaps [S43]; this
budget keeps **2 GB of headroom** outside every limit, for the container services, each VM's own overhead and host
use above the estimate. All figures are estimates.

| Item | CPUs, memory | Held until |
|---|---|---|
| macOS and host apps | about 6 GB | always |
| Headroom | 2 GB | always |
| Builder (`images-build`; `images-build-fixture` runs it at 2 CPUs, 2 GB) | 4, 8 GB | `images-build`'s last line stops it (`images-builder-stop` after a failure, an interruption or `images-build-fixture`) |
| Dev container | 4, 3 GB (`DEV_MEMORY` up to 6 GB) | `dev-down` or `dev-clean` |
| Terraform runs | 2, 3 GB | each run ends (`--rm`) |
| Image tests | 2, 2 GB | each run ends |
| Gate, `cache-init`, curl, cosign, fmt | 1, 256 MB to 1 GB | each run ends |

- **Per package doing container work:** a dev container and one one-shot at a time (make runs them in sequence), so
  at most 3 + 3 = 6 GB.
- **Cap the orchestrator keeps:**
  - at most **2 packages with containers at once**: 6 (macOS) + 2 + 2 × 6 = 20 GB of 24, leaving 4 GB spare;
  - while an image build runs, the building package has run `make dev-down` (its build is its only container work),
    and at most **1 other** package has containers: 6 + 2 + 8 + 6 = 22 GB, leaving 2 GB spare;
  - design section 6 runs up to five packages in step 6, so the others wait for a slot or work without containers.
    Each package runs `make dev-clean` when it finishes, which frees its memory.
- **Adjusting limits, from real shortage only.** The budget stays on the limits, because a VM holds whatever memory
  it has touched. Measured usage doesn't move a limit: `memoryUsageBytes` follows the guest cgroup's
  `memory.current`, which includes page cache that grows towards the limit and is reclaimed under pressure [S52], so a
  build that writes gigabytes of layers reads high whatever it needs.
  - **Raising:** a limit goes up only when a run is OOM-killed: exit status 137, or `oom_kill` above 0 in the cgroup's
    `memory.events` if V0 (d) shows the guest exposes it. A Terraform run's 137 counts only if no other Terraform
    target or `dev-clean` ran in that worktree at the same time (either deletes the running container, which also
    exits 137), and, where V0 (d) found `memory.events`, only if `oom_kill` above 0 confirms it. For the builder, the usual sign is different, because the
    process killed is BuildKit itself: the build ends with `rpc error: code = Unavailable`, `error reading from
    server: EOF` or `resourceExhausted` [S55]. Such an error counts as an OOM kill when the builder's `oom_kill` or
    its boot log (`container logs --boot buildkit`, or the builder name found in V0 (d)) confirms it; otherwise it is
    a builder or network fault. Then the Terraform runs go from 3 to 4 GB (6 + 2 + 2 × 7 = 22 GB normally,
    6 + 2 + 8 + 7 = 23 GB during a build); the image tests from 2 to 3 GB (no change to the cap, since they stay
    below the Terraform runs); the builder from 8 to 12 GB, and then no other package has containers during a build
    (6 + 2 + 12 = 20 GB). Otherwise the builder stays at 8 GB.
  - **Lowering:** the Terraform limit drops to 2 GB only after V5.3 proves it directly (the probe started with
    `--memory 2G` runs `terraform.sh test` through `container exec`, exits 0, and shows no `oom_kill`), and the cap
    rises to 3 packages (6 + 2 + 3 × 5 = 23 GB) only once a fast-path change setting `--memory 2G` in
    `make/terraform.mk` has merged. Until then the file says 3 GB and the cap stays at 2.
  - **Back again:** if a Terraform run is later OOM-killed at 2 GB, by the same test as "Raising" (step 6's identity stacks load more providers than
    the sample), a fast-path change puts the limit back to 3 GB, and the cap returns to 2 packages when it merges.
  - **Information only:** peaks polled with `container stats --no-stream --format json <name>` every 5 seconds,
    keeping the largest `memoryUsageBytes` (the stats show only current use and skip stopped containers [S49]), go
    in the handback, labelled measured. V0 (d) and V2 poll the builder, V5.5 the `tf-test` run.
- `DEV_MEMORY=3G` is the default because each extra gigabyte per dev container comes straight off the cap. A later
  package whose Go builds need more sets `DEV_MEMORY=4G` or `6G` and counts it against the cap.

### Before writing the files, the coder confirms at the source

- every digest above as a multi-arch index for linux/amd64 and linux/arm64, and every action SHA with
  `git ls-remote https://github.com/<action> 'refs/tags/<version>*'` (the peeled `^{}` line if present), run where
  `git` is allowed;
- every checksum from the `checksum_source` the tools table names, in a container (for `gcloud`, the measured
  SHA-256 after the MD5 and size match Google's storage object record, and equal to Homebrew's cask at commit
  `0e8433d9d5a0fd5fdf1670ec0bcb9c7518b84bcf`), and the AWS
  CLI key's fingerprint against AWS's guide (V0 (o));
- that each release date in the tables, and each image comment-line date under the convention above, is on or before
  2026-12-03, with each image date from its config's `created` and its release (the rule above). QA checks the image
  digests, their tags and their dates again at the registry, from the same source (V1.5, V9.5).

If anything differs from these tables, the coder stops and reports instead of choosing another version.

## 5. Skills the coder must load

`dev-containers`, `bare-metal`, `security`, `terraform` and `developer-platform`. On the Mac, only git, make and the
`container` CLI run; never Docker on colima, never Homebrew or a tool installed on the host. Commits follow
`AGENTS.md`.

## 6. Verification

QA works in the worktree on the Mac with git, `/usr/bin/make` (GNU Make 3.81) and the `container` CLI only, after
`container system start` if needed. The one exception is the reach probe's host-side checks (before V4), which QA
alone runs, with tools macOS ships (`nc`, `route`, `defaults`, `netstat`, and `lsof` only to name a process),
read-only (owner decision 2.5); the coder
never runs them. No check waits on the owner. Every container QA starts by hand uses the worktree read-only, if any mount, and
`--network none` unless the step says otherwise. Only one worktree builds images at a time (section 4).

**V0. Spike (coder, stage 1, before writing code; results go in the handback, labelled measured).** On `container`
1.7.1, with the base image:

- (a) a read-only bind of the worktree at `/work` plus a named volume at `/cache`: `touch /work/x` fails; after
  `cache-init`, uid 10001 can create files in `/cache/terraform/plugins`, `/cache/terraform/data/x`, `/cache/go/mod`
  and `/cache/go/build`, and `/cache`, `/cache/terraform` and `/cache/go` are owned by 10001;
- (b) the owner of a fresh volume's root. **Measured (round 25):** `0:0`, mode 755, which is why `cache-init` runs as
  root (3.7);
- (c) a second running container attaching the same volume, expected to fail; and whether a stopped container (run
  without `--rm`, then exited) still blocks a new container on that volume;
- (d) the builder's sizing, recorded rather than assumed: the builder's container name and where `container inspect`
  shows its limits; with a 4 CPU, 8 GB builder running, whether a build with no `--cpus`/`--memory` keeps it or
  recreates it at 2 CPUs and 2 GB; with a 2 CPU, 2 GB builder running, what a build with `--cpus 4 --memory 8G` does
  (`container inspect` during each build shows which); then `builder stop`, `builder delete`, `builder start --cpus 4
  --memory 8G` and a build with the same flags and two `--arch` flags, which must run at 4 CPUs and 8 GB, and the
  peak memory of the `infra` build, polled as section 4 says (information only). Also whether the guest exposes the
  cgroup's `memory.events`, so `oom_kill` can be read, that an OOM-killed run exits 137, and where the builder's
  `oom_kill` and boot log (`container logs --boot <builder>`) can be read. **Measured (round 25):** a build with no
  flags recreated the builder at 2 CPUs and 2 GB; a flagged build kept 4 CPUs and 8 GB; an OOM-killed run exits
  137; the spike build peaked at 846 MB. The `infra` build's peak and the build times are still to be measured
  (here or in V2);
- (e) `container run --arch amd64` on the resulting local image;
- (f) the `container inspect` fields for mounts, resources, ports, network attachments and environment;
- (g) with Tailscale on, as QA will run (QA records the exit node with the probe's conditions), in the base, with 3.3's
  `80polycloud-snapshot` file in place first: `apt-get update`; then `apt-cache policy` of the pinned packages (the
  versions section 4 records); then `apt-get install --download-only` of one pinned package with the network, and
  `apt-get install --no-download` of it with `--network none`, both reading the same file. **Measured (round 25),
  both architectures:** the two `Label` overrides alone fail on a fresh image, because before any `Release` file
  exists apt uses `Acquire::Snapshots::URI::Host::deb.debian.org`, which defaults to HTTPS and fails without CA
  certificates. With 3.3's `Host` line added, `update` works. It also downloads the live indexes from
  `deb.debian.org`, but packages resolve only from the snapshot. **Re-run (round 27), both architectures: passes**
  with the final settings file; every `.deb` downloads only from `snapshot.debian.org`, and the pinned versions are
  section 4's;
- (h) the `az` bookworm `.deb` installing on trixie for both architectures, `az version` working, and
  `AZURE_EXTENSION_DIR` and `AZURE_EXTENSION_USE_DYNAMIC_INSTALL` taking effect. **Measured (round 25):** `az` 2.94.0
  works on trixie, but apt 3.0.4 refuses `apt-get install --no-download … /tmp/azure-cli.deb` ("Internal Error,
  Pathname to install is not absolute"). So 3.3 installs the `.deb`'s pinned dependencies with apt and then the
  `.deb` with `dpkg -i`. The coder records the `.deb`'s `Depends` (`dpkg-deb -f /out/azure-cli Depends`) for each
  architecture, pins each from the snapshot, and re-runs this with that sequence. **Re-run (round 27), both
  architectures: passes.** The `Depends` are the same on both, pinned as section 4 lists them. `az` 2.94.0 installs
  offline through `--no-download` and then `dpkg -i`, `az devops` exits 2 without prompting, and both
  `AZURE_EXTENSION_*` settings take effect;
- (i) in `container build`: `RUN --mount=type=bind,from=...`, `RUN --mount=type=cache`, and `RUN --network=none`
  (inside such a step, `bash -c 'exec 3<>/dev/tcp/1.1.1.1/443'` fails and `/proc/net/dev` lists only `lo`); and a
  build with two `--arch` flags of the final stage's apt steps, with the per-architecture cache ids and
  `sharing=locked` of 3.3, which passes for both platforms and shows that the builder expands `$TARGETARCH` in mount
  options [S51];
- (j) `container image pull`'s architecture flag, and that it limits the pull to that platform;
- (k) `container run --interactive --tty` with stdin from `/dev/null` (no terminal): whether it starts, and what the
  script sees. **Measured (round 25):** it fails to start, so `PAUSE=yes` needs a terminal and every caller without
  one uses `PAUSE=no` (3.7, V8.2);
- (l) the container-side network checks that need no host tool, with Tailscale on: from a throwaway container on the
  default network, one TCP connection to `1.1.1.1` port 443 succeeds (the reach probe's internet control); from a
  `--network none` container the same connection fails and `/proc/net/dev` lists only `lo`. These are recorded, not
  escalated, and name no target of owner-decisions-2 item 4. If the default-network connection fails, the container
  network is broken (section 9 item 14) and the coder stops and reports. The full reach probe, with its host-side
  steps, is QA's (before V4);
- (m) `sqv` present in the base, and the fingerprint it prints when it verifies an AWS CLI 2.43.2 archive against the
  key from AWS's guide (primary key or signing subkey), so `pgp_fingerprint` records that value. **Measured (round
  25):** the fingerprint matched AWS's guide, and `sqv` is in the base;
- (n) `container rm --force` on a missing name: that 1.7.1 accepts `rm`, and the exit status (it fails; the `-`
  prefix ignores it [S42]).

If (a), (d), (e), (g), (h), (i), (l) or (m) fails, the coder stops and reports. (g) and (h) stopped the first spike;
round 25 changed the plan for both, and the round-27 re-run passed. Also measured in round 25: the smallest memory a
container accepts is 200 MiB, below the plan's smallest limit (256M), and every pinned digest and date matched
section 4.

- (o) **every checksum in `pins.yaml` from its `checksum_source` (section 4), on both architectures.** A value that
  differs stops the coder, as section 4 says. Round 27 stopped here: the `gcloud` SHA-256 values this plan once gave
  matched neither 594.0.1 nor 594.0.0. Every other checksum matched. For `gcloud` the coder now:
  - sends a `HEAD` to each exact `checksum_source` URL, decodes `x-goog-hash: md5=` from base64 to hex (busybox
    `base64 -d | od -An -tx1` in `CURL_IMAGE`), and checks it against `md5sum` of the archive downloaded from
    `dl.google.com`, and `x-goog-stored-content-length` against the file's size in bytes;
  - checks that the SHA-256 it measures equals the `x86_64_linux` and `arm64_linux` values of Homebrew's
    `gcloud-cli` cask at commit `0e8433d9d5a0fd5fdf1670ec0bcb9c7518b84bcf`, read from
    `https://raw.githubusercontent.com/Homebrew/homebrew-cask/0e8433d9d5a0fd5fdf1670ec0bcb9c7518b84bcf/Casks/g/gcloud-cli.rb`,
    whose `version` is `594.0.1`: a second record kept outside Google, never read at `main` [S15];
  - before trusting that file, confirms anonymously, in `CURL_IMAGE`, that the commit is on homebrew-cask's `main`, not only in a fork
    (GitHub serves a fork's commits under the upstream's name too). Its SHA must appear in
    `https://api.github.com/repos/Homebrew/homebrew-cask/commits?sha=main&path=Casks/g/gcloud-cli.rb&per_page=100`,
    which lists only commits reachable from `main` (owner decision 2.11, addendum). If it doesn't, the coder stops
    and reports. The file itself is still read at the full commit, never at `main`;
  - records, labelled measured and as information only, which archive Google's published `c6fdba4c…` and
    `af2086c0…` belong to: the unversioned `google-cloud-cli-linux-{x86_64,arm}.tar.gz`, 595.0.0's versioned
    archive, or neither. Nothing depends on the result, so it isn't a stop: option A is the standing method either
    way (owner decision 2.11), and the unversioned file changes with every release.

**V1. Pins and the gate (D2, REPO-4).**

1. `make images-pin-test` exits 0. Its output shows `pin-gate: ok:` for both Containerfiles, and for each gate
   fixture exactly the `--expect` numbers in 3.5's table, each violation with file and line. QA also reads that
   each reported line is the case the table names:
   - `loose-grammar`: eighteen lines, one per case and two for the continuation, including the six `COPY` lines
     outside the list (another pins file, another script, `//`, `/./`, a parent directory, and `COPY --from=download`
     with no `download` stage);
   - `networked-install`: one per line, seven;
   - `unpinned-package`: two, the unversioned `apt-get` package and the `dpkg` line that isn't the exact form;
   - `young-pin` without an exceptions file: `age` five times, for its `pins.yaml` entry, its `FROM` comment line,
     its `APT::Snapshot` timestamp, its `Host` line with another value, and the apt line before the settings `COPY`;
   - `young-pin` with its own `pin-exceptions.yaml`: `age` three times, for the `pins.yaml` entry, the `Host` line
     and the out-of-order line, plus `pin-gate: age exception:` for the base digest and for
     `apt-snapshot@20990101T000000Z`, each with its advisory, and nothing for the ignored module entry.

   So an unlisted pin is still refused, a listed one passes only `age`, and order is never exempt. Both real
   images and `bad-checksum` pass, which shows that `raw-download` doesn't count `curl=<v>` as the word `curl`. The gate on `bad-checksum` with `pin-exceptions-empty-list.yaml` (only
   `exceptions: []`), then with `pin-exceptions-empty-key.yaml` (only `exceptions:`), prints `pin-gate: ok:` both
   times, so both empty forms are accepted (owner decision 2.8).
2. `make images-build-fixture FIXTURE=<f>` exits non-zero for each of the seven gate fixtures. `bad-checksum` runs once
   per architecture, `ARCHS=arm64` then `ARCHS=amd64`, because a two-architecture build cancels the other platform at
   the first failure [S50]. Each run exits non-zero, and its log has `pin-gate: ok:` for the fixture, then
   `fetch.sh: checksum mismatch: fixture-file <arch>` for that architecture: the build failed after the gate passed,
   for the checksum. Then `make images-builder-stop`, and `container ls --all` shows the builder stopped.
3. Reading the Containerfiles, for what the gate can't see:
   - **Order:** 3.3's order holds in each stage. No networked `RUN` follows a `COPY --from=`, or a
     `RUN --network=none` holding anything but `apt-get install --no-download` of versioned packages. Every template 6
     comes before any unpack or installer step, and the final stage's networked apt steps come first.
   - **Apt sources:** every apt command runs after its stage's `COPY` of `80polycloud-snapshot` (the gate checks
     this too), and the final stage's last apt `RUN` deletes it. The base's `debian.sources` is the only apt source
     in each stage. The gate already refuses any `COPY` that isn't one of 3.5's exact lines, however its paths are
     spelled, an offline command naming `/etc/apt` other than the settings file's delete, and `APT_CONFIG`. A source added another way, with `Snapshot: disable` or its own
     `Snapshot: <ID>`, would bypass the snapshot's date [S10].
   - **Settings file:** it holds only 3.5's lines, and its `APT::Snapshot` is `20261123T000000Z`, on or before
     2026-12-03.
   - **Forms:** every line fits 3.5's forms and every networked `RUN` is one of its templates. The gate enforces
     both; QA confirms that the templates cover every networked step 3.3 needs, with none left unused.
   - **Script modes:** `git ls-files -s containers/scripts/fetch.sh containers/scripts/cache-init.sh` shows mode
     100755 for both, since `COPY` keeps the mode and both are run directly (3.4, 3.3).
4. Reading `pins.yaml`: ten tools, each with version, release date (on or before 2026-12-03), source, and for both
   architectures an `https` URL containing the version and a 64-hex SHA-256; `aws-cli` also has its key, fingerprint
   and signature fields. Every `checksum_source` is the one section 4 names. QA re-checks every checksum against it
   in a `CURL_IMAGE` container. For `gcloud`, QA downloads each archive over HTTPS from `dl.google.com`, checks that
   its SHA-256 is the pinned value, and sends a `HEAD` to the exact `checksum_source` URL. It decodes
   `x-goog-hash: md5=` from base64 to hex (busybox `base64 -d | od -An -tx1`) before comparing it with `md5sum`,
   and compares `x-goog-stored-content-length`, a decimal byte count, with the file's size. It also checks that the
   pinned SHA-256 equals the `x86_64_linux` and `arm64_linux` values of Homebrew's `gcloud-cli` cask at commit
   `0e8433d9d5a0fd5fdf1670ec0bcb9c7518b84bcf`, the same raw URL as V0 (o), which shows `version "594.0.1"`: a second
   record kept outside Google [S15]. Before trusting that file, QA confirms anonymously that the commit's SHA appears
   in V0 (o)'s commits list for `sha=main` and the cask's path, so it is on homebrew-cask's `main` and not only in a
   fork. For
   the AWS CLI, QA checks that the build log of V2 shows `fetch.sh: signature ok: aws-cli <arch> <fingerprint>` for
   both architectures, and that the fingerprint and `containers/keys/aws-cli.asc` match AWS's install guide.
5. **Image pins at the registry**, for the Debian base (also `PIN_GATE_IMAGE`), `CURL_IMAGE` and `COSIGN_IMAGE`, and
   in V9.5 for BuildKit and Syft. These are anonymous reads in a `CURL_IMAGE` container (network, no mounts, uid
   65534; it only reads JSON). Each pin passes only if all three hold:
   - **an index:** the pinned digest, fetched from its repository with an anonymous pull token and the index
     `Accept` types (as in 3.13), lists linux/amd64 and linux/arm64;
   - **the tag:** the tag in the comment line resolves to that digest now. If it has moved, QA stops and reports,
     because an earlier mapping can't be confirmed anonymously;
   - **the date:** the comment-line date is on or before 2026-12-03 and equals section 4's rule (owner decision 2.7),
     computed from the same source the coder used. That is the later of the release date that produced the digest,
     checked at its source in section 4 (for the GitHub releases of cosign, BuildKit, Syft and curl-container, the
     release's `published_at` in the public REST API), and the newest `created` that QA reads from the pinned index's
     two platform configs by digest. A `created` before 2000-01-01 counts as absent. Docker Hub's `tag_last_pushed` is
     recorded only as a supporting signal and never decides the check; a correct pin passes even if it was pushed again
     today.

   `CURL_IMAGE` checks its own pin too. That holds because it was pulled by digest from `curlimages/curl`, so only
   the curl team's content answers; the step guards against a wrongly recorded digest or date, not a hostile image.

**V2. Builds (D1, CON-1).**

1. QA first puts the builder back to its defaults: `container builder stop`, `container builder delete`,
   `container builder start` with no flags, then `container inspect` of the builder (name as found in V0 (d)) shows
   2 CPUs and 2 GB.
2. With no dev container of this package running (`make dev-down`), `make images-build`, in the background with its
   output in a log under `$TMPDIR`, exits 0.
3. The log shows the gates first, then the builder deleted and started again; `container inspect` taken during each
   image's build shows 4 CPUs and 8 GB, so no build line recreated it smaller; every step executed (no `CACHED`) for both `arm64` and `amd64`; the builder stopped at
   the end (`container ls --all`).
4. `container image inspect` on `polycloud-infra:local` and `polycloud-go:local` lists both platforms. QA records the
   duration against the estimate in 3.7, the builder's polled peak memory (information only), and whether any step was
   OOM-killed (exit 137 or `oom_kill`), which alone would raise the builder's limit (section 4).
5. **Packages come only from the snapshot (REPO-4).** In the same log, for both images and both architectures,
   every apt `Get:` line for a `.deb` names `snapshot.debian.org`, and `deb.debian.org` appears only on lines for
   index files (`InRelease`, `Packages`, `Translation`). apt's `-q` keeps these per-file lines [S72]. This is what
   makes the snapshot timestamp the release date of every OS package, dependencies included, although `update` also
   fetches the live indexes (3.3). A package already in the Mac's cache mount prints no `Get:` line; it was fetched
   from the snapshot by an earlier step, which this check saw.

**V3. Image tests (D4, D2, CON-1).** `make images-test` exits 0 and prints, for both images and both architectures,
each tool with its version equal to `pins.yaml` (AWS CLI 2.43.2), uid 10001, the cache directories owned by 10001, a
matching package manifest, `az devops --help` refused without a prompt, and the go sample's `go version -m` showing
`GOARCH=amd64` and `GOARCH=arm64`. The manifests list `azure-cli=2.94.0-1~bookworm`.

**The reach probe (QA only, owner decision 2.5).** QA runs it, never the coder: its host-side steps use tools macOS
ships (`nc`, `route`, `defaults`, `netstat`, and `lsof` only to name a process), read-only, which section 6's
opening allows QA alone. QA sets it up before V4.4, which uses it. Since owner decision 2.12 it proves one thing:
the dev container reaches none of the targets below. (QA's qa-1 run already measured that the default network does
reach them, which is why no interactive dev container gets that network.)

- **Conditions:** the Mac on the home LAN and Tailscale on (the realistic case, owner decision 2.3). Recorded with
  every run, all read by QA on the Mac: whether a Tailscale exit node is on (`route -n get default` names a Tailscale
  `utun` interface when one is), the `container` version, the Tailscale version (`defaults read
  /Applications/Tailscale.app/Contents/Info CFBundleShortVersionString`), the date, and that the Mac was at home. The
  result depends on open bugs in both tools [S54], so a later version can change it.
- **Targets:** the four in owner-decisions-2 item 4 (the home router, the homelab node's LAN address and the homelab's
  two tailnet addresses), each with one TCP port that answers from the Mac. Before V4.4, QA chooses it on the Mac:
  for each target, `nc -z -G 3 <address> <port>` on 443, 80, 22, 6443 and 50000 in that order, one attempt each,
  stopping at the first that answers. QA also records, for each target, the interface `route -n get <address>`
  names: the LAN interface or a Tailscale `utun`.
- **The Mac's own services:** a container on the default network also reaches the Mac itself, at the network's
  gateway, for every service that listens beyond loopback [S57]. So QA lists the Mac's TCP listeners with
  `netstat -an -p tcp`, which shows every user's sockets without `sudo`, and keeps the `LISTEN` lines whose local
  address isn't `127.0.0.1` or `::1`. (`lsof` without `sudo` lists only QA's own processes and would miss system
  listeners such as Remote Login's port 22 [S58]; it may name the owner of a port, but it isn't the list.) If there
  are any, one of their ports becomes a fifth target, at the gateway address that the control container (below)
  reads from `/proc/net/route`. If `netstat` prints no Internet section, the Mac's-services result is **inconclusive**, not "no
  listeners" [S58].
- **Privacy:** the addresses and ports are used only in QA's local report under `.work/`, which is gitignored; nothing
  committed, and no handback, names them, since the repository is public.
- **Host-side control:** just before the container run, QA repeats `nc -z -G 3 <address> <port>` from the Mac for each
  item-4 target's chosen port, read-only (a TCP handshake only). A target that answers from the Mac passes the
  control; a homelab target that answers shows the homelab is up. A target with no answering port, or whose control
  fails, makes that target's container result **inconclusive**.
- **Container-side control:** in a throwaway control container on the default network (never a dev container, with
  no worktree and no volume), one TCP connection to `1.1.1.1` port 443 must succeed. That shows the container network
  works, so a failure from the dev container comes from `--network none`. If the control fails, the run is **void**:
  the container network is broken (section 9 item 14), and QA stops and reports.
- **Attempts,** from the running dev container through `container exec`: the internet control, then one TCP
  connection per target to its port, with a 5-second timeout, no data sent, no scan (`bash -c 'exec
  3<>/dev/tcp/<address>/<port>'` under `timeout 5`).
- **Reading the result:** every attempt from the dev container must fail without a connection or a refusal, and
  `/proc/net/dev` lists only `lo`, as owner-decisions-2 item 4 requires. A connection or a refusal (which comes from
  the far end) to any target fails V4.4 and goes to the owner through the orchestrator (owner decision 2.5).
- **Inconclusive targets** (owner decision 2.13): a target with no answering port, or whose host-side control fails,
  and the Mac's-services result when `netstat` prints no Internet section, are recorded as inconclusive. QA lists
  them in its handback. They don't fail or hold V4.4 as long as the two checks that prove there is no network at all
  pass, whatever any target does: V4.8's "no network attachment", and the failed internet attempt from inside the
  dev container.

**V4. The dev container (D3, O1, REPO-7).**

1. Before: `git status --porcelain --ignored --untracked-files=all > $TMPDIR/before`.
2. `make dev-up` exits 0; `container ls` shows `polycloud-<id>` running.
3. `container inspect polycloud-<id>`: exactly two mounts, the worktree read-only at `/work` and the volume
   `polycloud-<id>-dev` at `/cache`; no other host path, so no state, `~/.ssh`, `~/.aws`, `~/.config`, `~/.kube` or
   Docker socket; 4 CPUs and 3 GB; no published ports; no network attachment; an environment equal to the image's
   `ENV` (from `container image inspect`) plus anything the runtime sets (`HOSTNAME`, `HOME`, `TERM`), with no variable
   named `AWS_ACCESS_KEY_ID`, `AWS_SECRET_ACCESS_KEY`, `AWS_SESSION_TOKEN`, `AWS_PROFILE`, `ARM_*`, `AZURE_CLIENT_*`,
   `AZURE_TENANT_ID`, `GOOGLE_APPLICATION_CREDENTIALS`, `GOOGLE_CREDENTIALS`, `CLOUDSDK_AUTH_*`, `GH_TOKEN`,
   `GITHUB_TOKEN`, `TF_TOKEN_*`, `TF_VAR_*`, `SSH_AUTH_SOCK`, `KUBECONFIG` or `TALOSCONFIG`.
4. Inside, through `container exec`: `nproc` prints 5, which is `DEV_CPUS` + 1, since on 1.7.1 `nproc` inside a
   container reports `--cpus` plus one (V0, measured); `grep ' /work ' /proc/mounts` shows `ro`; `/proc/net/dev` lists
   only `lo`; `bash -c 'exec 3<>/dev/tcp/1.1.1.1/443'` fails; and the reach probe (before V4): no target of
   owner-decisions-2 item 4 connects or refuses. V4.4 passes when there is no connection and no refusal, `/proc/net/dev`
   lists only `lo`, the internet attempt fails and V4.8 holds. Inconclusive targets are listed in QA's handback and
   don't fail it (owner decision 2.13).
5. **Write probe,** each failing with "Read-only file system": create `/work/GNUmakefile` and `/work/makefile`; append
   to `/work/Makefile`, `/work/.git` and `/work/containers/images.lock`; create `/work/make/qa.mk`, `/work/.devin/qa`,
   `/work/qa-new-file`, a symlink `/work/qa-link`; `mkdir -p /work/tools/secret-scan/hooks` and `/work/build/x`. Then
   `touch /cache/qa` and `touch /tmp/qa` succeed.
6. On the host: the same `git status` output equals `$TMPDIR/before`, and `test ! -e GNUmakefile` passes.
7. `make dev-shell` opens bash as uid 10001 (QA types `id; exit`).
8. **Nothing turns the network on** (owner decision 2.12): `container inspect polycloud-<id>` shows no network
   attachment. `make -n dev-up` prints its run line with `--network none`, and so do `make -n dev-up
   DEV_NETWORK=default` and `make -n dev-up DEV_NETWORK=host`, unchanged, because no recipe reads such a variable.
   `git grep -n DEV_NETWORK -- make/` finds nothing, and V4.10's allowlist allows no `--network` other than `none` on
   `dev-up`'s container.
9. **Lifecycle:** `container stop polycloud-<id>`, then `make dev-up` works (a stale stopped container is replaced).
   `make dev-down` succeeds twice in a row. With no `-tf` volume yet, `make dev-clean` succeeds twice in a row, and
   `container ls --all` and `container volume ls` show neither the container nor either volume.
10. Every container line that `make -n` prints for every target in `make/containers.mk` and `make/terraform.mk` that
    starts a container (`images-build`, `images-test`, `images-manifest-patch`, `images-pin-test`,
    `images-build-fixture FIXTURE=bad-checksum`, `dev-up`, `terraform-check`, `terraform-fmt-patch` and
    `terraform-lock-patch`, plus the `exec`, `rm` and `volume` lines of `dev-shell`, `dev-down` and `dev-clean`;
    stage 2's two targets are in V9.7), and for the targets CI runs again under `CONTAINER_CLI=docker GITHUB_ACTIONS=true
    RUNNER_ARCH=X64`, passes 3.14's allowlist. QA checks every word on every line against the list and its values,
    the `build`, `builder` and `rm` lines included; only the container's command after a `run` or `exec` image or
    name is exempt. It doesn't search for named flags. So each line mounts only the worktree `:ro` and named volumes,
    and a flag or word that isn't listed fails the check. Each `build` line's `--file` is under
    `$(ROOT)/containers/`, its context is `$(ROOT)/containers`, and nothing follows the context. Each line that mounts
    a volume has `--name`. Every `run` line has `--network none` except the networked lines of `terraform-init` and
    `terraform-lock-patch` (stage 2's two are in V9.7), and each of those has `--rm`, no `--detach` and no
    `--interactive` or `--tty`. Every `exec` line names only `polycloud-<id>`.

**V5. Terraform (D5, REPO-7).**

1. `make terraform-test` exits 0. The output shows `terraform init` for `containers/infra/tests/terraform-sample`
   ("Terraform has been successfully initialized", no backend) and `terraform test` with 2 runs passing.
2. `make -n terraform-test` shows the `cache-tf` line as root with `--network none` and only the volume, the `tf-init`
   line with the worktree read-only and the volume, and the `tf-test` line with `--network none`.
3. **No network, measured:** a probe container named `polycloud-<id>-qa-probe`, started detached with the `tf-test`
   line's flags except `--rm`, the name and the memory, which is `--memory 2G`, running `sleep infinity`, shows no
   network attachment in `container inspect`, only `lo` in `/proc/net/dev`, and a failing
   `bash -c 'exec 3<>/dev/tcp/1.1.1.1/443'`. **The 2 GB proof:** `container exec polycloud-<id>-qa-probe sh
   containers/scripts/terraform.sh test` exits 0, and, if V0 (d) found `memory.events`, `oom_kill` stays 0. Only this
   result lowers the Terraform limit to 2 GB and raises the cap to 3 packages (section 4); QA records it either way.
4. **No state, no credentials:** the env check of V4.3 on that probe; QA then deletes it by name. Afterwards a container
   with only the volume (`--rm`, named `polycloud-<id>-qa-probe`, like every container QA starts by hand on the `-tf`
   volume, one at a time, so the teardown's delete of that name covers a run that ends abnormally) finds no
   `*.tfstate*` and no `*.tfplan*` under `/cache`, and V4.6's `git status` comparison still holds (no `.terraform/` in
   the worktree).
5. `make terraform-validate`, `make terraform-fmt` and `make terraform-check` exit 0. During one `make terraform-test`,
   QA polls `polycloud-<id>-tf-test` with section 4's method and records its peak memory, as information only.
6. **The lock check bites:** in a scratch branch, with the sample's `.terraform.lock.hcl` deleted, `make
   terraform-init` fails naming the directory and the read-only lock mode. QA then restores it with `git checkout`, so
   V5.7 and V5.8 run with the lock; V6.3 deletes it again and recreates it through the patch channel.
7. **A stale Terraform container:** QA leaves a stopped `polycloud-<id>-tf-test` that mounts the `-tf` volume
   (`--network none`, no `--rm`, command `true`); `make terraform-test` then exits 0, and afterwards
   `container ls --all` doesn't show that stopped container.
8. **A planted backend doesn't reach the networked `init`:** every container QA starts by hand here runs with `--rm`,
   `--network none`, uid 10001 and the name `polycloud-<id>-qa-probe`, one at a time. From one that mounts only the
   `-tf` volume, QA writes into the sample's data directory a `terraform.tfstate` whose backend is `http` at
   `http://127.0.0.1:9/qa`, for example
   `{"version":3,"backend":{"type":"http","config":{"address":"http://127.0.0.1:9/qa"},"hash":0}}`.
   - **Control:** a probe with the `tf-init` line's mounts runs `terraform init -backend=false -lockfile=readonly
     -input=false` directly on that data directory, without `terraform.sh`, and fails with "Error refreshing state",
     which shows Terraform reads the planted file.
   - QA plants the file again; `make terraform-init` then exits 0, and afterwards the file is gone.
   - **Read-only directories:** QA plants the file again and sets the sample's data directory to mode 0500; in a
     second run, QA plants it and sets `/cache/terraform/data` to 0500 instead. Each time `make terraform-init` either
     exits 0 with the file gone, or stops with `terraform.sh`'s message naming the directory before any `init`; its
     output never shows "Error refreshing state". QA then restores the modes.
9. `make dev-clean` now removes the `-tf` volume as well, and `container ls --all` shows no
   `polycloud-<id>-qa-probe` (QA deleted it in V5.4; if a session ended before that, the teardown in section 7 deletes
   it first).

**V6. The patch-out channel (O1, "except through git").** In the scratch branch:

1. Break the sample's formatting; `make terraform-fmt` fails and shows the diff.
2. `make -s terraform-fmt-patch > $TMPDIR/fmt.patch`; the 3.9 procedure with the `terraform-fmt-patch` patterns passes:
   both `--numstat` outputs match, `--summary` prints nothing; `git apply --include=...` applies; `make terraform-fmt`
   passes.
3. **A legitimate creation:** with the sample's `.terraform.lock.hcl` deleted again in the scratch branch,
   `make -s terraform-lock-patch > $TMPDIR/lock.patch`; the whole 3.9 procedure with the `terraform-lock-patch`
   patterns passes. QA records the exact `--summary` line (expected ` create <path>` for the plain diff); after
   `git apply --include=...`, `git diff --stat` is empty against the committed lock file, `git ls-files -s` shows mode
   100644, and `make terraform-init` passes again. A second `make -s terraform-lock-patch` prints an empty patch.
4. **Hostile patch outside the set:** QA writes, by hand, a git-format patch that holds a formatting change to the
   sample's `main.tf`, a new `GNUmakefile`, and a new `tools/secret-scan/hooks/pre-commit` with mode 100755. The
   procedure refuses it at step 2 (the `--numstat` outputs differ) and at step 3, and `git status` is unchanged. A
   patch whose target is `.git` is refused by `git apply --check`.
5. **Hostile patch inside the set:** QA writes, by hand, a git-format patch whose only path matches the
   `terraform-lock-patch` patterns, `qa/.terraform.lock.hcl`, created as a symlink (mode 120000) to
   `../../Makefile`, and a second one that only changes the sample's `main.tf` to mode 100755 for the
   `terraform-fmt-patch` patterns. Each passes step 2 and is refused at step 3; `git status` is unchanged.
6. `git apply --numstat --include='*.tf'` on a patch that changes `a/b/c.tf` lists it, showing that `*` matches `/`.
7. QA deletes the scratch branch; `git status` is clean.

**V7. Make conventions (REPO-7).** For `make/containers.mk`, `make/terraform.mk` and `containers/images.lock`, the
repo-skeleton V4 searches (no `#` outside column 1, no line ending in `\`, no `define`, no `$(shell`/`${shell`, no
`$(MAKE)`/`${MAKE}`, no `+` recipe prefix) find nothing; every recipe line is `$(info)`, `@:` or `$(CONTAINER_CLI)`
with a subcommand; no recipe uses `cp`, `--output` or `image save`; `$(wildcard` appears nowhere. `make help` lists
every new target with its description.

- `make help ID='x;touch qa'`, `IMAGE=bad`, `IMAGES=bad`, `ARCHS=x86`, `FIXTURE=nope`, `DEV_CPUS=3`,
  `PAUSE=maybe` and `INFRA_IMAGE='a b'` each stop with the matching message, and `test ! -e qa`
  passes.
- `make -n images-test CONTAINER_CLI=docker GITHUB_ACTIONS=true RUNNER_ARCH=ARM64` prints `docker run` lines with
  `--platform linux/arm64` only; with `RUNNER_ARCH=X64`, `linux/amd64` only; with `RUNNER_ARCH=X86` and no `ARCHS`,
  make stops asking for `ARCHS`.
- `make -n images-build CONTAINER_CLI=docker GITHUB_ACTIONS=true RUNNER_ARCH=X64` prints no `builder` line, and its
  `docker build` lines carry `--no-cache` and `--platform linux/amd64` and no `--cpus`, `--memory` or `--arch`; the
  same holds for `make -n images-build-fixture FIXTURE=bad-checksum` under the same variables, which the `pins` job
  runs.
- Under `CONTAINER_CLI=docker GITHUB_ACTIONS=true RUNNER_ARCH=X64`, every `docker` line that `make -n` prints for the
  targets CI runs (`terraform-check`, `images-build IMAGE=infra`, `images-pin-test`, `images-build-fixture
  FIXTURE=bad-checksum` and `images-test`) uses only the subcommands `build`, `run` or `rm --force`, which Docker has:
  no `delete`, `builder` or `volume` subcommand.
- `make -n images-build` prints every gate line before the first `builder` line, and every `build` line carries
  `--no-cache --cpus 4 --memory 8G`; `make -n images-build-fixture FIXTURE=bad-checksum` prints no `builder` line.

**V8. The pause path and the answer classes (D8 safeguard; stage 2, before any publish).**

1. In a terminal: `make images-public POLYCLOUD_INFRA_IMAGE=ghcr.io/andreibadescu/polycloud-infra@sha256:<64 zeros>
   POLYCLOUD_GO_IMAGE=ghcr.io/andreibadescu/polycloud-go@sha256:<64 zeros>`. These pass the lock-value check. Before
   the first publish the packages don't exist, and after it the digests don't, so each answers 401, 403 or 404. The
   target prints that status and the exact step with `https://github.com/users/andreibadescu/packages/container/...`,
   then waits; Ctrl-C stops it. This proves the pause without touching any real package's visibility.
2. The same with `PAUSE=no` and stdin from `/dev/null`: it prints the step and exits 1, without waiting.
3. `check-public.sh` run directly in `CURL_IMAGE` with `--network none` and the same two references: after its retries
   it prints `registry or network error, not visibility` and exits 2, never the settings step.

**V9. Workflows, static (D6, SEC-2, REPO-4).**

1. `make lint` exits 0 with both new workflows.
2. `git grep -n 'uses:' -- .github/workflows/images.yml .github/workflows/terraform.yml` shows only 40-hex SHAs with
   version comments, each equal to `git ls-remote` for its tag, and no `anchore/sbom-action`.
3. `permissions`: top level `contents: read` in both; no job that can run on `pull_request` has more than
   `contents: read`; `packages: write` only in `build` and `publish`, `packages: read` only in `sbom`; `id-token:
   write` and `attestations: write` only in `publish`; `build`, `sbom` and `publish` run only on `main`; none of
   `pull_request_target`, `workflow_run`, `artifact-metadata` or `secrets.` other than `GITHUB_TOKEN`; no `${{` inside
   any `run:`; every checkout has `persist-credentials: false`; every flag of the `docker buildx build` steps in
   `build` and `build-pr` is one that 3.11 names (`--platform`, `--file`, `--no-cache`, `--provenance=false`,
   `--sbom=false`, the push `--output`, `--metadata-file`, and in `build-pr` `--load` and `--tag`). So there is no
   `--secret`, `--ssh`, `--build-arg` or cache import or export (3.14's notes). Each step's `--file` is
   `containers/$IMAGE/Containerfile`, its context is `containers`, and nothing follows the context. A wider context
   could reach the runner's home, where `docker login` has stored the `packages: write` token.
4. `publish` uses only `actions/download-artifact`, `actions/attest`, `sigstore/cosign-installer` and `run:` steps.
5. The BuildKit and Syft references are digests with their comment lines, and both pass V1.5's registry check (Docker
   Hub); Syft runs with `--network none`,
   `spdx-json@2.3`, `SYFT_SOURCE_NAME=polycloud-$IMAGE-$ARCH`, `SYFT_FILE_METADATA_SELECTION=none` and
   `SYFT_RELATIONSHIPS_PACKAGE_FILE_OWNERSHIP=false`, whose
   names the coder confirmed against Syft 1.57.2's configuration reference [S46]; the `sbom` job checks
   `spdxVersion` and the 16 MiB limit before uploading; the verify types are `slsaprovenance1` and
   `https://spdx.dev/Document/v2.3` in both `publish` and `images-verify`.
6. The `pins` job's `bad-checksum` step requires the non-zero exit, the gate's `ok` line and the mismatch line.
7. With V8.1's stand-in values on the command line
   (`POLYCLOUD_INFRA_IMAGE=ghcr.io/andreibadescu/polycloud-infra@sha256:<64 zeros>
   POLYCLOUD_GO_IMAGE=ghcr.io/andreibadescu/polycloud-go@sha256:<64 zeros>`, which pass the lock-value check),
   every container line that `make -n` prints for `images-public` (with `PAUSE=yes` and `PAUSE=no`) and
   `images-verify` passes 3.14's allowlist, checked word by word as in V4.10: the worktree `:ro` (curl) or no mount
   (cosign), no flag that isn't listed, and each `image pull` line is `image pull --arch arm64 <that reference>`.
   Each of these networked `run` lines has `--rm` and no `--detach`, and only the `PAUSE=yes` curl line has
   `--interactive --tty`. Without those values, on the empty lock, `make -n images-public` and `make -n images-verify` each stop with
   3.13's message and print no container line.

**V10. After the owner pushes (D7, D8; supporting evidence, since pushing is the owner's call).**

1. **Everything read anonymously** (owner decision 2.6), with `CURL_IMAGE` and `COSIGN_IMAGE` as in V1.4 and 3.13, no
   token and no owner step:
   - the run and job conclusions from the public REST API: `repos/andreibadescu/polycloud/actions/runs?head_sha=<the
     pushed commit>`, then that run's `jobs`. The `images` run passes every job; the `terraform` run passes, building
     the infra image in CI the first time. The run gives the date and commit for the lock's comment lines;
   - each index digest from GHCR itself, with `check-public.sh`'s anonymous token: the tag
     `git-<12 hex>-<run id>-<attempt>`, with that image's own attempt (next bullet), from the package's tag list,
     then that manifest's digest. A refused tag list
     means a private package, which is D8's case. Then, as owner decision 2.6 and its addendum say, the orchestrator
     reads the lock lines from the log of each image's chosen `publish` job (step 7) with `gh run view <run id> --log
     --job <job id>`, which its existing `repo` scope covers, and writes them into `.work/dev-images/`. It never runs
     `gh auth refresh` or adds a scope, and doesn't use the package-versions API, which needs `read:packages`. QA
     labels the values relayed, checks that each tag ends in its job's `run_attempt`, runs V10.2 with them, and reads
     the SBOM sizes only after V10.2 passes;
   - **which run and attempt:** QA takes the `images` run for `head_sha` whose jobs all passed (the newest, if a
     dispatch made several). Then, per image, from `actions/runs/<id>/jobs?filter=all`, it takes the `publish (<image>)`
     job that succeeded with the highest `run_attempt`, its job id (for the relay) and the GHCR tag ending in that
     number. Per image, because "Re-run failed jobs" may re-run only one image's `publish`, and a job that isn't re-run
     keeps its earlier attempt and tag;
   - the SBOM sizes from the SBOM attestations in the registry: `cosign download attestation --predicate-type
     https://spdx.dev/Document/v2.3 <index digest>` in `COSIGN_IMAGE`, piped into a `CURL_IMAGE` container run with
     `--interactive --network none --user 65534:65534` and no mounts, where busybox `sed` extracts each bundle's DSSE
     `payload`, `base64 -d` decodes it and `wc -c` counts it. Each document's `name` (`polycloud-<image>-<arch>`,
     from the `sbom` job's `SYFT_SOURCE_NAME`) says which architecture it is. Recorded for both architectures of both
     images, labelled measured.

   If a value has no anonymous source after all, the orchestrator, who is signed in to GitHub on the host, reads it
   with `gh` within the scopes it already has and writes it into `.work/dev-images/`, and QA labels it relayed; QA
   never asks the owner.
2. Before anything is committed, in a terminal as in V8.1 (with `PAUSE=yes` and no terminal, the curl container
   fails to start, V0 (k), which isn't a registry or visibility failure), with the new values on the command line
   (`POLYCLOUD_INFRA_IMAGE=... POLYCLOUD_GO_IMAGE=...`, the digests V10.1 read from GHCR or relayed): `make
   images-public` exits 0 with `public:`
   for both images, followed
   by a successful anonymous `image pull` of each; `container registry list` shows no `ghcr.io` sign-in. Only if a
   package is private does it pause with the step; after the owner does it, Enter, then success.
3. With the same values, now that both packages are public: `make images-verify` exits 0, so the signature, the SLSA
   provenance and both SPDX 2.3 SBOMs verify for each index with the `images.yml` identity on `refs/heads/main`.
4. Only then is the lock update committed (3.10). `make images-verify` with no overrides then passes on the committed
   lock. QA pulls each lock reference again for the other architecture (`--arch amd64`, the flag found in V0 (j)),
   since `images-public` pulled only the Mac's and `container image inspect` lists only platforms held locally [S63];
   `container image inspect` of each lock digest then lists linux/amd64 and linux/arm64. The next `terraform` run
   pulls the lock digest instead of building.

**Evidence map:**

| Item | Proved by |
|---|---|
| D1 | V2 |
| D2 | V1, V3 (manifests) |
| D3 | V4 |
| D4 | V3 |
| D5 | V5 |
| D6 | V9.2 |
| D7 | V10.1, V10.3, V10.4 |
| D8 | V10.2, V8 |
| O1 | V4.3, V4.5, V4.6, V4.10, V9.7, V6 |
| REPO-4 | V1 (V1.1 `age` on tools, image comment lines and the APT snapshot; V1.3 `debian.sources` as the only apt source; V1.4 the tool checksums; V1.5 the image pins at the registry), V2.5 (every package downloaded from the snapshot), V3, V9.2, V9.5 |
| REPO-7 | V4, V5, V6, V7 |
| CON-1 | V2, V3 (both architectures on the Mac), V10.4 (both in CI) |
| SEC-2 | V9.3 and V9.4 (only `GITHUB_TOKEN` and OIDC, no stored secret, no third-party code where tokens are minted), V10.3 (keyless signatures verify) |

## 7. Cost

- **Billable:** nothing. Local builds and containers run on the Mac. GitHub's standard runners, including
  `ubuntu-24.04-arm`, and GHCR are free for public repositories (design S12, S13), and `andreibadescu/polycloud` is
  public (owner decision 2.2); Sigstore's public instance is free.
- **Estimated cost per hour:** $0 (estimate).
- **Spend request:** QA doesn't need one.
- **Teardown:** `container delete --force polycloud-<id>-qa-probe` (ignoring "not found"), then `make dev-clean`, so no
  leftover probe holds the `-tf` volume; `make images-builder-stop` after a failed or interrupted build or a fixture
  build; `container image delete polycloud-infra:local polycloud-go:local` and the helper images (optional, several
  GB). QA's scratch branch is
  deleted in V6. The `digest-*` and `sbom-*` artifacts expire after 7 days; GHCR keeps untagged per-architecture
  images, free for public packages.

## 8. Security

- **Identities and permissions:**
  - On the Mac, nothing has credentials: no `--env`, no host config mounts, no GHCR sign-in (D3, V4, V10.2).
  - In CI, only `GITHUB_TOKEN`, scoped per job: `contents: read` by default and for every job that can run on a pull
    request; `packages: write` in `build` and `publish`, `packages: read` in `sbom`, all on `main` only; `id-token:
    write` and `attestations: write` only in `publish`. Signing is keyless through GitHub OIDC, so there is no signing
    key to store (SEC-2, 0006).
  - `publish` runs only GitHub's own actions and cosign from Sigstore's installer. The SBOMs come from a separate job
    that can't mint OIDC tokens, where Syft runs from a pinned image with no network on a saved tar.
  - Pull requests, from forks or from branches, build and test with a `contents: read` token and never reach `build`,
    `sbom` or `publish`. Fork workflows need approval (design 3.11, `github-settings`).
- **Secrets:** none handled. `docker login` takes the token on stdin; checkouts don't persist credentials; no
  `${{ }}` in scripts.
- **Exposure:**
  - **O1:** the worktree is read-only in every container, writable storage is only named volumes and the container's
    own filesystem, and changes reach the host only as a git patch applied with git's path filter to the target's
    declared paths, refusing mode changes, symlinks, renames and deletions (3.2, 3.9). V4 and V6 measure it, a hostile
    patch included.
  - **Network:** every container is offline except the pinned download steps (3.2 item 4); in image builds, every step
    that runs downloaded code is `RUN --network=none` (3.3), and the networked steps reach only the snapshot,
    `deb.debian.org` (live indexes that `update` fetches and nothing resolves from) and the pinned tool URLs; `dev-up`
    is always offline, and no variable or flag gives it a network (owner decision 2.12). V0 (i), V4.4, V4.8 and V5.3
    measure the offline cases.
  - **Residual:** `terraform-init`, `terraform-lock-patch`, the build steps that only download (`apt-get update`,
    `apt-get install --download-only`, `fetch.sh`), `images-public` and `images-verify` use the default network. In
    each, only a pinned tool runs (Terraform downloading and hash-checking providers it doesn't execute, from a data
    directory `init` empties first so nothing an offline run wrote steers it (3.8), apt, curl,
    BuildKit, cosign), with no credentials.
  - **What that network reaches:** QA (qa-1) measured that the default network reaches the home router, the homelab
    on the LAN and the tailnet, and the Mac's own services. So owner decision 2.12 keeps it out of every interactive
    dev container: only the one-shot download steps above use it, with a pinned tool and no downloaded code. QA's reach
    probe (section 6) now proves that the dev container reaches none of item 4's targets, and V4.8 that nothing can
    turn its network on. Nothing committed names the targets.
  - **Build order:** networked build steps come before any offline step that runs downloaded code (3.3). The gate
    matches each networked `RUN` against its templates, but doesn't check this order; V1.3 checks it by reading, and
    later images do the same (3.14).
  - No ports are published. `cache-init` runs as root, with no network and only the volume.
  - The deploy container's image allows no `az` extension or `gcloud` component install at run time (0010).
- **Supply chain:**
  - bases and every image reference by digest; Containerfiles matched line by line against exact forms, with no
    parsing, no continuation and no parser directive (`grammar`, owner decision 2.9); OS packages exact, from a frozen,
    signature-checked snapshot, with the whole installed set in a committed manifest; every tool by version and
    SHA-256, verified in the build, and the AWS CLI also by its PGP signature in every build; the gate refuses an
    unpinned base, image reference, package or tool, a raw download, and any networked `RUN` that isn't
    byte-identical to one of six templates (`network-run`), or any `COPY` that isn't one of ten exact lines, so no
    other `fetch.sh`, pins file or apt setting can be copied in by any spelling or parent directory (`grammar`), each
    shown by a fixture, and the build refuses a checksum mismatch (V1);
  - every release at least 7 days old, checked by the gate's `age` rule (shown by `young-pin`), and for the helper,
    BuildKit and Syft images outside the gate, by QA at the registry (V1.5). For the OS packages that date is the APT
    snapshot timestamp, a dated pin that `age` also reads. The gate also refuses any apt line before its stage's
    `COPY` of the settings file. `debian.sources` is the only apt source (V1.3), and every package is downloaded
    from the snapshot although `update` also fetches the live indexes (V0 (g), V2.5). The only exception
    is a pin listed with its advisory in `contracts/pin-exceptions.yaml`, which exempts it from `age` alone (3.5);
  - `az` comes from Microsoft's bookworm build, checked only by its pinned SHA-256 from Microsoft's index, because the
    repository key is rejected on trixie;
  - third-party helper images (curl, cosign, BuildKit, Syft) are pinned by digest; curl, cosign and Syft run with no
    credentials, and Syft with no network;
  - the published index is signed, with SLSA provenance and SPDX 2.3 SBOMs verified by cosign (SEC-3 groundwork);
  - credentials-bearing consumers never reuse a dev or test cache, and both the deploy container's `infra` image and
    the `go` image that builds its binaries are the committed lock digests, verified before they were committed,
    through a check make can't override from the command line (3.10, 3.14);
  - the snapshot skips `Valid-Until` on purpose, so the image never takes security fixes newer than the snapshot until
    the pins are bumped (section 9 item 1).
- **Make:** every variable that reaches the host command line is validated against a fixed list or character set at
  parse time (V7); no `$(shell)`, `$(eval)` or `$(MAKE)`; no subcommand writes to a host path; `images.lock` follows
  the lexical rules and is protected by O1.

## 9. Risks and open questions

1. **Security releases younger than 7 days:** helm 4.3.3 (one High and six Medium advisories; eligible 2026-12-13),
   Azure CLI 2.94.1 (CVE fixes; 2026-12-15), Go 1.27.5 (security fixes; 2026-12-15), and the 2026-12-08 Kubernetes and
   gcloud releases. Also three that touch this package's other pins:
   - DSA-6682-1, openssl `3.5.10-1~deb13u1` (13 CVEs, worst High 8.1, needs a malicious QUIC server; eligible
     2026-12-11), and DSA-6693-1, glibc `2.41-12+deb13u6` (8 CVEs, worst High 7.0, needs local control of the
     environment; eligible 2026-12-15) [S62]. `libssl3t64` and `libc6` come from the base image, so the bump moves the
     base digest and the snapshot together, to the first `trixie-<date>-slim` that carries at least those versions,
     once that image and the new snapshot timestamp are 7 days old (the gate's `age` reads both);
   - curl 8.24.0 for `CURL_IMAGE` (19 CVEs, 5 Medium and 14 Low; eligible 2026-12-16) [S62]: the bump moves
     `CURL_IMAGE` to an 8.24.0 index digest whose date by section 4's rule is at least 7 days earlier.

   None qualifies for the critical-fix exception (security review). Recommendation: a fast-path pin bump once each
   is 7 days old. The plan's pins stay as listed. The `gcloud` bump to 595.0.0 (eligible 2026-12-15) uses the
   standing method of section 4 (owner decision 2.11): the measured SHA-256, the storage record's MD5 and size for
   that version, and Homebrew's cask at the full commit that brought in 595.0.0, confirmed to be on homebrew-cask's
   `main`. A value from Google's pages is used
   only if a check like V0 (o)'s shows that it belongs to that version's versioned archive.
2. **The memory cap** (section 4): at most 2 packages with containers at once, or 3 if V5.3's 2 GB proof lets the
   Terraform limit drop; while an image build runs, the building package has no dev container and at most 1 other
   package has containers. Each case keeps 2 GB of headroom, and limits rise only after an OOM kill. It limits design
   section 6's step 6 (five packages); the orchestrator keeps it.
3. **`az` on trixie:** Microsoft builds no trixie package. V0 (h) proves the bookworm `.deb` before coding; if it
   fails, the fallback is a `bookworm-slim` base for `infra` only (Debian 12 LTS until 2028), which is a decision for
   the orchestrator.
4. **`snapshot.debian.org` availability, and cold local builds:** the snapshot is slow at times and rate-limits; apt
   retries, and a failed CI build is re-run. `apt-get update` also fetches the live indexes from `deb.debian.org`
   (V0 (g), measured), so with `--error-on=any` an outage there fails the build too, although nothing resolves from
   those indexes. Every local `images-build` starts cold (3.7), so it depends on every
   upstream each time and takes an estimated 20 to 40 minutes; that is accepted for a correctly sized builder and an
   empty cache on every build. If the snapshot's failures become chronic, the alternative is pinning only what the
   base lacks and accepting rebuild breakage.
5. **The AWS CLI key:** AWS renews its key's expiry from time to time. If `sqv` rejects a signature after the key
   changes, the coder updates `keys/aws-cli.asc` and `pgp_fingerprint` from AWS's guide, as a reviewed change.
6. **Design gap for `cloud-credentials`:** design 3.10 has `tools-build` write `build/bin/` in the worktree. Under O1
   that needs a separate writable bind of `<worktree>/build` that must already exist [S4], or a named volume read
   through `container cp`; either way with no cache a dev or test container wrote (3.14). That package should choose.
7. **`pin-check` interface:** the `images.lock` comment uses `built`, so the project's own images are digest-pinned but
   exempt from the 7-day age; fixtures' `pins.yaml` live under `testdata/`. `pin-check` should cover `--from=`
   references, signed `pins.yaml` entries, and the BuildKit and Syft references in `images.yml`. The gate and
   `pin-check` must accept the same exceptions: the gate reads `contracts/pin-exceptions.yaml` once it exists (3.5),
   in the layout this plan defines, the empty `exceptions: []` included, and ignores entries for pin kinds it doesn't
   read, whose `pin` forms `pin-check` defines. `pin-check` keeps that layout and doesn't
   edit `containers/scripts/pin-gate.sh`; changing the layout is a separate package that owns both files (owner
   decision 2.8).
8. **Named volumes attach to one running container at a time** (third-party reports, confirmed in V0 (c)), and
   `terraform-init` deletes all four `-tf` containers first, running ones included: a second Terraform target in a
   worktree kills the first, whose run ends with exit status 137 and isn't read as an OOM kill (section 4). So
   Terraform targets in one worktree run one at a time, never while another runs in the background. Accepted.
9. **GHCR and the Sigstore bundle format:** `actions/attest` documents GHCR [S26]; `cosign verify-attestation` with the
   bundle format is shown working on registries in [S28]. If GHCR rejects the referrers fallback for cosign's own
   signature, `publish` fails visibly before any lock line exists, and the fix is a fast-path change.
10. **Rosetta** must be installed on the Mac for amd64 builds and runs (`softwareupdate --install-rosetta`); V2 fails
    clearly if it isn't.
11. **Image size:** `infra` is expected around 2 GB unpacked (gcloud and az each bring Python). It is pulled once per
    machine and per CI job; accepted.
12. **The 16 MiB SBOM limit of `actions/attest`** [S25]: the trimmed Syft settings (3.11) are expected to keep each
    SBOM well under it, and the `sbom` job checks the size before `publish` tags or signs anything. If an SBOM still
    exceeds it, the run fails there, with nothing published, and the fix is a fast-path change, such as attesting that
    SBOM with `cosign attest` in `publish`, which has no such limit.
13. **The default network reaches the LAN, the tailnet and the Mac's own services** (QA, qa-1): decided by the owner
    (owner decision 2.12). The dev container's network opt-in is removed, so no interactive dev container ever gets a
    network. The one-shot download steps still use the default network, where only a pinned tool runs and no
    downloaded code does; that is the residual the owner accepted. Later packages install dependencies the same way
    (3.2 item 4).
14. **A broken container network with Tailscale on:** with a VPN on, a container's default network can lose some or
    all egress, intermittently, and a Tailscale exit node breaks container routing in a way that survives turning it
    off or restarting the container system (open issues) [S54]. The symptom is every upstream failing at once (apt,
    `fetch.sh`, Terraform's registry, GHCR, Sigstore) while the Mac itself is online, or the reach probe's internet
    control failing. That is not an upstream outage, so the coder or QA doesn't re-run: they stop and report. The
    owner then turns the exit node or Tailscale off, as decision 2.3 allows, and restarts the container system. If it
    still fails, restoring the route is a host step outside design 2.1, so it is the owner's call.

## Sources

- [S1] Apple `container` 1.7.1 (2026-11-06): https://github.com/apple/container/releases/tag/1.7.1
- [S2] `container` command reference (`run --volume`, `--mount ...,readonly`, `--tmpfs`, `--network`, `--publish
  [host-ip:]host-port:container-port`, `--arch`; `build --arch`, `--cpus`, `--memory`, `--no-cache`; `delete
  --force`, alias `rm`; `exec`): https://github.com/apple/container/blob/main/docs/command-reference.md,
  https://github.com/apple/container/pull/647 and, for `--network none`, https://github.com/apple/container/pull/739
- [S3] Mounts, named volumes (ext4), tmpfs: https://github.com/apple/container/blob/main/docs/volumes.md
- [S4] A bind source must exist and be a directory (`Parser.swift`, "path ... does not exist", "is not a directory"):
  https://github.com/apple/container/blob/main/Sources/Services/ContainerAPIService/Client/Parser.swift
- [S5] Nested mounts: https://github.com/apple/container/issues/1890 and https://github.com/apple/container/issues/2148
- [S6] Volume mount point root-owned, no copy-up: https://github.com/apple/container/issues/690; one running container
  per named volume (third-party report): https://suruseas.github.io/opossum/troubleshooting.html
- [S7] Read-only binds and volumes supported: https://github.com/apple/container/issues/990
- [S8] Multi-platform builds with Rosetta: https://github.com/apple/container/blob/main/docs/multiplatform-images.md
- [S9] Debian images, `trixie-20261123-slim`, Debian 13.8: https://hub.docker.com/_/debian,
  https://hub.docker.com/layers/library/debian/trixie-slim and
  https://github.com/docker-library/official-images/blob/master/library/debian
- [S10] APT snapshots (`Snapshot: enable` default, `--snapshot`, `Acquire::Snapshots::URI` overrides):
  https://manpages.debian.org/trixie/apt/sources.list.5.en.html,
  https://manpages.debian.org/trixie/apt/apt.conf.5.en.html and https://snapshot.debian.org/
- [S11] Terraform 1.17.3: https://github.com/hashicorp/terraform/releases/tag/v1.17.3 and
  https://releases.hashicorp.com/terraform/1.17.3/
- [S12] tflint 0.66.0: https://github.com/terraform-linters/tflint/releases/tag/v0.66.0
- [S13] AWS CLI 2.43.2 (tag 2026-12-02), install guide with the signature check, public key and fingerprint:
  https://github.com/aws/aws-cli/tags and https://docs.aws.amazon.com/cli/latest/userguide/getting-started-install.html
- [S14] Azure CLI 2.94.0 and 2.94.1, supported distributions, no trixie repository, SHA-1 key rejection:
  https://learn.microsoft.com/en-us/cli/azure/release-notes-azure-cli,
  https://learn.microsoft.com/en-us/cli/azure/install-azure-cli-linux?pivots=apt,
  https://github.com/Azure/azure-cli/issues/32069, https://github.com/Azure/azure-cli/issues/32731 and
  https://packages.microsoft.com/repos/azure-cli/dists/
- [S15] gcloud 594.0.1 and 595.0.0. The versioned-archives page lists checksums only for "the latest release", the
  unversioned archives, and the install page, headed "594.0.1", gives the same `c6fdba4c…` and `af2086c0…` for the
  unversioned archives. Older versions stay at `https://storage.googleapis.com/cloud-sdk-release/<archive>`, whose
  XML API `HEAD` returns `x-goog-hash` (base64 MD5) and `x-goog-stored-content-length`:
  https://docs.cloud.google.com/storage/docs/xml-api/reference-headers. Homebrew's `gcloud-cli` cask at commit
  `0e8433d9d5a0fd5fdf1670ec0bcb9c7518b84bcf` (2026-11-22, "gcloud-cli 594.0.1", checked by the orchestrator with
  the GitHub API, owner decision 2.11): `version "594.0.1"`, `x86_64_linux` `8fc798fd…2a1d` and `arm64_linux`
  `ab9d3638…fbbe6`:
  https://github.com/Homebrew/homebrew-cask/blob/0e8433d9d5a0fd5fdf1670ec0bcb9c7518b84bcf/Casks/g/gcloud-cli.rb
  (never at `main`, which has moved on). Google's checksums wrong before:
  https://discuss.google.dev/t/incorrect-google-cloud-cli-sha256-checksum/187994. Release notes and pages, bundled
  Python:
  https://docs.cloud.google.com/sdk/docs/release-notes,
  https://docs.cloud.google.com/sdk/docs/downloads-versioned-archives and
  https://docs.cloud.google.com/sdk/docs/install-sdk
- [S16] gh 2.106.0 and 2.106.1: https://github.com/cli/cli/releases
- [S17] Kubernetes 1.37.3 (2026-11-25) and 1.37.4: https://kubernetes.io/releases/1.37/ and
  https://github.com/kubernetes/kubernetes/releases/tag/v1.37.3
- [S18] Helm 4.3.2 and 4.3.3: https://github.com/helm/helm/releases
- [S19] Talos 1.14.7 (Kubernetes 1.37.1) and 1.14.8: https://github.com/siderolabs/talos/releases/tag/v1.14.7
- [S20] Go 1.27.4 and 1.27.5: https://go.dev/doc/devel/release and https://go.dev/dl/?mode=json&include=all
- [S21] hashicorp/aws 6.74.0: https://github.com/hashicorp/terraform-provider-aws/releases/tag/v6.74.0
- [S22] Terraform test mocks: https://developer.hashicorp.com/terraform/language/tests/mocking
- [S23] Multi-platform builds across native runners, push by digest, `imagetools create --metadata-file`:
  https://docs.docker.com/build/ci/github-actions/multi-platform/ and
  https://docs.docker.com/reference/cli/docker/buildx/imagetools/create
- [S24] BuildKit 0.35.1: https://github.com/moby/buildkit/releases
- [S25] `actions/attest` 4.2.2, `sbom-path` (SPDX predicate type `https://spdx.dev/Document/v<spdxVersion>`, and
  `MAX_SBOM_SIZE_BYTES` of 16 MiB, in `src/sbom.ts`), `push-to-registry`, storage records only for organisations:
  https://github.com/actions/attest/releases, https://github.com/actions/attest/blob/main/README.md and
  https://github.com/actions/attest/blob/main/action.yml
- [S26] Artifact attestations for container images:
  https://docs.github.com/en/actions/how-tos/secure-your-work/use-artifact-attestations/use-artifact-attestations
- [S27] cosign 3.1.6 and `cosign-installer` 4.1.4: https://github.com/sigstore/cosign/releases and
  https://github.com/sigstore/cosign-installer/releases
- [S28] cosign verifying bundle-format attestations, `--new-bundle-format`, `--type` as a short name or a URI, the
  `spdxjson` alias's unversioned type: https://blog.sigstore.dev/cosign-verify-bundles/,
  https://github.com/sigstore/cosign/pull/3889 and https://github.com/anchore/syft/issues/3959
- [S29] Syft 1.57.2 (2026-11-16): https://github.com/anchore/syft/releases/tag/v1.57.2
- [S30] `upload-artifact` 7.0.2 and `download-artifact` 8.0.2: https://github.com/actions/upload-artifact/releases and
  https://github.com/actions/download-artifact/releases
- [S32] curl images: https://hub.docker.com/r/curlimages/curl/tags
- [S34] GHCR visibility and anonymous pulls (design S46, S53):
  https://docs.github.com/en/packages/learn-github-packages/configuring-a-packages-access-control-and-visibility and
  https://docs.github.com/en/packages/working-with-a-github-packages-registry/working-with-the-container-registry
- [S35] `git apply` rejects paths outside the working area unless `--unsafe-paths`; `--include`, `--numstat`,
  `--summary`: https://git-scm.com/docs/git-apply. `--summary` prints ` create <path>` for a new file without a mode,
  and git fills in 100644 only when checking or applying (`summary_patch_list` and the check path in `apply.c`):
  https://github.com/git/git/blob/master/apply.c
- [S36] Azure CLI extensions: dynamic install, `AZURE_EXTENSION_DIR`, the `AZURE_{section}_{name}` variables:
  https://learn.microsoft.com/en-us/cli/azure/azure-cli-extensions-overview,
  https://learn.microsoft.com/en-us/cli/azure/azure-cli-configuration and https://github.com/Azure/azure-cli/pull/14478
- [S37] Syft output format versions (`spdx-json@2.2`, `@2.3`, `@3.0`; the newest is the default):
  https://oss.anchore.com/docs/guides/sbom/formats/
- [S38] apt retries failed downloads 3 times since 2.3.2:
  https://metadata.ftp-master.debian.org/changelogs/main/a/apt/apt_2.6.1_changelog
- [S39] curl `--retry`, `--retry-all-errors`, `--retry-max-time`, `--connect-timeout`, `--speed-limit`:
  https://curl.se/docs/manpage.html
- [S40] Dockerfile `COPY --from` and `RUN --mount from=` take an image when the name isn't a stage; `# syntax=`
  selects a frontend image: https://docs.docker.com/reference/dockerfile/
- [S41] GitHub runner environment variable `RUNNER_ARCH` (`X86`, `X64`, `ARM`, `ARM64`):
  https://docs.github.com/en/actions/reference/workflows-and-actions/variables
- [S42] `stop` and `delete` report not-found containers, `--force` included:
  https://github.com/apple/container/pull/878
- [S43] The builder defaults to 2 CPUs and 2 GiB; deleting the builder reclaims its layer cache; leave CPU and memory
  headroom for macOS, which swaps when overcommitted:
  https://github.com/apple/container/blob/main/docs/resource-usage.md. The page also says a running builder's limits
  change only by stop, delete and start; the 1.7.1 code goes further, see [S53]
- [S44] Memory freed inside a container's VM isn't returned to macOS:
  https://github.com/apple/container/blob/main/docs/technical-overview.md
- [S45] `apt-get install --download-only` and `--no-download`: https://manpages.debian.org/trixie/apt/apt-get.8.en.html
- [S46] Syft configuration: `file.metadata.selection` (`SYFT_FILE_METADATA_SELECTION`) and
  `relationships.package-file-ownership` (`SYFT_RELATIONSHIPS_PACKAGE_FILE_OWNERSHIP`), and owned files still listed
  with `selection: none`: https://oss.anchore.com/docs/reference/syft/configuration/ and
  https://github.com/anchore/syft/issues/2989
- [S47] GNU make: command-line variables override makefile assignments; the `origin` function:
  https://www.gnu.org/software/make/manual/html_node/Overriding.html and
  https://www.gnu.org/software/make/manual/html_node/Origin-Function.html
- [S48] curl 8.23.0 released 2026-10-14: https://curl.se/changes.html
- [S49] `container stats --no-stream --format json` reports current `memoryUsageBytes`, no peak; each call takes two
  samples 2 seconds apart and skips containers that aren't running:
  https://github.com/apple/container/blob/main/docs/command-reference.md,
  https://github.com/apple/container/issues/2144 and
  https://github.com/apple/container/blob/c05a5604/Sources/ContainerCommands/Container/ContainerStats.swift
- [S50] A multi-platform build cancels the other platform's steps at the first failure:
  https://github.com/docker/buildx/issues/3543
- [S51] Cache mounts: the default `id` is the target path, shared by every platform of a build; `sharing` modes;
  per-architecture ids, and variable expansion in mount options: https://github.com/moby/buildkit/issues/2598,
  https://github.com/moby/buildkit/blob/master/frontend/dockerfile/docs/reference.md,
  https://github.com/docker/buildx/issues/549 and https://github.com/moby/buildkit/issues/2016. apt's update cleans out
  list files it didn't fetch (`APT::List-Cleanup`): https://github.com/Debian/apt/blob/main/apt-pkg/update.cc
- [S52] The `container` memory figure follows the guest cgroup's `memory.current`, which includes page cache that is
  reclaimed under pressure: https://github.com/apple/container/issues/1698 and
  https://biriukov.dev/docs/page-cache/6-cgroup-v2-and-page-cache/
- [S53] Every `container build` starts the builder with its own `--cpus` and `--memory` (defaults 2 and 2048 MB), and
  stops, deletes and recreates a builder whose settings differ:
  https://github.com/apple/container/blob/c05a5604/Sources/ContainerCommands/Build/BuildOptions+LinuxBuild.swift,
  https://github.com/apple/container/blob/c05a5604/Sources/ContainerBuild/Builder+Start.swift and
  https://github.com/apple/container/blob/main/docs/container-system-config.md
- [S54] Container egress with a VPN on, intermittent with Tailscale, and container routing broken by a Tailscale exit
  node: https://github.com/apple/container/issues/1307, https://github.com/apple/container/issues/1881,
  https://github.com/apple/container/pull/1882 and https://github.com/tailscale/tailscale/issues/18653. Container
  traffic leaves the Mac as forwarded vmnet NAT traffic, so VPN split-tunnel routes don't reliably apply, and hosts
  reachable only through the VPN can hang from a container: https://github.com/apple/container/issues/2529 and
  https://github.com/apple/container/issues/1519. Tailscale policies deny by default and drop traffic no rule allows:
  https://tailscale.com/kb/1018/acls
- [S55] A builder out of memory ends the build with `Unavailable`, `EOF` or `resourceExhausted` (third-party notes),
  and the builder's boot log: https://suruseas.github.io/opossum/troubleshooting.html and
  https://github.com/apple/container/issues/1159
- [S56] `container run --ssh` and `container build --ssh` forward the Mac's SSH agent; `build --secret` passes a host
  variable or file to the build; `run --env-file` and a bare `--env <name>` copy host values:
  https://github.com/apple/container/blob/main/docs/host-integration.md,
  https://github.com/apple/container/blob/main/docs/command-reference.md and
  https://github.com/apple/container/blob/c05a5604/Sources/ContainerCommands/Build/BuildOptions.swift
- [S57] A container on the default network reaches the Mac at the network's gateway for every service listening
  beyond loopback; only loopback-bound services need `container system dns create --localhost`:
  https://github.com/apple/container/blob/main/docs/host-integration.md
- [S58] On macOS, `lsof` without root lists only the caller's processes; `netstat` lists every user's sockets without
  `sudo`, but printed no Internet section on macOS 27 for a process without Local Network access:
  https://serverfault.com/questions/514003 and https://github.com/mondoohq/mql/pull/13470
- [S59] `docker buildx build` has no `--cpus`, and `--memory` is a hidden legacy flag:
  https://docs.docker.com/reference/cli/docker/buildx/build/ and
  https://github.com/docker/buildx/blob/master/commands/build.go
- [S62] DSA-6682-1 (openssl), DSA-6693-1 (glibc) and curl 8.24.0's advisories:
  https://security-tracker.debian.org/tracker/DSA-6682-1, https://security-tracker.debian.org/tracker/DSA-6693-1 and
  https://curl.se/docs/vuln-8.24.0.html
- [S64] curl-container release `8.23.0_2` (2026-10-28, "bump to alpine 3.24.3"):
  https://github.com/curl/curl-container/releases and
  https://github.com/curl/curl-container/blob/main/CHANGELOG.md
- [S65] Docker Hub's "last pushed" moves when unchanged content is pushed again. On 2026-12-10 the unchanged
  `debian:trixie-20261123-slim` index showed "about 4 hours" on one page and "16 days" on another:
  https://hub.docker.com/layers/library/debian/trixie-20261123-slim and
  https://hub.docker.com/layers/library/debian/trixie-slim; tag schema:
  https://docs.docker.com/reference/api/hub/latest/schemas/tag/
- [S66] `--build-arg NAME` without a value takes the value from the environment, and build arguments persist in the
  image config, its history and max-mode provenance: https://docs.docker.com/reference/cli/docker/buildx/build/ and
  https://docs.docker.com/build/building/variables/
- [S67] Flags that write or read host paths or weaken isolation (as checked by the security review, round 15):
  `run --cidfile`, `--publish-socket`, `--cap-add`, `--virtualization`:
  https://github.com/apple/container/blob/main/docs/command-reference.md and
  https://github.com/apple/container/blob/main/docs/runtime-configuration.md; `publishSocket` removes an existing
  non-socket file: https://github.com/apple/container/blob/main/Sources/Services/ContainerAPIService/Client/Parser.swift;
  hidden `--cache-in` and `--cache-out`:
  https://github.com/apple/container/blob/c05a5604/Sources/ContainerCommands/Build/BuildOptions.swift; Docker:
  https://docs.docker.com/reference/cli/docker/container/run/ and
  https://docs.docker.com/reference/cli/docker/buildx/build/
- [S68] apt's start-up order (`APT_CONFIG`, then `Dir::Etc::Parts`, then command-line options, which win), its syntax
  (case-insensitive names, `{ }` scopes, `//`, `#` and `/* */` comments), `APT::Snapshot`, which `--snapshot` and `-S`
  set, and `-o`, `-c` and `--download-only`: https://manpages.debian.org/trixie/apt/apt.conf.5.en.html and
  https://manpages.debian.org/trixie/apt/apt-get.8.en.html
- [S69] How BuildKit reads a Dockerfile: instructions aren't case-sensitive and leading whitespace is ignored;
  directive keys aren't case-sensitive and may have spaces around `=` (`DirectiveParser.ParseLine`, `DetectSyntax`,
  which also reads `// syntax=` and skips a `#!` line); inside a continuation, comment and blank lines are skipped
  and joining goes on: https://docs.docker.com/reference/dockerfile/,
  https://github.com/moby/buildkit/blob/v0.34.2/frontend/dockerfile/parser/directives.go and
  https://github.com/moby/buildkit/blob/master/frontend/dockerfile/parser/parser.go
- [S70] `apt-get update` exits 0 after transient index errors unless `--error-on=any`:
  https://manpages.debian.org/trixie/apt/apt-get.8.en.html and
  https://bugs.launchpad.net/ubuntu/+source/apt/+bug/1693900; curl's `--remove-on-error` (7.83.0):
  https://curl.se/ch/7.83.0.html
- [S71] How BuildKit reads instruction flags (every leading `--` word, with quotes and `\` removed), `--mount` values
  (CSV, field names in any case, `type` defaulting to `bind`) and `ADD` sources (expanded by its shell lexer):
  https://github.com/moby/buildkit/blob/master/frontend/dockerfile/parser/split_command.go,
  https://github.com/moby/buildkit/blob/master/frontend/dockerfile/instructions/commands_runmount.go and
  https://github.com/moby/buildkit/blob/master/frontend/dockerfile/instructions/commands.go
- [S72] `apt-get -q` leaves out progress indicators but keeps the per-file lines:
  https://manpages.debian.org/trixie/apt/apt-get.8.en.html
- [S63] `container image pull --arch` fetches one platform, and `container image inspect` lists only platforms whose
  content is held locally: https://github.com/apple/container/blob/main/docs/command-reference.md and
  https://github.com/apple/container/blob/c05a5604/Sources/ContainerClient/Core/ClientImage.swift
- [S61] `terraform init -backend=false` uses what was previously initialized: it loads the backend stored in the data
  directory's `terraform.tfstate` and refreshes it, `-reconfigure` included: `internal/command/init_run.go` in
  https://github.com/hashicorp/terraform and https://github.com/hashicorp/terraform/issues/33726
- [S60] A `container` run that ends abnormally survives `--rm` as a stopped container and keeps its volume attached,
  so a new container on that volume fails with "The storage device attachment is invalid" (third-party report):
  https://hex.pm/packages/nerves/1.15.0/files/lib/nerves/artifact/build_runners/container.ex and
  https://github.com/apple/container/issues/1133
