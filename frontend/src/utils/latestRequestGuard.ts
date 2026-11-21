/**
 * 可重置的并发最新请求守卫（Latest-Request-Wins）。
 * 用于替代模块顶层散落的 `let seq = 0` 变量，支持显式失效与测试重置。
 */
export interface LatestRequestGuard {
  /** 分配一个新的递增请求令牌，使所有更早发出的请求失效。 */
  next: () => number;
  /** 仅使已发出的请求失效（推进序号），返回新版本。 */
  invalidate: () => number;
  /** 判断指定令牌是否仍是当前最新请求。 */
  isCurrent: (token: number) => boolean;
  /** 读取当前版本号。 */
  current: () => number;
  /** 重置计数器（用于卸载或测试隔离）。 */
  reset: () => void;
}

export function createLatestRequestGuard(): LatestRequestGuard {
  let seq = 0;
  return {
    next: () => ++seq,
    invalidate: () => ++seq,
    isCurrent: (token: number) => token === seq,
    current: () => seq,
    reset: () => {
      seq = 0;
    },
  };
}
