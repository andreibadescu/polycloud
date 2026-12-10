# Plan: repo-skeleton

- **Owner:** developer-platform-engineer. **Consulted:** security-engineer.
- **Design:** [foundations](../architecture/foundations.md), sections 2.1, 3.1, 3.11 and 6; decisions 0001, 0005, 0006
  and 0010.
- **Facts checked** at the sources listed at the end, in December 2026.
- **Revised** in fix rounds 1 to 4 (2026-12-09), for the plan reviewer's and the security engineer's findings.

## 1. Goal, requirement IDs, done when

**Goal:** The shared files that every later package would otherwise edit or need first, each with this one owner,
namely the Makefile that includes make/*.mk with a help target, the .gitignore, the .editorconfig, the lint
configuration in .yamllint.yaml and .github/actionlint.yaml with a lint workflow, and the AGENTS.md index of section
3.1. It creates no other directory and no placeholder README, because each directory appears with the first package
that puts a file in it (section 3.1)

**Requirement IDs:** REPO-1, REPO-3, REPO-5, REPO-7, CON-5

**Done when:**

- D1. git check-ignore confirms that sample paths for state files, .terraform/, plan files, plan JSON and build output
  are ignored, and that a sample report under evidence/ is not
- D2. make help succeeds while no make/ directory exists, lists the targets of every make/*.mk fragment, including a
  test fragment added in a scratch branch, and the Makefile calls only the host tools listed in section 2.1
- D3. the lint workflow passes actionlint and yamllint in a container, uses only actions pinned by full commit SHA, and
  declares read-only permissions with no id-token
- D4. AGENTS.md names every top-level entry of section 3.1 and links to that section for the detail and the owners,
  without repeating the owners
- D5. the change adds no README and no empty-directory marker such as .gitkeep outside the listed paths, and git status
  shows no top-level entry outside section 3.1

**Paths this package may change:** `README.md`, `AGENTS.md`, `Makefile`, `.editorconfig`, `.gitignore`,
`.yamllint.yaml`, `.github/actionlint.yaml`, `.github/workflows/lint.yml`. This plan adds
`docs/plans/repo-skeleton.md` too.

## 2. Inputs relied on

This is the first package, so it uses no other package's outputs. It relies on these contracts:

- **Design 2.1:** the host runs only git and signing, `make`, the Apple `container` CLI, colima with the Docker CLI,
  kind and talosctl, and `make` targets call only those.
- **Design 3.1:** the layout table, which has 20 top-level entries, and its rules:
  - each package owns its own `make/<area>.mk`;
  - directories appear with their first file, and nobody adds placeholder READMEs;
  - fixtures that break a convention on purpose go under `testdata/`;
  - `.gitignore` covers `*.tfstate*`, `.terraform/`, plan files and plan JSON, and build output;
  - only reports under `evidence/` are committed.
- **Design 3.11:** each package has its own workflow files, permissions are least privilege, only `cleanup.yml` and
  `images.yml` get `id-token`, `pull_request_target` is banned, actions are pinned by full commit SHA, and CI uses the
  same images, by digest, as the Mac.
- **0001:** the shared files have one owner, and the Makefile and the checks must work before the directories they
  serve exist.
- **0005:** state lives at `~/.polycloud/terraform/<site>-<stack>/terraform.tfstate`, and set-aside copies are named
  `terraform.tfstate.wiped-<run-id>`. Plan files and plan JSON exist only in the deploy container's `/run/plans`.
- **0006 and 0010:** images are pinned by digest, dev containers run with the Apple `container` CLI and get no
  credentials, Terraform's working data in the deploy container goes to `/run/tf`, and dev containers run
  `init -backend=false`, which creates `.terraform/` in the stack directory.
- **Section 6, the `paths` of later packages:**
  - fragments: `make/{containers,terraform,address-plan,secret-scan,pin-check,credentials,plan-check,cleanup,cost-report,session,lab}.mk`;
  - workflows under `.github/workflows/`;
  - build output in `build/bin/linux-<arch>/` (`cloud-credentials`);
  - run records in `evidence/runs/<run-id>/`;
  - fixtures under `containers/testdata/` and `tools/*/testdata/`.

## 3. Approach

### 3.1 Files

| File | Change |
|---|---|
| `Makefile` | New. Includes fragments and has the `help` and `lint` targets |
| `.gitignore` | Extended. Keeps the 6 existing patterns |
| `.editorconfig` | New |
| `.yamllint.yaml` | New |
| `.github/actionlint.yaml` | New |
| `.github/workflows/lint.yml` | New |
| `AGENTS.md` | "Where things are" rewritten as the index of section 3.1. Everything else unchanged |
| `README.md` | Status line updated, plus one link to `AGENTS.md` |

The package creates no `make/` directory, no README besides the root one, and no `.gitkeep` or other marker.
`.github/` appears because two of the package's files live in it.

### 3.2 Makefile

The Makefile works with **GNU Make 3.81**, which is Apple's `gnumake` and what macOS ships at `/usr/bin/make` [S7],
and with GNU Make 4.3 on the CI runner [S10]. It uses nothing newer than 3.81: no `.ONESHELL`, `$(file)`, `undefine`,
`!=` or `.RECIPEPREFIX`. It has no `define` at all (the lexical rules below). `.VARIABLES` (3.80), `$(info)`,
`$(lastword)`, `$(abspath)` and `.DEFAULT_GOAL` (3.81) are allowed, as GNU's NEWS and ChangeLog for 3.81 show [S8].

It is built in this order:

1. A header comment, written only as whole lines that start with `#` in column 1 (the lexical rules below). It states
   the fragment convention (3.3), the host-tool rule and the lexical rules, and that the built-in rules in item 2 are
   cancelled and makefiles are never remade (item 7). It may name tokens such as `$(MAKE)`, because the V4 searches
   skip only lines that start with `#`.
2. `SHELL := /bin/sh`, `.SUFFIXES:` (which clears the built-in suffix rules), and the cancellation of the built-in
   pattern rules that could run a program outside 2.1. GNU Make 3.81 has these [S18]:
   - the five terminal match-anything rules, which match any file name: RCS `%:: %,v`, `%:: RCS/%,v` and `%:: RCS/%`,
     which run `co`, and SCCS `%:: s.%` and `%:: SCCS/s.%`, which run `get`;
   - `%.out: %`, which runs `rm` and `cp`.

   Each is cancelled by writing the same pattern rule with no recipe ("Canceling Implicit Rules" [S16]); the bug
   report [S17] shows this works in 3.81 for exactly these rules. `MAKEFLAGS += -r` isn't used, because setting `-r`
   inside a makefile isn't certain to take effect before make 4.0. Two built-in rules remain:
   - the CWEB rules `%.c: %.w %.ch` and `%.tex: %.w %.ch`, which 3.81 can't cancel (bug #18622 [S17]);
   - the archive rule `(%): %`.

   They match only targets named `*.c` or `*.tex` with both CWEB sources present, or archive members `lib(member)`.
   Neither can match a makefile, a phony target, or anything this Makefile names.
3. `.DEFAULT_GOAL := help`.
4. `ROOT`, the repository root without a trailing slash, computed from `$(lastword $(MAKEFILE_LIST))` before anything
   is included. Recipes use it, so `make -C` and `make -f` work from anywhere. The repository path must not contain
   spaces, which is a make limitation; the comment says so.
5. `CONTAINER_CLI ?= container`, with two guards that stop make with `$(error ...)`:
   - a value other than exactly `container` or `docker` fails, and the message names the two allowed values. That
     keeps every recipe to the 2.1 list;
   - `docker` is accepted only when `GITHUB_ACTIONS` is `true`, which GitHub sets on its runners. `docker` is the CI
     form only. On the Mac, Docker on colima shares one VM that mounts `$HOME` by default, so skill `dev-containers`
     keeps it for local clusters. The message says so.

   The second guard prevents accidents, not attacks: anyone can set the variable.
6. The fragments are included only if there are any, so a missing `make/` directory is fine.
7. Right after the include, every makefile gets an explicit rule with an empty recipe:

   ```make
   ROOT := $(patsubst %/,%,$(dir $(abspath $(lastword $(MAKEFILE_LIST)))))
   MAKE_FRAGMENTS := $(sort $(wildcard $(ROOT)/make/*.mk))
   ifneq ($(MAKE_FRAGMENTS),)
   include $(MAKE_FRAGMENTS)
   endif
   $(MAKEFILE_LIST): ;
   ```

   - After reading the makefiles, make tries to remake each one before any target, even under `-n`. An explicit rule
     with an empty recipe stops that implicit-rule search, which is the method in "How Makefiles Are Remade" [S16].
   - `$(MAKEFILE_LIST)` holds the names make actually read, so the rule covers the Makefile whichever name make found
     it by, and every fragment.
   - The rule has no recipe lines, so the host-tool reading rule below still holds.
8. The `help` and `lint` targets, both in `.PHONY`. GNU make skips the implicit-rule search for phony targets [S16].

**Host tools:**

- **Lexical rules,** so that the line-based checks in V4 are exact and never have to parse comments:
  - **Comments are whole lines whose first character is `#`.** `#` appears nowhere else: no trailing comments on
    rule, recipe, assignment or directive lines, no `\#`, and no `#` inside text or function calls. In a recipe, `#`
    isn't a make comment: make expands the whole line and hands it to the shell. Inside function calls and variable
    references `#` is literal too [S19]. So text after a mid-line `#` can still run.
  - **No `define`.** Comment lines inside a `define` body stay in its value [S19].
  - **No line ends with `\`, comment lines included.** A continuation would join a `#` line onto a recipe line, or
    swallow the next line, such as one of item 2's cancellations, into a comment.

  With these rules, every line that doesn't start with `#` is code, and V4 searches all of them for both delimiter
  forms, `$(...)` and `${...}`, which make treats alike [S19].
- There is no `shell` function in either form, `$(shell ...)` or `${shell ...}`, anywhere.
- A recipe line may only expand to nothing (lines that only call `$(info)`), run `$(CONTAINER_CLI)` with any
  subcommand (such as `run`, `build`, `exec`, `delete`, `volume` or `image`), or be `@:`. `:` is a POSIX shell
  built-in, not a program. A subcommand that writes to the host outside the named volumes (for example `cp`,
  `build --output` or `image save --output`) is reviewed like a mount, and writes only to a path the package owns.
- **No recipe puts a file name, or any other string taken from the repository, on the host command line.** Make hands
  a recipe with shell metacharacters to `/bin/sh -c`. A file named, for example, `.github/workflows/x;<command>;.yml`
  would then run on the Mac, and dev containers can write files into the worktree. Recipes pass only fixed paths and
  let the container list the files.
  - `$(wildcard)` is used only for the `include` of fragments, which make reads itself and never passes to a shell.
  - The one variable path in a recipe is `$(ROOT)`, which comes from where the host checked the repository out, not
    from its content.
- No `awk`, `sed`, `grep`, `printf`, `echo` or `cat`: GNU make execs simple commands directly, so even `printf` would
  run `/usr/bin/printf`.
- **Built-in rules can't start a program from repository files.**
  - Makefiles are never remade (item 7), and phony targets get no implicit-rule search.
  - The rules that match any name, and `%.out`, are cancelled (item 2).
  - So untracked files such as `s.Makefile`, `SCCS/s.Makefile` or `make/SCCS/s.<area>.mk` don't make a host `make`
    run `get`, and `RCS/` files don't make it run `co`.
- **No `$(MAKE)` or `${MAKE}`, and no `+` prefix, in recipes.** Both run even under `make -n`. Make 3.81 marks a
  recipe line as recursive by a plain search for either form, whatever else is on the line [S19]. Leaving them out
  keeps `make -n` a dry run that executes nothing.
- **Makefile names make reads first.** GNU make reads `GNUmakefile`, then `makefile`, then `Makefile` [S16], so a
  `GNUmakefile` at the root would replace this Makefile entirely.
  - This package can't close that: a file of that name is a new top-level entry outside design 3.1.
  - On the Mac's case-insensitive volume, `makefile` is the same file as `Makefile`.
  - In CI, only committed files exist, and V7 limits those to section 3.1.
  - On the Mac, the orchestrator's fix-round-2 decision closes it: through mounts, nothing a dev container writes can
    reach a file the host runs, `GNUmakefile` and files that don't exist yet included (`dev-images`). V2 checks that
    no `GNUmakefile` exists.
- Make reads the `MAKEFILES` and `MAKEFLAGS` environment variables from the host's environment. That is host
  configuration, not repository content, so it's out of scope.

**`help`:** prints the heading `Targets:` and then one line per documented target, sorted by name: the target, a tab,
and its description. It is built only from make functions, and its last recipe line is `@:`, so make prints nothing
after the list. For example:

```make
HELP.help := List the documented targets
help:
	$(info Targets:)
	$(foreach t,$(sort $(patsubst HELP.%,%,$(filter HELP.%,$(.VARIABLES)))),$(info $(t)$(TAB)$(HELP.$(t))))
	@:
```

`TAB` is a variable that holds one tab character, defined with the usual `$(EMPTY)` idiom and no trailing comment
(lexical rules). The descriptions are `help`: "List the documented targets" and `lint`: "Lint every YAML file and
every workflow, in containers". Only `lint` is described in more detail below.

### 3.3 Fragment convention (interface for every later package)

The Makefile header states this convention, and every later fragment follows it:

1. A fragment is `make/<area>.mk`. It is included automatically, in sorted order, and needs no change to the Makefile.
2. Each user-facing target is documented with `HELP.<target> := <one line>`. `make help` lists exactly the documented
   targets; internal targets stay hidden.
3. Targets go in `.PHONY`. Paths are built from `$(ROOT)`. A fragment may use `$(CONTAINER_CLI)`, which is
   `container` on the Mac and `docker` only on GitHub's runners.
4. A fragment doesn't redefine `help`, `lint`, `ROOT`, `CONTAINER_CLI`, `.DEFAULT_GOAL` or another package's
   `HELP.*`.
5. A fragment works with GNU Make 3.81 and 4.3, and its targets call only the host tools of design 2.1.
6. A recipe never puts a file name, or any other string taken from the repository, on the host command line. It
   passes fixed paths and lets the container list the files (3.2).
7. A fragment never adds a rule for a makefile (`Makefile` or any `make/*.mk`) and never re-enables the built-in rules
   that the Makefile cancels. Every file target it has gets an explicit rule.
8. A recipe never uses `$(MAKE)`, `${MAKE}` or the `+` prefix, so `make -n` stays a dry run that executes nothing.
9. A fragment follows the lexical rules of 3.2: comments only as whole lines starting with `#` in column 1, no
   `define`, and no line ending in `\`. V4's searches apply to fragments unchanged.

### 3.4 `make lint`

This one target is the lint on the Mac and in CI, so both use the same images by digest (3.11).

- **Images:** `ACTIONLINT_IMAGE` and `YAMLLINT_IMAGE` hold the references in section 4, written as
  `docker.io/<repo>@sha256:<index digest>`. The line directly above each is a whole-line comment, starting with `#` in
  column 1, with the tag and its release date, in exactly this form:
  `# docker.io/rhysd/actionlint:1.7.12 released 2026-03-30` and
  `# docker.io/pipelinecomponents/yamllint:0.35.31 released 2026-11-29`. `pin-check` reads that line to check the
  7-day age.
- **Container options**, the same for both linters and both CLIs: `run --rm --network none --user 65534:65534 --cpus 2
  --memory 1G --volume $(ROOT):/work:ro --workdir /work`. Each container gets the worktree read-only, no network, a
  non-root user, CPU and memory limits, no environment variables and no name. The containers live only for one run,
  and leaving them unnamed lets two worktrees lint at once.
- **Steps, in this order (make stops at the first failure):**
  1. yamllint: `--entrypoint /app/bin/yamllint $(YAMLLINT_IMAGE) --strict --format parsable --config-file
     .yamllint.yaml .`
  2. actionlint: `$(ACTIONLINT_IMAGE) -config-file .github/actionlint.yaml`, with no file arguments.
     - Inside the container, actionlint finds the project from `/work` and lints every `.github/workflows/*.yml` and
       `*.yaml` itself. Its project detection accepts `.git` as a file, so it works in a worktree [S15].
     - `-config-file` is a fixed path, kept so the configuration doesn't depend on that detection.
     - No workflow file name ever reaches the host shell (3.2).
     - The image has shellcheck and pyflakes, so `run:` scripts are checked too.
- **The CI form is `make lint CONTAINER_CLI=docker`,** on GitHub's Ubuntu runner, which has make 4.3 and Docker
  28.0.4 [S10]. It isn't used on the Mac, and the Makefile refuses it there (3.2). On the Mac, lint runs only under the
  Apple `container` CLI.

### 3.5 `.github/workflows/lint.yml`

- `name: lint`. Triggers: `push` and `pull_request`, all branches, with no path filters. No `pull_request_target`,
  `workflow_run` or `workflow_dispatch`.
- `permissions: contents: read` at the top level. There is no job-level `permissions`, no `id-token`, and no
  `secrets.` reference.
- One job, `lint` (also its `name`, which is the status check name): `runs-on: ubuntu-24.04`, `timeout-minutes: 10`.
- Steps:
  1. `actions/checkout@3d3c42e5aac5ba805825da76410c181273ba90b1  # v7.0.1` with `persist-credentials: false`, so no
     token is left on disk for a container to read.
  2. `run: make lint CONTAINER_CLI=docker`. GitHub sets `GITHUB_ACTIONS=true` on its runners, which the Makefile's
     guard requires (3.2). There are no `${{ }}` expressions in any `run:`.
- Inline comments have 2 spaces before `#`, which is yamllint's default.

### 3.6 `.yamllint.yaml`

- `extends: default` (yamllint 1.38.0 [S5]). The Makefile runs it with `--strict`, so warnings fail too.
- `ignore:`
  - `.work/`: the local tracker, if lint runs from the main checkout;
  - `.terraform/`: provider and module downloads from `init -backend=false`;
  - `/build/`;
  - `testdata/`: fixtures may break YAML on purpose (design 3.1).

  `ignore-from-file: .gitignore` isn't used, because yamllint 1.38.0 rejects `ignore` and `ignore-from-file`
  together [S6], and `testdata/` must stay committed.
- `rules:`
  - `document-start: disable`. The repository's YAML doesn't start with `---`, and multi-document files stay allowed.
  - `line-length: {max: 120}`. This matches the 120-column wrap of the docs and `.editorconfig`.
  - `indentation: {indent-sequences: consistent}`. Tools emit both sequence styles, and what matters is consistency
    within a file.
  - `truthy: {check-keys: false}`. GitHub Actions' `on:` key would otherwise fail.
- No other overrides, so `comments` keeps `min-spaces-from-content: 2`.

### 3.7 `.github/actionlint.yaml`

- `self-hosted-runner: {labels: []}`. Every runner is GitHub-hosted, so actionlint flags any label it doesn't know.
- No `config-variables`. With the key absent, actionlint doesn't check `vars.*` names [S3], so packages that add
  repository variables, such as `LAB_LAST_SESSION_AT` and `LAB_ACTIVE_CLOUDS`, never have to edit this file.
- No `paths` ignores.
- A short header comment gives the reasons above.

### 3.8 `.gitignore`

Grouped, with a one-line comment per group. Every pattern is listed:

| Group | Patterns | Why |
|---|---|---|
| Local tracker | `.work/` | Kept from today (AGENTS.md) |
| Terraform state (CON-5) | `*.tfstate`, `*.tfstate.*` | Kept from today. They also cover `.backup`, `.lock.info` and `.wiped-<run-id>` (0005) |
| Terraform working data and CLI configuration | `.terraform/`, `.terraformrc`, `terraform.rc`, `crash.log`, `crash.*.log` | `.terraform/` comes from dev-container `init`, and CLI configuration can hold tokens |
| Plans and plan JSON | `*.tfplan`, `*.tfplan.json` | `*.tfplan` is kept from today. Plans hold secrets in plain text |
| Build output | `/build/`, `*.test` | Output of `tools-build` and Go test binaries |
| CLI homes, if a container ever writes its home into the worktree | `/.aws/`, `/.azure/`, `/.config/`, `/.kube/`, `/.ssh/`, `/.gnupg/`, `/.docker/`, `/.terraform.d/`, `/.talos/` | They cover every CLI in the `infra` image: `terraform login` writes `.terraform.d/credentials.tfrc.json`, and talosctl's `.talos/config` holds the Talos API client key. Anchored at the root, so fixtures under `testdata/` stay committable |
| macOS | `.DS_Store` | |

What it deliberately doesn't ignore:

- `.terraform.lock.hcl`, which is committed (0010);
- `*.tfvars`: no secret may sit in the worktree anyway, secret scanning is the control (REPO-5), and stacks may need
  non-secret variable files;
- bare `tfplan`, `tfplan.*` or `*.out`, which would catch Go files and packages (such as `tfplan.go` or
  `internal/tfplan/`) and golden test outputs;
- anything under `evidence/`.

### 3.9 `.editorconfig`

- `root = true`.
- `[*]`: `charset = utf-8`, `end_of_line = lf`, `insert_final_newline = true`, `trim_trailing_whitespace = true`,
  `indent_style = space`, `indent_size = 2`.
- `[{Makefile,*.mk}]` and `[*.go]`: `indent_style = tab`, because make requires it and gofmt uses it.
- `[*.{md,yml,yaml}]`: `max_line_length = 120`.

### 3.10 `AGENTS.md`

Only the "## Where things are" section is replaced. The other sections stay word for word.

**Intro (two sentences):** the table names the repository's top-level entries, and
[section 3.1 of the foundations design](docs/architecture/foundations.md#31-repository-layout) gives what belongs in
each, who owns it, and the rules. A directory exists once its first file does, so some aren't there yet.

**Table "Entry | What":** names only, no owners. The rows follow section 3.1:

| Entry | What |
|---|---|
| `README.md`, `AGENTS.md`, `LICENSE` | Entry documents |
| `.editorconfig`, `.gitignore`, `.yamllint.yaml` | Editor settings, ignored paths, YAML lint configuration |
| `Makefile`, `make/` | Entry points. `make help` lists every documented target, and the `Makefile` header explains how to document one |
| `.github/` | CI workflows and the actionlint configuration |
| `.devin/` | Agent roles (`agents/`), and procedures and domain knowledge (`skills/`) |
| `docs/` | Objective, requirements, team, pipeline and routing (`team.md`); `architecture/`, `decisions/`, `plans/` (one per work package) and `runbooks/` |
| `contracts/` | Machine-readable contracts between teams |
| `containers/` | Dev container images and their pins |
| `infra/` | Terraform modules and stacks |
| `clusters/` | Cluster definitions not held in Terraform |
| `gitops/` | Argo CD's desired state |
| `workloads/` | Services, by tenant |
| `experiments/` | Chaos, attack and load experiments |
| `evidence/` | Run records, reports and game-day results |
| `tools/` | Project tools, one Go module each |

**Second table, "Local only, never committed":** keeps today's three rows: `.work/` (in the main checkout, gitignored),
`../polycloud.worktrees/<id>` and `~/.polycloud/terraform/<site>-<stack>/`, with today's descriptions.

The phrase "written by the architect" is dropped, because 3.1 lists the architect as an owner. Lines wrap at 120
columns, like the rest of the file.

### 3.11 `README.md`

- The status line becomes: "Status: building the foundations ([design](docs/architecture/foundations.md)). Nothing runs
  in any cloud yet."
- One bullet is added at the end: "[Working in this repository](AGENTS.md): the rules, the layout and the entry points,
  for people and AI agents."

Everything else stays.

### 3.12 Interfaces others rely on

- The fragment convention in 3.3, and the variables `ROOT` and `CONTAINER_CLI`.
- **Ignored names:**
  - state is anything named `*.tfstate` or `*.tfstate.*`, and plans are `*.tfplan` or `*.tfplan.json`. They are never
    committed, fixtures under `testdata/` included, so fixtures use other names, for example `state-all-gone.json` or
    `plan-compliant-aws.json`;
  - build output goes under `/build/`.
- **`make lint` and `lint.yml`** check every YAML file outside `.work/`, `.terraform/`, `/build/` and `testdata/`, and
  every workflow, so later packages' YAML and workflows must pass them. The status check is named `lint`.
- **Runner labels:** actionlint 1.7.12 knows the labels that existed by March 2026. `ubuntu-24.04` and the other
  GitHub-hosted labels known then are safe; newer ones need an actionlint upgrade.

## 4. Choices and values

### Versions (all older than 7 days, dates checked at the source)

| What | Pin | Released | Source |
|---|---|---|---|
| actionlint | 1.7.12 | 2026-03-30 | [S1] |
| actionlint image | `docker.io/rhysd/actionlint@sha256:b1934ee5f1c509618f2508e6eb47ee0d3520686341fec936f3b79331f9315667`, tag `1.7.12`, linux/amd64 and linux/arm64. It is the author's own image | Pushed with 1.7.12 | [S2] |
| yamllint | 1.38.0 | 2026-01-13 | [S5] |
| yamllint image | `docker.io/pipelinecomponents/yamllint@sha256:644191058411517e83dc0618c734a668dda774e1e4f9bc08e46a8893743910b1`, tag `0.35.31`, linux/amd64 and linux/arm64, with yamllint 1.38.0, PyYAML 6.0.3 and pathspec 1.0.4 | Built 2026-11-29 (image label `BUILD_DATE`) | [S4] |
| actions/checkout | v7.0.1, `3d3c42e5aac5ba805825da76410c181273ba90b1` | 2026-07-20 | [S9] |
| Runner | `ubuntu-24.04` (image 20261129: make 4.3, Docker 28.0.4) | GA | [S10] |
| Host make | GNU Make 3.81, macOS's own | 2006 | [S7] |
| Apple `container` CLI | 1.7.1 (skill `dev-containers`). Has `--network none` (0.6.0+), `--volume ...:ro`, `--entrypoint`, `--user`, `--cpus` and `--memory` | | [S11] |

**Before writing the files, the coder confirms these at the source:**

- each pinned digest pulls with the `container` CLI as a multi-arch index for linux/amd64 and linux/arm64. The
  reviewed digest is the pin. The `pipelinecomponents` bot re-pushes tags, so the coder never follows a tag that now
  points elsewhere;
- the checkout SHA, with `git ls-remote https://github.com/actions/checkout 'refs/tags/v7.0.1*'`;
- `yamllint --version` prints 1.38.0 and `actionlint -version` prints 1.7.12. The images run with the `make lint`
  flags (`--network none --user 65534:65534 --cpus 2 --memory 1G`, no volume), as in V5.2.

If anything differs from the table, the coder stops and reports rather than choosing another version.

### Why these images

- **yamllint has no official image:** its maintainer declined one several times (PRs #179, #794 [S12]).
- **`pipelinecomponents/yamllint`** is a long-running, multi-arch image (1M+ pulls), rebuilt by Renovate, and it
  installs yamllint from PyPI on the official Python Alpine base [S4]. Pinning by digest fixes its content.
- **Installing yamllint with pip at run time** in the official `python` image was rejected:
  - every run would need network access and PyPI;
  - it would need hash-pinned requirements for 3 packages across 2 architectures, outside this package's paths;
  - `pin-check` wouldn't cover them either.
- **A project lint image** isn't possible yet: `containers/` belongs to `dev-images`, which runs after this package.
- **Never use the darwin actionlint binary on the Mac:** its shellcheck integration deadlocks on darwin in 1.7.10 to
  1.7.12 (#650, fixed on `main` but not released) [S13]. In the Linux container the bug doesn't apply.

### Settings

All in 3.2 to 3.9:

- container flags: `--network none --user 65534:65534 --cpus 2 --memory 1G`, worktree mounted read-only at `/work`;
- workflow: job and check name `lint`, `timeout-minutes: 10`, triggers `push` and `pull_request`;
- yamllint: line length 120 and `--strict`;
- target names: `help` and `lint`.

## 5. Skills the coder must load

`developer-platform`, `dev-containers` and `security`. Nothing runs on the host except git, make and the `container`
CLI. Never install yamllint, actionlint or anything else with Homebrew or pip on the Mac. Commits are signed with the
owner identity, as `AGENTS.md` says; the `secret-scanning` hooks don't exist yet.

## 6. Verification

QA works in the worktree, on the Mac host, with git, make and the Apple `container` CLI only. QA never runs Docker on
colima. If the `container` service isn't running, QA runs `container system start` first. Every QA run of the two
images uses the `make lint` flags (`--network none --user 65534:65534 --cpus 2 --memory 1G`, and the worktree
read-only when a volume is needed).

**V1. Ignore rules (D1, REPO-5, CON-5).** QA runs `git check-ignore --no-index -v -n` on these paths, all of which must
match:

```
infra/aws/bootstrap/terraform.tfstate infra/aws/bootstrap/terraform.tfstate.backup
infra/aws/bootstrap/terraform.tfstate.wiped-r1 infra/aws/bootstrap/.terraform.tfstate.lock.info
infra/aws/bootstrap/.terraform/ infra/aws/bootstrap/aws0-bootstrap.tfplan
infra/aws/bootstrap/aws0-bootstrap.tfplan.json tools/plan-check/testdata/aws0-bootstrap.tfplan.json
build/ tools/cleanup/core/cleanup.test .terraformrc crash.log .work/
.aws/ .azure/ .config/ .kube/ .ssh/ .gnupg/ .docker/ .terraform.d/ .talos/
```

Every line must show a `.gitignore` line and pattern; none may start with `::`. QA also runs it on these paths, none of
which may match:

```
evidence/runs/r1/run.json evidence/runs/r1/cost-report.md evidence/runs/r1/leftover-report.json
evidence/gamedays/gd1/postmortem.md infra/aws/bootstrap/.terraform.lock.hcl infra/aws/bootstrap/stack.yaml
tools/plan-check/testdata/plan-compliant-aws.json containers/testdata/unpinned/Containerfile
make/containers.mk .github/workflows/lint.yml
tools/credentials/testdata/home/.aws/config tools/credentials/testdata/home/.talos/config
```

Every line must start with `::` and the exit code must be 1. QA also checks that the 6 patterns from the old
`.gitignore` are still present.

**V2. `help` without fragments (D2).**

- **Which make runs:** `command -v make` prints `/usr/bin/make`, and `make --version` prints `GNU Make 3.81` on its
  first line. If another make comes first on the PATH, QA runs every make command in V2 to V5 as `/usr/bin/make`, and
  records that.
- `test ! -e GNUmakefile` passes, so make reads this Makefile (3.2).
- `git ls-tree --name-only HEAD` has no `make`, and `test ! -e make` passes.
- `make help` exits 0 and lists `help` and `lint` with their descriptions.
- `make` with no target prints the same list.

**V3. Fragments in a scratch branch (D2).**

1. QA runs `git switch -c qa/repo-skeleton-scratch` and creates two untracked fragments; no commit is needed. Each one,
   with `one`/`two`:

   ```make
   HELP.qa-one := First QA probe
   .PHONY: qa-one
   qa-one:
   	@:
   ```

2. `make help` lists `help`, `lint`, `qa-one` and `qa-two`, sorted, each with its description.
3. `make qa-one` exits 0.
4. QA keeps the branch for the probes in V4 and V5.5, then cleans up as in V7.

**V4. Host tools only (D2, REPO-7).**

- **Lexical rules (3.2).** These three searches look at every line, comment lines included:
  - `git grep -n -e '#' --and --not -e '^#' -- Makefile` finds nothing, so `#` appears only in column 1;
  - `git grep -n -e '\\$' -- Makefile` finds nothing, so no line ends with `\`;
  - `git grep -n -E -e '^[[:space:]]*((override|export)[[:space:]]+)?define([[:space:]]|$)' -- Makefile` finds
    nothing.
- **Tokens.** Given those rules, every line that doesn't start with `#` is code. These searches cover all such lines,
  in both delimiter forms, so a header comment that names the tokens doesn't trip them:
  - `git grep -n -E -e '\$[({]shell' --and --not -e '^#' -- Makefile` finds nothing;
  - `git grep -n -E -e '\$[({]wildcard' --and --not -e '^#' -- Makefile` finds only the `MAKE_FRAGMENTS` line;
  - `git grep -n -E -e '\$[({]MAKE[)}]' --and --not -e '^#' -- Makefile` finds nothing;
  - `git grep -n -E -e $'^\t[-@[:space:]]*\\+' -- Makefile`, in zsh or bash, finds nothing, so no recipe line has the
    `+` prefix.
- The Makefile has the six cancellations (`%:: %,v`, `%:: RCS/%,v`, `%:: RCS/%`, `%:: s.%`, `%:: SCCS/s.%` and
  `%.out: %`, each with no recipe) and the line `$(MAKEFILE_LIST): ;` right after the include.
- Reading the Makefile, every recipe line is `$(info)` only, `$(CONTAINER_CLI)` with a subcommand, or `@:`, with
  nothing after it, and no recipe uses a list built from repository files.
- `make -n lint` prints exactly two command lines:
  - each starts with `container run --rm --network none --user 65534:65534 --cpus 2 --memory 1G --volume
    <worktree>:/work:ro --workdir /work`, and its image reference contains `@sha256:`;
  - the actionlint line ends with `-config-file .github/actionlint.yaml`;
  - no line contains `.github/workflows/`.
- `make -n lint CONTAINER_CLI=docker GITHUB_ACTIONS=true` prints the same lines with `docker run`. That proves the CI
  form without running Docker on the Mac.
- `make help CONTAINER_CLI=docker`, without `GITHUB_ACTIONS`, exits non-zero with the message that `docker` is for CI
  only.
- `make help CONTAINER_CLI=podman` exits non-zero with the message that names `container` and `docker`.
- **File names never reach the host shell:** in the scratch branch, QA saves the V5.5 probe workflow, with its `run:`
  line changed to `echo qa`, as `.github/workflows/qa;touch qa-host-shell;.yml`, and runs `make lint`.
  - Whatever lint's exit code, `test ! -e qa-host-shell` passes in the worktree root, which is make's working
    directory.
  - QA then deletes the file.
- **Built-in rules don't fire**, in the scratch branch with V3's fragments still present. QA creates these untracked
  files with any content, all touched after `Makefile` and `make/qa-one.mk`:
  - `s.Makefile`, `SCCS/s.Makefile` and `make/SCCS/s.qa-one.mk`;
  - `s.qa-ghost`, `SCCS/s.qa-ghost`, `qa-ghost,v` and `RCS/qa-ghost,v`.

  Then:
  - `make help` exits 0 and prints the normal list, with no `get` or `co` line;
  - `make -n lint` prints exactly the two `container run` lines;
  - `make -n qa-ghost` exits non-zero with "No rule to make target", with no `get` or `co` line;
  - `git diff --stat -- Makefile` is empty, so the `Makefile` wasn't rewritten.

  QA then deletes those files, and `SCCS/`, `RCS/` and `make/SCCS/`.

**V5. Lint (D3, REPO-1, REPO-3, REPO-7).**

1. `make lint` exits 0.
2. **Versions**, with the `make lint` flags and no volume:
   - `container run --rm --network none --user 65534:65534 --cpus 2 --memory 1G --entrypoint /app/bin/yamllint
     <YAMLLINT_IMAGE> --version` prints `yamllint 1.38.0`;
   - the same flags with `<ACTIONLINT_IMAGE> -version` print `1.7.12` first.
3. **What yamllint covers:** QA takes the yamllint line that `make -n lint` prints and replaces the arguments after the
   image with `--config-file .yamllint.yaml --list-files .`. The output:
   - includes `.github/workflows/lint.yml`, `.github/actionlint.yaml`, `.yamllint.yaml` and
     `.devin/skills/orchestrate/templates/state.yaml`;
   - includes nothing under a `testdata/` directory.
4. **Measured isolation**, once for each image, with the `container` CLI.
   - **The command:** the prefix that `make -n lint` prints for that image (everything up to and including
     `--workdir /work`), then `--entrypoint /bin/sh <IMAGE> -c '<probe>'`. Both images are Alpine-based, so busybox
     provides `sh`, `id`, `touch`, `wget`, `env` and `grep`.
   - **The probe must show:**
     - `id -u` prints `65534`;
     - `touch /work/qa-write-probe` fails with "Read-only file system", and on the host `test ! -e qa-write-probe`
       passes;
     - `wget -T 5 -q -O /dev/null http://1.1.1.1/` fails, and so does the same command for the home router's address,
       the homelab LAN;
     - `env` shows only the variables of the image's own configuration (from `container image inspect`), plus any of
       `HOME`, `HOSTNAME`, `PWD`, `SHLVL` and `TERM` that the runtime or shell sets. There is no variable starting
       with `AWS_`, `ARM_`, `AZURE_`, `GOOGLE_`, `CLOUDSDK_`, `GH_`, `GITHUB_`, `SSH_` or `TF_`;
     - `grep ' /work ' /proc/mounts` shows the mount with `ro`.
5. **The linters really lint**, in the scratch branch:
   - `containers/testdata/bad.yaml`, with a duplicate key and trailing spaces, leaves `make lint` at exit 0;
   - the same file copied to `containers/bad.yaml` makes it fail with yamllint's output, naming the file and the
     `key-duplicates` and `trailing-spaces` rules. QA then deletes the copy;
   - `.github/workflows/qa.yml`, with exactly the content below (2-space indents, a newline at the end), passes
     yamllint. `make lint` then fails with actionlint's output: a line for `.github/workflows/qa.yml` that names
     `no_such_property` and ends with `[expression]`. No yamllint problem line appears. QA then deletes the file.

     ```yaml
     name: qa
     on: push
     permissions:
       contents: read
     jobs:
       qa:
         runs-on: ubuntu-24.04
         steps:
           - run: echo "${{ github.no_such_property }}"
     ```

6. `container ls --all` shows no container left by lint or by the probes.
7. **Pinned images:** `container image inspect` on each pinned reference, the Makefile's values, shows linux/amd64 and
   linux/arm64 variants. QA doesn't compare them with the tags, because the publishers re-push tags (section 4).
8. **Pins and permissions in `lint.yml`:**
   - `git grep -n 'uses:' -- .github/workflows/lint.yml` shows only references of 40 hex characters with a version
     comment;
   - the SHA equals what `git ls-remote https://github.com/actions/checkout 'refs/tags/v7.0.1*'` returns (the peeled
     `^{}` line, if there is one);
   - `git grep -n -E 'permissions|contents:|id-token|pull_request_target|workflow_run|secrets\.|\$\{\{' --
     .github/workflows/lint.yml` shows only the top-level `permissions:` and `contents: read`;
   - `persist-credentials: false` is present.
9. **After the owner pushes:** the `lint` run on GitHub passes, which also proves the `docker` form and make 4.3. This
   is supporting evidence, not a QA gate, because pushing is the owner's call.

**V6. `AGENTS.md` index (D4).**

- For each of the 20 entries, `git grep -n -F` finds the code span in `AGENTS.md`. The entries: `README.md`,
  `AGENTS.md`, `LICENSE`, `.editorconfig`, `.gitignore`, `.yamllint.yaml`, `Makefile`, `make/`, `.github/`, `.devin/`,
  `docs/`, `contracts/`, `containers/`, `infra/`, `clusters/`, `gitops/`, `workloads/`, `experiments/`, `evidence/`,
  `tools/`.
- `AGENTS.md` contains the link `docs/architecture/foundations.md#31-repository-layout`, which matches the heading
  `### 3.1 Repository layout`.
- `git grep -n -i -E 'repo-skeleton|dev-images|session-lifecycle|increment|per (stack|tool|module|file)|written by' --
  AGENTS.md` finds nothing.
- Outside "Where things are", `git diff` shows no change to `AGENTS.md`.

**V7. Scope (D5).**

- **Cleanup first:** QA removes the scratch files and `make/`, runs `git switch wp/repo-skeleton` and
  `git branch -D qa/repo-skeleton-scratch`, and then `git status --porcelain --untracked-files=all` is empty.
- `git diff --name-status main...HEAD` (against the base branch) lists only the 8 package paths and
  `docs/plans/repo-skeleton.md`.
- `git ls-files -- '*README*' '*.gitkeep' '*.keep'` lists only `README.md`.
- `git ls-tree --name-only HEAD` lists only entries of section 3.1: `.devin`, `.editorconfig`, `.github`, `.gitignore`,
  `.yamllint.yaml`, `AGENTS.md`, `LICENSE`, `Makefile`, `README.md` and `docs`.

**Evidence map:**

| Item | Proved by |
|---|---|
| D1 | V1 |
| D2 | V2, V3, V4 |
| D3 | V5.1 and V5.5 (the workflow passes both linters in a container, and each really lints, shown by its own failure output), V4 and V5.9 (the CI form), V5.8 |
| D4 | V6 |
| D5 | V7 |
| REPO-1 | V5.1 (the workflow is valid for GitHub Actions), V5.9 after the push |
| REPO-3 | V5.1 and V4: lint and CI are code, and the Mac and CI run one target with the same digests |
| REPO-5 | V1 (state, plans, CLI configuration and homes, and build output ignored), V5.8 (no secrets, read-only token, no persisted credentials) |
| REPO-7 | V4 (only host tools from 2.1, no repository string reaches the host shell, and no built-in rule runs `get` or `co` from repository files), V5.4 (isolation measured: uid 65534, a read-only worktree, no network, no extra environment) |
| CON-5 | V1, the state samples |

## 7. Cost

- **Billable:** nothing. GitHub-hosted standard runners and GHCR are free for public repositories (0006), Docker Hub
  anonymous pulls are free [S14], and everything else is local.
- **Estimated cost per hour:** $0 (estimate).
- **Spend request:** QA doesn't need one.
- **Teardown:** QA deletes its scratch branch and files (V7). The lint containers remove themselves (`--rm`). The two
  pulled images (about 50 MB) can be removed with `container image rm`, which is optional.

## 8. Security

- **Identities and permissions:**
  - The workflow's token is `contents: read` only, with no `id-token`, no secrets, no `pull_request_target` and no
    `workflow_run`. `persist-credentials: false` leaves no token on disk.
  - `run:` contains no `${{ }}`, so no event data can inject a script.
  - Forked pull requests get a read-only token and need approval (3.11, `github-settings`).
- **Secrets:** this package handles none.
  - `.gitignore` keeps state, plans, Terraform CLI configuration, CLI homes and build output out of commits.
  - It is a second layer; the control is secret scanning (REPO-5, `secret-scanning`).
  - Fixtures named like state or plans are never committed.
- **Exposure:**
  - The lint containers get only the worktree, read-only, with `--network none`, uid 65534 and no environment. V5.4
    measures this rather than trusting the flags.
  - **On the Mac they run only under the Apple `container` CLI,** one lightweight VM per container. `docker` is the CI
    form, on GitHub's runners, and the Makefile refuses it elsewhere (3.2). Docker on colima isn't used: its VM mounts
    `$HOME` by default (skill `dev-containers`). The worst-case statement below holds only under these two runtimes.
  - Run from the main checkout, the lint containers would also see `.work/`, still without network or credentials.
  - No ports.
- **The host shell:** no recipe puts a file name or other repository string on the host command line (3.2, 3.3). V4
  proves it with a hostile file name.
- **Built-in make rules:** the RCS, SCCS and `%.out` rules are cancelled, and every makefile has an empty explicit rule
  (3.2). Untracked files in the worktree therefore can't make a host `make` run `get`, `co`, `rm` or `cp`, or rewrite
  the `Makefile`, not even under `make -n`. V4 proves it with SCCS and RCS files.
- **Host-run files:** the `Makefile` and `make/*.mk` run on the host, and a `GNUmakefile` would take the Makefile's
  place. The orchestrator's fix-round-2 decision, which supersedes round 1's list, requires through mounts that nothing
  a dev container writes reaches anything the host runs, files that don't exist yet included. `dev-images` chooses the
  mechanism. This plan relies on that and doesn't contradict it.
- **Supply chain:**
  - the one action is pinned by full commit SHA;
  - both images are pinned by multi-arch index digest, and the same digests run on the Mac and in CI. Tags aren't
    followed, because the publishers re-push them;
  - every version is older than 7 days.
  - The yamllint image is third-party (section 4). The security engineer accepted it, pinned by digest, in fix round 1.
    Its worst case is a false lint result over public content, because it has no network, no credentials and no write
    access.
  - `pin-check` covers both image references through the comment line above each one (3.4).
- **Makefile:**
  - no `shell` function in either form;
  - comments only as whole lines in column 1, no `define`, and no continuation lines, so V4's line checks are exact
    (3.2);
  - `CONTAINER_CLI` must be exactly `container`, or `docker` with `GITHUB_ACTIONS=true`.

## 9. Risks and open questions

1. **The third-party yamllint image:** resolved. The security engineer accepted `pipelinecomponents/yamllint` pinned
   by digest. A signed project lint image, once `dev-images` exists, stays an optional fast-path change.
2. **`pin-check` coverage:** resolved. The `pin-check` plan will cover digest-pinned image references in `Makefile` and
   `make/*.mk`, and their 7-day age, read from the comment line whose format 3.4 fixes. That comment format is
   therefore an interface: changing it means changing `pin-check`.
3. **Docker Hub limits anonymous pulls** to 100 per 6 hours per IP [S14]. Shared runner IPs could make a CI pull fail
   now and then; a re-run fixes it.
4. **actionlint upstream has had no release since 2026-03-30** [S13]. New runner labels or workflow syntax may need an
   upgrade or a fork later.
5. **`.devin/skills/orchestrate/templates/state.yaml`** is linted, and the orchestrator owns it. If it fails, for
   example with no newline at the end, the coder reports and the orchestrator fixes it. No trailing spaces were found
   in it.
6. **Make 3.81 limits every fragment.** QA proves 3.81 on the Mac, after checking which make runs (V2). Make 4.3 and
   the `docker` form are proven by the CI run after the push.
7. **The README status wording** is the owner's to adjust.
8. **Docker on colima for lint isn't proven locally,** on purpose. V4 shows the exact `docker` command line, and the
   first CI run executes it. If that run fails, a fast-path fix follows.
9. **Built-in rules make 3.81 can't cancel:** the CWEB rules `%.c: %.w %.ch` and `%.tex: %.w %.ch` (bug #18622), and
   the archive rule `(%): %`. They can't match a makefile, a phony target, or anything this Makefile names. Fragment
   rule 7 (explicit rules for every file target) keeps it that way.
10. **`GNUmakefile` precedence** is outside this package's paths. It is closed by the orchestrator's fix-round-2
    decision, which `dev-images` implements.

## Sources

- [S1] actionlint releases: https://github.com/rhysd/actionlint/releases/tag/v1.7.12
- [S2] actionlint image: https://hub.docker.com/r/rhysd/actionlint/tags
- [S3] actionlint configuration: https://github.com/rhysd/actionlint/blob/main/docs/config.md
- [S4] yamllint image: https://hub.docker.com/r/pipelinecomponents/yamllint/tags and
  https://gitlab.com/pipeline-components/yamllint
- [S5] yamllint changelog: https://github.com/adrienverge/yamllint/blob/master/CHANGELOG.rst and
  https://pypi.org/project/yamllint/
- [S6] yamllint configuration and rules: https://yamllint.readthedocs.io/en/v1.38.0/configuration.html and
  https://yamllint.readthedocs.io/en/v1.38.0/rules.html
- [S7] Apple's GNU Make, version 3.81 (`gnumake.plist`: `OpenSourceVersion` 3.81):
  https://github.com/apple-oss-distributions/gnumake
- [S8] GNU Make 3.81 release, with its `NEWS` (new in 3.80 and 3.81) and `ChangeLog` (".VARIABLES", 2002-08-01;
  "Version 3.81 released", 2006-04-01): https://ftp.gnu.org/gnu/make/make-3.81.tar.bz2 and
  https://git.savannah.gnu.org/cgit/make.git/tree/NEWS?h=3.81
- [S9] actions/checkout v7.0.1: https://github.com/actions/checkout/releases/tag/v7.0.1
- [S10] Ubuntu 24.04 runner image: https://github.com/actions/runner-images/blob/main/images/ubuntu/Ubuntu2404-Readme.md
- [S11] Apple container command reference and `--network none`:
  https://github.com/apple/container/blob/main/docs/command-reference.md and
  https://github.com/apple/container/releases/tag/0.6.0
- [S12] No official yamllint image: https://github.com/adrienverge/yamllint/pull/179 and
  https://github.com/adrienverge/yamllint/pull/794
- [S13] actionlint darwin deadlock and release status: https://github.com/rhysd/actionlint/issues/650
- [S14] Docker Hub pull limits: https://docs.docker.com/docker-hub/usage/pulls/
- [S15] actionlint project detection, which accepts `.git` as a file:
  https://github.com/rhysd/actionlint/blob/main/project.go
- [S16] GNU make manual: makefile names, remaking makefiles, cancelling implicit rules, phony targets:
  https://www.gnu.org/software/make/manual/html_node/Makefile-Names.html,
  https://www.gnu.org/software/make/manual/html_node/Remaking-Makefiles.html,
  https://www.gnu.org/software/make/manual/html_node/Canceling-Rules.html,
  https://www.gnu.org/software/make/manual/html_node/Phony-Targets.html
- [S17] GNU make bug #18622, "cannot turn off implicit rules for %.c and %.tex in 3.81". Its 3.81 output shows the RCS,
  SCCS and `%.out` rules cancelled: https://savannah.gnu.org/bugs/?18622 and
  https://www.mail-archive.com/bug-make@gnu.org/msg04385.html
- [S18] GNU Make 3.81 built-in rules (`default_pattern_rules`, `default_terminal_rules`):
  https://git.savannah.gnu.org/cgit/make.git/tree/default.c?h=3.81
- [S19] GNU make: comments in recipes go to the shell, and `#` is literal in references and `define` bodies; `$(MAKE)`
  lines run under `-n`; `$(...)` and `${...}` are the same syntax. The 3.81 `chop_commands` searches the raw line for
  either `MAKE` form.
  https://www.gnu.org/software/make/manual/html_node/Makefile-Contents.html,
  https://www.gnu.org/software/make/manual/html_node/Recipe-Syntax.html,
  https://www.gnu.org/software/make/manual/html_node/MAKE-Variable.html,
  https://www.gnu.org/software/make/manual/html_node/Syntax-of-Functions.html and
  https://git.savannah.gnu.org/cgit/make.git/tree/commands.c?h=3.81
