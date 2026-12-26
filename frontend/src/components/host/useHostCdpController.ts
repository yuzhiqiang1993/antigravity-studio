import { useCallback, useEffect } from 'react';
import { useTranslation } from '../../i18n';
import { notify } from '../../stores/useNotificationStore';
import { useHostCdpStore } from '../../stores/useHostCdpStore';
import type { ComposerHUDConfig } from '../../types/ipc';
import type { CdpHostKey } from '../../domain/host/cdpLogic';

/**
 * 顶栏轻量状态订阅，仅按需水合宿主连接状态而不触发模型候选列表与配置 RPC。
 */
export function useHostCdpHeaderStatus() {
  const statuses = useHostCdpStore((state) => state.statuses);
  const statusesLoaded = useHostCdpStore((state) => state.statusesLoaded);
  const pendingActionHost = useHostCdpStore((state) => state.pendingActionHost);

  useEffect(() => {
    const store = useHostCdpStore.getState();
    if (!store.statusesLoaded && !store.isProbing) {
      void store.fetchStatus(false);
    }
  }, []);

  return { statuses, statusesLoaded, pendingActionHost };
}

/**
 * 统一连接 `useHostCdpStore` 与用户操作反馈，避免顶栏入口、配置弹窗与设置卡片重复实现逻辑。
 */
export function useHostCdpController() {
  const actions = useComposerActions();
  const { statuses, statusesLoaded, pendingActionHost } = useHostCdpHeaderStatus();
  const config = useHostCdpStore((state) => state.config);
  const configLoaded = useHostCdpStore((state) => state.configLoaded);
  const activePet = useHostCdpStore((state) => state.activePet);
  const activePetLoaded = useHostCdpStore((state) => state.activePetLoaded);
  const optimizeModelOptions = useHostCdpStore((state) => state.optimizeModelOptions);
  const isProbing = useHostCdpStore((state) => state.isProbing);
  const pendingActionKind = useHostCdpStore((state) => state.pendingActionKind);
  const isSavingConfig = useHostCdpStore((state) => state.isSavingConfig);
  const restartNoticeHosts = useHostCdpStore((state) => state.restartNoticeHosts);
  const lastError = useHostCdpStore((state) => state.lastError);

  useEffect(() => {
    const store = useHostCdpStore.getState();
    if (!store.configLoaded) {
      void store.fetchConfig();
    }
    void store.fetchActivePet();
    void store.fetchOptimizeModelOptions();
  }, []);

  const handleRefresh = useCallback(() => {
    const store = useHostCdpStore.getState();
    if (!store.configLoaded) void store.fetchConfig();
    void store.fetchActivePet();
    void store.fetchStatus(false);
    void store.fetchOptimizeModelOptions();
  }, []);

  return {
    statuses,
    statusesLoaded,
    config,
    configLoaded,
    activePet,
    activePetLoaded,
    optimizeModelOptions,
    isProbing,
    pendingActionHost,
    pendingActionKind,
    isSavingConfig,
    restartNoticeHosts,
    lastError,
    onRefresh: handleRefresh,
    ...actions,
  };
}

function useComposerActions() {
  const { s, t } = useTranslation();
  const handleEnableDebug = useCallback(
    async (hostKey: CdpHostKey, hostName: string) => {
      const res = await useHostCdpStore.getState().enableDebug(hostKey);
      if (res.ok) {
        notify.success(t('composerHudEnableDebugSuccess', { name: hostName }));
      } else {
        notify.error(t('composerHudEnableDebugFailed', { error: res.error || t('commonUnknownError') }));
      }
    },
    [t],
  );

  const handleInject = useCallback(
    async (hostType = 'all') => {
      const res = await useHostCdpStore.getState().injectHost(hostType);
      if (res.ok) {
        if (res.effective === false) {
          notify.info(s.composerHudInjectPending);
        } else {
          notify.success(s.composerHudInjectSuccess);
        }
      } else {
        notify.error(t('composerHudInjectFailed', { error: res.error || t('commonUnknownError') }));
      }
    },
    [s.composerHudInjectPending, s.composerHudInjectSuccess, t],
  );

  const handleStop = useCallback(
    async (hostType = 'all') => {
      const res = await useHostCdpStore.getState().stopHost(hostType);
      if (res.ok) {
        notify.success(s.composerHudStopSuccess);
      } else {
        notify.error(t('composerHudStopFailed', { error: res.error || t('commonUnknownError') }));
      }
    },
    [s.composerHudStopSuccess, t],
  );

  const handleSaveConfigPatch = useCallback(
    async (patch: Partial<ComposerHUDConfig>): Promise<boolean> => {
      const res = await useHostCdpStore.getState().saveConfig(patch);
      if (res.ok) {
        notify.success(s.composerHudConfigSaved);
        return true;
      }
      if (res.writtenButUnconfirmed) {
        notify.warning(s.composerHudConfigUnconfirmed);
        return true;
      }
      notify.error(t('composerHudConfigSaveFailed', { error: res.error || t('commonUnknownError') }));
      return false;
    },
    [s.composerHudConfigSaved, s.composerHudConfigUnconfirmed, t],
  );

  return {
    onEnableDebug: handleEnableDebug,
    onInject: handleInject,
    onStop: handleStop,
    onSaveConfigPatch: handleSaveConfigPatch,
  };
}
