# pin-check (pin-check plan 3.14): proves REPO-4 across the repository, every pin in its exact form, consistent and
# released at least 7 days ago, except an exception for a critical advisory. containers.mk, read before this file,
# gives RO_RUN, GO_IMAGE and POLYCLOUD_GO_IMAGE.
#
# pin-check-test builds pin-check in the go image with no network and runs its unit tests and every fixture under
# tools/pin-check/testdata/ with recorded release data. run.sh builds it with GOPROXY=off from a module with no
# dependencies, so nothing is downloaded.
#
# pin-check builds it the same way and runs it on the repository with live release data, so it has the default
# network: the owner's named exception of 2026-12-10 to dev-images owner decision 2.12 (pin-check owner-decisions-1
# item 1), one of the networked lines that need the security engineer's review under dev-images plan 3.14. Its
# fence: only pin-check runs, built offline from the read-only worktree; the committed go image by digest, checked
# below; no volume and no name; and pin-check itself reaches only its fixed public hosts, over IPv4, never a
# private, LAN, tailnet or loopback address.
#
# In CI only, the container gets the job's own GITHUB_TOKEN (contents: read, issued per job) as
# PIN_CHECK_GITHUB_TOKEN, which pin-check sends to api.github.com alone, so shared runner addresses don't exhaust
# GitHub's anonymous limit. This is the owner's named exception to REPO-7, the AGENTS.md Containers rule, decision
# 0010 and skill dev-containers rule 2 (owner-decisions-1 items 3 and 4): no other target hands a container a
# credential. PIN_CHECK_TOKEN_FLAG passes the variable by bare name, so its value never appears on the command line,
# and only under CONTAINER_CLI=docker, which the Makefile allows only on GitHub's runners: on the Mac it is empty,
# whatever the environment holds, and the Mac's live runs stay anonymous.

HELP.pin-check-test := Test pin-check offline: unit tests and every fixture with recorded release data
HELP.pin-check := Check every pin and its 7-day release age with live release data, in the go image (network)

ifeq ($(CONTAINER_CLI),docker)
PIN_CHECK_TOKEN_FLAG := --env PIN_CHECK_GITHUB_TOKEN
else
PIN_CHECK_TOKEN_FLAG :=
endif
ifneq ($(origin PIN_CHECK_TOKEN_FLAG),file)
$(error PIN_CHECK_TOKEN_FLAG is set by make/pin-check.mk alone, never on the command line or through make -e)
endif

# The networked run takes only the committed, verified go image: never a local build or a command-line value.
ifneq ($(filter pin-check,$(MAKECMDGOALS)),)
ifeq ($(strip $(POLYCLOUD_GO_IMAGE)),)
$(error pin-check needs POLYCLOUD_GO_IMAGE from containers/images.lock, and the lock has no go digest)
endif
ifneq ($(origin POLYCLOUD_GO_IMAGE),file)
$(error pin-check runs only the go image digest in containers/images.lock, never a value from the command line or make -e)
endif
endif

.PHONY: pin-check-test pin-check

pin-check-test:
	$(CONTAINER_CLI) run $(RO_RUN) --network none --cpus 2 --memory 2G $(GO_IMAGE) sh tools/pin-check/run.sh test

pin-check:
	$(CONTAINER_CLI) run $(RO_RUN) --cpus 2 --memory 2G $(PIN_CHECK_TOKEN_FLAG) $(POLYCLOUD_GO_IMAGE) sh tools/pin-check/run.sh live
