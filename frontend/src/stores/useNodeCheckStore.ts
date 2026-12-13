import { create } from 'zustand';
import { StudioApi } from '../ipc/bindings';
import type { NodeCheckRequest, NodeCheckSnapshot, NodeCheckSources } from '../types/ipc';
import { effectiveNodeCheckReport } from '../domain/network/nodeCheckPresentation';

export type NodeCheckDialogView = 'results' | 'setup';

interface NodeCheckState {
  sources: NodeCheckSources;
  snapshot: NodeCheckSnapshot;
  /** 最近一次包含有效明细的完整报告：新任务取消或失败时仍可回看，避免被迫重测。 */
  lastCompletedSnapshot: NodeCheckSnapshot | null;
  loading: boolean;
  dialogOpen: boolean;
  dialogView: NodeCheckDialogView;
  openDialog: (view?: NodeCheckDialogView) => void;
  setDialogView: (view: NodeCheckDialogView) => void;
  closeDialog: () => void;
  apply: (snapshot: NodeCheckSnapshot) => void;
  restore: () => Promise<void>;
  discover: () => Promise<void>;
  pickProfile: () => Promise<string>;
  pickKernel: () => Promise<string>;
  start: (request: NodeCheckRequest) => Promise<void>;
  cancel: () => Promise<void>;
}

export function isNodeCheckRunning(stage: string): boolean {
  return ['preparing', 'screening', 'deep', 'waiting', 'cancelling'].includes(stage);
}

// 启动与窗口重建时从后端取回最近一次已持久化的脱敏报告或当前进度。
export const useNodeCheckStore = create<NodeCheckState>((set, get) => ({
  sources: { profiles: [], kernels: [], direct_allowed: false },
  snapshot: {
    run_id: 0, revision: 0, stage: 'idle', total: 0, completed: 0,
    qualified: 0, skipped: 0, notices: 0, error: '', results: [],
  },
  lastCompletedSnapshot: null,
  loading: false,
  dialogOpen: false,
  dialogView: 'setup',
  openDialog: (view) => {
    const state = get();
    const hasReport = effectiveNodeCheckReport(state.snapshot, state.lastCompletedSnapshot) !== null;
    const nextView: NodeCheckDialogView =
      view === 'setup' ? 'setup' : view === 'results' || hasReport ? 'results' : 'setup';
    set({ dialogOpen: true, dialogView: nextView });
  },
  setDialogView: (view) => set({ dialogView: view }),
  closeDialog: () => set({ dialogOpen: false }),
  apply: (snapshot) => {
    const current = get().snapshot;
    if (snapshot.run_id < current.run_id ||
      (snapshot.run_id === current.run_id && snapshot.revision <= current.revision)) return;
    const hasResults = snapshot.results.length > 0;
    const nextLastCompleted = hasResults ? snapshot : get().lastCompletedSnapshot;
    const finishedNow = isNodeCheckRunning(current.stage) && !isNodeCheckRunning(snapshot.stage);
    set({
      snapshot,
      lastCompletedSnapshot: nextLastCompleted,
      ...(finishedNow && hasResults ? { dialogView: 'results' } : {}),
    });
  },
  restore: async () => {
    await StudioApi.getNodeCheckSnapshot().then(get().apply).catch(() => {});
  },
  discover: async () => {
    if (get().loading) return;
    set({ loading: true });
    try {
      set({ sources: await StudioApi.discoverNodeSources() });
    } finally {
      set({ loading: false });
    }
  },
  pickProfile: async () => {
    const profile = await StudioApi.selectNodeConfig();
    if (!profile) return '';
    const sources = get().sources;
    if (!sources.profiles.some((item) => item.id === profile.id)) {
      set({ sources: { ...sources, profiles: [...sources.profiles, profile] } });
    }
    return profile.id;
  },
  pickKernel: async () => {
    const kernel = await StudioApi.selectNodeKernel();
    if (!kernel) return '';
    const sources = get().sources;
    if (!sources.kernels.some((item) => item.id === kernel.id)) {
      set({ sources: { ...sources, kernels: [...sources.kernels, kernel] } });
    }
    return kernel.id;
  },
  start: async (request) => {
    const next = await StudioApi.startNodeCheck(request);
    get().apply(next);
    set({ dialogView: 'results' });
  },
  cancel: async () => get().apply(await StudioApi.cancelNodeCheck(get().snapshot.run_id)),
}));
