import { currentMessage } from '../i18n/index.ts';
import type { ActionSlice } from './actionSlice';
import { create } from 'zustand';
import { shallow } from 'zustand/shallow';
import type {
  SystemSummary,
  HostDetailedStatus,
  HostStatusEvent,
  HostProxyToggleResult,
  ActivityLog,
} from '../types';
import { StudioApi, requireHostStatuses } from '../ipc/bindings';
import { normalizeHostKey } from '../domain/topology/types';
import { resolveHostIntegrationState } from '../domain/host/hostIntegrationState';
import { formatErrorMessage } from '../utils/errorMessage';
import { createLatestRequestGuard } from '../utils/latestRequestGuard';
import { useInFlightSessionStore } from './useInFlightSessionStore';

import { RECENT_LOG_LIMIT, mergeRecentLogs, upsertRecentLog } from '../domain/activity/recentLogs';

function hostProxyKey(hostType: string): string {
  return normalizeHostKey(hostType) ?? String(hostType ?? '').trim().toLowerCase();
}

function mergeHostSnapshot(
  hosts: HostDetailedStatus[],
  current: HostDetailedStatus[],
  hostProxyOperations: Record<string, true>,
): HostDetailedStatus[] {
  return hosts.map((host) => {
    const key = hostProxyKey(host.type);
    if (!hostProxyOperations[key]) return host;
    const previous = current.find((item) => hostProxyKey(item.type) === key);
    // 探测仍更新其它字段，但不能覆盖正在操作的宿主的乐观接入状态。
    return previous ? { ...host, integration_state: previous.integration_state } : host;
  });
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
    x.runtime_route_state === y.runtime_route_state &&
    Boolean(x.restart_required) === Boolean(y.restart_required) &&
    Boolean(x.passthrough_active) === Boolean(y.passthrough_active) &&
    Boolean(x.local_gemini_api_key_active) === Boolean(y.local_gemini_api_key_active) &&
    (x.local_gemini_api_key_source ?? '') === (y.local_gemini_api_key_source ?? '') &&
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

type HostStatusUpdate = Pick<HostStatusEvent, 'host_type'> & Partial<HostStatusEvent>;

interface OverviewState {
  runtimePlatform?: string;
  loadRuntimePlatform: () => Promise<void>;
  summary: SystemSummary | null;
  hosts: HostDetailedStatus[];
  /** 首次宿主探测已结束（成功或失败）；安装态只能依据 hosts 中的记录。 */
  hostsLoaded: boolean;
  hostsError: string | null;
  hostActiveEmails: Record<string, string>;
  hostActiveEmailsLoaded: boolean;
  recentLogs: ActivityLog[];
  /** 进行中的 fetchRecentLogs 期间实时推送的日志合流缓冲（随 setState(initial, true) 自动复位）。 */
  _logsDuringRefresh: ActivityLog[] | null;
  /** 正在执行代理接入/恢复的宿主键锁（随 setState(initial, true) 自动复位）。 */
  _hostProxyOperations: Record<string, true>;

  fetchSummary: () => Promise<void>;
  fetchOverviewData: () => Promise<void>;
  /** Background-safe: resolves with the diagnostic error, or null on success. */
  fetchHosts: (fresh?: boolean) => Promise<string | null>;
  fetchHostActiveEmails: () => Promise<Record<string, string>>;
  setHostActiveEmails: (emails: Record<string, string>) => void;
  /** Force or cached host version check against official upstream endpoints. */
  checkHostVersions: (force?: boolean) => Promise<string | null>;
  fetchRecentLogs: () => Promise<void>;
  applyActivityLog: (log: ActivityLog) => void;
  toggleHostProxy: (hostType: string, enabled: boolean) => Promise<HostProxyToggleResult | null>;
  handleHostStatusChanged: (event: HostStatusUpdate) => void;
}

interface OverviewStoreGuards {
  summaryGuard: ReturnType<typeof createLatestRequestGuard>;
  recentLogsGuard: ReturnType<typeof createLatestRequestGuard>;
  // Both snapshot endpoints write hosts; only the latest-started request may commit them.
  hostsGuard: ReturnType<typeof createLatestRequestGuard>;
  hostActiveEmailsGuard: ReturnType<typeof createLatestRequestGuard>;
}

function hostEmailsEqual(a: Record<string, string>, b: Record<string, string>): boolean {
  const keysA = Object.keys(a);
  const keysB = Object.keys(b);
  if (keysA.length !== keysB.length) return false;
  return keysA.every((key) => a[key] === b[key]);
}

function applyHostEmails(state: OverviewState, emails: Record<string, string>) {
  return state.hostActiveEmailsLoaded && hostEmailsEqual(state.hostActiveEmails, emails)
    ? state
    : { hostActiveEmails: emails, hostActiveEmailsLoaded: true };
}

function commitHosts(
  set: (updater: (state: OverviewState) => Partial<OverviewState> | OverviewState) => void,
  hosts: HostDetailedStatus[],
) {
  set((state) => {
    const nextHosts = mergeHostSnapshot(hosts, state.hosts, state._hostProxyOperations);
    return state.hostsLoaded && !state.hostsError && hostsEqual(state.hosts, nextHosts)
      ? state
      : { hosts: nextHosts, hostsLoaded: true, hostsError: null };
  });
}

const createSnapshotActions = (
  guards: OverviewStoreGuards,
  ...[set, get]: Parameters<ActionSlice<OverviewState, 'fetchSummary'>>
): Pick<OverviewState, 'fetchSummary' | 'fetchOverviewData' | 'fetchHosts' | 'fetchHostActiveEmails' | 'setHostActiveEmails' | 'checkHostVersions'> => ({
  fetchSummary: async () => {
    const request = guards.summaryGuard.next();
    try {
      const summary = await StudioApi.getSummary();
      if (!guards.summaryGuard.isCurrent(request)) return;
      set((state) =>
        summaryEqual(state.summary, summary) ? state : { summary }
      );
      await get().fetchOverviewData();
    } catch (e) {
      console.error('[useOverviewStore] fetchSummary error:', e);
    }
  },

  fetchOverviewData: async () => {
    const request = guards.hostsGuard.next();
    const { request: sessionRequest, version } = useInFlightSessionStore.getState().beginOverviewRead();
    try {
      const data = await StudioApi.getOverviewData();
      if (!data) throw new Error('StudioService.GetOverviewData: no overview data returned');
      // Host-only reads stay independent; a newer session read or event invalidates this snapshot.
      const sessions = data.topology_sessions ?? data.active_sessions;
      if (Array.isArray(sessions)) {
        useInFlightSessionStore.getState().commitOverviewRead(sessionRequest, version, sessions);
      }
      if (!guards.hostsGuard.isCurrent(request)) return;
      const hosts = requireHostStatuses(data.hosts, 'StudioService.GetOverviewData.hosts');
      commitHosts(set, hosts);
    } catch (e) {
      console.error('[useOverviewStore] fetchOverviewData error:', e);
      if (guards.hostsGuard.isCurrent(request)) {
        set({ hostsLoaded: true, hostsError: formatErrorMessage(e) });
      }
    }
  },

  fetchHosts: async (fresh: boolean = false) => {
    const request = guards.hostsGuard.next();
    try {
      const hosts = fresh ? await StudioApi.refreshHosts() : await StudioApi.getHosts();
      if (guards.hostsGuard.isCurrent(request)) {
        commitHosts(set, hosts);
      }
      return null;
    } catch (e) {
      console.error('[useOverviewStore] fetchHosts error:', e);
      const error = formatErrorMessage(e);
      if (guards.hostsGuard.isCurrent(request)) set({ hostsLoaded: true, hostsError: error });
      return error;
    }
  },

  fetchHostActiveEmails: async () => {
    const request = guards.hostActiveEmailsGuard.next();
    const emails = (await StudioApi.getHostActiveEmails()) || {};
    if (guards.hostActiveEmailsGuard.isCurrent(request)) {
      set((state) => applyHostEmails(state, emails));
    }
    return emails;
  },

  setHostActiveEmails: (emails: Record<string, string>) => {
    guards.hostActiveEmailsGuard.invalidate();
    set((state) => applyHostEmails(state, emails || {}));
  },

  checkHostVersions: async (force: boolean = false) => {
    const request = guards.hostsGuard.next();
    try {
      const hosts = await StudioApi.checkHostVersions(force);
      if (!Array.isArray(hosts) || hosts.length === 0) return null;
      if (guards.hostsGuard.isCurrent(request)) {
        commitHosts(set, hosts);
      }
      return null;
    } catch (e) {
      console.error('[useOverviewStore] checkHostVersions error:', e);
      return formatErrorMessage(e);
    }
  },
});

const createRecentLogActions = (
  guards: OverviewStoreGuards,
  ...[set]: Parameters<ActionSlice<OverviewState, 'fetchRecentLogs'>>
): Pick<OverviewState, 'fetchRecentLogs' | 'applyActivityLog'> => ({
  fetchRecentLogs: async () => {
    const request = guards.recentLogsGuard.next();
    set({ _logsDuringRefresh: [] });
    try {
      const snapshot = await StudioApi.getRecentLogs(RECENT_LOG_LIMIT);
      if (!guards.recentLogsGuard.isCurrent(request)) return;
      set((state) => ({
        recentLogs: mergeRecentLogs([...snapshot, ...(state._logsDuringRefresh ?? [])]),
        _logsDuringRefresh: null,
      }));
    } catch (e) {
      console.error('[useOverviewStore] fetchRecentLogs error:', e);
      if (guards.recentLogsGuard.isCurrent(request)) {
        set({ _logsDuringRefresh: null });
      }
    }
  },

  applyActivityLog: (log) => {
    if (!log?.id || log.status_code === 0) return;
    // 旧列表可能已满；未进入旧列表的事件仍可能属于新快照的前 20 条。
    set((state) => {
      const recentLogs = upsertRecentLog(state.recentLogs, log);
      const buffered = state._logsDuringRefresh ? upsertRecentLog(state._logsDuringRefresh, log) : null;
      return recentLogs === state.recentLogs && buffered === state._logsDuringRefresh
        ? state
        : { recentLogs, _logsDuringRefresh: buffered };
    });
  },
});

function applyHostStatusEventToItem(
  h: HostDetailedStatus,
  event: HostStatusUpdate,
  nextState: string,
  operating: boolean,
): { host: HostDetailedStatus; shouldFetchFull: boolean } {
  const installed = event.is_installed;
  const isInstallAuthoritative = typeof installed === 'boolean' &&
    (installed || !h.is_installed || Boolean(event.install_path || event.version));
  const nextIsInstalled = isInstallAuthoritative ? installed : h.is_installed;
  const hasInstallChange = nextIsInstalled !== h.is_installed;
  const nextVersion = event.version || h.version;
  const hasVersionChange = Boolean(event.version && h.version && event.version !== h.version);
  const clearedUpdate =
    hasVersionChange &&
    Boolean(h.has_update && h.latest_version) &&
    String(nextVersion).replace(/^v/i, '') === String(h.latest_version).replace(/^v/i, '');
  return {
    shouldFetchFull: hasInstallChange || hasVersionChange,
    host: {
      ...h,
      is_installed: nextIsInstalled,
      is_running: typeof event.is_running === 'boolean' ? event.is_running : h.is_running,
      version: nextVersion,
      ...(clearedUpdate ? { has_update: false } : {}),
      install_path: event.install_path || h.install_path,
      integration_state: operating ? h.integration_state : nextState,
      ...(!operating && typeof event.runtime_route_state === 'string' && event.runtime_route_state
        ? { runtime_route_state: event.runtime_route_state }
        : {}),
      ...(!operating && typeof event.restart_required === 'boolean'
        ? { restart_required: event.restart_required }
        : {}),
      ...(!operating && typeof event.passthrough_active === 'boolean'
        ? { passthrough_active: event.passthrough_active }
        : {}),
      ...(typeof event.local_gemini_api_key_active === 'boolean'
        ? {
            local_gemini_api_key_active: event.local_gemini_api_key_active,
            local_gemini_api_key_source: event.local_gemini_api_key_active
              ? (event.local_gemini_api_key_source ?? h.local_gemini_api_key_source ?? '')
              : '',
          }
        : {}),
    },
  };
}

const createHostEventActions: ActionSlice<OverviewState, 'handleHostStatusChanged'> = (set, get) => ({
  handleHostStatusChanged: (event) => {
    if (!event || !event.host_type) return;
    const targetKey = hostProxyKey(String(event.host_type));
    // 不带状态的事件（如后台版本检查完成）只用于刷新展示，
    // 不能当成已切回直连，否则会把已开启的代理开关误置为关闭。
    const nextState = resolveHostIntegrationState(event);
    if (!nextState) {
      void get().fetchHosts();
      return;
    }
    let shouldFetchFull = false;
    set((state) => {
      const operating = Boolean(state._hostProxyOperations[targetKey]);
      let changed = false;
      const hosts = state.hosts.map((host) => {
        if (hostProxyKey(host.type) !== targetKey) return host;
        const updated = applyHostStatusEventToItem(host, event, nextState, operating);
        if (updated.shouldFetchFull) shouldFetchFull = true;
        // 增量事件沿用原有 PID 列表，只比较实际写入的状态，保留可选字段的缺失与显式 false 之别。
        if (shallow(host, updated.host)) return host;
        changed = true;
        return updated.host;
      });
      return changed ? { hosts } : state;
    });
    if (shouldFetchFull) {
      void get().fetchHosts();
    }
  },
});

const createHostActions: ActionSlice<OverviewState, 'toggleHostProxy'> = (set, get) => {
  const hostProxyTokens = new Map<string, number>();
  let nextHostProxyToken = 0;

  return {
    toggleHostProxy: async (hostType: string, enabled: boolean) => {
      const key = hostProxyKey(hostType);
      if (get()._hostProxyOperations[key]) throw new Error(currentMessage('hostProxyInProgress'));
      const matchesHost = (host: HostDetailedStatus) => hostProxyKey(host.type) === key;
      const nextState = enabled ? 'MANAGED' : 'DIRECT';
      const previousHosts = get().hosts;
      const token = ++nextHostProxyToken;
      hostProxyTokens.set(key, token);
      const isCurrentOwner = (operations: Record<string, true>) =>
        hostProxyTokens.get(key) === token && Boolean(operations[key]);

      // 1. 立即乐观更新 UI 状态，确保开关切换具有零延迟即时视觉反馈
      set((state) => ({
        _hostProxyOperations: { ...state._hostProxyOperations, [key]: true },
        hosts: state.hosts.map((host) => matchesHost(host) ? { ...host, integration_state: nextState } : host),
      }));

      try {
        const result = enabled
          ? await StudioApi.injectHostProxy(key)
          : await StudioApi.restoreHostProxy(key);
        if (result) {
          set((state) => {
            if (!isCurrentOwner(state._hostProxyOperations)) return state;
            return {
              hosts: state.hosts.map((host) =>
                matchesHost(host)
                  ? {
                      ...host,
                      integration_state: result.integration_state || nextState,
                      runtime_route_state: result.runtime_route_state,
                      restart_required: result.restart_required,
                      passthrough_active: result.passthrough_active,
                    }
                  : host,
              ),
            };
          });
        }
        return result;
      } catch (err) {
        // 仅当本次操作仍持有该宿主键锁时回滚，避免跨重置或并发接管覆盖新状态。
        set((state) => {
          if (!isCurrentOwner(state._hostProxyOperations)) return state;
          return {
            hosts: state.hosts.map((host) => {
              if (!matchesHost(host)) return host;
              // 在途探测可能把 vscode 换成 extension。优先精确记录，缺失时按同一把操作锁回滚。
              const previous = previousHosts.find((item) => item.type === host.type) ?? previousHosts.find(matchesHost);
              return previous ? { ...host, integration_state: previous.integration_state } : host;
            }),
          };
        });
        throw err;
      } finally {
        let releaseOwned = false;
        set((state) => {
          if (!isCurrentOwner(state._hostProxyOperations)) return state;
          releaseOwned = true;
          const nextOps = { ...state._hostProxyOperations };
          delete nextOps[key];
          return { _hostProxyOperations: nextOps };
        });
        if (hostProxyTokens.get(key) === token) {
          hostProxyTokens.delete(key);
        }
        // 对账不阻塞操作结束；fetchHosts 内部捕获并记录探测错误。
        if (releaseOwned) {
          void get().fetchHosts();
        }
      }
    },
  };
};

export const useOverviewStore = create<OverviewState>()((...args) => {
  const [set, get] = args;
  let platformRequest: Promise<void> | undefined;
  const guards: OverviewStoreGuards = {
    summaryGuard: createLatestRequestGuard(),
    recentLogsGuard: createLatestRequestGuard(),
    hostsGuard: createLatestRequestGuard(),
    hostActiveEmailsGuard: createLatestRequestGuard(),
  };
  return {
    summary: null,
    hosts: [],
    loadRuntimePlatform() {
      if (get().runtimePlatform) return Promise.resolve();
      return platformRequest ??= StudioApi.getAppInfo()
        .then((info) => {
          const platform = info?.platform?.trim();
          if (platform) set({ runtimePlatform: platform });
        })
        .catch(() => undefined)
        .finally(() => { platformRequest = undefined; });
    },
    hostsLoaded: false,
    hostsError: null,
    hostActiveEmails: {},
    hostActiveEmailsLoaded: false,
    recentLogs: [],
    _logsDuringRefresh: null,
    _hostProxyOperations: {},
    ...createSnapshotActions(guards, ...args),
    ...createRecentLogActions(guards, ...args),
    ...createHostEventActions(...args),
    ...createHostActions(...args),
  };
});
