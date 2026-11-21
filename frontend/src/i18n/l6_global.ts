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

} as const;

export const L6_GLOBAL_EN = {
  hostStopSuccess: 'Closed $hostName',
  hostActionFailed: '$host action failed: $error',
  hostStatusChecking: 'Checking...',
  hostStatusCheckFailed: 'Failed to check host status: $error',

} as const;
