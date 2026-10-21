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
