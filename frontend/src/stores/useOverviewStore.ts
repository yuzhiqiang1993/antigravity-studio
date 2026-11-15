import { create } from 'zustand';
import type {
  SystemSummary,
  HostDetailedStatus,
  ActivityLog,
  TopologyEvent,
  ActiveSessionTrack,
} from '../types';
import { StudioApi, requireHostStatuses } from '../ipc/bindings';
import { resolveHostIntegrationState } from '../utils/hostIntegrationState';
import {
  activeSessionTracksEqual,
  useInFlightSessionStore,
} from './useInFlightSessionStore';

export const RECENT_LOG_LIMIT = 20;
let recentLogsRequest = 0;
// Both snapshot endpoints write hosts; only the latest-started request may commit them.
let hostsRequest = 0;
const hostProxyOperations = new Set<string>();

function hostProxyKey(hostType: string): string {
  return hostType === 'standalone_app' ? 'app' : hostType === 'vscode' ? 'extension' : hostType;
}

function mergeHostSnapshot(hosts: HostDetailedStatus[], current: HostDetailedStatus[]): HostDetailedStatus[] {
  return hosts.map((host) => {
    const key = hostProxyKey(host.type);
    if (!hostProxyOperations.has(key)) return host;
    const previous = current.find((item) => hostProxyKey(item.type) === key);
    // 探测仍更新其它字段，但不能覆盖正在操作的宿主的乐观接入状态。
    return previous ? { ...host, integration_state: previous.integration_state } : host;
  });
}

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

function hostEqual(x: HostDetailedStatus, y: HostDetailedStatus): boolean {
  if (x === y) return true;
  return (
    x.type === y.type &&
    x.name === y.name &&
    x.is_installed === y.is_installed &&
    x.is_running === y.is_running &&
    x.active_email === y.active_email &&
    x.integration_state === y.integration_state &&
    x.configuration_state === y.configuration_state &&
    x.configured_endpoint === y.configured_endpoint &&
    x.external_endpoint === y.external_endpoint &&
    x.target_endpoint === y.target_endpoint &&
    x.config_path === y.config_path &&
    x.can_enable === y.can_enable &&
    x.can_disable === y.can_disable &&
    x.can_launch === y.can_launch &&
    x.install_path === y.install_path &&
    x.custom_path === y.custom_path &&
    x.version === y.version &&
    x.latest_version === y.latest_version &&
    x.has_update === y.has_update &&
    x.rollout_percent === y.rollout_percent &&
    x.version_update_url === y.version_update_url &&
    x.proxy_endpoint === y.proxy_endpoint &&
    x.last_checked_at === y.last_checked_at &&
    x.pids?.length === y.pids?.length &&
    (x.pids === y.pids || (x.pids && y.pids && x.pids.every((pid, idx) => pid === y.pids[idx])))
  );
}

function hostsEqual(a: HostDetailedStatus[], b: HostDetailedStatus[]): boolean {
  if (a === b) return true;
  if (a.length !== b.length) return false;
  for (let i = 0; i < a.length; i++) {
    if (!hostEqual(a[i], b[i])) return false;
  }
  return true;
}

function summaryEqual(a: SystemSummary | null, b: SystemSummary | null): boolean {
  if (a === b) return true;
  if (!a || !b) return false;
  return (
    a.total_requests === b.total_requests &&
    a.today_requests === b.today_requests &&
    a.total_tokens === b.total_tokens &&
    a.proxy_port === b.proxy_port &&
    a.is_running === b.is_running &&
    a.window_visible === b.window_visible &&
    a.account_count === b.account_count &&
    a.relay_pool_count === b.relay_pool_count &&
    a.relay_pool_disabled_reason === b.relay_pool_disabled_reason &&
    a.active_reqs === b.active_reqs &&
    a.avg_latency === b.avg_latency &&
    a.strategy === b.strategy
  );
}

export interface OverviewState {
  summary: SystemSummary | null;
  hosts: HostDetailedStatus[];
  /** 首次宿主探测已结束（成功或失败）；安装态只能依据 hosts 中的记录。 */
  hostsLoaded: boolean;
  hostsError: string | null;
  recentLogs: ActivityLog[];
  latestEvent: TopologyEvent | null;
  activeSessions: ActiveSessionTrack[];


  fetchSummary: () => Promise<void>;
  fetchOverviewData: () => Promise<void>;
  /** Background-safe: resolves with the diagnostic error, or null on success. */
  fetchHosts: (fresh?: boolean) => Promise<string | null>;
  /** Force or cached host version check against official upstream endpoints. */
  checkHostVersions: (force?: boolean) => Promise<string | null>;
  fetchRecentLogs: () => Promise<void>;
  applyActivityLog: (log: ActivityLog) => void;
  toggleHostProxy: (hostType: string, enabled: boolean) => Promise<void>;
  handleHostStatusChanged: (event: any) => void;
  restartProxy: (desiredPort: number) => Promise<number>;
  setLatestEvent: (event: any) => void;

  /** 事件入口；RPC 快照统一通过 fetchOverviewData 归并。 */
  setActiveSessions: (sessions: ActiveSessionTrack[]) => void;
}

export const useOverviewStore = create<OverviewState>()((set, get) => ({
  summary: null,
  hosts: [],
  hostsLoaded: false,
  hostsError: null,
  recentLogs: [],
  latestEvent: null,
  activeSessions: [],


  fetchSummary: async () => {
    try {
      const summary = await StudioApi.getSummary();
      set((state) =>
        summaryEqual(state.summary, summary) ? state : { summary }
      );
      await get().fetchOverviewData();
    } catch (e) {
      console.error('[useOverviewStore] fetchSummary error:', e);
    }
  },

  fetchOverviewData: async () => {
    const request = ++hostsRequest;
    const { request: sessionRequest, version } = useInFlightSessionStore.getState().beginOverviewRead();
    try {
      const data = await StudioApi.getOverviewData();
      if (!data) throw new Error('StudioService.GetOverviewData: no overview data returned');
      // Host-only reads stay independent; a newer session read or event invalidates this snapshot.
      const sessions = data.topology_sessions ?? data.active_sessions;
      if (Array.isArray(sessions)) {
        const nextSessions = useInFlightSessionStore
          .getState()
          .commitOverviewRead(sessionRequest, version, sessions);
        if (nextSessions) {
          set((state) =>
            activeSessionTracksEqual(state.activeSessions, nextSessions)
              ? state
              : { activeSessions: nextSessions }
          );
        }
      }
      if (request !== hostsRequest) return;
      const hosts = requireHostStatuses(data.hosts, 'StudioService.GetOverviewData.hosts');
      set((state) => {
        const nextHosts = mergeHostSnapshot(hosts, state.hosts);
        return state.hostsLoaded && !state.hostsError && hostsEqual(state.hosts, nextHosts)
          ? state
          : { hosts: nextHosts, hostsLoaded: true, hostsError: null };
      });
    } catch (e) {
      console.error('[useOverviewStore] fetchOverviewData error:', e);
      if (request === hostsRequest) {
        set({ hostsLoaded: true, hostsError: e instanceof Error ? e.message : String(e) });
      }
    }
  },

  fetchHosts: async (fresh: boolean = false) => {
    const request = ++hostsRequest;
    try {
      const hosts = fresh ? await StudioApi.refreshHosts() : await StudioApi.getHosts();
      if (request === hostsRequest) {
        set((state) => {
          const nextHosts = mergeHostSnapshot(hosts, state.hosts);
          return state.hostsLoaded && !state.hostsError && hostsEqual(state.hosts, nextHosts)
            ? state
            : { hosts: nextHosts, hostsLoaded: true, hostsError: null };
        });
      }
      return null;
    } catch (e) {
      console.error('[useOverviewStore] fetchHosts error:', e);
      const error = e instanceof Error ? e.message : String(e);
      if (request === hostsRequest) set({ hostsLoaded: true, hostsError: error });
      return error;
    }
  },

  checkHostVersions: async (force: boolean = false) => {
    const request = ++hostsRequest;
    try {
      const hosts = await StudioApi.checkHostVersions(force);
      if (!Array.isArray(hosts) || hosts.length === 0) return null;
      if (request === hostsRequest) {
        set((state) => {
          const nextHosts = mergeHostSnapshot(hosts, state.hosts);
          return state.hostsLoaded && !state.hostsError && hostsEqual(state.hosts, nextHosts)
            ? state
            : { hosts: nextHosts, hostsLoaded: true, hostsError: null };
        });
      }
      return null;
    } catch (e) {
      console.error('[useOverviewStore] checkHostVersions error:', e);
      return e instanceof Error ? e.message : String(e);
    }
  },

  fetchRecentLogs: async () => {
    const request = ++recentLogsRequest;
    const before = new Map(get().recentLogs.map((log) => [log.id, log]));
    try {
      const snapshot = await StudioApi.getRecentLogs(RECENT_LOG_LIMIT);
      if (request !== recentLogsRequest) return;
      set((state) => ({
        // 查询期间到达的终态事件优先，旧快照不能覆盖刚完成的请求。
        recentLogs: mergeRecentLogs([
          ...snapshot,
          ...state.recentLogs.filter((log) => log !== before.get(log.id)),
        ]),
      }));
    } catch (e) {
      console.error('[useOverviewStore] fetchRecentLogs error:', e);
    }
  },

  applyActivityLog: (log) => {
    if (!log?.id || log.status_code === 0) return;
    set((state) => ({ recentLogs: mergeRecentLogs([...state.recentLogs, log]) }));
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
    let shouldFetchFull = false;
    set((state) => ({
      hosts: state.hosts.map((h) => {
        const matches =
          (targetType === 'app' && (h.type === 'app' || h.type === 'standalone_app')) ||
          (targetType === 'extension' && (h.type === 'extension' || h.type === 'vscode')) ||
          (targetType === 'cli' && h.type === 'cli') ||
          (targetType === 'ide' && h.type === 'ide');
        if (matches) {
          // 仅当事件明确包含权威安装状态证据时才允许改变 is_installed：
          // 1. event.is_installed 为 true（确认已安装）
          // 2. 原本就未安装
          // 3. 携带明确的安装路径或版本证据
          // 彻底防止轻量代理状态变更事件中的空默认值将原本已安装的宿主误置为未安装导致“下载 ↗”UI 闪现
          const isInstallAuthoritative =
            typeof event.is_installed === 'boolean' &&
            (event.is_installed || !h.is_installed || Boolean(event.install_path || event.version));
          const nextIsInstalled = isInstallAuthoritative ? event.is_installed : h.is_installed;
          const hasInstallChange = nextIsInstalled !== h.is_installed;
          const nextVersion = event.version || h.version;
          const hasVersionChange = Boolean(event.version && h.version && event.version !== h.version);
          if (hasInstallChange || hasVersionChange) {
            shouldFetchFull = true;
          }
          const clearedUpdate =
            hasVersionChange &&
            Boolean(h.has_update && h.latest_version) &&
            String(nextVersion).replace(/^v/i, '') === String(h.latest_version).replace(/^v/i, '');
          return {
            ...h,
            is_installed: nextIsInstalled,
            is_running:
              typeof event.is_running === 'boolean' ? event.is_running : h.is_running,
            version: nextVersion,
            ...(clearedUpdate ? { has_update: false } : {}),
            install_path: event.install_path || h.install_path,
            integration_state: hostProxyOperations.has(hostProxyKey(h.type)) ? h.integration_state : nextState,
          };
        }
        return h;
      }),
    }));
    if (shouldFetchFull) {
      void get().fetchHosts();
    }
  },

  toggleHostProxy: async (hostType: string, enabled: boolean) => {
    const key = hostProxyKey(hostType);
    if (hostProxyOperations.has(key)) throw new Error('Host proxy operation already in progress');
    hostProxyOperations.add(key);
    const matchesHost = (host: HostDetailedStatus) =>
      host.type === key || (key === 'app' && host.type === 'standalone_app')
      || (key === 'extension' && host.type === 'vscode');
    const nextState = enabled ? 'MANAGED' : 'DIRECT';
    const previousHosts = get().hosts;

    // 1. 立即乐观更新 UI 状态，确保开关切换具有零延迟即时视觉反馈
    set((state) => ({
      hosts: state.hosts.map((host) => matchesHost(host) ? { ...host, integration_state: nextState } : host),
    }));

    try {
      if (enabled) {
        await StudioApi.injectHostProxy(key);
      } else {
        await StudioApi.restoreHostProxy(key);
      }
    } catch (err) {
      // 仅回滚本次操作的接入状态，不覆盖其它宿主或并发探测的新数据。
      set((state) => ({
        hosts: state.hosts.map((host) => {
          const previous = previousHosts.find((item) => item.type === host.type);
          return matchesHost(host) && previous ? { ...host, integration_state: previous.integration_state } : host;
        }),
      }));
      throw err;
    } finally {
      hostProxyOperations.delete(key);
      // 对账不阻塞操作结束；fetchHosts 内部捕获并记录探测错误。
      void get().fetchHosts();
    }
  },

  restartProxy: async (desiredPort: number) => {
    const actualPort = await StudioApi.restartProxy(desiredPort);
    await get().fetchSummary();
    return actualPort;
  },

  setLatestEvent: (event: any) => {
    if (!event) return;
    useInFlightSessionStore.getState().setLatestEvent(event);
    const { activeSessions: nextSessions, latestEvent: nextEvent } = useInFlightSessionStore.getState();
    set((state) => {
      const sessionsChanged = !activeSessionTracksEqual(state.activeSessions, nextSessions);
      const eventChanged = state.latestEvent !== nextEvent;
      if (!sessionsChanged && !eventChanged) return state;
      return {
        ...(eventChanged ? { latestEvent: nextEvent } : {}),
        ...(sessionsChanged ? { activeSessions: nextSessions } : {}),
      };
    });
  },

  setActiveSessions: (activeSessions) => {
    useInFlightSessionStore.getState().setActiveSessions(activeSessions);
    const nextSessions = useInFlightSessionStore.getState().activeSessions;
    set((state) =>
      activeSessionTracksEqual(state.activeSessions, nextSessions)
        ? state
        : { activeSessions: nextSessions }
    );
  },
}));
