# Cost report checks (cost-report plan 3.18): gofmt, go vet and the tests of tools/cost-report, in the go image,
# offline, with the worktree read-only. No volume, so the containers stay unnamed.
#
# Fragments are read in sorted order, so this file is read before containers.mk. RO_RUN and GO_IMAGE therefore
# appear only in recipes, which are expanded once every fragment has been read, never at parse time.

HELP.cost-report-check := Run the cost report checks and tests, in the go image, offline
HELP.cost-report-evidence := Print every cost report test with its result, in the go image, offline

.PHONY: cost-report-check cost-report-evidence

cost-report-check:
	$(CONTAINER_CLI) run $(RO_RUN) --network none --cpus 2 --memory 2G $(GO_IMAGE) sh tools/cost-report/check.sh check

cost-report-evidence:
	$(CONTAINER_CLI) run $(RO_RUN) --network none --cpus 2 --memory 2G $(GO_IMAGE) sh tools/cost-report/check.sh evidence
