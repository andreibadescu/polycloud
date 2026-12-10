#!/bin/sh
# scan.sh <mode> <common> <policy> [arguments]: one secret scan, inside the pinned Betterleaks image
# (secret-scanning plan 3.4).
#
#   history <common> <policy>                       every commit reachable from any ref or any worktree's HEAD
#   staged  <common> <policy> <worktree|-> <index>  the index git commit is about to commit, against HEAD
#   push    <common> <policy> <rev>...              the commits reachable from <rev> and from no remote-tracking ref
#
# <common> is the repository's common git directory, mounted read-only: /work/.git (this checkout's own) or /scan.
# <policy> is the commit the policy files (tools/secret-scan/betterleaks.toml and .betterleaksignore) are read from:
# - for local main (none if it doesn't exist), or a full object ID (CI passes the pushed commit). They are never read
# from /work, the work tree or the index, so a commit can't widen the allowlist or the ignore list for its own scan.
# make/secret-scan.mk starts it; the hooks in tools/secret-scan/hooks start make. Findings print as
# "secret-scan: <rule> in <file> line <n>[ commit <id>]" (report.tmpl), never with the value.
#
# Exit codes: 0 clean, 1 secrets found, 2 the scan failed, so nothing was checked.
#
# There is no commits-scanned count check: Betterleaks 1.10.1 prints no commits-scanned line, only "scanned ~N bytes"
# (measured in the plan's V0 g). The result rests on step 6 (git reads everything the scanner will read), the
# explicit tips, the scanner's exit code and its log, where an error-level line, or a line not in the form V0 g
# recorded, fails the scan.
set -eu

S=/tmp/secret-scan
RUNBOOK=docs/runbooks/secret-leak.md
FAILED="secret-scan: the scan failed, so nothing was checked. See $RUNBOOK."
FOUND="secret-scan: secrets found (listed above). See $RUNBOOK."

# Every planned exit sets outcome first. Anything else that stops the script (set -e) is a failed scan, never a
# clean one or a finding.
outcome=
# shellcheck disable=SC2329 # invoked by the EXIT trap
on_exit() {
  status=$?
  if [ -z "$outcome" ]; then
    printf 'secret-scan: an unexpected step failed (exit %s)\n%s\n' "$status" "$FAILED" >&2
    exit 2
  fi
}
trap on_exit EXIT

say() { printf 'secret-scan: %s\n' "$*" >&2; }
# fail <reason>...: print each reason, then the scan-failure line, and exit 2.
fail() {
  for reason do say "$reason"; done
  printf '%s\n' "$FAILED" >&2
  outcome=failed
  exit 2
}
# fail_file <file>: the same, with one reason per line of the file.
fail_file() {
  while IFS= read -r reason; do say "$reason"; done < "$1"
  printf '%s\n' "$FAILED" >&2
  outcome=failed
  exit 2
}
# first lines of git's stderr, for a reason
git_err() { head -n 5 "$S/git.err" | tr '\n' ' '; }

# Step 1. The environment: no system or global git configuration or attributes, no inherited GIT_* paths, and
# command-scope entries that beat every repository setting (and its includes) that could hide content from git.
unset CDPATH XDG_CONFIG_HOME
export HOME=/tmp GIT_CONFIG_NOSYSTEM=1 GIT_CONFIG_GLOBAL=/dev/null GIT_ATTR_NOSYSTEM=1 GIT_OPTIONAL_LOCKS=0
export GIT_TERMINAL_PROMPT=0
unset GIT_DIR GIT_WORK_TREE GIT_INDEX_FILE GIT_COMMON_DIR GIT_OBJECT_DIRECTORY GIT_ALTERNATE_OBJECT_DIRECTORIES
unset GIT_ATTR_SOURCE
# safe.directory: the clone may belong to another uid (CI); the data is read-only and the container offline.
# Betterleaks drops every inherited GIT_* variable, so these entries reach only this script's own git.
export GIT_CONFIG_COUNT=14
export GIT_CONFIG_KEY_0=safe.directory GIT_CONFIG_VALUE_0='*'
export GIT_CONFIG_KEY_1=core.bigFileThreshold GIT_CONFIG_VALUE_1=512m
export GIT_CONFIG_KEY_2=core.attributesFile GIT_CONFIG_VALUE_2=/dev/null
export GIT_CONFIG_KEY_3=color.ui GIT_CONFIG_VALUE_3=never
export GIT_CONFIG_KEY_4=color.diff GIT_CONFIG_VALUE_4=never
export GIT_CONFIG_KEY_5=diff.noprefix GIT_CONFIG_VALUE_5=false
export GIT_CONFIG_KEY_6=diff.mnemonicPrefix GIT_CONFIG_VALUE_6=false
export GIT_CONFIG_KEY_7=diff.srcPrefix GIT_CONFIG_VALUE_7=a/
export GIT_CONFIG_KEY_8=diff.dstPrefix GIT_CONFIG_VALUE_8=b/
export GIT_CONFIG_KEY_9=log.showSignature GIT_CONFIG_VALUE_9=false
export GIT_CONFIG_KEY_10=log.showRoot GIT_CONFIG_VALUE_10=true
export GIT_CONFIG_KEY_11=core.useReplaceRefs GIT_CONFIG_VALUE_11=false
export GIT_CONFIG_KEY_12=diff.interHunkContext GIT_CONFIG_VALUE_12=0
export GIT_CONFIG_KEY_13=core.quotePath GIT_CONFIG_VALUE_13=true

# Step 2. The arguments, checked again after make.
[ $# -ge 3 ] || fail "usage: scan.sh history|staged|push <common> <policy> [arguments]"
mode=$1
common=$2
policy=$3
shift 3
case $common in
  /work/.git | /scan) ;;
  *) fail "the git directory must be /work/.git or /scan" ;;
esac
case $policy in
  -) ;;
  *[!0-9a-f]*) fail "the policy revision must be - or exactly 40 or 64 characters of 0-9 a-f" ;;
  *)
    [ ${#policy} -eq 40 ] || [ ${#policy} -eq 64 ] ||
      fail "the policy revision must be - or exactly 40 or 64 characters of 0-9 a-f"
    ;;
esac
name=
index=
revs=
case $mode in
  history)
    [ $# -eq 0 ] || fail "history takes no further arguments"
    ;;
  staged)
    [ $# -eq 2 ] || fail "staged takes a worktree name (or -) and an index file name"
    name=$1
    index=$2
    case $name in
      -) name= ;;
      '' | . | .. | *[!A-Za-z0-9._-]*) fail "the worktree name may use only A-Z a-z 0-9 . _ - and can't be . or .." ;;
    esac
    case $index in
      index | index.lock) ;;
      next-index-*.lock)
        digits=${index#next-index-}
        digits=${digits%.lock}
        case $digits in
          '' | *[!0-9]*) fail "the index file must be index, index.lock or next-index-<digits>.lock" ;;
        esac
        ;;
      *) fail "the index file must be index, index.lock or next-index-<digits>.lock" ;;
    esac
    ;;
  push)
    [ $# -ge 1 ] || fail "push needs at least one object name"
    for rev do
      case $rev in
        '' | *[!0-9a-f]*) fail "object names may use only 0-9 a-f" ;;
      esac
    done
    revs=$*
    ;;
  *) fail "the mode must be history, staged or push" ;;
esac

# Step 3. The repository. Files that no configuration entry can override, or that the scanner would read as
# suppression entries, are refused, and every offender is named in one run.
{ [ -f "$common/HEAD" ] && [ -d "$common/objects" ]; } || fail "$common is not a git directory (no HEAD or objects)"
[ ! -e "$common/shallow" ] || fail "shallow clone: the full history isn't here"
gitdir=$common
if [ -n "$name" ]; then
  gitdir=$common/worktrees/$name
  { [ -f "$gitdir/HEAD" ] && [ -f "$gitdir/commondir" ]; } || fail "$gitdir is not a worktree of $common"
  resolved=$(cd "$gitdir" && cd "$(cat commondir)" && pwd -P) || fail "$gitdir/commondir can't be resolved"
  [ "$resolved" = "$(cd "$common" && pwd -P)" ] || fail "$gitdir/commondir doesn't point to $common"
fi
rm -rf "$S"
mkdir -p "$S"
: > "$S/problems"
if [ -e "$common/info/attributes" ] || [ -L "$common/info/attributes" ]; then
  awk '!/^[[:space:]]*(#|$)/ { bad = 1 } END { exit bad }' "$common/info/attributes" ||
    echo "$common/info/attributes holds attribute rules, which would hide content from the scan;" \
      "see $RUNBOOK" >> "$S/problems"
fi
if [ -e "$common/info/grafts" ] || [ -L "$common/info/grafts" ]; then
  echo "$common/info/grafts exists, and git would graft commits or print its hint into the scan;" \
    "see $RUNBOOK" >> "$S/problems"
fi
for file in "$common/.gitleaksignore" "$common/.betterleaksignore"; do
  if [ -e "$file" ] || [ -L "$file" ]; then
    echo "$file exists, and the scanner would read it as suppression entries; see $RUNBOOK" >> "$S/problems"
  fi
done
if [ "$common" = /work/.git ]; then
  for file in /work/.gitleaksignore /work/.betterleaksignore; do
    if [ -e "$file" ] || [ -L "$file" ]; then
      echo "$file exists at the work-tree root, where it could suppress findings; see $RUNBOOK" >> "$S/problems"
    fi
  done
fi
[ ! -s "$S/problems" ] || fail_file "$S/problems"

# Step 4. The shim: a linked worktree in /tmp whose objects, refs and configuration are the common directory's, so
# this script's git reads exactly the right HEAD and index from read-only mounts. Only this script's git uses it.
mkdir -p "$S/gd" "$S/wt"
cp "$gitdir/HEAD" "$S/gd/HEAD"
printf '%s\n' "$common" > "$S/gd/commondir"
if [ "$mode" = staged ]; then
  [ -f "$gitdir/$index" ] || fail "the index file $gitdir/$index doesn't exist"
  cp "$gitdir/$index" "$S/gd/index"
fi
printf 'gitdir: %s\n' "$S/gd" > "$S/wt/.git"
if [ "$mode" = staged ]; then
  # An empty .gitattributes at the path of every .gitattributes in the index, so no committed attribute applies.
  git -C "$S/wt" ls-files -z > "$S/files" 2> "$S/git.err" || fail "git can't list the index: $(git_err)"
  [ ! -s "$S/git.err" ] || fail "git wrote to stderr while listing the index: $(git_err)"
  # xargs -0 passes every path as one argument, so any name works and none is evaluated.
  cat > "$S/attrs.sh" << 'SH'
base=$1
shift
for p do
  case /$p in
    */.gitattributes)
      d=${p%/*}
      if [ "$d" != "$p" ]; then mkdir -p -- "$base/$d"; fi
      : > "$base/$p"
      ;;
  esac
done
SH
  xargs -0 -r sh "$S/attrs.sh" "$S/wt" < "$S/files" || fail "can't make the empty .gitattributes files"
  rm -f "$S/files"
fi

# Step 5. Check the shim, add the empty attr.tree, and resolve the tips as object IDs, with replace refs ignored.
seen=$(git -C "$S/wt" rev-parse --git-common-dir 2> "$S/git.err") || fail "git can't read the shim: $(git_err)"
[ "$seen" = "$common" ] || fail "the shim's common directory is $seen, not $common"
if [ "$mode" = push ]; then
  for rev in $revs; do
    git -C "$S/wt" cat-file -e "$rev" 2> /dev/null || fail "object $rev isn't in $common"
  done
fi
empty_tree=$(git -C "$S/wt" hash-object -t tree /dev/null) || fail "git can't hash the empty tree"
case $empty_tree in
  '' | *[!0-9a-f]*) fail "unexpected empty-tree ID" ;;
esac
export GIT_CONFIG_KEY_14=attr.tree GIT_CONFIG_VALUE_14="$empty_tree" GIT_CONFIG_COUNT=15

# The policy revision: local main by default (none if it doesn't resolve), or the explicit argument, which must
# resolve. Every change to local main is a reviewed squash merge, so no unreviewed policy change applies to the scan
# of the commits that carry it.
if [ "$policy" = - ]; then
  policy_rev=$(git -C "$S/wt" rev-parse --verify --quiet 'refs/heads/main^{commit}' 2> "$S/git.err") || policy_rev=
else
  policy_rev=$(git -C "$S/wt" rev-parse --verify --quiet "$policy^{commit}" 2> "$S/git.err") ||
    fail "the policy revision $policy isn't a commit in $common"
fi
[ ! -s "$S/git.err" ] || fail "git wrote to stderr while resolving the policy revision: $(git_err)"
case $policy_rev in
  *[!0-9a-f]*) fail "unexpected policy revision" ;;
esac
# The policy files from that revision, into a private folder: each must be a plain file (mode 100644) there, or
# absent. With none, the scanner gets the bundled rules only and no ignore file.
mkdir -m 700 "$S/policy"
for name in betterleaks.toml .betterleaksignore; do
  [ -n "$policy_rev" ] || break
  path=tools/secret-scan/$name
  git -C "$S/wt" ls-tree "$policy_rev" -- "$path" > "$S/entry" 2> "$S/git.err" ||
    fail "git can't read $path at the policy revision $policy_rev: $(git_err)"
  [ ! -s "$S/git.err" ] || fail "git wrote to stderr while reading $path at the policy revision: $(git_err)"
  [ -s "$S/entry" ] || continue
  entry_mode='' entry_type='' entry_object='' entry_path=''
  IFS=' 	' read -r entry_mode entry_type entry_object entry_path < "$S/entry"
  { [ "$(grep -c '' "$S/entry")" -eq 1 ] && [ "$entry_mode" = 100644 ] && [ "$entry_type" = blob ] &&
    [ "$entry_path" = "$path" ] && [ -n "$entry_object" ]; } ||
    fail "$path at the policy revision $policy_rev isn't a plain file (mode 100644)"
  git -C "$S/wt" show "$policy_rev:$path" > "$S/policy/$name" 2> "$S/git.err" ||
    fail "git can't read $path at the policy revision $policy_rev: $(git_err)"
  [ ! -s "$S/git.err" ] || fail "git wrote to stderr while reading $path at the policy revision: $(git_err)"
done
rm -f "$S/entry"
if [ ! -f "$S/policy/betterleaks.toml" ]; then
  printf '[extend]\nuseDefault = true\n' > "$S/policy/betterleaks.toml"
fi
policy_name=${policy_rev:-none}

opts="--full-history --diff-filter=uxdb --diff-merges=first-parent --no-textconv --no-ext-diff"
case $mode in
  history)
    git -C "$S/wt" rev-list --all --no-walk > "$S/tips" 2> "$S/git.err" || fail "git can't list the tips: $(git_err)"
    ;;
  push)
    git -C "$S/wt" for-each-ref --format='%(objectname)' refs/remotes/ > "$S/tips" 2> "$S/git.err" ||
      fail "git can't list the remote-tracking refs: $(git_err)"
    ;;
  staged)
    : > "$S/tips"
    ;;
esac
[ ! -s "$S/git.err" ] || fail "git wrote to stderr while listing the tips: $(git_err)"
if grep -q '[^0-9a-f]' "$S/tips"; then fail "a tip isn't an object ID"; fi
tips=$(sort -u "$S/tips" | tr '\n' ' ')
# No trailing blank, so the scanner's --log-opts and step 6's git get exactly the same words.
tips=${tips% }
case $mode in
  history)
    if [ -z "$tips" ]; then
      say "history of $common (every ref and worktree HEAD), policy $policy_name: 0 commits with added lines"
      outcome=clean
      exit 0
    fi
    opts="$opts $tips"
    ;;
  push)
    opts="$opts $revs"
    if [ -n "$tips" ]; then opts="$opts --not $tips"; fi
    ;;
esac

# Step 6. Prove git can read everything the scanner will read: the scanner's own git command, which must exit 0
# with nothing on stderr. In the staged mode, also extract the added lines for the scanner.
if [ "$mode" = staged ]; then
  git -C "$S/wt" diff -U0 --no-ext-diff --staged . > "$S/patch" 2> "$S/git.err" ||
    fail "git can't diff the staged changes: $(git_err)"
  [ ! -s "$S/git.err" ] || fail "git wrote to stderr while diffing the staged changes: $(git_err)"
  # The added lines of each file go to staged/<path>, each at its line number in the staged file, with blank
  # lines elsewhere. File headers are read only before a file's first hunk; inside a hunk, exactly the lines its
  # header announces are read, and "\ No newline at end of file" lines are skipped. mode=check validates the
  # whole patch and lists the files, their folders and every refused path; mode=write writes the files.
  cat > "$S/extract.awk" << 'AWK'
function fail(m) { print "err " m; failed = 1; exit 1 }
function setpath(p,    q, n, i, parts, ok) {
  path = ""; skip = 0
  if (p == "/dev/null") return
  q = p; sub(/\t$/, "", q)
  if (substr(q, 1, 2) != "b/") { print "bad " q; skip = 1; return }
  q = substr(q, 3)
  ok = (q ~ /^[A-Za-z0-9._\/-]+$/) && (q !~ /^[-\/]/) && (q !~ /\/$/)
  n = split(q, parts, "/")
  for (i = 1; i <= n; i++) if (parts[i] == "" || parts[i] == "." || parts[i] == "..") ok = 0
  if (!ok) { print "bad " q; skip = 1; return }
  if (q == ".gitleaksignore" || q == ".betterleaksignore") { print "ign " q; skip = 1; return }
  if (q in seen) fail("the path " q " appears twice")
  seen[q] = 1; path = q; written = 0
}
function hunk(    a, o, nw) {
  if ($2 !~ /^-[0-9]+(,[0-9]+)?$/ || $3 !~ /^\+[0-9]+(,[0-9]+)?$/) fail("unexpected hunk header at patch line " NR)
  o = substr($2, 2); nw = substr($3, 2)
  if (index(o, ",")) { split(o, a, ","); old = a[2] + 0 } else old = 1
  if (index(nw, ",")) { split(nw, a, ","); new = a[2] + 0; line = a[1] + 0 } else { new = 1; line = nw + 0 }
  if (new > 0 && path == "" && !skip) fail("added lines without a file header at patch line " NR)
  state = (old == 0 && new == 0) ? 3 : 2
}
function emit(n, text) {
  if (n <= written) fail("lines out of order at patch line " NR)
  if (mode == "check") { files[path] = 1; written = n; return }
  if (out == "") out = D "/" path
  while (written < n - 1) { print "" > out; written++ }
  print text > out; written = n
}
function closeout() { if (out != "") { close(out); out = "" } }
BEGIN { state = 0 }
/^diff --git / {
  if (state == 2) fail("a hunk ends early at patch line " NR)
  closeout(); state = 1; path = ""; skip = 0; next
}
state == 0 { fail("unexpected line before the first file at patch line " NR) }
state == 1 {
  if (substr($0, 1, 3) == "@@ ") { hunk(); next }
  if (substr($0, 1, 4) == "+++ ") setpath(substr($0, 5))
  next
}
state == 3 {
  if (substr($0, 1, 1) == "\\") next
  if (substr($0, 1, 3) == "@@ ") { hunk(); next }
  fail("unexpected line after a hunk at patch line " NR)
}
state == 2 {
  c = substr($0, 1, 1)
  if (c == "\\") next
  if (c == "-") { if (old <= 0) fail("too many removed lines at patch line " NR); old-- }
  else if (c == "+") {
    if (new <= 0) fail("too many added lines at patch line " NR)
    if (!skip) emit(line, substr($0, 2))
    line++; new--
  }
  else if (c == " ") {
    if (old <= 0 || new <= 0) fail("too many context lines at patch line " NR)
    old--; new--; line++
  }
  else fail("unexpected line in a hunk at patch line " NR)
  if (old == 0 && new == 0) state = 3
}
END {
  if (failed) exit 1
  if (state == 2) { print "err the patch ends inside a hunk"; exit 1 }
  closeout()
  if (mode == "check") for (f in files) { print "file " f; d = f; if (sub(/\/[^\/]*$/, "", d)) print "dir " d }
}
AWK
  mkdir -p "$S/staged"
  awk -v mode=check -f "$S/extract.awk" "$S/patch" > "$S/plan" || grep -q '^err ' "$S/plan" ||
    echo "err the patch couldn't be read" >> "$S/plan"
  while IFS= read -r entry; do
    case $entry in
      'err '*)
        echo "the staged patch can't be read: ${entry#err }"
        ;;
      'bad '*)
        echo "the staged path ${entry#bad } uses a character or name the scan can't take (only A-Z a-z 0-9 . _ - /," \
          "no empty, . or .. part, not starting with - or /): rename the file; see $RUNBOOK"
        ;;
      'ign '*)
        echo "the change adds or changes ${entry#ign } at the top of the repository, which the scanner would read" \
          "as suppression entries: take it out of the change (suppression lives only in" \
          "tools/secret-scan/.betterleaksignore); see $RUNBOOK"
        ;;
    esac
  done < "$S/plan" > "$S/problems"
  [ ! -s "$S/problems" ] || fail_file "$S/problems"
  grep '^dir ' "$S/plan" | cut -c5- | sort -u | tr '\n' '\0' > "$S/dirs" || true
  (cd "$S/staged" && xargs -0 -r mkdir -p -- < "$S/dirs") || fail "can't make the folders for the extracted files"
  awk -v mode=write -v D="$S/staged" -f "$S/extract.awk" "$S/patch" > "$S/written" ||
    fail "the added lines couldn't be extracted"
  count=$(grep -c '^file ' "$S/plan" || true)
  rm -f "$S/patch"
  # Step 7.
  where=$gitdir
  say "staged changes of $where ($index), policy $policy_name: $count files with added lines"
  if [ "$count" -eq 0 ]; then
    outcome=clean
    exit 0
  fi
else
  # shellcheck disable=SC2086 # $opts holds fixed options and checked object IDs, split into words on purpose
  git -C "$S/wt" log -p -U0 $opts > "$S/patch" 2> "$S/git.err" || fail "git log failed: $(git_err)"
  [ ! -s "$S/git.err" ] || fail "git log wrote to stderr: $(git_err)"
  # The expected count, for evidence: commits with at least one added line inside a hunk.
  count=$(awk '/^commit [0-9a-f]+/ { c = $2; h = 0; next }
    /^diff / { h = 0; next }
    /^@@/ { h = 1; next }
    h && /^\+/ { if (!(c in s)) { s[c] = 1; n++ } }
    END { print n + 0 }' "$S/patch")
  rm -f "$S/patch"
  # Step 7.
  if [ "$mode" = history ]; then
    say "history of $common (every ref and worktree HEAD), policy $policy_name: $count commits with added lines"
  else
    say "commits to push in $common (not on any remote-tracking ref), policy $policy_name:" \
      "$count commits with added lines"
  fi
fi

# Step 8. The scanner, by name on the image's PATH. Its configuration and suppression entries are only the policy
# copies of step 5: the bundled rules (useDefault) plus the reviewed allowlists, and the reviewed ignore entries.
# Steps 3 and 6 keep ignore files away from the scanner's source. The staged scan logs at debug level, because a
# skipped binary-looking file shows only there; its debug lines stay in the container.
set -- --no-banner --no-color --redact=100 --ignore-gitleaks-allow --gitleaks-ignore-path=/tmp/secret-scan/policy \
  --config=/tmp/secret-scan/policy/betterleaks.toml --report-format=template \
  --report-template=/work/tools/secret-scan/report.tmpl --report-path=- --exit-code=3
set +e
if [ "$mode" = staged ]; then
  (cd "$S/staged" && betterleaks dir . "$@" --log-level=debug) > "$S/report" 2> "$S/scanner.log"
else
  betterleaks git "$common" "$@" "--log-opts=$opts" > "$S/report" 2> "$S/scanner.log"
fi
rc=$?
set -e
cat "$S/report"

# Step 9. Decide. Colour codes are stripped first. A log line is in the form V0 g recorded, "<h:mm>AM|PM <LVL> ...";
# ERR, FTL and PNC lines, and any line not in that form, count as errors, so a change in the log format fails
# closed. Debug lines are kept back; a debug "skipping binary file" line names a file the scanner didn't read.
esc=$(printf '\033')
sed "s/${esc}\[[0-9;]*[A-Za-z]//g" "$S/scanner.log" | awk -v out="$S/log.out" -v sum="$S/log.sum" '
  $0 == "" { next }
  /^[0-9][0-9]?:[0-9][0-9](AM|PM) (TRC|DBG|INF|WRN|ERR|FTL|PNC)( |$)/ {
    if ($2 == "DBG" || $2 == "TRC") {
      if ($3 == "skipping" && $4 == "binary" && $5 == "file") {
        p = "(unnamed)"
        for (i = 6; i <= NF; i++) if (substr($i, 1, 5) == "path=") p = substr($i, 6)
        print "skip " p > sum
      }
      next
    }
    print > out
    if ($2 == "ERR" || $2 == "FTL" || $2 == "PNC") print "error" > sum
    next
  }
  { print > out; print "error" > sum }
  END { printf "" > out; printf "" > sum }'
cat "$S/log.out" >&2
reports=$(grep -c . "$S/report" || true)
errors=$(grep -c '^error$' "$S/log.sum" || true)
skips=$(grep -c '^skip ' "$S/log.sum" || true)
: > "$S/problems"
[ "$rc" -eq 0 ] || [ "$rc" -eq 3 ] || echo "the scanner exited $rc" >> "$S/problems"
[ "$errors" -eq 0 ] || echo "the scanner logged $errors error-level or unrecognised lines (above)" >> "$S/problems"
grep '^skip ' "$S/log.sum" | while IFS= read -r entry; do
  echo "the scanner skipped ${entry#skip } as a binary file, so it wasn't read: change the start of the file," \
    "or keep it out of git; see $RUNBOOK"
done >> "$S/problems"
if [ "$reports" -gt 0 ] && { [ "$rc" -eq 3 ] || [ "$rc" -eq 1 ]; }; then
  printf '%s\n' "$FOUND" >&2
  if [ "$rc" -eq 1 ] || [ "$errors" -gt 0 ] || [ "$skips" -gt 0 ]; then
    while IFS= read -r reason; do say "$reason"; done < "$S/problems"
    printf '%s\n' "$FAILED" >&2
  fi
  outcome=found
  exit 1
fi
if [ "$rc" -eq 0 ] && [ "$reports" -eq 0 ] && [ "$errors" -eq 0 ] && [ "$skips" -eq 0 ]; then
  outcome=clean
  exit 0
fi
[ "$rc" -ne 3 ] || [ "$reports" -gt 0 ] || echo "the scanner exited 3 but reported no finding" >> "$S/problems"
[ "$rc" -ne 0 ] || [ "$reports" -eq 0 ] || echo "the scanner reported findings but exited 0" >> "$S/problems"
[ -s "$S/problems" ] || echo "the scanner's result doesn't match a clean scan" >> "$S/problems"
fail_file "$S/problems"
