import { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import type { AccountInfo, ActiveSessionTrack, HostDetailedStatus, RelayServingAssignment } from '../../../types';
import {
  StudioApi,
  type AccountWakeProgress as BackendWakeProgress,
  type ClaudeScreeningProgress,
} from '../../../ipc/bindings';
import { StudioEvents } from '../../../ipc/events';
import { useAccountStore } from '../../../stores/useAccountStore';
import { useInFlightSessionStore } from '../../../stores/useInFlightSessionStore';
import { useOverviewStore } from '../../../stores/useOverviewStore';
import {
  accountSessionSignature,
  resolveAccountHostEmails,
  resolveUnimportedHostEmail,
} from '../../../domain/quota/accountActivity';

export function useAccountsRuntimeSync(props: UseAccountsRuntimeSyncOptions) {
  const { accounts, quotaAutoRefreshEnabled, quotaActiveIntervalSeconds, quotaBackgroundIntervalSeconds,
    suppressedHostSyncEmails } = props;

  useEffect(() => {
    // Only reads backend scheduling state; never starts an upstream quota fetch.
    void useAccountStore.getState().fetchQuotaRefreshStates();
  }, [
    accounts,
    quotaAutoRefreshEnabled,
    quotaActiveIntervalSeconds,
    quotaBackgroundIntervalSeconds,
  ]);

  const activeSessionSnapshotState = useActiveSessionSnapshot();
  const { activeSessions } = activeSessionSnapshotState;

  const hostEmailSnapshotState = useHostEmailSnapshot(props);
  const { refreshHostActiveEmails, hostEmailSnapshotVersion, setHostActiveEmails, resolvedHostEmails } = hostEmailSnapshotState;

  const [claudeScreeningProgress, setClaudeScreeningProgress] = useState<ClaudeScreeningProgress | null>(null);
  const [accountWakeProgress, setAccountWakeProgress] = useState<BackendWakeProgress | null>(null);
  const [activeRelayAssignments, setActiveRelayAssignments] = useState<RelayServingAssignment[]>([]);

  const refreshServingState = useCallback(async () => {
    try {
      const assignments = await StudioApi.getActiveRelayAssignments();
      setActiveRelayAssignments(assignments || []);
    } catch (err) {
      console.warn('[AccountsScreen] refreshServingState error:', err);
    }
  }, []);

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

    const unlistenHosts = StudioEvents.onHostStatusChanged(() => {
      if (disposed) return;
      void refreshHostActiveEmails().catch(() => { });
    });
    const unlistenActiveEmails = StudioEvents.onHostActiveEmailsChanged((emails) => {
      if (disposed) return;
      ++hostEmailSnapshotVersion.current;
      setHostActiveEmails(emails);
    });

    const unlistenScreening = StudioEvents.onClaudeScreeningProgress((p: ClaudeScreeningProgress) => {
      if (!disposed && p) setClaudeScreeningProgress(p);
    });
    const unlistenWake = StudioEvents.onAccountWakeProgress((p) => {
      if (!disposed && p) setAccountWakeProgress(p);
    });
    // 挂载时拉取一次当前筛查与唤醒状态
    StudioApi.getClaudeScreeningProgress().then((p) => {
      if (!disposed && p) setClaudeScreeningProgress(p);
    }).catch(() => { });
    StudioApi.getAccountWakeProgress().then((p) => {
      if (!disposed && p) setAccountWakeProgress(p);
    }).catch(() => { });

    return () => {
      disposed = true;
      ++hostEmailSnapshotVersion.current;
      if (typeof unlistenServing === 'function') unlistenServing();
      if (typeof unlistenHosts === 'function') unlistenHosts();
      if (typeof unlistenActiveEmails === 'function') unlistenActiveEmails();
      if (typeof unlistenScreening === 'function') unlistenScreening();
      if (typeof unlistenWake === 'function') unlistenWake();
    };
  }, []);

  useAccountsVisibilityResume({
    refreshServingState,
    refreshHostActiveEmails,
    setClaudeScreeningProgress,
    setAccountWakeProgress,
  });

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

type UseAccountsRuntimeSyncOptions = {
  accounts: AccountInfo[];
  hosts: HostDetailedStatus[];
  suppressedHostSyncEmails: string[];
  quotaAutoRefreshEnabled: boolean;
  quotaActiveIntervalSeconds: number;
  quotaBackgroundIntervalSeconds: number;
};

function useActiveSessionSnapshot(

) {
  const [activeSessions, setActiveSessions] = useState<Readonly<ActiveSessionTrack>[]>(() =>
    useInFlightSessionStore.getState().activeSessions
  );

  useEffect(() => {
    const syncSessions = (sessions: Readonly<ActiveSessionTrack>[]) => {
      setActiveSessions((prev) => {
        if (prev.length !== sessions.length) return sessions;
        for (let i = 0; i < sessions.length; i++) {
          const a = prev[i];
          const b = sessions[i];
          if (!a || !b || accountSessionSignature(a) !== accountSessionSignature(b)) {
            return sessions;
          }
        }
        return prev;
      });
    };
    syncSessions(useInFlightSessionStore.getState().activeSessions);
    return useInFlightSessionStore.subscribe((state) => syncSessions(state.activeSessions));
  }, []);
  return { activeSessions };
}

function useAccountsVisibilityResume(options: {
  refreshServingState: () => Promise<void>;
  refreshHostActiveEmails: () => Promise<void>;
  setClaudeScreeningProgress: (progress: ClaudeScreeningProgress) => void;
  setAccountWakeProgress: (progress: BackendWakeProgress) => void;
}) {
  const { refreshServingState, refreshHostActiveEmails, setClaudeScreeningProgress, setAccountWakeProgress } = options;

  useEffect(() => {
    if (typeof document === 'undefined') return undefined;
    let disposed = false;
    let wasHidden = document.visibilityState === 'hidden';
    const handleVisibilityChange = () => {
      if (document.visibilityState === 'hidden') {
        wasHidden = true;
        return;
      }
      if (document.visibilityState === 'visible' && wasHidden) {
        wasHidden = false;
        void refreshServingState();
        void refreshHostActiveEmails().catch(() => { });
        StudioApi.getClaudeScreeningProgress().then((p) => {
          if (!disposed && p) setClaudeScreeningProgress(p);
        }).catch(() => { });
        StudioApi.getAccountWakeProgress().then((p) => {
          if (!disposed && p) setAccountWakeProgress(p);
        }).catch(() => { });
      }
    };
    document.addEventListener('visibilitychange', handleVisibilityChange);
    return () => {
      disposed = true;
      document.removeEventListener('visibilitychange', handleVisibilityChange);
    };
  }, [refreshServingState, refreshHostActiveEmails, setClaudeScreeningProgress, setAccountWakeProgress]);
}

function useHostEmailSnapshot(
  { hosts }: UseAccountsRuntimeSyncOptions
) {
  const [hostActiveEmails, setHostActiveEmails] = useState<Record<string, string>>({});
  const resolvedHostEmails = useMemo(
    () => resolveAccountHostEmails(hostActiveEmails, hosts),
    [hostActiveEmails, hosts]
  );
  const hostEmailSnapshotVersion = useRef(0);
  const refreshHostActiveEmails = useCallback(async () => {
    const version = ++hostEmailSnapshotVersion.current;
    const emails = await StudioApi.getHostActiveEmails();
    if (version === hostEmailSnapshotVersion.current) setHostActiveEmails(emails);
  }, []);
  return { refreshHostActiveEmails, hostEmailSnapshotVersion, setHostActiveEmails, resolvedHostEmails };
}
