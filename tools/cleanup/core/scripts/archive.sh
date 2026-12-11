#!/bin/sh
# archive.sh
#
# Builds the cleanup core and every cleanup adapter, and writes one tar archive of the binaries and the files they
# read at run time to stdout, and nothing else there (docs/plans/cleanup-core.md 3.16). It runs in the go image from
# containers/images.lock, as uid 10001, with no network, no volume and the worktree read-only at /work, so nothing is
# written under /work. Two runs on the same commit give the same bytes.
#
# The archive holds bin/cleanup, bin/cleanup-<c> for each adapter module tools/cleanup/<c>/, every regular file under
# contracts/ but contracts/examples/, and infra/modules/naming/rules.yaml.
set -eu

# Only tar writes to the original stdout, kept on descriptor 3. Everything else, from this script or a build, goes
# to stderr.
exec 3>&1 1>&2

[ $# -eq 0 ] || { echo "usage: archive.sh" >&2; exit 2; }

cd /work
# No module download, ever: an accidental dependency fails at once instead of trying the network.
export GOPROXY=off
export GOWORK=off
export GOFLAGS='-mod=readonly -buildvcs=false'

tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
mkdir "$tmp/bin"

(cd tools/cleanup/core && go build -trimpath -ldflags=-buildid= -o "$tmp/bin/cleanup" ./cmd/cleanup)

# Adapters, in sorted order: every directory tools/cleanup/<c>/ but core must hold go.mod and cmd/cleanup-<c>/.
# Only a name that is a cloud code (PROVIDER, ^[a-z][a-z0-9]{1,11}$) is built, since the core looks for no other.
for dir in tools/cleanup/*/; do
  dir=${dir%/}
  c=${dir#tools/cleanup/}
  [ "$c" != core ] || continue
  if [ ! -f "$dir/go.mod" ] || [ ! -d "$dir/cmd/cleanup-$c" ]; then
    echo "archive.sh: $dir/ needs both go.mod and cmd/cleanup-$c/" >&2
    exit 1
  fi
  case $c in
    *[!a-z0-9]* | [!a-z]*) continue ;;
  esac
  if [ "${#c}" -lt 2 ] || [ "${#c}" -gt 12 ]; then
    continue
  fi
  (cd "$dir" && go build -trimpath -ldflags=-buildid= -o "$tmp/bin/cleanup-$c" "./cmd/cleanup-$c")
done

# The + form, because only it makes find exit non-zero when a cp fails; with \; a failed copy would be skipped.
find contracts -path contracts/examples -prune -o -type f -exec cp --parents -t "$tmp" -- {} +
cp --parents -- infra/modules/naming/rules.yaml "$tmp"

# Fixed modes, so the archive doesn't depend on the umask.
find "$tmp" -type d -exec chmod 0755 {} +
find "$tmp" -type f -exec chmod 0644 {} +
chmod 0755 "$tmp"/bin/*

tar --create --file=- --directory="$tmp" --sort=name --mtime=@0 --owner=0 --group=0 --numeric-owner --format=gnu \
  bin contracts infra >&3
