import { create } from 'zustand';
import { persist } from 'zustand/middleware';
import type { ActivityListDensity, ActivityListMode } from '../screens/Activity/activityCluster';

interface ActivityViewState {
  density: ActivityListDensity;
  activityListMode: ActivityListMode;
  overviewListMode: ActivityListMode;
  /** 运行期保留聚落卡片的手动折叠/展开状态（不写入 LocalStorage，防止新增日志或切页时状态丢失）。 */
  collapsedClusterKeys: Record<string, boolean>;
  expandedClusterKeys: Record<string, boolean>;
  setDensity: (density: ActivityListDensity) => void;
  setActivityListMode: (mode: ActivityListMode) => void;
  setOverviewListMode: (mode: ActivityListMode) => void;
  toggleClusterCollapsed: (clusterKey: string) => void;
  toggleClusterExpanded: (clusterKey: string) => void;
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
      collapsedClusterKeys: {},
      expandedClusterKeys: {},
      setDensity: (density) => set({ density }),
      setActivityListMode: (activityListMode) => set({ activityListMode }),
      setOverviewListMode: (overviewListMode) => set({ overviewListMode }),
      toggleClusterCollapsed: (clusterKey) =>
        set((state) => ({
          collapsedClusterKeys: {
            ...state.collapsedClusterKeys,
            [clusterKey]: !state.collapsedClusterKeys[clusterKey],
          },
        })),
      toggleClusterExpanded: (clusterKey) =>
        set((state) => ({
          expandedClusterKeys: {
            ...state.expandedClusterKeys,
            [clusterKey]: !state.expandedClusterKeys[clusterKey],
          },
        })),
    }),
    {
      name: 'antigravity-activity-view',
      partialize: (state) => ({
        density: state.density,
        activityListMode: state.activityListMode,
        overviewListMode: state.overviewListMode,
      }),
    }
  )
);
