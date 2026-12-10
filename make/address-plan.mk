# Address plan checks (address-plan plan 3.5): the checker's tests and its run on contracts/sites.yaml, in the go
# image, offline, with the worktree read-only. No volume, so the containers stay unnamed.
#
# Fragments are read in sorted order, so this file is read before containers.mk. RO_RUN and GO_IMAGE therefore
# appear only in recipes, which are expanded once every fragment has been read, never at parse time.

HELP.address-plan-check := Check contracts/sites.yaml and run the checker's tests, in the go image, offline
HELP.address-plan-evidence := Print every test and fixture result and the address plan's ranges, in the go image

.PHONY: address-plan-check address-plan-evidence

address-plan-check:
	$(CONTAINER_CLI) run $(RO_RUN) --network none --cpus 2 --memory 2G $(GO_IMAGE) sh tools/address-plan-check/check.sh check

address-plan-evidence:
	$(CONTAINER_CLI) run $(RO_RUN) --network none --cpus 2 --memory 2G $(GO_IMAGE) sh tools/address-plan-check/check.sh evidence
