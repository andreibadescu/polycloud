#!/bin/sh
# check-public.sh <reference>...
#
# Run by make images-public in the curl image, as uid 65534, with the worktree read-only (dev-images plan 3.13). Each
# reference is a published index, ghcr.io/andreibadescu/<name>@sha256:<64 hex>. For each, it does what an anonymous
# client does: it asks GHCR for an anonymous pull token, then GETs the manifest by digest. The answer decides:
# - 200: the package is public. Prints "public: <name>".
# - 401, 403 or 404, from either request: private or missing. Prints the status and the package-settings step. With a
#   terminal on stdin it waits for Enter and checks again, and Ctrl-C stops it; without one it exits 1.
# - Anything else (another status, a DNS failure, a timeout): after curl's retries, prints the status or the curl
#   error and "registry or network error, not visibility", and exits 2.
# A reference in another form exits 64 before any request.
set -eu

owner=andreibadescu
accept=application/vnd.oci.image.index.v1+json,application/vnd.docker.distribution.manifest.list.v2+json

tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
trap 'exit 130' INT TERM

usage() {
  echo "usage: check-public.sh ghcr.io/$owner/<name>@sha256:<64 hex>..." >&2
  exit 64
}

network_error() {
  echo "$1"
  echo "registry or network error, not visibility"
  exit 2
}

# request <what> <url> [<curl option>...]: sets status to the HTTP status of the answer, with the body in $tmp/body.
# If curl itself fails after its retries, it stops the script as a network error, with curl's message.
request() {
  what=$1
  url=$2
  shift 2
  if status=$(curl -sS --connect-timeout 10 --max-time 30 --retry 3 --retry-all-errors --retry-max-time 90 \
    -o "$tmp/body" -w '%{http_code}' "$@" "$url" 2>"$tmp/err"); then
    return 0
  fi
  network_error "$name: the $what request failed: $(cat "$tmp/err")"
}

# check: returns 0 if the manifest answers 200 anonymously, 1 if a request answered 401, 403 or 404 (with $answer
# saying which), and stops the script on any other answer.
check() {
  request token "https://ghcr.io/token?scope=repository:$owner/$name:pull"
  case $status in
    200) ;;
    401 | 403 | 404)
      answer="GHCR answered $status to the anonymous token request"
      return 1
      ;;
    *) network_error "$name: GHCR answered $status to the anonymous token request" ;;
  esac
  token=$(tr -d ' \n' <"$tmp/body" | sed -n 's/.*"token":"\([^"]*\)".*/\1/p')
  [ -n "$token" ] || network_error "$name: GHCR answered the anonymous token request without a token"

  request manifest "https://ghcr.io/v2/$owner/$name/manifests/$digest" \
    -H "Authorization: Bearer $token" -H "Accept: $accept"
  case $status in
    200) return 0 ;;
    401 | 403 | 404)
      answer="GHCR answered $status to the anonymous manifest request"
      return 1
      ;;
    *) network_error "$name: GHCR answered $status to the anonymous manifest request" ;;
  esac
}

# The package-settings step for a package owned by the user account (design 2.12 item 7).
step() {
  echo "$name: $answer."
  echo "$name is not public yet. In any browser, signed in to GitHub as $owner:"
  echo "  1. Open https://github.com/users/$owner/packages/container/$name/settings"
  echo "  2. Under \"Danger Zone\", click \"Change visibility\"."
  echo "  3. Choose \"Public\", type $name to confirm, and click"
  echo "     \"I understand the consequences, change package visibility\"."
}

[ $# -ge 1 ] || usage
for ref in "$@"; do
  case $ref in
    "ghcr.io/$owner/"*@sha256:*) ;;
    *) usage ;;
  esac
  rest=${ref#"ghcr.io/$owner/"}
  name=${rest%%@*}
  digest=${rest#*@}
  hex=${digest#sha256:}
  case $name in
    '' | *[!a-z0-9._-]*) usage ;;
  esac
  case $hex in
    *[!0-9a-f]*) usage ;;
  esac
  [ ${#hex} -eq 64 ] || usage

  until check; do
    step
    [ -t 0 ] || exit 1
    echo "Press Enter to check again, or Ctrl-C to stop."
    read -r _ || exit 1
  done
  echo "public: $name"
done
