import type { ActionSlice } from './actionSlice';
import { create } from 'zustand';
import { StudioApi } from '../ipc/bindings';
import type { CurrentNetworkStatus, NetworkDiagnosis } from '../types/ipc';
import { createLatestRequestGuard } from '../utils/latestRequestGuard';
import { readErrorMessage } from '../utils/errorMessage';
import { useEgressRegionStore } from './useEgressRegionStore';
import { notify } from './useNotificationStore';

const NORMAL_AUTO_PROBE_COOLDOWN_MS = 30_000;
const ISSUE_AUTO_PROBE_COOLDOWN_MS = 10_000;
const WARNING_RETRY_MS = 60_000;
const AUTO_DIAGNOSE_COOLDOWN_MS = 60_000;

interface ProbeCurrentNetworkOptions {
  force?: boolean;
  routeChanged?: boolean;
  autoDiagnoseOnFailure?: boolean;
  refreshRegions?: boolean;
}

interface RunDiagnosisOptions {
  silent?: boolean;
  errorTitlePrefix?: string;
}

interface NetworkStatusState {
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

// 仅连通性故障快速重试，限流、地区等提示低频复查。健康时不轮询。
export function networkRetryIntervalMs({ current, probeError }: NetworkStatusState): number {
  if (probeError || current?.status === 'unavailable') return ISSUE_AUTO_PROBE_COOLDOWN_MS;
  return current && current.status !== 'available' ? WARNING_RETRY_MS : 0;
}

function isReachable(current: CurrentNetworkStatus | null): boolean {
  return Boolean(current?.gateway_ok && current.antigravity_status === 'reachable');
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

type NetworkAccess = Parameters<ActionSlice<NetworkStatusState, 'runDiagnosis'>>;

function createDiagnosis(set: NetworkAccess[0], get: NetworkAccess[1]) {
  const runs = createLatestRequestGuard();
  const runDiagnosis: NetworkStatusState['runDiagnosis'] = async (options = {}) => {
    const { silent = false, errorTitlePrefix } = options;
    const token = runs.next();
    set({ isDiagnosing: true, diagnosisError: null, diagnosisAiAdvice: '' });
    if (!silent) {
      // 用户主动发起网络体检时同步刷新侧栏常驻节点状态，避免两处结果口径不同步。
      void get().probeCurrentNetwork({ force: true, autoDiagnoseOnFailure: false });
    }
    try {
      const diag = await StudioApi.diagnoseNetwork();
      if (!runs.isCurrent(token)) return null;
      // 自动体检比快速检测慢，恢复后不再写回先前故障的结论和建议。
      if (silent && isReachable(get().current) && diag.status !== 'ok') return null;
      set({ diagnosis: diag });
      // 仅在发现异常或警告时异步补 AI 建议；健康状态无需额外调用模型。
      if (diag.status !== 'ok') {
        void StudioApi.explainNetworkDiagnosis(diag).then((text) => {
          if (text && runs.isCurrent(token) && get().diagnosis === diag) {
            set({ diagnosisAiAdvice: text });
          }
        });
      }
      return diag;
    } catch (err: unknown) {
      if (!runs.isCurrent(token) || (silent && isReachable(get().current))) return null;
      const message = readErrorMessage(err) || String(err);
      set({ diagnosisError: message });
      if (!silent) {
        notify.error(errorTitlePrefix ? `${errorTitlePrefix}：${message}` : message);
      }
      return null;
    } finally {
      if (runs.isCurrent(token)) {
        set({ isDiagnosing: false });
      }
    }
  };
  return { runDiagnosis, invalidate: runs.invalidate };
}

export const useNetworkStatusStore = create<NetworkStatusState>((set, get) => {
  let inFlightProbe: Promise<CurrentNetworkStatus | null> | null = null;
  const diagnosis = createDiagnosis(set, get);
  return {
    ...initialNetworkState,
    runDiagnosis: diagnosis.runDiagnosis,

    probeCurrentNetwork: (options = {}) => {
      const { routeChanged = false, autoDiagnoseOnFailure = false, refreshRegions = false } = options;
      if (refreshRegions) {
        void Promise.all([
          useEgressRegionStore.getState().refreshAntigravityRegions(true),
          useEgressRegionStore.getState().detectAccountProxyEgress(),
        ]).catch(() => {});
      }
      // 展开、手动重测和自动重试共用同一次检测。只有切换线路时才替换在途请求。
      if (inFlightProbe && !routeChanged) return inFlightProbe;

      const state = get();
      const cooldown = state.current?.status === 'available' ? NORMAL_AUTO_PROBE_COOLDOWN_MS : ISSUE_AUTO_PROBE_COOLDOWN_MS;
      if (!options.force && !routeChanged && state.lastProbedAt && Date.now() - state.lastProbedAt < cooldown) {
        return Promise.resolve(state.current);
      }

      // 更换代理后同时作废旧路由的体检和异步建议。
      if (routeChanged) diagnosis.invalidate();
      set({ ...(routeChanged ? initialNetworkState : {}), isProbing: true, probeError: null });

      const task: Promise<CurrentNetworkStatus | null> = StudioApi.probeCurrentNetwork()
        .then((res) => {
          if (inFlightProbe !== task) return null;
          const finishedAt = Date.now();
          const prevDiag = get().diagnosis;
          const clearStaleDiagnosis = (isReachable(res) && Boolean(get().diagnosisError)) || (
            prevDiag && prevDiag.checked_at <= res.checked_at && (
              (isReachable(res) && prevDiag.status !== 'ok') ||
              (res.status === 'unavailable' && prevDiag.status === 'ok')
            )
          );

          set({
            current: res,
            lastProbedAt: finishedAt,
            probeError: null,
            ...(clearStaleDiagnosis ? { diagnosis: null, diagnosisAiAdvice: '', diagnosisError: null } : {}),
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
          inFlightProbe = null;
          set({ isProbing: false });
        });

      inFlightProbe = task;
      return task;
    },
  };
});
