#!/usr/bin/env bash
# ensure-coderev.sh — SessionStart hook: make sure a coderev binary matching the plugin version is available.
# Prints nothing on stdout (installer output goes to stderr). Never blocks the session.
#
# Env:
#   CLAUDE_PLUGIN_ROOT   plugin directory (required); version read from .claude-plugin/plugin.json
#   CLAUDE_PLUGIN_DATA   persistent data dir (required); coderev installs to <dir>/bin/coderev
#   CLAUDE_ENV_FILE      optional; PATH export line is appended once when the data bin is used
#   CODEREV_INSTALLER    installer override (default: <plugin>/scripts/install.sh; used by tests)

set -euo pipefail

: "${CLAUDE_PLUGIN_ROOT:?CLAUDE_PLUGIN_ROOT is required}"
: "${CLAUDE_PLUGIN_DATA:?CLAUDE_PLUGIN_DATA is required}"
INSTALLER="${CODEREV_INSTALLER:-${CLAUDE_PLUGIN_ROOT}/scripts/install.sh}"
DATA_BIN="${CLAUDE_PLUGIN_DATA}/bin/coderev"

WANT="$(sed -n 's/.*"version"[[:space:]]*:[[:space:]]*"\([^"]*\)".*/\1/p' \
  "${CLAUDE_PLUGIN_ROOT}/.claude-plugin/plugin.json" 2>/dev/null | head -n 1 || true)"
if [[ -z "${WANT}" ]]; then
  echo "ensure-coderev: no version found in ${CLAUDE_PLUGIN_ROOT}/.claude-plugin/plugin.json" >&2
  exit 0
fi

# have_version <bin> — print the version number (no leading v), or nothing if the command fails.
have_version() {
  local out
  out="$("$1" --version 2>/dev/null || true)"
  printf '%s\n' "${out}" | sed -n 's/.*version v\{0,1\}\([0-9][0-9.]*\).*/\1/p' | head -n 1
}

# newer_or_equal <a> <b> — true when a >= b.
newer_or_equal() {
  [[ "$(printf '%s\n%s\n' "$2" "$1" | sort -V | head -n 1)" == "$2" ]]
}

# export_path — append the PATH line to CLAUDE_ENV_FILE once, if the env file is configured.
export_path() {
  [[ -n "${CLAUDE_ENV_FILE:-}" ]] || return 0
  local line="export PATH=\"${CLAUDE_PLUGIN_DATA}/bin:\$PATH\""
  if [[ -f "${CLAUDE_ENV_FILE}" ]] && grep -qxF -- "${line}" "${CLAUDE_ENV_FILE}"; then
    return 0
  fi
  printf '%s\n' "${line}" >> "${CLAUDE_ENV_FILE}"
}

# 1. coderev on PATH is new enough: nothing to do.
if newer_or_equal "$(have_version coderev)" "${WANT}"; then
  exit 0
fi

# 2. A previously installed copy in the plugin data dir is new enough: reuse it.
if [[ -e "${DATA_BIN}" ]] && newer_or_equal "$(have_version "${DATA_BIN}")" "${WANT}"; then
  export_path
  exit 0
fi

# 3. Install the matching release into the plugin data dir.
if ! bash "${INSTALLER}" --prefix "${CLAUDE_PLUGIN_DATA}" --version "v${WANT}" --no-deps >&2; then
  echo "ensure-coderev: could not install coderev v${WANT}; run scripts/install.sh manually" >&2
  exit 0
fi
export_path
