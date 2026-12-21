import type { SingleWakeSessions } from '../domain/quota/wakeProgress';
import type { AccountInfo, AccountQuotaSnapshot } from '../types';
import type { AccountAvailabilityCheckResult, QuotaRefreshResult, QuotaRefreshState } from '../types/ipc';
import { createLatestRequestGuard, type LatestRequestGuard } from '../utils/latestRequestGuard';

export interface AccountState {
  /** 进度由每个单号任务独立通知，弹窗和页面卸载后仍能接回同一任务。 */
  singleWakeSessions: SingleWakeSessions;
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
  fetchQuotas: (force?: boolean) => Promise<void>;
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

export interface AccountStoreRuntime {
  epoch: number;
  accountsGuard: LatestRequestGuard;
  customTagsGuard: LatestRequestGuard;
  suppressedHostSyncGuard: LatestRequestGuard;
  accountListVersionGuard: LatestRequestGuard;
  refreshStatesGuard: LatestRequestGuard;
  quotaReadTask: Promise<void> | null;
  refreshAllTask: Promise<Record<string, QuotaRefreshResult>> | null;
  refreshAllProbe: boolean;
  singleTasks: Map<string, Promise<QuotaRefreshResult>>;
  availabilityTasks: Map<string, Promise<AccountAvailabilityCheckResult>>;
  batchTasks: Map<string, Promise<QuotaRefreshResult>>;
}

export function createAccountStoreRuntime(): AccountStoreRuntime {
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

export function computeRefreshingIds(
  singleKeys: Iterable<string>,
  checkingKeys: Iterable<string>,
  batchBaselineAttemptAt: Record<string, number>,
): Set<string> {
  return new Set([...singleKeys, ...checkingKeys, ...Object.keys(batchBaselineAttemptAt)]);
}

export function batchRefreshIndicators(state: AccountState, baseline: Record<string, number>) {
  return {
    _batchBaselineAttemptAt: baseline,
    refreshingAccountIds: computeRefreshingIds(
      state.singleRefreshingAccountIds,
      state.checkingAvailabilityAccountIds,
      baseline,
    ),
  };
}

export function initialRefreshIndicators() {
  return {
    _batchBaselineAttemptAt: {},
    isRefreshingAll: false,
    refreshingAccountIds: new Set<string>(),
    singleRefreshingAccountIds: new Set<string>(),
    checkingAvailabilityAccountIds: new Set<string>(),
  };
}

export function resetAccountStoreRuntime(runtime: AccountStoreRuntime) {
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
}
