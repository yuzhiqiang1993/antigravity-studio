#!/bin/sh
# 校验混淆产物：Go 构建信息与模块路径都应消失。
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

if strings "$bin" | grep -q 'antigravity-studio-core-go'; then
	fail "module paths leaked into the binary"
fi

[ "$failed" -eq 0 ] || exit 1
echo "[release-check] OK: $bin"
