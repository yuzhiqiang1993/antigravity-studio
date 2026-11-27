#!/bin/sh
# 校验混淆加固产物：
# 1. Go 构建元数据、模块路径（含 mygo 框架路径）与源码文件名必须剥离；
# 2. 前端静态资源目录树（mygo_frontend）与内嵌脚本/大模板必须全部处于加密状态，不得在二进制暴露明文；
# 3. 主模块内部核心业务导出方法名与命名字符串枚举必须被同态混淆，不得暴露给逆向反编译器。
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

# 1. 模块路径与源码文件名
check_absent 'antigravity-studio-core-go' 'module paths leaked into the binary'
if [ "${STUDIO_GARBLE_LITERALS:-1}" = "1" ]; then
	check_absent 'github.com/egoist/mygo' 'desktop framework module paths leaked into the binary'
fi
check_absent 'pkg/service/' 'internal source package path leaked into the binary'
check_absent 'pkg/proxy/' 'internal source package path leaked into the binary'
check_absent 'pkg/pool/' 'internal source package path leaked into the binary'
check_absent 'pkg/host/' 'internal source package path leaked into the binary'
check_absent 'pkg/quota/' 'internal source package path leaked into the binary'
check_absent 'pkg/store/' 'internal source package path leaked into the binary'
check_absent 'studio_service.go' 'Go source file name leaked into the binary'
check_absent 'composer_hud.js' 'embedded HUD source file name leaked into the binary'
check_absent 'credential_failure_markers.json' 'embedded JSON filename leaked into the binary'

# 2. 加密嵌入前端 VFS、HUD 脚本与大段 HTML/PowerShell 模板（>2KB 盲区防护）
check_absent 'mygo_frontend' 'plaintext frontend embed.FS directory table leaked into the binary'
check_absent 'studio_assets.bin' 'encrypted asset filename leaked into the binary'
check_absent 'studio-dialog-root' 'plaintext index.html DOM leaked into the binary'
check_absent '<title>Antigravity Studio' 'plaintext OAuth HTML template (>2KB) leaked into the binary'
if [ "${STUDIO_GARBLE_LITERALS:-1}" = "1" ]; then
	check_absent '{{APP_ICON_SRC}}' 'short OAuth template placeholder leaked into the binary'
fi
check_absent 'STUDIO_REAL_AGY' 'plaintext CLI wrapper script leaked into the binary'
check_absent 'Write-UpdateLog' 'plaintext Windows update PowerShell script leaked into the binary'
check_absent 'antigravity_update.log' 'plaintext update script log marker leaked into the binary'
check_absent 'var HUD_ATTR = "data-studio-hud"' 'composer_hud.js plaintext leaked into the binary'
check_absent 'data-studio-hud' 'composer_hud.js marker leaked into the binary'
if [ "${STUDIO_GARBLE_LITERALS:-1}" = "1" ]; then
	check_absent '__studioBridge' 'short HUD bridge binding name leaked into the binary'
fi
check_absent '实时生成与用量摘要' 'composer_hud.js plaintext UI label leaked into the binary'
check_absent 'readCollapsedPref' 'composer_hud.js plaintext helper leaked into the binary'
check_absent 'StudioService.GetSummary' 'unobfuscated frontend RPC call string leaked into the binary'
check_absent '[Events] Failed to bind' 'unobfuscated frontend event error string leaked into the binary'
check_absent '应用偏好与配置' 'unobfuscated frontend i18n text leaked into the binary'
check_absent 'accountsWakeStep3RunningHint' 'unobfuscated frontend i18n semantic key leaked into the binary'
check_absent 'AccountPoolRelayConfigDialog-' 'unobfuscated frontend chunk filename leaked into the binary'
check_absent 'ClaudeScreeningDialog-' 'unobfuscated frontend chunk filename leaked into the binary'
check_absent 'TrayPopoverApp-' 'unobfuscated frontend chunk filename leaked into the binary'
check_absent 'sourceMappingURL=' 'sourceMappingURL directive leaked into the binary'

# 3. Go 内部核心业务导出方法名（防 garble Exported Methods 盲区回退）
check_absent 'FetchAccountQuota' 'internal quota exported method name leaked into pclntab/reflect'
check_absent 'DetectAdvancedModelsCohort' 'internal model exported method name leaked into pclntab/reflect'
check_absent 'ResolveBYOKModelContextProfile' 'internal catalog exported method name leaked into pclntab/reflect'
check_absent 'CommitSwitchedAccount' 'internal store exported method name leaked into pclntab/reflect'
check_absent 'BroadcastDeleteCascade' 'internal host exported method name leaked into pclntab/reflect'
check_absent 'CountHUDCompletedSteps' 'internal HUD store exported method name leaked into pclntab/reflect'
check_absent 'CloudCodeUserAgent' 'internal host UA exported method name leaked into pclntab/reflect'
check_absent 'ImportEntryViaRefreshToken' 'internal auth exported method name leaked into pclntab/reflect'
check_absent 'ScanHostConversations' 'internal session exported method name leaked into pclntab/reflect'
check_absent 'CleanOldUpdateFiles' 'internal update exported method name leaked into pclntab/reflect'

# 4. Go 命名字符串类型与类型别名枚举常量（防 garble typed/alias string 盲区回退）
check_absent 'FAILOVER_RELAY' 'typed strategy constant leaked in plaintext'
check_absent 'RESET_FIRST' 'typed strategy constant leaked in plaintext'
check_absent 'STICKY_SESSION' 'typed strategy constant leaked in plaintext'
if [ "${STUDIO_GARBLE_LITERALS:-1}" = "1" ]; then
	check_absent 'gemini_generate_content' 'short protocol literal leaked in plaintext'
	check_absent 'openai_chat_completions' 'short protocol literal leaked in plaintext'
	check_absent 'anthropic_messages' 'short protocol literal leaked in plaintext'
fi
check_absent '_studioOpen' 'obfuscation helper symbol prefix leaked in plaintext'

[ "$failed" -eq 0 ] || exit 1
echo "[release-check] OK: $bin"
