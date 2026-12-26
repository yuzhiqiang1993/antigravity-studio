import { currentMessage } from '../i18n/index.ts';
import type { ActionSlice } from './actionSlice';
import { create } from 'zustand';
import type { OfficialCatalogSnapshot } from '../types/ipc';
import { StudioApi } from '../ipc/bindings';
import { useConfigStore } from './useConfigStore';

interface ModelState {
  officialCatalog: OfficialCatalogSnapshot | null;

  catalogSource: string;
  catalogVersion: number;
  catalogReadSequence: number;
  catalogSyncVersion: number;
  catalogError: string | null;
  ensureOfficialCatalog: (source: string, unavailableError: string | null) => Promise<void>;
  ensureAvailableOfficialCatalog: () => Promise<void>;
  catalogSuspended: boolean;
  catalogRefreshing: boolean;
  setCatalogSource: (source: string) => void;
  suspendCatalog: (suspended: boolean) => void;
  fetchOfficialCatalog: (version?: number) => Promise<void>;
  refreshOfficialCatalog: () => Promise<void>;
}

function invalidateCatalog(state: ModelState) {
  return {
    officialCatalog: null,
    catalogVersion: state.catalogVersion + 1,
    catalogRefreshing: false,
    catalogError: null,
  };
}

const createCatalogActions: ActionSlice<ModelState,
  'setCatalogSource' | 'suspendCatalog' | 'ensureOfficialCatalog' | 'ensureAvailableOfficialCatalog' | 'fetchOfficialCatalog' | 'refreshOfficialCatalog'
> = (set, get) => {
  let pendingCatalog: { version: number; promise: Promise<void> } | null = null;

  return {
    setCatalogSource: (source) => {
      if (source === get().catalogSource) return;
      set((state) => ({
        catalogSource: source,
        ...invalidateCatalog(state),
      }));
    },

    suspendCatalog: (suspended) =>
      set((state) => ({
        catalogSuspended: suspended,
        ...invalidateCatalog(state),
      })),

    ensureOfficialCatalog: async (source, unavailableError) => {
      get().setCatalogSource(source);
      if (get().catalogSuspended) return;
      if (unavailableError) {
        set({ officialCatalog: null, catalogError: unavailableError });
        return;
      }
      const state = get();
      // 已有匹配目录或本来源版本已尝试同步时，切页/就绪态变化不再次请求上游。
      if (
        state.officialCatalog?.models.length ||
        state.catalogRefreshing ||
        state.catalogSyncVersion === state.catalogVersion
      ) {
        return;
      }
      await get().refreshOfficialCatalog();
    },

    ensureAvailableOfficialCatalog: async () => {
      const state = get();
      if (state.catalogSuspended || state.catalogRefreshing || state.officialCatalog?.models.length) {
        return;
      }
      const version = state.catalogVersion;
      if (!pendingCatalog || pendingCatalog.version !== version) {
        let current: { version: number; promise: Promise<void> } | null = null;
        current = {
          version,
          promise: (async () => {
            try {
              await StudioApi.ensureOfficialCatalog();
              if (version === get().catalogVersion && !get().catalogSuspended && !get().catalogRefreshing) {
                await get().fetchOfficialCatalog(version);
              }
            } catch {
              // 宿主未登录、未录入或离线时保持空目录，不阻塞非模型页界面。
            } finally {
              if (pendingCatalog === current) {
                pendingCatalog = null;
              }
            }
          })(),
        };
        pendingCatalog = current;
      }
      await pendingCatalog.promise;
    },

    fetchOfficialCatalog: async (version) => {
      if (get().catalogSuspended || (version === undefined && get().catalogRefreshing)) return;
      const expected = version ?? get().catalogVersion;
      const sequence = get().catalogReadSequence + 1;
      set({ catalogReadSequence: sequence });
      const snapshot = await StudioApi.getOfficialCatalog();
      if (expected !== get().catalogVersion) throw new Error(currentMessage('storeCatalogSourceChanged'));
      if (sequence !== get().catalogReadSequence) throw new Error(currentMessage('storeCatalogSuperseded'));
      if (!snapshot || !Array.isArray(snapshot.models)) throw new Error(currentMessage('storeCatalogInvalid'));
      set({ officialCatalog: snapshot });
    },

    refreshOfficialCatalog: async () => {
      if (get().catalogSuspended) throw new Error(currentMessage('storeCatalogUnconfirmed'));
      const version = get().catalogVersion + 1;
      set({ catalogVersion: version, catalogSyncVersion: version, catalogRefreshing: true, catalogError: null });
      try {
        await StudioApi.syncOfficialModels();
        if (version !== get().catalogVersion) throw new Error(currentMessage('storeCatalogSourceChanged'));
        await get().fetchOfficialCatalog(version);
      } catch (error) {
        if (version === get().catalogVersion) set({ catalogError: String(error) });
        throw error;
      } finally {
        if (version === get().catalogVersion) set({ catalogRefreshing: false });
      }
    },
  };
};

export const useModelStore = create<ModelState>()((...args) => ({
  officialCatalog: null,
  catalogSource: '',
  catalogVersion: 0,
  catalogReadSequence: 0,
  catalogSyncVersion: -1,
  catalogError: null,
  catalogSuspended: false,
  catalogRefreshing: false,

  ...createCatalogActions(...args),
}));

// 官方目录仅在配置中的目录来源变化时失效。
// 冷启动未绑定显式 catalogSource 时首次拉取配置不清空并发加载的官方目录；若已选定来源且与新配置冲突则正常失效。
useConfigStore.subscribe((nextState, prevState) => {
  const nextCfg = nextState.config;
  const prevCfg = prevState.config;
  if (nextCfg === prevCfg) return;
  useModelStore.setState((state) => {
    const changed =
      prevCfg !== null
        ? prevCfg.official_catalog_host !== nextCfg?.official_catalog_host ||
          prevCfg.official_catalog_account_id !== nextCfg?.official_catalog_account_id
        : state.catalogSource !== '' &&
          Boolean(
            (nextCfg?.official_catalog_account_id &&
              nextCfg.official_catalog_account_id !== state.catalogSource) ||
              (nextCfg?.official_catalog_host &&
                nextCfg.official_catalog_host !== 'auto' &&
                !state.catalogSource.startsWith(`${nextCfg.official_catalog_host}:`)),
          );
    if (!changed) return state;
    return invalidateCatalog(state);
  });
});
