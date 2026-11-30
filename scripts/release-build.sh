#!/bin/sh
# 发布构建：前端抗反混淆 + 加密资产 VFS + Go 全程序内部导出方法混淆 + garble 联编加固。
# 普通 `task build` / `task dev` 不受影响。
# 仅支持 macOS/Linux POSIX 构建宿主，不是 PowerShell/CMD 原生入口。
set -eu

case "$(uname -s)" in
Darwin|Linux) ;;
*)
	echo "release-build.sh requires a macOS/Linux POSIX host; native Windows: use task build for an ordinary build, or a macOS/Linux runner for obfuscated releases." >&2
	exit 1
	;;
esac

root=$(CDPATH= cd -- "$(dirname -- "$0")/.." && pwd)
platform=${1:-darwin/arm64}
garble_bin="$root/.mygo/tools/bin/garble"
shim_dir="$root/.mygo/tools/shim"
module=github.com/yuzhiqiang1993/antigravity-studio-core-go
gogarble_scope="$module,github.com/egoist/mygo"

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

if [ ! -x "$garble_bin" ]; then
	echo "garble not found at $garble_bin; run: task tools:garble" >&2
	exit 1
fi

# garble 要打补丁重建链接器，而 go 不允许 overlay 模块缓存里的文件，
# 所以 GOROOT 必须在 GOMODCACHE 之外。
go_root=${STUDIO_GO_ROOT:-}
if [ -z "$go_root" ]; then
	case $(go env GOROOT) in
	"$(go env GOMODCACHE)"/*) ;;
	*) go_root=$(go env GOROOT) ;;
	esac
fi
if [ -z "$go_root" ] && [ -x "$root/.mygo/tools/goroot/bin/go" ]; then
	go_root="$root/.mygo/tools/goroot"
fi
if [ -z "$go_root" ]; then
	echo "release builds need a Go SDK outside GOMODCACHE (see go.mod version);" >&2
	echo "install Go normally, or put one in .mygo/tools/goroot, or set STUDIO_GO_ROOT" >&2
	exit 1
fi
if ! (cd "$root" && GOTOOLCHAIN=local "$go_root/bin/go" list -m >/dev/null 2>&1); then
	echo "$go_root/bin/go is older than the version in go.mod" >&2
	exit 1
fi

# garble 必须与构建用的 Go 同版本，否则要到链接阶段才报错；
# 提前比对二进制自带的构建版本，直接给出修复命令。
garble_info=$(GOTOOLCHAIN=local "$go_root/bin/go" version -m "$garble_bin" 2>/dev/null || true)
garble_go=$(printf '%s\n' "$garble_info" | sed -n 's/.*: go\(1\.[0-9.]*\).*/\1/p' | head -1)
garble_mod=$(printf '%s\n' "$garble_info" | awk '$1 == "mod" { print $3; exit }')
go_version=$(GOTOOLCHAIN=local "$go_root/bin/go" env GOVERSION 2>/dev/null | sed 's/^go//')
if [ -n "$garble_go" ] && [ "$garble_go" != "$go_version" ]; then
	echo "garble was built with go$garble_go but this release uses go$go_version" >&2
	echo "rebuild it with: GOBIN=\"$root/.mygo/tools/bin\" GOROOT=\"$go_root\" GOTOOLCHAIN=local \"$go_root/bin/go\" install mvdan.cc/garble@${garble_mod:-latest}" >&2
	exit 1
fi

mkdir -p "$shim_dir"
cp "$root/scripts/garble-go" "$shim_dir/go"
chmod +x "$shim_dir/go"
hud_obf="$root/.mygo/tools/composer_hud.obf.js"
releaseobf_bin="$root/.mygo/tools/releaseobf"
merged_overlay="$root/.mygo/tools/studio-overlay.json"
obf_workdir="$root/.mygo/tools/obfwork"
probe_overlay="$root/.mygo/tools/probe-overlay.json"
probe_workdir="$root/.mygo/tools/probework"
probe="$root/.mygo/tools/rpcprobe"
cleanup_release_temps() {
	rm -rf "$hud_obf" "$releaseobf_bin" "$merged_overlay" "$obf_workdir" "$probe_overlay" "$probe_workdir" "$probe"
}
trap cleanup_release_temps EXIT

cd "$root"
env GOROOT="$go_root" GOTOOLCHAIN=local \
	"$go_root/bin/go" test ./scripts ./scripts/releaseobf -run '^Test(AppVersionMatchesPackagingConfig|GarbleShim.*|ReleaseObf.*)$' -count=1 -timeout=60s
env GOROOT="$go_root" GOTOOLCHAIN=local \
	"$go_root/bin/go" build -o "$releaseobf_bin" ./scripts/releaseobf
node "$root/frontend/scripts/build-hud.mjs" --check
node "$root/frontend/scripts/obfuscate-hud.mjs" "$root/pkg/host/composer_hud.js" "$hud_obf"
# Validate MyGo's original outputs first; normalize public names only after all checks.
version=$(bun -e 'import c from "./mygo.config.ts"; if (c.name !== "Antigravity Studio" || !/^[0-9]+\.[0-9]+\.[0-9]+(?:-[0-9A-Za-z.-]+)?(?:\+[0-9A-Za-z.-]+)?$/.test(c.version)) throw new Error("update asset naming contract changed"); console.log(c.version)')
env \
	PATH="$shim_dir:$PATH" \
	STUDIO_OBFUSCATE=1 \
	STUDIO_GARBLE=1 \
	STUDIO_REAL_GO="$go_root/bin/go" \
	STUDIO_GARBLE_BIN="$garble_bin" \
	STUDIO_RELEASEOBF_BIN="$releaseobf_bin" \
	STUDIO_REPO_ROOT="$root" \
	STUDIO_MODULE="$module" \
	STUDIO_HUD_OVERLAY="$hud_obf" \
	STUDIO_MERGED_OVERLAY="$merged_overlay" \
	STUDIO_OBF_WORKDIR="$obf_workdir" \
	GOROOT="$go_root" \
	GOTOOLCHAIN=local \
	GOGARBLE="$gogarble_scope" \
	CGO_ENABLED=0 \
	bunx mygo build -platform "$platform"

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
check_garble_literals=${STUDIO_GARBLE_LITERALS:-}
if [ -z "$check_garble_literals" ]; then
	case "$platform" in
	windows/*) check_garble_literals=0 ;;
	*) check_garble_literals=1 ;;
	esac
fi
STUDIO_GARBLE_LITERALS="$check_garble_literals" PATH="$go_root/bin:$PATH" "$root/scripts/check-release-binary.sh" "$bin"

# 混淆后（含 releaseobf 全程序方法重命名 + garble）仍要通过反射按原名找到 RPC 服务并维持 JSON 契约。
# 针对当前构建宿主平台生成一份同构 AST 混淆 overlay，以便跨平台构建时也能在本机执行探针。
env GOROOT="$go_root" GOTOOLCHAIN=local CGO_ENABLED=0 \
	"$releaseobf_bin" \
	-go "$go_root/bin/go" \
	-repo "$root" \
	-module "$module" \
	-out-overlay "$probe_overlay" \
	-hud "$hud_obf" \
	-work-dir "$probe_workdir" \
	-tags "mygo_noinspector,studio_release"
env GOROOT="$go_root" GOTOOLCHAIN=local PATH="$go_root/bin:$PATH" \
	GOGARBLE="$gogarble_scope" CGO_ENABLED=0 \
	"$garble_bin" -tiny -literals -seed=random build -overlay "$probe_overlay" -trimpath -ldflags "-s -w" -tags mygo_noinspector,studio_release -o "$probe" ./test/e2e/rpcprobe
if [ "$("$probe")" != "StudioService RPC+JSON OK" ]; then
	echo "[release-check] FAILED: RPC names or JSON contract do not survive obfuscation" >&2
	exit 1
fi
echo "[release-check] OK: RPC names and JSON contract survive obfuscation"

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
linux/amd64)
	mv "$out/antigravity-studio_${deb_version}_amd64.deb" "$out/Antigravity-Studio-$version-linux-x64.deb"
	mv "$out/antigravity-studio-$version-linux-amd64.tar.gz" "$out/Antigravity-Studio-$version-linux-x64.tar.gz"
	;;
linux/arm64)
	mv "$out/antigravity-studio_${deb_version}_arm64.deb" "$out/Antigravity-Studio-$version-linux-arm64.deb"
	mv "$out/antigravity-studio-$version-linux-arm64.tar.gz" "$out/Antigravity-Studio-$version-linux-arm64.tar.gz"
	;;
esac
echo "[release-check] Packaging checks passed; NOT yet a trusted update publication."
echo "[release-check] Publication remains blocked until the approved channel provides matching final asset names, assetName manifests, .manifest.json.sig sidecars and latest.json."
echo "[release-check] This script does not generate update signatures or latest.json; MyGo update-*.json is not the pkg/update signing protocol."
