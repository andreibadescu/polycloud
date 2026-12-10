#!/bin/sh
# check.sh <check | evidence>
#
# Runs the address plan checker in the go image, as uid 10001, with no network and the worktree read-only at /work
# (address-plan plan 3.5). Nothing is written under /work: test binaries and go run output go to /tmp, and the
# build cache to the image's own /cache/go/build.
#
# - check: gofmt must list nothing, then go vet, go test and the checker on contracts/sites.yaml.
# - evidence: go test -v, which prints every test, subtest and fixture with its findings, then the checker's -list
#   of every exclusion and address value.
set -eu

[ $# -eq 1 ] || { echo "usage: check.sh <check|evidence>" >&2; exit 2; }

cd /work/tools/address-plan-check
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
    go run ./cmd/address-plan-check /work/contracts/sites.yaml
    ;;
  evidence)
    go test -count=1 -v ./...
    go run ./cmd/address-plan-check -list /work/contracts/sites.yaml
    ;;
  *)
    echo "usage: check.sh <check|evidence>" >&2
    exit 2
    ;;
esac
