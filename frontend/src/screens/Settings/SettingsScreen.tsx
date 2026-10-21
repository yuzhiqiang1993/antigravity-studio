import React, { useState, useEffect, useCallback } from "react";
import {
  Network,
  RefreshCw,
} from "lucide-react";
import type { AppConfig, SystemSummary } from "../../types";
import { useTranslation } from "../../i18n";
import { StudioApi } from "../../ipc/bindings";
import { notify } from "../../stores/useNotificationStore";
import { useModelStore } from "../../stores/useModelStore";
import { useThemeStore } from "../../stores/useThemeStore";
import { configSaveErrorMessage, runConfigSave } from "../../utils/configSave";
import { DEFAULT_GATEWAY_PORT } from "../../utils/gatewayPort";
import { dragRegionStyle, handleTitleBarDoubleClick } from "../../utils/windowControls";
import type { OutboundProxyInspection } from "../../mygo";

// 1:1 对齐 CMP Settings 分区分面组件
import { GeneralSettingsSection, type HostPathKey } from "./sections/GeneralSettingsSection";
import {
  OutboundProxySettingsCard,
  readOutboundProxy,
  writeOutboundProxy,
  type OutboundProxyDraft,
  type OutboundProxyTestResult,
} from "./components/OutboundProxySettingsCard";
import { DataSettingsSection } from "./sections/DataSettingsSection";
import { SubagentModelSettingsSection } from "./sections/SubagentModelSettingsSection";
import { PerformanceSettingsSection } from "./sections/PerformanceSettingsSection";
import { AboutSettingsSection } from "./sections/AboutSettingsSection";
import { CustomHostPathDialog } from "./dialogs/CustomHostPathDialog";
import { SettingsCard } from "./components/SettingRow";
import {
  isSectionVisible,
  settingsSectionIcon,
  settingsSectionTitle,
  visibleSections,
  type SettingsSectionId,
} from "./components/SettingsSection";

interface SettingsScreenProps {
  config?: AppConfig | null;
  summary?: SystemSummary | null;
  onRefresh?: () => void;
  initialSection?: SettingsSectionId;
}

export const SettingsScreen: React.FC<SettingsScreenProps> = ({
  config: propConfig,
  onRefresh = () => {},
  initialSection = "general",
}) => {
  const storeConfig = useModelStore((s) => s.config);
  const activeConfig = propConfig ?? storeConfig;
  const { s } = useTranslation();
  const str: Record<string, string> = s as any;

  const [activeTab, setActiveTab] = useState<SettingsSectionId>(initialSection);
  const [localConfig, setLocalConfig] = useState<AppConfig | null>(activeConfig);

  // 本地代理端口
  const [proxyPort, setProxyPort] = useState(activeConfig?.go_proxy_port || DEFAULT_GATEWAY_PORT);
  const [isRestartingProxy, setIsRestartingProxy] = useState(false);

  // 出站代理真实测试状态
  const [isTestingOutbound, setIsTestingOutbound] = useState(false);
  const [outboundTestResult, setOutboundTestResult] = useState<OutboundProxyTestResult | null>(null);
  const [outboundInspection, setOutboundInspection] = useState<OutboundProxyInspection | null>(null);

  // 自定义宿主路径弹窗状态
  const [customHostPathDialogState, setCustomHostPathDialogState] = useState<{
    key: HostPathKey;
    title: string;
    path: string;
  } | null>(null);

  useEffect(() => {
    if (activeConfig) {
      setLocalConfig(activeConfig);
      setProxyPort(activeConfig.go_proxy_port || DEFAULT_GATEWAY_PORT);
    }
  }, [activeConfig]);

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
    if (localConfig) void inspectOutbound(readOutboundProxy(localConfig));
  }, [localConfig, inspectOutbound]);

  const developerMode = Boolean(localConfig?.developer_mode);
  const sections = visibleSections(developerMode);

  useEffect(() => {
    if (!isSectionVisible(activeTab, developerMode)) {
      setActiveTab("general");
    }
  }, [activeTab, developerMode]);

  const handleUpdateConfig = useCallback(
    async (patch: Partial<AppConfig> & Record<string, unknown>) => {
      if (!localConfig) return false;
      const next = { ...localConfig, ...patch } as AppConfig;
      return runConfigSave(
        () => StudioApi.saveConfig(next),
        () => {
          setLocalConfig(next);
          notify.success("配置已保存");
          onRefresh();
        },
        (error) => {
          // 常规分区会先预览动效开关，失败时恢复已保存值。
          if ('reduce_motion' in patch) {
            useThemeStore.getState().setReduceMotion(Boolean(localConfig.reduce_motion));
          }
          notify.error(`保存配置失败: ${configSaveErrorMessage(error)}`);
        },
      );
    },
    [localConfig, onRefresh]
  );

  const handleRestartProxy = async () => {
    setIsRestartingProxy(true);
    try {
      const port = await StudioApi.restartProxy(proxyPort);
      setProxyPort(port);
      if (await handleUpdateConfig({ go_proxy_port: port })) {
        notify.success(`本地代理已成功重启在端口 ${port}`);
      }
    } catch (err: any) {
      notify.error(`重启本地代理失败: ${err?.message || "端口占用"}`);
    } finally {
      setIsRestartingProxy(false);
    }
  };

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
      });
      setOutboundTestResult(res);
      if (res?.success) {
        notify.success("出站网络代理连通性测试通过！");
      } else {
        notify.error(`出站网络代理测试失败: ${res?.error || "连接超时"}`);
      }
    } catch (err: any) {
      setOutboundTestResult({
        success: false,
        latencyMs: 0,
        direct: false,
        fellBackToDirect: false,
        error: err?.message || "网络探测异常",
      });
      notify.error(`探测失败: ${err?.message || "未知错误"}`);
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
        notify.success("出站代理配置已成功保存并生效");
        onRefresh();
      },
      (error) => {
        // 触发 savedConfig 同步，恢复卡片中已乐观修改的代理草稿。
        setLocalConfig((current) => current ? { ...current } : current);
        notify.error(`保存出站代理配置失败: ${configSaveErrorMessage(error)}`);
      },
    );
  };

  return (
    <div className="flex flex-col h-full overflow-hidden bg-transparent text-[var(--md-sys-color-on-background)] select-none">
      {/* 顶部固定吸顶区（标题 + 6 大 Tab 切换栏，固定在顶部不参与滚动） */}
      <div className="shrink-0 px-8 pt-7 pb-4 space-y-4 z-20">
        <div className="py-1 app-region-drag" data-app-region="drag" style={dragRegionStyle} onDoubleClick={handleTitleBarDoubleClick}>
          <h1 className="text-2xl font-bold text-[var(--md-sys-color-primary)] tracking-tight">
            {str.settingsTitle || "应用偏好与配置"}
          </h1>
        </div>

        {/* 分区 Tab 切换栏（固定在顶部，切换时不随下方内容滚动） */}
        <div className="flex items-center bg-[var(--md-sys-color-surface-container)] p-1.5 rounded-2xl border border-[var(--md-sys-color-outline-variant)] w-fit flex-wrap gap-1">
          {sections.map((section) => (
            <button
              key={section}
              onClick={() => setActiveTab(section)}
              className={`flex items-center space-x-2 px-3.5 py-1.5 rounded-xl text-xs font-bold transition-all cursor-pointer ${
                activeTab === section
                  ? "bg-[var(--md-sys-color-surface)] text-[var(--md-sys-color-primary)] shadow-xs"
                  : "text-slate-500 hover:text-slate-700"
              }`}
            >
              {settingsSectionIcon(section, 14)}
              <span>{settingsSectionTitle(section, s)}</span>
            </button>
          ))}
        </div>
      </div>

      {/* 下方设置内容独立滚动容器 */}
      <div className="flex-1 min-h-0 overflow-y-auto px-8 pb-12 space-y-6">

      {/* ── Tab 1: 常规偏好 (GeneralSettingsSection) ── */}
      {activeTab === "general" && (
        <GeneralSettingsSection
          config={localConfig}
          onUpdateConfig={handleUpdateConfig}
          onConfigureHostPath={(key, title) => {
            const currentPath = (localConfig?.custom_host_paths as any)?.[key] || "";
            setCustomHostPathDialogState({ key, title, path: currentPath });
          }}
        />
      )}

      {/* ── Tab 2: 网络代理 (Local Proxy Port & OutboundProxySettingsCard) ── */}
      {activeTab === "network" && (
        <div className="flex w-full flex-col gap-4">
          {/* 本地代理端口配置卡片 */}
          <SettingsCard title="本地网关服务端口" icon={<Network size={18} />}>
            <div className="flex items-center justify-between py-1">
              <div>
                <div className="text-xs font-bold text-slate-700">网关监听端口 (HTTP 反向代理)</div>
                <div className="text-[11px] text-slate-400 mt-0.5">
                  Studio 本地反向代理服务器监听的端口号 (默认 8321，遇占用自动顺延)
                </div>
              </div>
              <div className="flex items-center gap-2">
                <input
                  type="number"
                  value={proxyPort}
                  onChange={(e) => setProxyPort(Number(e.target.value))}
                  className="w-24 px-3 py-1.5 rounded-xl border border-slate-200 text-xs text-center font-mono font-bold"
                />
                <button
                  type="button"
                  onClick={handleRestartProxy}
                  disabled={isRestartingProxy}
                  className="px-3.5 py-1.5 rounded-xl bg-sky-500 hover:bg-sky-600 text-white text-xs font-bold cursor-pointer shadow-xs disabled:opacity-50 flex items-center gap-1"
                >
                  {isRestartingProxy && <RefreshCw size={12} className="animate-spin" />}
                  <span>应用端口</span>
                </button>
              </div>
            </div>
          </SettingsCard>

          {/* 出站代理设置卡片 (真实探测与网络配置) */}
          <OutboundProxySettingsCard
            title={str.settingsOutboundCardTitle || "出站网络代理"}
            icon={<Network size={18} />}
            savedConfig={readOutboundProxy(localConfig)}
            inspection={outboundInspection}
            environmentProxyLabel={
              outboundInspection?.environment_proxy
                ? `${outboundInspection.environment_proxy.host}:${outboundInspection.environment_proxy.port}`
                : undefined
            }
            isTesting={isTestingOutbound}
            testResult={outboundTestResult}
            onSave={handleSaveOutboundProxy}
            onTest={handleTestOutboundProxy}
            onClearTestResult={() => setOutboundTestResult(null)}
          />
        </div>
      )}

      {/* ── Tab 3: 子代理模型策略 ── */}
      {activeTab === "subagent" && (
        <SubagentModelSettingsSection config={localConfig} onUpdateConfig={handleUpdateConfig} />
      )}

      {/* ── Tab 4: 数据存储与日志 (DataSettingsSection) ── */}
      {activeTab === "data" && (
        <DataSettingsSection config={localConfig} onUpdateConfig={handleUpdateConfig} />
      )}

      {/* ── Tab 5: 性能监控与物理指标诊断 ── */}
      {activeTab === "performance" && (
        <PerformanceSettingsSection enabled={Boolean(localConfig?.developer_mode)} />
      )}

      {/* ── Tab 6: 关于分区 (AboutSettingsSection) ── */}
      {activeTab === "about" && (
        <AboutSettingsSection config={localConfig} onUpdateConfig={handleUpdateConfig} />
      )}
      </div>

      {/* 自定义宿主安装路径对话框 */}
      {customHostPathDialogState && (
        <CustomHostPathDialog
          hostKey={customHostPathDialogState.key}
          hostTitle={customHostPathDialogState.title}
          initialPath={customHostPathDialogState.path}
          onSave={async (newPath) => {
            const currentPaths = { ...(localConfig?.custom_host_paths || {}) };
            if (newPath) {
              currentPaths[customHostPathDialogState.key] = newPath;
            } else {
              delete currentPaths[customHostPathDialogState.key];
            }
            return handleUpdateConfig({ custom_host_paths: currentPaths });
          }}
          onDismiss={() => setCustomHostPathDialogState(null)}
        />
      )}
    </div>
  );
};
