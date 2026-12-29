#!/bin/sh
# Build with the same MyGo pipeline as task build, then check and name the installers.
set -eu

fail() { echo "[release-check] FAILED: $*" >&2; exit 1; }
require_file() {
	[ -f "$1" ] && [ -s "$1" ] && [ ! -L "$1" ] || fail "missing, empty or invalid artifact: $1"
}

case "$(uname -s)" in
Darwin|Linux) ;;
*) fail 'release-build.sh requires a macOS/Linux POSIX host' ;;
esac
platform=${1:-darwin/arm64}
case "$platform" in
darwin/amd64|darwin/arm64|darwin/universal|linux/amd64|linux/arm64) ;;
windows/amd64|windows/arm64)
	command -v makensis >/dev/null 2>&1 || fail 'Windows packaging requires NSIS (makensis); a bare EXE is not a Setup installer'
	;;
*) fail "unsupported release target: $platform" ;;
esac

root=$(CDPATH= cd -- "$(dirname -- "$0")/.." && pwd)
cd "$root"
export CGO_ENABLED=0
[ -x ./node_modules/.bin/mygo ] || fail 'missing local MyGo CLI; run bun install --frozen-lockfile'
version=$(bun --no-install -e 'import c from "./mygo.config.ts"; if (c.name !== "Antigravity Studio" || !/^[0-9]+\.[0-9]+\.[0-9]+(?:-[0-9A-Za-z.-]+)?(?:\+[0-9A-Za-z.-]+)?$/.test(c.version)) throw new Error("update asset naming contract changed"); console.log(c.version)')
node scripts/hud/build-hud.mjs --check
(
	# These checks run on the build host, even when packaging for a different OS/arch.
	GOOS=$(go env GOHOSTOS)
	GOARCH=$(go env GOHOSTARCH)
	export GOOS GOARCH
	go test ./scripts -run '^TestAppVersionMatchesPackagingConfig$' -count=1 -timeout=60s
	probe=$(go run ./test/e2e/rpcprobe)
	[ "$probe" = 'StudioService RPC+JSON OK' ] || fail 'unexpected RPC/JSON probe result'
	printf '%s\n' "$probe"
)

os=${platform%/*}
arch=${platform#*/}
out="build/$os-$arch"
# MyGo replaces this target from staging on success. Do not erase an earlier good build on failure.
[ ! -L build ] && [ ! -L "$out" ] || fail 'refusing a symlinked build directory'
if [ "$os" = windows ]; then
	# MyGo packages platform resources next to the desktop executable.
	cli_dir="$root/resources/$os-$arch"
	cli="$cli_dir/studioctl.exe"
	[ ! -L resources ] && [ ! -L "$cli_dir" ] && [ ! -e "$cli" ] && [ ! -L "$cli" ] || fail "refusing to overwrite $cli"
	mkdir -p "$cli_dir"
	trap 'if [ -f "$cli" ]; then rm "$cli"; fi' EXIT
	GOOS=windows GOARCH="$arch" go build -mod=readonly -tags=mygo_nowebview -trimpath -ldflags="-s -w" -o "$cli" ./cmd/studioctl
fi
bun run build -platform "$platform"
[ -d "$out" ] && [ ! -L "$out" ] || fail "missing or invalid MyGo output directory: $out"
cd "$out"

case "$os" in
darwin)
	bin='Antigravity Studio.app/Contents/MacOS/Antigravity Studio'
	package="antigravity-studio-$version-$arch.dmg"
	if [ "$arch" = universal ]; then package="antigravity-studio-$version.dmg"; fi
	;;
windows)
	bin='Antigravity Studio.exe'
	require_file studioctl.exe
	package="antigravity-studio-setup-$version-$arch.exe"
	;;
linux)
	bin=antigravity-studio
	deb_version=$(printf '%s' "$version" | sed 's/-/~/; s/-/./g; s/+/~/g')
	package="antigravity-studio_${deb_version}_$arch.deb"
	archive="antigravity-studio-$version-linux-$arch.tar.gz"
	require_file "$archive"
	;;
esac
require_file "$package"
"$root/scripts/check-release-binary.sh" "$bin"

# Only the seven public update assets change names, before any sidecars are made.
rename_package() {
	[ ! -d "$2" ] && [ ! -L "$2" ] || fail "invalid installer destination: $2"
	mv "$1" "$2"
}
public="Antigravity-Studio-$version"
public_arch=$arch
if [ "$arch" = amd64 ]; then public_arch=x64; fi
case "$platform" in
darwin/arm64|darwin/amd64) rename_package "$package" "$public-macos-$public_arch.dmg" ;;
windows/amd64) rename_package "$package" "$public-windows-x64.exe" ;;
linux/*)
	rename_package "$package" "$public-linux-$public_arch.deb"
	rename_package "$archive" "$public-linux-$public_arch.tar.gz"
	;;
esac
echo '[release-check] Packaging checks passed. Update manifests, signatures and latest.json are separate publication steps.'
