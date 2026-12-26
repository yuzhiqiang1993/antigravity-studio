import { currentMessage } from '../i18n/index.ts';
import type { ActionSlice } from './actionSlice';
import type { AccountInfo } from '../types';
import type { QuotaRefreshResult } from '../types/ipc';
import { StudioApi } from '../ipc/bindings';
import { skipBatchQuotaRefresh } from '../domain/quota/accountAnomaly';
import { formatErrorMessage } from '../utils/errorMessage';
import {
  batchRefreshIndicators,
  computeRefreshingIds,
  type AccountState,
  type AccountStoreRuntime,
} from './accountStoreState';

const requireResult = (accountId: string, result: QuotaRefreshResult | null | undefined) => {
  if (!result || result.accountId !== accountId) {
    throw new Error(currentMessage('storeQuotaResultMissing', { id: accountId }));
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
): Promise<QuotaRefreshResult> {
  const existing = tasks.get(id);
  if (existing) return existing;
  const startEpoch = runtime.epoch;
  const isBatch = tasks === runtime.batchTasks;
  const failedVersionAtStart = get().quotaRefreshFailures[id];
  const syncSingleIds = () => {
    if (isBatch || runtime.epoch !== startEpoch) return;
    set((state) => {
      const singleRefreshingAccountIds = new Set(runtime.singleTasks.keys());
      return {
        singleRefreshingAccountIds,
        refreshingAccountIds: computeRefreshingIds(
          singleRefreshingAccountIds,
          state.checkingAvailabilityAccountIds,
          state._batchBaselineAttemptAt,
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
    syncSingleIds();
  });
  tasks.set(id, task);
  syncSingleIds();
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
        // 复核可用也可能清掉验证、地区限制或旧凭据错误，不能只看解封标记。
        if (runtime.epoch === startEpoch) {
          const state = get();
          await Promise.all([
            state.fetchQuotas(true), state.fetchAccounts(),
            state.quotaRefreshStates[accountId]?.isRefreshing && state.fetchQuotaRefreshStates(),
          ]);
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
      accounts.filter((account) => skipBatchQuotaRefresh(account, quotas[account.id])).map((account) => account.id),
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
      ),
    );
    runtime.refreshAllProbe = checkAvailability === true;
    runtime.refreshAllTask = Promise.allSettled(tasks).then(async (settled) => {
      // 逐号推送仍会提前释放各自的标记；同一次批量 RPC 收尾只更新一次集合。
      if (runtime.epoch === startEpoch) {
        set((state) => Object.keys(state._batchBaselineAttemptAt).length
          ? batchRefreshIndicators(state, {})
          : state);
      }
      // Preserve a batch transport rejection rather than reporting an empty success.
      const results = { ...await batch };
      settled.forEach((result, index) => {
        results[ids[index]] = result.status === 'fulfilled'
          ? result.value
          : buildFailedQuotaRefreshResult(get().accounts, ids[index], result.reason);
      });
      if (runtime.epoch === startEpoch && Object.values(results).some((item) => !item?.skipped)) {
        await Promise.all([get().fetchQuotas(true), get().fetchAccounts()]);
      }
      return results;
    }).finally(() => {
      if (runtime.epoch !== startEpoch) return;
      runtime.refreshAllTask = null;
      runtime.refreshAllProbe = false;
      set({ isRefreshingAll: false });
    });
    set((state) => {
      const baseline = Object.fromEntries(ids
        .filter((id) => !skipVisualIds.has(id))
        .map((id) => [id, state.quotaRefreshStates[id]?.lastAttemptAt ?? 0]));
      return { isRefreshingAll: true, ...batchRefreshIndicators(state, baseline) };
    });
    return runtime.refreshAllTask;
  },

  refreshAccountQuota: (accountId, checkAvailability) => {
    const startEpoch = runtime.epoch;
    return trackAccountRefresh(runtime, runtime.singleTasks, accountId, async () => {
      const snapshotAtStart = get().quotas[accountId];
      const accountAtStart = get().accounts.find((account) => account.id === accountId);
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
        const accountsAlreadyPushed = get().accounts.find((account) => account.id === accountId) !== accountAtStart;
        const followUps: Promise<unknown>[] = [];
        if (result.probeStatus || !quotaAlreadyPushed) followUps.push(get().fetchQuotas(true));
        if (result.probeStatus || !accountsAlreadyPushed) followUps.push(get().fetchAccounts());
        if (result.probeStatus && get().quotaRefreshStates[accountId]?.isRefreshing) {
          followUps.push(get().fetchQuotaRefreshStates());
        }
        if (followUps.length > 0) await Promise.all(followUps);
      }
      return result;
    }, set, get);
  },

  checkAccountAvailability: createCheckAvailabilityAction(runtime, set, get),
});
