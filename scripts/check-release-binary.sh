#!/bin/sh
# 校验混淆产物：Go 构建信息、源码路径与未混淆前端/注入脚本文本均应消失。
set -eu

bin=${1:?usage: check-release-binary.sh <binary>}
failed=0

fail() {
	echo "[release-check] FAILED: $*" >&2
	failed=1
}

# garble 会清掉 Go 版本、模块路径和依赖清单；未混淆的构建仍能读出它们。
# go version -m 对这两种情况都返回 0，只能看输出。
info=$(go version -m "$bin" 2>&1 || true)
case $info in
*": unknown"*) ;;
*) fail "binary still exposes Go build info; it was not obfuscated" ;;
esac

strings_file=$(mktemp "${TMPDIR:-/tmp}/studio-bin-strings.XXXXXX")
trap 'rm -f "$strings_file"' EXIT
strings "$bin" > "$strings_file"

check_absent() {
	pattern=$1
	reason=$2
	if grep -Fq -- "$pattern" "$strings_file"; then
		fail "$reason ($pattern)"
	fi
}

check_absent 'antigravity-studio-core-go' 'module paths leaked into the binary'
check_absent 'pkg/service/' 'internal source package path leaked into the binary'
check_absent 'pkg/proxy/' 'internal source package path leaked into the binary'
check_absent 'pkg/pool/' 'internal source package path leaked into the binary'
check_absent 'pkg/host/' 'internal source package path leaked into the binary'
check_absent 'studio_service.go' 'Go source file name leaked into the binary'
check_absent 'composer_hud.js' 'embedded HUD source file name leaked into the binary'
check_absent 'var HUD_ATTR = "data-studio-hud"' 'composer_hud.js plaintext leaked into the binary'
check_absent '实时生成与用量摘要' 'composer_hud.js plaintext UI label leaked into the binary'
check_absent 'readCollapsedPref' 'composer_hud.js plaintext helper leaked into the binary'
check_absent 'StudioService.GetSummary' 'unobfuscated frontend RPC call string leaked into the binary'
check_absent '[Events] Failed to bind' 'unobfuscated frontend event error string leaked into the binary'
check_absent '应用偏好与配置' 'unobfuscated frontend i18n text leaked into the binary'
check_absent 'AccountPoolRelayConfigDialog-' 'unobfuscated frontend chunk filename leaked into the binary'
check_absent 'ClaudeScreeningDialog-' 'unobfuscated frontend chunk filename leaked into the binary'
check_absent 'TrayPopoverApp-' 'unobfuscated frontend chunk filename leaked into the binary'
check_absent 'sourceMappingURL=' 'sourceMappingURL directive leaked into the binary'

if ! grep -Eq '_0x[0-9a-f]{4,}' "$strings_file"; then
	fail 'no obfuscated JavaScript identifiers detected inside binary'
fi

[ "$failed" -eq 0 ] || exit 1
echo "[release-check] OK: $bin"
