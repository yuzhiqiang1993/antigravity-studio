import type { ActivityLog } from '../../types';

export const RECENT_LOG_LIMIT = 20;

export function mergeRecentLogs(logs: ActivityLog[], limit: number = RECENT_LOG_LIMIT): ActivityLog[] {
  return [
    ...new Map(
      logs
        .filter((log) => log && log.id && log.status_code !== 0)
        .map((log) => [log.id, log])
    ).values(),
  ]
    .sort((a, b) => b.timestamp - a.timestamp)
    .slice(0, limit);
}
