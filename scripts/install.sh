#!/usr/bin/env bash
set -euo pipefail

usage() {
  cat <<'EOF'
Install the codekg CLI.

Usage:
  scripts/install.sh [options]

Options:
  --bin-dir DIR       Install directory (default: $CODEKG_INSTALL_DIR,
                      then $GOBIN, then $HOME/.local/bin)
  --name NAME         Installed binary name (default: codekg)
  --tags TAGS         Go build tags, e.g. "codekg_no_java codekg_no_cpp"
  --buildvcs VALUE    Value passed to go build -buildvcs (default: false)
  -h, --help          Show this help

Examples:
  scripts/install.sh
  scripts/install.sh --bin-dir /usr/local/bin
  CODEKG_INSTALL_DIR="$HOME/bin" scripts/install.sh --tags "codekg_no_java"
EOF
}

script_dir="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd)"
repo_root="$(cd -- "${script_dir}/.." && pwd)"

bin_dir="${CODEKG_INSTALL_DIR:-${GOBIN:-${HOME}/.local/bin}}"
binary_name="codekg"
tags=""
buildvcs="false"

while [[ $# -gt 0 ]]; do
  case "$1" in
    --bin-dir)
      [[ $# -ge 2 ]] || { echo "error: --bin-dir requires a value" >&2; exit 2; }
      bin_dir="$2"
      shift 2
      ;;
    --name)
      [[ $# -ge 2 ]] || { echo "error: --name requires a value" >&2; exit 2; }
      binary_name="$2"
      shift 2
      ;;
    --tags)
      [[ $# -ge 2 ]] || { echo "error: --tags requires a value" >&2; exit 2; }
      tags="$2"
      shift 2
      ;;
    --buildvcs)
      [[ $# -ge 2 ]] || { echo "error: --buildvcs requires a value" >&2; exit 2; }
      buildvcs="$2"
      shift 2
      ;;
    -h|--help)
      usage
      exit 0
      ;;
    *)
      echo "error: unknown option: $1" >&2
      usage >&2
      exit 2
      ;;
  esac
done

if [[ -z "${bin_dir}" || -z "${binary_name}" ]]; then
  echo "error: install directory and binary name must be non-empty" >&2
  exit 2
fi

if ! command -v go >/dev/null 2>&1; then
  echo "error: go is required but was not found on PATH" >&2
  exit 1
fi

tmp_dir="$(mktemp -d)"
cleanup() {
  rm -rf "${tmp_dir}"
}
trap cleanup EXIT

build_args=(-buildvcs="${buildvcs}")
if [[ -n "${tags}" ]]; then
  build_args+=(-tags "${tags}")
fi

echo "building ${binary_name}..."
(
  cd "${repo_root}"
  go build "${build_args[@]}" -o "${tmp_dir}/${binary_name}" ./cmd/codekg
)

mkdir -p "${bin_dir}"
install -m 0755 "${tmp_dir}/${binary_name}" "${bin_dir}/${binary_name}"

echo "installed ${binary_name} to ${bin_dir}/${binary_name}"
if ! command -v "${binary_name}" >/dev/null 2>&1; then
  echo "note: ${bin_dir} is not on PATH. Add it to your shell profile, for example:"
  echo "  export PATH=\"${bin_dir}:\$PATH\""
fi
