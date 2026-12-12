import { useCallback, useRef, useState, type RefObject } from 'react';
import { StudioApi } from '../ipc/bindings';
import { useThemeStore } from '../stores/useThemeStore';
import type { AppConfig } from '../types';
import { countLiveInFlightSessions } from '../domain/update/updatePresentation';
import { DEFAULT_GATEWAY_PORT } from '../utils/gatewayPort';
import { normalizeRelayConfig } from '../domain/quota/accountPoolRelayLogic';
import { enforceTransparentViewport } from './transparentViewport';

const DEFAULT_RELAY_CONFIG = normalizeRelayConfig();

export interface UseTrayCoreStateOptions {
  mountedRef: RefObject<boolean>;
}

function useTrayProxyState(mountedRef: RefObject<boolean>) {
  const versions = useRef({ summary: 0, proxy: 0, sessions: 0, window: 0 });
  const [proxyRunning, setProxyRunning] = useState<boolean>(false);
  const proxyRunningRef = useRef<boolean>(false);
  const [proxyPort, setProxyPort] = useState(DEFAULT_GATEWAY_PORT);
  const [inFlightCount, setInFlightCount] = useState<number>(0);
  const [windowVisible, setWindowVisible] = useState<boolean>(false);

  const applyProxy = useCallback((running: boolean, port?: number) => {
    proxyRunningRef.current = running;
    setProxyRunning(running);
    if (typeof port === 'number' && port > 0) setProxyPort(port);
  }, []);

  const applyProxyStatusEvent = useCallback((event: { isRunning?: boolean; is_running?: boolean; port?: number }) => {
    if (!event) return;
    versions.current.proxy++;
    applyProxy(Boolean(event.is_running ?? event.isRunning), event.port);
  }, [applyProxy]);

  const applyActiveSessions = useCallback((sessions: readonly unknown[]) => {
    versions.current.sessions++;
    setInFlightCount(countLiveInFlightSessions(sessions));
  }, []);

  const markWindowHidden = useCallback(() => {
    versions.current.window++;
    setWindowVisible(false);
  }, []);

  const fetchSummary = useCallback(async () => {
    const request = ++versions.current.summary;
    const { proxy, sessions, window: windowVersion } = versions.current;
    const summary = await StudioApi.getSummary().catch(() => null);
    if (!summary || !mountedRef.current || request !== versions.current.summary) return null;

    // 各类事件只更新自己的字段，较早发出的摘要仍可补齐其他信息。
    if (proxy === versions.current.proxy) applyProxy(Boolean(summary.is_running), summary.proxy_port);
    if (sessions === versions.current.sessions && typeof summary.active_reqs === 'number') {
      setInFlightCount(Math.max(0, summary.active_reqs));
    }
    if (windowVersion === versions.current.window && typeof summary.window_visible === 'boolean') {
      setWindowVisible(summary.window_visible);
    }
    return summary;
  }, [applyProxy, mountedRef]);

  return {
    proxyRunning, proxyRunningRef, proxyPort, setProxyPort, inFlightCount, applyActiveSessions,
    windowVisible, markWindowHidden, fetchSummary, applyProxyStatusEvent,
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
    proxyRunning, proxyRunningRef, proxyPort, setProxyPort, inFlightCount, applyActiveSessions,
    windowVisible, markWindowHidden, fetchSummary, applyProxyStatusEvent,
  } = useTrayProxyState(mountedRef);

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
          markWindowHidden();
        }
      } catch {
        await fetchLatestConfig();
      } finally {
        lightweightPending.current = false;
        if (mountedRef.current) setLightweightSaving(false);
      }
    },
    [fetchLatestConfig, mountedRef, markWindowHidden]
  );

  const handleQuitApp = useCallback(() => {
    void StudioApi.quitApp();
  }, []);

  const isOnline = proxyRunning && proxyPort > 0;

  return {
    proxyPort,
    inFlightCount,
    applyActiveSessions,
    windowVisible,
    appConfig,
    appConfigRef,
    relayConfig: appConfig?.account_pool_relay_config ?? DEFAULT_RELAY_CONFIG,
    lightweightMode: Boolean(appConfig?.lightweight_mode),
    lightweightSaving,
    isOnline,
    applyAppConfig,
    fetchLatestConfig,
    fetchSummary,
    applyProxyStatusEvent,
    handleToggleLightweight,
    handleQuitApp,
  };
}
