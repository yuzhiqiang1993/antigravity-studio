import { StudioService } from "../../mygo";
import type { ActivityLog, ActivityLogFilter, ActivityPayload } from "../../types/ipc";

export const activityApi = {

  // Activity Logs & Payload Audit
  // 概览只查询已结束的调用；失败交给 store 处理，不能用空列表覆盖已有记录。
  getRecentLogs: async (limit: number = 20): Promise<ActivityLog[]> => {
    return (await StudioService.getRecentLogs(limit)) || [];
  },

  // 时间范围与多维过滤共用后端查询，分页及统计由后端统一计算。
  queryLogsFiltered: async (query: ActivityLogFilter) => {
    try {
      const res = await StudioService.getActivityLogs(query);
      return res;
    } catch (err) {
      console.warn('[IPC] queryLogsFiltered fallback:', err);
      return null;
    }
  },

  // 聚合所选时间与筛选范围内的全部样本，不受分页影响。
  getModelLatencyStats: (query: ActivityLogFilter) => StudioService.getModelLatencyStats(query),

  getActivityDbDirectory: async () => {
    try {
      return (await StudioService.getActivityDbDirectory()) as string;
    } catch (err) {
      console.warn('[IPC] getActivityDbDirectory fallback:', err);
      return '';
    }
  },

  getActivityFilterFacets: async (limit: number = 50, query: ActivityLogFilter | null = null) => {
    try {
      const res = await StudioService.getActivityFilterFacets(limit, query);
      return res;
    } catch (err) {
      console.warn('[IPC] getActivityFilterFacets fallback:', err);
      return null;
    }
  },

  getLogPayload: async (logId: string): Promise<ActivityPayload | null> => {
    try {
      return await StudioService.getLogPayload(logId);
    } catch (err) {
      console.warn('[IPC] getLogPayload fallback:', err);
      return null;
    }
  },

  clearLogs: async (): Promise<void> => {
    await StudioService.clearLogs();
  },

  /** 活动日志库物理占用（db + wal + shm），返回字节数。 */
  getActivityDbSizeBytes: async (): Promise<number> => {
    try {
      return (await StudioService.getActivityDbSizeBytes()) || 0;
    } catch (err) {
      console.warn('[IPC] getActivityDbSizeBytes fallback:', err);
      return 0;
    }
  },

  // 日志页自动滚动开关持久化
  setActivityAutoScroll: async (enabled: boolean): Promise<void> => {
    try {
      await StudioService.setActivityAutoScroll(enabled);
    } catch (err) {
      console.warn('[IPC] setActivityAutoScroll failed:', err);
    }
  },
};
