# Cleanup core checks and the cleanup archive (docs/plans/cleanup-core.md 3.16): gofmt, go vet and the tests of
# tools/cleanup/core, and the tar archive of the core and its adapters that cleanup.yml runs, in the go image, offline,
# with the worktree read-only. No volume and no --env, so the containers stay unnamed.
#
# Fragments are read in sorted order, so this file is read before containers.mk. RO_RUN, GO_IMAGE, ARCHS, ARCH_FLAG.*
# and POLYCLOUD_GO_IMAGE therefore appear only in recipes and in recursively expanded variables, which are expanded
# once every fragment has been read, never at parse time.
#
# cleanup-archive builds binaries that run with cloud credentials, so it uses POLYCLOUD_GO_IMAGE only when its value
# comes from containers/images.lock (origin file), never GO_IMAGE or a local tag, which any worktree may have built
# (dev-images plan 3.14). It has no volume, since Go doesn't re-verify a build cache that tests wrote. Its only output
# is the archive on stdout, so run it with make -s.

HELP.cleanup-check := Run gofmt, go vet and every test of the cleanup core, in the go image, offline
HELP.cleanup-evidence := Print every test and subtest of the cleanup core with its result, in the go image, offline
HELP.cleanup-archive := Write the tar archive of the cleanup core and its adapters for one of ARCHS to stdout (make -s)

CLEANUP_GO_IMAGE = $(if $(and $(strip $(POLYCLOUD_GO_IMAGE)),$(filter file,$(origin POLYCLOUD_GO_IMAGE))),$(POLYCLOUD_GO_IMAGE),$(error cleanup-archive builds binaries that run with credentials, so it uses POLYCLOUD_GO_IMAGE from containers/images.lock only))
CLEANUP_ARCH = $(if $(filter 1,$(words $(ARCHS))),$(ARCHS),$(error cleanup-archive builds one architecture: set ARCHS to arm64 or amd64))

.PHONY: cleanup-check cleanup-evidence cleanup-archive

cleanup-check:
	$(CONTAINER_CLI) run $(RO_RUN) --network none --cpus 2 --memory 2G $(GO_IMAGE) sh tools/cleanup/core/scripts/check.sh check

cleanup-evidence:
	$(CONTAINER_CLI) run $(RO_RUN) --network none --cpus 2 --memory 2G $(GO_IMAGE) sh tools/cleanup/core/scripts/check.sh evidence

cleanup-archive:
	$(CONTAINER_CLI) run $(RO_RUN) --network none --cpus 2 --memory 2G $(ARCH_FLAG.$(CLEANUP_ARCH)) $(CLEANUP_GO_IMAGE) sh tools/cleanup/core/scripts/archive.sh
