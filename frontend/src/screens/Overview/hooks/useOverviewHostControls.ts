import { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import { readErrorMessage } from '../../../utils/errorMessage';
import { StudioApi } from '../../../ipc/bindings';
import { useOverviewStore } from '../../../stores/useOverviewStore';
import { useUpstreamHealthStore } from '../../../stores/useUpstreamHealthStore';
import { useModelStore } from '../../../stores/useModelStore';
import { notify } from '../../../stores/useNotificationStore';
import type { HostDetailedStatus } from '../../../types';
import type { HostLaunchPreflightResult, HostProxyToggleResult } from '../../../types/ipc';
import { HOST_DISPLAY_NAME, normalizeHostKey, type HostKey } from '../../../domain/topology/types';
import type { TranslationContext } from '../../../i18n/types';
import type { HostRestartGuideMode } from '../components/HostRestartGuideDialog';

export interface HostLaunchPreflightPrompt {
  hostKey: HostKey;
  hostTitle: string;
  action: string;
  result: HostLaunchPreflightResult;
}

export interface HostRestartGuidePrompt {
  hostKey: HostKey;
  hostTitle: string;
  mode: HostRestartGuideMode;
}

export function useHostDetection(hosts: HostDetailedStatus[], onRefresh: () => void, s: TranslationContext['s']) {
  const [refreshingHost, setRefreshingHost] = useState<string | null>(null);
  const refreshingTimerRef = useRef<ReturnType<typeof setTimeout> | null>(null);
  // 宿主映射表
  const hostMap = useMemo(() => {
    const map: Record<string, HostDetailedStatus | undefined> = {};
    hosts.forEach((h) => {
      const key = normalizeHostKey(h.type);
      if (key) map[key] = h;
    });
    return map;
  }, [hosts]);

  // 挂载及切入概览页时即时同步宿主探测状态，并在卸载时清理微延时定时器
  useEffect(() => {
    if (!useOverviewStore.getState().hostsLoaded) {
      useOverviewStore.getState().fetchHosts().catch(() => {});
    }
    return () => {
      if (refreshingTimerRef.current !== null) {
        clearTimeout(refreshingTimerRef.current);
        refreshingTimerRef.current = null;
      }
    };
  }, []);

  // 当存在尚未安装的宿主时，设置 8 秒温和后台探测轮询，一旦全部安装完成立即自动停止
  const hasUninstalledHosts = useMemo(() => {
    return (
      !hostMap['app']?.is_installed ||
      !hostMap['extension']?.is_installed ||
      !hostMap['cli']?.is_installed ||
      !hostMap['ide']?.is_installed
    );
  }, [hostMap]);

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

  // 提取系统残留外部端点
  const externalEndpoints = useMemo(() => {
    const list: string[] = [];
    hosts.forEach((h) => {
      if (h.external_endpoint && !list.includes(h.external_endpoint)) {
        list.push(h.external_endpoint);
      }
    });
    return list;
  }, [hosts]);
  const detectionCallbacksRef = useRef({ onRefresh, s });
  detectionCallbacksRef.current = { onRefresh, s };
  const handleRefreshHost = useCallback(async (hostKey: HostKey) => {
    setRefreshingHost(hostKey);
    try {
      const error = await useOverviewStore.getState().fetchHosts(true);
      if (error !== null) {
        notify.error(detectionCallbacksRef.current.s.hostStatusCheckFailed.replace('$error', () => error));
      } else {
        await useOverviewStore.getState().checkHostVersions(true);
        detectionCallbacksRef.current.onRefresh();
      }
    } catch (error) {
      notify.error(detectionCallbacksRef.current.s.hostStatusCheckFailed.replace('$error', () =>
        error instanceof Error ? error.message : String(error)));
    } finally {
      if (refreshingTimerRef.current !== null) {
        clearTimeout(refreshingTimerRef.current);
      }
      refreshingTimerRef.current = setTimeout(() => {
        refreshingTimerRef.current = null;
        setRefreshingHost(null);
      }, 600);
    }
  }, []);
  return { hostMap, externalEndpoints, refreshingHost, handleRefreshHost };
}

type HostProcessRunner = (
  hostKey: HostKey,
  action: string,
  noticeOverride?: { kind: 'success' | 'warning'; message: string },
) => Promise<void>;

async function clearAndRefreshLocalApiKey(hostKey: HostKey, { t }: Pick<TranslationContext, 't'>) {
  const hostName = HOST_DISPLAY_NAME[hostKey];
  try {
    await StudioApi.clearHostLocalGeminiApiKey(hostKey);
  } catch (err) {
    notify.error(t('hostLocalApiKeyClearFailedNotice', { error: readErrorMessage(err) || t('commonUnknownError') }));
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
  const [isRetryingPreflight, setIsRetryingPreflight] = useState(false);
  const [isClearingLocalApiKey, setIsClearingLocalApiKey] = useState(false);

  const handleClearPreflightLocalApiKey = useCallback(async (launchAfterClear: boolean) => {
    if (!preflightPrompt || isRetryingPreflight || isClearingLocalApiKey || hostOperationInFlight.current) return;
    const { hostKey, hostTitle, action } = preflightPrompt;
    setIsClearingLocalApiKey(true);
    hostOperationInFlight.current = true;
    setOperatingHost(hostKey);
    try {
      if (!await clearAndRefreshLocalApiKey(hostKey, i18nRef.current)) return;
      const next = await StudioApi.prepareHostLaunch(hostKey);
      void useUpstreamHealthStore.getState().fetchStatus().catch(() => {});
      if (next.status === 'failed' || next.status === 'warning') {
        setPreflightPrompt({ hostKey, hostTitle, action, result: next });
        return;
      }
      setPreflightPrompt(null);
      if (next.status === 'ok' && !next.reused_recent_sync) {
        void useModelStore.getState().fetchOfficialCatalog().catch(() => {});
      }
      if (launchAfterClear) await runHostProcessControl(hostKey, action);
    } catch (err) {
      notify.error(i18nRef.current.t('hostActionFailed', {
        host: hostTitle, error: readErrorMessage(err) || i18nRef.current.s.commonUnknownError,
      }));
    } finally {
      setIsClearingLocalApiKey(false);
      hostOperationInFlight.current = false;
      setOperatingHost(null);
    }
  }, [preflightPrompt, isRetryingPreflight, isClearingLocalApiKey, hostOperationInFlight, setOperatingHost, runHostProcessControl, i18nRef]);

  const handleRetryPreflightAndLaunch = useCallback(async () => {
    if (!preflightPrompt || isRetryingPreflight || isClearingLocalApiKey || hostOperationInFlight.current) return;
    const { hostKey, hostTitle, action } = preflightPrompt;
    setIsRetryingPreflight(true);
    hostOperationInFlight.current = true;
    setOperatingHost(hostKey);
    try {
      const next = await StudioApi.prepareHostLaunch(hostKey);
      void useUpstreamHealthStore.getState().fetchStatus().catch(() => {});
      if (next.status === 'failed' || next.status === 'warning') {
        setPreflightPrompt({ hostKey, hostTitle, action, result: next });
        if (next.status === 'failed') {
          notify.warning(i18nRef.current.s.upstreamHealthStillIssueNotice);
        }
        return;
      }
      setPreflightPrompt(null);
      if (next.status === 'ok' && !next.reused_recent_sync) {
        void useModelStore.getState().fetchOfficialCatalog().catch(() => {});
      }
      await runHostProcessControl(hostKey, action);
    } catch (err) {
      const curS = i18nRef.current.s;
      notify.error(
        curS.hostActionFailed
          .replace("$host", hostTitle)
          .replace("$error", readErrorMessage(err) || curS.commonUnknownError),
      );
    } finally {
      setIsRetryingPreflight(false);
      hostOperationInFlight.current = false;
      setOperatingHost(null);
    }
  }, [preflightPrompt, isRetryingPreflight, isClearingLocalApiKey, hostOperationInFlight, setOperatingHost, runHostProcessControl, i18nRef]);

  const handleForceLaunchFromPreflight = useCallback(async () => {
    if (!preflightPrompt || isRetryingPreflight || isClearingLocalApiKey || hostOperationInFlight.current) return;
    const { hostKey, hostTitle, action } = preflightPrompt;
    setPreflightPrompt(null);
    hostOperationInFlight.current = true;
    setOperatingHost(hostKey);
    try {
      const keptOnlyLocalKey =
        preflightPrompt.result.status === 'warning' &&
        Boolean(preflightPrompt.result.local_gemini_api_key_active);
      await runHostProcessControl(hostKey, action, {
        kind: 'warning',
        message: i18nRef.current.t(keptOnlyLocalKey
          ? 'hostLaunchPreflightKeptLocalKeyNotice'
          : 'hostLaunchPreflightForceLaunchedNotice', { hostName: hostTitle }),
      });
    } catch (err) {
      const curS = i18nRef.current.s;
      notify.error(
        curS.hostActionFailed
          .replace("$host", hostTitle)
          .replace("$error", readErrorMessage(err) || curS.commonUnknownError),
      );
    } finally {
      hostOperationInFlight.current = false;
      setOperatingHost(null);
    }
  }, [preflightPrompt, isRetryingPreflight, isClearingLocalApiKey, hostOperationInFlight, setOperatingHost, runHostProcessControl, i18nRef]);

  const dismissPreflightPrompt = useCallback(() => {
    if (!isRetryingPreflight && !isClearingLocalApiKey) setPreflightPrompt(null);
  }, [isRetryingPreflight, isClearingLocalApiKey]);

  return {
    preflightPrompt,
    setPreflightPrompt,
    isRetryingPreflight,
    isClearingLocalApiKey,
    handleRetryPreflightAndLaunch,
    handleClearPreflightLocalApiKey,
    handleForceLaunchFromPreflight,
    dismissPreflightPrompt,
  };
}

function confirmHostControlAction(
  hostKey: HostKey,
  action: string,
  curS: TranslationContext['s'],
  execute: (hostKey: HostKey, action: string, skipPreflight?: boolean) => Promise<void>,
) {
  const hostTitle = HOST_DISPLAY_NAME[hostKey];
  if (action === "terminate" || action === "stop") {
    notify.confirm({
      title: (curS.hostKillConfirmTitle || "确认终止 $hostName 进程").replace("$hostName", hostTitle),
      message: (curS.hostKillConfirmMessage || "确定要强制终止 $hostName 进程吗？未保存的工作可能会丢失。是否继续？").replace("$hostName", hostTitle),
      confirmLabel: curS.hostKill || "强制关闭",
      cancelLabel: curS.commonCancel || "取消",
      isDestructive: true,
      onConfirm: () => execute(hostKey, action, true),
    });
    return;
  }
  if (action === "restart") {
    notify.confirm({
      title: (curS.hostRestartConfirmTitle || "确认重启 $hostName").replace("$hostName", hostTitle),
      message: (curS.hostRestartConfirmMessage || "确定要重启 $hostName 吗？将关闭当前实例并重新打开。是否继续？").replace("$hostName", hostTitle),
      confirmLabel: curS.hostRestart || "重启",
      cancelLabel: curS.commonCancel || "取消",
      isDestructive: false,
      onConfirm: () => execute(hostKey, action),
    });
    return;
  }
  void execute(hostKey, action);
}

function confirmClearLocalApiKeyAction(
  hostKey: HostKey,
  hostOperationInFlight: React.MutableRefObject<boolean>,
  setOperatingHost: React.Dispatch<React.SetStateAction<string | null>>,
  i18nRef: React.MutableRefObject<Pick<TranslationContext, 's' | 't'>>,
) {
  const curS = i18nRef.current.s;
  const hostTitle = HOST_DISPLAY_NAME[hostKey];
  notify.confirm({
    title: curS.hostLocalApiKeyConfirmTitle,
    message: curS.hostLocalApiKeyConfirmMessage.replace(/\$hostName/g, hostTitle),
    confirmLabel: curS.hostLocalApiKeyClearBtn,
    cancelLabel: curS.commonCancel || '取消',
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
    onOpenRestartGuide({ hostKey, hostTitle, mode: 'connect_required' });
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

  const runHostProcessControl = useCallback<HostProcessRunner>(async (hostKey, action, noticeOverride) => {
    const hostTitle = HOST_DISPLAY_NAME[hostKey];
    const res = await StudioApi.controlHostProcess(hostKey, action);
    const curS = i18nRef.current.s;
    if (res?.success) {
      if (noticeOverride) {
        if (noticeOverride.kind === 'warning') notify.warning(noticeOverride.message);
        else notify.success(noticeOverride.message);
      } else {
        const template =
          action === "restart"
            ? curS.hostRestartSuccess
            : action === "terminate" || action === "stop"
              ? curS.hostStopSuccess
              : curS.hostLaunchSuccess;
        notify.success(template.replace("$hostName", hostTitle));
      }
    } else if (res) {
      notify.error(
        curS.hostActionFailed
          .replace("$host", hostTitle)
          .replace("$error", res.message || curS.commonUnknownError),
      );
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
    const hostTitle = HOST_DISPLAY_NAME[hostKey];
    const isLaunchAction = action === "start" || action === "launch" || action === "restart";
    try {
      if (isLaunchAction && !skipPreflight) {
        const check = await StudioApi.prepareHostLaunch(hostKey);
        void useUpstreamHealthStore.getState().fetchStatus().catch(() => {});
        if (check.status === 'failed' || check.status === 'warning') {
          setPreflightPrompt({ hostKey, hostTitle, action, result: check });
          return;
        }
        if (check.status === 'ok' && !check.reused_recent_sync) {
          void useModelStore.getState().fetchOfficialCatalog().catch(() => {});
        }
      }
      await runHostProcessControl(hostKey, action);
    } catch (err) {
      const curS = i18nRef.current.s;
      notify.error(
        curS.hostActionFailed
          .replace("$host", hostTitle)
          .replace("$error", readErrorMessage(err) || curS.commonUnknownError),
      );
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
      notify.error(cur.t('overviewProxyToggleFailed', { error: readErrorMessage(err) || cur.s.commonUnknownError || "未知错误" }));
    } finally {
      hostOperationInFlight.current = false;
      setOperatingHost(null);
    }
  }, [setRestartGuidePrompt]);

  const handleControlHost = useCallback((hostKey: HostKey, action: string) => {
    if (hostOperationInFlight.current) return;
    confirmHostControlAction(hostKey, action, i18nRef.current.s, executeControlHost);
  }, [executeControlHost]);

  const handleClearLocalApiKey = useCallback((hostKey: HostKey) => {
    if (hostOperationInFlight.current) return;
    confirmClearLocalApiKeyAction(hostKey, hostOperationInFlight, setOperatingHost, i18nRef);
  }, []);

  return { operatingHost, handleToggleProxy, handleControlHost, handleClearLocalApiKey, ...restartGuide, ...preflight };
}
