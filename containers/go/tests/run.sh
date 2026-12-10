#!/bin/sh
# Image test for the go image (dev-images plan 3.6), run by make images-test in the built image as uid 10001, with
# no network and the worktree read-only at /work:
#
#   sh containers/go/tests/run.sh <arch>
#
# Go must report the version containers/pins.yaml pins, the sample must test and build for both architectures with
# nothing downloaded, and the installed OS packages must equal the committed manifest
# containers/go/packages-<arch>.txt. With --write-manifest <arch> it writes that manifest instead, relative to the
# current directory, which make images-manifest-patch runs on a copy (plan 3.9).
set -eu

manifest() {
  dpkg-query -W -f '${Package}=${Version}\n' | LC_ALL=C sort
}

if [ "${1:-}" = --write-manifest ]; then
  [ $# -eq 2 ] || { echo "usage: run.sh --write-manifest <arch>" >&2; exit 2; }
  manifest > "containers/go/packages-$2.txt"
  exit 0
fi

[ $# -eq 1 ] || { echo "usage: run.sh <arch>" >&2; exit 2; }
arch=$1
pins=/work/containers/pins.yaml
failures=0

pass() { echo "ok: $*"; }
fail() {
  echo "FAIL: $*"
  failures=$((failures + 1))
}

case $arch in
  arm64 | amd64) ;;
  *) echo "run.sh: unknown architecture $arch" >&2; exit 2 ;;
esac

v=$(awk '$0 == "  go:" { inside = 1; next } inside && /^  [^ ]/ { exit } inside && $1 == "version:" { print $2; exit }' "$pins")
out=$(go version 2>&1 || true)
if [ "$out" = "go version go$v linux/$arch" ]; then pass "$out"; else fail "expected go version go$v linux/$arch, got: $out"; fi
out=$(go env GOTOOLCHAIN 2>&1 || true)
if [ "$out" = local ]; then pass "GOTOOLCHAIN local"; else fail "GOTOOLCHAIN is $out, not local"; fi

rm -rf /tmp/sample
cp -R /work/containers/go/tests/sample /tmp/sample
if (cd /tmp/sample && go test ./...); then pass "go test ./... in the sample"; else fail "go test ./... in the sample"; fi
for goarch in amd64 arm64; do
  if (cd /tmp/sample && GOOS=linux GOARCH=$goarch go build -o "/tmp/sample-$goarch" .) &&
    go version -m "/tmp/sample-$goarch" | grep -qE "^[[:space:]]+build[[:space:]]+GOARCH=$goarch\$"; then
    pass "sample built for GOARCH=$goarch"
  else
    fail "sample did not build for GOARCH=$goarch"
  fi
done

if [ "$(id -u)" = 10001 ]; then pass "uid 10001"; else fail "uid is $(id -u), not 10001"; fi
for dir in /cache /cache/terraform /cache/terraform/plugins /cache/terraform/data /cache/go /cache/go/mod /cache/go/build
do
  if [ -d "$dir" ] && [ "$(stat -c %u "$dir")" = 10001 ]; then
    pass "$dir owned by 10001"
  else
    fail "$dir is missing or not owned by 10001"
  fi
done

expected=/work/containers/go/packages-$arch.txt
if [ ! -f "$expected" ]; then
  fail "no manifest $expected"
elif manifest | diff -u "$expected" - > /tmp/manifest.diff; then
  pass "packages match containers/go/packages-$arch.txt ($(wc -l < "$expected") packages)"
else
  cat /tmp/manifest.diff
  fail "packages differ from containers/go/packages-$arch.txt"
fi

if [ $failures -gt 0 ]; then
  echo "go image test: $failures failures ($arch)"
  exit 1
fi
echo "go image test: ok ($arch)"
