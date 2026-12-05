import { useEffect, useState } from 'react';
import type { AppConfig } from '../../../types';
import { useTranslation } from '../../../i18n';
import { readErrorMessage } from '../../../utils/errorMessage';
import { StudioApi } from '../../../ipc/bindings';
import { notify } from '../../../stores/useNotificationStore';
import { DEFAULT_GATEWAY_PORT } from '../../../utils/gatewayPort';

/** 本地网关端口的可提交区间，与后端 `Server.Start` 的有效范围一致。 */
export const MIN_GATEWAY_PORT = 1024;

export const MAX_GATEWAY_PORT = 65535;

export function useGatewayPort(
  activeConfig: AppConfig | null,
  handleUpdateConfig: (patch: Partial<AppConfig>) => Promise<boolean>,
) {
  const { t } = useTranslation();
  // 本地代理端口
  const [proxyPort, setProxyPort] = useState(activeConfig?.go_proxy_port || DEFAULT_GATEWAY_PORT);
  const [proxyPortError, setProxyPortError] = useState<string | null>(null);
  const [isRestartingProxy, setIsRestartingProxy] = useState(false);

  useEffect(() => {
    if (activeConfig) setProxyPort(activeConfig.go_proxy_port || DEFAULT_GATEWAY_PORT);
  }, [activeConfig]);

  const handleRestartProxy = async () => {
    // 端口仅在 1024..65535 内可提交；否则后端会静默回退默认端口，用户得不到提示。
    if (!Number.isInteger(proxyPort) || proxyPort < MIN_GATEWAY_PORT || proxyPort > MAX_GATEWAY_PORT) {
      setProxyPortError(t("settingsPortInvalidRange", { min: MIN_GATEWAY_PORT, max: MAX_GATEWAY_PORT }));
      return;
    }
    setProxyPortError(null);
    setIsRestartingProxy(true);
    try {
      const port = await StudioApi.restartProxy(proxyPort);
      setProxyPort(port);
      if (await handleUpdateConfig({ go_proxy_port: port })) {
        notify.success(t("settingsPortUpdated", { port }));
      }
    } catch (err: unknown) {
      notify.error(t("settingsPortRestartFailed", { error: readErrorMessage(err) || "端口占用" }));
    } finally {
      setIsRestartingProxy(false);
    }
  };

  return { proxyPort, setProxyPort, proxyPortError, setProxyPortError, isRestartingProxy, handleRestartProxy };
}
