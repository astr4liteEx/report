#!/usr/bin/env bash
# Build and install with chainkit's shared implementation. The old positional
# form (`scripts/install.sh [<bin-dir>]`) still names the destination.
set -euo pipefail
root=$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd -P)
chainkit=${CHAINKIT_DIR:-"$root/../chainkit"}
args=()
if (($#)) && [[ $1 != -* ]]; then
	args+=(--bin-dir "$1")
	shift
fi
exec "$chainkit/scripts/install.sh" --root "$root" "${args[@]}" "$@"
