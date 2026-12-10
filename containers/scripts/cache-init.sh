#!/bin/sh
# Creates the cache directories and gives each one, from /cache down, to the image user 10001 (dev-images plan 3.3,
# 3.7). The images run it at build time; make runs it as root on a fresh named volume, which mounts root-owned, with
# no network and no worktree.
set -eu
for dir in /cache /cache/terraform /cache/terraform/plugins /cache/terraform/data \
  /cache/go /cache/go/mod /cache/go/build
do
  mkdir -p "$dir"
  chown 10001:10001 "$dir"
done
