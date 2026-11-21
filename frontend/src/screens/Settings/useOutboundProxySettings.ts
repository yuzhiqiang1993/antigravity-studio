import React, { useState, useEffect, useCallback } from "react";
import type { AppConfig } from "../../types";
import { useTranslation } from "../../i18n";
import { StudioApi } from "../../ipc/bindings";
import { notify } from "../../stores/useNotificationStore";
import { configSaveErrorMessage, runConfigSave } from "../../utils/configSave";
import type { OutboundProxyInspection } from "../../types/ipc";
import {
  readOutboundProxy,
  writeOutboundProxy,
  type OutboundProxyDraft,
  type OutboundProxyTestResult,
} from "./components/OutboundProxySettingsCard";
import { type SettingsSectionId } from "./components/SettingsSection";

interface UseOutboundProxySettingsProps {
  activeTab: SettingsSectionId;
  localConfig: AppConfig | null;
  setLocalConfig: React.Dispatch<React.SetStateAction<AppConfig | null>>;
  onRefresh: () => void;
}

export function useOutboundProxySettings({
  activeTab,
  localConfig,
  setLocalConfig,
  onRefresh,
}: UseOutboundProxySettingsProps) {
  const { t, s } = useTranslation();
  // 出站代理真实测试状态
  const [isTestingOutbound, setIsTestingOutbound] = useState(false);
  const [outboundTestResult, setOutboundTestResult] = useState<OutboundProxyTestResult | null>(null);
  const [outboundInspection, setOutboundInspection] = useState<OutboundProxyInspection | null>(null);

  const inspectOutbound = useCallback(async (draft: OutboundProxyDraft) => {
    try {
      const inspection = await StudioApi.inspectOutboundProxy({
        mode: draft.mode,
        protocol: draft.protocol,
        host: draft.host,
        port: draft.port,
        fallback_to_direct: draft.fallbackToDirect,
      });
      setOutboundInspection(inspection);
      return inspection;
    } catch {
      setOutboundInspection(null);
      return null;
    }
  }, []);

  useEffect(() => {
    if (activeTab === "network" && localConfig) {
      void inspectOutbound(readOutboundProxy(localConfig));
    }
  }, [activeTab, localConfig, inspectOutbound]);

  const handleTestOutboundProxy = async (draft: OutboundProxyDraft) => {
    setIsTestingOutbound(true);
    setOutboundTestResult(null);
    try {
      const res = await StudioApi.testOutboundProxy({
        mode: draft.mode,
        protocol: draft.protocol,
        host: draft.host,
        port: draft.port,
        fallback_to_direct: draft.fallbackToDirect,
        ...(draft.username?.trim()
          ? { auth: { username: draft.username.trim(), password: draft.password ?? "" } }
          : {}),
      });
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
    } catch (err: any) {
      setOutboundTestResult({
        success: false,
        latency_ms: 0,
        direct: false,
        fell_back_to_direct: false,
        session_verified: false,
        error: err?.message || "网络探测异常",
      });
      notify.error(t('settingsOutboundTestFailed', { error: err?.message || s.commonUnknown }));
    } finally {
      setIsTestingOutbound(false);
    }
  };

  const handleSaveOutboundProxy = async (draft: OutboundProxyDraft) => {
    if (!localConfig) return;
    const updated = writeOutboundProxy(localConfig, draft);
    await runConfigSave(
      () => StudioApi.saveConfig(updated),
      () => {
        setLocalConfig(updated);
        notify.success(s.settingsOutboundProxySaved);
        onRefresh();
      },
      (error) => {
        // 触发 savedConfig 同步，恢复卡片中已乐观修改的代理草稿。
        setLocalConfig((current) => current ? { ...current } : current);
        notify.error(`保存出站代理配置失败: ${configSaveErrorMessage(error)}`);
      },
    );
  };

  return {
    outboundInspection, isTestingOutbound, outboundTestResult, handleSaveOutboundProxy,
    handleTestOutboundProxy, setOutboundTestResult
  };
}
