import { useState, useEffect, useCallback, useMemo } from "react";
import { useShallow } from "zustand/react/shallow";
import { createLatestRequestGuard } from "../../../utils/latestRequestGuard";
import { useTranslation } from "../../../i18n";
import { readErrorMessage } from "../../../utils/errorMessage";
import { StudioApi } from "../../../ipc/bindings";
import { useConfigStore } from "../../../stores/useConfigStore";
import { useNetworkStatusStore } from "../../../stores/useNetworkStatusStore";
import { notify } from "../../../stores/useNotificationStore";
import { configSaveErrorMessage, runConfigSave } from "../../../utils/configSave";
import type { AppConfig, OutboundProxyInspection, OutboundProxyTestResult } from "../../../types/ipc";
import {
  outboundProxyConfig,
  outboundProxyRoute,
  readOutboundProxy,
  type OutboundProxyDraft,
} from "../lib/outboundProxy";

interface UseOutboundProxySettingsProps {
  activeConfig: AppConfig | null;
  onRefresh: () => void;
}

export function useOutboundProxySettings({
  activeConfig,
  onRefresh,
}: UseOutboundProxySettingsProps) {
  const { t, s } = useTranslation();
  // 出站代理真实测试状态
  const [isTestingOutbound, setIsTestingOutbound] = useState(false);
  const [outboundTestResult, setOutboundTestResult] = useState<OutboundProxyTestResult | null>(null);
  const [outboundInspection, setOutboundInspection] = useState<OutboundProxyInspection | null>(null);
  const [rollbackNonce, setRollbackNonce] = useState(0);

  const [testRequests] = useState(createLatestRequestGuard);

  // 全量配置快照可能只改了外观等无关字段，保持正在编辑的代理草稿。
  const hasConfig = activeConfig !== null;
  const proxy = useShallow(readOutboundProxy)(activeConfig?.outbound_proxy);
  const savedOutboundConfig = useMemo(() => ({ ...proxy }), [proxy, rollbackNonce]);

  const clearOutboundTest = useCallback(() => {
    testRequests.invalidate();
    setIsTestingOutbound(false);
    setOutboundTestResult(null);
  }, [testRequests]);

  useEffect(() => {
    let active = true;
    clearOutboundTest();
    setOutboundInspection(null);
    if (hasConfig) {
      void StudioApi.inspectOutboundProxy(outboundProxyRoute(proxy))
        .then((inspection) => { if (active) setOutboundInspection(inspection); })
        .catch(() => { if (active) setOutboundInspection(null); });
    }
    return () => {
      active = false;
      testRequests.invalidate();
    };
  }, [hasConfig, proxy, clearOutboundTest, testRequests]);

  const handleTestOutboundProxy = async (draft: OutboundProxyDraft) => {
    const token = testRequests.next();
    setIsTestingOutbound(true);
    setOutboundTestResult(null);
    try {
      const res = await StudioApi.testOutboundProxy(outboundProxyConfig(draft));
      if (!testRequests.isCurrent(token)) return;
      setOutboundTestResult(res);
      if (res?.success) {
        // 链路可达但会话未验证（未登录、凭据被拒）：给黄色提示，避免误报为完全成功。
        if (res.warning) {
          notify.warning(res.warning);
        } else {
          notify.success(s.settingsOutboundTestPassed);
        }
      } else if (res?.fell_back_to_direct) {
        notify.warning(res.error || s.settingsOutboundTestFallback);
      } else {
        notify.error(t('settingsOutboundTestFailed', { error: res?.error || s.commonUnknown }));
      }
    } catch (err: unknown) {
      if (!testRequests.isCurrent(token)) return;
      const error = readErrorMessage(err) || s.commonUnknown;
      setOutboundTestResult({
        success: false,
        latency_ms: 0,
        direct: false,
        fell_back_to_direct: false,
        session_verified: false,
        error,
      });
      notify.error(t('settingsOutboundTestFailed', { error }));
    } finally {
      if (testRequests.isCurrent(token)) setIsTestingOutbound(false);
    }
  };

  const handleSaveOutboundProxy = async (draft: OutboundProxyDraft) => {
    if (!activeConfig) return;
    await runConfigSave(
      () => useConfigStore.getState().patchAndSave({ outbound_proxy: outboundProxyConfig(draft) }, activeConfig),
      () => {
        notify.success(s.settingsOutboundProxySaved);
        void useNetworkStatusStore.getState().probeCurrentNetwork({ routeChanged: true, autoDiagnoseOnFailure: true });
        onRefresh();
      },
      (error) => {
        // 触发 savedConfig 同步，恢复卡片中已乐观修改的代理草稿。
        setRollbackNonce((n) => n + 1);
        notify.error(t('settingsOutboundProxySaveFailed', { error: configSaveErrorMessage(error, t('commonUnknownError')) }));
      },
    );
  };

  return {
    outboundInspection, isTestingOutbound, outboundTestResult, savedOutboundConfig,
    handleSaveOutboundProxy, handleTestOutboundProxy, clearOutboundTest,
  };
}
