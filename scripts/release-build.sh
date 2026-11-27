#!/bin/sh
# 透明正式发布构建：校验版本契约与 HUD 产物，使用标准 MyGo/Go 编译并规范最终安装包命名。
# 当环境变量 ANTIGRAVITY_GOOGLE_CLIENT_SECRET（或 ANTIGRAVITY_GOOGLE_CLIENT_ID）非空时，
# 通过 scripts/release-go 透明向生产二进制追加 `-ldflags -X` 注入，不执行任何代码混淆。
set -eu

case "$(uname -s)" in
Darwin|Linux) ;;
*)
	echo "release-build.sh requires a macOS/Linux POSIX host; on Windows use 'bunx mygo build' directly." >&2
	exit 1
	;;
esac

root=$(CDPATH= cd -- "$(dirname -- "$0")/.." && pwd)
platform=${1:-darwin/arm64}
module=github.com/yuzhiqiang1993/antigravity-studio-core-go

case "$platform" in
darwin/amd64|darwin/arm64|darwin/universal|linux/amd64|linux/arm64) ;;
windows/amd64|windows/arm64)
	if ! command -v makensis >/dev/null 2>&1; then
		echo "Windows release packaging requires NSIS (makensis) on this POSIX host. Install NSIS and retry; a bare EXE is not a Setup installer." >&2
		exit 1
	fi
	;;
*) echo "unsupported release target: $platform" >&2; exit 1 ;;
esac

if [ -n "${STUDIO_GO_ROOT:-}" ] && [ -x "${STUDIO_GO_ROOT}/bin/go" ]; then
	go_bin="${STUDIO_GO_ROOT}/bin/go"
else
	go_bin=$(command -v go || true)
fi
if [ -z "$go_bin" ] || [ ! -x "$go_bin" ]; then
	echo "go binary not found in PATH" >&2
	exit 1
fi
if ! (cd "$root" && "$go_bin" list -m >/dev/null 2>&1); then
	echo "$go_bin does not satisfy go.mod version requirement" >&2
	exit 1
fi

shim_dir=""
cleanup_release_temps() {
	if [ -n "$shim_dir" ]; then
		rm -rf "$shim_dir"
	fi
}
trap cleanup_release_temps EXIT

cd "$root"
"$go_bin" test ./scripts -run '^Test(AppVersionMatchesPackagingConfig|ReleaseGoShim.*)$' -count=1 -timeout=60s
node "$root/frontend/scripts/build-hud.mjs" --check

# Validate MyGo's original outputs first; normalize public names only after all checks.
version=$(bun -e 'import c from "./mygo.config.ts"; if (c.name !== "Antigravity Studio" || !/^[0-9]+\.[0-9]+\.[0-9]+(?:-[0-9A-Za-z.-]+)?(?:\+[0-9A-Za-z.-]+)?$/.test(c.version)) throw new Error("update asset naming contract changed"); console.log(c.version)')

if [ -n "${ANTIGRAVITY_GOOGLE_CLIENT_SECRET:-}" ] || [ -n "${ANTIGRAVITY_GOOGLE_CLIENT_ID:-}" ]; then
	shim_dir=$(mktemp -d)
	cp "$root/scripts/release-go" "$shim_dir/go"
	chmod +x "$shim_dir/go"
	env \
		PATH="$shim_dir:$PATH" \
		STUDIO_REAL_GO="$go_bin" \
		STUDIO_MODULE="$module" \
		CGO_ENABLED=0 \
		bunx mygo build -platform "$platform"
else
	env CGO_ENABLED=0 bunx mygo build -platform "$platform"
fi

# MyGo replaces this target directory from staging on successful builds.
# Check exact output names, not any EXE or only the CLI exit status.
out="$root/build/${platform%/*}-${platform#*/}"
arch=${platform#*/}
require_file() {
	if [ ! -s "$1" ]; then
		echo "[release-check] FAILED: missing or empty artifact: $1" >&2
		exit 1
	fi
}
case "$platform" in
darwin/*)
	bin="$out/Antigravity Studio.app/Contents/MacOS/Antigravity Studio"
	if [ "$arch" = universal ]; then
		require_file "$out/antigravity-studio-$version.dmg"
	else
		require_file "$out/antigravity-studio-$version-$arch.dmg"
	fi
	;;
windows/*)
	bin="$out/Antigravity Studio.exe"
	require_file "$out/antigravity-studio-setup-$version-$arch.exe"
	;;
linux/*)
	bin="$out/antigravity-studio"
	deb_version=$(printf '%s' "$version" | sed 's/-/~/; s/-/./g; s/+/~/g')
	require_file "$out/antigravity-studio_${deb_version}_$arch.deb"
	require_file "$out/antigravity-studio-$version-linux-$arch.tar.gz"
	;;
esac
require_file "$bin"

# Public update contract: rename the checked installer before generating any sidecars.
# Other MyGo targets retain their original names.
case "$platform" in
darwin/arm64)
	mv "$out/antigravity-studio-$version-arm64.dmg" "$out/Antigravity-Studio-$version-macos-arm64.dmg"
	;;
darwin/amd64)
	mv "$out/antigravity-studio-$version-amd64.dmg" "$out/Antigravity-Studio-$version-macos-x64.dmg"
	;;
windows/amd64)
	mv "$out/antigravity-studio-setup-$version-amd64.exe" "$out/Antigravity-Studio-$version-windows-x64.exe"
	;;
esac
echo "[release-check] Packaging checks passed; NOT yet a trusted update publication."
echo "[release-check] Publication remains blocked until the approved channel provides matching final asset names, assetName manifests, .manifest.json.sig sidecars and latest.json."
echo "[release-check] This script does not generate update signatures or latest.json; MyGo update-*.json is not the pkg/update signing protocol."
