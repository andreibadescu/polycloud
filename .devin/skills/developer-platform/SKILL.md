---
name: developer-platform
description: "Developer platform knowledge for Polycloud: scope, boundaries, decisions so far and checked facts. Load for any planning, coding, review or testing in this area."
---

# Developer platform

- **Owner:** `developer-platform-engineer`.
- **Requirements:** PLAT-5, PLAT-6, PLAT-7, PLAT-8.

## Scope

- Golden paths and self-service: a service, database, topic, queue or bucket by declaration
- Multi-tenancy: tenant fences, quotas, virtual clusters
- Progressive delivery and feature flags
- Kyverno policies for tenancy and platform conventions

## Not in scope

- Security admission policies belong to the security engineer.
- The data capabilities behind the golden paths belong to the data engineers.

## Decisions so far

- Foundations: `docs/architecture/foundations.md`, with decisions 0001 to 0003, 0005 to 0008 and 0010 to 0013 in `docs/decisions/`.
- Kyverno is required by the owner; each business unit is a separate tenant (APP-1).
- Terraform for infrastructure as code (skill `terraform`); development work in containers (skill `dev-containers`).
- Nothing billable without an approved spend request. Every cloud resource carries an `expires` tag: `utc-YYYYMMDD-HHMM` for session resources, `idle` for persistent ones (COST-5, 0003).
- `make create-all` builds the whole lab and `make destroy-all` destroys it; every stack joins them through its `stack.yaml`. After 7 days without a session, the idle wipe deletes everything the lab created in the clouds (0005, 0012).

## Checked facts

Checked in December 2026.

- macOS's `/usr/bin/make` is GNU Make 3.81 (apple-oss-distributions/gnumake), released 1 April 2006 (GNU make NEWS,
  3.81). So the `Makefile` and every `make/*.mk` can't use later features, such as `.ONESHELL`, `undefine` and
  `.RECIPEPREFIX` (GNU make NEWS, 3.82, 28 Jul 2010), or `!=` and `$(file ...)` (GNU make NEWS, 4.0, 09 Oct 2013).

## Gotchas

- GitHub Actions artefact uploads don't keep file permissions, so tar executables before uploading them (actions/upload-artifact README). The cleanup workflow passes its binaries as one tar archive, checked by SHA-256 (design 3.8).
- `.SUFFIXES:` doesn't cancel the built-in RCS, SCCS and `%.out` rules. On 3.81, cancel each by restating it
  with no recipe, as the `Makefile` does; the CWEB rules can't be cancelled (Savannah bug #18622). In 3.81,
  `-r` added to `MAKEFLAGS` inside a makefile drops the built-in pattern rules, RCS and SCCS included, but not the
  suffix rules or the built-in variables (3.81 `main.c`; Savannah bug #20501). The project doesn't rely on it
  (repo-skeleton plan 3.2).
- make tries to remake every makefile through those built-in rules, even under `-n`, so a stray `s.Makefile` could
  run `get` on the host. Give every makefile an empty explicit rule, `$(MAKEFILE_LIST): ;` right after the last
  `include` (above it, the list lacks the fragments), and cancel the rules (GNU make manual, "How Makefiles Are
  Remade"; `Makefile`; repo-skeleton plan 3.2 item 7).
- In a recipe, `#` goes to the shell rather than starting a make comment, and make still expands `$(...)` after it
  (GNU make manual, "Recipe Syntax"). A `$(MAKE)` or `${MAKE}` anywhere on a recipe line makes it run under `-n`
  (GNU make manual, "How the MAKE Variable Works"; 3.81 `commands.c`). Hence the project's lexical rules: comments
  only as whole lines starting with `#` in column 1, `#` nowhere else, no `define`, and no line ending in `\`
  (`Makefile` header; repo-skeleton plan 3.2).
- `$(CONTAINER_CLI)` is Apple's `container` CLI on the Mac and `docker` on GitHub's runners, and their subcommands
  differ. For example, `delete` exists only in Apple's CLI, while Docker removes containers with `rm`, an alias Apple
  also accepts. So a fragment that runs in CI uses only subcommands both support, or switches on the CLI
  (`container --help` 1.7.1 and `docker --help` 29.10.0, checked 2026-12-10). Flags differ too: `docker build` has
  no `--cpus` and only a hidden legacy `--memory`, so `make/containers.mk` passes neither under `docker` (buildx
  reference and `commands/build.go`, 2026-12-10).
- yamllint's `line-length` lets a long word such as a URL overflow only when it's alone on its line (after an
  optional `- ` or `# `), not as a mapping value (`key: <url>`), since `.yamllint.yaml` leaves
  `allow-non-breakable-inline-mappings` off (yamllint rules, 2026-12-10).
