# 0007. Project tools are written in Go

- **Status:** accepted (revised in fix round 10, 2026-12-09: the build-without-credentials rule on the Mac)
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

## Consequences

- Modules are verified against Go's checksum database, and nothing runs at install time.
- Static binaries cross-compile for arm64 and amd64, and they run in any image or CI job.
- Engineers who own tools plan in Go. Workload services keep their own languages (APP-2).
- Without a shared library, a little parsing code is duplicated between tools.
  `contracts/tag-examples.yaml` keeps the copies consistent.
