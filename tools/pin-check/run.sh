#!/bin/sh
# pin-check's container entry point (pin-check plan 3.14), run by make in the go image with the worktree read-only:
#
#   sh tools/pin-check/run.sh test|live
#
# test: gofmt, go vet and the unit tests, then pin-check built and run on every fixture with its recorded release
# data and expected lines, then two exit-status controls. It runs with --network none.
#
# live: only builds pin-check and runs it on the repository with live release data. It is make pin-check's one
# networked run, so no test code runs here: tests aren't behind pin-check's egress guard.
#
# pin-check has no dependencies, so it builds with GOPROXY=off and nothing is downloaded. Every go command runs
# without PIN_CHECK_GITHUB_TOKEN, so only the pin-check binary could ever see it. Nothing here prints the
# environment.
set -eu

usage() {
  echo "usage: sh tools/pin-check/run.sh test|live" >&2
  exit 2
}
[ $# -eq 1 ] || usage
case $1 in
  test | live) ;;
  *) usage ;;
esac

cd /work/tools/pin-check
if grep -E -q '^[[:space:]]*(require|replace|tool)([[:space:]]|[(]|$)' go.mod; then
  echo "run.sh: go.mod has a require, replace or tool line, and pin-check must have no dependencies" >&2
  exit 2
fi
export GOPROXY=off GOWORK=off GOTOOLCHAIN=local GOCACHE=/tmp/go-build GOMODCACHE=/tmp/go-mod
export GOFLAGS='-buildvcs=false -mod=readonly'

if [ "$1" = live ]; then
  env -u PIN_CHECK_GITHUB_TOKEN go build -o /tmp/pin-check ./cmd/pin-check
  exec /tmp/pin-check -root /work
fi

unformatted=$(env -u PIN_CHECK_GITHUB_TOKEN gofmt -l .)
if [ -n "$unformatted" ]; then
  echo "gofmt: these files need formatting:"
  echo "$unformatted"
  exit 1
fi
echo "gofmt: clean"
env -u PIN_CHECK_GITHUB_TOKEN go vet ./...
echo "go vet: clean"
env -u PIN_CHECK_GITHUB_TOKEN go test ./...
env -u PIN_CHECK_GITHUB_TOKEN go build -o /tmp/pin-check ./cmd/pin-check

# Every fixture, from this fixed list, so a deleted or loosened fixture fails.
failures=0
for f in action-tag base-no-digest os-package-unversioned tool-no-checksum go-young provider-young provider-unlocked \
  exception-no-advisory compliant exceptions-empty-key testdata-skip testdata-noskip \
  more-cases-actions-images more-cases-containerfile more-cases-go more-cases-terraform more-cases-exceptions; do
  if ! /tmp/pin-check -root "testdata/$f" -metadata "testdata/$f/metadata.json" -expect "testdata/$f/expected.txt"; then
    failures=$((failures + 1))
  fi
done

# What CI relies on: a violation exits 1, and a compliant repository exits 0.
status=0
/tmp/pin-check -root testdata/action-tag -metadata testdata/action-tag/metadata.json > /dev/null || status=$?
if [ "$status" = 1 ]; then
  echo "pin-check-test: action-tag without -expect exits 1: ok"
else
  echo "pin-check-test: action-tag without -expect exits $status, not 1: FAILED"
  failures=$((failures + 1))
fi
status=0
/tmp/pin-check -root testdata/compliant -metadata testdata/compliant/metadata.json > /dev/null || status=$?
if [ "$status" = 0 ]; then
  echo "pin-check-test: compliant without -expect exits 0: ok"
else
  echo "pin-check-test: compliant without -expect exits $status, not 0: FAILED"
  failures=$((failures + 1))
fi

if [ "$failures" -gt 0 ]; then
  echo "pin-check-test: $failures failed"
  exit 1
fi
echo "pin-check-test: ok"
