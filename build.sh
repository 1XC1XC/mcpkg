#!/usr/bin/env bash
set -euo pipefail

root=$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd -P)
output_dir="$root/bin"
install=false

usage() {
    printf 'Usage: %s [--install [DIRECTORY]]\n' "${0##*/}"
    printf 'Default: build bin/mcpkg in the checkout.\n'
    printf 'With --install: install into DIRECTORY (default: ~/.local/bin).\n'
}

case "${1:-}" in
    '') (( $# == 0 )) || { usage >&2; exit 2; } ;;
    -h|--help) usage; exit 0 ;;
    --install)
        (( $# <= 2 )) || { usage >&2; exit 2; }
        install=true
        output_dir="${2:-${HOME:?HOME is not set}/.local/bin}"
        ;;
    *) usage >&2; exit 2 ;;
esac

command -v go >/dev/null || { printf 'Go is required to build mcpkg.\n' >&2; exit 1; }
mkdir -p -- "$output_dir"
output_dir=$(cd -- "$output_dir" && pwd -P)
stage=$(mktemp -d "$output_dir/.mcpkg-build.XXXXXXXX")
trap 'rm -rf -- "$stage"' EXIT

cd -- "$root"
GOWORK=off go build -mod=readonly -buildvcs=false -trimpath -o "$stage/mcpkg" ./cmd/mcpkg
"$stage/mcpkg" version
# Stage on the destination filesystem so the rename replaces the binary atomically.
# -T also prevents an existing directory named mcpkg from receiving the file.
mv -fT -- "$stage/mcpkg" "$output_dir/mcpkg"

if $install; then
    printf 'Installed %s/mcpkg\n' "$output_dir"
    if [[ $(type -P mcpkg || true) != "$output_dir/mcpkg" ]]; then
        printf 'Put this directory first in PATH to use this installation.\n'
        printf '  export PATH=%q:"$PATH"\n' "$output_dir"
    fi
else
    printf 'Built %s/mcpkg\n' "$output_dir"
fi
