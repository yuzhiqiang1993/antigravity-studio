import { useState, useEffect, useCallback, useMemo } from "react";
import type { AppConfig } from "../../../types";
import { useTranslation } from "../../../i18n";
import { readErrorMessage } from "../../../utils/errorMessage";
import { StudioApi } from "../../../ipc/bindings";
import { useConfigStore } from "../../../stores/useConfigStore";
import { useEgressRegionStore } from "../../../stores/useEgressRegionStore";
import { notify } from "../../../stores/useNotificationStore";
import { configSaveErrorMessage, runConfigSave } from "../../../utils/configSave";
import type { OutboundProxyInspection, OutboundProxyTestResult } from "../../../types/ipc";
import {
  outboundProxyConfig,
  outboundProxyRoute,
  readOutboundProxy,
  type OutboundProxyDraft,
} from "../lib/outboundProxy";
import { type SettingsSectionId } from "../components/SettingsSection";

interface UseOutboundProxySettingsProps {
  activeTab: SettingsSectionId;
  activeConfig: AppConfig | null;
  onRefresh: () => void;
}

export function useOutboundProxySettings({
  activeTab,
  activeConfig,
  onRefresh,
}: UseOutboundProxySettingsProps) {
  const { t, s } = useTranslation();
  // 出站代理真实测试状态
  const [isTestingOutbound, setIsTestingOutbound] = useState(false);
  const [outboundTestResult, setOutboundTestResult] = useState<OutboundProxyTestResult | null>(null);
  const [outboundInspection, setOutboundInspection] = useState<OutboundProxyInspection | null>(null);
  const [rollbackNonce, setRollbackNonce] = useState(0);

  const savedOutboundConfig = useMemo(
    () => readOutboundProxy(activeConfig?.outbound_proxy),
    [activeConfig, rollbackNonce],
  );

  const inspectOutbound = useCallback(async (draft: OutboundProxyDraft) => {
    try {
      const inspection = await StudioApi.inspectOutboundProxy(outboundProxyRoute(draft));
      setOutboundInspection(inspection);
      return inspection;
    } catch {
      setOutboundInspection(null);
      return null;
    }
  }, []);

  useEffect(() => {
    if (activeTab === "network" && activeConfig) {
      void inspectOutbound(readOutboundProxy(activeConfig?.outbound_proxy));
    }
  }, [activeTab, activeConfig, inspectOutbound]);

  const handleTestOutboundProxy = async (draft: OutboundProxyDraft) => {
    setIsTestingOutbound(true);
    setOutboundTestResult(null);
    try {
      const res = await StudioApi.testOutboundProxy(outboundProxyConfig(draft));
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
      setOutboundTestResult({
        success: false,
        latency_ms: 0,
        direct: false,
        fell_back_to_direct: false,
        session_verified: false,
        error: readErrorMessage(err) || "网络探测异常",
      });
      notify.error(t('settingsOutboundTestFailed', { error: readErrorMessage(err) || s.commonUnknown }));
    } finally {
      setIsTestingOutbound(false);
    }
  };

  const handleSaveOutboundProxy = async (draft: OutboundProxyDraft) => {
    if (!activeConfig) return;
    await runConfigSave(
      () => useConfigStore.getState().patchAndSave({ outbound_proxy: outboundProxyConfig(draft) }, activeConfig),
      () => {
        notify.success(s.settingsOutboundProxySaved);
        onRefresh();
        void useEgressRegionStore.getState().detectGlobalEgress();
      },
      (error) => {
        // 触发 savedConfig 同步，恢复卡片中已乐观修改的代理草稿。
        setRollbackNonce((n) => n + 1);
        notify.error(t('settingsOutboundProxySaveFailed', { error: configSaveErrorMessage(error) }));
      },
    );
  };

  return {
    outboundInspection, isTestingOutbound, outboundTestResult, savedOutboundConfig,
    handleSaveOutboundProxy, handleTestOutboundProxy, setOutboundTestResult,
  };
}
