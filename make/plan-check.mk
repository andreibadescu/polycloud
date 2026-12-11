# plan-check (plan-check plan 3.14): its tests and its checks of the repository, in the go image, offline, with the
# worktree read-only. No volume, so the containers stay unnamed.
#
# Fragments are read in sorted order. RO_RUN and GO_IMAGE come from containers.mk, so they appear only in recipes,
# which are expanded once every fragment has been read, never at parse time: this file doesn't depend on that order.

HELP.plan-check := Run plan-check's tests and its checks of the repository, in the go image, offline
HELP.plan-check-evidence := Print every plan-check test, fixture and case with its output, in the go image

.PHONY: plan-check plan-check-evidence

plan-check:
	$(CONTAINER_CLI) run $(RO_RUN) --network none --cpus 2 --memory 2G $(GO_IMAGE) sh tools/plan-check/check.sh check

plan-check-evidence:
	$(CONTAINER_CLI) run $(RO_RUN) --network none --cpus 2 --memory 2G $(GO_IMAGE) sh tools/plan-check/check.sh evidence
