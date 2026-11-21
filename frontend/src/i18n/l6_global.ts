/**
 * 全局共享模块词条。
 *
 * 归属：`components/**`、`stores/**`、`utils/**`、`ipc/**`、`screens/Settings/**`
 *       以及跨页面复用的宿主 / 服务商 / 筛选器 / 调度状态文案。
 *
 * 契约：`L6_GLOBAL_ZH` 与 `L6_GLOBAL_EN` 的 key 集合必须一致，且不与其它词典文件重复。
 */
export const L6_GLOBAL_ZH = {
  // ── 宿主进程动作 ──
  hostStopSuccess: '已关闭 $hostName',
  hostActionFailed: '$host 操作执行失败：$error',
  hostStatusChecking: '探测中...',
  hostStatusCheckFailed: '检查宿主状态异常：$error',

  // ── Store 状态与后台任务提示 ──
  storeFetchSessionsFailed: '获取会话列表失败',
  storeSaveThemeFailed: '保存主题失败: $error',
  storeSavePaletteFailed: '保存配色失败: $error',
  storeSaveLanguageFailed: '保存语言失败: $error',
  storeUpdateCheckFailed: '更新检查失败',
  storeUpdateCheckFailedDetail: '检查更新失败：$error',
  storeUpdateIgnoredNotice: '已忽略 v$version，可在关于页重新检查更新',
  storeUpdateStartDownloadFailed: '启动下载失败',
  storeUpdateAlreadyLatest: '当前已是最新版本',
  accountsWakeStatusStopped: '已停止',

} as const;

export const L6_GLOBAL_EN = {
  hostStopSuccess: 'Closed $hostName',
  hostActionFailed: '$host action failed: $error',
  hostStatusChecking: 'Checking...',
  hostStatusCheckFailed: 'Failed to check host status: $error',

  // ── Store notices & background task messages ──
  storeFetchSessionsFailed: 'Failed to load sessions',
  storeSaveThemeFailed: 'Failed to save theme: $error',
  storeSavePaletteFailed: 'Failed to save palette: $error',
  storeSaveLanguageFailed: 'Failed to save language: $error',
  storeUpdateCheckFailed: 'Update check failed',
  storeUpdateCheckFailedDetail: 'Update check failed: $error',
  storeUpdateIgnoredNotice: 'Ignored v$version; you can re-check for updates in About',
  storeUpdateStartDownloadFailed: 'Failed to start download',
  storeUpdateAlreadyLatest: 'You are already on the latest version',
  accountsWakeStatusStopped: 'Stopped',

} as const;
