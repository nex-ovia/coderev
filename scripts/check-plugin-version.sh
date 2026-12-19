#!/usr/bin/env bash
# check-plugin-version.sh — fail unless .claude-plugin/plugin.json .version matches a release tag.
# Keeps the Claude Code plugin and the coderev binary on the same version.
#
# Usage:
#   bash scripts/check-plugin-version.sh v1.2.3
#
# Env:
#   PLUGIN_JSON   manifest path (default: <repo>/.claude-plugin/plugin.json)
#
# Exit: 0 match, 1 mismatch, 2 invalid tag.

set -euo pipefail

root="$(cd "$(dirname "$0")/.." && pwd)"
manifest="${PLUGIN_JSON:-$root/.claude-plugin/plugin.json}"

tag="${1:-}"
re='^v?([0-9]+\.[0-9]+\.[0-9]+)(-[0-9A-Za-z.-]+)?$'
if [[ ! "$tag" =~ $re ]]; then
  echo "invalid tag '${tag}': want vMAJOR.MINOR.PATCH with optional -suffix" >&2
  exit 2
fi
# Pre-release suffixes are ignored: only MAJOR.MINOR.PATCH is compared.
core="${BASH_REMATCH[1]}"

have="$(jq -r '.version' "$manifest")"

if [[ "$have" == "$core" ]]; then
  echo "ok plugin.json version ${have} matches tag ${tag}"
  exit 0
fi

echo "plugin.json version ${have} does not match tag ${tag}; bump .claude-plugin/plugin.json in the release PR" >&2
exit 1
