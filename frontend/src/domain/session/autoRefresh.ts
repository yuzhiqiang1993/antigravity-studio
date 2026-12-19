export const SESSION_REFRESH_DEFAULT_SECONDS = 60;
export const SESSION_REFRESH_INTERVALS = [0, 10, 30, SESSION_REFRESH_DEFAULT_SECONDS, 300];

/** 首次可见时加载；后续从请求完成（含失败）起计时，0 表示关闭自动刷新。 */
export function getSessionRefreshDelay(
  lastFinishedAt: number | null,
  intervalSeconds: number,
  now: number
): number | null {
  if (lastFinishedAt === null) return 0;
  if (intervalSeconds <= 0) return null;
  return Math.max(0, lastFinishedAt + intervalSeconds * 1000 - now);
}

/**
 * 自动刷新周期的乐观更新回滚。
 * 保存失败时必须恢复提交前的值，不能把失败的新值再次写回。
 */
export function resolveAutoRefreshAfterSaveFailure(
  previousSeconds: number,
  attemptedSeconds: number,
  saveSucceeded: boolean
): number {
  return saveSucceeded ? attemptedSeconds : previousSeconds;
}
