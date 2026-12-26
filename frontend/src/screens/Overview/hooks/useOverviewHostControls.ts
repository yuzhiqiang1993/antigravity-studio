import { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import { createLatestRequestGuard } from '../../../utils/latestRequestGuard';
import { formatErrorMessage } from '../../../utils/errorMessage';
import { StudioApi } from '../../../ipc/bindings';
import { useOverviewStore } from '../../../stores/useOverviewStore';
import { useUpstreamHealthStore } from '../../../stores/useUpstreamHealthStore';
import { useModelStore } from '../../../stores/useModelStore';
import { notify } from '../../../stores/useNotificationStore';
import type { HostDetailedStatus } from '../../../types';
import type { HostLaunchPreflightResult, HostProxyToggleResult } from '../../../types/ipc';
import { HOST_DISPLAY_NAME, normalizeHostKey, type HostKey } from '../../../domain/topology/types';
import { indexHostsByKey, SORTED_HOST_KEYS } from '../../../domain/topology/hostTraffic';
import type { TranslationContext } from '../../../i18n/types';
import type { HostRestartGuideMode } from '../components/HostRestartGuideDialog';

interface HostLaunchPreflightPrompt {
  hostKey: HostKey;
  hostTitle: string;
  action: string;
  result: HostLaunchPreflightResult;
}

interface HostRestartGuidePrompt {
  hostKey: HostKey;
  hostTitle: string;
  mode: HostRestartGuideMode;
}

export function useHostDetection(hosts: HostDetailedStatus[], onRefresh: () => void, t: TranslationContext['t']) {
  const [refreshingHost, setRefreshingHost] = useState<string | null>(null);
  const [refreshRequests] = useState(createLatestRequestGuard);
  const refreshingTimerRef = useRef<ReturnType<typeof setTimeout> | null>(null);
  const hostMap = useMemo(() => indexHostsByKey(hosts), [hosts]);

  const clearRefreshTimer = useCallback(() => {
    if (refreshingTimerRef.current !== null) {
      clearTimeout(refreshingTimerRef.current);
      refreshingTimerRef.current = null;
    }
  }, []);

  useEffect(() => {
    if (!useOverviewStore.getState().hostsLoaded) {
      useOverviewStore.getState().fetchHosts().catch(() => {});
    }
    return () => {
      refreshRequests.invalidate();
      clearRefreshTimer();
    };
  }, [refreshRequests, clearRefreshTimer]);

  const hasUninstalledHosts = SORTED_HOST_KEYS.some((key) => !hostMap[key]?.is_installed);

  useEffect(() => {
    if (!hasUninstalledHosts) return;
    const timer = setInterval(() => {
      if (typeof document !== 'undefined' && document.visibilityState !== 'visible') {
        return;
      }
      // 复用后端 HostWatcher 缓存，避免每轮强制清空 CLI 版本缓存并重跑外部子进程
      useOverviewStore.getState().fetchHosts(false).catch(() => {});
    }, 15000);
    return () => clearInterval(timer);
  }, [hasUninstalledHosts]);

  const externalEndpoints = useMemo(() => {
    const endpoints = new Set<string>();
    for (const host of hosts) {
      if (host.external_endpoint) endpoints.add(host.external_endpoint);
    }
    return [...endpoints];
  }, [hosts]);

  const detectionCallbacksRef = useRef({ onRefresh, t });
  detectionCallbacksRef.current = { onRefresh, t };
  const handleRefreshHost = useCallback(async (hostKey: HostKey) => {
    const request = refreshRequests.next();
    clearRefreshTimer();
    setRefreshingHost(hostKey);
    try {
      const error = await useOverviewStore.getState().fetchHosts(true);
      if (!refreshRequests.isCurrent(request)) return;
      if (error !== null) {
        notify.error(detectionCallbacksRef.current.t('hostStatusCheckFailed', { error }));
        return;
      }
      await useOverviewStore.getState().checkHostVersions(true);
      if (refreshRequests.isCurrent(request)) detectionCallbacksRef.current.onRefresh();
    } catch (error) {
      if (refreshRequests.isCurrent(request)) {
        const { t } = detectionCallbacksRef.current;
        notify.error(t('hostStatusCheckFailed', { error: formatErrorMessage(error, t('commonUnknownError')) }));
      }
    } finally {
      if (refreshRequests.isCurrent(request)) {
        refreshingTimerRef.current = setTimeout(() => {
          refreshingTimerRef.current = null;
          setRefreshingHost(null);
        }, 600);
      }
    }
  }, [refreshRequests, clearRefreshTimer]);
  return { hostMap, externalEndpoints, refreshingHost, handleRefreshHost };
}

type HostProcessRunner = (
  hostKey: HostKey,
  action: string,
  warning?: string,
) => Promise<void>;

async function checkHostLaunch(hostKey: HostKey, action: string): Promise<HostLaunchPreflightPrompt | null> {
  const result = await StudioApi.prepareHostLaunch(hostKey);
  void useUpstreamHealthStore.getState().fetchStatus().catch(() => {});
  if (result.status === 'failed' || result.status === 'warning') {
    return { hostKey, hostTitle: HOST_DISPLAY_NAME[hostKey], action, result };
  }
  if (result.status === 'ok' && !result.reused_recent_sync) {
    void useModelStore.getState().fetchOfficialCatalog().catch(() => {});
  }
  return null;
}

function notifyHostActionError(t: TranslationContext['t'], hostKey: HostKey, error: unknown) {
  notify.error(t('hostActionFailed', {
    host: HOST_DISPLAY_NAME[hostKey],
    error: formatErrorMessage(error, t('commonUnknownError')),
  }));
}

async function clearAndRefreshLocalApiKey(hostKey: HostKey, { t }: Pick<TranslationContext, 't'>) {
  const hostName = HOST_DISPLAY_NAME[hostKey];
  try {
    await StudioApi.clearHostLocalGeminiApiKey(hostKey);
  } catch (err) {
    notify.error(t('hostLocalApiKeyClearFailedNotice', { error: formatErrorMessage(err, t('commonUnknownError')) }));
    await useOverviewStore.getState().fetchHosts(true);
    return false;
  }
  const error = await useOverviewStore.getState().fetchHosts(true);
  const host = useOverviewStore.getState().hosts.find((item) => normalizeHostKey(item.type) === hostKey);
  if (error !== null || !host) {
    notify.warning(t('hostLocalApiKeyClearedRefreshFailed', { hostName, error: error ?? t('commonUnknownError') }));
    return false;
  }
  if (host.local_gemini_api_key_active) {
    notify.warning(t('hostLaunchPreflightHeadlineLocalKey'));
    return false;
  }
  notify.success(t(host.is_running ? 'hostLocalApiKeyClearedRestartNotice' : 'hostLocalApiKeyClearedNotice', { hostName }));
  return true;
}

function useHostLaunchPreflightActions(
  i18nRef: React.MutableRefObject<Pick<TranslationContext, 's' | 't'>>,
  hostOperationInFlight: React.MutableRefObject<boolean>,
  setOperatingHost: React.Dispatch<React.SetStateAction<string | null>>,
  runHostProcessControl: HostProcessRunner,
) {
  const [preflightPrompt, setPreflightPrompt] = useState<HostLaunchPreflightPrompt | null>(null);
  const [pending, setPending] = useState<'retry' | 'clear' | null>(null);

  async function runPreflightAction(choice: 'retry' | 'clear' | 'clearAndLaunch' | 'force') {
    if (!preflightPrompt || pending || hostOperationInFlight.current) return;
    const { hostKey, hostTitle, action, result } = preflightPrompt;
    hostOperationInFlight.current = true;
    setOperatingHost(hostKey);
    try {
      if (choice === 'force') {
        setPreflightPrompt(null);
        const keptOnlyLocalKey = result.status === 'warning' && result.local_gemini_api_key_active;
        const warning = i18nRef.current.t(keptOnlyLocalKey
          ? 'hostLaunchPreflightKeptLocalKeyNotice'
          : 'hostLaunchPreflightForceLaunchedNotice', { hostName: hostTitle });
        await runHostProcessControl(hostKey, action, warning);
        return;
      }

      const clearKey = choice === 'clear' || choice === 'clearAndLaunch';
      setPending(clearKey ? 'clear' : 'retry');
      if (clearKey && !await clearAndRefreshLocalApiKey(hostKey, i18nRef.current)) return;
      const next = await checkHostLaunch(hostKey, action);
      setPreflightPrompt(next);
      if (next) {
        if (choice === 'retry' && next.result.status === 'failed') {
          notify.warning(i18nRef.current.s.upstreamHealthStillIssueNotice);
        }
        return;
      }
      if (choice !== 'clear') await runHostProcessControl(hostKey, action);
    } catch (err) {
      notifyHostActionError(i18nRef.current.t, hostKey, err);
    } finally {
      setPending(null);
      hostOperationInFlight.current = false;
      setOperatingHost(null);
    }
  }

  return {
    preflightPrompt,
    setPreflightPrompt,
    isRetryingPreflight: pending === 'retry',
    isClearingLocalApiKey: pending === 'clear',
    handleRetryPreflightAndLaunch: () => runPreflightAction('retry'),
    handleClearPreflightLocalApiKey: (launch: boolean) => runPreflightAction(launch ? 'clearAndLaunch' : 'clear'),
    handleForceLaunchFromPreflight: () => runPreflightAction('force'),
    dismissPreflightPrompt: () => {
      if (!pending && !hostOperationInFlight.current) setPreflightPrompt(null);
    },
  };
}

function confirmHostControlAction(
  hostKey: HostKey,
  action: string,
  { s, t }: Pick<TranslationContext, 's' | 't'>,
  execute: (hostKey: HostKey, action: string) => Promise<void>,
) {
  const stop = action === 'terminate' || action === 'stop';
  if (!stop && action !== 'restart') {
    void execute(hostKey, action);
    return;
  }
  const hostName = HOST_DISPLAY_NAME[hostKey];
  notify.confirm({
    title: t(stop ? 'hostKillConfirmTitle' : 'hostRestartConfirmTitle', { hostName }),
    message: t(stop ? 'hostKillConfirmMessage' : 'hostRestartConfirmMessage', { hostName }),
    confirmLabel: stop ? s.hostKill : s.hostRestart,
    cancelLabel: s.commonCancel,
    isDestructive: stop,
    onConfirm: () => execute(hostKey, action),
  });
}

function confirmClearLocalApiKeyAction(
  hostKey: HostKey,
  hostOperationInFlight: React.MutableRefObject<boolean>,
  setOperatingHost: React.Dispatch<React.SetStateAction<string | null>>,
  i18nRef: React.MutableRefObject<Pick<TranslationContext, 's' | 't'>>,
) {
  const { s, t } = i18nRef.current;
  notify.confirm({
    title: s.hostLocalApiKeyConfirmTitle,
    message: t('hostLocalApiKeyConfirmMessage', { hostName: HOST_DISPLAY_NAME[hostKey] }),
    confirmLabel: s.hostLocalApiKeyClearBtn,
    cancelLabel: s.commonCancel,
    isDestructive: true,
    onConfirm: async () => {
      if (hostOperationInFlight.current) return;
      hostOperationInFlight.current = true;
      setOperatingHost(hostKey);
      try {
        await clearAndRefreshLocalApiKey(hostKey, i18nRef.current);
      } finally {
        hostOperationInFlight.current = false;
        setOperatingHost(null);
      }
    },
  });
}

function notifyHostToggleResult(
  hostKey: HostKey,
  targetEnabled: boolean,
  result: HostProxyToggleResult | null,
  cur: Pick<TranslationContext, 's' | 't'>,
  onOpenRestartGuide: (prompt: HostRestartGuidePrompt) => void,
) {
  const hostTitle = HOST_DISPLAY_NAME[hostKey];
  const effect = result?.effect;
  const canRestart = Boolean(result?.can_one_click_restart);
  if (effect === 'restart_required' && canRestart) {
    onOpenRestartGuide({
      hostKey,
      hostTitle,
      mode: targetEnabled ? 'connect_required' : 'disconnect_recommended',
    });
    return;
  }
  if (effect === 'hot_managed' || (effect === 'hot_rpc' && targetEnabled)) {
    if (canRestart) {
      onOpenRestartGuide({ hostKey, hostTitle, mode: 'connect_recommended' });
      return;
    }
    notify.success(cur.t('hostToggleHotConnectedNotice', { host: hostTitle }));
    return;
  }
  if (effect === 'hot_passthrough' || (effect === 'hot_rpc' && !targetEnabled)) {
    if (canRestart) {
      onOpenRestartGuide({ hostKey, hostTitle, mode: 'disconnect_recommended' });
      return;
    }
    notify.success(cur.t('hostToggleHotPassthroughNotice', { host: hostTitle }));
    return;
  }
  if (!targetEnabled && hostKey === 'cli' && effect === 'restart_required') {
    notify.success(cur.s.hostToggleCliRestoreNotice);
    return;
  }
  if (effect === 'configured_offline') {
    notify.success(
      hostKey === 'cli'
        ? cur.s.hostToggleCliConfiguredNotice
        : cur.t('hostToggleOfflineConfiguredNotice', { host: hostTitle }),
    );
    return;
  }
  notify.success(
    cur.t(
      targetEnabled ? 'overviewProxyTakeoverSuccess' : 'overviewProxyDirectSuccess',
      { host: hostTitle },
    ),
  );
}

function useHostRestartGuide(
  hostOperationInFlight: React.MutableRefObject<boolean>,
  executeControlHost: (hostKey: HostKey, action: string, skipPreflight?: boolean) => Promise<void>,
) {
  const [restartGuidePrompt, setRestartGuidePrompt] = useState<HostRestartGuidePrompt | null>(null);
  const [isRestartingFromGuide, setIsRestartingFromGuide] = useState(false);

  const handleRestartFromGuide = useCallback(async () => {
    if (!restartGuidePrompt || isRestartingFromGuide || hostOperationInFlight.current) return;
    const { hostKey, mode } = restartGuidePrompt;
    setIsRestartingFromGuide(true);
    try {
      await executeControlHost(hostKey, 'restart', mode === 'disconnect_recommended');
    } finally {
      setIsRestartingFromGuide(false);
      setRestartGuidePrompt(null);
    }
  }, [restartGuidePrompt, isRestartingFromGuide, hostOperationInFlight, executeControlHost]);

  const dismissRestartGuide = useCallback(() => {
    if (!isRestartingFromGuide) setRestartGuidePrompt(null);
  }, [isRestartingFromGuide]);

  return { restartGuidePrompt, setRestartGuidePrompt, isRestartingFromGuide, handleRestartFromGuide, dismissRestartGuide };
}

export function useHostOperations({ s, t }: TranslationContext) {
  const [operatingHost, setOperatingHost] = useState<string | null>(null);
  const hostOperationInFlight = useRef(false);
  const i18nRef = useRef({ s, t });
  i18nRef.current = { s, t };

  const runHostProcessControl = useCallback<HostProcessRunner>(async (hostKey, action, warning) => {
    const res = await StudioApi.controlHostProcess(hostKey, action);
    const { t } = i18nRef.current;
    if (!res.success) {
      notifyHostActionError(t, hostKey, res.message);
    } else if (warning) {
      notify.warning(warning);
    } else {
      const key = action === 'restart'
        ? 'hostRestartSuccess'
        : action === 'terminate' || action === 'stop' ? 'hostStopSuccess' : 'hostLaunchSuccess';
      notify.success(t(key, { hostName: HOST_DISPLAY_NAME[hostKey] }));
    }
    await useOverviewStore.getState().fetchHosts();
  }, []);

  const preflight = useHostLaunchPreflightActions(
    i18nRef,
    hostOperationInFlight,
    setOperatingHost,
    runHostProcessControl,
  );
  const { setPreflightPrompt } = preflight;

  const executeControlHost = useCallback(async (hostKey: HostKey, action: string, skipPreflight = false) => {
    if (hostOperationInFlight.current) return;
    hostOperationInFlight.current = true;
    setOperatingHost(hostKey);
    try {
      const launch = action === 'start' || action === 'launch' || action === 'restart';
      if (launch && !skipPreflight) {
        const prompt = await checkHostLaunch(hostKey, action);
        if (prompt) {
          setPreflightPrompt(prompt);
          return;
        }
      }
      await runHostProcessControl(hostKey, action);
    } catch (err) {
      notifyHostActionError(i18nRef.current.t, hostKey, err);
    } finally {
      hostOperationInFlight.current = false;
      setOperatingHost(null);
    }
  }, [runHostProcessControl, setPreflightPrompt]);

  const restartGuide = useHostRestartGuide(hostOperationInFlight, executeControlHost);
  const { setRestartGuidePrompt } = restartGuide;

  const handleToggleProxy = useCallback(async (hostKey: HostKey, currentActive: boolean) => {
    if (hostOperationInFlight.current) return;
    hostOperationInFlight.current = true;
    setOperatingHost(hostKey);
    const targetEnabled = !currentActive;
    try {
      const result = await useOverviewStore.getState().toggleHostProxy(hostKey, targetEnabled);
      notifyHostToggleResult(hostKey, targetEnabled, result, i18nRef.current, setRestartGuidePrompt);
    } catch (err) {
      const cur = i18nRef.current;
      notify.error(cur.t('overviewProxyToggleFailed', { error: formatErrorMessage(err, cur.s.commonUnknownError) }));
    } finally {
      hostOperationInFlight.current = false;
      setOperatingHost(null);
    }
  }, [setRestartGuidePrompt]);

  const handleControlHost = useCallback((hostKey: HostKey, action: string) => {
    if (hostOperationInFlight.current) return;
    confirmHostControlAction(hostKey, action, i18nRef.current, executeControlHost);
  }, [executeControlHost]);

  const handleClearLocalApiKey = useCallback((hostKey: HostKey) => {
    if (hostOperationInFlight.current) return;
    confirmClearLocalApiKeyAction(hostKey, hostOperationInFlight, setOperatingHost, i18nRef);
  }, []);

  return { operatingHost, handleToggleProxy, handleControlHost, handleClearLocalApiKey, ...restartGuide, ...preflight };
}
