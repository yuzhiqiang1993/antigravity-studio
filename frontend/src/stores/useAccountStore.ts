import type { ActionSlice } from './actionSlice';
import { create } from 'zustand';
import type { AccountInfo, AccountQuotaSnapshot } from '../types';
import { StudioApi } from '../ipc/bindings';
import type { QuotaRefreshResult, QuotaRefreshState } from '../types/ipc';
import { createLatestRequestGuard } from '../utils/latestRequestGuard';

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
  singleRefreshingAccountIds: Set<string>;
  quotaRefreshStates: Record<string, QuotaRefreshState>;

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
}

const requireResult = (accountId: string, result: QuotaRefreshResult | null | undefined) => {
  if (!result || result.accountId !== accountId) {
    throw new Error(`Missing quota refresh result: ${accountId}`);
  }
  return result;
};

const createAccountActions: ActionSlice<AccountState,
  'fetchAccounts' | 'fetchCustomTags' | 'fetchSuppressedHostSyncEmails' | 'markHostSyncSuppressed' | 'applyAccountList' | 'setPrimaryAccount' | 'deleteAccount' | 'saveAccount'
> = (set, get) => {
  const accountsGuard = createLatestRequestGuard();
  const customTagsGuard = createLatestRequestGuard();
  const suppressedHostSyncGuard = createLatestRequestGuard();
  const accountListVersionGuard = createLatestRequestGuard();

  return {
    fetchAccounts: async () => {
      const request = accountsGuard.next();
      const version = accountListVersionGuard.current();
      set({ loading: true });
      try {
        const accounts = await StudioApi.getAccounts();
        if (accountsGuard.isCurrent(request) && accountListVersionGuard.isCurrent(version)) {
          set({ accounts });
        }
      } catch (error) {
        // 读取失败保留已有账号，不把传输错误当作空快照。
        console.error('[useAccountStore] fetchAccounts error:', error);
      } finally {
        if (accountsGuard.isCurrent(request)) set({ loading: false });
      }
    },

    fetchCustomTags: async () => {
      const request = customTagsGuard.next();
      try {
        const customTags = await StudioApi.getCustomTags();
        if (customTagsGuard.isCurrent(request)) set({ customTags });
      } catch (error) {
        console.error('[useAccountStore] fetchCustomTags error:', error);
      }
    },

    fetchSuppressedHostSyncEmails: async () => {
      const request = suppressedHostSyncGuard.next();
      try {
        const suppressedHostSyncEmails = await StudioApi.getSuppressedHostSyncEmails();
        if (suppressedHostSyncGuard.isCurrent(request)) set({ suppressedHostSyncEmails });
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

    applyAccountList: (accounts) => {
      accountListVersionGuard.invalidate();
      set({ accounts });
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
  };
};

const batchPendingVisualIds = new Set<string>();
const batchBaselineAttemptAt = new Map<string, number>();

const createQuotaSnapshotActions: ActionSlice<AccountState,
  'fetchQuotas' | 'fetchQuotaRefreshStates' | 'applyQuotaRefreshState' | 'applyQuotaSnapshot'
> = (set, get) => {
  const refreshStatesGuard = createLatestRequestGuard();
  let quotaReadTask: Promise<void> | null = null;
  const releaseBatchVisualId = (accountId: string) => {
    if (!batchPendingVisualIds.delete(accountId)) return false;
    batchBaselineAttemptAt.delete(accountId);
    return true;
  };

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

  return {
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
      const request = refreshStatesGuard.next();
      const statesAtRead = get().quotaRefreshStates;
      try {
        const incoming = await StudioApi.getQuotaRefreshStates();
        if (!refreshStatesGuard.isCurrent(request)) return;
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
      const baseline = batchBaselineAttemptAt.get(next.accountId);
      const released =
        !next.isRefreshing &&
        baseline !== undefined &&
        (next.lastAttemptAt ?? 0) > baseline &&
        releaseBatchVisualId(next.accountId);
      set((state) => ({
        quotaRefreshStates: { ...state.quotaRefreshStates, [next.accountId]: next },
        ...(released
          ? { refreshingAccountIds: new Set([...state.singleRefreshingAccountIds, ...batchPendingVisualIds]) }
          : null),
      }));
    },

    applyQuotaSnapshot: (accountId, snapshot) => {
      if (typeof accountId === 'string' && accountId.trim() && snapshot?.accountId === accountId) {
        const released = releaseBatchVisualId(accountId);
        mergeQuotas({ [accountId]: snapshot });
        if (released) {
          set((state) => ({
            refreshingAccountIds: new Set([...state.singleRefreshingAccountIds, ...batchPendingVisualIds]),
          }));
        }
      }
    },
  };
};

const createQuotaRefreshActions: ActionSlice<AccountState,
  'refreshQuotas' | 'refreshAccountQuota'
> = (set, get) => {
  let refreshAllTask: Promise<Record<string, QuotaRefreshResult>> | null = null;
  const singleTasks = new Map<string, Promise<QuotaRefreshResult>>();
  const batchTasks = new Map<string, Promise<QuotaRefreshResult>>();
  const updateRefreshingIds = () =>
    set({
      singleRefreshingAccountIds: new Set(singleTasks.keys()),
      refreshingAccountIds: new Set([...singleTasks.keys(), ...batchPendingVisualIds]),
    });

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
  const trackAccount = (tasks: typeof singleTasks, id: string, request: () => Promise<QuotaRefreshResult | null>) => {
    const existing = tasks.get(id);
    if (existing) return existing;
    const failedVersionAtStart = get().quotaRefreshFailures[id];
    const markFailed = () => set((state) => ({
      quotaRefreshFailures: { ...state.quotaRefreshFailures, [id]: state.quotas[id]?.fetchedAt ?? 0 },
    }));
    // Deduplicate the same intent only: a batch member cannot stand in for an explicit recheck.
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
      tasks.delete(id);
      if (tasks === batchTasks) {
        batchPendingVisualIds.delete(id);
        batchBaselineAttemptAt.delete(id);
      }
      updateRefreshingIds();
    });
    tasks.set(id, task);
    if (tasks === batchTasks) {
      batchPendingVisualIds.add(id);
      batchBaselineAttemptAt.set(id, get().quotaRefreshStates[id]?.lastAttemptAt ?? 0);
    }
    updateRefreshingIds();
    return task;
  };

  return {
    refreshQuotas: () => {
      if (refreshAllTask) return refreshAllTask;
      const ids = get().accounts.map((account) => account.id);
      const batch = Promise.resolve().then(() => StudioApi.refreshQuotas());
      const tasks = ids.map((id) => trackAccount(batchTasks, id, () => batch.then((results) => results[id])));
      refreshAllTask = Promise.allSettled(tasks).then(async (settled) => {
        // Preserve a batch transport rejection rather than reporting an empty success.
        const results = { ...await batch };
        settled.forEach((result, index) => {
          results[ids[index]] = result.status === 'fulfilled'
            ? result.value : failedResult(ids[index], result.reason);
        });
        await Promise.all([get().fetchQuotas(), get().fetchAccounts()]);
        return results;
      }).finally(() => {
        refreshAllTask = null;
        set({ isRefreshingAll: false });
      });
      set({ isRefreshingAll: true });
      return refreshAllTask;
    },

    refreshAccountQuota: (accountId) => {
      return trackAccount(singleTasks, accountId, async () => {
        const result = requireResult(accountId, await StudioApi.refreshAccountQuota(accountId));
        if (result.success) {
          await Promise.all([get().fetchQuotas(), get().fetchAccounts()]);
        }
        return result;
      });
    },
  };
};

export const useAccountStore = create<AccountState>()((...args) => ({
  accounts: [],
  customTags: [],
  suppressedHostSyncEmails: [],
  quotas: {},
  quotaRefreshFailures: {},
  loading: false,
  isRefreshingAll: false,
  refreshingAccountIds: new Set<string>(),
  singleRefreshingAccountIds: new Set<string>(),
  quotaRefreshStates: {},
  ...createAccountActions(...args),
  ...createQuotaSnapshotActions(...args),
  ...createQuotaRefreshActions(...args),
}));
