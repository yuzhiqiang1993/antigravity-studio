#!/bin/sh
# 发布构建：前端自研 chunk + Go 代码混淆，MyGo 照常负责资源嵌入与打包。
# 普通 `task build` / `task dev` 不受影响。
set -eu

root=$(CDPATH= cd -- "$(dirname -- "$0")/.." && pwd)
platform=${1:-darwin/arm64}
garble_bin="$root/.mygo/tools/bin/garble"
shim_dir="$root/.mygo/tools/shim"
module=github.com/yuzhiqiang1993/antigravity-studio-core-go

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

mkdir -p "$shim_dir"
cp "$root/scripts/garble-go" "$shim_dir/go"
chmod +x "$shim_dir/go"

cd "$root"
env \
	PATH="$shim_dir:$PATH" \
	STUDIO_OBFUSCATE=1 \
	STUDIO_GARBLE=1 \
	STUDIO_REAL_GO="$go_root/bin/go" \
	STUDIO_GARBLE_BIN="$garble_bin" \
	GOROOT="$go_root" \
	GOTOOLCHAIN=local \
	GOGARBLE="$module" \
	CGO_ENABLED=0 \
	bunx mygo build -platform "$platform"

case "$platform" in
darwin*)
	out="$root/build/${platform%/*}-${platform#*/}"
	app=$(find "$out" -maxdepth 1 -name '*.app' -print | head -n 1)
	if [ -z "$app" ]; then
		echo "no .app in $out" >&2
		exit 1
	fi
	"$root/scripts/check-release-binary.sh" "$app/Contents/MacOS/$(basename "$app" .app)"
	;;
esac

# 混淆后仍要通过反射按原名找到 RPC 服务，否则前端调用会全部失败。
probe="$root/.mygo/tools/rpcprobe"
env GOROOT="$go_root" GOTOOLCHAIN=local PATH="$go_root/bin:$PATH" \
	GOGARBLE="$module" CGO_ENABLED=0 \
	"$garble_bin" build -o "$probe" ./test/e2e/rpcprobe
want=$(printf 'StudioService\nCheckForUpdate true\nInstallUpdate true')
if [ "$("$probe")" != "$want" ]; then
	echo "[release-check] FAILED: RPC names do not survive obfuscation" >&2
	exit 1
fi
echo "[release-check] OK: RPC names survive obfuscation"
