#!/usr/bin/env bash
# Validates the Claude Code plugin manifests in .claude-plugin/.
set -euo pipefail

ROOT="$(cd "$(dirname "$0")/.." && pwd)"
PLUGIN="$ROOT/.claude-plugin/plugin.json"
MARKET="$ROOT/.claude-plugin/marketplace.json"

fail() { echo "FAIL $1" >&2; exit 1; }

# 1. both files are valid JSON
jq -e . "$PLUGIN" >/dev/null || fail "plugin.json is not valid JSON"
jq -e . "$MARKET" >/dev/null || fail "marketplace.json is not valid JSON"
echo "ok valid-json"

# 2. plugin.json name and semver version
name="$(jq -r '.name // ""' "$PLUGIN")"
[ -n "$name" ] || fail "plugin.json .name is empty"
echo "ok plugin-name"

version="$(jq -r '.version // ""' "$PLUGIN")"
[[ "$version" =~ ^[0-9]+\.[0-9]+\.[0-9]+$ ]] || fail "plugin.json .version '$version' is not X.Y.Z"
echo "ok plugin-version"

# 3. marketplace.json structure and cross-reference to plugin.json
jq -e '.name and .owner.name' "$MARKET" >/dev/null || fail "marketplace.json missing .name or .owner.name"
echo "ok marketplace-fields"

src="$(jq -r '.plugins[0].source // ""' "$MARKET")"
[ "$src" = "./" ] || fail "marketplace.json .plugins[0].source is '$src', want './'"
mname="$(jq -r '.plugins[0].name // ""' "$MARKET")"
[ "$mname" = "$name" ] || fail "marketplace.json .plugins[0].name '$mname' != plugin.json .name '$name'"
echo "ok marketplace-plugin-entry"

# 4. no plugin entry carries a version key (plugin.json is the single source)
if jq -e '.plugins[] | select(has("version"))' "$MARKET" >/dev/null; then
  fail "marketplace.json plugin entry must not contain 'version'"
fi
echo "ok marketplace-no-version"

# 5. no top-level bin/ (claude.ai org sync rejects it)
# tracked files only: `make build` writes a gitignored ./bin/coderev
[ -z "$(git -C "$ROOT" ls-files bin)" ] || fail "top-level bin/ is tracked; claude.ai org sync rejects it"
echo "ok no-top-level-bin"

echo "PASS"
