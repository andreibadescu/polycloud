# 0007. Project tools are written in Go

- **Status:** accepted (revised in fix round 10, 2026-12-09: the build-without-credentials rule on the Mac; amended
  in design amendment 1, December 2026: git hooks are the one exception)
- **Date:** December 2026
- **Design:** [foundations](../architecture/foundations.md), section 3.1

## Context

- This increment needs several tools: the address-plan checker, the plan check, the cleanup and leftover tool, the
  cost report and the session runner.
- They call the APIs of three clouds and parse JSON, CSV or Parquet. The cleanup job runs in CI with
  delete-capable credentials.
- Skill `dev-containers` names compromised packages whose install scripts steal credentials as the main
  supply-chain risk.
- Choosing a language per tool would multiply the images and the review burden.

## Decision

- All project tools under `tools/` are written in Go, one Go module per tool.
- **The one exception is a tool made of git hooks,** such as `tools/secret-scan/` (the owner's decision 1 of
  2026-12-10, in the `secret-scanning` plan, sections 2 and 3.1). Git runs hooks on the host, where only git, make,
  the container CLIs and the cluster tools exist (design 2.1), so a hook is a POSIX shell script that uses only git,
  make and shell built-ins, and hands its work to a container through a make target. Such a directory holds no Go
  module: in `secret-scan`, the scanner is an upstream binary in its own image.
- They are tested with recorded fixtures and built in the `go` image.
- In CI, the job that holds credentials runs only a binary built by a job without them. On the Mac, the same
  rule holds: `make tools-build` builds every tool in the `go` container with no credentials, and the deploy
  container runs only those binaries, from its read-only worktree mount (design 3.10).

## Alternatives

- **Python:** fine SDKs and data libraries, but PyPI packages can run code at install time, and the tools would
  need a runtime and virtual environments in every image.
- **TypeScript or JavaScript:** npm carries the highest install-script risk.
- **Shell around the cloud CLIs:** quick, but hard to test and fragile for a tool that deletes resources.
- **A language per tool:** each engineer's preference, at the cost of more images and less shared review.
- **Git hooks in Go:** a Go hook would need a Go toolchain or a built binary on the host, which design 2.1 doesn't
  allow, and git can't run a hook inside a container.

## Consequences

- Modules are verified against Go's checksum database, and nothing runs at install time.
- Static binaries cross-compile for arm64 and amd64, and they run in any image or CI job.
- Engineers who own tools plan in Go. Workload services keep their own languages (APP-2).
- Without a shared library, a little parsing code is duplicated between tools.
  `contracts/tag-examples.yaml` keeps the copies consistent.
- A hook directory has no `go.mod` and no `cmd/<name>/`, so `make tools-build` and `pin-check`'s Go check find
  nothing there. Its shell is held to the host-tool rule by review and by its package's QA instead.
