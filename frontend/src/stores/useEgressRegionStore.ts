import { create } from 'zustand';
import type { AccountProxyConfig, AntigravityRegions, EgressRegionResult } from '../types/ipc';
import { StudioApi } from '../ipc/bindings';
import { isProxyValid } from '../domain/quota/types';
import { useAccountStore } from './useAccountStore';
import { isSameProxyConfig } from './accountRecordEquality';

interface AccountEgress {
  config: AccountProxyConfig;
  result: EgressRegionResult;
}

export interface EgressRegionState {
  antigravityRegions: AntigravityRegions | null;
  refreshAntigravityRegions: (force?: boolean) => Promise<void>;
  globalEgress: EgressRegionResult | null;
  isDetectingGlobal: boolean;
  accountEgressById: Record<string, AccountEgress>;
  isDetectingAccounts: boolean;
  hasInitialized: boolean;
  detectGlobalEgress: () => Promise<EgressRegionResult | null>;
  detectAccountProxyEgress: () => Promise<void>;
  refreshAllEgress: () => Promise<void>;
  ensureInitialEgress: () => void;
}

let inFlightRegions: Promise<void> | null = null;
let inFlightGlobal: Promise<EgressRegionResult | null> | null = null;
let inFlightAccounts: { configs: Record<string, AccountProxyConfig>; promise: Promise<void> } | null = null;

export function accountProxyConfigs(accounts: ReturnType<typeof useAccountStore.getState>['accounts']) {
  return Object.fromEntries(accounts.flatMap(({ id, proxy_config }) =>
    proxy_config && isProxyValid(proxy_config) ? [[id, proxy_config] as const] : [],
  ));
}

export function sameProxyConfigs(a: Record<string, AccountProxyConfig>, b: Record<string, AccountProxyConfig>) {
  const keys = Object.keys(a);
  return keys.length === Object.keys(b).length && keys.every((id) => isSameProxyConfig(a[id], b[id]));
}

export const useEgressRegionStore = create<EgressRegionState>((set, get) => ({
  antigravityRegions: null,
  refreshAntigravityRegions: (force = false) => {
    if (inFlightRegions) return inFlightRegions;
    inFlightRegions = StudioApi.getAntigravityRegions(force)
      .then((res) => set({ antigravityRegions: res }))
      .catch(() => {
        const current = get().antigravityRegions;
        if (current) set({ antigravityRegions: { ...current, error: 'unavailable' } });
      })
      .finally(() => { inFlightRegions = null; });
    return inFlightRegions;
  },
  globalEgress: null,
  isDetectingGlobal: false,
  accountEgressById: {},
  isDetectingAccounts: false,
  hasInitialized: false,

  detectGlobalEgress: () => {
    if (inFlightGlobal) return inFlightGlobal;
    set({ isDetectingGlobal: true });
    inFlightGlobal = StudioApi.detectGlobalEgressRegion()
      .then((res) => {
        if (res) set({ globalEgress: res });
        return res;
      })
      .catch(() => null)
      .finally(() => {
        inFlightGlobal = null;
        set({ isDetectingGlobal: false });
      });
    return inFlightGlobal;
  },

  detectAccountProxyEgress: () => {
    const configs = accountProxyConfigs(useAccountStore.getState().accounts);
    if (inFlightAccounts && sameProxyConfigs(configs, inFlightAccounts.configs)) {
      return inFlightAccounts.promise;
    }
    if (!Object.keys(configs).length) {
      inFlightAccounts = null;
      set({ accountEgressById: {}, isDetectingAccounts: false });
      return Promise.resolve();
    }
    const promise = StudioApi.detectAccountProxyEgressRegions(configs)
      .then((results) => {
        if (inFlightAccounts?.promise !== promise) return;
        const current = accountProxyConfigs(useAccountStore.getState().accounts);
        const accountEgressById = Object.fromEntries(Object.entries(results).flatMap(([id, result]) => {
          const config = configs[id];
          return config && isSameProxyConfig(config, current[id]) ? [[id, { config, result }] as const] : [];
        }));
        set({ accountEgressById });
      })
      .catch(() => {})
      .finally(() => {
        if (inFlightAccounts?.promise !== promise) return;
        inFlightAccounts = null;
        set({ isDetectingAccounts: false });
      });
    inFlightAccounts = { configs, promise };
    set({ isDetectingAccounts: true });
    return promise;
  },

  refreshAllEgress: async () => {
    await Promise.all([get().detectGlobalEgress(), get().detectAccountProxyEgress(), get().refreshAntigravityRegions(true)]);
  },

  ensureInitialEgress: () => {
    if (get().hasInitialized) return;
    set({ hasInitialized: true });
    void get().detectGlobalEgress();
  },
}));
