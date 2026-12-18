#!/usr/bin/env bash
# ensure_coderev_test.sh — offline tests for scripts/ensure-coderev.sh
# The installer is replaced by a stub via CODEREV_INSTALLER; nothing touches the network.
# Each case runs the hook under `env -i` with a controlled PATH.

set -euo pipefail

# ── helpers ──────────────────────────────────────────────────────────────────
fail() { echo "FAIL: $*" >&2; exit 1; }

# ── setup ────────────────────────────────────────────────────────────────────
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
ENSURE="${HERE}/ensure-coderev.sh"
HOOKS="${HERE}/../hooks/hooks.json"
BASH_BIN="$(command -v bash)"
WORK="$(mktemp -d)"
trap 'rm -rf "${WORK}"' EXIT

# fake plugin root: only plugin.json is needed; the installer is a stub
PLUGIN="${WORK}/plugin"
mkdir -p "${PLUGIN}/.claude-plugin"
printf '{\n  "name": "coderev",\n  "version": "1.2.3"\n}\n' > "${PLUGIN}/.claude-plugin/plugin.json"

# stub installer: logs its args, creates <prefix>/bin/coderev; exits 1 when STUB_FAIL=1
STUB_INSTALLER="${WORK}/stub-install.sh"
cat > "${STUB_INSTALLER}" <<'EOF'
#!/usr/bin/env bash
set -euo pipefail
echo "$*" >> "${STUB_LOG}"
[[ "${STUB_FAIL:-0}" == 1 ]] && exit 1
prefix=""
while [[ $# -gt 0 ]]; do
  case "$1" in
    --prefix) prefix="$2"; shift 2 ;;
    *)        shift ;;
  esac
done
mkdir -p "${prefix}/bin"
printf '#!/usr/bin/env bash\necho "coderev version v1.2.3"\n' > "${prefix}/bin/coderev"
chmod +x "${prefix}/bin/coderev"
EOF

# make_coderev <dir> <version> — stub coderev binary reporting <version>
make_coderev() {
  mkdir -p "$1"
  printf '#!/usr/bin/env bash\necho "coderev version v%s"\n' "$2" > "$1/coderev"
  chmod +x "$1/coderev"
}

# run_hook <case-dir> <PATH> — run the hook with a clean environment; stdout is returned, stderr goes to <case-dir>/err
run_hook() {
  env -i PATH="$2" \
    CLAUDE_PLUGIN_ROOT="${PLUGIN}" \
    CLAUDE_PLUGIN_DATA="$1/data" \
    CLAUDE_ENV_FILE="$1/env" \
    CODEREV_INSTALLER="${STUB_INSTALLER}" \
    STUB_LOG="$1/install.log" \
    STUB_FAIL="${STUB_FAIL:-0}" \
    "${BASH_BIN}" "${ENSURE}" 2>"$1/err"
}

# path_line <data-dir> — the exact PATH line the hook must write
path_line() { printf 'export PATH="%s/bin:$PATH"' "$1"; }

# ── a. coderev on PATH matches => no install, env file untouched ─────────────
C="${WORK}/a"; mkdir -p "${C}"
make_coderev "${C}/sys" 1.2.3
out="$(run_hook "${C}" "${C}/sys:/usr/bin:/bin")" || fail "a: hook exited nonzero"
[[ -z "${out}" ]] || fail "a: hook wrote to stdout"
[[ ! -e "${C}/install.log" ]] || fail "a: installer was called"
[[ ! -e "${C}/env" ]] || fail "a: env file was touched"
echo "ok a"

# ── b. coderev on PATH older => install with matching version, PATH line written once ──
C="${WORK}/b"; mkdir -p "${C}"
make_coderev "${C}/sys" 1.2.2
out="$(run_hook "${C}" "${C}/sys:/usr/bin:/bin")" || fail "b: hook exited nonzero"
[[ -z "${out}" ]] || fail "b: hook wrote to stdout"
grep -q -- "--version v1.2.3" "${C}/install.log" || fail "b: installer not called with --version v1.2.3"
grep -q -- "--prefix ${C}/data" "${C}/install.log" || fail "b: installer not called with --prefix <data>"
count="$(grep -cxF -- "$(path_line "${C}/data")" "${C}/env" || true)"
[[ "${count}" == 1 ]] || fail "b: expected 1 PATH line, got ${count}"
echo "ok b"

# ── c. same setup run twice => PATH line still appears exactly once ──────────
C="${WORK}/c"; mkdir -p "${C}"
make_coderev "${C}/sys" 1.2.2
run_hook "${C}" "${C}/sys:/usr/bin:/bin" || fail "c: first run exited nonzero"
out="$(run_hook "${C}" "${C}/sys:/usr/bin:/bin")" || fail "c: second run exited nonzero"
[[ -z "${out}" ]] || fail "c: hook wrote to stdout"
count="$(grep -cxF -- "$(path_line "${C}/data")" "${C}/env" || true)"
[[ "${count}" == 1 ]] || fail "c: expected 1 PATH line after two runs, got ${count}"
echo "ok c"

# ── d. no coderev on PATH => install ─────────────────────────────────────────
C="${WORK}/d"; mkdir -p "${C}/empty"
if (PATH="${C}/empty:/usr/bin:/bin"; command -v coderev >/dev/null 2>&1); then
  fail "d: coderev is still reachable on the test PATH"
fi
out="$(run_hook "${C}" "${C}/empty:/usr/bin:/bin")" || fail "d: hook exited nonzero"
[[ -z "${out}" ]] || fail "d: hook wrote to stdout"
grep -q -- "--version v1.2.3" "${C}/install.log" || fail "d: installer was not called"
echo "ok d"

# ── e. installer fails => hook still exits 0 ─────────────────────────────────
C="${WORK}/e"; mkdir -p "${C}/empty"
rc=0
STUB_FAIL=1 run_hook "${C}" "${C}/empty:/usr/bin:/bin" || rc=$?
[[ "${rc}" -eq 0 ]] || fail "e: hook exited ${rc} when installer failed"
grep -q "warning\|could not install" "${C}/err" || fail "e: no warning on stderr"
echo "ok e"

# ── hooks.json ───────────────────────────────────────────────────────────────
python3 -m json.tool < "${HOOKS}" >/dev/null || fail "hooks/hooks.json is not valid JSON"
grep -q "scripts/ensure-coderev.sh" "${HOOKS}" || fail "hooks/hooks.json does not reference scripts/ensure-coderev.sh"
echo "ok hooks.json"

echo "PASS"
