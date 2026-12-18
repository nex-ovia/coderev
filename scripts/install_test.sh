#!/usr/bin/env bash
# install_test.sh — offline tests for scripts/install.sh
# Every download goes through a stub CODEREV_FETCH command; nothing touches the network.

set -euo pipefail

# ── helpers ──────────────────────────────────────────────────────────────────
fail() { echo "FAIL: $*" >&2; exit 1; }

sha256_of() {
  if command -v sha256sum &>/dev/null; then
    sha256sum "$1" | awk '{print $1}'
  else
    shasum -a 256 "$1" | awk '{print $1}'
  fi
}

# ── setup ────────────────────────────────────────────────────────────────────
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
INSTALL="${HERE}/install.sh"
TAG="v9.9.9"
WORK="$(mktemp -d)"
trap 'rm -rf "${WORK}"' EXIT

OS="$(uname -s | tr '[:upper:]' '[:lower:]')"
ARCH="$(uname -m)"
case "${ARCH}" in
  x86_64)        ARCH="amd64" ;;
  aarch64|arm64) ARCH="arm64" ;;
esac
ASSET="coderev-${TAG}-${OS}-${ARCH}"

# ── fixtures ─────────────────────────────────────────────────────────────────
cat > "${WORK}/fake-bin" <<'EOF'
#!/usr/bin/env bash
echo "coderev v0.0.1"
EOF

GOOD_HASH="$(sha256_of "${WORK}/fake-bin")"
printf '%s  %s\n' "${GOOD_HASH}" "${ASSET}" > "${WORK}/SHA256SUMS.good"
printf '%064d  %s\n' 0 "${ASSET}" > "${WORK}/SHA256SUMS.bad"
printf '%s  %s\n' "${GOOD_HASH}" "coderev-${TAG}-other-os-arch" > "${WORK}/SHA256SUMS.missing"

# stub CODEREV_FETCH: logs each URL, serves fixtures named by env vars
cat > "${WORK}/fetch-stub" <<'EOF'
#!/usr/bin/env bash
set -euo pipefail
url="$1"
out="$2"
echo "${url}" >> "${FETCH_LOG}"
case "${url}" in
  */SHA256SUMS)            cp "${STUB_SUMS}" "${out}" ;;
  */"${STUB_ASSET}")       cp "${STUB_BIN}" "${out}" ;;
  *) echo "stub: unexpected url ${url}" >&2; exit 1 ;;
esac
EOF
chmod +x "${WORK}/fetch-stub"

export FETCH_LOG="${WORK}/fetch.log"
export STUB_BIN="${WORK}/fake-bin"
export STUB_ASSET="${ASSET}"

# run_install <sums-file> <prefix>: output lands in ${WORK}/last.log
run_install() {
  : > "${FETCH_LOG}"
  env CODEREV_FETCH="${WORK}/fetch-stub" STUB_SUMS="$1" \
    bash "${INSTALL}" --version "${TAG}" --no-deps --prefix "$2" > "${WORK}/last.log" 2>&1
}

# ── a: good checksum installs, and no releases/latest lookup happens ────────
PREFIX_A="${WORK}/prefix-a"
if ! run_install "${WORK}/SHA256SUMS.good" "${PREFIX_A}"; then
  cat "${WORK}/last.log" >&2
  fail "a: install exited non-zero"
fi
[[ -x "${PREFIX_A}/bin/coderev" ]] || fail "a: no binary at ${PREFIX_A}/bin/coderev"
grep -q "/download/${TAG}/" "${FETCH_LOG}" || fail "a: no URL under /download/${TAG}/"
if grep -q "releases/latest" "${FETCH_LOG}"; then
  fail "a: fetched releases/latest despite --version"
fi
echo "ok a: good checksum installs, no releases/latest lookup"

# ── b: wrong hash is rejected before anything is moved into place ───────────
PREFIX_B="${WORK}/prefix-b"
if run_install "${WORK}/SHA256SUMS.bad" "${PREFIX_B}"; then
  fail "b: bad checksum exited 0"
fi
grep -q "checksum mismatch for ${ASSET}" "${WORK}/last.log" || fail "b: missing mismatch message"
[[ ! -e "${PREFIX_B}/bin/coderev" ]] || fail "b: binary installed despite bad checksum"
echo "ok b: bad checksum rejected, nothing installed"

# ── c: asset absent from SHA256SUMS is rejected ─────────────────────────────
PREFIX_C="${WORK}/prefix-c"
if run_install "${WORK}/SHA256SUMS.missing" "${PREFIX_C}"; then
  fail "c: missing checksum line exited 0"
fi
grep -q "checksum mismatch for ${ASSET}" "${WORK}/last.log" || fail "c: missing mismatch message"
[[ ! -e "${PREFIX_C}/bin/coderev" ]] || fail "c: binary installed without checksum line"
echo "ok c: asset missing from SHA256SUMS rejected"

echo "PASS"
