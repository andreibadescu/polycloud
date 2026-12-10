#!/bin/sh
# fetch.sh <tool> <output file>
#
# Build time only, in an image's download stage (dev-images plan 3.4). Downloads one tool for this architecture from
# the pins file the gate checked, verifies its SHA-256 and, for a signed tool, its PGP signature, and only then moves
# it to the output path. After any failure no output file is left.
set -eu

libexec=/usr/local/libexec/polycloud
pins=$libexec/pins.yaml

fail() {
  echo "fetch.sh: $*" >&2
  exit 1
}

[ $# -eq 2 ] || fail "usage: fetch.sh <tool> <output file>"
tool=$1
out=$2

arch=$(dpkg --print-architecture)
case $arch in
  amd64 | arm64) ;;
  *) fail "unsupported architecture: $arch" ;;
esac

# value <key> [<arch>]: the value of a key of this tool's entry, at the tool level or under one architecture. The
# layout is fixed (plan 3.4): two-space indents, one "key: value" per line, no quotes.
value() {
  awk -v tool="$tool" -v want="$1" -v section="${2:-}" '
    $0 == "  " tool ":" { inside = 1; current = ""; next }
    inside && /^  [^ ]/ { exit }
    !inside { next }
    /^    [a-z0-9]+:$/ { current = substr($1, 1, length($1) - 1); next }
    section == "" && /^    [a-z_0-9]+: / && $1 == want ":" && NF == 2 { print $2; exit }
    section != "" && current == section && /^      [a-z_0-9]+: / && $1 == want ":" && NF == 2 { print $2; exit }
  ' "$pins"
}

is_hex64() {
  [ ${#1} -eq 64 ] && case $1 in *[!0-9a-f]*) false ;; *) true ;; esac
}

version=$(value version)
released=$(value released)
url=$(value url "$arch")
sha256=$(value sha256 "$arch")
pgp_key=$(value pgp_key)
pgp_fingerprint=$(value pgp_fingerprint)
signature_url=$(value signature_url "$arch")
signature_sha256=$(value signature_sha256 "$arch")

[ -n "$version" ] || fail "no version for $tool in $pins"
case $released in
  [0-9][0-9][0-9][0-9]-[0-9][0-9]-[0-9][0-9]) ;;
  *) fail "no release date for $tool in $pins" ;;
esac
case $url in
  https://*"$version"*) ;;
  *) fail "no https URL containing the version for $tool $arch in $pins" ;;
esac
is_hex64 "$sha256" || fail "no 64-hex sha256 for $tool $arch in $pins"

signed=no
if [ -n "$pgp_key$pgp_fingerprint$signature_url$signature_sha256" ]; then
  signed=yes
  case $pgp_key in
    keys/*) [ -f "$libexec/$pgp_key" ] || fail "pgp_key $pgp_key for $tool is missing" ;;
    *) fail "no pgp_key under keys/ for $tool in $pins" ;;
  esac
  [ ${#pgp_fingerprint} -eq 40 ] && case $pgp_fingerprint in *[!0-9A-F]*) false ;; *) true ;; esac ||
    fail "no 40-hex pgp_fingerprint for $tool in $pins"
  case $signature_url in
    https://*"$version"*) ;;
    *) fail "no https signature_url containing the version for $tool $arch in $pins" ;;
  esac
  is_hex64 "$signature_sha256" || fail "no 64-hex signature_sha256 for $tool $arch in $pins"
fi

mkdir -p "$(dirname "$out")"
part=$out.part
sig_part=$out.sig.part
rm -f "$out" "$part" "$sig_part"
trap 'rm -f "$part" "$sig_part"' EXIT

download() {
  curl --fail --location --proto =https --proto-redir =https --tlsv1.2 --connect-timeout 20 \
    --speed-limit 10240 --speed-time 60 --retry 5 --retry-all-errors --retry-delay 5 --retry-max-time 600 \
    --remove-on-error --output "$2" "$1"
}

# check <file> <expected sha256> <label>: deletes the file and fails on a mismatch.
check() {
  if ! echo "$2  $1" | sha256sum -c --status; then
    actual=$(sha256sum "$1" | cut -d ' ' -f 1)
    rm -f "$1"
    echo "fetch.sh: checksum mismatch: $3 $arch: expected $2, got $actual" >&2
    exit 1
  fi
}

download "$url" "$part"
check "$part" "$sha256" "$tool"

if [ $signed = yes ]; then
  download "$signature_url" "$sig_part"
  check "$sig_part" "$signature_sha256" "$tool signature"
  if signer=$(sqv --keyring "$libexec/$pgp_key" "$sig_part" "$part") && [ "$signer" = "$pgp_fingerprint" ]; then
    echo "fetch.sh: signature ok: $tool $arch $signer"
  else
    rm -f "$part"
    fail "signature check failed: $tool $arch"
  fi
  rm -f "$sig_part"
fi

mv "$part" "$out"
echo "fetch.sh: ok: $tool $version $arch"
