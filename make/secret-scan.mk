# Secret scanning (secret-scanning plan 3.6). Every scan runs tools/secret-scan/scan.sh in the pinned Betterleaks
# image, offline, as uid 65534, with the worktree read-only at /work and no environment. make secret-scan scans the
# full history of every ref; the hooks in tools/secret-scan/hooks call the two internal targets, secret-scan-staged
# (pre-commit) and secret-scan-push (pre-push).
#
# Reviewed exceptions (plan section 8): the second mount, the common git directory read-only at /scan when it isn't
# this checkout's own .git; and the git-derived arguments on the recipe lines: that directory, the worktree name, the
# index file name and the pushed object names, plus SECRET_SCAN_POLICY_REV, the revision scan.sh reads the policy
# files from. Each is checked below through $(value), before anything expands it, against a closed list or character
# set, and scan.sh checks them again. The checks run only for the three scan targets, so every other target works
# whatever the checkout's layout.

HELP.secret-scan := Scan the full history of every branch for secrets, in a container
HELP.secret-scan-verify := Verify the scanner image's signature with cosign (uses the network)

# ghcr.io/betterleaks/betterleaks:v1.10.1 released 2026-11-12
SECRET_SCAN_IMAGE := ghcr.io/betterleaks/betterleaks@sha256:f345c1ac502abc51ec334c3d815ad18a79fb1509555fc4496b2cb88e760681b3
# ghcr.io/sigstore/cosign/cosign:v3.1.6 released 2026-11-25
SECRET_SCAN_COSIGN_IMAGE := ghcr.io/sigstore/cosign/cosign@sha256:7d08ec40d6f6fd9ced81a498c367ee6d4dd90d73218f58a791f78661bdbef769
SECRET_SCAN_SIGNER := https://github.com/betterleaks/betterleaks/.github/workflows/release.yml@refs/tags/v1.10.1

# Character sets: each removes its allowed characters from SECRET_SCAN_CS_IN, set just before each check, and the
# check requires nothing to be left.
SECRET_SCAN_CS_L1 = $(subst a,,$(subst b,,$(subst c,,$(subst d,,$(subst e,,$(subst f,,$(subst g,,$(SECRET_SCAN_CS_IN))))))))
SECRET_SCAN_CS_L2 = $(subst h,,$(subst i,,$(subst j,,$(subst k,,$(subst l,,$(subst m,,$(subst n,,$(SECRET_SCAN_CS_L1))))))))
SECRET_SCAN_CS_L3 = $(subst o,,$(subst p,,$(subst q,,$(subst r,,$(subst s,,$(subst t,,$(subst u,,$(SECRET_SCAN_CS_L2))))))))
SECRET_SCAN_CS_L4 = $(subst v,,$(subst w,,$(subst x,,$(subst y,,$(subst z,,$(SECRET_SCAN_CS_L3))))))
SECRET_SCAN_CS_U1 = $(subst A,,$(subst B,,$(subst C,,$(subst D,,$(subst E,,$(subst F,,$(subst G,,$(SECRET_SCAN_CS_L4))))))))
SECRET_SCAN_CS_U2 = $(subst H,,$(subst I,,$(subst J,,$(subst K,,$(subst L,,$(subst M,,$(subst N,,$(SECRET_SCAN_CS_U1))))))))
SECRET_SCAN_CS_U3 = $(subst O,,$(subst P,,$(subst Q,,$(subst R,,$(subst S,,$(subst T,,$(subst U,,$(SECRET_SCAN_CS_U2))))))))
SECRET_SCAN_CS_U4 = $(subst V,,$(subst W,,$(subst X,,$(subst Y,,$(subst Z,,$(SECRET_SCAN_CS_U3))))))
SECRET_SCAN_CS_D = $(subst 0,,$(subst 1,,$(subst 2,,$(subst 3,,$(subst 4,,$(subst 5,,$(subst 6,,$(subst 7,,$(subst 8,,$(subst 9,,$(SECRET_SCAN_CS_U4)))))))))))
SECRET_SCAN_CS_NAME = $(subst .,,$(subst _,,$(subst -,,$(SECRET_SCAN_CS_D))))
SECRET_SCAN_CS_PATH = $(subst /,,$(SECRET_SCAN_CS_NAME))
SECRET_SCAN_CS_NUM = $(subst 0,,$(subst 1,,$(subst 2,,$(subst 3,,$(subst 4,,$(subst 5,,$(subst 6,,$(subst 7,,$(subst 8,,$(subst 9,,$(SECRET_SCAN_CS_IN)))))))))))
SECRET_SCAN_CS_HEX = $(subst a,,$(subst b,,$(subst c,,$(subst d,,$(subst e,,$(subst f,,$(SECRET_SCAN_CS_NUM)))))))
# For a value already checked as hexadecimal: one word per character, so $(words) gives its length.
SECRET_SCAN_CS_S1 = $(subst 0,0 ,$(subst 1,1 ,$(subst 2,2 ,$(subst 3,3 ,$(subst 4,4 ,$(subst 5,5 ,$(subst 6,6 ,$(subst 7,7 ,$(SECRET_SCAN_CS_IN)))))))))
SECRET_SCAN_CS_SPLIT = $(subst 8,8 ,$(subst 9,9 ,$(subst a,a ,$(subst b,b ,$(subst c,c ,$(subst d,d ,$(subst e,e ,$(subst f,f ,$(SECRET_SCAN_CS_S1)))))))))

ifneq ($(filter secret-scan secret-scan-staged secret-scan-push,$(MAKECMDGOALS)),)

# The common git directory. Defaults: this checkout's own .git (the main checkout, CI), or, in orchestrate's layout
# <parent>/<name>.worktrees/<id>, the main checkout <parent>/<name>/.git, which then holds worktrees/<id>.
ifeq ($(origin SECRET_SCAN_COMMON_DIR),undefined)
ifneq ($(wildcard $(ROOT)/.git/HEAD),)
SECRET_SCAN_COMMON_DIR := $(realpath $(ROOT)/.git)
else
SECRET_SCAN_PARENT := $(patsubst %/,%,$(dir $(ROOT)))
SECRET_SCAN_PARENT_NAME := $(notdir $(SECRET_SCAN_PARENT))
SECRET_SCAN_MAIN_NAME := $(patsubst %.worktrees,%,$(SECRET_SCAN_PARENT_NAME))
SECRET_SCAN_MAIN_GIT := $(patsubst %/,%,$(dir $(SECRET_SCAN_PARENT)))/$(SECRET_SCAN_MAIN_NAME)/.git
ifneq ($(SECRET_SCAN_MAIN_NAME),$(SECRET_SCAN_PARENT_NAME))
ifneq ($(SECRET_SCAN_MAIN_NAME),)
ifneq ($(wildcard $(SECRET_SCAN_MAIN_GIT)/worktrees/$(notdir $(ROOT))/HEAD),)
SECRET_SCAN_COMMON_DIR := $(SECRET_SCAN_MAIN_GIT)
ifeq ($(origin SECRET_SCAN_WORKTREE),undefined)
SECRET_SCAN_WORKTREE := $(notdir $(ROOT))
endif
endif
endif
endif
endif
endif
ifeq ($(origin SECRET_SCAN_COMMON_DIR),undefined)
$(error SECRET_SCAN_COMMON_DIR has no default in this checkout; pass the path that git rev-parse --path-format=absolute --git-common-dir prints)
endif
ifeq ($(origin SECRET_SCAN_WORKTREE),undefined)
SECRET_SCAN_WORKTREE :=
endif
ifeq ($(origin SECRET_SCAN_INDEX),undefined)
SECRET_SCAN_INDEX := index
endif
ifeq ($(origin SECRET_SCAN_REVS),undefined)
SECRET_SCAN_REVS :=
endif
ifeq ($(origin SECRET_SCAN_POLICY_REV),undefined)
SECRET_SCAN_POLICY_REV := -
endif

SECRET_SCAN_CS_IN := $(value SECRET_SCAN_COMMON_DIR)
SECRET_SCAN_LEFT := $(SECRET_SCAN_CS_PATH)
ifneq ($(words $(value SECRET_SCAN_COMMON_DIR))$(strip $(SECRET_SCAN_LEFT)),1)
$(error SECRET_SCAN_COMMON_DIR must be one path of A-Z a-z 0-9 . _ - / characters)
endif
ifeq ($(patsubst /%,%,$(SECRET_SCAN_COMMON_DIR)),$(SECRET_SCAN_COMMON_DIR))
$(error SECRET_SCAN_COMMON_DIR must be an absolute path)
endif
ifneq ($(abspath $(SECRET_SCAN_COMMON_DIR)),$(SECRET_SCAN_COMMON_DIR))
$(error SECRET_SCAN_COMMON_DIR must have no . or .. part and no trailing /)
endif
ifneq ($(notdir $(SECRET_SCAN_COMMON_DIR)),.git)
$(error SECRET_SCAN_COMMON_DIR must be a .git directory)
endif
ifeq ($(wildcard $(SECRET_SCAN_COMMON_DIR)/HEAD),)
$(error SECRET_SCAN_COMMON_DIR must hold HEAD and objects)
endif
ifeq ($(wildcard $(SECRET_SCAN_COMMON_DIR)/objects),)
$(error SECRET_SCAN_COMMON_DIR must hold HEAD and objects)
endif

ifneq ($(strip $(value SECRET_SCAN_WORKTREE)),)
SECRET_SCAN_CS_IN := $(value SECRET_SCAN_WORKTREE)
SECRET_SCAN_LEFT := $(SECRET_SCAN_CS_NAME)
ifneq ($(words $(value SECRET_SCAN_WORKTREE))$(strip $(SECRET_SCAN_LEFT)),1)
$(error SECRET_SCAN_WORKTREE must be empty or one name of A-Z a-z 0-9 . _ - characters)
endif
ifneq ($(filter . ..,$(SECRET_SCAN_WORKTREE)),)
$(error SECRET_SCAN_WORKTREE can't be . or ..)
endif
ifeq ($(wildcard $(SECRET_SCAN_COMMON_DIR)/worktrees/$(SECRET_SCAN_WORKTREE)/HEAD),)
$(error SECRET_SCAN_WORKTREE must name a worktree of SECRET_SCAN_COMMON_DIR)
endif
endif

ifneq ($(words $(value SECRET_SCAN_INDEX)),1)
$(error SECRET_SCAN_INDEX must be index, index.lock or next-index-<digits>.lock)
endif
ifeq ($(filter index index.lock,$(value SECRET_SCAN_INDEX)),)
SECRET_SCAN_CS_IN := $(patsubst next-index-%.lock,%,$(value SECRET_SCAN_INDEX))
SECRET_SCAN_LEFT := $(SECRET_SCAN_CS_NUM)
ifeq ($(SECRET_SCAN_CS_IN),$(value SECRET_SCAN_INDEX))
$(error SECRET_SCAN_INDEX must be index, index.lock or next-index-<digits>.lock)
endif
ifeq ($(SECRET_SCAN_CS_IN),)
$(error SECRET_SCAN_INDEX must be index, index.lock or next-index-<digits>.lock)
endif
ifneq ($(strip $(SECRET_SCAN_LEFT)),)
$(error SECRET_SCAN_INDEX must be index, index.lock or next-index-<digits>.lock)
endif
endif

SECRET_SCAN_CS_IN := $(value SECRET_SCAN_REVS)
SECRET_SCAN_LEFT := $(SECRET_SCAN_CS_HEX)
ifneq ($(strip $(SECRET_SCAN_LEFT)),)
$(error SECRET_SCAN_REVS may hold only object names of 0-9 a-f characters)
endif
ifneq ($(filter secret-scan-push,$(MAKECMDGOALS)),)
ifeq ($(strip $(value SECRET_SCAN_REVS)),)
$(error secret-scan-push needs SECRET_SCAN_REVS, the object names being pushed)
endif
endif

# The revision scan.sh reads the policy files from: - for its default (local main), or a commit's full object ID.
# The hooks always pass - on the command line; CI passes the pushed commit.
ifneq ($(value SECRET_SCAN_POLICY_REV),-)
SECRET_SCAN_CS_IN := $(value SECRET_SCAN_POLICY_REV)
SECRET_SCAN_LEFT := $(SECRET_SCAN_CS_HEX)
ifneq ($(words $(value SECRET_SCAN_POLICY_REV))$(strip $(SECRET_SCAN_LEFT)),1)
$(error SECRET_SCAN_POLICY_REV must be - or a commit's full object ID: exactly 40 or 64 characters of 0-9 a-f)
endif
ifeq ($(filter 40 64,$(words $(SECRET_SCAN_CS_SPLIT))),)
$(error SECRET_SCAN_POLICY_REV must be - or a commit's full object ID: exactly 40 or 64 characters of 0-9 a-f)
endif
endif

# This checkout's own .git is already inside /work; any other common directory gets the second mount.
ifeq ($(SECRET_SCAN_COMMON_DIR),$(realpath $(ROOT)/.git))
SECRET_SCAN_MOUNT :=
SECRET_SCAN_IN := /work/.git
else
SECRET_SCAN_MOUNT := --volume $(SECRET_SCAN_COMMON_DIR):/scan:ro
SECRET_SCAN_IN := /scan
endif
SECRET_SCAN_WORKTREE_ARG := $(if $(strip $(SECRET_SCAN_WORKTREE)),$(strip $(SECRET_SCAN_WORKTREE)),-)
SECRET_SCAN_RUN := $(strip --rm --network none --user 65534:65534 --cpus 2 --memory 1G --volume $(ROOT):/work:ro $(SECRET_SCAN_MOUNT) --workdir /work --entrypoint /bin/sh)

endif

.PHONY: secret-scan secret-scan-verify secret-scan-staged secret-scan-push

secret-scan:
	$(CONTAINER_CLI) run $(SECRET_SCAN_RUN) $(SECRET_SCAN_IMAGE) tools/secret-scan/scan.sh history $(SECRET_SCAN_IN) $(SECRET_SCAN_POLICY_REV)

secret-scan-staged:
	$(CONTAINER_CLI) run $(SECRET_SCAN_RUN) $(SECRET_SCAN_IMAGE) tools/secret-scan/scan.sh staged $(SECRET_SCAN_IN) $(SECRET_SCAN_POLICY_REV) $(SECRET_SCAN_WORKTREE_ARG) $(SECRET_SCAN_INDEX)

secret-scan-push:
	$(CONTAINER_CLI) run $(SECRET_SCAN_RUN) $(SECRET_SCAN_IMAGE) tools/secret-scan/scan.sh push $(SECRET_SCAN_IN) $(SECRET_SCAN_POLICY_REV) $(SECRET_SCAN_REVS)

# The only networked line: the pinned cosign, with no mount and no environment, reads public registry and
# transparency-log data. Not used in CI, since a digest can't change once its signature has been checked.
secret-scan-verify:
	$(CONTAINER_CLI) run --rm --user 65532:65532 --cpus 1 --memory 512M $(SECRET_SCAN_COSIGN_IMAGE) verify --certificate-identity $(SECRET_SCAN_SIGNER) --certificate-oidc-issuer https://token.actions.githubusercontent.com $(SECRET_SCAN_IMAGE)
