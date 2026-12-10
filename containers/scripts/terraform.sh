#!/bin/sh
# terraform.sh <fmt-check | fmt-patch | lock-patch | init | validate | test>
#
# Runs Terraform on every module in the worktree, in the infra image (dev-images plan 3.8). A module is a directory
# that holds a *.tf file, outside .terraform/, testdata/, .work/ and build/, in sorted order. The worktree is
# read-only, so each module's data directory is under /cache/terraform/data (or /tmp for lock-patch), never in the
# module.
#
# - fmt-check: terraform fmt -check -diff on each module and its tests/ directory; fails if any differ.
# - fmt-patch, lock-patch: through patch.sh, terraform fmt, or init and providers lock for the three platforms, on a
#   copy; prints a patch on stdout.
# - init: empties each module's data directory, then init without a backend against the committed lock file.
# - validate, test: offline, against what init installed.
set -eu

data_root=/cache/terraform/data

modules() {
  find . \( -name .git -o -name .terraform -o -name testdata -o -name .work -o -path ./build \) -prune \
    -o -type f -name '*.tf' -print | sed -e 's|^\./||' -e 's|/[^/]*$||' | LC_ALL=C sort -u
}

data_dir() {
  echo "$1/$(echo "$2" | tr / _)"
}

has_providers() {
  grep -qs required_providers "$1"/*.tf
}

[ $# -eq 1 ] || { echo "usage: terraform.sh <fmt-check|fmt-patch|lock-patch|init|validate|test>" >&2; exit 2; }

case $1 in
  fmt-check)
    status=0
    for m in $(modules); do
      for dir in "$m" "$m/tests"; do
        [ -d "$dir" ] || continue
        terraform fmt -check -diff "$dir" || { echo "terraform.sh: $dir is not formatted" >&2; status=1; }
      done
    done
    exit $status
    ;;
  fmt-patch)
    exec sh /work/containers/scripts/patch.sh sh /work/containers/scripts/terraform.sh fmt-write
    ;;
  fmt-write)
    for m in $(modules); do
      for dir in "$m" "$m/tests"; do
        [ -d "$dir" ] || continue
        terraform fmt "$dir"
      done
    done
    ;;
  lock-patch)
    exec sh /work/containers/scripts/patch.sh sh /work/containers/scripts/terraform.sh lock-write
    ;;
  lock-write)
    for m in $(modules); do
      has_providers "$m" || continue
      d=$(data_dir /tmp/terraform-data "$m")
      rm -rf "$d"
      TF_DATA_DIR=$d terraform -chdir="$m" init -backend=false -input=false
      TF_DATA_DIR=$d terraform -chdir="$m" providers lock \
        -platform=darwin_arm64 -platform=linux_arm64 -platform=linux_amd64
    done
    ;;
  init)
    # A data directory may hold what an offline validate or test wrote, such as a planted backend that init would
    # contact, so every init starts from an empty one. The owner's permissions are restored first, and init runs only
    # once every data directory is gone; otherwise this stops before any init.
    chmod -R u+rwX "$data_root" || true
    for m in $(modules); do
      d=$(data_dir "$data_root" "$m")
      rm -rf "$d" 2> /dev/null || true
      if [ -e "$d" ]; then
        echo "terraform.sh: could not empty the data directory $d; stopping before any init" >&2
        exit 1
      fi
    done
    # Terraform's own errors don't name the module, so each failure names it before stopping.
    for m in $(modules); do
      TF_DATA_DIR=$(data_dir "$data_root" "$m") terraform -chdir="$m" init -backend=false -lockfile=readonly -input=false || {
        echo "terraform.sh: init failed in $m (-lockfile=readonly: is its .terraform.lock.hcl committed and complete?)" >&2
        exit 1
      }
    done
    ;;
  validate)
    for m in $(modules); do
      TF_DATA_DIR=$(data_dir "$data_root" "$m") terraform -chdir="$m" validate || {
        echo "terraform.sh: validate failed in $m" >&2
        exit 1
      }
    done
    ;;
  test)
    for m in $(modules); do
      ls "$m"/tests/*.tftest.hcl > /dev/null 2>&1 || continue
      TF_DATA_DIR=$(data_dir "$data_root" "$m") terraform -chdir="$m" test || {
        echo "terraform.sh: test failed in $m" >&2
        exit 1
      }
    done
    ;;
  *)
    echo "usage: terraform.sh <fmt-check|fmt-patch|lock-patch|init|validate|test>" >&2
    exit 2
    ;;
esac
