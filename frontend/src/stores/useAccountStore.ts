import { create } from 'zustand';
import type { AccountInfo } from '../types';
import { StudioApi } from '../ipc/bindings';
import type { ActionSlice } from './actionSlice';
import { isSameAccountRecord, reconcileAccountsList } from './accountRecordEquality';
import { createQuotaRefreshActions } from './accountQuotaRefresh';
import {
  batchRefreshIndicators,
  createAccountStoreRuntime,
  initialRefreshIndicators,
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

function mergeQuotaSnapshots(
  state: AccountState,
  incoming: AccountState['quotas'],
  quotasAtRead?: AccountState['quotas'],
) {
  let { quotas, quotaRefreshFailures } = state;
  for (const [id, snapshot] of Object.entries(incoming)) {
    if (!snapshot) continue;
    const current = quotas[id];
    // 毫秒时间戳可能相同。读取期间已更新的快照只接受严格更新的结果。
    if (current) {
      const changedDuringRead = quotasAtRead && current !== quotasAtRead[id];
      const fresh = changedDuringRead ? snapshot.fetchedAt > current.fetchedAt : snapshot.fetchedAt >= current.fetchedAt;
      if (!fresh) continue;
    }
    if (current !== snapshot) {
      if (quotas === state.quotas) quotas = { ...quotas };
      quotas[id] = snapshot;
    }
    const failedVersion = quotaRefreshFailures[id];
    if (failedVersion !== undefined && !snapshot.isError && !snapshot.isForbidden && snapshot.fetchedAt > failedVersion) {
      if (quotaRefreshFailures === state.quotaRefreshFailures) quotaRefreshFailures = { ...quotaRefreshFailures };
      delete quotaRefreshFailures[id];
    }
  }
  if (quotas === state.quotas && quotaRefreshFailures === state.quotaRefreshFailures) return state;
  return { quotas, quotaRefreshFailures };
}

function releaseBatchIndicator(state: AccountState, accountId: string) {
  if (!(accountId in state._batchBaselineAttemptAt)) return null;
  const baseline = { ...state._batchBaselineAttemptAt };
  delete baseline[accountId];
  return batchRefreshIndicators(state, baseline);
}

const createQuotaSnapshotActions = (
  runtime: AccountStoreRuntime,
  ...[set, get]: Parameters<ActionSlice<AccountState, 'fetchQuotas'>>
): Pick<AccountState,
  'fetchQuotas' | 'fetchQuotaRefreshStates' | 'applyQuotaRefreshState' | 'applyQuotaSnapshot'
> => {
  return {
    fetchQuotas: (force = false) => {
      if (!force && runtime.quotaReadTask) return runtime.quotaReadTask;
      const startEpoch = runtime.epoch;
      const quotasAtRead = get().quotas;
      // 探测后必须读取提交后的快照，较早发起的读取不得覆盖新结果或清掉新任务。
      const task = Promise.resolve().then(() => StudioApi.getQuotas()).then((quotas) => {
        if (runtime.epoch === startEpoch && runtime.quotaReadTask === task) {
          set((state) => mergeQuotaSnapshots(state, quotas, quotasAtRead));
        }
      }).catch((error) => {
        // Cache reads are best-effort; transport failure must never erase the last snapshot.
        console.error('[useAccountStore] fetchQuotas error:', error);
      }).finally(() => {
        if (runtime.quotaReadTask === task) runtime.quotaReadTask = null;
      });
      runtime.quotaReadTask = task;
      return task;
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
        const completed = !next.isRefreshing && baseline !== undefined && (next.lastAttemptAt ?? 0) > baseline;
        return {
          quotaRefreshStates: { ...state.quotaRefreshStates, [next.accountId]: next },
          ...(completed ? releaseBatchIndicator(state, next.accountId) : null),
        };
      });
    },

    applyQuotaSnapshot: (accountId, snapshot) => {
      if (typeof accountId !== 'string' || !accountId.trim() || snapshot?.accountId !== accountId) return;
      set((state) => mergeQuotaSnapshots(state, { [accountId]: snapshot }));
      set((state) => releaseBatchIndicator(state, accountId) ?? state);
    },
  };
};

export const useAccountStore = create<AccountState>()((...args) => {
  const [set] = args;
  const runtime = createAccountStoreRuntime();
  const singleWakeSessions: AccountState['singleWakeSessions'] = new Map();
  return {
    singleWakeSessions,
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
      singleWakeSessions.clear();
      resetAccountStoreRuntime(runtime);
      set(initialRefreshIndicators());
    },
  };
});
