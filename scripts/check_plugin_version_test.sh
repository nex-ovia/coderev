#!/usr/bin/env bash
# check_plugin_version_test.sh — tests for check-plugin-version.sh. No network.
set -euo pipefail

root="$(cd "$(dirname "$0")/.." && pwd)"
script="$root/scripts/check-plugin-version.sh"
real="$root/.claude-plugin/plugin.json"

tmp="$(mktemp -d)"
trap 'rm -rf "$tmp"' EXIT

manifest="$tmp/plugin.json"
printf '{"name":"coderev","version":"1.2.3"}\n' > "$manifest"

# check <case> <want_rc> <want_substr|""> <cmd...>
# Runs cmd, captures combined output, asserts exit code and optional substring.
check() {
  local name="$1" want_rc="$2" want_sub="$3"
  shift 3
  local out rc=0
  out="$("$@" 2>&1)" || rc=$?
  if [[ "$rc" != "$want_rc" ]]; then
    echo "FAIL $name: exit $rc, want $want_rc" >&2
    echo "$out" >&2
    exit 1
  fi
  if [[ -n "$want_sub" && "$out" != *"$want_sub"* ]]; then
    echo "FAIL $name: output missing '$want_sub'" >&2
    echo "$out" >&2
    exit 1
  fi
  echo "ok $name"
}

run() { PLUGIN_JSON="$manifest" bash "$script" "$1"; }

check "tag v1.2.3 matches" 0 "" run v1.2.3
check "tag 1.2.3 matches without v" 0 "" run 1.2.3
check "tag v1.2.4 mismatches" 1 "does not match" run v1.2.4
check "tag v1.2.3-rc.1 compares core only" 0 "" run v1.2.3-rc.1
check "tag latest is rejected" 2 "invalid tag" run latest

# real repo manifest, default path (PLUGIN_JSON unset)
real_tag="v$(jq -r .version "$real")"
check "real manifest matches $real_tag" 0 "" bash -c 'unset PLUGIN_JSON; exec bash "$1" "$2"' _ "$script" "$real_tag"

echo "PASS"
