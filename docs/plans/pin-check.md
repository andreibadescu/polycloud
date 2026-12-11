# Plan: pin-check

- **Owner:** security-engineer. **Consulted:** developer-platform-engineer, bare-metal-engineer.
- **Design:** [foundations](../architecture/foundations.md), sections 2.10, 3.1, 3.10, 3.11 and 6; decisions 0001,
  0006 and 0007; the [dev-images plan](dev-images.md) (3.2 to 3.5, 3.7, 3.10, 3.11, 3.14, section 4 and section 9
  item 7) and the [repo-skeleton plan](repo-skeleton.md) (3.2 to 3.4, section 9 item 2); dev-images owner-decisions-2
  item 8 as the brief cites it (`containers/scripts/pin-gate.sh` is never edited here); and
  `.work/pin-check/owner-decisions-1.md`.
- **Decided on 2026-12-10** (`owner-decisions-1.md`): item 1, by the owner, option A: `make pin-check` runs live on the
  Mac with the fenced default network, a named exception to dev-images owner decision 2.12 (3.14, section 8); item 2,
  by the orchestrator: extending pin-check to later pin kinds isn't this package's job (section 9 item 1); item 3, by
  the orchestrator in round 4, option B: in CI only, pin-check sends the job's own `GITHUB_TOKEN` (`contents: read`)
  to `api.github.com` and nowhere else; on the Mac live runs stay anonymous (3.12, 3.14, 3.15, section 8); item 4, by
  the owner: item 3 allowed as a **named exception to REPO-7**, the `AGENTS.md` "Containers" rule, decision 0010 and
  skill `dev-containers` rule 2, which otherwise give credentials only to the deploy container (3.14, section 8).
- **Facts checked** at the sources at the end, December 2026. This package pins no new version: it reuses
  `actions/checkout` v7.0.1 at the commit `lint.yml` pins, and runs in the `go` image digest of
  `containers/images.lock`.

## 1. Goal, requirement IDs, done when

**Goal:** A tool and CI check proving REPO-4 across the repository, outside testdata/ directories (section 3.1), with
its own failing fixtures under tools/pin-check/testdata/, for each of these pin kinds, namely GitHub Actions by full
commit SHA, container bases by digest, OS packages in Containerfiles by exact version, tools in containers/pins.yaml by
version and checksum, Go modules in every go.mod and go.sum, and Terraform and providers in every required_version,
required_providers and .terraform.lock.hcl, with every pinned release at least 7 days old when the check runs, except
entries in contracts/pin-exceptions.yaml that cite a critical vulnerability advisory

**Requirement IDs:** REPO-4, SEC-2

**Done when:**

- D1. in the go container, with recorded release metadata, it fails on one fixture per pin kind named in the goal (an
  action pinned by tag, a base without a digest, an unversioned OS package, a tool without a checksum, a go.mod
  release younger than 7 days, a provider version younger than 7 days or missing from the lock file) and on an
  exception without an advisory, naming the file and the pin each time
- D2. it passes on the repository as it stands, run live in the go container, skipping testdata/ directories as
  section 3.1 says
- D3. a non-compliant fixture placed under a testdata/ directory in another package's path is skipped, and the same
  file outside testdata/ fails
- D4. after the owner pushes to GitHub, its workflow runs on every push and fails the build on a violation

**Paths this package may change:** `tools/pin-check/**`, `contracts/pin-exceptions.yaml`, `make/pin-check.mk`,
`.github/workflows/pin-check.yml`. Nothing else.

**Coder stages.** The package is planned in full but codes in four stages in the same worktree, each fitting one
fresh coder context. Each stage leaves `make pin-check-test` passing.

| Stage | Builds | Verified by |
|---|---|---|
| 1 | V0 first; the CLI, walker, report, `-expect`, recorded metadata, the exceptions file and age engine (3.3, 3.4, 3.11, 3.12 recorded part); actions (3.5); image references in make, workflows and `images.lock` (3.6); `pins.yaml` (3.8); `run.sh test`, `make pin-check-test`, `contracts/pin-exceptions.yaml`; its fixtures (3.13) | V1 (fragment part), V2 for its fixtures |
| 2 | Containerfiles (3.7) and Go modules (3.9), with their fixtures | V2 for its fixtures |
| 3 | Terraform (3.10), with its fixtures | V2 in full |
| 4 | Live metadata (3.12 live part), `run.sh live`, `make pin-check`, the workflow (3.15); the handback proposes the `dev-containers` skill update of 3.14 | V1, V3 to V8 |

## 2. Inputs relied on

- **Design 3.1:** fixtures that break a convention on purpose live under a `testdata/` directory; `pin-check` skips
  every `testdata/` directory and everything outside must pass. `contracts/pin-exceptions.yaml` is this package's,
  read by `pin-check` (and, per dev-images 3.5, by the gate).
- **Design 3.10 and decision 0007:** project tools are Go modules under `tools/<tool>/`, main packages in
  `cmd/<name>/`, built in the `go` image; `tools-build` skips `testdata/`.
- **Design 3.11:** least-privilege workflow permissions, actions pinned by full commit SHA, CI uses the same image
  digests as the Mac.
- **Decision 0006:** the list of pin kinds this package proves, and that a check which only reports keeps the author
  human (no update bot).
- **dev-images (merged):**
  - 3.4: the `containers/pins.yaml` layout, signed entries included;
  - 3.3 and 3.5: the image comment line `# <image>:<tag> released <YYYY-MM-DD>` directly above each `FROM` and helper
    image, dated by section 4's rule (the later of the release and the newest `created` of the two platform configs);
    the APT snapshot `APT::Snapshot "<YYYYMMDD>T<hhmmss>Z";` in the settings file a stage copies to
    `/etc/apt/apt.conf.d/`, which dates every OS package; the exceptions layout and the gate's three `pin` forms;
  - 3.10: `containers/images.lock` with `built` comment lines, digest required but no 7-day age;
  - 3.11: the BuildKit and Syft references in `images.yml`'s `env:`, each with its comment line;
  - 3.7 and 3.14: `RO_RUN`, `GO_IMAGE`, `POLYCLOUD_GO_IMAGE`, the `$(origin ...)` check that keeps an image to the
    committed lock, the flag allowlist (a new networked line is reviewed by the security engineer like a mount), and
    the mount rule;
  - section 9 item 7: cover `--from=` references, signed `pins.yaml` entries and the BuildKit and Syft references;
    keep the exceptions layout, the empty form included; never edit `pin-gate.sh`.
- **repo-skeleton (merged):** the fragment convention and lexical rules (3.2, 3.3); the comment line above each image
  reference in the `Makefile`, which is an interface (3.4, section 9 item 2); `make lint` checks every YAML file
  outside `testdata/` and every workflow.
- **The repository as it stands:** five actions, nine image digests, ten OS packages from one APT snapshot, ten tools,
  two `go.mod` files without dependencies, one Terraform module with one provider (V3 recounts at QA time).

## 3. Approach

### 3.1 Files

| File | What |
|---|---|
| `tools/pin-check/go.mod` | `module github.com/andreibadescu/polycloud/tools/pin-check` and `go 1.27`, nothing else |
| `tools/pin-check/cmd/pin-check/main.go` | The command line (3.3) |
| `tools/pin-check/internal/...` | The readers, rules, age engine and metadata sources, each package with `_test.go` files. Suggested split: `scan`, `report`, `actions`, `images`, `containerfile`, `pins`, `gomod`, `hcl`, `terraform`, `exceptions`, `age`, `meta`; the coder may draw the boundaries differently, but the command line, rules, output and fixtures are fixed |
| `tools/pin-check/run.sh` | The container entry point, modes `test` and `live` (3.14) |
| `tools/pin-check/testdata/<fixture>/` | One repository-shaped tree per fixture, with `metadata.json` and `expected.txt` (3.13) |
| `contracts/pin-exceptions.yaml` | The single line `exceptions: []` |
| `make/pin-check.mk` | `pin-check` and `pin-check-test` (3.14) |
| `.github/workflows/pin-check.yml` | CI on every push (3.15) |

No README, placeholder or other file.

### 3.2 What pin-check guards, and how

- **Two threats.** (1) A mistake in the repository: a pin that is missing, in the wrong form, inconsistent, or younger
  than 7 days, including a bump made too early. (2) Release dates an attacker controls: a commit's time and an image's
  `created` are set by whoever publishes, so a backdated malicious release would look old. pin-check takes each date
  from the server that recorded the release where one exists (GitHub's release record, the registries, HashiCorp's
  release record, the order of Go's checksum database), and uses author-set dates only to make a result stricter,
  never looser.
- **Not in scope:** a committer who deliberately writes something pin-check can't see. Like the `Makefile` searches,
  it catches mistakes, not deliberate tricks; review and the gate guard hostile content (skill `security`,
  "Gotchas"). It **fails closed**: anything in a file it reads that it can't read with certainty is a violation
  (`unreadable`), never a pass, so evading it takes deliberate obfuscation that review sees.
- **No dependencies.** Standard library only, so `go.mod` has no `require`, `replace` or `tool`. Why: `run.sh` builds
  it with `GOPROXY=off` inside the networked live container, so no downloaded code ever runs there (3.14, section 8),
  and its own supply chain is just the pinned Go toolchain. Hence its own small readers for the fixed YAML layouts,
  `go.mod` and HCL.
- **The gate stays.** `pin-gate.sh` is the exact-line guard for `containers/` Containerfiles before every build.
  pin-check reads every pin kind across the repository, checks ages against live data, and accepts the same
  exceptions. For `containers/`, both run.

### 3.3 Command line and output

`pin-check [-root <dir>] [-metadata <file>] [-expect <file>]`

- `-root`, default `.`: the repository root. Paths in the output are relative to it, with `/`.
- `-metadata <file>`: **recorded mode**, with the release facts in that JSON file (3.12) and no network. Without it:
  **live mode**, which reads the sources of 3.12.
- `-expect <file>`: exit 0 only if the lines printed (violations and exception lines) equal the file's lines exactly,
  as sorted lists, duplicates included; then print `pin-check: expect ok: <root>`, otherwise
  `pin-check: expect FAILED: <root>` followed by each differing line prefixed `missing: ` or `extra: `. An empty file
  expects no lines.
- **Today** is the UTC date when the run starts. No flag sets it; unit tests inject a clock.
- **A violation** prints `<path>:<line>: <rule>: <pin>: <detail>`, where `<pin>` is the pin as written (forms per kind
  below) or `-`. Output is sorted by path, line, rule, pin. The detail names the cause in one line; the coder fixes the
  wording, and the fixtures' `expected.txt` files hold it.
- **One violation per pin occurrence:** checks run in the order form, consistency, metadata, age, and the first
  failing one reports. An exceptions entry likewise.
- **Consistency** (an image's comment date, an action's tag): the first occurrence of a pin in output order (path,
  then line) sets the value, and every occurrence whose value differs from that one fails, naming the first. So with
  three occurrences dated A, B and A, only the B one fails.
- **An exception used** prints `pin-check: age exception: <pin> <advisory>`, the gate's form.
- **Last line:** with no violation, `pin-check: ok: actions <n>, images <n>, os-packages <n>, apt-snapshots <n>,
  tools <n>, go-mod-files <n>, go-modules <n>, terraform-modules <n>, providers <n>, exceptions <n> (<mode>)`, each
  `<n>` a count of unique pins (of files for `go-mod-files` and modules for `terraform-modules`); otherwise
  `pin-check: <n> violations (<mode>)`. `<mode>` is `live` or `recorded`.
- **No network:** in live mode, as soon as three lookups in a row have failed to connect (a DNS failure, a refused
  or timed-out connection, not an HTTP status), with at least two different hosts among them, pin-check stops looking
  up, whatever came before and in whatever order it looks things up. Every pin still needing a fact fails `metadata`
  with "not checked: network unreachable", and the last line is `pin-check: network unreachable: no lookup connected
  (live)` if no lookup had connected before, or `pin-check: network lost: <n> lookups had connected, then <k> in a
  row failed (live)` if some had. So nobody reads it as broken pins, and it never hangs through every lookup's
  retries. It exits 1. That is the symptom of the Mac's VPN failure (section 9 item 10), not of an outage.
- **Docker Hub reserve:** Docker Hub answers a metered manifest read with `ratelimit-remaining: <n>;w=<seconds>`, for
  example `76;w=3600` (stage 1 measured `ratelimit-limit: 100;w=3600`, owner-decisions-1 item 5) [S13]. pin-check reads the decimal `<n>` before the `;` (the `;w=...` part may be absent):
  - `<n>` below 40: it stops reading Docker Hub. Each Docker Hub pin still needing a fact fails `metadata` with "not
    checked: Docker Hub pull reserve reached (<n> left)", so a run never spends the pulls the rest of the home network
    needs (section 9 item 3);
  - an empty or malformed value (such as `;w=21600`, which Docker Hub has sent [S27]): it fails closed and stops the
    same way, with "not checked: Docker Hub pull count unreadable";
  - no header at all: the read isn't metered, as for an unlimited address such as GitHub's hosted runners [S26,
    S27], so there is nothing to check and reading goes on.
- **Exit status:** 0 with no violation, 1 with any (or an `-expect` mismatch), 2 for a usage error, an unreadable root
  or a malformed metadata file.

| Rule | Fails when |
|---|---|
| `action-sha` | an action isn't pinned by a 40-hex commit with a version comment, or its tag doesn't resolve to that commit (3.5) |
| `image-digest` | an image reference isn't `<repo>@sha256:<64 hex>`, or the digest isn't a linux/amd64 and linux/arm64 index (3.6) |
| `image-comment` | the comment line above a pinned image is missing, malformed or inconsistent (3.6) |
| `os-package` | an OS package isn't pinned and dated as 3.7 requires |
| `tool-pin` | a `pins.yaml` entry is incomplete or misdated, or a Containerfile downloads with `ADD` (3.7, 3.8) |
| `go-module` | a `go.mod` or `go.work` breaks 3.9 |
| `go-sum` | a `go.sum` line is missing, malformed or differs from Go's checksum database (3.9) |
| `tf-version` | a `required_version` breaks 3.10 |
| `tf-provider` | a `required_providers` entry breaks 3.10, or a provider a module uses has no entry |
| `tf-lock` | a `.terraform.lock.hcl` breaks 3.10 |
| `tf-module` | a `module` source isn't a local path 3.10 accepts (remote, leaving the root, through `testdata` or a symlink), or `module` calls form a cycle (3.10) |
| `age` | a pinned release is younger than 7 days and no valid exception lists it (3.11) |
| `exceptions` | `contracts/pin-exceptions.yaml` breaks 3.11 |
| `metadata` | a release fact can't be obtained: a lookup failed, a host isn't supported, a response didn't match its digest, or recorded metadata lacks the pin (3.12) |
| `unreadable` | pin-check can't read something with certainty (each case below) |

### 3.4 Which files it reads

It walks from the root without following symlinks and **skips every directory named `testdata` at any depth** (design
3.1), every `.git` and `.terraform`, and `.work` and `build` at the root. It reads only these files:

| Files | Section |
|---|---|
| `.github/workflows/*.yml` and `*.yaml` at the root; `action.yml` and `action.yaml` anywhere | 3.5, 3.6 |
| Build files anywhere: a name that, compared in any case, is or ends with `containerfile` or `dockerfile`, or starts with `containerfile.` or `dockerfile.` (so `Dockerfile`, `dockerfile`, `ci.Dockerfile`, `ciDockerfile`, `Containerfile.go`), a superset of the names GitHub's runner builds [S28] | 3.6, 3.7 |
| `Makefile` and `make/*.mk` at the root | 3.6 |
| `containers/images.lock` | 3.6 |
| `containers/pins.yaml` | 3.8, and as the pinned Go and Terraform versions (3.9, 3.10) |
| `go.mod`, `go.sum`, `go.work` anywhere | 3.9 |
| `*.tf`, `*.tf.json`, `.terraform.lock.hcl` anywhere | 3.10 |
| `contracts/pin-exceptions.yaml` | 3.11 |

A file with one of these names that is a symlink, larger than 1 MiB, or holds a CR byte fails `unreadable`. Nothing
else is read: not docs, scripts or other YAML, so a doc that quotes an unpinned example doesn't fail.

### 3.5 GitHub Actions

- **Lines:** in the workflow and action files, every line whose text after optional leading blanks and an optional
  `- ` starts with `uses:`. The value may be wrapped in matching `"` or `'`. Any other line, comment lines aside, in
  which the word `uses` (at the start of the line's text or after a blank, `{`, `,`, `"` or `'`) is followed by an
  optional quote and `:` fails `unreadable`: a quoted key or flow style. So `causes:` doesn't match.
- **Forms:**
  - `./<path>` and `$/<path>`: a local action, repository code that pin-check reads where it lives. `$/` is GitHub's
    same-repository form (since 2026-07-30; it resolves like `./` from the repository root, at the running commit)
    [S30]. Both resolve from the root; one whose path leaves the root, has a `testdata` component or passes through
    a symlink fails `action-sha`, because pin-check never reads what is there (3.4) while CI would run it;
  - `docker://<image>`: an image reference, under 3.6's rules. The runner matches the prefix in any case [S28];
    pin-check takes only lowercase `docker://`, and another case fails `image-digest`;
  - `<owner>/<repo>[/<path>]@<ref>`: `<ref>` must be 40 lowercase hex, and the line must end in a version comment,
    `#` then one space then the tag (`[A-Za-z0-9._/+-]+`). Otherwise `action-sha`. `${{` anywhere fails
    `unreadable`.
- **Pin:** `<owner>/<repo>@<ref>` (the path dropped: the release is per repository). An occurrence of the same
  commit with another tag than its first occurrence fails `action-sha` (consistency, 3.3).
- **Release facts (3.12):** the tag must resolve, in the action's own repository, to the pinned commit (peeled if
  annotated); a commit reached through the upstream repository's own tag can't be a fork's imposter commit (skill
  `security`). The date is the later of the GitHub release's `published_at` and the commit's committer date: the
  release record is server-side, and the commit date catches a tag moved to a fresh commit. No GitHub release for
  the tag fails `metadata`.

### 3.6 Image references

- **Canonical pin:** `<repo>@sha256:<64 lowercase hex>`, where `<repo>` is `<host>/<path>`: `<host>` is DNS labels of
  `[a-z0-9-]` with at least one `.` and an optional `:<port>`, and `<path>` is components `[a-z0-9]+([._-][a-z0-9]+)*`
  joined by `/`. No tag in the reference: the tag lives in the comment line. A tag is
  `[A-Za-z0-9_][A-Za-z0-9_.-]{0,127}`. A `docker.io` reference needs at least two path components, so an official
  image is `docker.io/library/<name>`: Docker Hub's registry API serves official images only under `library/` [S20],
  and pin-check doesn't rewrite references. `docker.io/<name>` fails `image-digest`.
- **Comment lines,** directly above the line that holds the pin:
  - `# <repo>:<tag> released <YYYY-MM-DD>`, the dated form for every third-party image;
  - `# <repo>:<tag> built <YYYY-MM-DD> from <40 hex>`, only for the project's own images, whose `<repo>` starts with
    `ghcr.io/andreibadescu/polycloud-` (dev-images 3.10). They need the digest and no age. `built` above any other
    image fails `image-comment`, so it can't skip the age;
  - `# <repo>: not published yet`, only in `images.lock`, above an empty value.
  In make files and Containerfiles the comment starts in column 1 (the lexical rules and the gate's form). In YAML its
  indentation equals that of the next line's first character (for `- uses:`, the `-`).
- **Where pins are:**
  - **Containerfiles:** `FROM` and `--from` (3.7).
  - **`Makefile`, `make/*.mk`:** a pair is the comment line and `<NAME> := <pin>` (or `=`, `?=`), `<NAME>` being
    `[A-Z][A-Z0-9_]*`.
  - **Workflows and action files:** the comment line and `<key>: <pin>`, or `uses: docker://<pin>`. The reader gives
    each `key:` line a path from the keys above it with less indentation (block style; a `- ` item adds `[]`; the
    lines of a block scalar, after `key: |` or `key: >`, are its content, not keys). The
    image positions are exactly `jobs.<job>.container` with a value on its line, `jobs.<job>.container.image` and
    `jobs.<job>.services.<id>.image`, where the value on the same line must be a canonical pin (else `image-digest`,
    host-less names like `node:24` included); and, in action files, `runs.image`, whose value must be
    `docker://<canonical pin>` (lowercase prefix; the pin is the part after it, as for `uses: docker://`) or a local
    Dockerfile path, the only two forms GitHub's runner accepts [S24]. A **local path** is relative, resolves from the
    action file's directory to a place inside the root with no `testdata` component, and names an existing regular
    file, not a symlink, whose name is one of 3.4's build-file names, so 3.7 reads it. Every other value fails
    `image-digest`: a bare reference, canonical or not, `docker://` in another case, a missing file, or a name 3.4
    doesn't read. A block-form `jobs.<job>.container:` (empty on its line, then indented lines) is an image position
    too: it must hold an `image:` key with a canonical pin, checked as above, and an indented scalar instead, or a
    mapping with no `image:`, fails `image-digest` (fail closed, 3.2; owner-decisions-1 item 7). A pin's comment line
    goes above at the key's indentation. An empty value, a flow collection,
    an alias or a block scalar in an image position fails `unreadable`. Other keys named `image` (a matrix entry such
    as `- image: infra`) aren't image positions. Any other `<key>: <pin>` line (an `env` entry) is a pair through the
    rules below.
  - **`containers/images.lock`:** only comment lines of the two `images.lock` forms and `POLYCLOUD_<NAME>_IMAGE :=`
    lines with a canonical pin of an own image or, under `not published yet`, nothing. Anything else fails
    `image-comment`.
- **Rules in make, workflow and action files,** on lines that aren't comments:
  1. every `<repo>@sha256:<64 hex>` must be the pin of a pair, with a valid comment line naming the same `<repo>`
     (else `image-comment`); a reference with both a tag and a digest fails `image-digest`;
  2. every `<repo>:<tag>` without a digest fails `image-digest`;
  3. every comment line of the dated or built form must be followed by its pin (else `image-comment`);
  4. checked before 1 and 2: a token that starts at a recognised position (below), begins with a valid `<host>/`
     and contains `$` (a make or shell variable, or `${{`) fails `unreadable`, naming it, whether or not a `:` or
     `@` falls inside the token: an image assembled from variables, such as `docker.io/kindest/node:$(K8S_VERSION)`,
     `ghcr.io/x/y@$(DIGEST)` or `factory.talos.dev/metal-installer/$(TALOS_SCHEMATIC):$(TALOS_VERSION)` (whose token
     ends at the first `)`), can be neither pinned nor dated.

  A reference or token is recognised only where it starts at the line start or after a blank, `"`, `'`, `=`, `(` or
  `,`, and it ends at a blank, a quote, `)`, `,` or the end of the line, which also ends a tag or a digest (so
  `:v$(X)` is caught by rule 4). So a URL such as `https://github.com/...` never counts, `$REGISTRY/...` and
  `${{ env.REGISTRY }}/...` start with `$`, not a host, and `ghcr.io/...@sha256:<digest>` or `...@sha256:%` in make's
  error messages and `patsubst` isn't a reference. Host-less references in make files (`alpine:3`) aren't recognised:
  the convention is that every external image is written with its host, which review keeps.
- **Consistency:** an occurrence of a digest whose comment date differs from its first occurrence's fails
  `image-comment` (3.3).
- **Pin and date:** the pin is `<repo>@sha256:<hex>`; the date is the comment line's. With release facts (3.12): the
  digest must be an index (an OCI index or a Docker manifest list, 3.12's media types) listing linux/amd64 and
  linux/arm64 (else `image-digest`, CON-1), and for a `released` pin,
  each platform config's `created` from 2000-01-01 on must be on or before the comment date (else `image-comment`),
  owner decision 2.7's rule as far as a machine can check it. **Matching a platform:** an index entry is linux/amd64
  or linux/arm64 by its `platform.os` and `platform.architecture` only, whatever its `variant` (Debian's index gives
  arm64 as `variant: v8`) [S12]. Entries for any other platform, `unknown/unknown` attestation entries included, are
  ignored. If an architecture appears more than once, the first such entry in the index's order counts, and only its
  config is read. pin-check doesn't check that the tag still points at the
  digest: publishers re-push tags (repo-skeleton section 4), and the digest is what runs.

### 3.7 Containerfiles

**Reading.** Physical lines split on LF.

- A comment line has `#` as its first non-blank character. One that looks like a parser directive (`#`, optional
  blanks, a word, optional blanks, `=`) fails `unreadable`, wherever it is: `# syntax=` names an unpinned frontend
  image, and `# escape=` changes the continuation character [S17].
- A non-comment line whose last non-blank character is `\` continues: drop the `\` and the blanks after it, and append
  the next physical line unchanged, with no separator; comment and blank lines inside a continuation are dropped, as
  BuildKit does. A logical line reports its first physical line's number.
- The instruction is the first word, in any case. `ONBUILD` fails `unreadable`; so does `<<` in a `RUN`, `COPY` or
  `ADD` line (a heredoc).
- **Build context**, for resolving `COPY` sources: `containers/` for a file at `containers/<dir>/Containerfile` (the
  convention of `make/containers.mk` and `images.yml`), otherwise the Containerfile's own directory. Another
  convention is a later increment's to add (section 9 item 1).
- **Resolving a path** inside the image (owner-decisions-1 item 14), defined once and used everywhere 3.7 resolves
  one (the apt rules' destinations, mount targets, the `WORKDIR` rule and the `dpkg` comparison): a relative path is
  joined to the effective `WORKDIR`, then Go's `path.Clean` is applied, so `//`, `/./` and `..` are all removed. The
  effective `WORKDIR` is the stage's or its chain's last `WORKDIR`, itself resolved the same way against the one
  before it, starting at `/`.

**Bases.** `FROM [--platform=<value>] <image> [AS <name>]`. Another flag fails `unreadable`; so does `$` in `<image>`.
An `<image>` equal to an earlier stage's name (any case) or `scratch` pins nothing. Otherwise it must be a canonical
pin (else `image-digest`, pin as written), with the comment line of 3.6 on the physical line directly above
(else `image-comment`).

**`COPY` and `ADD` arguments** (fix rounds 13 and 14). In every Containerfile, and before every source and
destination check (`--from`, the `ADD` rule below, the `$` and quote rules, and the apt rules of the OS-package
section), each `COPY` and `ADD` is read once into sources and a destination. Leading words starting with `--` are
flags. If the rest starts with `[`, the whole rest is decoded as a JSON array of at least two strings, the last being
the destination and the others the sources. Anything starting with `[` that doesn't decode so fails `unreadable`,
although BuildKit would fall back to the shell form, so a source or destination is never misread. Otherwise the rest
splits at blanks (shell form). Every check then sees the same decoded strings, whichever form was written. In any
Containerfile, an `ADD` source holding `$`, `"`, `'` or `\` fails `unreadable`: it could name a URL or a Git source
once BuildKit expands it. Such a source gets only that `unreadable` line and no other `ADD` check, so
`ADD "git@github.com:o/r.git" /src` reports `unreadable`, never `tool-pin` as well.

**`--from`.** `COPY --from=<x>` and `from=<x>` in a `RUN --mount=` option: an earlier stage name or a stage index
(digits) is fine; `$` in `<x>` fails `unreadable`; anything else is an image and needs a canonical pin with the comment
line directly above the instruction.

**`--mount` values** (fix round 19). In every Containerfile, a `RUN --mount=<value>` holding `"` fails `unreadable`:
BuildKit decodes the value as CSV, so a quoted field such as `"target=/etc/apt/x"` would hide its key. Otherwise
the value splits at `,` into `<key>=<value>` fields. A key, as written, that isn't plain ASCII letters
(`[A-Za-z]+`) fails `unreadable`: BuildKit's flag reader strips `'` quotes and `\` escapes before it splits, so
`'from'=`, `fr\om=` or `'dst'=` would be a real key to BuildKit (owner-decisions-1 item 11). The value rules stay as
they are. Keys then compare case-insensitively, as BuildKit lowercases them: `target`, `dst` and `destination` for the apt rules and the `unreadable` rule; `from` for the `--from` rule
above; `source` and `src` for the `dpkg` form. So `TARGET=`, `Dst=` and `FROM=` get the same checks as their
lowercase forms.

**`ADD`.** A decoded source, in either form, with `://`, or of the SCP-style Git form `<user>@<host>:<path>` for
any user (`git@` included; matched as `^[^/:@]+@[^/:]+:`, failing closed on a local name of that shape), fails
`tool-pin`: downloads go through `containers/pins.yaml` (owner-decisions-1 item 9).

**`RUN`.** Leading words starting with `--` are flags. The command is the rest; a command starting with `[` is JSON
form, decoded as an array of strings (else `unreadable`) and joined with spaces. The command splits into simple
commands at `&&`, `||`, `;`, `|`, `&`, `(`, `)` and newlines, and each into words at blanks.

- **Command word:** skip leading `NAME=value` words; then `env` with its `NAME=value` and `-` words, or one of `sudo`,
  `exec`, `command`, `nice`, `nohup`, `time` with its `-` words. The next word is the command; its name is the text
  after its last `/`.
- **Package managers:** `apt-get`, `apt`, `aptitude`, `dpkg`, `apk`, `dnf`, `yum`, `microdnf`, `tdnf`, `zypper`,
  `pacman`, `rpm`. Any other word of a simple command that, with `'` and `"` removed, is one of these names or ends in
  `/bin/<name>` or `/sbin/<name>` fails `unreadable` (`xargs apt-get`, `sh -c 'apt-get ...'`).
- In a package-manager command, a word holding `'`, `"`, `` ` ``, `$`, `\`, `*`, `?`, `[`, `{`, `<` or `>` fails
  `unreadable`.
- **`apt-get` and `apt`:**
  - options allowed, anywhere in the command: `-q`, `-qq`, `--quiet`, `-y`, `--yes`, `--assume-yes`,
    `--no-install-recommends`, `--no-install-suggests`, `-d`, `--download-only`, `--no-download`, `--error-on=any`.
    Any other `-` word fails `os-package`, because `-o`, `-c`, `-t`, `-S`, `--snapshot`, `--target-release` and
    `-f` change the sources, the snapshot or the versions [S18];
  - the subcommand is the first other word. `update`, `clean`, `autoclean`, `remove`, `purge` and `autoremove` need
    nothing more. `install`, `reinstall` and `download` need at least one package, and every other word must be
    `<name>=<version>`, `<name>` `[a-z0-9][a-z0-9+.-]+` and `<version>` `[A-Za-z0-9.+~:-]+`; else `os-package`, pin
    the word. Any other subcommand (`upgrade`, `dist-upgrade`, `full-upgrade`, `build-dep`, `satisfy`, `source`, ...)
    fails `os-package`;
  - **the date:** a stage with an `install`, `reinstall` or `download` needs an earlier line in the same stage
    `COPY <src> /etc/apt/apt.conf.d/<file>` (flags `--chown` and `--chmod` allowed; `--from` doesn't count), whose
    `<src>` resolves in the build context to a file holding exactly one line `APT::Snapshot "<YYYYMMDD>T<hhmmss>Z";`.
    Without it, the stage's first such line fails `os-package`; a malformed file fails `os-package` at that file. The
    pin is `apt-snapshot@<YYYYMMDD>T<hhmmss>Z`, reported once per settings file at its `APT::Snapshot` line, dated by
    the timestamp's date (dev-images 3.3). Decided in fix round 10, failing closed:
    - **`<file>` must be a name apt reads:** not starting with `.`, and either `[A-Za-z0-9_-]+` with no extension or
      `[A-Za-z0-9_.-]+` ending in `.conf`. apt skips any other name in `apt.conf.d`, dot-files included [S21, S34],
      so such a `COPY` dates nothing and fails `os-package` ("apt ignores this file name"). `80polycloud-snapshot`
      passes;
    - **the settings file is read strictly, as the gate reads it** (dev-images 3.5): it may hold only the lines
      dev-images 3.3 names, each byte for byte and on its own line: `APT::Snapshot "<YYYYMMDD>T<hhmmss>Z";` once,
      `Acquire::Check-Valid-Until "false";`, and the three `Acquire::Snapshots::URI` overrides with exactly 3.3's
      values. Any other line fails `os-package` at that line, so apt's block form (`APT { Snapshot ...; };`),
      `#include`, `#clear`, comments, a second snapshot in any case, or another URI can't get past it. A later
      Containerfile that needs other apt settings extends this rule in a reviewed change;
  - **nothing else may change apt's configuration** in a stage with any `apt-get` or `apt` line, or that date would
    no longer hold: apt reads `/etc/apt/apt.conf.d/` in sorted order, so a later `APT::Snapshot` wins, a source's own
    `Snapshot:` line overrides it, and `APT_CONFIG` replaces the whole configuration [S21]. Each of
    these fails `os-package` at its line, anywhere in the stage:
    - a second `COPY` to `/etc/apt/apt.conf.d/`, so exactly one settings file dates the stage;
    - any other `COPY` or `ADD` whose destination, resolved (above), is `/`, `/etc`, `/etc/apt` or under
      `/etc/apt/`;
    - a `RUN` word, flags included, that contains `/etc/apt` with `'` and `"` removed, except in the two simple
      commands `rm -f /etc/apt/apt.conf.d/docker-clean` (Debian's hook that deletes downloaded archives,
      dev-images 3.3) and `rm -f <the settings file's destination>`;
    - a `RUN --mount=` option whose `target` (or its aliases `dst` and `destination`), resolved (above), is `/`,
      `/etc`, `/etc/apt` or under `/etc/apt/` (owner-decisions-1 item 10b);
    - a `RUN` whose effective `WORKDIR` (resolved, above) is `/etc/apt` or under it, unless
      each of its simple commands is one of the two `rm -f` commands above (owner-decisions-1 item 10b);
    - `APT_CONFIG` in an `ENV` or `ARG` line or in a `RUN` word;
    - an `apt-get` or `apt` line after `rm -f <the settings file's destination>`, the later simple commands of the
      same `RUN` included: from there apt would read the live archive, which nothing dates.

    A logical line reports at most one apt-configuration line (fix round 18): `unreadable` if one of its values
    can't be resolved (below), else `os-package` for the first rule above that matches. So
    `RUN --mount=type=bind,source=s,target=/etc/apt/sources.list.d/s true` gives one line. The other checks of the
    line, such as package versions, are unaffected.

    Also decided in fix round 10, failing closed (3.2):
    - **a stage `FROM <earlier stage>` continues that stage** for these apt rules, through the whole chain: its lines
      are checked as if appended to the earlier stage's, because it inherits that stage's `/etc/apt` and its
      `WORKDIR`. So the chain holds exactly one settings `COPY` before the first apt line that needs it (a second
      one in a child stage fails), every forbidden change anywhere in the chain counts, even in a parent stage with
      no apt line of its own, a relative destination in a child resolves against the chain's last `WORKDIR`, and an
      apt line after the chain's `rm -f` of the settings file fails;
    - **siblings are independent** (fix round 13): a chain is one stage and its own ancestors, nothing else. Stages
      built `FROM` the same stage each continue it on their own, with their own copy of its state (`WORKDIR`,
      settings `COPY`, `rm -f`), and never see each other's lines;
    - **which stages are bound** (fix round 13): the apt rules bind the chain of each stage with an apt line of its
      own, that stage and all its ancestors. A stage with no apt line of its own, built from one that has them, isn't
      bound for its own lines: no apt runs after them there, and any later stage that runs apt has them in its own
      chain, which is bound. So a runtime stage `FROM base` may hold `WORKDIR $APP_HOME` or `COPY rootfs/ /`, but a
      stage built from it that runs apt fails at those lines;
    - **`unreadable`** for what can't be resolved in a bound stage: a `COPY` or `ADD` destination or a `WORKDIR`
      holding `$`, `"`, `'` or `\`, or a relative destination after such a `WORKDIR`. BuildKit's shell lexer
      removes quotes and processes `\` escapes in these words, so `COPY x "/etc/apt/sources.list.d/y"` writes under
      `/etc/apt`; pin-check doesn't reimplement the lexer and fails them instead (fix round 14). The same holds for
      a `RUN --mount=` option's `target`, `dst` or `destination` value holding `$`, `"`, `'` or `\`, or a relative
      one after such a `WORKDIR`, since BuildKit expands variables in mount options too (fix round 18). Only those
      three keys: `id=apt-lists-$TARGETARCH` in the existing images still passes. The `ADD` source rule is under
      **`COPY` and `ADD` arguments** above.

    The existing images pass: besides the settings `COPY`, their only `/etc/apt` words are those two `rm -f`
    commands, and in the final stages, which remove the settings file, its `rm -f` is the last command of the
    stage's last apt `RUN`. Their stages start `FROM` an image, never an earlier stage, and their settings file holds
    exactly dev-images 3.3's lines.
- **`dpkg`** with `-i`, `--install` or `--unpack` needs exactly one file argument and, on the same `RUN`, a
  `--mount=type=bind` option with `from=<an earlier stage>`, `source=/out/<tool>` and `target=<that file>`, where
  `<tool>` is an entry of `containers/pins.yaml` (dev-images 3.3's `M_AZ`). Else `os-package`. Every `--mount` on
  that `RUN` whose target (`target`, `dst` or `destination`) equals the file must match
  that form too, else `os-package`, since which of two such mounts BuildKit applies isn't established (failing
  closed; owner-decisions-1 item 12). On a `RUN` with a `dpkg` install, in any stage, bound or not, every mount
  target pin-check can't resolve (holding `$`, `"`, `'` or `\`, or relative after such a `WORKDIR`) fails
  `unreadable`, and the file argument must be absolute, else `unreadable` (owner-decisions-1 item 13). Every
  target and the file are resolved (3.7's rule above) before any comparison here, so `target=/tmp/./x.deb` equals
  `/tmp/x.deb` (owner-decisions-1 item 14). Short options run
  together, so any `dpkg` word starting with a single `-` (not `--`) that contains `i`, such as `-Ri` or `-iG`,
  counts as an install (failing closed, 3.2; owner-decisions-1 item 10a). Other `dpkg` uses need nothing.
- **The other managers** fail `os-package`: OS packages come from Debian at exact versions from a dated snapshot,
  which no other manager here offers a date for.
- Language package managers (`go install`, `pip`, `npm`) aren't OS packages and aren't in this package's kinds
  (section 9 item 1).

### 3.8 Tools in `containers/pins.yaml`

- **Layout,** read line by line exactly as dev-images 3.4 fixes it and as the gate reads it: `tools:`, then each
  `  <tool>:` (`[a-z0-9][a-z0-9-]*`) with, at four spaces and in this order, `image`, `version`, `released`, `source`,
  optionally `pgp_key` and `pgp_fingerprint`, then `    amd64:` and `    arm64:`, each with, at six spaces,
  `url`, `sha256`, `checksum_source`, and optionally `signature_url` and `signature_sha256`. Each value is one token
  with no blank, quote, backtick or `#`. Any other line fails `tool-pin`.
- **Completeness:** `image` names a directory `containers/<image>/`; `version` is present; `released` is a calendar
  date; `source`, `url`, `checksum_source` and `signature_url` start with `https://`; every `url` and `signature_url`
  contains the version; every `sha256` and `signature_sha256` is 64 lowercase hex. With `pgp_key`: the file exists
  under `containers/`, `pgp_fingerprint` is 40 hex `[0-9A-F]`, and both architectures have both signature fields;
  without it, no signature field. A failure is `tool-pin` at the field's line, or at the tool's line when a field is
  missing.
- **Pin and date:** `<tool>@<version>`, dated by `released`, reported at the `released:` line.
- **Release facts (3.12):** when `source` is `https://github.com/<owner>/<repo>/releases/tag/<tag>`, `released` must
  be on or after that release's `published_at` date (else `tool-pin`): a recorded date can't be older than GitHub's
  record. Seven of today's ten tools have such a source; for `aws-cli`, `google-cloud-cli` and `go` the recorded date
  stands alone, as checked at the source by dev-images (section 9 item 5).

### 3.9 Go modules

- **`go.work`** anywhere fails `go-module`: design 3.10 builds each module on its own.
- **`go.mod` reading:** the directives of the Go module reference [S5], single-line and in `( )` blocks, `//` comments and
  the `// indirect` marker; module paths and versions bare or in `"` quotes. Anything else fails `unreadable`.
- **Toolchain:** `go <version>` and `toolchain go<version>` must not name a newer Go than `containers/pins.yaml`'s
  `go` entry (1.27.4 today), comparing `1.N[.P]` with a missing patch as 0; a pre-release (`1.28rc1`) fails too. The image sets
  `GOTOOLCHAIN=local`, so a newer one couldn't build anyway [S5]. No `go` entry fails `go-module`.
- **Requirements:** every `require` names an exact version by Go's design (a semantic version, `+incompatible` or a
  pseudo-version). A `replace` whose target is a path must be relative (`./`, `../`), stay inside the root, contain no
  `testdata` component and hold a `go.mod`; else `go-module`. Its module is repository code, with its own `go.mod`
  checked, and needs no hash or date. A `replace` to another module version takes the place of the requirement it
  replaces. `exclude`, `retract`, `tool`, `godebug` and `ignore` need nothing.
- **`go.sum`,** in the same directory, required once any requirement isn't replaced by a path. For every effective
  module version `<m> <v>`: a line `<m> <v>/go.mod h1:<44 base64>` and, unless the requirement is `// indirect`, a
  line `<m> <v> h1:<44 base64>` (an indirect requirement may supply no package, and Go itself refuses a build that
  lacks a needed hash). A missing line fails `go-sum` at the `require` line; a malformed line, or a line of an
  effective module version that differs from the checksum database (below), at its `go.sum` line; pin `<m>@<v>`.
  **Lines for versions `go.mod` doesn't require** (the `/go.mod` hashes of the module graph that Go also writes) are
  only checked for their form: their code is never built, Go itself verified them against the checksum database when
  it downloaded them (`GOSUMDB` in the image), and looking each up would multiply the requests. They are neither
  dated nor recorded in the metadata.
- **Pin and date:** `<m>@<v>`, at its `require` (or `replace`) line. Recorded mode dates it from the metadata. Live
  mode can't date it reliably from the proxy, whose `.info` `Time` is the commit time [S1]: author-set, and older than
  the release whenever a tag goes on an older commit. So live mode uses the checksum database's first-seen order
  (3.12), plus the `.info` time to make it stricter, and also requires the `go.sum` lines to equal the checksum
  database's.

### 3.10 Terraform

**Reading HCL,** without a library (3.2):

- tokens: `#` and `//` comments to the end of the line, `/* */` comments, quoted strings with `\` escapes and nested
  `${ }` and `%{ }` templates, heredocs `<<ID` and `<<-ID`, identifiers, numbers and punctuation;
- structure: blocks `type "label"... {` and attributes `name = expression`, an expression ending at a newline outside
  brackets, parentheses, braces and templates;
- the values pin-check reads must be literal: one quoted string with no template (`required_version`, `source`,
  `version`, the lock's `version` and `constraints`), a list of such strings (`hashes`), or, for a `required_providers`
  entry, an object of such strings, where `configuration_aliases` is allowed and ignored. Anything else there fails
  `unreadable`;
- `*.tf.json`, `override.tf` and `*_override.tf` fail `unreadable`: pin-check doesn't read JSON syntax or override
  merging.

**A module** is a directory holding a `*.tf` file.

**Root modules** (owner-decisions-1 item 15b). Terraform keeps one `.terraform.lock.hcl` per configuration, in the
root module, which is the directory where `terraform init` runs; it doesn't create or read one in a child module
[S16, S35]. pin-check builds the graph of local `module` calls among the modules it reads:

- a module is a **root** if no module calls it, or if it holds a `.terraform.lock.hcl` (a module also run on its
  own, whose lock Terraform would use there);
- a root's **tree** is the root and every module reachable from it through local `module` sources;
- a cycle of `module` calls fails `tf-module` at each `module` block in it: Terraform refuses it, and its modules
  would belong to no root.

So every module pin-check reads is in at least one tree, and pin-check itself doesn't require a lock in a child
module: it checks a child's entries through its roots' locks. The repository does require one (owner-decisions-1
item 17): `containers/scripts/terraform.sh` (dev-images 3.8) runs `terraform init -backend=false
-lockfile=readonly` in every module, so every module that declares `required_providers`, stacks and shared modules
alike, commits its own complete lock (`make terraform-lock-patch` writes it), or `make terraform-init` fails. To
pin-check that lock makes the module a root too, and every root whose tree reaches it must also lock its providers.
Today's only module, `containers/infra/tests/terraform-sample` (code review 6), is a root with its own lock.

In each module:

- **`required_version`:** exactly one across its files, in a `terraform` block (none or two fail `tf-version`). It must
  be exact, `"X.Y.Z"` or `"= X.Y.Z"` [S16] (optional pre-release, spaces after `=` allowed), and equal
  `containers/pins.yaml`'s `terraform` version, which the `infra` image and deploy container run (else `tf-version`).
  Pin `terraform@<version>`.
- **`required_providers`:** every entry an object with `source` and an exact `version` of the same form (else
  `tf-provider`); the legacy string form fails `tf-provider`. `source` without a host means
  `registry.terraform.io/<namespace>/<type>`. The built-in `terraform.io/builtin/terraform` needs nothing.
- **Every provider a module uses has an entry** (owner-decisions-1 item 15a): a `provider "<name>"` block, and a
  `resource`, `data`, `ephemeral` or `action` block (a `data` block nested in a `check` block included) whose
  provider is `<name>`, need a `required_providers` entry with the local name `<name>` in the same module, else
  `tf-provider` at that block. A block's provider is the first identifier of its `provider` meta-argument (`<name>`
  or `<name>.<alias>`; any other expression fails `unreadable`), or else its type label up to the first `_`, as
  Terraform takes it [S35]. `<name>` `terraform` is built in and needs nothing (`terraform_data`,
  `terraform_remote_state`). Without the entry, Terraform would take `hashicorp/<name>` at its newest version,
  unpinned and unlocked by any rule here.
- **`module` blocks:** `source` must be a local path (`./`, `../`) that, resolved from the module's directory (joined
  lexically and cleaned, as Terraform does), stays inside the root, has no `testdata` component and passes through no
  symlink, the target directory included (owner-decisions-1 item 16, as 3.5 does for local actions), since
  pin-check never reads a module there (3.4) while
  `terraform init` would read it and its own `module` blocks; anything else fails `tf-module`. Remote modules would
  need their own pins and dates, which a later increment adds (section 9 item 1).
- **`.terraform.lock.hcl`, per root** (owner-decisions-1 item 15b; dev-images 3.8, skill `terraform`): a root whose
  tree has any `required_providers` entry needs a lock in the root's directory. Every entry anywhere in the tree
  needs a `provider "<host>/<namespace>/<type>"` block in that root's lock whose `version` equals the required one;
  `constraints`, if present, must be that exact version; `hashes` must hold at least three `h1:` hashes (one per
  locked platform: darwin_arm64, linux_arm64, linux_amd64) and at least one `zh:` hash, each well formed (`h1:` and 44
  base64, `zh:` and 64 hex) [S16]. Else `tf-lock`: a missing lock or block, or a version that differs, is reported
  at the requiring entry, with the root's lock path in the detail, once per root whose tree holds the entry; a
  malformed block at its line. A child module's entries are checked only through its roots' locks.
- **Dates:** `terraform@<version>` from HashiCorp's release record; every block of every lock pin-check reads
  (each root's), a provider only a child module requires included,
  `<host>/<namespace>/<type>@<version>` from the registry (3.12). Only `registry.terraform.io` is supported live;
  another host fails `metadata` (section 9 item 1).

### 3.11 Release age and `contracts/pin-exceptions.yaml`

**The rule,** the gate's: a date passes when it is on or before today minus 7 days (UTC). A later date, a future one
included, fails `age` with the date and its age in days, unless a valid exception lists the pin; then the exception
line prints instead. Each dated pin is checked at each occurrence.

**The file,** read line by line in exactly the layout the gate reads (dev-images 3.5, `read_exceptions` in
`pin-gate.sh`): the single line `exceptions: []`; or `exceptions:` followed by entries of two lines,
`  - pin: <token>` and `    advisory: https://<text>`, the token and text holding no blank, quote or backtick. No
comment or blank lines. A missing file means no exceptions. This package writes `exceptions: []`, the form the gate
accepts and dev-images 3.14 asks for. The file must also pass `make lint`: yamllint `--strict` allows 120 columns,
and with `allow-non-breakable-inline-mappings` off a long token can't overflow as a mapping value (skill
`developer-platform`). So a `pin` token has at most **111 characters** (`  - pin: ` takes 9), which for an image means
a `<repo>` of at most 39; today's longest is 37 (`docker.io/pipelinecomponents/yamllint`). pin-check fails a longer
token `exceptions` with that reason, so the cause is plain (remedy in section 9 item 11).

**`pin` forms,** one per kind; the first three are the gate's:

| Kind | `pin` |
|---|---|
| `pins.yaml` tool, and Terraform itself | `<tool>@<version>` (so `terraform@1.17.3` covers both the tool and every `required_version`) |
| Image | `<repo>@sha256:<64 hex>` |
| APT snapshot | `apt-snapshot@<YYYYMMDD>T<hhmmss>Z` |
| Action | `<owner>/<repo>@<40 hex>` |
| Go module | `<module path>@<version>` |
| Provider | `<host>/<namespace>/<type>@<version>` |

**Checks,** each failing `exceptions` at the entry's `pin` line (or the line at fault):

1. a line out of layout; a `pin` line without its `advisory` line (D1's fixture). Any layout failure makes the file
   contribute no exception at all;
2. a `pin` in none of the forms above, longer than 111 characters, or listed twice;
3. an `advisory` that isn't `https://github.com/advisories/GHSA-xxxx-xxxx-xxxx`, each `x` from
   `23456789cfghjmpqrvwx` [S19]. GitHub's advisory database also publishes the National Vulnerability Database's CVEs
   as unreviewed advisories [S19], so one source with a severity covers every ecosystem here;
4. with release facts (3.12): the advisory's severity isn't `critical` (`unknown` included), or it is withdrawn.
   REPO-4's exception is for critical vulnerability fixes only. An advisory that exists only as a repository advisory,
   absent from the global advisory database, can't be looked up there, so its entry fails `metadata` rather than
   `exceptions`. That fails closed and is accepted (owner-decisions-1 item 5, measured in stage 1); such a fix waits
   for its global advisory or goes to the owner (section 9 item 7);
5. with release facts, for an action or a Go module: the advisory doesn't name the pinned software, that is no entry
   of its `vulnerabilities[].package` has `ecosystem` `actions` and `name` `<owner>/<repo>`, or `ecosystem` `go` and
   `name` the module path [S23]. So a copied advisory of another package fails. For images, APT snapshots, tools,
   Terraform and providers GitHub records no package that pin-check can match, so that link rests on review (section
   8, section 9 item 7);
6. an entry matching no pin in the repository;
7. an entry whose pins are all old enough: the exception is no longer needed and must go. So an exception lasts at
   most 7 days, and the file stays an honest list.

The gate ignores entries of kinds it doesn't read; pin-check is stricter, never looser, so both accept the same
exceptions for the pins the gate reads.

### 3.12 Release metadata

**Recorded mode** reads one JSON file, decoded strictly (an unknown field is exit 2). Each key is a pin token:

```json
{"actions":   {"<owner>/<repo>@<sha>": {"tag": "v7.0.1", "released": "2026-07-20"}},
 "images":    {"<repo>@sha256:<hex>": {"platforms": ["linux/amd64", "linux/arm64"], "created": "2026-11-23"}},
 "tools":     {"<tool>@<version>": {"published": "2026-12-02"}},
 "go":        {"<module>@<version>": {"released": "2026-11-01", "gosum": ["<go.sum line>", "<go.sum line>"]}},
 "terraform": {"terraform@<version>": {"released": "2026-12-02"}},
 "providers": {"<host>/<ns>/<type>@<version>": {"released": "2026-11-23"}},
 "advisories": {"GHSA-xxxx-xxxx-xxxx": {"severity": "critical", "withdrawn": false,
                                        "packages": [{"ecosystem": "go", "name": "example.com/young"}]}}}
```

`platforms` lists `os/architecture` with any variant dropped, as 3.6 matches them. `created` may be empty (absent).
`tools` holds only GitHub-release sources, and `gosum` holds the lines of that version only, compared when present. A
pin that needs a fact and has no entry fails `metadata`.

**Live mode** asks these sources, anonymously over HTTPS:

| Fact | Source | Used |
|---|---|---|
| Action tag to commit | `https://github.com/<owner>/<repo>.git/info/refs?service=git-upload-pack` [S10] | the `refs/tags/<tag>` line and its `^{}` line if annotated; no GitHub API quota used |
| Action release | `https://api.github.com/repos/<owner>/<repo>/releases/tags/<tag>` [S6] | `published_at` |
| Action commit | `https://api.github.com/repos/<owner>/<repo>/git/commits/<sha>` [S7] | `committer.date` |
| Tool release | the action release URL above, with the owner, repository and tag from `source` | `published_at` |
| Image | the registry's `/v2/<path>/manifests/<digest>`, each platform manifest and its config blob, with the anonymous bearer token from the `WWW-Authenticate` challenge [S11]; every manifest request sends `Accept` with all four types below the table | the body's SHA-256 must equal the digest; its media type; `manifests[].platform`; `config.digest`; the config's `created` [S12] |
| Go module | `https://proxy.golang.org/<m>/@v/<v>.info` [S1] | `Time` |
| Go module | `https://sum.golang.org/lookup/<m>@<v>` [S2] | the record number (first line) and the `go.sum` lines |
| Go boundary | `https://index.golang.org/index?since=<T>&limit=2000` [S3], then sample lookups | below |
| Terraform | `https://api.releases.hashicorp.com/v1/releases/terraform/<v>` [S15] | `timestamp_created` |
| Provider | `https://registry.terraform.io/v1/providers/<ns>/<type>/<v>` [S14] | `published_at` |
| Advisory | `https://api.github.com/advisories/<GHSA>` [S8] | `severity`, `withdrawn_at`, `vulnerabilities[].package` [S23] |

**Manifest media types.** A registry chooses its answer from `Accept`, and refuses an OCI index asked for without
the OCI index type (404 `MANIFEST_UNKNOWN`), on Docker Hub and GHCR alike [S32]. So every manifest request sends
`Accept: application/vnd.oci.image.index.v1+json, application/vnd.docker.distribution.manifest.list.v2+json,
application/vnd.oci.image.manifest.v1+json, application/vnd.docker.distribution.manifest.v2+json`. A body's type is
its `Content-Type`, then its `mediaType` field, which must agree. The pinned digest's body is an index if it is
either of the first two types; a body of either manifest type fails `image-digest` ("not a multi-arch index"), and
any other type fails `metadata`. A platform manifest read from an index must be one of the two manifest types; one of
any other type, an index nested in an index included, fails `metadata` ("unexpected platform manifest type"), naming
the image pin.

Module paths and versions in Go URLs are case-encoded (`!` and the lowercase letter) [S1]. GitHub API requests send
`Accept: application/vnd.github+json` and `X-GitHub-Api-Version: 2026-03-10` [S8]. Dates are the UTC date of each
timestamp. Lookups are deduplicated per run and made one at a time.

**Go's first-seen order.** The checksum database is an append-only log, so a record number is the order in which it
first saw a module version, which no author can change [S2]; `index.golang.org` gives the time the proxy first cached
each version [S3]. A version is too young when it was first seen at or after `T` = 00:00 UTC of today minus 6 days
(then its date is less than 7 days before today). So:

1. once per run, and only if some Go module is pinned: fetch one index page from `T`; it needs at least 9 entries
   (`n` entries). Take the entries at positions `i*(n-1)/8` (rounded down) for `i` = 0 to 8, look each up, and skip
   failed lookups; at least 5 must succeed. The boundary is the lower median of their record numbers (the lower one, to be strict).
   The median absorbs entries the database first saw long before the proxy cached them;
2. a module version is young when its record number is at or above the boundary, **or** its `.info` date is after
   today minus 7 days;
3. a lookup also proves the version is public: a refused one (404, 410) fails `metadata`.

The boundary is approximate by minutes (the index and the log record a first fetch seconds apart), which is nothing
against 7 days; V0 measures the spread. Scanning the index for the whole window instead would cost about 400 pages
and 100 MB per run (estimate: about 9.3 million entries in 90 days [S4]).

**The HTTP client,** which the coder builds once and every source uses:

- **HTTPS only**, system roots from the image's `ca-certificates`, no proxy from the environment.
- **Hosts:** only these. GitHub: `github.com`, `api.github.com`. Docker Hub: `registry-1.docker.io` (for `docker.io`
  references), token realm `auth.docker.io`, blob redirects to either of its two pull CDNs,
  `production.cloudflare.docker.com` and `production.cloudfront.docker.com` (Amazon CloudFront, added 2026-05-20; any
  client can be sent to either) [S25]. GHCR: `ghcr.io`, blob redirects to `pkg-containers.githubusercontent.com`. Go:
  `proxy.golang.org`, `sum.golang.org`, `index.golang.org`. Terraform: `registry.terraform.io`,
  `api.releases.hashicorp.com`. Any other host fails `metadata` without a connection (an image from another registry:
  "registry not supported"). The image's `ca-certificates` holds the roots both CDNs need (Amazon Trust Services for
  CloudFront). V0 records which redirect hosts answer.
- **Redirects:** only the registry blob redirects above, at most 3; any other redirect fails `metadata` (a renamed
  action repository included: the `uses:` line must name the real one).
- **IPv4 only, public addresses only:** the client dials with network `tcp4`, so Go resolves only A records and never
  opens an IPv6 connection. Why: `container` gives containers IPv6 with NAT66 [S22], and on a home network with an
  ISP prefix the router, the homelab and the Mac have global IPv6 addresses that no private-range list catches. The
  dialer's control hook checks the address actually dialled and refuses anything that isn't IPv4, and the IPv4 ranges
  `0.0.0.0/8`, `10.0.0.0/8`, `100.64.0.0/10` (the tailnet), `127.0.0.0/8`, `169.254.0.0/16`, `172.16.0.0/12`,
  `192.168.0.0/16` (the LAN and the vmnet gateway where the Mac's services listen), `224.0.0.0/4` and
  `240.0.0.0/4` (broadcast included). So neither DNS nor IPv6 can steer it into the LAN, the Mac or the tailnet,
  which owner-decisions-1 item 1 requires. The DNS resolver's own traffic is unaffected. Every host above has an A
  record (V0 (a)).
- **Credentials:** on the Mac none. The `Authorization` headers are:
  - a registry's anonymous pull token, sent only to the host that issued the challenge, never on a redirect;
  - **in CI only, the job's `GITHUB_TOKEN`** (owner-decisions-1 item 3): when the environment variable
    `PIN_CHECK_GITHUB_TOKEN` is set and not empty, pin-check reads it once at start, removes it from its own
    environment, and sends `Authorization: Bearer <token>` on requests to `https://api.github.com` and to no other
    host: not `github.com`'s ref advertisements, not the registries, Go or Terraform hosts, never on a redirect
    (GitHub API redirects are refused anyway). With the token, GitHub's limit is 1,000 calls an hour per repository
    instead of 60 per shared runner address [S9]. It is `contents: read` and issued per job, so SEC-2 holds.
  - **The token is never printed:** no output line, error or detail includes a header or the environment, errors name
    the URL and status only, and every output line passes a filter that replaces the token's value with `***`
    before it is written. GitHub also masks it in the job log. 3.14 passes it into the container only under
    `CONTAINER_CLI=docker`, which the `Makefile` allows only on GitHub's runners; V1.3, V6 (`TestToken`), V7 and V8
    prove each part.
- **Limits:** connect timeout 10 s, 30 s per request; up to 3 attempts on a connection error, 429 or 5xx, waiting 2 s
  then 4 s or `Retry-After` up to 30 s; a GitHub 403 or 429 with `x-ratelimit-remaining: 0` fails `metadata` at once,
  naming the reset time. Responses over 8 MiB fail `metadata`. `User-Agent: polycloud-pin-check`.
- **Requests per live run today** (estimate): about 100, of which 17 to the GitHub API (anonymous limit 60 an hour per
  IP [S9]) and at most 18 Docker Hub manifest reads (anonymous limit 100 pulls per hour per IP, as measured [S13]); no Go
  lookups while no module is pinned.

### 3.13 Fixtures

Each fixture is a repository-shaped tree under `tools/pin-check/testdata/<fixture>/`, run from `tools/pin-check` as
`pin-check -root testdata/<f> -metadata testdata/<f>/metadata.json -expect testdata/<f>/expected.txt`.
Digests, hashes and advisories in fixtures are made up but well formed (no real secret, and nothing is fetched);
young dates are `2099-01-01` (a future date fails, as in the gate), old ones are in 2026 before November. Inside a
fixture, paths are relative to its root, so `containers/testdata/` there is "another package's path" under
`testdata/`. The `expected.txt` lines are the exact output lines; QA checks each against the case below.

**D1, one per kind** (each expects exactly one line, naming the file, line and pin):

| Fixture | Case | Rule, pin |
|---|---|---|
| `action-tag` | `uses: actions/checkout@v7.0.1` | `action-sha`, `actions/checkout@v7.0.1` |
| `base-no-digest` | `FROM docker.io/library/debian:trixie-slim`, no comment line | `image-digest`, the reference |
| `os-package-unversioned` | `RUN apt-get install -y --no-install-recommends ca-certificates` in a stage with a dated snapshot | `os-package`, `ca-certificates` |
| `tool-no-checksum` | a `pins.yaml` entry whose `arm64` has no `sha256` | `tool-pin`, `<tool>@<version>` |
| `go-young` | `require example.com/young v1.2.0`, complete `go.sum`, metadata `released` 2099-01-01 | `age`, `example.com/young@v1.2.0` |
| `provider-young` | `hashicorp/aws` at a version the metadata dates 2099-01-01, lock complete | `age`, `registry.terraform.io/hashicorp/aws@<v>` |
| `provider-unlocked` | `hashicorp/aws` required, the lock file without its block | `tf-lock`, `registry.terraform.io/hashicorp/aws@<v>` |
| `exception-no-advisory` | `exceptions:` and one `  - pin: <image pin>` line, no `advisory` | `exceptions`, that pin |

**Passing and D3:**

| Fixture | Content | Expects |
|---|---|---|
| `compliant` | one of every kind, all pinned, consistent and old: a workflow, a `Makefile` and a `make/` fragment pair, a built `images.lock` pair, `pins.yaml` (`terraform`, `go` and one signed tool, with a stand-in key file), a Containerfile with a pinned base, a second stage `FROM` the first, a dated snapshot, versioned apt lines and the bound `dpkg` form, a Go module with one requirement and its `go.sum`, a Terraform module with its lock, `exceptions: []` | no line |
| `exceptions-empty-key` | only `contracts/pin-exceptions.yaml` with the line `exceptions:` | no line |
| `testdata-skip` | `containers/testdata/probe/Containerfile` with `FROM docker.io/library/debian:trixie-slim` | no line |
| `testdata-noskip` | the same file at `containers/probe/Containerfile` | `image-digest` for it |

**Regression cases,** one line each unless stated:

- `more-cases-actions-images`: an action with a SHA and no version comment; an action young; one commit under two
  tags; a quoted `"uses":` key (`unreadable`); a workflow `env` value `docker.io/library/alpine:3.23`; a job's
  `container:` with `image: node:24`; a job's block-form `container:` followed by an indented `node:24` scalar
  (`image-digest`); `docker.io/alpine@sha256:<hex>` with its comment line (`image-digest`); a make
  digest without a comment line; a make comment naming another repo; `built` above a third-party image; a dated
  comment line with no pin after it; one young image with a valid exception (an exception line) and one young image
  without (`age`); one digest dated differently in two files; recorded platforms only linux/amd64 (`image-digest`);
  recorded `created` after the comment date (`image-comment`); a pin missing from `metadata.json` (`metadata`).
  An `action.yml` whose `runs.image` is a bare canonical pin under its comment line (`image-digest`); one whose
  `runs.image` is `DOCKER://<canonical pin>` (`image-digest`); a local action directory with no action file and a
  lowercase `dockerfile` whose `FROM docker.io/library/alpine:3.23` has no digest (`image-digest`); `uses:
  ./x/testdata/act` (`action-sha`); a make line `KIND_NODE_IMAGE := docker.io/kindest/node:$(K8S_VERSION)` and a
  workflow `env` entry `NODE_IMAGE: docker.io/library/node:${{ matrix.node }}`, a make line
  `TALOS_INSTALLER := factory.talos.dev/metal-installer/$(TALOS_SCHEMATIC):$(TALOS_VERSION)` and a workflow `env`
  entry `TALOS_INSTALLER: factory.talos.dev/metal-installer/${{ vars.TALOS_SCHEMATIC }}:v1.14.7` (`unreadable`
  each, the last two with the `$` before any `:`). Passing in the
  same files: a matrix entry `- image: infra`, a key `causes: x`, a job's `services.<id>.image` with a canonical pin
  under its comment line, a second `action.yml` whose `runs.image` is `docker://<canonical pin>` under its comment
  line, and `uses: $/tools/act`.
- `more-cases-containerfile`: `# syntax=docker/dockerfile:1`; a heredoc; `FROM $BASE`; `ONBUILD`;
  `COPY --from=docker.io/library/busybox:1.37`; `apt-get dist-upgrade`; `apt-get install -o ...` with a versioned
  package; `apk add curl`; `sh -c 'apt-get install -y curl'`; `dpkg -i /tmp/x.deb` without the bound mount;
  `ADD https://example.com/tool /tmp/tool`; a Containerfile at `workloads/shop/api/` with a versioned apt line but no
  snapshot `COPY`; a stage whose snapshot is `20990101T000000Z` (`age` at the settings file); an unversioned package
  on a continuation line (proves the joining). Apt configuration, each in a stage with a dated snapshot: an
  `apt-get update` and a versioned `apt-get install` after `rm -f` of the settings file; a second `COPY` to
  `/etc/apt/apt.conf.d/`; `COPY debian.sources /etc/apt/sources.list.d/debian.sources`;
  `RUN sed -i s/a/b/ /etc/apt/sources.list.d/debian.sources`; `ENV APT_CONFIG=/tmp/apt.conf` (`os-package` each).
  From fix round 10: a settings `COPY` to `/etc/apt/apt.conf.d/80snapshot.txt` (`os-package`); a settings file with
  the block form `APT { Snapshot "20261101T000000Z"; };` (`os-package` at that line); a stage `FROM <stage>` whose
  parent's last apt `RUN` removed the settings file, then a versioned `apt-get install` (`os-package`); `ADD $SRC
  /tmp/x` (`unreadable`); in a stage with apt lines, `WORKDIR $DIR` (`unreadable`). From fix round 11: a settings
  `COPY` to `/etc/apt/apt.conf.d/.80snapshot.conf` (`os-package`); a parent stage with no apt line that runs
  `sed -i s/a/b/ /etc/apt/sources.list.d/debian.sources`, and a child `FROM` it with a versioned install
  (`os-package` at the parent's line); a child stage with a second settings `COPY` (`os-package`); in a stage with
  apt lines, `COPY f /etc/$D/x` (`unreadable`); a parent with `WORKDIR /etc/apt` and a child `FROM` it with
  `COPY s sources.list.d/s`, then `WORKDIR /` and a versioned install (`os-package` at the `COPY`, one line; the
  `WORKDIR /` is from fix round 18, so the install isn't also caught by the `WORKDIR` rule). From fix round 13: under a dated parent with
  `WORKDIR /etc`, a first sibling with `WORKDIR /tmp`, then a second sibling, later in the file, with
  `COPY x apt/sources.list.d/y` and a versioned install (`os-package` in the second sibling, which resolves against
  the parent's `/etc`, never the first sibling's `/tmp`); an apt-using `base`, a `runtime` `FROM base` with no apt
  line and `WORKDIR $APP_HOME`, and a `tools` `FROM runtime` with a versioned install (`unreadable` at that
  `WORKDIR`, which is now in a bound chain); in a stage with apt lines, `COPY ["s", "/etc/apt/sources.list.d/s"]`
  (`os-package`) and `COPY [s] /x` (`unreadable`). From fix round 14: in a file of its own with no apt line,
  `ADD ["git@github.com:o/r.git", "/src"]` (`tool-pin`, proving the JSON reading comes before the `ADD` rule
  outside the apt checker) and `ADD "git@github.com:o/r.git" /src` (`unreadable`); in a stage with apt lines,
  `COPY x "/etc/apt/sources.list.d/y"` (`unreadable`). From fix round 15: `ADD deploy@example.com:o/r.git /src`
  (`tool-pin`). From fix round 17, each in a stage with a dated snapshot and a versioned install: `RUN dpkg -Ri
  /tmp/debs` and `RUN dpkg -iG /tmp/x.deb`, without the bound mount (`os-package` each);
  `RUN --mount=type=bind,source=s,target=/etc/apt/sources.list.d/s true` (`os-package`, one line although two rules
  match); after `WORKDIR /etc`, `RUN --mount=type=bind,source=s,dst=apt/sources.list.d/s true` (`os-package`, the
  alias and a relative target); the versioned install, then `WORKDIR /etc/apt` and `RUN touch x` (`os-package` at
  the `RUN`, one line). From fix round 18, in a stage with a dated snapshot: `ARG D=apt` then
  `RUN --mount=type=bind,source=s,target=/etc/$D/sources.list.d/s apt-get update` (`unreadable`, one line). From
  fix round 19, in a stage with a dated snapshot: after `WORKDIR /etc`,
  `RUN --mount=type=bind,source=s,Dst=apt/sources.list.d/s true` (`os-package`, the key's case ignored); and
  `RUN --mount=type=bind,source=s,"target=/etc/apt/sources.list.d/s" true` (`unreadable`, one line). From fix
  round 20 (owner-decisions-1 item 11): `RUN --mount=type=bind,'from'=docker.io/library/busybox:1.37,target=/b true`
  (`unreadable`, one line, in any stage); in a stage with a dated snapshot, after `WORKDIR /etc`,
  `RUN --mount=type=bind,source=s,'dst'=apt true` (`unreadable`, one line). From fix round 21 (owner-decisions-1
  item 12): a `dpkg -i /tmp/x.deb` `RUN` with the bound mount (`from=<an earlier stage>,source=/out/<tool>,
  target=/tmp/x.deb`) and a second `--mount=type=bind,from=<that stage>,source=/other.deb,target=/tmp/x.deb`
  (`os-package`, one line). From fix round 22 (owner-decisions-1 item 13), in a stage with no apt line: the bound
  mount plus `--mount=type=bind,from=<that stage>,source=/other.deb,target=/tmp/$X` on `dpkg -i /tmp/x.deb`
  (`unreadable`, one line). From fix round 23 (owner-decisions-1 item 14): the bound mount plus
  `--mount=type=bind,from=<that stage>,source=/other.deb,target=/tmp/./x.deb` on `dpkg -i /tmp/x.deb`
  (`os-package`, one line); in a stage with a dated snapshot, `COPY x /tmp/../etc/apt/sources.list.d/y`
  (`os-package`, one line). Passing
  from fix round 17: `WORKDIR /etc/apt`, `RUN rm -f /etc/apt/apt.conf.d/docker-clean`, then `WORKDIR /` before the
  stage's apt lines; from fix round 18, `ARG TARGETARCH` then
  `RUN --mount=type=cache,id=apt-lists-$TARGETARCH,target=/var/lib/apt/lists apt-get update` (`$` in `id=` is
  fine). Passing: a stage `FROM <stage>` whose parent copied a dated
  settings file, with a versioned `apt-get install` and no settings `COPY` of its own; from fix rounds 12 and 13,
  two sibling stages `FROM` the same dated parent, neither with a settings `COPY`, where the first in file order ends
  its last apt `RUN` with `rm -f` of the settings file and the second, after it in the file, has its versioned
  `apt-get install` (siblings are independent); and, in a file of its own, an apt-using `base` ending with that
  `rm -f`, then a `runtime` `FROM base` with no apt line, holding `ARG APP_HOME=/app`, `WORKDIR $APP_HOME` and
  `COPY rootfs/ /` (not bound, so no line).
  Passing in the same files: `FROM <stage>`, `COPY --from=<stage>`, the bound `dpkg` form,
  `rm -f /etc/apt/apt.conf.d/docker-clean` before the apt lines, and the settings file's `rm -f` as the last command
  of the stage's last apt `RUN`.
- `more-cases-go`: a missing `/go.mod` line; a `go.sum` line that differs from the recorded `gosum`; `go 1.99`;
  `replace` to a path outside the root; a `go.work` file; a malformed `go.sum` line for a version `go.mod` doesn't
  require (`go-sum`). Passing in the same files: a well-formed `/go.mod` line for a version `go.mod` doesn't require,
  with no metadata entry for it.
- `more-cases-terraform`: `required_version = ">= 1.17.3"`; `required_version = "1.17.2"` against `pins.yaml`'s
  1.17.3; a provider `version = "~> 6.74"`; the legacy `aws = "6.74.0"`; `source = "terraform-aws-modules/vpc/aws"`
  (`tf-module`); `source = "./testdata/m"` (`tf-module`); lock `constraints = ">= 6.0"`; a lock with one `h1:` hash; a
  root module without a lock; a
  `required_version` with a template (`unreadable`); a `versions.tf.json` (`unreadable`). From fix round 24
  (owner-decisions-1 item 15), one line each: a `provider "google" {}` block with no `google` entry
  (`tf-provider`); a `resource "random_id" "x" {}` with no `random` entry (`tf-provider`); a resource with
  `provider = aws.west` and no `aws` entry (`tf-provider`); a root calling `./child`, where the child requires
  `hashicorp/random` and the root's lock has no block for it (`tf-lock` at the child's entry, the root's lock
  in the detail); two modules calling each other (`tf-module` at each `module` block, two lines). Passing in the
  same files: a `resource "terraform_data" "x" {}` with no entry; a root calling `./child`, where the child
  requires `hashicorp/random` with no lock of its own and the root's lock has its block (dated); a child holding
  its own complete lock, checked as a second root.
- `more-cases-exceptions`: an advisory on another host; severity `high`; a withdrawn advisory; an entry for a young
  Go module whose critical advisory names another module (`exceptions`, and `age` for the module); an entry matching
  no pin; an entry for a pin that is old enough; the same pin twice; a `pin` in no known form; a `pin` of 112
  characters; and one valid entry for a young pin with a critical advisory (an exception line, no `age`).

### 3.14 `run.sh` and `make/pin-check.mk`

**`tools/pin-check/run.sh test|live`,** run as `sh tools/pin-check/run.sh <mode>` with `set -eu`:

1. `cd /work/tools/pin-check`; stop with exit 2 if `go.mod` has a `require`, `replace` or `tool` line (3.2);
2. export `GOPROXY=off`, `GOWORK=off`, `GOTOOLCHAIN=local`, `GOFLAGS=-buildvcs=false -mod=readonly`,
   `GOCACHE=/tmp/go-build` and `GOMODCACHE=/tmp/go-mod`, so nothing is downloaded and no cache from elsewhere is read.
   The script never uses `set -x` and never prints its environment, and every `go` command runs as
   `env -u PIN_CHECK_GITHUB_TOKEN go ...`, so only the pin-check binary ever sees the CI token (3.12);
3. **`test`:** `gofmt -l .` prints nothing; `go vet ./...`; `go test ./...`; `go build -o /tmp/pin-check
   ./cmd/pin-check`; then every fixture of 3.13 from a fixed list in the script, with `-expect`, so a deleted or
   loosened fixture fails; then two exit-status controls: `action-tag` without `-expect` must exit 1, and `compliant`
   without `-expect` must exit 0 (what CI relies on, D4). It ends with `pin-check-test: ok`;
4. **`live`:** only `go build -o /tmp/pin-check ./cmd/pin-check`, then `/tmp/pin-check -root /work`. No `gofmt`,
   `go vet` or `go test`: test code isn't behind the egress guard, so it never runs with the network (V1.6).

**`make/pin-check.mk`,** under the fragment convention and lexical rules (repo-skeleton 3.2, 3.3). It is read after
`make/containers.mk` (fragments are included in sorted order), whose `RO_RUN`, `GO_IMAGE` and `POLYCLOUD_GO_IMAGE` it
uses; its one variable of its own is `PIN_CHECK_TOKEN_FLAG` (below). A header comment says what both targets do, why
`pin-check` has the network (the owner's named exception of 2026-12-10, below), and why CI alone passes a token.

| Target | `HELP` | Recipe line |
|---|---|---|
| `pin-check-test` | Test pin-check offline: unit tests and every fixture with recorded release data | `$(CONTAINER_CLI) run $(RO_RUN) --network none --cpus 2 --memory 2G $(GO_IMAGE) sh tools/pin-check/run.sh test` |
| `pin-check` | Check every pin and its 7-day release age with live release data, in the go image (network) | `$(CONTAINER_CLI) run $(RO_RUN) --cpus 2 --memory 2G $(PIN_CHECK_TOKEN_FLAG) $(POLYCLOUD_GO_IMAGE) sh tools/pin-check/run.sh live` |

- **`PIN_CHECK_TOKEN_FLAG`,** the fragment's one variable, set at parse time from `CONTAINER_CLI` and never from the
  command line: `--env PIN_CHECK_GITHUB_TOKEN` when `CONTAINER_CLI` is `docker`, which the `Makefile` allows only
  with `GITHUB_ACTIONS=true` on GitHub's runners, and empty under `container`, so a run on the Mac never passes a
  token, whatever its environment holds (owner-decisions-1 item 3). The bare-name form copies the value from the
  job step's environment, so the value never appears on the command line make prints. **The one rule for its own
  value,** which GNU Make 3.81 enforces: right after the fragment's assignment, make stops with `$(error)` unless
  `$(origin PIN_CHECK_TOKEN_FLAG)` is `file`. So a command-line value (`command line`) or a `make -e` environment
  value (`environment override`) stops make, and a plain environment value is overridden by the assignment and has
  no effect, as for `POLYCLOUD_GO_IMAGE` [S31]. V1.3 tests all three. `--env` isn't on dev-images 3.14's allowlist,
  and a bare `--env NAME` is exactly what that list keeps out on the Mac, so this CI-only use is reviewed here like a
  mount, decided by owner-decisions-1 items 3 and 4, and recorded with the networked line below.
- **A named exception to REPO-7** (owner-decisions-1 item 4, the owner, 2026-12-10): REPO-7, the `AGENTS.md`
  "Containers" rule, foundations section 1's REPO-7 row, decision 0010 ("only the deploy container ever holds
  credentials") and skill `dev-containers` rule 2 ("no credentials in environment variables either") give
  credentials to the deploy container alone. The owner allowed this one more: **in CI only, the `make pin-check`
  container gets the job's own `GITHUB_TOKEN`** (`contents: read`, issued per job, short-lived, never stored), which
  pin-check sends to `api.github.com` alone. No other make target hands a container a credential, and pin-check's
  workflow hands one only to this step's container. On the Mac the `make pin-check` container never gets one; there,
  only the deploy container holds credentials, short-lived sign-ins made inside it (decision 0010). Two existing CI
  cases stay as they are, and this exception doesn't change them: runner-side `GITHUB_TOKEN` steps that run in no
  container, such as `images.yml`'s GHCR sign-in in its `build`, `sbom` and `publish` jobs; and `images.yml`'s
  BuildKit builder container in its `build` job, which receives short-lived, push-scoped GHCR tokens from buildx
  through the build session to push (dev-images 3.11) [S33]. It is the first fragment line to hand a container a credential, so it is no
  precedent: any other would need the owner's own exception.

- When `MAKECMDGOALS` names `pin-check`, make stops with `$(error)` before any container unless `POLYCLOUD_GO_IMAGE` is
  set and `$(origin POLYCLOUD_GO_IMAGE)` is `file`, as dev-images 3.14 requires of credentials-bearing consumers. Why
  here: this run has the network, so it must be the committed, verified image, never a `:local` build from any
  worktree or a command-line value.
- **The networked line** leaves out `--network` (the default network), has `--rm` and no `--detach`, no name and no
  volume. Every other flag is on the allowlist. The owner chose it on 2026-12-10 (owner-decisions-1 item 1, option A)
  as a named exception to dev-images owner decision 2.12, matching the design's "run live in the go container": only
  this target gets the network, fenced as section 8 says. It is added to the networked lines that need the security
  engineer's review under dev-images 3.14, next to that package's four, so any change to its flags, image or mounts,
  or to 3.12's egress controls, goes to that review again. **Where both exceptions are recorded:** neither dev-images
  3.14, skill `dev-containers`, REPO-7, `AGENTS.md`, foundations nor decision 0010 is in this package's paths, so
  besides this plan and the fragment's header comment:
  - the coder's stage 4 handback proposes a skill update for `dev-containers`:
    - rule 2's two sentences ("No credentials in environment variables either" and "The one exception is the deploy
      container") gain the CI-only `make pin-check` container and its `GITHUB_TOKEN` (owner-decisions-1 item 4);
    - rule 2's "Recipe flags" bullet gains its CI-only bare `--env PIN_CHECK_GITHUB_TOKEN`, the one reviewed
      `--env`, never used on the Mac;
    - rule 7 gains `make pin-check` as the one networked run of project code, fenced as owner-decisions-1 item 1
      says, with any change to its line, its image or 3.12's egress controls going to security review;
  - the orchestrator records in the tracker that dev-images 3.14's list of networked lines gains this one, with its
    CI-only `--env`, and that the separate doc package after pin-check merges (owner-decisions-1 item 4) updates the
    wording of REPO-7, `AGENTS.md` "Containers", foundations section 1's REPO-7 row and decision 0010's consequence.
    That wording must also cover `images.yml`'s BuildKit builder, which already receives short-lived GHCR push tokens
    in CI (above), or the owner names it as its own exception.
- Both targets in `.PHONY`; no other recipe line, no `$(shell)`, `$(MAKE)`, `define` or line ending in `\`.

### 3.15 `.github/workflows/pin-check.yml`

- `name: pin-check`. Triggers: `push` and `pull_request`, all branches, no path filter, so it runs on every push (D4),
  and `workflow_dispatch`. No `pull_request_target`, `workflow_run` or `schedule`.
- `permissions: contents: read` at the top, nothing else; no `id-token`, no `${{ }}` in any `run:`. The only
  `secrets.` reference is `secrets.GITHUB_TOKEN`, in step 3's `env` (owner-decisions-1 item 3).
- One job `pin-check` (also its `name`, the status check), `runs-on: ubuntu-24.04`, `timeout-minutes: 15`:
  1. `actions/checkout@3d3c42e5aac5ba805825da76410c181273ba90b1  # v7.0.1` with `persist-credentials: false`, so no
     token is on disk for a container;
  2. `run: make pin-check-test CONTAINER_CLI=docker`;
  3. `run: make pin-check CONTAINER_CLI=docker`, with `env: PIN_CHECK_GITHUB_TOKEN: ${{ secrets.GITHUB_TOKEN }}` on
     this step only, so the job's `contents: read` token reaches `api.github.com` alone (3.12) and lifts GitHub's
     anonymous limit, which shared runner addresses would otherwise exhaust now and then (section 9 item 2).

  No `continue-on-error`: a violation exits 1, so make and the job fail. Docker pulls the `go` lock digest
  anonymously, as `terraform.yml` does for `infra`.
- Inline comments with two spaces before `#`; it must pass `make lint` (actionlint and yamllint).

### 3.16 Interfaces others rely on

- **`contracts/pin-exceptions.yaml`:** the gate's layout, the `pin` forms of 3.11 (at most 111 characters, for
  `make lint`), a GitHub advisory URL of critical severity that, for an action or a Go module, names it; at most 7
  days per exception. An exception is added in the same change as the young pin.
- **Conventions every later package follows,** so that `make pin-check` passes:
  - an action: a full commit SHA and `# <tag>`, the tag having a GitHub release; a local action as `./<path>` or
    `$/<path>`, inside the root, with no `testdata` component and no symlink on the way;
  - an image reference written literally, never assembled from variables (`:$(VERSION)`, `${{ }}`);
  - an image anywhere pin-check reads: written with its host, as `<repo>@sha256:<hex>` under its comment line;
    `built` only for `ghcr.io/andreibadescu/polycloud-*`; a multi-arch index for linux/amd64 and linux/arm64;
    **only from `docker.io` or `ghcr.io`**, the registries live mode supports (3.12; others are a later increment's,
    section 9 item 1), and on Docker Hub with the full path, `docker.io/library/<name>` for official images;
  - where an image pin may stand, each under its comment line (3.6), per file kind; a digest anywhere else, such as
    inline in a `run:` script, fails:
    - Containerfiles: `FROM` and `--from` (3.7);
    - make files: `<NAME> := <pin>` (or `=`, `?=`);
    - workflows: the job's `container` (or its `image`) and `services.<id>.image`, in block style with the value on
      the same line; `uses: docker://<pin>`; and an `env` entry `<KEY>: <pin>`, workflow- or job-level, which a
      `run:` step reads as `$KEY`, never inline (as `images.yml` does for BuildKit and Syft);
    - action files: `runs.image: docker://<pin>` (lowercase prefix), or a relative path inside the root, outside
      `testdata/`, to an existing build file named as 3.4 reads; a local action without an action file has its
      build file read the same way;
  - **a YAML pin line fits 120 columns:** the pin can't be broken and the forms that wrap a value fail `unreadable`,
    so `indent + len(key) + 2 + len(<repo>) + 72 ≤ 120`, plus 9 for `docker://`, and the comment line above fits
    too. Keep image pins in a workflow-level or job-level `env` with a short key. For example, a service at
    `services.<id>.image` allows a `<repo>` of at most 33 characters, and a step's `- uses: docker://` at most 25;
    today's `images.yml` lines are 113 and 108 columns (section 9 item 11);
  - OS packages only through `apt-get` or `apt`, each `<name>=<version>`, in a stage whose `FROM <stage>` chain
    copies exactly one dated snapshot settings file and otherwise leaves `/etc/apt` and `APT_CONFIG` alone (3.7),
    with the build context of 3.7. The settings file's target name is one apt reads (no leading `.`, no extension or
    `.conf`), and it holds only dev-images 3.3's lines, byte for byte; other apt settings need a reviewed change to
    pin-check first. No apt line may follow the `rm -f` of the settings file anywhere in the chain;
  - **the bound stages:** every stage with an apt line of its own, and all its ancestors. A stage with no apt line,
    such as a runtime stage `FROM base`, isn't bound, unless a later stage that runs apt is built from it. Sibling
    stages are independent: one never sees another's `WORKDIR`, settings `COPY` or `rm -f`. In bound stages,
    "leaves `/etc/apt` alone" means: no `COPY` or `ADD` to `/`, `/etc`, `/etc/apt` or under it, every path
    resolved as 3.7 defines (joined to the effective `WORKDIR`, then Go's `path.Clean`, so `..` counts too) (so
    `COPY x /tmp/../etc/apt/y`, `COPY rootfs/ /`, `COPY conf/ /etc/`, and `COPY . .` before
    any `WORKDIR` fail), in shell or JSON form; no `RUN` word naming `/etc/apt` except the two `rm -f` commands;
    no `RUN --mount` `target` (or `dst`, `destination`) at `/`, `/etc`, `/etc/apt` or under it; no `RUN` with a
    `WORKDIR` at or under `/etc/apt` other than those two `rm -f` commands; and no `$`, `"`, `'` or `\` in a `COPY`
    or `ADD` destination, a `WORKDIR`, or a `RUN --mount` `target`, `dst` or `destination` (write the path bare; use
    the JSON form for a path with blanks; `$` elsewhere in a mount, such as `id=`, is fine);
  - in every Containerfile, `--mount` keys are read in any case (`TARGET=` and `Dst=` count as `target=` and
    `dst=`, `FROM=` as `from=`), a `--mount` value holding `"` fails `unreadable`, and so does a key that isn't
    plain ASCII letters (`'from'=`, `fr\om=`): write mount fields bare;
  - in every stage, `dpkg` installs only in 3.7's form with the bind mount from an earlier stage; any single-dash
    `dpkg` word holding `i` (`-Ri`, `-iG`) counts as an install;
  - in every Containerfile, none of what 3.7 refuses: a parser directive (`# syntax=`, `# escape=`, `# check=`, or
    any comment of the form `# <word>=`), a heredoc (`<<`), `ONBUILD`, an `ADD` of a URL or an SCP-style Git
    source `<user>@<host>:<path>` (any user) in either form, `$`, `"`, `'` or `\` in an `ADD` source, and a `COPY`
    or `ADD` starting with `[` that isn't a JSON array of at least two strings;
  - Go: no `go.work`, `go` and `toolchain` no newer than `pins.yaml`'s Go, complete `go.sum`, public modules;
  - Terraform: `required_version` equal to `pins.yaml`'s `terraform`, exact provider versions **from
    `registry.terraform.io`**, the only provider registry live mode supports, local module sources only, inside the
    root and with no `testdata` component, no symlink on the way and no cycle; every provider a module uses (a `provider` block, or a
    resource's type prefix or `provider` argument) has a `required_providers` entry in that module, `terraform`
    excepted; every module that declares `required_providers`, stacks and shared modules alike, commits its own
    `.terraform.lock.hcl` with three `h1:` hashes (dev-images 3.8: `make terraform-init` runs `init
    -lockfile=readonly` in every module, and `make terraform-lock-patch` writes the lock), and each lock locks every
    provider its own tree of local modules requires. pin-check checks each module holding a lock as a root (3.10),
    and a child without one through its roots' locks.
- **Targets:** `make pin-check` (live), `make pin-check-test` (offline); CI form `CONTAINER_CLI=docker`; status check
  `pin-check`.

## 4. Choices and values

| Choice | Value | Why |
|---|---|---|
| Module | `github.com/andreibadescu/polycloud/tools/pin-check`, `go 1.27`, no other directive | The repository's path (owner decision 2.2); the image's Go 1.27.4 (`pins.yaml`, released 2026-11-10) builds language 1.27 |
| Main package | `tools/pin-check/cmd/pin-check/` | Design 3.10's `cmd/<name>/` convention; the name is unique under `tools/` |
| Image | `POLYCLOUD_GO_IMAGE` (live), `GO_IMAGE` (offline) | Owned images, digest-pinned and exempt from age (dev-images 3.10); the networked run takes only the committed digest |
| Container size | 2 CPUs, 2G, both targets | A Go build of the standard library with no cache, inside dev-images' one-shot budget (estimate) |
| Action | `actions/checkout` v7.0.1, `3d3c42e5aac5ba805825da76410c181273ba90b1`, released 2026-07-20 | The pin `lint.yml` already uses, checked at the source in repo-skeleton [S9 there]; pin-check checks it live (V3) |
| Runner | `ubuntu-24.04`, 15 minutes | As the other workflows |
| Age | 7 days, UTC dates, a future date too young | REPO-4 and the gate's rule |
| Go boundary | `T` = 00:00 UTC of today minus 6 days; 9 samples, at least 5, lower median | 3.12 |
| Own images | prefix `ghcr.io/andreibadescu/polycloud-` | dev-images 3.10, owner decision 2.2 |
| Exceptions advisory | `https://github.com/advisories/GHSA-` and three groups of 4 from `23456789cfghjmpqrvwx` | One source with a severity for every CVE [S8, S19] |
| HTTP | hosts, redirects, addresses and limits of 3.12; `User-Agent: polycloud-pin-check`; `X-GitHub-Api-Version: 2026-03-10` | 3.12, section 8 |
| File limit | 1 MiB per file read | Fails closed on anything unexpected |

## 5. Skills the coder must load

`implement-plan`, `security`, `dev-containers`, `developer-platform` and `terraform`. On the Mac only git, make and
the `container` CLI run; Go builds and tests only in the `go` image, offline except `make pin-check`. Commits follow
`AGENTS.md`.

## 6. Verification

QA works in the worktree on the Mac with git, `/usr/bin/make` (GNU Make 3.81) and the `container` CLI, after
`container system start` if needed. Containers QA starts by hand mount the worktree read-only, if anything, and use
`--network none` unless a step says otherwise. Probe files are created and removed from the host shell (no project
code runs on the host), and V5 leaves `git status --porcelain` empty. Every network read QA or the coder makes by
hand, V7's included, runs in `CURL_IMAGE` as V0 does, with `curl -4`, never on the Mac; there is no exception, not
even git on the host.

**The live budget on the Mac** (section 9 items 2 and 3). The home network's one public IPv4 address carries Docker
Hub's 100 anonymous pulls for every device behind it, the personal homelab included (CON-3): stage 1 measured
`ratelimit-limit: 100;w=3600`, a one-hour window, though Docker's page says 6 hours (owner-decisions-1 item 5,
[S13]). It also carries GitHub's 60 anonymous API calls an hour (the Mac never sends a token, 3.12). pin-check's
share, the coder and QA together, is at most **54 Docker Hub manifest reads in any 6 hours (three live runs),
leaving 46 pulls for the homelab and the Mac's image builds even within one window, and at most 55 GitHub API calls
in any hour, against GitHub's 60**. The 6-hour figures below are kept on purpose: they are stricter than the
measured one-hour window needs, and safe whichever window Docker Hub applies. The steps
below fit: QA's V3 to V5 make about 53 (17 for V3, 18 for V4 with its exception's advisory lookup, 1 for V4's
advisory search, 17 for V5), and the coder's V0 about 18 plus at most two more live runs, about 52 (estimates). So:

- V0 counts as one live run: (c) reads the six Docker Hub indexes and their two platform manifests each, 18 reads,
  and (a) uses (c)'s Debian reads rather than its own;
- the stage 4 coder makes at most three live runs, V0 included if in the same window, in any 6 hours, and debugs
  otherwise with recorded mode and the unit tests' fakes;
- QA's V3 to V5 are its three live runs, started at least 6 hours after the coder's last live run, and V4's
  hand-made reads (one index page, three lookups, one advisory search) and V7's ref advertisement (no API call, no
  Docker Hub read) are the only others in that window;
- after a Docker Hub or GitHub rate-limit failure, or pin-check's Docker Hub reserve or unreadable-count stop (3.3),
  nobody runs `make pin-check` or any other Docker Hub read on the Mac until 6 hours after the first run of that
  window; QA reports the step as blocked by the budget rather than failed.

**If every source fails at once while the Mac is online** (in V0, or a live run ending `pin-check: network
unreachable` or `network lost`), the coder or QA doesn't re-run: it stops and reports, as section 9 item 10 says.

**V0. Spike (coder, stage 1, before any code; results labelled measured in the handback).** With `CURL_IMAGE` from
`make/containers.mk` (`container run --rm --user 65534:65534 --cpus 1 --memory 256M --entrypoint /bin/sh`, default
network, no mounts; it only reads public JSON, as dev-images V1.5). Every request uses `curl -4` (`--ipv4`): the
default network can give the container IPv6 and Docker Hub's hosts are dual-stack [S29], while pin-check dials IPv4
only (3.12). So each host is shown answering over IPv4, and the `ratelimit-remaining` recorded is the IPv4
address's count, the one pin-check's reserve reads and section 6 budgets, not an IPv6 /64's [S13]:

- (a) **sources:** every host of 3.12's list has an A record (IPv4 only, 3.12), and each row of 3.12's live table
  answers anonymously with the fields named: the release, commit and advisory endpoints with the API version header
  (record `severity` and `vulnerabilities[].package` of GHSA-8984-84r5-8mvx); the ref advertisement of
  `actions/checkout`, where `refs/tags/v7.0.1` peels to `3d3c42e5…`; Docker Hub's challenge, token, the Debian index,
  one platform manifest and its config blob, every manifest request with 3.12's `Accept` (record each image's media
  type, in (c) too); the same on GHCR for `POLYCLOUD_GO_IMAGE`; `.info` and lookup for
  `golang.org/x/text@v0.3.0`; one index page; `hashicorp/aws` 6.74.0 and Terraform 1.17.3. The GitHub answers carry
  `x-ratelimit-limit: 60`, and Docker Hub's manifest answers carry `ratelimit-remaining` (record its exact form,
  measured in stage 1 as `<n>;w=3600`, with `ratelimit-limit: 100;w=3600`, and whether any answer lacks it);
- (b) **the redirect hosts** of both blob downloads, recording which one answered. Docker Hub's must be one of its
  two pull CDNs, `production.cloudflare.docker.com` or `production.cloudfront.docker.com`, and GHCR's
  `pkg-containers.githubusercontent.com` (3.12). Any other host: stop and report, since the allowlist is a security
  decision;
- (c) **the repository's pins against the live rules:** every action's tag peels to its SHA and the later of release
  and commit dates is at least 7 days old; every image digest is a linux/amd64 and linux/arm64 index, and for each
  `released` pair both configs' `created` (from 2000 on) are on or before the comment date (`Makefile`,
  `make/containers.mk`, both Containerfiles, `images.yml`); the seven GitHub-release tools' `published_at` dates are on
  or before their `released`; Terraform 1.17.3 and `hashicorp/aws` 6.74.0 are at least 7 days old. Any failure:
  stop and report, since the fix is in another package's paths;
- (d) **Go's first-seen order:** for `T` as in 3.12, the 9 sample record numbers, their lower median, and the spread of
  the middle five; the record of `golang.org/x/text@v0.3.0` is below the median, and that of a version from the
  index's last hour is above it. If the middle five spread over more than 100,000 records (about a day of the index,
  estimate) or the order doesn't hold, stop and report.

**V1. Static (stages 1 and 4).**

1. `make lint` exits 0 with `pin-check.yml` and `contracts/pin-exceptions.yaml`. `make help` lists `pin-check` and
   `pin-check-test`.
2. `make/pin-check.mk` passes repo-skeleton V4's searches: no `$(shell` or `${shell`, no `$(MAKE)` or `${MAKE}`, no
   `define`, no line ending in `\`, `#` only in column 1 of comment lines; both targets in `.PHONY`.
3. `make -n pin-check` prints one line: `container run --rm --user 10001:10001 --volume <root>:/work:ro --workdir /work
   --cpus 2 --memory 2G  ghcr.io/andreibadescu/polycloud-go@sha256:<the lock digest> sh tools/pin-check/run.sh live`,
   with two spaces before the image, where the empty `$(PIN_CHECK_TOKEN_FLAG)` stands (QA compares words, not
   spacing), and with no `--network`, `--env`, `--name`, `--detach` or other volume; the same with `IMAGES=local`, and the same with
   `PIN_CHECK_GITHUB_TOKEN=x` in the environment (no token on the Mac). As a dry run only, nothing executed,
   `make -n pin-check CONTAINER_CLI=docker GITHUB_ACTIONS=true RUNNER_ARCH=ARM64` prints the `docker run` line with
   the bare `--env PIN_CHECK_GITHUB_TOKEN` before the image, and no value. For `PIN_CHECK_TOKEN_FLAG`'s rule (3.14):
   `make -n pin-check PIN_CHECK_TOKEN_FLAG=--privileged` and `PIN_CHECK_TOKEN_FLAG=--privileged make -e -n pin-check`
   each stop with the error and print no container line; `PIN_CHECK_TOKEN_FLAG=--privileged make -n pin-check`
   prints the Mac line above, with no `--privileged` and no `--env`.
   `make -n pin-check POLYCLOUD_GO_IMAGE=ghcr.io/andreibadescu/polycloud-go@sha256:<64 zeros>` stops with the error and
   prints no container line. `make -n pin-check-test` prints `--network none` and the `GO_IMAGE` reference.
4. `contracts/pin-exceptions.yaml` is exactly `exceptions: []` and a newline, and `make images-pin-test` still exits 0
   (the gate reads it for both real images).
5. `tools/pin-check/go.mod` holds only the module and `go 1.27` lines; there is no `go.sum`; no file outside the
   package's paths changed (`git diff --stat main...`).
6. `tools/pin-check/run.sh`'s `live` mode runs only `go build -o /tmp/pin-check ./cmd/pin-check` and then the binary,
   with no `gofmt`, `go vet` or `go test`, after the environment of 3.14 step 2 (QA reads it).

**V2. Offline tests, with recorded metadata (D1, D3; REPO-4).**

1. `make pin-check-test` exits 0; its output shows `gofmt`, `go vet` and `go test` clean, `pin-check: expect ok:` for
   every fixture of 3.13, both exit-status controls, and `pin-check-test: ok`.
2. QA reads each fixture's `expected.txt` against its files and 3.13: the eight D1 fixtures each hold one line with the
   file, line, rule and pin of the named case; `compliant`, `exceptions-empty-key` and `testdata-skip` hold none;
   `testdata-noskip` holds the `image-digest` line for `containers/probe/Containerfile`; every regression case has its
   line and no line is unexplained.
3. In an offline `GO_IMAGE` container, QA builds pin-check as `run.sh` does and runs it on `action-tag` with
   `-expect /dev/null`: exit 1 with an `extra:` line, so `-expect` can fail.

**V3. Live, on the repository, with a probe under another package's `testdata/` (D2, D3; REPO-4).** QA writes
`containers/testdata/pin-check-probe/Containerfile` with the single line `FROM docker.io/library/debian:trixie-slim`.
`make pin-check` exits 0 and ends with the `ok` line in live mode, so the probe was skipped. QA counts the pins by
reading and compares: today `actions 5, images 9, os-packages 10, apt-snapshots 1, tools 10, go-mod-files 2,
go-modules 0, terraform-modules 1, providers 1, exceptions 0`, recounted if other packages have merged. Neither the
probe nor the fixtures under `tools/pin-check/testdata/` and `containers/testdata/` are counted.

**V4. Live negatives, in one run (D3; REPO-4).** QA moves the probe to `containers/pin-check-probe/Containerfile` and
adds these probes, all untracked except the exceptions file. The three reads they need (one index page to find the
young module version, the checksum database's lookups for the `go.sum` lines, and one advisories-API search for a
`high` advisory) run in `CURL_IMAGE` exactly as in V0 (default network, no mounts, `--user 65534:65534 --cpus 1
--memory 256M`, `curl -4`), never on the Mac, and count against the live budget above; QA writes the probe files from the host
shell, from that output:

1. `.github/workflows/zz-probe.yml` with two steps, `uses: actions/checkout@v7.0.1` and
   `uses: actions/checkout@3d3c42e5aac5ba805825da76410c181273ba90b1  # v7.0.0`;
2. `containers/zz-probe/Containerfile`: the Debian comment and `FROM` lines of `containers/go/Containerfile`, the date
   changed to 2020-01-01;
3. three Go modules, each a `go.mod` (`module example.com/<dir>`, `go 1.27`) and a `go.sum` with the lines of the
   checksum database's lookup: `tools/zz-probe-old/` requiring `golang.org/x/text v0.3.0`; `tools/zz-probe-young/`
   requiring a tagged version that the index first cached in the last 24 hours; `tools/zz-probe-sum/` requiring
   `golang.org/x/text v0.3.0`, with one base64 character inside the `h1:` hash of its `/go.mod` line replaced by
   another, so the line stays well formed;
4. `contracts/pin-exceptions.yaml` with one entry for the young module of 3 and the URL of a GitHub advisory whose
   severity is `high` (QA finds one with the advisories API).

`make pin-check` exits 1 and prints exactly these violations, and no other: `image-digest` for
`containers/pin-check-probe/Containerfile`, the file that was skipped under `testdata/`; `action-sha` for each line of
1 (a tag instead of a commit; then the commit with another tag than its first occurrence in output order,
`.github/workflows/images.yml`'s `v7.0.1`); `image-comment` for 2 only (dated differently from the digest's first
occurrence, `containers/go/Containerfile`, while `make/containers.mk` and `containers/infra/Containerfile` match it);
`age` for the young module; `go-sum` at the changed line of `tools/zz-probe-sum/go.sum` (it differs from the checksum
database); `exceptions` for the entry (not critical). Nothing for `tools/zz-probe-old/`, which passes.

**V5. Clean again.** QA removes every probe and restores the exceptions file with
`git checkout -- contracts/pin-exceptions.yaml`; `git status --porcelain` is empty, and `make pin-check` exits 0.

**V6. Egress guard (section 8).** In an offline `GO_IMAGE` container with `run.sh`'s environment (3.14),
`go test -v -run TestEgress ./...` in `tools/pin-check` passes, and QA reads that the tests cover:

- the dialer uses `tcp4`, and a resolver fake that returns both AAAA and A records leads to a connection to the IPv4
  address only: no IPv6 connection is made;
- every IPv6 address is refused at the control hook, public ones (`2000::/3`) included;
- every IPv4 range of 3.12 is refused (one address from each), and a public IPv4 address is allowed;
- a host off the allowlist is refused before any lookup; `http://` is refused; a Docker Hub blob redirect to
  `production.cloudflare.docker.com` and one to `production.cloudfront.docker.com` are both followed, and a
  redirect to a host off the list is refused; no `Authorization` goes on a cross-host redirect; a response over
  8 MiB is refused;
- the no-network stop is independent of order (3.3): three failed connections to two hosts with no success stop
  with `network unreachable`; three failures on one host followed by a failure on a second host stop at the fourth;
  a success followed by three failures on two hosts stops with `network lost`;
- the Docker Hub reserve (3.3), with a fake: `ratelimit-remaining: 39;w=3600` makes the remaining Docker Hub pins
  fail `metadata` with the reserve message and sends no further Docker Hub request; `40;w=3600` keeps reading; an
  answer with no `ratelimit-remaining` header keeps reading; `;w=21600` and `abc` each stop Docker Hub reads with the
  "pull count unreadable" message.

`go test -v -run TestToken ./...` passes too, and proves owner-decisions-1 item 3's "never logged or sent to any
other host" for a known test token, with fakes standing in for every host of 3.12:

- with `PIN_CHECK_GITHUB_TOKEN` set, the `api.github.com` fake receives `Authorization: Bearer <token>`; the fakes
  for `github.com` (the ref advertisement), both registries and their token realms and CDNs, the three Go hosts and
  both Terraform hosts receive no header carrying the token, and a redirect from the `api.github.com` fake is
  refused without following it;
- with the variable unset or empty, no request carries an `Authorization` header except the registries' anonymous
  tokens;
- after start, the process environment no longer holds the variable;
- in runs that fail every way the tool can (a 401, a 403 rate limit, a 500, a refused connection, malformed JSON,
  a violation whose detail would contain the token), the captured stdout and stderr never contain the token's value,
  and the output filter replaces a planted occurrence with `***`.

`go test -v -run TestRegistry ./...` passes too, and covers platform matching (3.6): an index fake whose arm64 entry
has `variant: v8`, with an `unknown/unknown` attestation entry and a second linux/amd64 entry, passes, and only the
first linux/amd64 entry's config is read. It also covers media types: a fake that answers 404 unless `Accept` names
the OCI index type proves every request sends it; a Docker manifest-list index passes; a digest whose body is a
single `application/vnd.oci.image.manifest.v1+json` (and one of `application/vnd.docker.distribution.manifest.v2+json`)
fails `image-digest`; an index whose linux/amd64 entry leads to a body of type
`application/vnd.oci.image.index.v1+json` fails `metadata` ("unexpected platform manifest type").

**V7. Workflow, static (D4; SEC-2).** `pin-check.yml` has the triggers, permissions and steps of 3.15: only
`contents: read`; no `id-token`, `${{` in a `run:`, `continue-on-error`, `pull_request_target` or `workflow_run`;
the only `secrets.` reference is `PIN_CHECK_GITHUB_TOKEN: ${{ secrets.GITHUB_TOKEN }}` in the `env` of the
`make pin-check` step, and the `make pin-check-test` step has no token; `persist-credentials: false`; the one `uses:` is the full SHA with `# v7.0.1`, equal to the commit
that `refs/tags/v7.0.1` peels to in `https://github.com/actions/checkout.git/info/refs?service=git-upload-pack`,
read in `CURL_IMAGE` as in V0 (a) (its `^{}` line if the tag is annotated). It costs no GitHub API call.

**V8. After the owner pushes (D4; supporting, since pushing is the owner's call).** Read anonymously with
`CURL_IMAGE`: `repos/andreibadescu/polycloud/actions/runs?head_sha=<the pushed commit>` lists a `pin-check` run that
succeeded, and its `jobs` show the job with both make steps successful. Job logs need a sign-in, so the
orchestrator relays the `pin-check` job's log from `gh run view <run id> --log --job <job id>` within the scopes it
has, as for dev-images V10.1, into `.work/pin-check/`; QA labels it relayed and checks that the `make pin-check`
step's printed `docker run` line has the bare `--env PIN_CHECK_GITHUB_TOKEN` and no value, and that the log holds no
`Authorization`, no `Bearer` and no token text other than GitHub's `***` mask. A failing run needs a pushed violation: only
if the owner chooses, a scratch branch with V4's workflow probe shows the run failing at `make pin-check`, and the owner
deletes the branch afterwards. Otherwise D4's failure half rests on V2's exit-status controls and V7 (no
`continue-on-error`).

**Evidence map:**

| Item | Proved by |
|---|---|
| D1 | V2.1, V2.2 |
| D2 | V3 |
| D3 | V3 and V4 (the same file skipped, then failing), V2.2 (`testdata-skip`, `testdata-noskip`) |
| D4 | V8, with V2.1's exit-status controls and V7 |
| REPO-4 | V2, V3, V4 (every kind, its form and its age; exceptions only with a critical advisory) |
| SEC-2 | V1.3, V6 (`TestToken`), V7 and V8: no long-lived credential; on the Mac anonymous reads only; in CI only the job's short-lived `contents: read` `GITHUB_TOKEN`, sent to `api.github.com` alone and never printed, the owner's named exception to REPO-7 (owner-decisions-1 item 4); no stored secret, no `id-token`; section 8 |

## 7. Cost

- **Billable:** nothing. Containers run on the Mac; GitHub's standard runners are free for public repositories; every
  source is a free public API.
- **Estimated cost per hour:** $0 (estimate).
- **Spend request:** QA doesn't need one.
- **Teardown:** nothing persists: every container is `--rm`, with no volume. QA removes its probes in V5 and checks
  `git status`. The pulled `go` image may stay in the local image store.

## 8. Security

- **Identities and permissions:** on the Mac pin-check uses no credential: every source is read anonymously. In CI,
  by owner-decisions-1 item 3, the `make pin-check` step passes the job's own `GITHUB_TOKEN` (`contents: read`,
  short-lived, issued per job, never stored) into the container as `PIN_CHECK_GITHUB_TOKEN`, and pin-check sends it
  to `api.github.com` alone (3.12). The checkout doesn't persist the token, the `pin-check-test` step gets none, and
  there is no `id-token` (design 3.11). So nothing long-lived is added (SEC-2). No other make target hands a
  container a credential, and pin-check's workflow hands one only to this step's container; `images.yml`'s BuildKit
  builder, which receives short-lived GHCR push tokens from buildx, is dev-images' existing case and unchanged
  (3.14). This is a **named exception to REPO-7**, `AGENTS.md` "Containers",
  decision 0010 and skill `dev-containers` rule 2, which the owner allowed on 2026-12-10 (owner-decisions-1 item 4;
  3.14 records it and where the wording changes go). How the plan proves the token is
  never logged or sent elsewhere: the fragment passes it only under `CONTAINER_CLI=docker`, by bare name, and V1.3
  shows both forms; `TestToken` (V6) checks every host and every failure path; V7 checks the workflow; V8 checks the
  real job log.
- **Secrets:** none handled. Fixtures hold made-up digests and hashes only; secret scanning covers them like
  everything else (design 3.1).
- **Exposure, the networked live run** (`make pin-check`): the owner chose it on 2026-12-10 (owner-decisions-1 item 1,
  option A) as a named exception to dev-images owner decision 2.12, which otherwise gives the network only to
  one-shot, pinned download steps; it is one of the networked lines that need security review (dev-images 3.14). Its
  fence:
  - what runs: pin-check only, built in that container from the read-only worktree with `GOPROXY=off` and
    `-mod=readonly` from a module with no dependencies, so no downloaded code runs, as decision 2.12 also requires;
  - where: the committed `go` image digest, enforced by `$(origin)`; no volume, so no cache an offline run wrote is
    read; no ports; the worktree read-only. **On the Mac:** no credentials and no environment. **In CI:** only
    `PIN_CHECK_GITHUB_TOKEN`, the job's `contents: read` `GITHUB_TOKEN`, sent to `api.github.com` alone (3.12,
    owner-decisions-1 items 3 and 4, a named exception to REPO-7);
  - what it reaches: HTTPS over IPv4 only (`tcp4`, no IPv6 connection ever, since a home LAN's IPv6 addresses are
    global [S22]) to the fixed public hosts of 3.12, never a private, loopback, link-local, LAN, vmnet or tailnet
    IPv4 address, checked on the address dialled. QA measured that the default network reaches the home router, the
    homelab and the tailnet (dev-images section 8); this guard keeps pin-check off all of them, whatever DNS says;
  - what it parses: untrusted JSON, ref advertisements and manifests, capped at 8 MiB, with timeouts; a manifest or
    config whose SHA-256 doesn't match its digest is refused;
  - what it spends: at most 18 Docker Hub pulls per run from the home network's shared budget, with an in-run stop
    when fewer than 40 remain (3.3) and a cap of three live runs in any 6 hours on the Mac (section 6, section 9
    item 3), so the personal homelab can still pull (CON-3);
  - residual: the guard is project code, so it is only as good as its review and V6's tests.
- **Supply chain:**
  - all six pin kinds checked in form and age across the repository, with the gate kept for `containers/`;
  - dates from server records where they exist; author-set dates (commit times, `created`, `.info`) only make results
    stricter;
  - imposter commits refused: an action's commit must be its upstream tag's;
  - exceptions only for a critical, unwithdrawn GitHub advisory, which for an action or a Go module must name it, and
    for at most 7 days;
  - residual, accepted and listed in section 9: tool dates without a GitHub source are as recorded; image tags aren't
    re-resolved; the Go boundary is approximate by minutes; an old release's tag moved to a commit with a backdated
    date passes both date checks (a new release still fails on its release date); for an image, APT snapshot, tool,
    Terraform or provider exception, only review ties the advisory to the pin;
  - pin-check itself: standard library only, built with the pinned Go of the committed image.
- **Make:** one variable, `PIN_CHECK_TOKEN_FLAG`, set from `CONTAINER_CLI` with an `$(origin)` check; the
  `$(origin)` check on the image; recipe lines only `$(CONTAINER_CLI) run`, with fixed paths; the lexical rules
  (V1.2).

## 9. Risks and open questions

1. **Later pin kinds are out of scope** (orchestrator, 2026-12-10, owner-decisions-1 item 2); the tracker records
   them for the increments that add them:
   - image references in GitOps manifests, Talos patches and Terraform resources;
   - Helm chart versions and repositories, in Terraform (`helm_release`) and in GitOps sources (Argo CD
     `Application`s);
   - Git and URL sources in GitOps: Argo CD `Application` Git sources (`repoURL` and `targetRevision`) and Kustomize
     remote `resources` (a Git URL with `?ref=`, or a release-asset URL such as an `install.yaml`);
   - language lockfiles (npm, pip, Maven, NuGet, Cargo);
   - Containerfiles with another build context;
   - remote Terraform modules;
   - image registries other than `docker.io` and `ghcr.io` (such as `gcr.io`, `mcr.microsoft.com`,
     `registry.k8s.io`, `quay.io`, `factory.talos.dev`), and provider registries other than `registry.terraform.io`;
   - cluster and VM definitions:
     - Talos and Kubernetes versions written as versions rather than images, such as the Talos provider's
       `talos_version` and `kubernetes_version` in `infra/baremetal/` and `infra/macbook/` stacks, and the `version`
       fields of Cluster API manifests in `clusters/<site>/`;
     - kind node images in a kind configuration under `clusters/` (the Mac's kind clusters set their ranges
       explicitly, foundations 3.5, which takes a configuration file);
     - VM disk images by URL with their checksums, such as the Talos lab VMs' Image Factory disk images and the TOP-5
       VMs' cloud images, in Terraform resources or under `clusters/`.

   Until pin-check is extended, such a pin does one of three things. It fails closed: an unsupported package manager,
   module source or registry. It passes unread inside a file pin-check reads: a `helm_release`, a Talos version, a
   disk image or an image in any `*.tf` block other than `terraform`, `module` and the lock file's `provider` (3.10).
   Or it sits in a file kind outside 3.4 and isn't read at all.
2. **GitHub's anonymous limit** is 60 API calls an hour per originating IP address [S9]; a live run makes about 17
   today.
   - **On the Mac** section 6 caps pin-check at 55 calls in any hour, and the Mac never sends a token.
   - **In CI** hosted runners share outbound addresses with other tenants' jobs, so anonymous calls would fail now
     and then for reasons that aren't violations. So by owner-decisions-1 item 3 the `make pin-check` step sends the
     job's `GITHUB_TOKEN` to `api.github.com`, where the limit is 1,000 calls an hour per repository [S9]; a push
     spends about 17 of them.
   - A limit hit fails `metadata` with the reset time; in CI a re-run after it fixes it.
3. **Docker Hub's anonymous limit** is 100 pulls per IP, counted per manifest. Stage 1 measured
   `ratelimit-limit: 100;w=3600`, a one-hour window, where Docker's page says 6 hours (owner-decisions-1 item 5,
   [S13]). A live run makes up to 18 manifest reads today, and each later Docker Hub image adds 2 or 3.
   - **On the Mac the budget is shared.** It belongs to the home network's one public IPv4 address, and the personal
     homelab sits behind the same router (dev-images section 8), so its Docker Hub pulls, and the Mac's image builds,
     draw on the same 100. Spending it would stop the personal services from pulling until the window resets, an
     hour as measured (CON-3).
   - **So pin-check's share is capped:** at most 54 Docker Hub manifest reads in any 6 hours (three live runs),
     coder and QA together, leaving 46 for the homelab and the image builds even within one window (section 6).
     In-run, pin-check stops reading Docker Hub when `ratelimit-remaining` falls below 40 (3.3).
   - **No re-run within the window:** after a Docker Hub rate-limit failure or either Docker Hub stop, nobody runs
     `make pin-check` or any other Docker Hub read on the Mac until 6 hours after the first run of that window.
   - **The 6-hour cap and wait stay** although the measured window is one hour: they are stricter than needed and
     safe whichever window Docker Hub applies (owner-decisions-1 item 5).
   - **In CI,** shared runner addresses could make a run fail now and then (repo-skeleton section 9 item 3); a re-run
     there fixes it. GitHub states that its hosted runners aren't subject to Docker Hub's limits [S26], so this is
     if anything pessimistic.
4. **Upstream changes fail an unchanged repository:** a moved or deleted action tag, a removed digest, or an exception
   that turns unneeded after 7 days. Each is a real signal, or a one-line cleanup.
5. **Recorded tool dates:** `aws-cli` (tags only), `google-cloud-cli` and `go` have no GitHub release `source`, so
   their `released` dates are as dev-images checked them at the source; pin-check checks only their age.
6. **The Go boundary** relies on the index and the checksum database recording a first fetch seconds apart; V0 (d)
   measures it. If it ever proves unreliable, the fallback is the `.info` time alone, which is author-set and weaker.
7. **Exceptions need a GitHub advisory in the global database.** A critical fix with only a vendor advisory (a Debian
   DSA, say), or only a repository advisory not yet in the global database (which fails `metadata`, 3.11 check 4),
   can't be excepted; that case goes to the owner. And only for actions and Go modules does pin-check check that
   the advisory names the excepted pin (3.11 check 5): for images, APT snapshots, tools, Terraform and providers,
   GitHub's record has no package pin-check can match, so a copied advisory of other software would pass. Review of
   the exception, which comes in the same change as the young pin, checks that link. Accepted.
8. **V0 (c) may find a repository pin that fails a live rule** (for example a `created` a day after a comment date in
   the `Makefile`, which predates owner decision 2.7). The coder stops; the fix is a fast-path change in the owning
   package's paths, and this package waits for it.
9. **Size:** the package is planned in full but codes in four stages (section 1), each one fresh coder context.
10. **A broken container network on the Mac with a VPN on:** with Tailscale or an exit node on, a container on the
    default network can lose egress, intermittently, until someone fixes it by hand (skill `dev-containers`, "VPNs";
    dev-images section 9 item 14). `make pin-check` is the Mac's only routine networked run of project code, so it
    is where this shows: every lookup fails to connect while the Mac is online, from the start or part-way through.
    pin-check then stops after three failed connections in a row and ends `pin-check: network unreachable` or
    `pin-check: network lost` (3.3), rather than hanging for minutes and reading as broken pins. The rule, for V0, V3 to V5 and every later run: don't re-run; stop and report. The owner turns
    the exit node or Tailscale off, as dev-images owner decision 2.3 allows, and restarts the container system; if it
    still fails, restoring the route is a host step outside design 2.1 and the owner's call.
11. **Long pins fail `make lint`:** a pin can't be broken across lines, so yamllint's 120 columns bind every YAML
    line that holds one. An exception `pin` over 111 characters (an image `<repo>` over 39) breaks it, and the gate's
    layout allows no other form (3.11). Image pins in workflows and action files are bound the same way (3.16):
    `docker.io/pipelinecomponents/yamllint` (37), which the `Makefile` pins, would need 127 columns as a
    workflow-level `YAMLLINT_IMAGE:`. Nothing exceeds it today (`images.yml`'s lines are 113 and 108), but it would
    first show on the urgent critical-fix path or in a later workflow. The remedy for all of them is one fast-path
    change to `.yamllint.yaml` (repo-skeleton's path), for example turning on `allow-non-breakable-inline-mappings`,
    which accepts a mapping value with no blank in it; pin-check then raises its exception limit in the same change.

## Sources

Checked December 2026.

- [S1] GOPROXY protocol: `$module/@v/$version.info` returns `Time`, the commit time; versions are case-encoded; the
  `.info` data isn't authenticated: https://go.dev/ref/mod#goproxy-protocol
- [S2] Checksum database: `lookup/$module@$version` returns the log record number, the `go.sum` lines and a signed
  tree; a version not yet recorded is fetched before replying: https://go.dev/ref/mod#checksum-database
- [S3] `index.golang.org`: `Timestamp` is when proxy.golang.org first cached the version, sorted, `since` and `limit`
  up to 2000: https://index.golang.org/
- [S4] 9,284,587 index entries between 2026-07-04 and 2026-10-02 (third-party count, used only for the estimate):
  https://cyberxyz.io/blog/go-supply-chain-90-day-hunting-report-2026
- [S5] `go.mod` directives and `GOTOOLCHAIN=local`: https://go.dev/ref/mod#go-mod-file and
  https://go.dev/doc/toolchain
- [S6] Get a release by tag name (`published_at`):
  https://docs.github.com/en/rest/releases/releases#get-a-release-by-tag-name
- [S7] Get a commit object (`committer.date`): https://docs.github.com/en/rest/git/commits#get-a-commit-object
- [S8] Global security advisories (`severity` one of `critical`, `high`, `medium`, `low`, `unknown`; `withdrawn_at`;
  API version 2026-03-10): https://docs.github.com/en/rest/security-advisories/global-advisories
- [S9] REST API rate limits: 60 requests an hour per originating IP address for unauthenticated requests, and 1,000
  an hour per repository for `GITHUB_TOKEN` in GitHub Actions:
  https://docs.github.com/en/rest/using-the-rest-api/rate-limits-for-the-rest-api
- [S10] Smart HTTP reference discovery, `info/refs?service=git-upload-pack`, peeled tags as `<ref>^{}` right after the
  ref: https://git-scm.com/docs/gitprotocol-http and https://git-scm.com/docs/pack-protocol
- [S11] Registry token authentication (`WWW-Authenticate` bearer challenge) and the manifests API:
  https://distribution.github.io/distribution/spec/auth/token/ and
  https://github.com/opencontainers/distribution-spec/blob/main/spec.md
- [S12] Image index `platform`, and the config's optional `created`:
  https://github.com/opencontainers/image-spec/blob/main/image-index.md and
  https://github.com/opencontainers/image-spec/blob/main/config.md
- [S13] Docker Hub pull limits: the page says 100 per 6 hours per IPv4 address or IPv6 /64 for unauthenticated users,
  but stage 1 measured `ratelimit-limit: 100;w=3600`, a one-hour window (owner-decisions-1 item 5); counted per
  manifest pulled, one per architecture of a multi-arch image; the `ratelimit-limit` and `ratelimit-remaining`
  response headers: https://docs.docker.com/docker-hub/usage/pulls/
- [S14] Provider addresses and the registry protocol:
  https://developer.hashicorp.com/terraform/internals/provider-registry-protocol; the public registry's `GET /v1/providers/<namespace>/<type>/<version>` returns `published_at` (not in the protocol;
  used by HashiCorp's own client): https://github.com/hashicorp/terraform-mcp-server/blob/v1.4.1/pkg/client/types.go
- [S15] HashiCorp Releases API, `GET /v1/releases/{product}/{version}` with `timestamp_created`:
  https://releases.hashicorp.com/docs/api/v1/
- [S16] Version constraints and the dependency lock file (`h1:` and `zh:` hashes):
  https://developer.hashicorp.com/terraform/language/expressions/version-constraints and
  https://developer.hashicorp.com/terraform/language/files/dependency-lock
- [S17] Dockerfile reference: line continuation, parser directives (`syntax`, `escape`, `check`), heredocs,
  `ADD` with URLs and Git sources, `COPY --from`, `RUN --mount`: https://docs.docker.com/reference/dockerfile/
- [S18] apt-get options `-o`, `-c`, `-t`, `-S`/`--snapshot`, `-f`:
  https://manpages.debian.org/trixie/apt/apt-get.8.en.html
- [S19] GHSA ID format, `GHSA(-[23456789cfghjmpqrvwx]{4}){3}`, and unreviewed advisories published from the National
  Vulnerability Database:
  https://docs.github.com/en/code-security/concepts/vulnerability-reporting-and-management/github-advisory-database
- [S20] Docker Hub's registry API names official images `library/<name>` (`GET /v2/{name}/manifests/{reference}`,
  example `library/ubuntu`), and a path without `library/` is refused:
  https://docs.docker.com/reference/api/registry/latest/operations/GetImageManifest/ and
  https://github.com/distribution/distribution/issues/3856
- [S21] apt reads `apt.conf.d` files in order, a later setting wins, `APT_CONFIG` names the configuration file, and a
  source's `Snapshot:` field overrides `APT::Snapshot`: https://manpages.debian.org/trixie/apt/apt.conf.5.en.html and
  https://manpages.debian.org/trixie/apt/sources.list.5.en.html
- [S22] `container` IPv6 networking with NAT66 (issue closed 2026-01-02, PR merged 2025-12-22), as the bare-metal
  review cites: https://github.com/apple/container/issues/460 and https://github.com/apple/container/pull/975
- [S23] Global advisory `vulnerabilities[].package` with `ecosystem` (`go` and `actions` among them) and `name`:
  https://docs.github.com/en/rest/security-advisories/global-advisories#get-a-global-security-advisory
- [S24] A Docker container action's `runs.image` is a Dockerfile path or `docker://<image>`, and the runner refuses
  anything else: https://docs.github.com/en/actions/reference/workflows-and-actions/metadata-syntax and
  https://github.com/actions/runner/issues/1859
- [S25] Docker Hub's second pull CDN, Amazon CloudFront, on `production.cloudfront.docker.com` (release notes,
  2026-05-20), and Docker's allowlist naming both CDN hosts for pulls:
  https://docs.docker.com/docker-hub/release-notes/ and https://docs.docker.com/desktop/enterprise/allow-list/
- [S26] GitHub-hosted runners and Docker Hub's rate limits, as the developer-platform review cites:
  https://docs.github.com/en/actions/how-tos/write-workflows/choose-where-workflows-run/run-jobs-in-a-container
- [S27] A Docker Hub response without the rate-limit headers isn't counted (the docs text quoted in docker/docs#21090),
  and Docker Hub has answered `ratelimit-remaining: ;w=21600` with no count, as the bare-metal review cites:
  https://github.com/docker/docs/issues/21090 and https://github.com/docker/hub-feedback/issues/2081
- [S28] The GitHub runner's container actions: `runs.image` is a local path when its last component starts with
  `Dockerfile.` or `dockerfile.` or ends with `Dockerfile` or `dockerfile`; `docker://` matches in any case; a local
  action without `action.yml` runs its `Dockerfile` or `dockerfile`, as the developer-platform review cites:
  https://github.com/actions/runner/pull/1738, https://github.com/actions/runner/pull/1873 and
  https://github.com/actions/runner/blob/main/src/Runner.Worker/ActionManager.cs
- [S29] `registry-1.docker.io`, `auth.docker.io` and `production.cloudflare.docker.com` are dual-stack, and Docker
  Hub's IPv6 is generally available, as the bare-metal review cites: https://github.com/docker/hub-feedback/issues/2349
  and https://www.docker.com/blog/docker-hub-registry-ipv6-support-now-generally-available/
- [S30] GitHub's same-repository `uses: $/<path>` form (changelog 2026-07-30; workflow syntax), as the
  developer-platform review cites:
  https://github.blog/changelog/2026-07-30-reference-same-repository-actions-with-self-repository-syntax/ and
  https://docs.github.com/en/actions/reference/workflows-and-actions/workflow-syntax
- [S31] GNU make's `origin`: `file` for a variable a makefile defines, `command line` for one given on the command
  line, `environment override` only under `-e`, and a makefile assignment overriding a plain environment value:
  https://www.gnu.org/software/make/manual/html_node/Origin-Function.html and
  https://www.gnu.org/software/make/manual/html_node/Environment.html
- [S32] The registry serves an OCI index only to a request whose `Accept` includes
  `application/vnd.oci.image.index.v1+json`, otherwise 404 `MANIFEST_UNKNOWN`, as the plan review cites
  (`registry/handlers/manifests.go` in distribution); the manifest media types:
  https://github.com/distribution/distribution/blob/main/registry/handlers/manifests.go and
  https://github.com/opencontainers/image-spec/blob/main/media-types.md
- [S34] apt skips `apt.conf.d` entries whose names start with `.` or have characters or extensions outside its
  rules (`GetListOfFilesInDir` in `apt-pkg/contrib/fileutl.cc`), as the round-11 reviews cite:
  https://salsa.debian.org/apt-team/apt/-/blob/main/apt-pkg/contrib/fileutl.cc
- [S35] Terraform's root module is the working directory where it runs, and the dependency lock file "belongs to the
  configuration as a whole, rather than to each separate module", in that directory; each module declares its own
  `required_providers`; without a `provider` argument, a resource's provider local name is the first word of its
  type (checked December 2026, fix round 24):
  https://developer.hashicorp.com/terraform/language/files,
  https://developer.hashicorp.com/terraform/language/files/dependency-lock,
  https://developer.hashicorp.com/terraform/language/providers/requirements and
  https://developer.hashicorp.com/terraform/language/meta-arguments/provider
- [S33] BuildKit asks the buildx client over the session for registry tokens, and the client hands the daemon a
  push-scoped token, as the plan review cites: https://github.com/moby/buildkit/blob/master/session/auth/authprovider/authprovider.go
