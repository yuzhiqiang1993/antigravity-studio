import { create } from 'zustand';
import { StudioApi } from '../ipc/bindings';
import type { NodeCheckRequest, NodeCheckSnapshot, NodeCheckSources } from '../types/ipc';

interface NodeCheckState {
  sources: NodeCheckSources;
  snapshot: NodeCheckSnapshot;
  loading: boolean;
  dialogOpen: boolean;
  openDialog: () => void;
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

// 只保存本次桌面进程的脱敏结果；窗口重建后从后端取回进度。
export const useNodeCheckStore = create<NodeCheckState>((set, get) => ({
  sources: { profiles: [], kernels: [], direct_allowed: false },
  snapshot: {
    run_id: 0, revision: 0, stage: 'idle', total: 0, completed: 0,
    qualified: 0, skipped: 0, notices: 0, error: '', results: [],
  },
  loading: false,
  dialogOpen: false,
  openDialog: () => set({ dialogOpen: true }),
  closeDialog: () => set({ dialogOpen: false }),
  apply: (snapshot) => {
    const current = get().snapshot;
    if (snapshot.run_id < current.run_id ||
      (snapshot.run_id === current.run_id && snapshot.revision <= current.revision)) return;
    set({ snapshot });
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
  start: async (request) => get().apply(await StudioApi.startNodeCheck(request)),
  cancel: async () => get().apply(await StudioApi.cancelNodeCheck(get().snapshot.run_id)),
}));
