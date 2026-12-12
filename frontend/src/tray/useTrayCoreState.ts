import { useCallback, useRef, useState, type MutableRefObject } from 'react';
import { StudioApi } from '../ipc/bindings';
import { useThemeStore } from '../stores/useThemeStore';
import type { AppConfig } from '../types';
import { normalizeRelayConfig } from '../domain/quota/accountPoolRelayLogic';
import { enforceTransparentViewport } from './transparentViewport';

const DEFAULT_RELAY_CONFIG = normalizeRelayConfig();

type SummarySnapshot = Awaited<ReturnType<typeof StudioApi.getSummary>>;

export interface UseTrayCoreStateOptions {
  mountedRef: MutableRefObject<boolean>;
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

export function useTrayCoreState({ mountedRef }: UseTrayCoreStateOptions) {
  const {
    proxyRunning, proxyRunningRef, proxyPort, setProxyPort, inFlightCount, setInFlightCount,
    windowVisible, setWindowVisible, applySummaryBase, applyProxyStatusEvent,
  } = useTrayProxyState();

  const [appConfig, setAppConfig] = useState<AppConfig | null>(null);
  const appConfigRef = useRef<AppConfig | null>(null);
  const configSyncSeqRef = useRef<number>(0);
  const appliedConfigSeqRef = useRef<number>(0);

  const lightweightPending = useRef(false);
  const [lightweightSaving, setLightweightSaving] = useState<boolean>(false);

  const applyAppConfig = useCallback(
    (cfg: AppConfig | null | undefined, seq = ++configSyncSeqRef.current) => {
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
      return appConfigRef.current;
    } catch {
      return null;
    }
  }, [applyAppConfig]);

  const handleToggleLightweight = useCallback(
    async (nextEnabled: boolean) => {
      if (lightweightPending.current) return;
      lightweightPending.current = true;
      setLightweightSaving(true);
      try {
        await StudioApi.setLightweightMode(nextEnabled);
        if (appConfigRef.current?.lightweight_mode !== nextEnabled) await fetchLatestConfig();
        if (mountedRef.current && nextEnabled && appConfigRef.current?.lightweight_mode) {
          setWindowVisible(false);
        }
      } catch {
        await fetchLatestConfig();
      } finally {
        lightweightPending.current = false;
        if (mountedRef.current) setLightweightSaving(false);
      }
    },
    [fetchLatestConfig, mountedRef, setWindowVisible]
  );

  const handleQuitApp = useCallback(() => {
    void StudioApi.quitApp();
  }, []);

  const isOnline = proxyRunning && proxyPort > 0;

  return {
    proxyPort,
    inFlightCount,
    setInFlightCount,
    windowVisible,
    appConfig,
    appConfigRef,
    relayConfig: appConfig?.account_pool_relay_config ?? DEFAULT_RELAY_CONFIG,
    lightweightMode: Boolean(appConfig?.lightweight_mode),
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
