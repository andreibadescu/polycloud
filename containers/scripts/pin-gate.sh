#!/bin/sh
# pin-gate.sh [--expect <rule> <violations> <exceptions>] <Containerfile> <pins file> <exceptions file>
#
# Runs before every image build, in a container from the base image digest, with no network and the worktree
# read-only (dev-images plan 3.5). It matches lines exactly and parses nothing: every physical line of the
# Containerfile must be one of the plan's forms, byte for byte, and the only variable parts are tokens from a closed
# character set. The Containerfile and pins file are relative to /work/containers, the build context; the exceptions
# file is a path, and a missing one exempts nothing.
#
# Each violation is printed as "file:line: rule: detail", at most one per line. Without --expect it exits 0 and
# prints "pin-gate: ok: <Containerfile>" only if there is none. With --expect it exits 0 only if every violation is
# that rule, there are exactly that many, and it printed exactly that many "pin-gate: age exception:" lines.
set -eu

usage() {
  echo "usage: pin-gate.sh [--expect <rule> <violations> <exceptions>] <Containerfile> <pins file> <exceptions file>" >&2
  exit 2
}

expect_rule=
expect_violations=
expect_exceptions=
if [ "${1:-}" = --expect ]; then
  [ $# -ge 4 ] || usage
  expect_rule=$2
  expect_violations=$3
  expect_exceptions=$4
  shift 4
  case $expect_rule in '' | *[!a-z-]*) usage ;; esac
  case $expect_violations in '' | *[!0-9]*) usage ;; esac
  case $expect_exceptions in '' | *[!0-9]*) usage ;; esac
fi
[ $# -eq 3 ] || usage

cd /work/containers
[ -f "$1" ] || { echo "pin-gate: no such Containerfile: containers/$1" >&2; exit 2; }
[ -f "$2" ] || { echo "pin-gate: no such pins file: containers/$2" >&2; exit 2; }

LC_ALL=C awk -v cf="$1" -v pins="$2" -v exc="$3" -v today="$(date -u +%Y-%m-%d)" \
  -v expect_rule="$expect_rule" -v expect_violations="$expect_violations" \
  -v expect_exceptions="$expect_exceptions" '
function fail(file, line, rule, detail,   key) {
  key = file ":" line
  if (key in reported) return
  reported[key] = 1
  violations++
  by_rule[rule]++
  printf "%s:%d: %s: %s\n", file, line, rule, detail
}

function prefix(s, p) { return substr(s, 1, length(p)) == p }

function hex(s, n) { return length(s) == n && s !~ /[^0-9a-f]/ }

function valid_date(d,   m, dd) {
  if (d !~ /^[0-9][0-9][0-9][0-9]-[0-9][0-9]-[0-9][0-9]$/) return 0
  m = substr(d, 6, 2) + 0
  dd = substr(d, 9, 2) + 0
  return m >= 1 && m <= 12 && dd >= 1 && dd <= 31
}

# Days since 1970-01-01 for a valid YYYY-MM-DD (the proleptic Gregorian calendar, years from 1 on).
function days(d,   y, m, dd, era, yoe, doy, doe) {
  y = substr(d, 1, 4) + 0
  m = substr(d, 6, 2) + 0
  dd = substr(d, 9, 2) + 0
  if (m <= 2) y--
  era = int(y / 400)
  yoe = y - era * 400
  doy = int((153 * (m > 2 ? m - 3 : m + 9) + 2) / 5) + dd - 1
  doe = yoe * 365 + int(yoe / 4) - int(yoe / 100) + doy
  return era * 146097 + doe - 719468
}

# A date fails when it is less than 7 days before the run date in UTC, or after it, unless the exceptions file
# lists the pin.
function age(file, line, d, pin) {
  if (!valid_date(d)) return fail(file, line, "age", "not a date: " d)
  if (today_days - days(d) >= 7) return
  if (pin in exception) {
    printf "pin-gate: age exception: %s %s\n", pin, exception[pin]
    exceptions_printed++
    return
  }
  fail(file, line, "age", pin " is dated " d ", less than 7 days before " today " or after it")
}

# One or more <pkg>=<ver> tokens, separated by single spaces.
function pkg_tokens(s,   n, w, k) {
  if (s == "") return 0
  n = split(s, w, "[ ]")
  for (k = 1; k <= n; k++) if (w[k] !~ /^[a-z0-9][a-z0-9.+-]*=[a-z0-9.+:~-]+$/) return 0
  return 1
}

function read_pins(   line, n, tool, key, val, last, section, alast, sp) {
  n = 0
  tool = ""
  while ((getline line < pins) > 0) {
    n++
    if (n == 1) {
      if (line != "tools:") fail(pf, n, "tool-pin", "the first line must be tools:")
      continue
    }
    if (line ~ /^  [a-z0-9][a-z0-9-]*:$/) {
      tool = substr(line, 3, length(line) - 3)
      if (tool in tool_line) {
        fail(pf, n, "tool-pin", "a second entry for " tool)
        tool = ""
        continue
      }
      tool_line[tool] = n
      tools[++ntools] = tool
      last = 0
      section = ""
      continue
    }
    if (tool == "") {
      fail(pf, n, "tool-pin", "not the pins.yaml layout")
      continue
    }
    if (line ~ /^    (amd64|arm64):$/) {
      key = substr(line, 5, 5)
      if (tool_order[key] <= last) {
        fail(pf, n, "tool-pin", key " out of order in " tool)
        continue
      }
      last = tool_order[key]
      section = key
      alast = 0
      continue
    }
    if (line ~ /^    [a-z_]+: [^ ]+$/ || line ~ /^      [a-z_0-9]+: [^ ]+$/) {
      sp = index(line, ": ")
      key = substr(line, 1, sp - 1)
      sub(/^ +/, "", key)
      val = substr(line, sp + 2)
      if (val !~ /^[A-Za-z0-9._~:\/?&=%+@-]+$/) {
        fail(pf, n, "tool-pin", "a value with a character the layout does not allow")
        continue
      }
      if (substr(line, 5, 1) != " ") {
        if (!(key in tool_order) || key == "amd64" || key == "arm64" || tool_order[key] <= last) {
          fail(pf, n, "tool-pin", "an unknown, repeated or out-of-order key " key " in " tool)
          continue
        }
        last = tool_order[key]
        section = ""
        v[tool, key] = val
        vline[tool, key] = n
        continue
      }
      if (section == "" || !(key in arch_order) || arch_order[key] <= alast) {
        fail(pf, n, "tool-pin", "an unknown, repeated or out-of-order key " key " in " tool)
        continue
      }
      alast = arch_order[key]
      v[tool, section, key] = val
      continue
    }
    fail(pf, n, "tool-pin", "not the pins.yaml layout")
  }
  close(pins)
  if (n == 0) fail(pf, 1, "tool-pin", "an empty pins file")
}

# Why a pins entry is not complete (plan 3.4), or "" if it is.
function incomplete(tool,   ver, signed, k, a, key, junk) {
  if (!((tool, "image") in v)) return "no image"
  ver = v[tool, "version"]
  if (ver == "") return "no version"
  if (!valid_date(v[tool, "released"])) return "no release date"
  if (v[tool, "source"] !~ /^https:\/\//) return "no https source"
  signed = ((tool, "pgp_key") in v) || ((tool, "pgp_fingerprint") in v)
  for (k = 1; k <= 2; k++) {
    a = k == 1 ? "amd64" : "arm64"
    if (v[tool, a, "url"] !~ /^https:\/\// || index(v[tool, a, "url"], ver) == 0)
      return "no https url containing the version for " a
    if (!hex(v[tool, a, "sha256"], 64)) return "no 64-hex sha256 for " a
    if (v[tool, a, "checksum_source"] !~ /^https:\/\//) return "no https checksum_source for " a
    if (((tool, a, "signature_url") in v) || ((tool, a, "signature_sha256") in v)) signed = 1
  }
  if (!signed) return ""
  key = v[tool, "pgp_key"]
  if (key !~ /^keys\/[A-Za-z0-9._-]+$/ || index(key, "..") > 0) return "no pgp_key under keys/"
  if ((getline junk < key) < 0) return "pgp_key " key " is missing under containers/"
  close(key)
  if (length(v[tool, "pgp_fingerprint"]) != 40 || v[tool, "pgp_fingerprint"] ~ /[^0-9A-F]/)
    return "no 40-hex pgp_fingerprint"
  for (k = 1; k <= 2; k++) {
    a = k == 1 ? "amd64" : "arm64"
    if (v[tool, a, "signature_url"] !~ /^https:\/\// || index(v[tool, a, "signature_url"], ver) == 0)
      return "no https signature_url containing the version for " a
    if (!hex(v[tool, a, "signature_sha256"], 64)) return "no 64-hex signature_sha256 for " a
  }
  return ""
}

function read_exceptions(   line, n, r, state, pin, pinline, q, pin_re, advisory_re) {
  q = sprintf("%c", 39)
  pin_re = "^  - pin: [^ \"" q "`]+$"
  advisory_re = "^    advisory: https://[^ \"" q "`]+$"
  n = 0
  state = 0
  while ((r = (getline line < exc)) > 0) {
    n++
    if (n == 1) {
      if (line == "exceptions: []") state = 9
      else if (line == "exceptions:") state = 1
      else fail(ef, n, "age", "the exceptions file must start with exceptions: or be exceptions: []")
      continue
    }
    if (state != 9 && state != 2 && line ~ pin_re) {
      pin = substr(line, 10)
      pinline = n
      state = 2
      continue
    }
    if (state == 2 && line ~ advisory_re) {
      exception[pin] = substr(line, 15)
      state = 3
      continue
    }
    fail(ef, n, "age", "not the exceptions file layout")
  }
  if (r < 0 && n == 0) return
  close(exc)
  if (n == 0) fail(ef, 1, "age", "an empty exceptions file")
  if (state == 2) fail(ef, pinline, "age", "an exception without an advisory")
}

# The apt settings file is read strictly (plan 3.5): only the lines the plan names, each in its exact form.
function read_settings(path,   sf, line, n, r, snapshots, ts) {
  if (path in settings_read) return
  settings_read[path] = 1
  sf = "containers/" path
  n = 0
  snapshots = 0
  while ((r = (getline line < path)) > 0) {
    n++
    if (line ~ /^APT::Snapshot "[0-9][0-9][0-9][0-9][0-9][0-9][0-9][0-9]T[0-9][0-9][0-9][0-9][0-9][0-9]Z";$/) {
      if (++snapshots > 1) {
        fail(sf, n, "age", "APT::Snapshot is set more than once")
        continue
      }
      ts = substr(line, 16, 16)
      age(sf, n, substr(ts, 1, 4) "-" substr(ts, 5, 2) "-" substr(ts, 7, 2), "apt-snapshot@" ts)
      continue
    }
    if (line in allowed_setting) continue
    fail(sf, n, "age", "not one of the apt settings the plan allows: " line)
  }
  if (r < 0 && n == 0) return fail(sf, 1, "age", "the apt settings file cannot be read")
  close(path)
  if (snapshots == 0) fail(sf, 1, "age", "no APT::Snapshot line")
}

function check_from(i, s,   nw, w, img, name, c, rest, cname, cdate, p) {
  stage_settings = 0
  stage_deleted = 0
  stage_fetch = 0
  stage_pins = 0
  stage_keys = 0
  nw = split(s, w, "[ ]")
  img = w[2]
  p = index(img, "@sha256:")
  if (!(nw == 2 || (nw == 4 && w[3] == "AS" && w[4] ~ /^[a-z]+$/)) ||
      img !~ /^[a-z0-9][a-z0-9.\/-]*@sha256:[0-9a-f]+$/ || length(img) - p - 7 != 64)
    return fail(cff, i, "from-digest", "FROM must be FROM <image>@sha256:<64 hex>, optionally AS <stage>")
  name = substr(img, 1, p - 1)
  c = i > 1 ? L[i - 1] : ""
  if (c !~ /^# [a-z0-9][a-z0-9.\/-]*:[A-Za-z0-9._-]+ released [0-9-]+$/)
    return fail(cff, i, "from-digest", "the line above FROM must be # <image>:<tag> released <YYYY-MM-DD>")
  rest = substr(c, 3)
  cname = substr(rest, 1, index(rest, ":") - 1)
  if (cname != name) return fail(cff, i, "from-digest", "the comment line above names another image")
  if (nw == 4 && w[4] == "download") seen_download = 1
  cdate = substr(c, length(c) - 9)
  age(cff, i - 1, cdate, img)
}

function check_copy(i, s,   k) {
  for (k = 1; k <= 10; k++) if (s == copy_line[k]) break
  if (k > 10) return fail(cff, i, "grammar", "COPY is not one of the ten exact lines")
  if (k >= 6 && k <= 9 && !seen_download) return fail(cff, i, "grammar", "COPY --from=download before a download stage")
  if (k == 1 || k == 10) {
    stage_settings = 1
    stage_deleted = 0
    read_settings(k == 1 ? "apt/80polycloud-snapshot" : "testdata/young-pin/80polycloud-snapshot")
  }
  if (k == 2) stage_fetch = 1
  if (k == 3) stage_pins = 1
  if (k == 4) stage_keys = 1
}

function check_networked(i, s,   t, tail, sp, name, why) {
  t = 0
  if (s == "RUN apt-get update -q --error-on=any") t = 1
  else if (s == "RUN rm -f /etc/apt/apt.conf.d/docker-clean") t = 3
  else if (s == "RUN " ML " " MC " apt-get update -q --error-on=any") t = 4
  else if (prefix(s, "RUN " I " ") && pkg_tokens(substr(s, length("RUN " I " ") + 1))) t = 2
  else if (prefix(s, "RUN " ML " " MC " " I " ") && pkg_tokens(substr(s, length("RUN " ML " " MC " " I " ") + 1))) t = 5
  else if (prefix(s, "RUN " F " ")) {
    tail = substr(s, length("RUN " F " ") + 1)
    sp = index(tail, " ")
    if (sp > 0) {
      name = substr(tail, 1, sp - 1)
      if (name ~ /^[a-z0-9][a-z0-9-]*$/ && substr(tail, sp) == " /out/" name) t = 6
    }
  }
  if (!t) return fail(cff, i, "network-run", "a networked RUN that is not byte-identical to one of the six templates")
  if (t == 6) {
    fetched[name] = 1
    if (!(stage_fetch && stage_pins && stage_keys))
      return fail(cff, i, "tool-pin", "fetch.sh runs before its stage copies fetch.sh, the pins file and keys")
    if (!(name in tool_line)) return fail(cff, i, "tool-pin", name " has no entry in " pf)
    why = incomplete(name)
    if (why != "") return fail(cff, i, "tool-pin", name " has no complete entry in " pf ": " why)
    return
  }
  if (t != 3 && !(stage_settings && !stage_deleted))
    return fail(cff, i, "age", "an apt line before its stage copies the apt settings file, or after it deletes it")
}

function check_offline(i, s,   r, ml, mc, maz, cmd, t, k, nw, w, j, m, seg, apt, rest) {
  r = substr(s, 19)
  if (r == "") return fail(cff, i, "grammar", "an offline RUN with no command")
  ml = 0
  mc = 0
  maz = 0
  while (1) {
    if (substr(r, 1, 1) != " ") return fail(cff, i, "grammar", "flags are not separated by single spaces")
    r = substr(r, 2)
    if (!ml && prefix(r, ML " ")) { ml = 1; r = substr(r, length(ML) + 1); continue }
    if (!mc && prefix(r, MC " ")) { mc = 1; r = substr(r, length(MC) + 1); continue }
    if (!maz && prefix(r, MAZ " ")) { maz = 1; r = substr(r, length(MAZ) + 1); continue }
    break
  }
  cmd = r
  if (cmd == "" || substr(cmd, 1, 1) == "-" || substr(cmd, 1, 1) == " ")
    return fail(cff, i, "grammar", "an offline RUN whose flags are not --network=none and the mount forms")
  if (substr(cmd, 1, 1) == "[" || index(cmd, ";") || index(cmd, "||") || index(cmd, "<<"))
    return fail(cff, i, "grammar", "an offline RUN in JSON form, or holding ;, || or <<")
  t = cmd
  while ((k = index(t, RMSET)) > 0) t = substr(t, 1, k - 1) substr(t, k + length(RMSET))
  if (index(t, "/etc/apt")) return fail(cff, i, "grammar", "an offline RUN names /etc/apt other than to delete the settings file")
  if (maz && !seen_download) return fail(cff, i, "grammar", "M_AZ before a download stage")
  nw = split(cmd, w, "[ ]")
  for (j = 1; j <= nw; j++)
    if (w[j] == "curl" || w[j] == "wget" || w[j] ~ /\/(curl|wget)$/)
      return fail(cff, i, "raw-download", "curl or wget in an offline RUN: downloads go through fetch.sh")
  apt = 0
  t = cmd
  while (t != "") {
    k = index(t, " && ")
    if (k > 0) {
      seg = substr(t, 1, k - 1)
      t = substr(t, k + 4)
    } else {
      seg = t
      t = ""
    }
    if (index(seg, "apt-get")) {
      apt = 1
      if (!prefix(seg, OFF " ") || !pkg_tokens(substr(seg, length(OFF) + 2)))
        return fail(cff, i, "apt-version", "an apt-get that is not \"" OFF "\" followed only by <pkg>=<ver> tokens")
    }
    nw = split(seg, w, "[ ]")
    for (j = 1; j <= nw; j++) {
      if (w[j] == "dpkg" || w[j] ~ /\/dpkg$/) {
        rest = w[j]
        for (m = j + 1; m <= nw; m++) rest = rest " " w[m]
        if (rest != "dpkg -i /tmp/azure-cli.deb")
          return fail(cff, i, "apt-version", "a dpkg that is not exactly dpkg -i /tmp/azure-cli.deb")
        break
      }
    }
  }
  if (apt && !(stage_settings && !stage_deleted))
    return fail(cff, i, "age", "an apt line before its stage copies the apt settings file, or after it deletes it")
  if (index(cmd, RMSET)) stage_deleted = 1
}

function check_line(i,   s, rest, sp, first) {
  s = L[i]
  if (s ~ /[^ -~]/) return fail(cff, i, "grammar", "a byte that is not printable ASCII or a space")
  if (s ~ / $/) return fail(cff, i, "grammar", "the line ends in a space")
  if (s ~ /\\$/) return fail(cff, i, "grammar", "the line ends in a backslash: no continuations")
  if (s == "") return
  if (substr(s, 1, 1) == "#") {
    if (s == "#" || (substr(s, 1, 2) == "# " && index(s, "=") == 0)) return
    return fail(cff, i, "grammar", "a comment must be # alone or \"# \" and text with no =")
  }
  if (prefix(s, "FROM ")) return check_from(i, s)
  if (s == "ARG TARGETARCH" || s == "ARG DEBIAN_FRONTEND=noninteractive") return
  if (s ~ /^ENV [A-Z][A-Z0-9_]*=[A-Za-z0-9._\/:=+-]*$/ && !prefix(s, "ENV APT_CONFIG=")) return
  if (s ~ /^LABEL [a-z0-9.]+="[^"\\$]*"$/) return
  if (s ~ /^USER [0-9]+:[0-9]+$/ || s == "CMD [\"bash\"]") return
  if (s ~ /^WORKDIR \/[A-Za-z0-9._\/-]*$/ && index(s, "..") == 0) return
  if (prefix(s, "COPY ")) return check_copy(i, s)
  if (s == "RUN" || prefix(s, "RUN ")) {
    rest = substr(s, 5)
    sp = index(rest, " ")
    first = sp > 0 ? substr(rest, 1, sp - 1) : rest
    if (first == "--network=none") return check_offline(i, s)
    return check_networked(i, s)
  }
  return fail(cff, i, "grammar", "not one of the line forms")
}

BEGIN {
  cff = "containers/" cf
  pf = "containers/" pins
  ef = exc
  today_days = days(today)
  split("image version released source pgp_key pgp_fingerprint amd64 arm64", names, " ")
  for (k = 1; k <= 8; k++) tool_order[names[k]] = k
  split("url sha256 checksum_source signature_url signature_sha256", names, " ")
  for (k = 1; k <= 5; k++) arch_order[names[k]] = k

  ML = "--mount=type=cache,id=apt-lists-$TARGETARCH,target=/var/lib/apt/lists,sharing=locked"
  MC = "--mount=type=cache,id=apt-cache-$TARGETARCH,target=/var/cache/apt,sharing=locked"
  MAZ = "--mount=type=bind,from=download,source=/out/azure-cli,target=/tmp/azure-cli.deb"
  I = "apt-get install --download-only -q -y --no-install-recommends"
  OFF = "apt-get install --no-download -q -y --no-install-recommends"
  F = "/usr/local/libexec/polycloud/fetch.sh"
  RMSET = "rm -f /etc/apt/apt.conf.d/80polycloud-snapshot"

  copy_line[1] = "COPY apt/80polycloud-snapshot /etc/apt/apt.conf.d/80polycloud-snapshot"
  copy_line[2] = "COPY scripts/fetch.sh /usr/local/libexec/polycloud/fetch.sh"
  copy_line[3] = "COPY " pins " /usr/local/libexec/polycloud/pins.yaml"
  copy_line[4] = "COPY keys /usr/local/libexec/polycloud/keys"
  copy_line[5] = "COPY scripts/cache-init.sh /usr/local/libexec/polycloud/cache-init"
  copy_line[6] = "COPY --from=download /usr/local/bin /usr/local/bin"
  copy_line[7] = "COPY --from=download /usr/local/aws-cli /usr/local/aws-cli"
  copy_line[8] = "COPY --from=download /opt/google-cloud-sdk /opt/google-cloud-sdk"
  copy_line[9] = "COPY --from=download /usr/local/go /usr/local/go"
  copy_line[10] = "COPY testdata/young-pin/80polycloud-snapshot /etc/apt/apt.conf.d/80polycloud-snapshot"

  allowed_setting["Acquire::Check-Valid-Until \"false\";"] = 1
  allowed_setting["Acquire::Snapshots::URI::Host::deb.debian.org \"http://snapshot.debian.org/archive/@PATH@/@SNAPSHOTID@/\";"] = 1
  allowed_setting["Acquire::Snapshots::URI::Override::Label::Debian \"http://snapshot.debian.org/archive/debian/@SNAPSHOTID@/\";"] = 1
  allowed_setting["Acquire::Snapshots::URI::Override::Label::Debian-Security \"http://snapshot.debian.org/archive/debian-security/@SNAPSHOTID@/\";"] = 1

  read_exceptions()
  read_pins()
  for (k = 1; k <= ntools; k++)
    if ((tools[k], "released") in v)
      age(pf, vline[tools[k], "released"], v[tools[k], "released"], tools[k] "@" v[tools[k], "version"])

  n = 0
  while ((getline line < cf) > 0) L[++n] = line
  close(cf)
  for (i = 1; i <= n; i++) check_line(i)

  # For an image directory (containers/<image>/Containerfile), every pins entry of that image must be fetched.
  if (cf ~ /^[a-z0-9][a-z0-9-]*\/Containerfile$/) {
    image = substr(cf, 1, index(cf, "/") - 1)
    for (k = 1; k <= ntools; k++)
      if (v[tools[k], "image"] == image && !(tools[k] in fetched))
        fail(pf, tool_line[tools[k]], "tool-pin", tools[k] " (image " image ") is never fetched in " cff)
  }

  if (expect_rule != "") {
    summary = ""
    for (r in by_rule) summary = summary (summary == "" ? "" : ", ") r " " by_rule[r]
    ok = violations == expect_violations + 0 && exceptions_printed == expect_exceptions + 0 && \
      by_rule[expect_rule] == violations
    printf "pin-gate: expect %s %d %d for %s: got %d violations (%s) and %d exception lines: %s\n", \
      expect_rule, expect_violations, expect_exceptions, cff, violations, summary, exceptions_printed, \
      ok ? "ok" : "FAILED"
    exit ok ? 0 : 1
  }
  if (violations > 0) {
    printf "pin-gate: %d violations in %s\n", violations, cff
    exit 1
  }
  printf "pin-gate: ok: %s\n", cff
}
'
