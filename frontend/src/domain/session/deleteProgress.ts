export type SessionDeletePhase =
  | 'preparing'
  | 'deleting_files'
  | 'syncing_hosts'
  | 'notifying_hosts'
  | 'refreshing';

export interface SessionDeleteTask {
  active: boolean;
  batch: boolean;
  targetIds: ReadonlySet<string>;
  targetTitle?: string;
  phase: SessionDeletePhase;
  completed: number;
  total: number;
}

const PHASE_ORDER: Record<SessionDeletePhase, number> = {
  preparing: 0,
  deleting_files: 1,
  syncing_hosts: 2,
  notifying_hosts: 3,
  refreshing: 4,
};

export function normalizeSessionDeletePhase(raw: string): SessionDeletePhase | 'done' | null {
  switch (raw) {
    case 'preparing':
    case 'deleting_files':
    case 'syncing_hosts':
    case 'notifying_hosts':
    case 'refreshing':
    case 'done':
      return raw;
    default:
      return null;
  }
}

export function shouldApplySessionDeleteProgress(
  current: SessionDeleteTask,
  nextPhase: SessionDeletePhase,
  nextCompleted: number,
): boolean {
  const curRank = PHASE_ORDER[current.phase];
  const nextRank = PHASE_ORDER[nextPhase];
  if (nextRank > curRank) return true;
  if (nextRank < curRank) return false;
  return nextCompleted >= current.completed;
}

/**
 * 将多阶段会话删除进度映射为单调递增的展示百分比；
 * 准备阶段返回 null，前端展示流动不确定进度条。
 */
export function resolveSessionDeletePercent(
  phase: SessionDeletePhase,
  completed: number,
  total: number,
): number | null {
  if (phase === 'preparing') return null;
  const safeTotal = Math.max(1, total);
  const ratio = Math.min(1, Math.max(0, completed / safeTotal));
  switch (phase) {
    case 'deleting_files':
      return Math.round(10 + ratio * 55);
    case 'syncing_hosts':
      return Math.round(65 + ratio * 23);
    case 'notifying_hosts':
      return 92;
    case 'refreshing':
      return 96;
  }
}
