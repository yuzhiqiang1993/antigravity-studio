import { create } from 'zustand';
import { persist } from 'zustand/middleware';
import type { ActivityListDensity, ActivityListMode } from '../domain/activity/activityCluster';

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

const MAX_CLUSTER_STATE_ENTRIES = 200;

function capClusterStateMap(
  prev: Record<string, boolean>,
  clusterKey: string,
): Record<string, boolean> {
  const nextVal = !prev[clusterKey];
  const entries = Object.entries(prev).filter(([k]) => k !== clusterKey);
  entries.push([clusterKey, nextVal]);
  const trimmed =
    entries.length > MAX_CLUSTER_STATE_ENTRIES
      ? entries.slice(entries.length - MAX_CLUSTER_STATE_ENTRIES)
      : entries;
  return Object.fromEntries(trimmed);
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
          collapsedClusterKeys: capClusterStateMap(state.collapsedClusterKeys, clusterKey),
        })),
      toggleClusterExpanded: (clusterKey) =>
        set((state) => ({
          expandedClusterKeys: capClusterStateMap(state.expandedClusterKeys, clusterKey),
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
