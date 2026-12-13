import type { ActivityLog } from '../../types';

export const RECENT_LOG_LIMIT = 20;

function newestFirst(a: ActivityLog, b: ActivityLog) {
  return b.timestamp - a.timestamp;
}

export function mergeRecentLogs(logs: ActivityLog[], limit: number = RECENT_LOG_LIMIT): ActivityLog[] {
  const byID = new Map<string, ActivityLog>();
  for (const log of logs) {
    if (log?.id && log.status_code !== 0) byID.set(log.id, log);
  }
  return [...byID.values()].sort(newestFirst).slice(0, limit);
}

/** 列表已按 ID 去重。原位替换后稳定排序，让时间相同的记录保持首次出现顺序。 */
export function upsertRecentLog(logs: ActivityLog[], log: ActivityLog): ActivityLog[] {
  const index = logs.findIndex((item) => item.id === log.id);
  if (index >= 0 && logs[index] === log) return logs;
  const next = logs.slice();
  if (index < 0) next.push(log);
  else next[index] = log;
  next.sort(newestFirst);
  if (next.length > RECENT_LOG_LIMIT) {
    next.length = RECENT_LOG_LIMIT;
    if (logs.length === next.length && next.every((item, i) => item === logs[i])) return logs;
  }
  return next;
}
