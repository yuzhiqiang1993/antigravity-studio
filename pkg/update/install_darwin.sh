#!/bin/bash
set -euo pipefail

LOG_FILE="$(dirname "$0")/@@LOG_NAME@@"
MOUNT_POINT=""
STAGING_APP=""
FAIL_REASON=""
log_msg() (
  umask 077
  printf '[%s] %s\n' "$(date '+%Y-%m-%d %H:%M:%S')" "$1" >> "$LOG_FILE" 2>/dev/null || true
)
cleanup() {
  local rc=$?
  if [ -n "${STAGING_APP:-}" ] && [ -e "$STAGING_APP" ]; then
    rm -rf "$STAGING_APP" 2>/dev/null || true
  fi
  if [ -n "${MOUNT_POINT:-}" ]; then
    hdiutil detach "$MOUNT_POINT" -quiet 2>/dev/null || true
  fi
  if [ "$rc" -ne 0 ]; then
    log_msg "自动安装失败 (code=$rc): ${FAIL_REASON:-未知错误}"
    osascript -e 'on run argv' \
      -e 'display dialog ("Antigravity Studio 自动更新失败，请手动打开安装包完成升级。" & return & return & "安装包：" & (item 1 of argv) & return & "日志：" & (item 2 of argv)) with title "更新失败" buttons {"好"} default button "好" with icon caution' \
      -e 'end run' "${ANTIGRAVITY_DMG_PATH:-}" "$LOG_FILE" >/dev/null 2>&1 || true
  fi
  rm -f "$0" 2>/dev/null || true
}
trap cleanup EXIT

if [ -z "${ANTIGRAVITY_UPDATE_PID:-}" ] || [ -z "${ANTIGRAVITY_DMG_PATH:-}" ] || \
   [ -z "${ANTIGRAVITY_INSTALL_DIR:-}" ] || [ -z "${ANTIGRAVITY_APP_NAME:-}" ]; then
  FAIL_REASON="环境变量不完整"
  exit 1
fi
log_msg "=== macOS 更新接力开始 pid=${ANTIGRAVITY_UPDATE_PID} ==="

for _ in $(seq 1 60); do
  kill -0 "$ANTIGRAVITY_UPDATE_PID" 2>/dev/null || break
  sleep 0.5
done
if kill -0 "$ANTIGRAVITY_UPDATE_PID" 2>/dev/null; then
  FAIL_REASON="等待旧进程退出超时"
  exit 1
fi

FAIL_REASON="挂载更新镜像失败"
MOUNT_POINT=$(hdiutil attach -nobrowse -readonly -noverify "$ANTIGRAVITY_DMG_PATH" -plist 2>/dev/null | \
  grep -A1 '<key>mount-point</key>' | grep '<string>' | sed 's/.*<string>\(.*\)<\/string>/\1/' | head -n 1)
if [ -z "$MOUNT_POINT" ]; then
  exit 1
fi

SRC_APP=""
for app in "$MOUNT_POINT"/*.app; do
  if [ -d "$app" ]; then
    SRC_APP="$app"
    break
  fi
done
if [ -z "$SRC_APP" ]; then
  FAIL_REASON="镜像内未找到 .app 应用包"
  exit 1
fi

TARGET_APP="${ANTIGRAVITY_INSTALL_DIR}/${ANTIGRAVITY_APP_NAME}"
STAGING_APP="${ANTIGRAVITY_INSTALL_DIR}/.${ANTIGRAVITY_APP_NAME}.staging.$$"
rm -rf "$STAGING_APP" 2>/dev/null || true

# 先完整拷贝至同目录临时包，确认写入权限与磁盘空间充足后再替换旧版本
FAIL_REASON="拷贝新版本至安装目录失败"
ditto "$SRC_APP" "$STAGING_APP"

BACKUP_APP=""
if [ -d "$TARGET_APP" ]; then
  TRASH_APP="${HOME}/.Trash/${ANTIGRAVITY_APP_NAME}_$(date +%s)_$$"
  if mv "$TARGET_APP" "$TRASH_APP" 2>/dev/null; then
    BACKUP_APP="$TRASH_APP"
  else
    BACKUP_APP="${ANTIGRAVITY_INSTALL_DIR}/.${ANTIGRAVITY_APP_NAME}.backup.$$"
    rm -rf "$BACKUP_APP" 2>/dev/null || true
    mv "$TARGET_APP" "$BACKUP_APP"
  fi
fi

FAIL_REASON="替换旧版本应用失败"
if ! mv "$STAGING_APP" "$TARGET_APP"; then
  if [ -n "$BACKUP_APP" ] && [ -d "$BACKUP_APP" ] && [ ! -e "$TARGET_APP" ]; then
    mv "$BACKUP_APP" "$TARGET_APP" 2>/dev/null || true
  fi
  exit 1
fi
STAGING_APP=""
if [[ "${BACKUP_APP:-}" == "${ANTIGRAVITY_INSTALL_DIR}/."* ]]; then
  rm -rf "$BACKUP_APP" 2>/dev/null || true
fi

hdiutil detach "$MOUNT_POINT" -quiet 2>/dev/null || true
MOUNT_POINT=""
FAIL_REASON=""
log_msg "安装成功，正在重启应用"
open "$TARGET_APP"
