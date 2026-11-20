import { create } from 'zustand';
import type { AccountInfo, AccountQuotaSnapshot } from '../types';
import { StudioApi } from '../ipc/bindings';
import type { QuotaRefreshResult, QuotaRefreshState } from '../mygo';
import type { AccountModelTab, AccountsSortMode, AccountsSortDirection } from '../screens/Accounts/types';
import type { TierFilterValue } from '../screens/Accounts/tierResolver';

export interface AccountState {
  accounts: AccountInfo[];
  customTags: string[];
  suppressedHostSyncEmails: string[];
  quotas: Record<string, AccountQuotaSnapshot>;
  /** Cached snapshot version at the last failed refresh; zero is a valid version. */
  quotaRefreshFailures: Record<string, number>;
  loading: boolean;
  isRefreshingAll: boolean;
  refreshingAccountIds: Set<string>;
  quotaRefreshStates: Record<string, QuotaRefreshState>;

  /** 账号页面：模型族分段 (Gemini / Claude)，切页后保留 */
  modelTab: AccountModelTab;
  /** 账号页面：搜索关键词，切页后保留 */
  searchQuery: string;
  /** 账号页面：标签筛选，切页后保留 */
  selectedTag: string | null;
  /** 账号页面：层级筛选，切页后保留 */
  tierFilter: TierFilterValue;
  /** 账号页面：排序模式，切页后保留 */
  sortMode: AccountsSortMode;
  /** 账号页面：排序方向，切页后保留 */
  sortDirection: AccountsSortDirection;

  isRelayModalOpen: boolean;
  isSwitchModalOpen: boolean;
  isAnomalyModalOpen: boolean;
  anomalyAccount: AccountInfo | null;

  fetchAccounts: () => Promise<void>;
  fetchCustomTags: () => Promise<void>;
  fetchSuppressedHostSyncEmails: () => Promise<void>;
  markHostSyncSuppressed: (email: string) => void;
  fetchQuotas: () => Promise<void>;
  fetchQuotaRefreshStates: () => Promise<void>;
  applyQuotaRefreshState: (state: QuotaRefreshState) => void;
  /** 用后端推送的最新列表直接替换本地状态，避免额外一次全量拉取 */
  applyAccountList: (accounts: AccountInfo[]) => void;
  applyQuotaSnapshot: (accountId: string, snapshot: AccountQuotaSnapshot) => void;
  refreshQuotas: () => Promise<Record<string, QuotaRefreshResult>>;
  refreshAccountQuota: (accountId: string) => Promise<QuotaRefreshResult>;
  setPrimaryAccount: (id: string) => Promise<void>;
  deleteAccount: (id: string) => Promise<void>;
  saveAccount: (account: AccountInfo) => Promise<void>;

  setModelTab: (tab: AccountModelTab) => void;
  setSearchQuery: (query: string) => void;
  setSelectedTag: (tag: string | null) => void;
  setTierFilter: (value: TierFilterValue) => void;
  setSortMode: (mode: AccountsSortMode) => void;
  setSortDirection: (direction: AccountsSortDirection) => void;
  setRelayModalOpen: (open: boolean) => void;
  setSwitchModalOpen: (open: boolean) => void;
  setAnomalyModalOpen: (open: boolean, account?: AccountInfo | null) => void;
}

export const useAccountStore = create<AccountState>()((set, get) => {
  let accountsRequest = 0;
  let customTagsRequest = 0;
  let suppressedHostSyncRequest = 0;
  let accountListVersion = 0;
  let quotaReadTask: Promise<void> | null = null;
  let refreshStatesRequest = 0;
  let refreshAllTask: Promise<Record<string, QuotaRefreshResult>> | null = null;
  const accountTasks = new Map<string, Promise<QuotaRefreshResult>>();

  const requireResult = (accountId: string, result: QuotaRefreshResult | null | undefined) => {
    if (!result || result.accountId !== accountId) {
      throw new Error(`Missing quota refresh result: ${accountId}`);
    }
    return result;
  };
  const failedResult = (accountId: string, error: unknown): QuotaRefreshResult => ({
    accountId,
    email: get().accounts.find((account) => account.id === accountId)?.profile?.email ?? '',
    success: false,
    message: error instanceof Error ? error.message : String(error),
    fetchedAt: 0,
    groupCount: 0,
    modelCount: 0,
    isForbidden: false,
  });
  const mergeQuotas = (
    incoming: Record<string, AccountQuotaSnapshot>,
    quotasAtRead?: Record<string, AccountQuotaSnapshot>,
  ) => {
    set((state) => {
      const quotas = { ...state.quotas };
      const quotaRefreshFailures = { ...state.quotaRefreshFailures };
      for (const [id, snapshot] of Object.entries(incoming)) {
        const current = quotas[id];
        if (!snapshot) continue;
        // Millisecond timestamps can tie: a snapshot changed during this read wins ties.
        if (quotasAtRead && current && current !== quotasAtRead[id] && snapshot.fetchedAt <= current.fetchedAt) continue;
        if (!current || snapshot.fetchedAt >= current.fetchedAt) {
          quotas[id] = snapshot;
          const failedVersion = quotaRefreshFailures[id];
          if (failedVersion !== undefined && !snapshot.isError && !snapshot.isForbidden && snapshot.fetchedAt > failedVersion) {
            delete quotaRefreshFailures[id];
          }
        }
      }
      return { quotas, quotaRefreshFailures };
    });
  };
  const trackAccount = (id: string, request: () => Promise<QuotaRefreshResult | null>) => {
    const existing = accountTasks.get(id);
    if (existing) return existing;
    const failedVersionAtStart = get().quotaRefreshFailures[id];
    const markFailed = () => set((state) => ({
      quotaRefreshFailures: { ...state.quotaRefreshFailures, [id]: state.quotas[id]?.fetchedAt ?? 0 },
    }));
    // Register before invoking IPC, so same-tick clicks and batch members share one task.
    const task = Promise.resolve().then(request).then((value) => {
      const result = requireResult(id, value);
      if (!result.success) {
        markFailed();
      } else if (!result.isForbidden && failedVersionAtStart !== undefined && Number.isFinite(result.fetchedAt)) {
        set((state) => {
          const snapshot = state.quotas[id];
          const failedVersion = state.quotaRefreshFailures[id];
          // A persisted success can share the failed cache's millisecond timestamp.
          // Only this request's explicit matching result, never a cache read alone, proves recovery.
          if (failedVersion !== failedVersionAtStart || !snapshot || snapshot.isError || snapshot.isForbidden ||
              snapshot.fetchedAt !== result.fetchedAt || result.fetchedAt < failedVersionAtStart) return state;
          const quotaRefreshFailures = { ...state.quotaRefreshFailures };
          delete quotaRefreshFailures[id];
          return { quotaRefreshFailures };
        });
      }
      return result;
    }).catch((error) => {
      markFailed();
      throw error;
    }).finally(() => {
      accountTasks.delete(id);
      set({ refreshingAccountIds: new Set(accountTasks.keys()) });
    });
    accountTasks.set(id, task);
    set({ refreshingAccountIds: new Set(accountTasks.keys()) });
    return task;
  };

  return {
    accounts: [],
    customTags: [],
    suppressedHostSyncEmails: [],
    quotas: {},
    quotaRefreshFailures: {},
    loading: false,
    isRefreshingAll: false,
    refreshingAccountIds: new Set<string>(),
    quotaRefreshStates: {},
    modelTab: 'GEMINI',
    searchQuery: '',
    selectedTag: null,
    tierFilter: 'ALL',
    sortMode: 'DEFAULT',
    sortDirection: 'DESC',

    isRelayModalOpen: false,
    isSwitchModalOpen: false,
    isAnomalyModalOpen: false,
    anomalyAccount: null,

    fetchAccounts: async () => {
      const request = ++accountsRequest;
      const version = accountListVersion;
      set({ loading: true });
      try {
        const accounts = await StudioApi.getAccounts();
        if (request === accountsRequest && version === accountListVersion) set({ accounts });
      } catch (error) {
        // 读取失败保留已有账号，不把传输错误当作空快照。
        console.error('[useAccountStore] fetchAccounts error:', error);
      } finally {
        if (request === accountsRequest) set({ loading: false });
      }
    },

    fetchCustomTags: async () => {
      const request = ++customTagsRequest;
      try {
        const customTags = await StudioApi.getCustomTags();
        if (request === customTagsRequest) set({ customTags });
      } catch (error) {
        console.error('[useAccountStore] fetchCustomTags error:', error);
      }
    },

    fetchSuppressedHostSyncEmails: async () => {
      const request = ++suppressedHostSyncRequest;
      try {
        const suppressedHostSyncEmails = await StudioApi.getSuppressedHostSyncEmails();
        if (request === suppressedHostSyncRequest) set({ suppressedHostSyncEmails });
      } catch (error) {
        console.error('[useAccountStore] fetchSuppressedHostSyncEmails error:', error);
      }
    },

    markHostSyncSuppressed: (email: string) => {
      const normalized = email.trim().toLowerCase();
      if (!normalized) return;
      set((state) => {
        if (state.suppressedHostSyncEmails.some((item) => item.trim().toLowerCase() === normalized)) {
          return state;
        }
        return { suppressedHostSyncEmails: [...state.suppressedHostSyncEmails, normalized] };
      });
    },

    fetchQuotas: () => {
      if (quotaReadTask) return quotaReadTask;
      const quotasAtRead = get().quotas;
      quotaReadTask = Promise.resolve().then(() => StudioApi.getQuotas()).then((quotas) => mergeQuotas(quotas, quotasAtRead)).catch((error) => {
        // Cache reads are best-effort; transport failure must never erase the last snapshot.
        console.error('[useAccountStore] fetchQuotas error:', error);
      }).finally(() => { quotaReadTask = null; });
      return quotaReadTask;
    },

    fetchQuotaRefreshStates: async () => {
      const request = ++refreshStatesRequest;
      const statesAtRead = get().quotaRefreshStates;
      try {
        const incoming = await StudioApi.getQuotaRefreshStates();
        if (request !== refreshStatesRequest) return;
        set((state) => {
          const quotaRefreshStates = { ...state.quotaRefreshStates };
          for (const [id, next] of Object.entries(incoming)) {
            // A start/finish event received during the RPC owns the newer state.
            if (quotaRefreshStates[id] === statesAtRead[id]) quotaRefreshStates[id] = next;
          }
          return { quotaRefreshStates };
        });
      } catch (error) {
        console.warn('[useAccountStore] fetchQuotaRefreshStates error:', error);
      }
    },

    applyQuotaRefreshState: (next) => {
      if (!next?.accountId) return;
      set((state) => ({ quotaRefreshStates: { ...state.quotaRefreshStates, [next.accountId]: next } }));
    },

    applyQuotaSnapshot: (accountId, snapshot) => {
      if (typeof accountId === 'string' && accountId.trim() && snapshot?.accountId === accountId) {
        mergeQuotas({ [accountId]: snapshot });
      }
    },

    applyAccountList: (accounts) => {
      accountListVersion++;
      set({ accounts });
    },

    refreshQuotas: () => {
      if (refreshAllTask) return refreshAllTask;
      const ids = get().accounts.map((account) => account.id);
      const existingTasks = new Map(accountTasks);
      const batch = existingTasks.size === 0
        ? Promise.resolve().then(() => StudioApi.refreshQuotas())
        : null;
      // A batch RPC cannot exclude an account. Reuse existing singles and send all
      // remaining IPCs without a frontend queue; the backend owns HTTP concurrency and reuse.
      const tasks = ids.map((id) => {
        if (existingTasks.has(id)) return existingTasks.get(id)!;
        if (batch) return trackAccount(id, () => batch.then((results) => results[id]));
        return trackAccount(id, () => StudioApi.refreshAccountQuota(id));
      });
      refreshAllTask = Promise.allSettled(tasks).then(async (settled) => {
        // Preserve a batch transport rejection rather than reporting an empty success.
        const results = batch ? { ...await batch } : {};
        settled.forEach((result, index) => {
          results[ids[index]] = result.status === 'fulfilled'
            ? result.value : failedResult(ids[index], result.reason);
        });
        await get().fetchQuotas();
        return results;
      }).finally(() => {
        refreshAllTask = null;
        set({ isRefreshingAll: false });
      });
      set({ isRefreshingAll: true });
      return refreshAllTask;
    },

    refreshAccountQuota: (accountId) => {
      const existing = accountTasks.get(accountId);
      if (existing) return existing;
      if (refreshAllTask) {
        const batch = refreshAllTask;
        return trackAccount(accountId, () => batch.then((results) => requireResult(accountId, results[accountId])));
      }
      return trackAccount(accountId, async () => {
        const result = requireResult(accountId, await StudioApi.refreshAccountQuota(accountId));
        if (result.success && !refreshAllTask) await get().fetchQuotas();
        return result;
      });
    },

    setPrimaryAccount: async (id: string) => {
      await StudioApi.setPrimaryAccount(id);
      await get().fetchAccounts();
    },

    deleteAccount: async (id: string) => {
      await StudioApi.deleteAccount(id);
      await get().fetchAccounts();
    },

    saveAccount: async (account: AccountInfo) => {
      await StudioApi.saveAccount(account);
      await get().fetchAccounts();
    },

    setModelTab: (modelTab) => set({ modelTab }),
    setSearchQuery: (searchQuery) => set({ searchQuery }),
    setSelectedTag: (selectedTag) => set({ selectedTag }),
    setTierFilter: (tierFilter) => set({ tierFilter }),
    setSortMode: (sortMode) => set({ sortMode }),
    setSortDirection: (sortDirection) => set({ sortDirection }),
    setRelayModalOpen: (isRelayModalOpen) => set({ isRelayModalOpen }),
    setSwitchModalOpen: (isSwitchModalOpen) => set({ isSwitchModalOpen }),
    setAnomalyModalOpen: (isAnomalyModalOpen, anomalyAccount = null) =>
      set({ isAnomalyModalOpen, anomalyAccount }),
  };
});
