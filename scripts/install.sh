#!/usr/bin/env bash
# install.sh — download and install the coderev binary
# Dependencies (gitleaks, semgrep, madge) are installed by the binary itself.
#
# Usage:
#   curl -fsSL https://raw.githubusercontent.com/nex-ovia/coderev/main/scripts/install.sh | bash
#   bash scripts/install.sh [--prefix /usr/local] [--version v0.30.5] [--no-deps]
#
# Flags:
#   --prefix <dir>    install coderev under <dir>/bin  (default: ~/.local)
#   --version <tag>   install release <tag> instead of the latest  (env: CODEREV_VERSION)
#   --no-deps         skip installing scanner dependencies
#
# Env:
#   CODEREV_FETCH     replacement download command, called as: $CODEREV_FETCH <url> <outfile>

set -euo pipefail

REPO="nex-ovia/coderev"
BIN="coderev"
DEFAULT_PREFIX="${HOME}/.local"
SKIP_DEPS=false
PREFIX=""
VERSION=""

while [[ $# -gt 0 ]]; do
  case "$1" in
    --prefix)  PREFIX="${2:-}"; shift 2 ;;
    --version) VERSION="${2:-}"; shift 2 ;;
    --no-deps) SKIP_DEPS=true; shift ;;
    *)         shift ;;
  esac
done
PREFIX="${PREFIX:-${CODEREV_PREFIX:-${DEFAULT_PREFIX}}}"
VERSION="${VERSION:-${CODEREV_VERSION:-}}"
DEST="${PREFIX}/bin/${BIN}"

# ── detect OS / arch ─────────────────────────────────────────────────────────
OS="$(uname -s | tr '[:upper:]' '[:lower:]')"
ARCH="$(uname -m)"
case "${ARCH}" in
  x86_64)        ARCH="amd64" ;;
  aarch64|arm64) ARCH="arm64" ;;
  *) echo "unsupported architecture: ${ARCH}" >&2; exit 1 ;;
esac

if [[ "${OS}" != "linux" && "${OS}" != "darwin" ]]; then
  echo "unsupported OS: ${OS}" >&2
  echo "Windows users: download from https://github.com/${REPO}/releases" >&2
  exit 1
fi

# ── network fetch (CODEREV_FETCH overrides it, for tests) ────────────────────
fetch() {
  local url="$1" out="$2"
  if [[ -n "${CODEREV_FETCH:-}" ]]; then
    ${CODEREV_FETCH} "${url}" "${out}"   # unquoted on purpose: may be a multi-word command
  elif command -v curl &>/dev/null; then
    curl -fsSL "${url}" -o "${out}"
  else
    wget -qO "${out}" "${url}"
  fi
}

sha256_of() {
  if command -v sha256sum &>/dev/null; then
    sha256sum "$1" | awk '{print $1}'
  else
    shasum -a 256 "$1" | awk '{print $1}'
  fi
}

WORK="$(mktemp -d)"
trap 'rm -rf "${WORK}"' EXIT
TMP="${WORK}/${BIN}"
SUMS="${WORK}/SHA256SUMS"

# ── resolve release tag ──────────────────────────────────────────────────────
if [[ -n "${VERSION}" ]]; then
  TAG="${VERSION}"
else
  fetch "https://api.github.com/repos/${REPO}/releases/latest" "${WORK}/release.json"
  TAG=$(grep '"tag_name"' "${WORK}/release.json" | head -1 | sed 's/.*"tag_name": *"\(.*\)".*/\1/')
fi
if [[ -z "${TAG}" ]]; then
  echo "could not determine latest release — check https://github.com/${REPO}/releases" >&2
  exit 1
fi

# ── download coderev binary and verify checksum ──────────────────────────────
ASSET="${BIN}-${TAG}-${OS}-${ARCH}"
URL="https://github.com/${REPO}/releases/download/${TAG}/${ASSET}"
SUMS_URL="https://github.com/${REPO}/releases/download/${TAG}/SHA256SUMS"

echo "installing coderev ${TAG} (${OS}/${ARCH}) → ${DEST}"
fetch "${URL}" "${TMP}"
fetch "${SUMS_URL}" "${SUMS}"

WANT="$(awk -v asset="${ASSET}" '$2 == asset {print $1; exit}' "${SUMS}")"
GOT="$(sha256_of "${TMP}")"
if [[ -z "${WANT}" || "${WANT}" != "${GOT}" ]]; then
  echo "checksum mismatch for ${ASSET}" >&2
  exit 1
fi

chmod +x "${TMP}"
mkdir -p "$(dirname "${DEST}")"
mv "${TMP}" "${DEST}"
echo "✓ coderev installed"

# ── delegate dependency installation to the binary ───────────────────────────
if $SKIP_DEPS; then
  echo "(skipping dependencies — run later: coderev install-deps)"
else
  "${DEST}" install-deps
fi

echo ""
echo "done — run: coderev --version"
echo "(add ${PREFIX}/bin to your PATH if not already there)"
