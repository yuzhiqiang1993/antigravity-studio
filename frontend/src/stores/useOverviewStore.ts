import { create } from 'zustand';
import type {
  SystemSummary,
  HostDetailedStatus,
  ActivityLog,
  TopologyEvent,
  ActiveSessionTrack,
} from '../types';
import { StudioApi } from '../ipc/bindings';
import { resolveHostIntegrationState } from '../utils/hostIntegrationState';

function mapSessionToTrack(s: any): ActiveSessionTrack {
  let phase: 'forward' | 'thinking' | 'streaming' | 'completed' = 'forward';
  const fp = String(s.flow_phase || s.phase || '').toUpperCase();
  if (fp === 'THINKING') phase = 'thinking';
  else if (fp === 'STREAMING_BACK' || fp === 'STREAMING') phase = 'streaming';
  else if (fp === 'COMPLETED' || fp === 'FINISHED') phase = 'completed';

  let host: 'ide' | 'cursor' | 'vscode' | 'cli' | 'app' = 'app';
  // `source_type` 是后端权威字段（source_host 在部分载荷里不存在）
  const sh = String(s.source_host || s.source_type || s.client || '').toLowerCase();
  // 展示名 "Antigravity App" 与历史值 "Antigravity 2.0" 都要归到 app
  if (sh.includes('antigravity app') || sh.includes('antigravity 2.0') || sh === 'app' || sh === 'standalone_app') host = 'app';
  else if (sh.includes('ide')) host = 'ide';
  else if (sh.includes('cursor')) host = 'cursor';
  else if (sh.includes('vscode') || sh.includes('vs code') || sh.includes('extension') || sh.includes('cockpit')) host = 'vscode';
  else if (sh.includes('cli') || sh.includes('agy')) host = 'cli';

  return {
    ...s,
    id: s.id || s.session_id || s.request_id || '',
    sourceHost: host,
    modelId: s.model_name || s.model_id || '',
    accountEmail: s.account_email || s.account_name || '',
    startTime: Date.now() - (s.elapsed_seconds || 0) * 1000,
    tokens: s.tokens ?? s.token_count ?? 0,
    speedTps: s.tokens_per_second || s.speed_tps || 0,
    isRelayed: Boolean(s.is_relayed),
    phase,
    isSubagent: Boolean(s.is_subagent ?? s.isSubagent),
    is_subagent: Boolean(s.is_subagent ?? s.isSubagent),
  };
}

export interface OverviewState {
  summary: SystemSummary | null;
  hosts: HostDetailedStatus[];
  /** 首次宿主探测是否已有结果：区分「探测中」与「确实没有安装」 */
  hostsLoaded: boolean;
  recentLogs: ActivityLog[];
  latestEvent: TopologyEvent | null;
  activeSessions: ActiveSessionTrack[];
  tickerCollapsed: boolean;

  fetchSummary: () => Promise<void>;
  fetchOverviewData: () => Promise<void>;
  fetchHosts: () => Promise<void>;
  fetchRecentLogs: (limit?: number) => Promise<void>;
  toggleHostProxy: (hostType: string, enabled: boolean) => Promise<void>;
  handleHostStatusChanged: (event: any) => void;
  restartProxy: (desiredPort: number) => Promise<number>;
  setLatestEvent: (event: any) => void;
  setTickerCollapsed: (collapsed: boolean) => void;
  setActiveSessions: (sessions: ActiveSessionTrack[]) => void;
}

export const useOverviewStore = create<OverviewState>()((set, get) => ({
  summary: null,
  hosts: [],
  hostsLoaded: false,
  recentLogs: [],
  latestEvent: null,
  activeSessions: [],
  tickerCollapsed: false,

  fetchSummary: async () => {
    try {
      const summary = await StudioApi.getSummary();
      set({ summary });
      await get().fetchOverviewData();
    } catch (e) {
      console.error('[useOverviewStore] fetchSummary error:', e);
    }
  },

  fetchOverviewData: async () => {
    try {
      const data = await StudioApi.getOverviewData();
      if (data) {
        if (data.hosts) {
          set({ hosts: data.hosts as any, hostsLoaded: true });
        }
        const sessions = data.topology_sessions ?? data.active_sessions;
        if (Array.isArray(sessions)) {
          set({ activeSessions: sessions.map(mapSessionToTrack) });
        }
      }
    } catch (e) {
      console.error('[useOverviewStore] fetchOverviewData error:', e);
    }
  },

  fetchHosts: async () => {
    try {
      const hosts = await StudioApi.getHosts();
      set({ hosts, hostsLoaded: true });
    } catch (e) {
      console.error('[useOverviewStore] fetchHosts error:', e);
      // 探测失败也要结束骨架屏，否则会永久停在加载态
      set({ hostsLoaded: true });
    }
  },

  fetchRecentLogs: async (limit = 10) => {
    try {
      const recentLogs = await StudioApi.getRecentLogs(limit);
      set({ recentLogs });
    } catch (e) {
      console.error('[useOverviewStore] fetchRecentLogs error:', e);
    }
  },

  handleHostStatusChanged: (event: any) => {
    if (!event || !event.host_type) return;
    const targetType = String(event.host_type).toLowerCase();
    // 不带状态的事件（如后台版本检查完成）只用于刷新展示，
    // 不能当成已切回直连，否则会把已开启的代理开关误置为关闭。
    const nextState = resolveHostIntegrationState(event);
    if (!nextState) {
      void get().fetchHosts();
      return;
    }
    set((state) => ({
      hosts: state.hosts.map((h) => {
        const matches =
          (targetType === 'app' && (h.type === 'app' || h.type === 'standalone_app')) ||
          (targetType === 'extension' && (h.type === 'extension' || h.type === 'vscode')) ||
          (targetType === 'cli' && h.type === 'cli') ||
          (targetType === 'ide' && h.type === 'ide');
        if (matches) {
          return { ...h, integration_state: nextState };
        }
        return h;
      }),
    }));
  },

  toggleHostProxy: async (hostType: string, enabled: boolean) => {
    const nextState = enabled ? 'MANAGED' : 'DIRECT';
    const previousHosts = get().hosts;

    // 1. 立即乐观更新 UI 状态，确保开关切换具有零延迟即时视觉反馈
    set((state) => ({
      hosts: state.hosts.map((h) => {
        const matches =
          (hostType === 'app' && (h.type === 'app' || h.type === 'standalone_app')) ||
          (hostType === 'extension' && (h.type === 'extension' || h.type === 'vscode')) ||
          (hostType === 'cli' && h.type === 'cli') ||
          (hostType === 'ide' && h.type === 'ide');
        if (matches) {
          return { ...h, integration_state: nextState };
        }
        return h;
      }),
    }));

    try {
      if (enabled) {
        await StudioApi.injectHostProxy(hostType);
      } else {
        await StudioApi.restoreHostProxy(hostType);
      }
    } catch (err) {
      // 失败时回滚乐观更新
      set({ hosts: previousHosts });
      throw err;
    } finally {
      // 异步与后端真实探测状态保持最终一致性
      await get().fetchHosts();
    }
  },

  restartProxy: async (desiredPort: number) => {
    const actualPort = await StudioApi.restartProxy(desiredPort);
    await get().fetchSummary();
    return actualPort;
  },

  setLatestEvent: (event: any) => {
    if (!event) return;
    if (Array.isArray(event)) {
      set({ activeSessions: event.map(mapSessionToTrack) });
    } else if (event.sessions && Array.isArray(event.sessions)) {
      set({
        latestEvent: event,
        activeSessions: event.sessions.map(mapSessionToTrack),
      });
    } else {
      set({ latestEvent: event });
    }
  },
  setTickerCollapsed: (tickerCollapsed) => set({ tickerCollapsed }),
  setActiveSessions: (activeSessions) =>
    set({ activeSessions: (activeSessions ?? []).map(mapSessionToTrack) }),
}));
