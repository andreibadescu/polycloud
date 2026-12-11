---
name: security
description: "Security knowledge for Polycloud: scope, boundaries, decisions so far and checked facts. Load for any planning, coding, review or testing in this area."
---

# Security

- **Owner:** `security-engineer`.
- **Requirements:** SEC-1 to SEC-9, REPO-5, REPO-7.

## Scope

- Identity and federation, with no long-lived credentials
- Secrets management
- Supply chain: signing, SBOMs, scanning, provenance
- Security admission policies (Kyverno)
- Runtime threat detection and benchmarks

## Not in scope

- Attack simulations (red team) come at the end of the project, after it is built, and follow the rules of engagement (SEC-8).

## Decisions so far

- Foundations: `docs/architecture/foundations.md`, with decisions 0004, 0006, 0007, 0008 and 0010 to 0012 in `docs/decisions/`.
- You are consulted on every plan that touches identity, secrets or exposure.
- The lab is isolated from the personal homelab and from any employer's accounts (SEC-9).
- Terraform for infrastructure as code (skill `terraform`); development work in containers (skill `dev-containers`).
- Nothing billable without an approved spend request. Every cloud resource carries an `expires` tag: `utc-YYYYMMDD-HHMM` for session resources, `idle` for persistent ones (COST-5, 0003).
- `make create-all` builds the whole lab and `make destroy-all` destroys it; every stack joins them through its `stack.yaml`. After 7 days without a session, the idle wipe deletes everything the lab created in the clouds (0005, 0012).
- **The pin gate matches exact lines and parses nothing** (dev-images plan 3.5): every Containerfile instruction is
  one physical line, every networked `RUN` and every `COPY` is byte-identical to a fixed list, and the variable
  parts are tokens from a closed character set. You review a new form or template like a mount (plan 3.14). Why:
  BuildKit's reader can't be mirrored. It takes instructions in any case and indented, `syntax` directives in any
  spelling and as `// syntax=`, continues after `\` plus trailing blanks or CR, joins continued lines with no
  separator and skips comment lines inside them, reads every leading `--` word as a flag in any order with quotes
  and `\` stripped, splits a `--mount` value as CSV with its keys in any case and the last repeated key winning, and
  pulls the image a `--from` names when it isn't a stage. apt reads command-line options (`-o`, `-c`, `--snapshot`)
  after `apt.conf.d`, so a command's start doesn't bound it (BuildKit `parser.go`, `split_command.go`, `bflag.go`,
  `commands_runmount.go`; apt.conf(5)).
- **gcloud checksums** (dev-images plan section 4): Google publishes SHA-256 values only for the latest release's
  unversioned archives, and they have been wrong before. A versioned archive is pinned by the SHA-256 measured on
  its HTTPS download, once Google's storage record matches the file (an anonymous `HEAD` on
  `storage.googleapis.com/cloud-sdk-release/<archive>`: the `x-goog-hash` MD5, base64, decoded before comparing
  with `md5sum`, and `x-goog-stored-content-length`) and Homebrew's `gcloud-cli` cask records the same SHA-256 at
  the full commit that brought in that version. The cask file is read at that full commit, never at `main`, after
  confirming anonymously that the commit is on homebrew-cask's `main` (the commits API with `sha=main` and the
  cask's path lists it), not only in a fork (dev-images plan 3.4 and V0 (o)).

## Checked facts

Checked in December 2026.

- The `rhysd/actionlint:1.7.12` image at the `Makefile`'s digest bundles Alpine 3.23.3 and Python 3.12.12, both
  older than the current releases on 2026-11-14 (actionlint issue #779). The issue is a freshness report and names no
  advisory, and no vulnerability scan of the image has been checked. Run it only as `make lint` does: no network, the
  worktree read-only, user 65534 and no environment (`Makefile`; repo-skeleton plan, section 8).
- **Signing and SBOMs:** cosign 3.1.5 and earlier accepted an attestation as a signature (GHSA-8984-84r5-8mvx, medium),
  and `sigstore/cosign-installer` 4.1.4 installs 3.1.5 by default, so pin `cosign-release` to v3.1.6 or later. That
  advisory exists only as a sigstore/cosign repository advisory, absent from GitHub's global advisory database, so a
  lookup there misses it (measured 2026-12-10). GitHub's SPDX SBOM attestations have the type
  `https://spdx.dev/Document/v2.3`, which cosign's unversioned `spdxjson` alias doesn't match (anchore/syft#3959,
  actions/attest-sbom#145). `actions/attest` refuses an SBOM over 16 MiB, and Syft lists every package-owned file by
  default (`src/sbom.ts`; dev-images plan 3.11). The cosign image is distroless with no shell (only `-dev` has busybox),
  so decode its output in another container (sigstore/cosign#3250, #3361).
- A commit SHA under a GitHub repository's URL can come from a fork, so check that a branch or tag of the original
  repository contains it, for example with the commits API and `sha=main` (GitHub Docs on forks; imposter commits).
- The AWS CLI's PGP key in `containers/keys/aws-cli.asc` expires 2027-07-01 (AWS install guide, aws/aws-cli#10474).
  When AWS renews it, update the key and `pgp_fingerprint` in `containers/pins.yaml` from the guide (dev-images
  plan, section 9 item 5).
- Apple `container` advisories and its minimum version: skill `dev-containers`, "Runtimes on the Mac".
- **HCSEC-2026-64** (HashiCorp, 7 December 2026, updated 8 and 9 December, investigation open): malicious activity in
  HashiCorp's CI from 5 December. HashiCorp says its signing key wasn't exfiltrated and its providers were verified for
  release integrity; Aikido and SafeDep, not the bulletin, report credentials leaving the aws, azurerm and google
  provider repositories' CI. naming-tags pins only releases published before 2026-12-05 and checks each lock's signer
  (skill `terraform`, "Versions"). Read the bulletin's latest update before any lock write or HashiCorp pin, and stop if
  it names Terraform or any HashiCorp provider release as affected, or changes its advice on published releases
  (naming-tags plan section 4, sources H1 to H3).
- **Betterleaks:** `scan.sh` relies on v1.10.1 behaviour measured in the secret-scanning plan (3.3, 3.4 step 8, V0): the
  refusal of a linked worktree whose git directory isn't one of `<common>/worktrees/*`, unless
  `--trust-local-git-config` is given; dropped `GIT_*` variables; colour codes without `--no-color`; no commits-scanned
  line; and exit 1 on a scan error even with findings. A bump measures them again.

## Gotchas

- A writable worktree lets a container redirect the worktree's `.git` file, which host git then follows
  (canonical/workshop#1139). So, through its mounts, a dev container must not be able to change anything the host
  runs, files that don't exist yet included; changes reach the host only through git on the host. `dev-images`
  chose a read-only worktree, named volumes and a git patch the host applies, and limits make recipes to a flag
  allowlist (dev-images plan 3.2, 3.9, 3.14; skill `dev-containers` rule 2).
- Text searches over Makefiles catch mistakes, not deliberate tricks. `$(call shell,...)` runs the built-in without
  the `$(shell` or `${shell` form the searches look for, and `$(call $(v),...)` without the literal name at all (GNU
  make manual, "The call Function"). Text built at run time and parsed by `$(eval)` can do the same (GNU make
  manual, "The eval Function"). Mounts and code review guard against hostile content.
- Tailscale drops packets to ports its policy doesn't allow, so a silent drop can look like isolation. A reach probe
  needs a port the policy allows and a positive control from the Mac (Tailscale ACL docs, 2026-12-10).
