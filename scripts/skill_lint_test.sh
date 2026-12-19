#!/usr/bin/env bash
# Lints every skills/*/SKILL.md: frontmatter, no personal strings,
# no em/en dashes or curly quotes, and coderev commands that exist.
set -euo pipefail

ROOT="$(cd "$(dirname "$0")/.." && pwd)"

fail() { echo "FAIL $1 [$2]: $3" >&2; exit 1; }
ok() { echo "ok $1 $2"; }

# UTF-8 bytes for en dash, em dash, curly single and double quotes.
# Matched byte-wise in the C locale so this script stays ASCII.
TYPO=$'\xe2\x80[\x93\x94\x98\x99\x9c\x9d]'

# mention|pattern: a "coderev <sub>" mention must have a matching definition in cmd/coderev/*.go
CMDS='coderev pr payload|Use:[[:space:]]+"payload
coderev pr preview|Use:[[:space:]]+"preview
coderev graph|Use:[[:space:]]+"graph
coderev review|func newReviewCmd'

check_file() {
  local f="$1" rel name fm name_val desc_ok s mention pattern
  rel="${f#"$ROOT"/}"
  name="$(basename "$(dirname "$f")")"

  # 1. frontmatter: line 1 is ---, name matches folder, description non-empty
  [ "$(head -n 1 "$f")" = "---" ] || fail "$rel" frontmatter "line 1 is not ---"
  fm="$(awk 'NR==1{next} /^---[[:space:]]*$/{exit} {print}' "$f")"
  name_val="$(awk '/^name:/{sub(/^name:[[:space:]]*/,""); print; exit}' <<<"$fm")"
  [ "$name_val" = "$name" ] || fail "$rel" frontmatter "name '$name_val' does not match folder '$name'"
  desc_ok="$(awk '
    /^description:/ { d=1; rest=$0; sub(/^description:[[:space:]]*/,"",rest);
                      if (rest!="" && rest!="|" && rest!=">") ok=1; next }
    d && /^[^[:space:]]/ { d=0 }
    d && !/^[[:space:]]*$/ { ok=1 }
    END { print ok+0 }' <<<"$fm")"
  [ "$desc_ok" = "1" ] || fail "$rel" frontmatter "description is empty or missing"
  ok frontmatter "$rel"

  # 2. no personal strings (case-insensitive)
  for s in srivastava-ami Downloads Amit helpshift cmux ami-codereview; do
    if grep -qiF "$s" "$f"; then
      fail "$rel" personal-strings "found '$s'"
    fi
  done
  ok personal-strings "$rel"

  # 3. no em/en dashes, no curly quotes
  if LC_ALL=C grep -qE "$TYPO" "$f"; then
    fail "$rel" typography "em/en dash or curly quote present"
  fi
  ok typography "$rel"

  # 4. every mentioned coderev subcommand exists in cmd/coderev
  while IFS='|' read -r mention pattern; do
    if grep -qF "$mention" "$f"; then
      grep -qE "$pattern" "$ROOT"/cmd/coderev/*.go \
        || fail "$rel" coderev-commands "'$mention' has no definition in cmd/coderev/*.go"
    fi
  done <<<"$CMDS"
  ok coderev-commands "$rel"
}

shopt -s nullglob
files=("$ROOT"/skills/*/SKILL.md)
shopt -u nullglob
[ "${#files[@]}" -gt 0 ] || fail "skills/" discovery "no skills/*/SKILL.md found"

for f in "${files[@]}"; do
  check_file "$f"
done

echo "PASS"
