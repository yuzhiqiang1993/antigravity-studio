import { create } from 'zustand';
import type { AccountInfo, AccountQuotaSnapshot } from '../types';
import { StudioApi } from '../ipc/bindings';
import type { ActionSlice } from './actionSlice';
import { isSameAccountRecord, reconcileAccountsList } from './accountRecordEquality';
import { createQuotaRefreshActions } from './accountQuotaRefresh';
import {
  computeRefreshingIds,
  createAccountStoreRuntime,
  initialRefreshIndicators,
  releaseBatchBaselineEntry,
  resetAccountStoreRuntime,
  type AccountState,
  type AccountStoreRuntime,
} from './accountStoreState';

export { isSameAccountRecord };
export type { AccountState };

const createAccountActions = (
  runtime: AccountStoreRuntime,
  ...[set, get]: Parameters<ActionSlice<AccountState, 'fetchAccounts'>>
): Pick<AccountState,
  'fetchAccounts' | 'fetchCustomTags' | 'fetchSuppressedHostSyncEmails' | 'markHostSyncSuppressed' | 'applyAccountList' | 'setPrimaryAccount' | 'deleteAccount' | 'saveAccount'
> => ({
  fetchAccounts: async () => {
    const request = runtime.accountsGuard.next();
    const version = runtime.accountListVersionGuard.current();
    set({ loading: true });
    try {
      const accounts = await StudioApi.getAccounts();
      if (runtime.accountsGuard.isCurrent(request) && runtime.accountListVersionGuard.isCurrent(version)) {
        set((state) => ({ accounts: reconcileAccountsList(state.accounts, accounts) }));
      }
    } catch (error) {
      // 读取失败保留已有账号，不把传输错误当作空快照。
      console.error('[useAccountStore] fetchAccounts error:', error);
    } finally {
      if (runtime.accountsGuard.isCurrent(request)) set({ loading: false });
    }
  },

  fetchCustomTags: async () => {
    const request = runtime.customTagsGuard.next();
    try {
      const customTags = await StudioApi.getCustomTags();
      if (runtime.customTagsGuard.isCurrent(request)) set({ customTags });
    } catch (error) {
      console.error('[useAccountStore] fetchCustomTags error:', error);
    }
  },

  fetchSuppressedHostSyncEmails: async () => {
    const request = runtime.suppressedHostSyncGuard.next();
    try {
      const suppressedHostSyncEmails = await StudioApi.getSuppressedHostSyncEmails();
      if (runtime.suppressedHostSyncGuard.isCurrent(request)) set({ suppressedHostSyncEmails });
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
    runtime.accountListVersionGuard.invalidate();
    set((state) => ({ accounts: reconcileAccountsList(state.accounts, accounts) }));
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
});

const createQuotaSnapshotActions = (
  runtime: AccountStoreRuntime,
  ...[set, get]: Parameters<ActionSlice<AccountState, 'fetchQuotas'>>
): Pick<AccountState,
  'fetchQuotas' | 'fetchQuotaRefreshStates' | 'applyQuotaRefreshState' | 'applyQuotaSnapshot'
> => {
  const mergeQuotas = (
    incoming: Record<string, AccountQuotaSnapshot>,
    quotasAtRead?: Record<string, AccountQuotaSnapshot>,
  ) => {
    set((state) => {
      let quotas: Record<string, AccountQuotaSnapshot> | null = null;
      let quotaRefreshFailures: Record<string, number> | null = null;
      for (const [id, snapshot] of Object.entries(incoming)) {
        const current = (quotas ?? state.quotas)[id];
        if (!snapshot) continue;
        // Millisecond timestamps can tie: a snapshot changed during this read wins ties.
        if (quotasAtRead && current && current !== quotasAtRead[id] && snapshot.fetchedAt <= current.fetchedAt) continue;
        if (!current || snapshot.fetchedAt >= current.fetchedAt) {
          if (current !== snapshot) {
            if (!quotas) quotas = { ...state.quotas };
            quotas[id] = snapshot;
          }
          const failedVersion = (quotaRefreshFailures ?? state.quotaRefreshFailures)[id];
          if (failedVersion !== undefined && !snapshot.isError && !snapshot.isForbidden && snapshot.fetchedAt > failedVersion) {
            if (!quotaRefreshFailures) quotaRefreshFailures = { ...state.quotaRefreshFailures };
            delete quotaRefreshFailures[id];
          }
        }
      }
      if (!quotas && !quotaRefreshFailures) return state;
      return {
        ...(quotas ? { quotas } : null),
        ...(quotaRefreshFailures ? { quotaRefreshFailures } : null),
      };
    });
  };

  return {
    fetchQuotas: () => {
      if (runtime.quotaReadTask) return runtime.quotaReadTask;
      const startEpoch = runtime.epoch;
      const quotasAtRead = get().quotas;
      runtime.quotaReadTask = Promise.resolve().then(() => StudioApi.getQuotas()).then((quotas) => {
        if (runtime.epoch === startEpoch) mergeQuotas(quotas, quotasAtRead);
      }).catch((error) => {
        // Cache reads are best-effort; transport failure must never erase the last snapshot.
        console.error('[useAccountStore] fetchQuotas error:', error);
      }).finally(() => {
        if (runtime.epoch === startEpoch) runtime.quotaReadTask = null;
      });
      return runtime.quotaReadTask;
    },

    fetchQuotaRefreshStates: async () => {
      const request = runtime.refreshStatesGuard.next();
      const statesAtRead = get().quotaRefreshStates;
      try {
        const incoming = await StudioApi.getQuotaRefreshStates();
        if (!runtime.refreshStatesGuard.isCurrent(request)) return;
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
      set((state) => {
        const baseline = state._batchBaselineAttemptAt[next.accountId];
        const nextBaseline =
          !next.isRefreshing && baseline !== undefined && (next.lastAttemptAt ?? 0) > baseline
            ? releaseBatchBaselineEntry(state._batchBaselineAttemptAt, next.accountId)
            : null;
        return {
          quotaRefreshStates: { ...state.quotaRefreshStates, [next.accountId]: next },
          ...(nextBaseline
            ? {
                _batchBaselineAttemptAt: nextBaseline,
                refreshingAccountIds: computeRefreshingIds(
                  state.singleRefreshingAccountIds,
                  state.checkingAvailabilityAccountIds,
                  nextBaseline,
                ),
              }
            : null),
        };
      });
    },

    applyQuotaSnapshot: (accountId, snapshot) => {
      if (typeof accountId === 'string' && accountId.trim() && snapshot?.accountId === accountId) {
        mergeQuotas({ [accountId]: snapshot });
        set((state) => {
          const nextBaseline = releaseBatchBaselineEntry(state._batchBaselineAttemptAt, accountId);
          if (!nextBaseline) return state;
          return {
            _batchBaselineAttemptAt: nextBaseline,
            refreshingAccountIds: computeRefreshingIds(
              state.singleRefreshingAccountIds,
              state.checkingAvailabilityAccountIds,
              nextBaseline,
            ),
          };
        });
      }
    },
  };
};

export const useAccountStore = create<AccountState>()((...args) => {
  const [set] = args;
  const runtime = createAccountStoreRuntime();
  return {
    accounts: [],
    customTags: [],
    suppressedHostSyncEmails: [],
    quotas: {},
    quotaRefreshFailures: {},
    loading: false,
    ...initialRefreshIndicators(),
    quotaRefreshStates: {},
    ...createAccountActions(runtime, ...args),
    ...createQuotaSnapshotActions(runtime, ...args),
    ...createQuotaRefreshActions(runtime, ...args),
    resetRuntime: () => {
      resetAccountStoreRuntime(runtime);
      set(initialRefreshIndicators());
    },
  };
});
