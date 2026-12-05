import type { ActionSlice } from './actionSlice';
import { create } from 'zustand';
import type { AccountInfo, AccountQuotaSnapshot } from '../types';
import { StudioApi } from '../ipc/bindings';
import type { AccountAvailabilityCheckResult, QuotaRefreshResult, QuotaRefreshState } from '../types/ipc';
import { isAccountNeedsReauth } from '../domain/quota/accountAnomaly';
import { createLatestRequestGuard } from '../utils/latestRequestGuard';
import { formatErrorMessage } from '../utils/errorMessage';
import { isSameAccountRecord, reconcileAccountsList } from './accountRecordEquality';

export { isSameAccountRecord };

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
  checkingAvailabilityAccountIds: Set<string>;
  quotaRefreshStates: Record<string, QuotaRefreshState>;
  /** 批量刷新的基线尝试时间戳，键集合即当前视觉刷新中的批量账号 ID（随 setState(initial, true) 自动复位）。 */
  _batchBaselineAttemptAt: Record<string, number>;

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
  refreshQuotas: (checkAvailability?: boolean) => Promise<Record<string, QuotaRefreshResult>>;
  refreshAccountQuota: (accountId: string, checkAvailability?: boolean) => Promise<QuotaRefreshResult>;
  checkAccountAvailability: (accountId: string) => Promise<AccountAvailabilityCheckResult>;
  setPrimaryAccount: (id: string) => Promise<void>;
  deleteAccount: (id: string) => Promise<void>;
  saveAccount: (account: AccountInfo) => Promise<void>;
  resetRuntime: () => void;
}

const requireResult = (accountId: string, result: QuotaRefreshResult | null | undefined) => {
  if (!result || result.accountId !== accountId) {
    throw new Error(`Missing quota refresh result: ${accountId}`);
  }
  return result;
};

interface AccountStoreRuntime {
  epoch: number;
  accountsGuard: ReturnType<typeof createLatestRequestGuard>;
  customTagsGuard: ReturnType<typeof createLatestRequestGuard>;
  suppressedHostSyncGuard: ReturnType<typeof createLatestRequestGuard>;
  accountListVersionGuard: ReturnType<typeof createLatestRequestGuard>;
  refreshStatesGuard: ReturnType<typeof createLatestRequestGuard>;
  quotaReadTask: Promise<void> | null;
  refreshAllTask: Promise<Record<string, QuotaRefreshResult>> | null;
  refreshAllProbe: boolean;
  singleTasks: Map<string, Promise<QuotaRefreshResult>>;
  availabilityTasks: Map<string, Promise<AccountAvailabilityCheckResult>>;
  batchTasks: Map<string, Promise<QuotaRefreshResult>>;
}

function createAccountStoreRuntime(): AccountStoreRuntime {
  return {
    epoch: 0,
    accountsGuard: createLatestRequestGuard(),
    customTagsGuard: createLatestRequestGuard(),
    suppressedHostSyncGuard: createLatestRequestGuard(),
    accountListVersionGuard: createLatestRequestGuard(),
    refreshStatesGuard: createLatestRequestGuard(),
    quotaReadTask: null,
    refreshAllTask: null,
    refreshAllProbe: false,
    singleTasks: new Map<string, Promise<QuotaRefreshResult>>(),
    availabilityTasks: new Map<string, Promise<AccountAvailabilityCheckResult>>(),
    batchTasks: new Map<string, Promise<QuotaRefreshResult>>(),
  };
}

function computeRefreshingIds(
  singleKeys: Iterable<string>,
  checkingKeys: Iterable<string>,
  batchBaselineAttemptAt: Record<string, number>,
): Set<string> {
  return new Set([...singleKeys, ...checkingKeys, ...Object.keys(batchBaselineAttemptAt)]);
}

function buildFailedQuotaRefreshResult(
  accounts: readonly AccountInfo[],
  accountId: string,
  error: unknown,
): QuotaRefreshResult {
  return {
    accountId,
    email: accounts.find((account) => account.id === accountId)?.profile?.email ?? '',
    success: false,
    message: formatErrorMessage(error),
    fetchedAt: 0,
    groupCount: 0,
    modelCount: 0,
    isForbidden: false,
  };
}

function releaseBatchBaselineEntry(
  baselineMap: Record<string, number>,
  accountId: string,
): Record<string, number> | null {
  if (!(accountId in baselineMap)) return null;
  const next = { ...baselineMap };
  delete next[accountId];
  return next;
}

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

function trackAccountRefresh(
  runtime: AccountStoreRuntime,
  tasks: Map<string, Promise<QuotaRefreshResult>>,
  id: string,
  request: () => Promise<QuotaRefreshResult | null>,
  set: Parameters<ActionSlice<AccountState, 'refreshQuotas'>>[0],
  get: Parameters<ActionSlice<AccountState, 'refreshQuotas'>>[1],
  trackVisual = true,
): Promise<QuotaRefreshResult> {
  const existing = tasks.get(id);
  if (existing) return existing;
  const startEpoch = runtime.epoch;
  const isBatch = tasks === runtime.batchTasks;
  const failedVersionAtStart = get().quotaRefreshFailures[id];
  const syncVisualIds = (removeBatchEntry: boolean) => {
    if (runtime.epoch !== startEpoch) return;
    set((state) => {
      const nextBaseline = removeBatchEntry
        ? releaseBatchBaselineEntry(state._batchBaselineAttemptAt, id) ?? state._batchBaselineAttemptAt
        : state._batchBaselineAttemptAt;
      const singleRefreshingAccountIds = new Set(runtime.singleTasks.keys());
      return {
        ...(removeBatchEntry ? { _batchBaselineAttemptAt: nextBaseline } : null),
        singleRefreshingAccountIds,
        refreshingAccountIds: computeRefreshingIds(
          singleRefreshingAccountIds,
          state.checkingAvailabilityAccountIds,
          nextBaseline,
        ),
      };
    });
  };
  const markFailed = () => {
    if (runtime.epoch !== startEpoch) return;
    set((state) => ({
      quotaRefreshFailures: { ...state.quotaRefreshFailures, [id]: state.quotas[id]?.fetchedAt ?? 0 },
    }));
  };
  // Deduplicate the same intent only: a batch member cannot stand in for an explicit recheck.
  const task = Promise.resolve().then(request).then((value) => {
    const result = requireResult(id, value);
    if (runtime.epoch !== startEpoch || result.skipped) return result;
    if (!result.success) {
      markFailed();
    } else if (!result.isForbidden && failedVersionAtStart !== undefined && Number.isFinite(result.fetchedAt)) {
      set((state) => {
        const snapshot = state.quotas[id];
        const failedVersion = state.quotaRefreshFailures[id];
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
    if (runtime.epoch !== startEpoch) return;
    tasks.delete(id);
    syncVisualIds(isBatch);
  });
  tasks.set(id, task);
  if (isBatch) {
    if (trackVisual) {
      set((state) => {
        const nextBaseline = {
          ...state._batchBaselineAttemptAt,
          [id]: state.quotaRefreshStates[id]?.lastAttemptAt ?? 0,
        };
        const singleRefreshingAccountIds = new Set(runtime.singleTasks.keys());
        return {
          _batchBaselineAttemptAt: nextBaseline,
          singleRefreshingAccountIds,
          refreshingAccountIds: computeRefreshingIds(
            singleRefreshingAccountIds,
            state.checkingAvailabilityAccountIds,
            nextBaseline,
          ),
        };
      });
    }
  } else {
    syncVisualIds(false);
  }
  return task;
}

function createCheckAvailabilityAction(
  runtime: AccountStoreRuntime,
  set: Parameters<ActionSlice<AccountState, 'refreshQuotas'>>[0],
  get: Parameters<ActionSlice<AccountState, 'refreshQuotas'>>[1],
): AccountState['checkAccountAvailability'] {
  return (accountId) => {
    const existing = runtime.availabilityTasks.get(accountId);
    if (existing) return existing;
    const startEpoch = runtime.epoch;
    const syncChecking = () => {
      if (runtime.epoch !== startEpoch) return;
      set((state) => {
        const checkingAvailabilityAccountIds = new Set(runtime.availabilityTasks.keys());
        return {
          checkingAvailabilityAccountIds,
          refreshingAccountIds: computeRefreshingIds(
            state.singleRefreshingAccountIds,
            checkingAvailabilityAccountIds,
            state._batchBaselineAttemptAt,
          ),
        };
      });
    };
    const task = Promise.resolve()
      .then(() => StudioApi.checkAccountAvailability(accountId))
      .then(async (result) => {
        if (
          runtime.epoch === startEpoch &&
          result.status !== 'inconclusive' &&
          (result.status !== 'available' || result.restoredFromSuspension)
        ) {
          await Promise.all([get().fetchQuotas(), get().fetchAccounts()]);
        }
        return result;
      })
      .finally(() => {
        if (runtime.epoch !== startEpoch) return;
        runtime.availabilityTasks.delete(accountId);
        syncChecking();
      });
    runtime.availabilityTasks.set(accountId, task);
    syncChecking();
    return task;
  };
}

const createQuotaRefreshActions = (
  runtime: AccountStoreRuntime,
  ...[set, get]: Parameters<ActionSlice<AccountState, 'refreshQuotas'>>
): Pick<AccountState, 'refreshQuotas' | 'refreshAccountQuota' | 'checkAccountAvailability'> => ({
  refreshQuotas: (checkAvailability) => {
    const startEpoch = runtime.epoch;
    if (runtime.refreshAllTask) {
      if (checkAvailability !== true || runtime.refreshAllProbe) {
        return runtime.refreshAllTask;
      }
      const previousBatch = runtime.refreshAllTask;
      return previousBatch.catch(() => ({})).then(() => {
        if (runtime.epoch !== startEpoch) return {};
        return get().refreshQuotas(true);
      });
    }
    const { accounts, quotas } = get();
    const ids = accounts.map((account) => account.id);
    const skipVisualIds = new Set(
      accounts.filter((account) => isAccountNeedsReauth(account, quotas[account.id])).map((account) => account.id),
    );
    const batch = Promise.resolve().then(() =>
      checkAvailability === undefined ? StudioApi.refreshQuotas() : StudioApi.refreshQuotas(checkAvailability),
    );
    const tasks = ids.map((id) =>
      trackAccountRefresh(
        runtime,
        runtime.batchTasks,
        id,
        () => batch.then((results) => results[id]),
        set,
        get,
        !skipVisualIds.has(id),
      ),
    );
    runtime.refreshAllProbe = checkAvailability === true;
    runtime.refreshAllTask = Promise.allSettled(tasks).then(async (settled) => {
      // Preserve a batch transport rejection rather than reporting an empty success.
      const results = { ...await batch };
      settled.forEach((result, index) => {
        results[ids[index]] = result.status === 'fulfilled'
          ? result.value
          : buildFailedQuotaRefreshResult(get().accounts, ids[index], result.reason);
      });
      if (runtime.epoch === startEpoch && Object.values(results).some((item) => !item?.skipped)) {
        await Promise.all([get().fetchQuotas(), get().fetchAccounts()]);
      }
      return results;
    }).finally(() => {
      if (runtime.epoch !== startEpoch) return;
      runtime.refreshAllTask = null;
      runtime.refreshAllProbe = false;
      set({ isRefreshingAll: false });
    });
    set({ isRefreshingAll: true });
    return runtime.refreshAllTask;
  },

  refreshAccountQuota: (accountId, checkAvailability) => {
    const startEpoch = runtime.epoch;
    return trackAccountRefresh(runtime, runtime.singleTasks, accountId, async () => {
      const snapshotAtStart = get().quotas[accountId];
      const accountsAtStart = get().accounts;
      const rawResult = checkAvailability === undefined
        ? await StudioApi.refreshAccountQuota(accountId)
        : await StudioApi.refreshAccountQuota(accountId, checkAvailability);
      const result = requireResult(accountId, rawResult);
      if (result.success && runtime.epoch === startEpoch) {
        const currentSnap = get().quotas[accountId];
        const quotaAlreadyPushed =
          Boolean(currentSnap) &&
          currentSnap !== snapshotAtStart &&
          currentSnap.fetchedAt >= result.fetchedAt;
        const accountsAlreadyPushed = get().accounts !== accountsAtStart;
        const followUps: Promise<unknown>[] = [];
        if (!quotaAlreadyPushed) followUps.push(get().fetchQuotas());
        if (!accountsAlreadyPushed) followUps.push(get().fetchAccounts());
        if (followUps.length > 0) await Promise.all(followUps);
      }
      return result;
    }, set, get);
  },

  checkAccountAvailability: createCheckAvailabilityAction(runtime, set, get),
});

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
    isRefreshingAll: false,
    refreshingAccountIds: new Set<string>(),
    singleRefreshingAccountIds: new Set<string>(),
    checkingAvailabilityAccountIds: new Set<string>(),
    quotaRefreshStates: {},
    _batchBaselineAttemptAt: {},
    ...createAccountActions(runtime, ...args),
    ...createQuotaSnapshotActions(runtime, ...args),
    ...createQuotaRefreshActions(runtime, ...args),
    resetRuntime: () => {
      runtime.epoch += 1;
      runtime.accountsGuard.invalidate();
      runtime.customTagsGuard.invalidate();
      runtime.suppressedHostSyncGuard.invalidate();
      runtime.accountListVersionGuard.invalidate();
      runtime.refreshStatesGuard.invalidate();
      runtime.quotaReadTask = null;
      runtime.refreshAllTask = null;
      runtime.refreshAllProbe = false;
      runtime.singleTasks.clear();
      runtime.availabilityTasks.clear();
      runtime.batchTasks.clear();
      set({
        _batchBaselineAttemptAt: {},
        isRefreshingAll: false,
        refreshingAccountIds: new Set<string>(),
        singleRefreshingAccountIds: new Set<string>(),
        checkingAvailabilityAccountIds: new Set<string>(),
      });
    },
  };
});
