import type { ActionSlice } from './actionSlice';
import type { AccountInfo } from '../types';
import type { QuotaRefreshResult } from '../types/ipc';
import { StudioApi } from '../ipc/bindings';
import { isAccountNeedsReauth } from '../domain/quota/accountAnomaly';
import { formatErrorMessage } from '../utils/errorMessage';
import {
  computeRefreshingIds,
  releaseBatchBaselineEntry,
  type AccountState,
  type AccountStoreRuntime,
} from './accountStoreState';

const requireResult = (accountId: string, result: QuotaRefreshResult | null | undefined) => {
  if (!result || result.accountId !== accountId) {
    throw new Error(`Missing quota refresh result: ${accountId}`);
  }
  return result;
};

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

export const createQuotaRefreshActions = (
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
