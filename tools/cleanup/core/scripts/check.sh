#!/bin/sh
# check.sh <check | evidence>
#
# Runs the cleanup core's checks in the go image, as uid 10001, with no network and the worktree read-only at /work
# (docs/plans/cleanup-core.md 3.16). Nothing is written under /work: test binaries and builds go to temporary
# directories, and the build cache to the image's own /cache/go/build.
#
# - check: gofmt must list nothing (it walks testdata/ too), then go vet (the fake adapter by name) and go test.
# - evidence: go test -v, which prints every test and subtest with its result.
set -eu

[ $# -eq 1 ] || { echo "usage: check.sh <check|evidence>" >&2; exit 2; }

cd /work/tools/cleanup/core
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
    # ./... skips testdata/, so the fake adapter is vetted by name. Never conditional: a deleted fake adapter fails.
    go vet ./testdata/fakeadapter
    go test -count=1 ./...
    ;;
  evidence)
    go test -count=1 -v ./...
    ;;
  *)
    echo "usage: check.sh <check|evidence>" >&2
    exit 2
    ;;
esac
