#!/bin/sh
# Keep tests and build outputs out of the checkout and the runner's normal profile.
set -eu
: "${RUNNER_TEMP:?}" "${GITHUB_WORKSPACE:?}" "${GITHUB_ENV:?}" "${GITHUB_OUTPUT:?}"
umask 077
root=$(mktemp -d "$RUNNER_TEMP/studio.XXXXXXXX")
# The line gate requires .git for git ls-files. The checkout must not persist credentials.
cp -R "$GITHUB_WORKSPACE" "$root/source"
{
	for key in HOME APPDATA LOCALAPPDATA XDG_CONFIG_HOME XDG_CACHE_HOME XDG_DATA_HOME XDG_STATE_HOME XDG_RUNTIME_DIR \
		ANTIGRAVITY_STUDIO_HOME GOPATH GOMODCACHE GOCACHE BUN_INSTALL_CACHE_DIR TMPDIR; do
		mkdir "$root/$key"
		printf '%s=%s/%s\n' "$key" "$root" "$key"
	done
	mkdir -p "$root/HOME/.gemini/antigravity"
	printf 'ANTIGRAVITY_APP_DATA_DIR=%s/HOME/.gemini/antigravity\nUSERPROFILE=%s/HOME\n' "$root" "$root"
	for key in TEMP TMP GOTMPDIR; do printf '%s=%s/TMPDIR\n' "$key" "$root"; done
	printf '%s\n' ANTIGRAVITY_DATA_DIR= GEMINI_DATA_DIR= ANTIGRAVITY_STUDIO_CONFIG_PATH=
} >> "$GITHUB_ENV"
printf 'source=%s/source\n' "$root" >> "$GITHUB_OUTPUT"
