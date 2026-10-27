/**
 * L5 攻坚线 —— Sessions 页面增量 i18n 词条。
 *
 * 归属：仅 Sessions 页面（`screens/Sessions/**`）使用。
 * 契约：`L5_SESSIONS_ZH` 与 `L5_SESSIONS_EN` 的 **key 集合必须完全一致**，
 *       且不得与 `zh_CN.ts` / `en_US.ts` 中的既有 key 重复（重复即覆盖，属缺陷）。
 *
 * 模板占位符支持三种写法，由 `useTranslation().t(key, params)` 统一替换：
 *   - `$count`            （CMP 原生写法，词边界安全）
 *   - `${seconds}`        （CMP 模板字符串写法）
 *   - `{{param}}`         （既有字典写法）
 */
export const L5_SESSIONS_ZH = {
  sessionsSourceInferred: '推测：$host',
  sessionsSourceUnknown: '宿主未知',
  sessionsSourceIncompleteBadge: '宿主检测不完整',
  sessionsSourceIncompleteNotice: '宿主引用检测不完整，会话列表和筛选计数可能有遗漏。请刷新后重试。',
  sessionsSourceIncompleteEmpty: '宿主检测不完整，暂无法确认是否有会话',
  sessionsLoadFailed: '会话列表读取失败',
  sessionsLoadFailedStaleNotice: '会话列表读取失败，当前数据可能已过期。请刷新后重试。',
  sessionsDeleteSharedWarning: '共享会话可能同时影响其他宿主。',

} as const;

export const L5_SESSIONS_EN = {
  sessionsSourceInferred: 'Inferred: $host',
  sessionsSourceUnknown: 'Unknown host',
  sessionsSourceIncompleteBadge: 'Host detection incomplete',
  sessionsSourceIncompleteNotice: 'Host reference detection is incomplete. Sessions or filter counts may be missing. Try refreshing.',
  sessionsSourceIncompleteEmpty: 'Host detection is incomplete; session history cannot be confirmed',
  sessionsLoadFailed: 'Failed to load sessions',
  sessionsLoadFailedStaleNotice: 'Failed to load sessions. The current data may be out of date. Try refreshing.',
  sessionsDeleteSharedWarning: 'Deleting a shared session may also affect other hosts.',

} as const;
