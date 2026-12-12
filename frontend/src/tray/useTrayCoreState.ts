import { useCallback, useRef, useState, type MutableRefObject } from 'react';
import { StudioApi } from '../ipc/bindings';
import { useThemeStore } from '../stores/useThemeStore';
import type { AppConfig } from '../types';
import type { AccountPoolRelayConfig } from '../types/ipc';
import { normalizeRelayConfig } from '../domain/quota/accountPoolRelayLogic';
import { enforceTransparentViewport } from './transparentViewport';

type SummarySnapshot = Awaited<ReturnType<typeof StudioApi.getSummary>>;

export interface UseTrayCoreStateOptions {
  mountedRef: MutableRefObject<boolean>;
  onLightweightRollback?: () => void;
}

function useTrayProxyState() {
  const [proxyRunning, setProxyRunning] = useState<boolean>(false);
  const proxyRunningRef = useRef<boolean>(false);
  const [proxyPort, setProxyPort] = useState<number>(8321);
  const [inFlightCount, setInFlightCount] = useState<number>(0);
  const [windowVisible, setWindowVisible] = useState<boolean>(false);

  const applySummaryBase = useCallback((summary: SummarySnapshot | null | undefined) => {
    if (!summary) return;
    const running = Boolean(summary.is_running);
    proxyRunningRef.current = running;
    setProxyRunning(running);
    if (typeof summary.proxy_port === 'number' && summary.proxy_port > 0) {
      setProxyPort(summary.proxy_port);
    }
    if (typeof summary.active_reqs === 'number') {
      setInFlightCount(Math.max(0, summary.active_reqs));
    }
    if (typeof summary.window_visible === 'boolean') {
      setWindowVisible(summary.window_visible);
    }
  }, []);

  const applyProxyStatusEvent = useCallback((evt: unknown) => {
    if (!evt) return;
    const raw = evt as { isRunning?: boolean; is_running?: boolean; port?: number };
    const running = Boolean(raw.is_running ?? raw.isRunning);
    proxyRunningRef.current = running;
    setProxyRunning(running);
    if (typeof raw.port === 'number' && raw.port > 0) {
      setProxyPort(raw.port);
    }
  }, []);

  return {
    proxyRunning, proxyRunningRef, proxyPort, setProxyPort, inFlightCount, setInFlightCount,
    windowVisible, setWindowVisible, applySummaryBase, applyProxyStatusEvent,
  };
}

export function releaseTraySubscriptions(unsubs: ReadonlyArray<() => void>) {
  for (const off of unsubs) {
    try {
      off();
    } catch {
      // 忽略解绑异常
    }
  }
}

export function useTrayCoreState({
  mountedRef,
  onLightweightRollback,
}: UseTrayCoreStateOptions) {
  const {
    proxyRunning, proxyRunningRef, proxyPort, setProxyPort, inFlightCount, setInFlightCount,
    windowVisible, setWindowVisible, applySummaryBase, applyProxyStatusEvent,
  } = useTrayProxyState();

  const [appConfig, setAppConfig] = useState<AppConfig | null>(null);
  const appConfigRef = useRef<AppConfig | null>(null);
  const configSyncSeqRef = useRef<number>(0);
  const appliedConfigSeqRef = useRef<number>(0);

  const [relayConfig, setRelayConfig] = useState<AccountPoolRelayConfig>(() => normalizeRelayConfig());
  const [lightweightMode, setLightweightMode] = useState<boolean>(false);
  const [lightweightSaving, setLightweightSaving] = useState<boolean>(false);

  const applyAppConfig = useCallback(
    (cfg: AppConfig | null | undefined, seq: number) => {
      if (!cfg || !mountedRef.current) return;
      const revision = cfg.config_revision ?? 0;
      const currentRevision = appConfigRef.current?.config_revision ?? 0;
      if (
        revision < currentRevision ||
        (revision === currentRevision && seq < appliedConfigSeqRef.current)
      ) {
        return;
      }
      appConfigRef.current = cfg;
      appliedConfigSeqRef.current = seq;
      useThemeStore.getState().syncFromConfig(cfg);
      enforceTransparentViewport();
      setAppConfig(cfg);
      setLightweightMode(Boolean(cfg.lightweight_mode));
      if (cfg.account_pool_relay_config) {
        setRelayConfig(cfg.account_pool_relay_config);
      }
      const cfgPort = cfg.go_proxy_port || cfg.proxy_port;
      if (!proxyRunningRef.current && typeof cfgPort === 'number' && cfgPort > 0) {
        setProxyPort(cfgPort);
      }
    },
    [mountedRef]
  );

  const fetchLatestConfig = useCallback(async () => {
    const seq = ++configSyncSeqRef.current;
    try {
      const cfg = await StudioApi.getConfig();
      applyAppConfig(cfg, seq);
    } catch {
      // 忽略轻量配置查询异常
    }
  }, [applyAppConfig]);

  const handleToggleLightweight = useCallback(
    async (nextEnabled: boolean) => {
      if (lightweightSaving) return;
      const prev = lightweightMode;
      setLightweightMode(nextEnabled);
      if (nextEnabled) {
        setWindowVisible(false);
      }
      setLightweightSaving(true);
      try {
        await StudioApi.setLightweightMode(nextEnabled);
      } catch {
        setLightweightMode(appConfigRef.current?.lightweight_mode ?? prev);
        onLightweightRollback?.();
      } finally {
        setLightweightSaving(false);
      }
    },
    [lightweightMode, lightweightSaving, onLightweightRollback]
  );

  const handleQuitApp = useCallback(() => {
    void StudioApi.quitApp();
  }, []);

  const isOnline = proxyRunning && proxyPort > 0;

  return {
    proxyRunning,
    proxyRunningRef,
    proxyPort,
    inFlightCount,
    setInFlightCount,
    windowVisible,
    setWindowVisible,
    appConfig,
    appConfigRef,
    configSyncSeqRef,
    relayConfig,
    setRelayConfig,
    lightweightMode,
    lightweightSaving,
    isOnline,
    applyAppConfig,
    fetchLatestConfig,
    applySummaryBase,
    applyProxyStatusEvent,
    handleToggleLightweight,
    handleQuitApp,
  };
}
