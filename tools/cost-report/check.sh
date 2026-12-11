#!/bin/sh
# check.sh <check | evidence>
#
# Runs the cost report's checks in the go image, as uid 10001, with no network and the worktree read-only at /work
# (cost-report plan 3.18). Nothing is written under /work: test binaries go to /tmp, and the build cache to the
# image's own /cache/go/build.
#
# - check: gofmt must list nothing, then go vet and go test, then the command built for linux on amd64 and arm64
#   (CON-1), into /tmp.
# - evidence: go test -v, which prints every test and subtest with its result.
set -eu

[ $# -eq 1 ] || { echo "usage: check.sh <check|evidence>" >&2; exit 2; }

cd /work/tools/cost-report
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
    CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -o /tmp/cost-report-amd64 ./cmd/cost-report
    CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -o /tmp/cost-report-arm64 ./cmd/cost-report
    ;;
  evidence)
    go test -count=1 -v ./...
    ;;
  *)
    echo "usage: check.sh <check|evidence>" >&2
    exit 2
    ;;
esac
