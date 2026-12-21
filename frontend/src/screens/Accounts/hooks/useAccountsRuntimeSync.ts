import { useCallback, useEffect, useMemo, useState } from 'react';
import type { AccountInfo, ActiveSessionTrack, HostDetailedStatus, RelayServingAssignment } from '../../../types';
import {
  StudioApi,
  type AccountWakeProgress as BackendWakeProgress,
  type ClaudeScreeningProgress,
} from '../../../ipc/bindings';
import { StudioEvents } from '../../../ipc/events';
import { createLatestRequestGuard } from '../../../utils/latestRequestGuard';
import { useAccountStore } from '../../../stores/useAccountStore';
import { useConfigStore } from '../../../stores/useConfigStore';
import { useInFlightSessionStore, type InFlightSessionState } from '../../../stores/useInFlightSessionStore';
import { useOverviewStore } from '../../../stores/useOverviewStore';
import {
  accountSessionSignature,
  resolveAccountHostEmails,
  resolveUnimportedHostEmail,
} from '../../../domain/quota/accountActivity';

export function useAccountsRuntimeSync(props: UseAccountsRuntimeSyncOptions) {
  const { accounts, quotaAutoRefreshEnabled, quotaBackgroundAutoRefreshEnabled,
    quotaActiveIntervalSeconds, quotaBackgroundIntervalSeconds, suppressedHostSyncEmails } = props;
  const relayEnabled = useConfigStore((state) => state.config?.account_pool_relay_config?.enabled);
  const relayThreshold = useConfigStore((state) => state.config?.account_pool_relay_config?.candidate_min_percent);

  useEffect(() => {
    // Only reads backend scheduling state; never starts an upstream quota fetch.
    void useAccountStore.getState().fetchQuotaRefreshStates();
  }, [
    accounts,
    quotaAutoRefreshEnabled,
    quotaBackgroundAutoRefreshEnabled,
    relayEnabled,
    relayThreshold,
    quotaActiveIntervalSeconds,
    quotaBackgroundIntervalSeconds,
  ]);

  const [selectSessions] = useState(createAccountSessionSelector);
  const activeSessions = useInFlightSessionStore(selectSessions);

  const hostActiveEmails = useOverviewStore((state) => state.hostActiveEmails);
  const refreshHostActiveEmails = useCallback(async () => {
    await useOverviewStore.getState().fetchHostActiveEmails();
  }, []);
  const resolvedHostEmails = useMemo(
    () => resolveAccountHostEmails(hostActiveEmails, props.hosts),
    [hostActiveEmails, props.hosts]
  );

  const [claudeScreeningProgress, setClaudeScreeningProgress] = useState<ClaudeScreeningProgress | null>(null);
  const [accountWakeProgress, setAccountWakeProgress] = useState<BackendWakeProgress | null>(null);
  const [activeRelayAssignments, setActiveRelayAssignments] = useState<RelayServingAssignment[]>([]);

  const [servingReads] = useState(createLatestRequestGuard);
  const refreshServingState = useCallback(async () => {
    const request = servingReads.next();
    try {
      const assignments = await StudioApi.getActiveRelayAssignments();
      if (servingReads.isCurrent(request)) setActiveRelayAssignments(assignments || []);
    } catch (err) {
      console.warn('[AccountsScreen] refreshServingState error:', err);
    }
  }, [servingReads]);

  // 配置与在途会话由 App 全局订阅统一写入共享 Store；本页仅同步宿主活跃邮箱、服务分配与后台任务进度。
  useEffect(() => {
    let disposed = false;
    refreshServingState();
    const unlistenServing = StudioEvents.onAccountPoolServingChanged(() => {
      if (disposed) return;
      void refreshServingState();
    });

    const refreshHostsAndSessions = async () => {
      if (disposed) return;
      void useOverviewStore.getState().fetchOverviewData();
      if (!disposed) await refreshHostActiveEmails().catch(() => { });
    };

    StudioApi.syncHostAccounts()
      .then(() => refreshHostsAndSessions())
      .catch(() => refreshHostsAndSessions());

    const { readProgress, unsubscribe } = bindAccountProgress(setClaudeScreeningProgress, setAccountWakeProgress);
    readProgress();

    const unlistenResume = onAccountsResume(() => {
      void refreshServingState();
      void refreshHostActiveEmails().catch(() => {});
      readProgress();
    });

    return () => {
      disposed = true;
      servingReads.invalidate();
      unlistenResume();
      if (typeof unlistenServing === 'function') unlistenServing();
      unsubscribe();
    };
  }, [servingReads, refreshServingState, refreshHostActiveEmails]);

  const unimportedHostEmail = useMemo(
    () => resolveUnimportedHostEmail(resolvedHostEmails, accounts, suppressedHostSyncEmails),
    [resolvedHostEmails, accounts, suppressedHostSyncEmails]
  );

  return {
    activeSessions,
    resolvedHostEmails,
    refreshHostActiveEmails,
    claudeScreeningProgress,
    accountWakeProgress,
    activeRelayAssignments,
    refreshServingState,
    unimportedHostEmail,
  };
}

function bindAccountProgress(
  setClaudeScreeningProgress: (progress: ClaudeScreeningProgress) => void,
  setAccountWakeProgress: (progress: BackendWakeProgress) => void,
) {
  let disposed = false;
  // 筛查与唤醒互不覆盖。实时进度到达后，丢弃该任务更早发出的挂载或恢复快照。
  const screeningReads = createLatestRequestGuard();
  const wakeReads = createLatestRequestGuard();
  const unlistenScreening = StudioEvents.onClaudeScreeningProgress((progress) => {
    if (disposed || !progress) return;
    screeningReads.invalidate();
    setClaudeScreeningProgress(progress);
  });
  const unlistenWake = StudioEvents.onAccountWakeProgress((progress) => {
    if (disposed || !progress) return;
    wakeReads.invalidate();
    setAccountWakeProgress(progress);
  });
  const readProgress = () => {
    const screening = screeningReads.next();
    const wake = wakeReads.next();
    StudioApi.getClaudeScreeningProgress().then((progress) => {
      if (!disposed && progress && screeningReads.isCurrent(screening)) setClaudeScreeningProgress(progress);
    }).catch(() => {});
    StudioApi.getAccountWakeProgress().then((progress) => {
      if (!disposed && progress && wakeReads.isCurrent(wake)) setAccountWakeProgress(progress);
    }).catch(() => {});
  };

  return {
    readProgress,
    unsubscribe() {
      disposed = true;
      if (typeof unlistenScreening === 'function') unlistenScreening();
      if (typeof unlistenWake === 'function') unlistenWake();
    },
  };
}

type UseAccountsRuntimeSyncOptions = {
  accounts: AccountInfo[];
  hosts: HostDetailedStatus[];
  suppressedHostSyncEmails: string[];
  quotaAutoRefreshEnabled: boolean;
  quotaBackgroundAutoRefreshEnabled: boolean;
  quotaActiveIntervalSeconds: number;
  quotaBackgroundIntervalSeconds: number;
};

// 账号页只关心归属与活跃状态。按挂载实例缓存上一批签名，忽略拓扑事件和纯进度更新。
function createAccountSessionSelector() {
  let lastInput: ActiveSessionTrack[] | undefined;
  let selected: Readonly<ActiveSessionTrack>[] = [];
  let signatures: string[] = [];
  return ({ activeSessions }: InFlightSessionState) => {
    if (lastInput === activeSessions) return selected;
    const next = activeSessions.map(accountSessionSignature);
    if (!lastInput || next.length !== signatures.length || next.some((key, i) => key !== signatures[i])) {
      selected = activeSessions;
      signatures = next;
    }
    lastInput = activeSessions;
    return selected;
  };
}

function onAccountsResume(resume: () => void) {
  if (typeof document === 'undefined') return () => {};
  let wasHidden = document.visibilityState === 'hidden';
  const handleVisibilityChange = () => {
    if (document.visibilityState === 'hidden') {
      wasHidden = true;
    } else if (document.visibilityState === 'visible' && wasHidden) {
      wasHidden = false;
      resume();
    }
  };
  document.addEventListener('visibilitychange', handleVisibilityChange);
  return () => document.removeEventListener('visibilitychange', handleVisibilityChange);
}
