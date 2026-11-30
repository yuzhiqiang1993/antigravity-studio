#!/bin/sh
# The frontend build checks the resource tree; also check directives embedded in the final executable.
set -eu
bin=${1:?usage: check-release-binary.sh <binary>}
if [ ! -f "$bin" ] || [ ! -s "$bin" ] || [ -L "$bin" ]; then
	echo "[release-check] FAILED: missing, empty or invalid binary: $bin" >&2
	exit 1
fi

# Normal Go builds retain provenance; -trimpath keeps the build machine's directories out of it.
module=$(awk '$1 == "module" { print $2; exit }' "$(dirname "$0")/../go.mod")
info=$(go version -m "$bin")
if ! printf '%s\n' "$info" | awk -v module="$module" '
	$1 == "path" && $2 == module { main = 1 }
	$1 == "build" && $2 == "-trimpath=true" { trimmed = 1 }
	END { exit !(main && trimmed) }'; then
	echo "[release-check] FAILED: expected the project executable built with -trimpath: $bin" >&2
	exit 1
fi

if LC_ALL=C grep -aFq 'sourceMappingURL=' "$bin"; then
	echo "[release-check] FAILED: embedded source map marker in $bin" >&2
	exit 1
else
	status=$?
	[ "$status" -eq 1 ] || exit "$status"
fi
echo "[release-check] OK: $bin"
