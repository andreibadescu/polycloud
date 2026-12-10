#!/bin/sh
# patch.sh [--chdir <dir>] <command...>
#
# Copy in, patch out (dev-images plan 3.9). The worktree is read-only at /work, so a command that changes source runs
# on a copy, and this prints the change as a patch on stdout for the host to apply with git and the target's
# declared --include patterns. The command's own output goes to stderr, and the exit status is the command's.
#
# Nothing here limits what the patch touches: the host procedure in plan 3.9 does, with git.
set -eu

chdir=
if [ "${1:-}" = --chdir ]; then
  [ $# -ge 2 ] || { echo "usage: patch.sh [--chdir <dir>] <command...>" >&2; exit 2; }
  chdir=$2
  shift 2
fi
[ $# -gt 0 ] || { echo "usage: patch.sh [--chdir <dir>] <command...>" >&2; exit 2; }

work=/tmp/pc
rm -rf "$work"
mkdir -p "$work/a" "$work/b"
tar -C /work --warning=no-file-changed --exclude=./.git --exclude=.terraform --exclude=./build --exclude=./.work -cf - . | tar -C "$work/a" -xf -
tar -C "$work/a" -cf - . | tar -C "$work/b" -xf -

set +e
(cd "$work/b${chdir:+/$chdir}" && "$@") 1>&2
status=$?
set -e

cd "$work"
set +e
diff -ruN --no-dereference a b > "$work/patch"
diff_status=$?
set -e
if [ $diff_status -gt 1 ]; then
  echo "patch.sh: diff failed" >&2
  exit 3
fi

# A plain diff carries only text changes. A binary file or a symlink that differs shows as a message line, which
# git apply could not take, so the patch is refused whole.
if grep -v -E '^(diff |--- |\+\+\+ |@@ | |\+|-|\\ )' "$work/patch" >&2; then
  echo "patch.sh: a binary file or a symlink differs; printing no patch" >&2
  exit 3
fi

cat "$work/patch"
exit $status
