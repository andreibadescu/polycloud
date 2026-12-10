# Dev container images and dev containers (dev-images plan 3.7).
#
# Every container mounts the worktree read-only at /work. Writable storage is only named volumes at /cache and the
# container's own filesystem, so nothing a container writes reaches anything the host runs; source changes come back
# as a git patch from a patch target (plan 3.2 and 3.9). Containers run with --network none unless a pinned tool does
# its own verified download there. Every container that mounts a volume has a fixed name.
#
# Every variable that reaches a command line is checked here, at parse time, against a fixed list or character set.
# The checks read $(value ...), the text as given, so a value is never expanded before it has passed. A character set
# is checked by removing each allowed character with nested subst, set up as CHARSET_IN just before each check, and
# requiring nothing to be left.

CS_LOWER_1 = $(subst a,,$(subst b,,$(subst c,,$(subst d,,$(subst e,,$(subst f,,$(subst g,,$(CHARSET_IN))))))))
CS_LOWER_2 = $(subst h,,$(subst i,,$(subst j,,$(subst k,,$(subst l,,$(subst m,,$(subst n,,$(CS_LOWER_1))))))))
CS_LOWER_3 = $(subst o,,$(subst p,,$(subst q,,$(subst r,,$(subst s,,$(subst t,,$(subst u,,$(CS_LOWER_2))))))))
CS_LOWER = $(subst v,,$(subst w,,$(subst x,,$(subst y,,$(subst z,,$(CS_LOWER_3))))))
CS_DIGITS = $(subst 0,,$(subst 1,,$(subst 2,,$(subst 3,,$(subst 4,,$(subst 5,,$(subst 6,,$(subst 7,,$(subst 8,,$(subst 9,,$(CS_LOWER)))))))))))
CS_ID = $(subst -,,$(CS_DIGITS))
CS_REF = $(subst .,,$(subst /,,$(subst :,,$(subst @,,$(subst _,,$(subst -,,$(CS_DIGITS)))))))

# The package id, which names this worktree's containers and volumes.
ifeq ($(origin ID),undefined)
ID := $(notdir $(ROOT))
endif
CHARSET_IN := $(value ID)
ID_LEFT := $(CS_ID)
ifneq ($(words $(value ID))$(ID_LEFT),1)
$(error ID may use only a-z, 0-9 and -; set ID= to the package id)
endif

IMAGE ?= all
ifneq ($(words $(value IMAGE))$(filter-out all infra go,$(value IMAGE)),1)
$(error IMAGE must be all, infra or go)
endif
IMAGE_LIST := $(if $(filter all,$(IMAGE)),infra go,$(IMAGE))

# Architectures: both on the Mac; on GitHub's runners the runner's own, from RUNNER_ARCH.
ifeq ($(origin ARCHS),undefined)
ifeq ($(CONTAINER_CLI),docker)
ifeq ($(value RUNNER_ARCH),X64)
ARCHS := amd64
endif
ifeq ($(value RUNNER_ARCH),ARM64)
ARCHS := arm64
endif
ifeq ($(origin ARCHS),undefined)
$(error RUNNER_ARCH is not X64 or ARM64, so set ARCHS to arm64 or amd64)
endif
else
ARCHS := arm64 amd64
endif
endif
ifneq ($(filter-out arm64 amd64,$(value ARCHS)),)
$(error ARCHS may hold only arm64 and amd64)
endif
ifeq ($(words $(value ARCHS)),0)
$(error ARCHS may hold only arm64 and amd64, and at least one of them)
endif

IMAGES ?= auto
ifneq ($(words $(value IMAGES))$(filter-out auto lock local,$(value IMAGES)),1)
$(error IMAGES must be auto, lock or local)
endif

# The published index digests, written only after they verify (plan 3.10).
include $(ROOT)/containers/images.lock

CHARSET_IN := $(value POLYCLOUD_INFRA_IMAGE)
LOCK_INFRA_LEFT := $(CS_REF)
ifneq ($(strip $(value POLYCLOUD_INFRA_IMAGE)),)
ifneq ($(words $(value POLYCLOUD_INFRA_IMAGE))$(LOCK_INFRA_LEFT),1)
$(error POLYCLOUD_INFRA_IMAGE must be empty or ghcr.io/andreibadescu/polycloud-infra@sha256:<digest>)
endif
ifeq ($(patsubst ghcr.io/andreibadescu/polycloud-infra@sha256:%,%,$(value POLYCLOUD_INFRA_IMAGE)),$(value POLYCLOUD_INFRA_IMAGE))
$(error POLYCLOUD_INFRA_IMAGE must be empty or ghcr.io/andreibadescu/polycloud-infra@sha256:<digest>)
endif
endif
CHARSET_IN := $(value POLYCLOUD_GO_IMAGE)
LOCK_GO_LEFT := $(CS_REF)
ifneq ($(strip $(value POLYCLOUD_GO_IMAGE)),)
ifneq ($(words $(value POLYCLOUD_GO_IMAGE))$(LOCK_GO_LEFT),1)
$(error POLYCLOUD_GO_IMAGE must be empty or ghcr.io/andreibadescu/polycloud-go@sha256:<digest>)
endif
ifeq ($(patsubst ghcr.io/andreibadescu/polycloud-go@sha256:%,%,$(value POLYCLOUD_GO_IMAGE)),$(value POLYCLOUD_GO_IMAGE))
$(error POLYCLOUD_GO_IMAGE must be empty or ghcr.io/andreibadescu/polycloud-go@sha256:<digest>)
endif
endif

# images-public and images-verify check published digests, so both need both values (plan 3.13).
ifneq ($(filter images-public images-verify,$(MAKECMDGOALS)),)
ifeq ($(strip $(value POLYCLOUD_INFRA_IMAGE)),)
$(error images-public and images-verify need POLYCLOUD_INFRA_IMAGE and POLYCLOUD_GO_IMAGE; pass the digests V10.1 read on the command line)
endif
ifeq ($(strip $(value POLYCLOUD_GO_IMAGE)),)
$(error images-public and images-verify need POLYCLOUD_INFRA_IMAGE and POLYCLOUD_GO_IMAGE; pass the digests V10.1 read on the command line)
endif
endif

# What consumers run: the lock digest, or the local build, as IMAGES says.
ifeq ($(origin INFRA_IMAGE),undefined)
ifeq ($(IMAGES),lock)
ifeq ($(strip $(POLYCLOUD_INFRA_IMAGE)),)
$(error IMAGES=lock, but containers/images.lock has no infra digest yet; run make images-build and use IMAGES=local)
endif
endif
INFRA_IMAGE := $(if $(filter local,$(IMAGES)),polycloud-infra:local,$(if $(strip $(POLYCLOUD_INFRA_IMAGE)),$(POLYCLOUD_INFRA_IMAGE),polycloud-infra:local))
endif
ifeq ($(origin GO_IMAGE),undefined)
ifeq ($(IMAGES),lock)
ifeq ($(strip $(POLYCLOUD_GO_IMAGE)),)
$(error IMAGES=lock, but containers/images.lock has no go digest yet; run make images-build and use IMAGES=local)
endif
endif
GO_IMAGE := $(if $(filter local,$(IMAGES)),polycloud-go:local,$(if $(strip $(POLYCLOUD_GO_IMAGE)),$(POLYCLOUD_GO_IMAGE),polycloud-go:local))
endif

# What images-test and images-manifest-patch check: the image images-build just made, unless CI passes a digest.
BUILT_INFRA_IMAGE ?= polycloud-infra:local
BUILT_GO_IMAGE ?= polycloud-go:local

CHARSET_IN := $(value INFRA_IMAGE)
INFRA_IMAGE_LEFT := $(CS_REF)
ifneq ($(words $(value INFRA_IMAGE))$(INFRA_IMAGE_LEFT),1)
$(error INFRA_IMAGE may use only a-z, 0-9 and . / : @ _ -)
endif
CHARSET_IN := $(value GO_IMAGE)
GO_IMAGE_LEFT := $(CS_REF)
ifneq ($(words $(value GO_IMAGE))$(GO_IMAGE_LEFT),1)
$(error GO_IMAGE may use only a-z, 0-9 and . / : @ _ -)
endif
CHARSET_IN := $(value BUILT_INFRA_IMAGE)
BUILT_INFRA_IMAGE_LEFT := $(CS_REF)
ifneq ($(words $(value BUILT_INFRA_IMAGE))$(BUILT_INFRA_IMAGE_LEFT),1)
$(error BUILT_INFRA_IMAGE may use only a-z, 0-9 and . / : @ _ -)
endif
CHARSET_IN := $(value BUILT_GO_IMAGE)
BUILT_GO_IMAGE_LEFT := $(CS_REF)
ifneq ($(words $(value BUILT_GO_IMAGE))$(BUILT_GO_IMAGE_LEFT),1)
$(error BUILT_GO_IMAGE may use only a-z, 0-9 and . / : @ _ -)
endif

FIXTURES := unpinned-base loose-grammar unpinned-package unpinned-tool unpinned-download networked-install young-pin bad-checksum
FIXTURE ?=
ifneq ($(strip $(value FIXTURE)),)
ifneq ($(words $(value FIXTURE))$(filter-out $(FIXTURES),$(value FIXTURE)),1)
$(error FIXTURE must be one of: $(FIXTURES))
endif
endif
ifneq ($(filter images-build-fixture,$(MAKECMDGOALS)),)
ifeq ($(strip $(value FIXTURE)),)
$(error images-build-fixture needs FIXTURE, one of: $(FIXTURES))
endif
endif

DEV_IMAGE ?= infra
ifneq ($(words $(value DEV_IMAGE))$(filter-out infra go,$(value DEV_IMAGE)),1)
$(error DEV_IMAGE must be infra or go)
endif
DEV_CPUS ?= 4
ifneq ($(words $(value DEV_CPUS))$(filter-out 2 4 6,$(value DEV_CPUS)),1)
$(error DEV_CPUS must be 2, 4 or 6)
endif
DEV_MEMORY ?= 3G
ifneq ($(words $(value DEV_MEMORY))$(filter-out 2G 3G 4G 6G,$(value DEV_MEMORY)),1)
$(error DEV_MEMORY must be 2G, 3G, 4G or 6G)
endif
PAUSE ?= yes
ifneq ($(words $(value PAUSE))$(filter-out yes no,$(value PAUSE)),1)
$(error PAUSE must be yes or no)
endif

# Pinned helper images.
# docker.io/library/debian:trixie-20261123-slim released 2026-11-23
PIN_GATE_IMAGE := docker.io/library/debian@sha256:8aa5a7bf5a1955bddbe7d74fcdd0b91ab30e74362a8b73af672b0481b35b44a0
# docker.io/curlimages/curl:8.23.0 released 2026-10-28
CURL_IMAGE := docker.io/curlimages/curl@sha256:3fb7e13e5d179a845c97d78204f3f1064d1907037f26a3ebf91710571151fd93
# ghcr.io/sigstore/cosign/cosign:v3.1.6 released 2026-11-25
COSIGN_IMAGE := ghcr.io/sigstore/cosign/cosign@sha256:7d08ec40d6f6fd9ced81a498c367ee6d4dd90d73218f58a791f78661bdbef769
POLYCLOUD_REPOSITORY := andreibadescu/polycloud

# Shared run flags, for this fragment, terraform.mk and later fragments. Each call adds --cpus and --memory, and
# --network none wherever no download is needed.
RO_RUN := --rm --user 10001:10001 --volume $(ROOT):/work:ro --workdir /work
GATE_RUN := --rm --network none --user 65534:65534 --cpus 1 --memory 512M --volume $(ROOT):/work:ro --workdir /work
ifeq ($(CONTAINER_CLI),docker)
ARCH_FLAG.arm64 := --platform linux/arm64
ARCH_FLAG.amd64 := --platform linux/amd64
BUILD_RESOURCES :=
else
ARCH_FLAG.arm64 := --arch arm64
ARCH_FLAG.amd64 := --arch amd64
BUILD_RESOURCES := --cpus 4 --memory 8G
endif
BUILD_ARCH_FLAGS := $(foreach a,$(ARCHS),$(ARCH_FLAG.$(a)))

# images-public and images-verify read the registry anonymously, so they have the default network and nothing from
# the host but the worktree (curl) or nothing at all (cosign). PAUSE=yes gives check-public.sh a terminal to wait on.
PUBLIC_RUN := --rm --user 65534:65534 --cpus 1 --memory 256M --volume $(ROOT):/work:ro --workdir /work
PAUSE_FLAGS := $(if $(filter yes,$(PAUSE)),--interactive --tty,)
COSIGN_RUN := --rm --user 65532:65532 --cpus 1 --memory 512M
SIGNER_IDENTITY := https://github.com/$(POLYCLOUD_REPOSITORY)/.github/workflows/images.yml@refs/heads/main
SIGNER_FLAGS := --certificate-identity $(SIGNER_IDENTITY) --certificate-oidc-issuer https://token.actions.githubusercontent.com

DEV_IMAGE_REF := $(if $(filter go,$(DEV_IMAGE)),$(GO_IMAGE),$(INFRA_IMAGE))

HELP.images-build := Gate, then build the images in IMAGE (all, infra or go) for ARCHS, cold, on a new builder
HELP.images-builder-stop := Stop the image builder, after a failed or interrupted build or after images-build-fixture
HELP.images-test := Test the built images: tool versions, user, caches and the package manifest
HELP.images-manifest-patch := Print a git patch that rewrites the package manifests from the built images (make -s)
HELP.images-pin-test := Run the pin gate on both images and on every fixture, each with its expected result
HELP.images-build-fixture := Gate, then build containers/testdata/FIXTURE; every fixture fails on purpose
HELP.dev-up := Start this worktree's dev container: worktree read-only, never any network
HELP.dev-shell := Open bash in this worktree's dev container
HELP.dev-down := Delete this worktree's dev container; its cache volume stays
HELP.dev-clean := Delete this worktree's containers and volumes, for when the worktree is removed
HELP.images-public := Check both published digests pull anonymously; if one is private, show the settings step and wait
HELP.images-verify := Verify the signature, provenance and SBOMs of both published digests with cosign

.PHONY: images-build images-builder-stop images-test images-manifest-patch images-pin-test images-build-fixture
.PHONY: dev-up dev-shell dev-down dev-clean images-public images-verify
.PHONY: images-gate.infra images-gate.go images-builder-reset images-build.infra images-build.go
.PHONY: images-test.infra.arm64 images-test.infra.amd64 images-test.go.arm64 images-test.go.amd64
.PHONY: images-manifest-patch.infra.arm64 images-manifest-patch.infra.amd64
.PHONY: images-manifest-patch.go.arm64 images-manifest-patch.go.amd64

# The gate runs for every selected image before the builder starts, so a gate failure never starts it.
images-gate.infra:
	$(CONTAINER_CLI) run $(GATE_RUN) $(PIN_GATE_IMAGE) sh containers/scripts/pin-gate.sh infra/Containerfile pins.yaml /work/contracts/pin-exceptions.yaml

images-gate.go:
	$(CONTAINER_CLI) run $(GATE_RUN) $(PIN_GATE_IMAGE) sh containers/scripts/pin-gate.sh go/Containerfile pins.yaml /work/contracts/pin-exceptions.yaml

# On the Mac every build starts on a new, empty builder of the planned size. Every build line passes the same
# --cpus and --memory, because a build with other values would recreate the builder at those.
images-builder-reset: $(addprefix images-gate.,$(IMAGE_LIST))
ifeq ($(CONTAINER_CLI),container)
	-$(CONTAINER_CLI) builder stop
	-$(CONTAINER_CLI) builder delete
	$(CONTAINER_CLI) builder start --cpus 4 --memory 8G
endif
	@:

images-build.infra: images-builder-reset
	$(CONTAINER_CLI) build --no-cache $(BUILD_RESOURCES) $(BUILD_ARCH_FLAGS) --file $(ROOT)/containers/infra/Containerfile --tag polycloud-infra:local $(ROOT)/containers

images-build.go: images-builder-reset
	$(CONTAINER_CLI) build --no-cache $(BUILD_RESOURCES) $(BUILD_ARCH_FLAGS) --file $(ROOT)/containers/go/Containerfile --tag polycloud-go:local $(ROOT)/containers

images-build: $(addprefix images-build.,$(IMAGE_LIST))
ifeq ($(CONTAINER_CLI),container)
	$(CONTAINER_CLI) builder stop
endif
	@:

images-builder-stop:
ifeq ($(CONTAINER_CLI),container)
	-$(CONTAINER_CLI) builder stop
endif
	@:

images-test: $(foreach i,$(IMAGE_LIST),$(foreach a,$(ARCHS),images-test.$(i).$(a)))
	@:

images-test.infra.arm64:
	$(CONTAINER_CLI) run $(RO_RUN) --network none --cpus 2 --memory 2G $(ARCH_FLAG.arm64) $(BUILT_INFRA_IMAGE) sh containers/infra/tests/run.sh arm64

images-test.infra.amd64:
	$(CONTAINER_CLI) run $(RO_RUN) --network none --cpus 2 --memory 2G $(ARCH_FLAG.amd64) $(BUILT_INFRA_IMAGE) sh containers/infra/tests/run.sh amd64

images-test.go.arm64:
	$(CONTAINER_CLI) run $(RO_RUN) --network none --cpus 2 --memory 2G $(ARCH_FLAG.arm64) $(BUILT_GO_IMAGE) sh containers/go/tests/run.sh arm64

images-test.go.amd64:
	$(CONTAINER_CLI) run $(RO_RUN) --network none --cpus 2 --memory 2G $(ARCH_FLAG.amd64) $(BUILT_GO_IMAGE) sh containers/go/tests/run.sh amd64

# The patch may change only containers/*/packages-*.txt (plan 3.9). No $(info), so make -s prints the patch alone.
images-manifest-patch: $(foreach i,$(IMAGE_LIST),$(foreach a,$(ARCHS),images-manifest-patch.$(i).$(a)))
	@:

images-manifest-patch.infra.arm64:
	$(CONTAINER_CLI) run $(RO_RUN) --network none --cpus 2 --memory 2G $(ARCH_FLAG.arm64) $(BUILT_INFRA_IMAGE) sh containers/scripts/patch.sh sh containers/infra/tests/run.sh --write-manifest arm64

images-manifest-patch.infra.amd64:
	$(CONTAINER_CLI) run $(RO_RUN) --network none --cpus 2 --memory 2G $(ARCH_FLAG.amd64) $(BUILT_INFRA_IMAGE) sh containers/scripts/patch.sh sh containers/infra/tests/run.sh --write-manifest amd64

images-manifest-patch.go.arm64:
	$(CONTAINER_CLI) run $(RO_RUN) --network none --cpus 2 --memory 2G $(ARCH_FLAG.arm64) $(BUILT_GO_IMAGE) sh containers/scripts/patch.sh sh containers/go/tests/run.sh --write-manifest arm64

images-manifest-patch.go.amd64:
	$(CONTAINER_CLI) run $(RO_RUN) --network none --cpus 2 --memory 2G $(ARCH_FLAG.amd64) $(BUILT_GO_IMAGE) sh containers/scripts/patch.sh sh containers/go/tests/run.sh --write-manifest amd64

# Each fixture's expected rule, violations and exception lines are fixed here (plan 3.5), so a change to the gate
# that loosens any case fails.
images-pin-test:
	$(CONTAINER_CLI) run $(GATE_RUN) $(PIN_GATE_IMAGE) sh containers/scripts/pin-gate.sh infra/Containerfile pins.yaml /work/contracts/pin-exceptions.yaml
	$(CONTAINER_CLI) run $(GATE_RUN) $(PIN_GATE_IMAGE) sh containers/scripts/pin-gate.sh go/Containerfile pins.yaml /work/contracts/pin-exceptions.yaml
	$(CONTAINER_CLI) run $(GATE_RUN) $(PIN_GATE_IMAGE) sh containers/scripts/pin-gate.sh --expect from-digest 1 0 testdata/unpinned-base/Containerfile testdata/unpinned-base/pins.yaml /work/containers/testdata/unpinned-base/pin-exceptions.yaml
	$(CONTAINER_CLI) run $(GATE_RUN) $(PIN_GATE_IMAGE) sh containers/scripts/pin-gate.sh --expect grammar 18 0 testdata/loose-grammar/Containerfile testdata/loose-grammar/pins.yaml /work/containers/testdata/loose-grammar/pin-exceptions.yaml
	$(CONTAINER_CLI) run $(GATE_RUN) $(PIN_GATE_IMAGE) sh containers/scripts/pin-gate.sh --expect apt-version 2 0 testdata/unpinned-package/Containerfile testdata/unpinned-package/pins.yaml /work/containers/testdata/unpinned-package/pin-exceptions.yaml
	$(CONTAINER_CLI) run $(GATE_RUN) $(PIN_GATE_IMAGE) sh containers/scripts/pin-gate.sh --expect tool-pin 1 0 testdata/unpinned-tool/Containerfile testdata/unpinned-tool/pins.yaml /work/containers/testdata/unpinned-tool/pin-exceptions.yaml
	$(CONTAINER_CLI) run $(GATE_RUN) $(PIN_GATE_IMAGE) sh containers/scripts/pin-gate.sh --expect raw-download 1 0 testdata/unpinned-download/Containerfile testdata/unpinned-download/pins.yaml /work/containers/testdata/unpinned-download/pin-exceptions.yaml
	$(CONTAINER_CLI) run $(GATE_RUN) $(PIN_GATE_IMAGE) sh containers/scripts/pin-gate.sh --expect network-run 7 0 testdata/networked-install/Containerfile testdata/networked-install/pins.yaml /work/containers/testdata/networked-install/pin-exceptions.yaml
	$(CONTAINER_CLI) run $(GATE_RUN) $(PIN_GATE_IMAGE) sh containers/scripts/pin-gate.sh --expect age 5 0 testdata/young-pin/Containerfile testdata/young-pin/pins.yaml /work/containers/testdata/young-pin/no-such-file.yaml
	$(CONTAINER_CLI) run $(GATE_RUN) $(PIN_GATE_IMAGE) sh containers/scripts/pin-gate.sh --expect age 3 2 testdata/young-pin/Containerfile testdata/young-pin/pins.yaml /work/containers/testdata/young-pin/pin-exceptions.yaml
	$(CONTAINER_CLI) run $(GATE_RUN) $(PIN_GATE_IMAGE) sh containers/scripts/pin-gate.sh testdata/bad-checksum/Containerfile testdata/bad-checksum/pins.yaml /work/containers/testdata/bad-checksum/pin-exceptions.yaml
	$(CONTAINER_CLI) run $(GATE_RUN) $(PIN_GATE_IMAGE) sh containers/scripts/pin-gate.sh testdata/bad-checksum/Containerfile testdata/bad-checksum/pins.yaml /work/containers/testdata/pin-exceptions-empty-list.yaml
	$(CONTAINER_CLI) run $(GATE_RUN) $(PIN_GATE_IMAGE) sh containers/scripts/pin-gate.sh testdata/bad-checksum/Containerfile testdata/bad-checksum/pins.yaml /work/containers/testdata/pin-exceptions-empty-key.yaml

# Seven fixtures stop at the gate. bad-checksum passes it and fails in its build, which passes no --cpus or
# --memory, so it runs on a builder at the defaults; follow it with make images-builder-stop.
images-build-fixture:
	$(CONTAINER_CLI) run $(GATE_RUN) $(PIN_GATE_IMAGE) sh containers/scripts/pin-gate.sh testdata/$(FIXTURE)/Containerfile testdata/$(FIXTURE)/pins.yaml /work/containers/testdata/$(FIXTURE)/pin-exceptions.yaml
	$(CONTAINER_CLI) build --no-cache $(BUILD_ARCH_FLAGS) --file $(ROOT)/containers/testdata/$(FIXTURE)/Containerfile --tag polycloud-fixture:local $(ROOT)/containers

# The dev container gets the worktree read-only, its own cache volume, CPU and memory limits, no ports, no
# environment from the host and never a network: nothing changes its --network none (owner decision 2.12). A later
# package downloads dependencies in its own one-shot target, as terraform-init does. cache-init gives the fresh
# volume's directories to uid 10001.
dev-up:
	-$(CONTAINER_CLI) rm --force polycloud-$(ID)
	-$(CONTAINER_CLI) rm --force polycloud-$(ID)-cache-dev
	$(CONTAINER_CLI) run --rm --name polycloud-$(ID)-cache-dev --network none --user 0:0 --cpus 1 --memory 256M --volume polycloud-$(ID)-dev:/cache $(DEV_IMAGE_REF) /usr/local/libexec/polycloud/cache-init
	$(CONTAINER_CLI) run --detach --name polycloud-$(ID) --cpus $(DEV_CPUS) --memory $(DEV_MEMORY) --user 10001:10001 --volume $(ROOT):/work:ro --volume polycloud-$(ID)-dev:/cache --workdir /work --network none $(DEV_IMAGE_REF) sleep infinity

dev-shell:
	$(CONTAINER_CLI) exec --interactive --tty polycloud-$(ID) bash

dev-down:
	-$(CONTAINER_CLI) rm --force polycloud-$(ID)

dev-clean:
	-$(CONTAINER_CLI) rm --force polycloud-$(ID)
	-$(CONTAINER_CLI) rm --force polycloud-$(ID)-cache-dev
	-$(CONTAINER_CLI) rm --force polycloud-$(ID)-cache-tf
	-$(CONTAINER_CLI) rm --force polycloud-$(ID)-tf-init
	-$(CONTAINER_CLI) rm --force polycloud-$(ID)-tf-validate
	-$(CONTAINER_CLI) rm --force polycloud-$(ID)-tf-test
	-$(CONTAINER_CLI) volume delete polycloud-$(ID)-dev
	-$(CONTAINER_CLI) volume delete polycloud-$(ID)-tf

# Before a lock update is committed (plan 3.10): first an anonymous check of each digest, which pauses with the
# package-settings step while a package is private, then a real anonymous pull of the Mac's architecture.
images-public:
	$(CONTAINER_CLI) run $(PUBLIC_RUN) $(PAUSE_FLAGS) --entrypoint /bin/sh $(CURL_IMAGE) containers/scripts/check-public.sh $(POLYCLOUD_INFRA_IMAGE) $(POLYCLOUD_GO_IMAGE)
ifeq ($(CONTAINER_CLI),container)
	$(CONTAINER_CLI) image pull --arch arm64 $(POLYCLOUD_INFRA_IMAGE)
	$(CONTAINER_CLI) image pull --arch arm64 $(POLYCLOUD_GO_IMAGE)
endif
	@:

# Then the signature, the SLSA provenance and the SPDX 2.3 SBOMs of each index, signed by images.yml on main.
images-verify:
	$(CONTAINER_CLI) run $(COSIGN_RUN) $(COSIGN_IMAGE) verify $(SIGNER_FLAGS) $(POLYCLOUD_INFRA_IMAGE)
	$(CONTAINER_CLI) run $(COSIGN_RUN) $(COSIGN_IMAGE) verify-attestation --type slsaprovenance1 $(SIGNER_FLAGS) $(POLYCLOUD_INFRA_IMAGE)
	$(CONTAINER_CLI) run $(COSIGN_RUN) $(COSIGN_IMAGE) verify-attestation --type https://spdx.dev/Document/v2.3 $(SIGNER_FLAGS) $(POLYCLOUD_INFRA_IMAGE)
	$(CONTAINER_CLI) run $(COSIGN_RUN) $(COSIGN_IMAGE) verify $(SIGNER_FLAGS) $(POLYCLOUD_GO_IMAGE)
	$(CONTAINER_CLI) run $(COSIGN_RUN) $(COSIGN_IMAGE) verify-attestation --type slsaprovenance1 $(SIGNER_FLAGS) $(POLYCLOUD_GO_IMAGE)
	$(CONTAINER_CLI) run $(COSIGN_RUN) $(COSIGN_IMAGE) verify-attestation --type https://spdx.dev/Document/v2.3 $(SIGNER_FLAGS) $(POLYCLOUD_GO_IMAGE)
