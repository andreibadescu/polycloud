# Terraform in the infra image (dev-images plan 3.8): fmt, init without a backend, validate and test with mocked
# providers, with no credentials and no state. containers.mk, read before this file, gives RO_RUN, INFRA_IMAGE and
# ID.
#
# init is the only step with the network: Terraform downloads providers into this worktree's volume and checks them
# against each module's committed lock file. validate and test run offline. Each init starts from empty data
# directories, so nothing an offline run wrote can steer it. Terraform targets in one worktree run one at a time,
# since terraform-init deletes all four containers that mount the volume.

HELP.terraform-fmt := Check the formatting of every Terraform module, in the infra image
HELP.terraform-fmt-patch := Print a git patch that formats every Terraform module (make -s)
HELP.terraform-lock-patch := Print a git patch that writes each module's lock file for the three platforms (make -s)
HELP.terraform-init := Initialise every module without a backend, against its committed lock file
HELP.terraform-validate := Validate every module, offline
HELP.terraform-test := Run every module's tests offline, with mocked providers
HELP.terraform-check := terraform-fmt, terraform-validate and terraform-test, as CI runs them

.PHONY: terraform-fmt terraform-fmt-patch terraform-lock-patch terraform-init terraform-validate terraform-test
.PHONY: terraform-check

terraform-fmt:
	$(CONTAINER_CLI) run $(RO_RUN) --network none --cpus 2 --memory 1G $(INFRA_IMAGE) sh containers/scripts/terraform.sh fmt-check

terraform-fmt-patch:
	$(CONTAINER_CLI) run $(RO_RUN) --network none --cpus 2 --memory 1G $(INFRA_IMAGE) sh containers/scripts/terraform.sh fmt-patch

terraform-lock-patch:
	$(CONTAINER_CLI) run $(RO_RUN) --cpus 2 --memory 3G $(INFRA_IMAGE) sh containers/scripts/terraform.sh lock-patch

terraform-init:
	-$(CONTAINER_CLI) rm --force polycloud-$(ID)-cache-tf
	-$(CONTAINER_CLI) rm --force polycloud-$(ID)-tf-init
	-$(CONTAINER_CLI) rm --force polycloud-$(ID)-tf-validate
	-$(CONTAINER_CLI) rm --force polycloud-$(ID)-tf-test
	$(CONTAINER_CLI) run --rm --name polycloud-$(ID)-cache-tf --network none --user 0:0 --cpus 1 --memory 256M --volume polycloud-$(ID)-tf:/cache $(INFRA_IMAGE) /usr/local/libexec/polycloud/cache-init
	$(CONTAINER_CLI) run $(RO_RUN) --name polycloud-$(ID)-tf-init --cpus 2 --memory 3G --volume polycloud-$(ID)-tf:/cache $(INFRA_IMAGE) sh containers/scripts/terraform.sh init

terraform-validate: terraform-init
	-$(CONTAINER_CLI) rm --force polycloud-$(ID)-tf-validate
	$(CONTAINER_CLI) run $(RO_RUN) --name polycloud-$(ID)-tf-validate --network none --cpus 2 --memory 3G --volume polycloud-$(ID)-tf:/cache $(INFRA_IMAGE) sh containers/scripts/terraform.sh validate

terraform-test: terraform-init
	-$(CONTAINER_CLI) rm --force polycloud-$(ID)-tf-test
	$(CONTAINER_CLI) run $(RO_RUN) --name polycloud-$(ID)-tf-test --network none --cpus 2 --memory 3G --volume polycloud-$(ID)-tf:/cache $(INFRA_IMAGE) sh containers/scripts/terraform.sh test

terraform-check: terraform-fmt terraform-validate terraform-test
	@:
