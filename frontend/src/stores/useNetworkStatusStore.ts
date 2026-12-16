import { create } from 'zustand';
import { StudioApi } from '../ipc/bindings';
import type { CurrentNetworkStatus, NetworkDiagnosis } from '../types/ipc';
import { readErrorMessage } from '../utils/errorMessage';
import { useEgressRegionStore } from './useEgressRegionStore';
import { notify } from './useNotificationStore';

export const NORMAL_AUTO_PROBE_COOLDOWN_MS = 30_000;
export const ISSUE_AUTO_PROBE_COOLDOWN_MS = 10_000;
export const AUTO_DIAGNOSE_COOLDOWN_MS = 60_000;

export interface ProbeCurrentNetworkOptions {
  force?: boolean;
  routeChanged?: boolean;
  autoDiagnoseOnFailure?: boolean;
  refreshRegions?: boolean;
}

export interface RunDiagnosisOptions {
  silent?: boolean;
  errorTitlePrefix?: string;
}

export interface NetworkStatusState {
  current: CurrentNetworkStatus | null;
  isProbing: boolean;
  lastProbedAt: number;
  probeError: string | null;

  diagnosis: NetworkDiagnosis | null;
  diagnosisAiAdvice: string;
  isDiagnosing: boolean;
  diagnosisError: string | null;
  lastAutoDiagnoseAt: number;

  probeCurrentNetwork: (options?: ProbeCurrentNetworkOptions) => Promise<CurrentNetworkStatus | null>;
  runDiagnosis: (options?: RunDiagnosisOptions) => Promise<NetworkDiagnosis | null>;
}

let inFlightProbe: Promise<CurrentNetworkStatus | null> | null = null;
let diagnosisRunToken = 0;

function probeCooldownMs(current: CurrentNetworkStatus | null): number {
  if (!current || current.status === 'available') {
    return NORMAL_AUTO_PROBE_COOLDOWN_MS;
  }
  return ISSUE_AUTO_PROBE_COOLDOWN_MS;
}

const initialNetworkState = {
  current: null,
  isProbing: false,
  lastProbedAt: 0,
  probeError: null,

  diagnosis: null,
  diagnosisAiAdvice: '',
  isDiagnosing: false,
  diagnosisError: null,
  lastAutoDiagnoseAt: 0,
};

export const useNetworkStatusStore = create<NetworkStatusState>((set, get) => ({
  ...initialNetworkState,

  probeCurrentNetwork: (options = {}) => {
    const { routeChanged = false, autoDiagnoseOnFailure = false, refreshRegions = false } = options;
    const force = options.force || routeChanged;
    if (inFlightProbe && !force) return inFlightProbe;

    const state = get();
    const now = Date.now();
    if (!force && state.current && now - state.lastProbedAt < probeCooldownMs(state.current)) {
      return Promise.resolve(state.current);
    }

    // 更换代理后同时作废旧路由的体检和异步建议。
    if (routeChanged) diagnosisRunToken++;
    set({ ...(routeChanged ? initialNetworkState : {}), isProbing: true, probeError: null });
    const regionSync = refreshRegions
      ? Promise.all([
          useEgressRegionStore.getState().refreshAntigravityRegions(true),
          useEgressRegionStore.getState().detectAccountProxyEgress(),
        ]).catch(() => {})
      : Promise.resolve();

    const task: Promise<CurrentNetworkStatus | null> = StudioApi.probeCurrentNetwork()
      .then((res) => {
        if (inFlightProbe !== task) return null;
        const finishedAt = Date.now();
        const prevDiag = get().diagnosis;
        const clearStaleFailureDiag =
          res.gateway_ok && res.antigravity_status === 'reachable' &&
          prevDiag !== null &&
          prevDiag.status !== 'ok' &&
          prevDiag.checked_at < res.checked_at;

        set({
          current: res,
          lastProbedAt: finishedAt,
          probeError: null,
          ...(clearStaleFailureDiag ? { diagnosis: null, diagnosisAiAdvice: '', diagnosisError: null } : {}),
        });

        // 同步刷新官方地区名单（命中后端 24h 缓存零开销），供账号卡片专属代理徽章共用。
        if (!refreshRegions && !useEgressRegionStore.getState().antigravityRegions) {
          void useEgressRegionStore.getState().refreshAntigravityRegions(false);
        }

        // 检测到不可达或本地网关异常时，按冷却静默补跑分层网络体检以定位根因。
        if (
          autoDiagnoseOnFailure &&
          res.status === 'unavailable' &&
          !get().isDiagnosing &&
          finishedAt - get().lastAutoDiagnoseAt >= AUTO_DIAGNOSE_COOLDOWN_MS
        ) {
          set({ lastAutoDiagnoseAt: finishedAt });
          void get().runDiagnosis({ silent: true });
        }
        return res;
      })
      .catch((err: unknown) => {
        if (inFlightProbe !== task) return null;
        const message = readErrorMessage(err) || String(err);
        set({ current: null, probeError: message, lastProbedAt: Date.now() });
        return null;
      })
      .finally(() => {
        if (inFlightProbe !== task) return;
        void regionSync;
        inFlightProbe = null;
        set({ isProbing: false });
      });

    inFlightProbe = task;
    return task;
  },

  runDiagnosis: async (options = {}) => {
    const { silent = false, errorTitlePrefix } = options;
    const token = ++diagnosisRunToken;
    set({ isDiagnosing: true, diagnosisError: null, diagnosisAiAdvice: '' });
    if (!silent) {
      // 用户主动发起网络体检时同步刷新侧栏常驻节点状态，避免两处结果口径不同步。
      void get().probeCurrentNetwork({ force: true, autoDiagnoseOnFailure: false });
    }
    try {
      const diag = await StudioApi.diagnoseNetwork();
      if (token !== diagnosisRunToken) return null;
      set({ diagnosis: diag });
      // 仅在发现异常或警告时异步补 AI 建议；健康状态无需额外调用模型。
      if (diag.status !== 'ok') {
        void StudioApi.explainNetworkDiagnosis(diag).then((text) => {
          if (text && token === diagnosisRunToken) {
            set({ diagnosisAiAdvice: text });
          }
        });
      }
      return diag;
    } catch (err: unknown) {
      if (token !== diagnosisRunToken) return null;
      const message = readErrorMessage(err) || String(err);
      set({ diagnosisError: message });
      if (!silent) {
        notify.error(errorTitlePrefix ? `${errorTitlePrefix}：${message}` : message);
      }
      return null;
    } finally {
      if (token === diagnosisRunToken) {
        set({ isDiagnosing: false });
      }
    }
  },
}));
