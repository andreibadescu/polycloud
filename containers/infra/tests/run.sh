#!/bin/sh
# Image test for the infra image (dev-images plan 3.6), run by make images-test in the built image as uid 10001,
# with no network and the worktree read-only at /work:
#
#   sh containers/infra/tests/run.sh <arch>
#
# Every tool must report the version containers/pins.yaml pins, and the installed OS packages must equal the
# committed manifest containers/infra/packages-<arch>.txt. With --write-manifest <arch> it writes that manifest
# instead, relative to the current directory, which make images-manifest-patch runs on a copy (plan 3.9).
set -eu

manifest() {
  dpkg-query -W -f '${Package}=${Version}\n' | LC_ALL=C sort
}

if [ "${1:-}" = --write-manifest ]; then
  [ $# -eq 2 ] || { echo "usage: run.sh --write-manifest <arch>" >&2; exit 2; }
  manifest > "containers/infra/packages-$2.txt"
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

# pinned <tool>: the version pins.yaml gives for the tool.
pinned() {
  awk -v tool="$1" '
    $0 == "  " tool ":" { inside = 1; next }
    inside && /^  [^ ]/ { exit }
    inside && $1 == "version:" { print $2; exit }
  ' "$pins"
}

# expect <tool> <expected line> <output>: the output must contain the expected line exactly.
expect() {
  if printf '%s\n' "$3" | grep -qxF -- "$2"; then
    pass "$1 $2"
  else
    fail "$1: expected a line \"$2\", got: $(printf '%s' "$3" | head -n 3 | tr '\n' ' ')"
  fi
}

case $arch in
  arm64) machine=aarch64 ;;
  amd64) machine=x86_64 ;;
  *) echo "run.sh: unknown architecture $arch" >&2; exit 2 ;;
esac
if [ "$(uname -m)" = "$machine" ]; then pass "uname -m $machine"; else fail "uname -m is $(uname -m), not $machine"; fi

v=$(pinned terraform)
expect terraform "Terraform v$v" "$(terraform version 2>&1 || true)"
v=$(pinned tflint)
expect tflint "TFLint version $v" "$(tflint --version 2>&1 || true)"
v=$(pinned aws-cli)
out=$(aws --version 2>&1 || true)
case $out in
  "aws-cli/$v "*) pass "aws $v" ;;
  *) fail "aws: expected aws-cli/$v, got: $out" ;;
esac
if [ "$(printf '%s\n%s\n' 2.32.0 "$v" | sort -V | head -n 1)" = 2.32.0 ]; then
  pass "aws $v is 2.32.0 or later"
else
  fail "aws $v is older than 2.32.0"
fi
v=$(pinned azure-cli)
expect az "  \"azure-cli\": \"$v\"," "$(az version 2>&1 || true)"
v=$(pinned google-cloud-cli)
expect gcloud "Google Cloud SDK $v" "$(gcloud version 2>&1 || true)"
v=$(pinned gh)
out=$(gh --version 2>&1 || true)
case $out in
  "gh version $v "*) pass "gh $v" ;;
  *) fail "gh: expected gh version $v, got: $out" ;;
esac
v=$(pinned kubectl)
expect kubectl "Client Version: v$v" "$(kubectl version --client 2>&1 || true)"
v=$(pinned helm)
expect helm "v$v" "$(helm version --template '{{.Version}}' 2>&1 || true)"
v=$(pinned talosctl)
out=$(talosctl version --client 2>&1 || true)
if printf '%s\n' "$out" | grep -qE "^[[:space:]]*Tag:[[:space:]]+v$v\$"; then
  pass "talosctl v$v"
else
  fail "talosctl: expected Tag: v$v, got: $(printf '%s' "$out" | tr '\n' ' ')"
fi

# No az extensions at run time: a command from an extension that is not installed fails without prompting.
if out=$(timeout 120 az devops --help < /dev/null 2>&1); then
  fail "az devops --help succeeded; extensions must be off"
elif printf '%s\n' "$out" | grep -q "not recognized"; then
  pass "az devops --help refused without a prompt"
else
  fail "az devops --help failed for another reason: $(printf '%s' "$out" | head -n 2 | tr '\n' ' ')"
fi

if [ "$(id -u)" = 10001 ]; then pass "uid 10001"; else fail "uid is $(id -u), not 10001"; fi
for dir in /cache /cache/terraform /cache/terraform/plugins /cache/terraform/data /cache/go /cache/go/mod /cache/go/build
do
  if [ -d "$dir" ] && [ "$(stat -c %u "$dir")" = 10001 ]; then
    pass "$dir owned by 10001"
  else
    fail "$dir is missing or not owned by 10001"
  fi
done

expected=/work/containers/infra/packages-$arch.txt
if [ ! -f "$expected" ]; then
  fail "no manifest $expected"
elif manifest | diff -u "$expected" - > /tmp/manifest.diff; then
  pass "packages match containers/infra/packages-$arch.txt ($(wc -l < "$expected") packages)"
else
  cat /tmp/manifest.diff
  fail "packages differ from containers/infra/packages-$arch.txt"
fi

if [ $failures -gt 0 ]; then
  echo "infra image test: $failures failures ($arch)"
  exit 1
fi
echo "infra image test: ok ($arch)"
