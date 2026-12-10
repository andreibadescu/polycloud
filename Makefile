# Polycloud entry points. Run `make help` to list the documented targets.
#
# Fragments: each package adds its own make/<area>.mk. This Makefile includes every one, in sorted order, so a new
# fragment needs no change here, and a missing make/ directory is fine. A fragment:
# 1. documents each user-facing target with HELP.<target> := <one line>. make help lists exactly the documented
#    targets, and internal targets stay hidden;
# 2. puts its targets in .PHONY, builds paths from $(ROOT), and may use $(CONTAINER_CLI), which is container on the
#    Mac and docker only on GitHub's runners;
# 3. never redefines help, lint, ROOT, CONTAINER_CLI, .DEFAULT_GOAL or another package's HELP.*;
# 4. works with GNU Make 3.81 (macOS's /usr/bin/make) and 4.3 (the CI runner);
# 5. follows the host-tool rule, the lexical rules and the built-in rule limits below.
#
# Host tools: targets call only git and signing, make, the Apple container CLI, colima with the Docker CLI, kind and
# talosctl (design 2.1). A recipe line only calls $(info), runs $(CONTAINER_CLI) with any subcommand (such as run,
# build, exec, delete, volume or image), or is @: (a shell built-in). A subcommand that writes to the host outside the
# named volumes (for example cp, build --output or image save --output) is reviewed like a mount, and writes only to a
# path the package owns. No recipe puts a file name, or any other string taken from the repository, on the host
# command line: recipes pass fixed paths and let the container list the files. There is no shell function in either
# form, and no recipe uses $(MAKE), ${MAKE} or the + prefix, so make -n stays a dry run that executes nothing.
#
# Lexical rules: comments are whole lines whose first character is #, and # appears nowhere else. There is no
# define, and no line ends with a backslash.
#
# Built-in rules: the suffix rules, the RCS and SCCS rules and %.out are cancelled below, and every makefile read gets
# an explicit rule with an empty recipe, so makefiles are never remade. A fragment never adds a rule for a makefile,
# never re-enables a cancelled rule, and gives every file target of its own an explicit rule.
#
# Image pins: the comment line directly above each image reference gives its tag and release date. pin-check reads
# that line, so keep its form.
#
# The repository path must not contain spaces, because make can't handle them.

SHELL := /bin/sh
.SUFFIXES:
%:: %,v
%:: RCS/%,v
%:: RCS/%
%:: s.%
%:: SCCS/s.%
%.out: %

.DEFAULT_GOAL := help

ROOT := $(patsubst %/,%,$(dir $(abspath $(lastword $(MAKEFILE_LIST)))))

CONTAINER_CLI ?= container
ifneq ($(CONTAINER_CLI),container)
ifneq ($(CONTAINER_CLI),docker)
$(error CONTAINER_CLI must be exactly container or docker, not "$(CONTAINER_CLI)")
endif
endif
ifeq ($(CONTAINER_CLI),docker)
ifneq ($(GITHUB_ACTIONS),true)
$(error CONTAINER_CLI=docker is for CI only, on GitHub's runners where GITHUB_ACTIONS=true. On the Mac, use the Apple container CLI: Docker on colima shares one VM that mounts the home directory by default)
endif
endif

MAKE_FRAGMENTS := $(sort $(wildcard $(ROOT)/make/*.mk))
ifneq ($(MAKE_FRAGMENTS),)
include $(MAKE_FRAGMENTS)
endif
$(MAKEFILE_LIST): ;

EMPTY :=
TAB := $(EMPTY)	$(EMPTY)

HELP.help := List the documented targets
HELP.lint := Lint every YAML file and every workflow, in containers

# docker.io/rhysd/actionlint:1.7.12 released 2026-03-30
ACTIONLINT_IMAGE := docker.io/rhysd/actionlint@sha256:b1934ee5f1c509618f2508e6eb47ee0d3520686341fec936f3b79331f9315667
# docker.io/pipelinecomponents/yamllint:0.35.31 released 2026-11-29
YAMLLINT_IMAGE := docker.io/pipelinecomponents/yamllint@sha256:644191058411517e83dc0618c734a668dda774e1e4f9bc08e46a8893743910b1
LINT_RUN_FLAGS := --rm --network none --user 65534:65534 --cpus 2 --memory 1G --volume $(ROOT):/work:ro --workdir /work

.PHONY: help lint

help:
	$(info Targets:)
	$(foreach t,$(sort $(patsubst HELP.%,%,$(filter HELP.%,$(.VARIABLES)))),$(info $(t)$(TAB)$(HELP.$(t))))
	@:

lint:
	$(CONTAINER_CLI) run $(LINT_RUN_FLAGS) --entrypoint /app/bin/yamllint $(YAMLLINT_IMAGE) --strict --format parsable --config-file .yamllint.yaml .
	$(CONTAINER_CLI) run $(LINT_RUN_FLAGS) $(ACTIONLINT_IMAGE) -config-file .github/actionlint.yaml
