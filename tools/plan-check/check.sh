#!/bin/sh
# check.sh <check | evidence>
#
# Runs plan-check's tests and its checks of the repository in the go image, as uid 10001, with no network and the
# worktree read-only at /work (plan-check plan 3.14). Nothing is written under /work: test binaries and go run output
# go to /tmp, and the build cache to the image's own /cache/go/build.
#
# - check: gofmt must list nothing, then go vet, go test, plan-check -examples on contracts/tag-examples.yaml, and
#   plan-check -preinit on the lock and configuration files under infra/, so every push that touches infra/ checks them.
# - evidence: go test -v, which prints every test and subtest, then the same -examples and -preinit runs.
set -eu

[ $# -eq 1 ] || { echo "usage: check.sh <check|evidence>" >&2; exit 2; }

cd /work/tools/plan-check
# No module download, ever: an accidental dependency fails at once instead of trying the network.
export GOPROXY=off
export GOWORK=off
export GOFLAGS='-mod=readonly -buildvcs=false'

case $1 in
  check)
    unformatted=$(gofmt -l .)
    if [ -n "$unformatted" ]; then
      echo "check.sh: gofmt would change these files:" >&2
      echo "$unformatted" >&2
      exit 1
    fi
    go vet ./...
    go test -count=1 ./...
    go run ./cmd/plan-check -repo /work -examples
    go run ./cmd/plan-check -repo /work -preinit
    ;;
  evidence)
    go test -count=1 -v ./...
    go run ./cmd/plan-check -repo /work -examples
    go run ./cmd/plan-check -repo /work -preinit
    ;;
  *)
    echo "usage: check.sh <check|evidence>" >&2
    exit 2
    ;;
esac
