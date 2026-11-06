/**
 * Sessions（会话管理）模块词条。
 *
 * 归属：Sessions 页面（`screens/Sessions/**`）。
 * 契约：`L5_SESSIONS_ZH` 与 `L5_SESSIONS_EN` 的 key 集合必须一致，且不与 `zh_CN.ts` / `en_US.ts` 重复。
 */
export const L5_SESSIONS_ZH = {
  sessionsSourceInferred: '$host',
  sessionsSourceUnknown: '未知客户端',
  sessionsSourceIncompleteBadge: '客户端检测不完整',
  sessionsSourceIncompleteNotice: '宿主引用检测不完整，会话列表和筛选计数可能有遗漏。请刷新后重试。',
  sessionsSourceIncompleteEmpty: '客户端检测不完整，暂无法确认是否有会话',
  sessionsLoadFailed: '会话列表读取失败',
  sessionsLoadFailedStaleNotice: '会话列表读取失败，当前数据可能已过期。请刷新后重试。',
  sessionsDeleteSharedWarning: '共享会话可能同时影响其他客户端。',

} as const;

export const L5_SESSIONS_EN = {
  sessionsSourceInferred: '$host',
  sessionsSourceUnknown: 'Unknown host',
  sessionsSourceIncompleteBadge: 'Host detection incomplete',
  sessionsSourceIncompleteNotice: 'Host reference detection is incomplete. Sessions or filter counts may be missing. Try refreshing.',
  sessionsSourceIncompleteEmpty: 'Host detection is incomplete; session history cannot be confirmed',
  sessionsLoadFailed: 'Failed to load sessions',
  sessionsLoadFailedStaleNotice: 'Failed to load sessions. The current data may be out of date. Try refreshing.',
  sessionsDeleteSharedWarning: 'Deleting a shared session may also affect other hosts.',

} as const;
