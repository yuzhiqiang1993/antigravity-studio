import { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import { StudioApi } from '../../ipc/bindings';
import { useOverviewStore } from '../../stores/useOverviewStore';
import { notify } from '../../stores/useNotificationStore';
import type { HostDetailedStatus } from '../../types';
import { HOST_DISPLAY_NAME, type HostKey } from '../../domain/topology/types';
import type { TranslationContext } from '../../i18n/types';

export function useHostDetection(hosts: HostDetailedStatus[], onRefresh: () => void, s: TranslationContext['s']) {
  const [refreshingHost, setRefreshingHost] = useState<string | null>(null);
  const refreshingTimerRef = useRef<ReturnType<typeof setTimeout> | null>(null);
  // 宿主映射表
  const hostMap = useMemo(() => {
    const map: Record<string, HostDetailedStatus | undefined> = {};
    hosts.forEach((h) => {
      if (h.type === "app" || h.type === "standalone_app") map["app"] = h;
      else if (h.type === "extension" || h.type === "vscode") map["extension"] = h;
      else if (h.type === "cli") map["cli"] = h;
      else if (h.type === "ide") map["ide"] = h;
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

export function useHostOperations({ s, t }: TranslationContext) {
  const [operatingHost, setOperatingHost] = useState<string | null>(null);
  const hostOperationInFlight = useRef(false);
  const i18nRef = useRef({ s, t });
  i18nRef.current = { s, t };
  const handleToggleProxy = useCallback(async (hostKey: HostKey, currentActive: boolean) => {
    if (hostOperationInFlight.current) return;
    hostOperationInFlight.current = true;
    setOperatingHost(hostKey);
    const targetEnabled = !currentActive;
    try {
      await useOverviewStore.getState().toggleHostProxy(hostKey, targetEnabled);
      if (targetEnabled) {
        notify.success(i18nRef.current.t('overviewProxyTakeoverSuccess', { host: HOST_DISPLAY_NAME[hostKey] }));
      } else {
        notify.success(i18nRef.current.t('overviewProxyDirectSuccess', { host: HOST_DISPLAY_NAME[hostKey] }));
      }
    } catch (err: any) {
      const cur = i18nRef.current;
      notify.error(cur.t('overviewProxyToggleFailed', { error: err?.message || cur.s.commonUnknownError || "未知错误" }));
    } finally {
      hostOperationInFlight.current = false;
      setOperatingHost(null);
    }
  }, []);

  const executeControlHost = useCallback(async (hostKey: HostKey, action: string) => {
    if (hostOperationInFlight.current) return;
    hostOperationInFlight.current = true;
    setOperatingHost(hostKey);
    const hostTitle = HOST_DISPLAY_NAME[hostKey];
    try {
      const res = await StudioApi.controlHostProcess(hostKey, action);
      const curS = i18nRef.current.s;
      if (res?.success) {
        const template =
          action === "restart"
            ? curS.hostRestartSuccess
            : action === "terminate" || action === "stop"
              ? curS.hostStopSuccess
              : curS.hostLaunchSuccess;
        notify.success(template.replace("$hostName", hostTitle));
      } else if (res) {
        notify.error(
          curS.hostActionFailed
            .replace("$host", hostTitle)
            .replace("$error", res.message || curS.commonUnknownError)
        );
      }
      await useOverviewStore.getState().fetchHosts();
    } catch (err: any) {
      const curS = i18nRef.current.s;
      notify.error(
        curS.hostActionFailed
          .replace("$host", hostTitle)
          .replace("$error", err?.message || curS.commonUnknownError)
      );
    } finally {
      hostOperationInFlight.current = false;
      setOperatingHost(null);
    }
  }, []);

  // 高危操作二次确认防护
  const handleControlHost = useCallback((hostKey: HostKey, action: string) => {
    if (hostOperationInFlight.current) return;
    const hostTitle = HOST_DISPLAY_NAME[hostKey];
    const curS = i18nRef.current.s;

    if (action === "terminate" || action === "stop") {
      notify.confirm({
        title: (curS.hostKillConfirmTitle || "确认终止 $hostName 进程").replace(
          "$hostName",
          hostTitle
        ),
        message: (
          curS.hostKillConfirmMessage ||
          "确定要强制终止 $hostName 进程吗？未保存的工作可能会丢失。是否继续？"
        ).replace("$hostName", hostTitle),
        confirmLabel: curS.hostKill || "强制关闭",
        cancelLabel: curS.commonCancel || "取消",
        isDestructive: true,
        onConfirm: () => executeControlHost(hostKey, action),
      });
      return;
    }

    if (action === "restart") {
      notify.confirm({
        title: (curS.hostRestartConfirmTitle || "确认重启 $hostName").replace(
          "$hostName",
          hostTitle
        ),
        message: (
          curS.hostRestartConfirmMessage ||
          "确定要重启 $hostName 吗？将关闭当前实例并重新打开。是否继续？"
        ).replace("$hostName", hostTitle),
        confirmLabel: curS.hostRestart || "重启",
        cancelLabel: curS.commonCancel || "取消",
        isDestructive: false,
        onConfirm: () => executeControlHost(hostKey, action),
      });
      return;
    }

    void executeControlHost(hostKey, action);
  }, [executeControlHost]);
  return { operatingHost, handleToggleProxy, handleControlHost };
}
