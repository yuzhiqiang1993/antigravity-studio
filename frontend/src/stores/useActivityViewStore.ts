import { create } from 'zustand';
import { persist } from 'zustand/middleware';
import type { ActivityListDensity, ActivityListMode } from '../screens/Activity/activityCluster';

interface ActivityViewState {
  density: ActivityListDensity;
  activityListMode: ActivityListMode;
  overviewListMode: ActivityListMode;
  setDensity: (density: ActivityListDensity) => void;
  setActivityListMode: (mode: ActivityListMode) => void;
  setOverviewListMode: (mode: ActivityListMode) => void;
}

/**
 * 调用日志与调度记录列表视图状态管理（持久化到 LocalStorage）
 * 支持在「完整 / 精简」展示密度与「按会话聚合 / 时间流水」组织方式之间自由正交切换。
 */
export const useActivityViewStore = create<ActivityViewState>()(
  persist(
    (set) => ({
      density: 'compact',
      activityListMode: 'cluster',
      overviewListMode: 'cluster',
      setDensity: (density) => set({ density }),
      setActivityListMode: (activityListMode) => set({ activityListMode }),
      setOverviewListMode: (overviewListMode) => set({ overviewListMode }),
    }),
    {
      name: 'antigravity-activity-view',
    }
  )
);
