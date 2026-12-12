import { useEffect, useRef, useState } from 'react';
import type { AppConfig } from '../../../types';
import { useTranslation } from '../../../i18n';
import { formatErrorMessage } from '../../../utils/errorMessage';
import { StudioApi } from '../../../ipc/bindings';
import { notify } from '../../../stores/useNotificationStore';
import { useConfigStore } from '../../../stores/useConfigStore';
import { isValidGatewayPort, MAX_GATEWAY_PORT, MIN_GATEWAY_PORT, resolveGatewayPort } from '../../../utils/gatewayPort';

export function useGatewayPort(activeConfig: AppConfig | null) {
  const { t, s } = useTranslation();
  const savedPort = resolveGatewayPort(undefined, activeConfig?.go_proxy_port);
  const [proxyPort, setProxyPort] = useState(savedPort);
  const [isRestartingProxy, setIsRestartingProxy] = useState(false);
  const restarting = useRef(false);

  useEffect(() => { setProxyPort(savedPort); }, [savedPort]);

  const proxyPortError = isValidGatewayPort(proxyPort)
    ? null
    : t('settingsPortInvalidRange', { min: MIN_GATEWAY_PORT, max: MAX_GATEWAY_PORT });

  const handleRestartProxy = async () => {
    if (proxyPortError || restarting.current) return;
    restarting.current = true;
    setIsRestartingProxy(true);
    try {
      const port = await StudioApi.restartProxy(proxyPort);
      setProxyPort(port);
      // RPC 已持久化实际端口，配置事件未到时才回读。
      const store = useConfigStore.getState();
      if (store.config?.go_proxy_port !== port) await store.fetchConfig();
      notify.success(t('settingsPortUpdated', { port }));
    } catch (err: unknown) {
      notify.error(t('settingsPortRestartFailed', { error: formatErrorMessage(err, s.commonUnknownError) }));
    } finally {
      restarting.current = false;
      setIsRestartingProxy(false);
    }
  };

  return { proxyPort, setProxyPort, proxyPortError, isRestartingProxy, handleRestartProxy };
}
