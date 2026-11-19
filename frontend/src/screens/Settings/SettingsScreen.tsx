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
import { useUpdateStore } from "../../stores/useUpdateStore";
import { configSaveErrorMessage, runConfigSave } from "../../utils/configSave";
import { DEFAULT_GATEWAY_PORT } from "../../utils/gatewayPort";

/** 本地网关端口的可提交区间，与后端 `Server.Start` 的有效范围一致。 */
const MIN_GATEWAY_PORT = 1024;
const MAX_GATEWAY_PORT = 65535;
import { dragRegionStyle } from "../../utils/windowControls";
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
import { NetworkDiagnosisCard } from "./components/NetworkDiagnosisCard";
import { SettingsCard, SettingRow } from "./components/SettingRow";
import { StudioSegmented } from "../../components/StudioSegmented";
import { HostComposerCdpPanel } from "../../components/HostComposerCdpPanel";
import { useTabContentTransition } from "../../components/motion/gsapMotion";
import {
  SETTINGS_SECTION_ORDER,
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
  const showUpdateBadge = useUpdateStore((s) => s.hasNewVersionBadge || s.downloadState.status === "downloading");
  const activeConfig = propConfig ?? storeConfig;
  const { s, t } = useTranslation();
  const str: Record<string, string> = s as any;

  const [activeTab, setActiveTab] = useState<SettingsSectionId>(initialSection);
  const [localConfig, setLocalConfig] = useState<AppConfig | null>(activeConfig);

  // 本地代理端口
  const [proxyPort, setProxyPort] = useState(activeConfig?.go_proxy_port || DEFAULT_GATEWAY_PORT);
  const [proxyPortError, setProxyPortError] = useState<string | null>(null);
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
    if (activeTab === "network" && localConfig) {
      void inspectOutbound(readOutboundProxy(localConfig));
    }
  }, [activeTab, localConfig, inspectOutbound]);

  const developerMode = Boolean(localConfig?.developer_mode);
  const sections = visibleSections(developerMode);
  const tabContentRef = useTabContentTransition<HTMLDivElement>(activeTab, SETTINGS_SECTION_ORDER);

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
          useModelStore.getState().applyConfig(next);
          notify.success("配置已保存");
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
    [localConfig]
  );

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
    } catch (err: any) {
      notify.error(t("settingsPortRestartFailed", { error: err?.message || "端口占用" }));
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

  return (
    <div className="flex flex-col h-full overflow-hidden bg-transparent text-[var(--md-sys-color-on-background)] select-none">
      {/* 顶部固定吸顶区（标题 + 6 大 Tab 切换栏，固定在顶部不参与滚动） */}
      <div className="shrink-0 px-8 pt-7 pb-4 space-y-4 z-20">
        <div className="py-1 app-region-drag" data-app-region="drag" style={dragRegionStyle}>
          <h1 className="text-2xl font-bold text-[var(--studio-text-accent)] tracking-tight">
            {str.settingsTitle || "应用偏好与配置"}
          </h1>
        </div>

        {/* 分区 Tab 切换栏（固定在顶部，切换时不随下方内容滚动） */}
        <StudioSegmented<SettingsSectionId>
          size="md"
          value={activeTab}
          onChange={setActiveTab}
          className="w-fit flex-wrap"
          options={sections.map((section) => ({
            value: section,
            label: settingsSectionTitle(section, s),
            icon: settingsSectionIcon(section, 14),
            badge: section === "about" && showUpdateBadge ? (
              <span className="flex items-center">
                <span aria-hidden="true" className="h-2 w-2 rounded-full bg-[var(--md-sys-color-primary)]" />
                <span className="sr-only">{s.updateAvailableTitle}</span>
              </span>
            ) : undefined,
          }))}
        />
      </div>

      {/* 下方设置内容独立滚动容器 */}
      <div ref={tabContentRef} className="flex-1 min-h-0 overflow-y-auto px-8 pb-12 space-y-6">

      {/* ── Tab 1: 常规偏好 (GeneralSettingsSection) ── */}
      {activeTab === "general" && (
        <div className="flex w-full flex-col gap-4">
          <GeneralSettingsSection
            config={localConfig}
            onUpdateConfig={handleUpdateConfig}
            onConfigureHostPath={(key, title) => {
              const currentPath = (localConfig?.custom_host_paths as any)?.[key] || "";
              setCustomHostPathDialogState({ key, title, path: currentPath });
            }}
          />
          <HostComposerCdpPanel
            variant="settings"
            onConfigSaved={(cfg) =>
              setLocalConfig((prev) => (prev ? { ...prev, composer_hud: cfg } : prev))
            }
          />
        </div>
      )}

      {/* ── Tab 2: 网络代理 (Local Proxy Port & OutboundProxySettingsCard) ── */}
      {activeTab === "network" && (
        <div className="flex w-full flex-col gap-4">
          {/* 网络体检：分层探测后给出唯一结论，放在代理配置之前 */}
          <NetworkDiagnosisCard />

          {/* 本地代理端口配置卡片 */}
          <SettingsCard title={s.settingsLocalProxyTitle} icon={<Network size={18} />}>
            <SettingRow
              icon={<Network size={18} />}
              title={s.settingsPort}
              description={s.settingsPortDescription}
              error={proxyPortError}
            >
              <div className="flex items-center gap-2">
                <input
                  type="number"
                  min={MIN_GATEWAY_PORT}
                  max={MAX_GATEWAY_PORT}
                  value={proxyPort}
                  onChange={(e) => {
                    const next = Number(e.target.value);
                    setProxyPort(next);
                    setProxyPortError(
                      Number.isInteger(next) && next >= MIN_GATEWAY_PORT && next <= MAX_GATEWAY_PORT
                        ? null
                        : t("settingsPortInvalidRange", { min: MIN_GATEWAY_PORT, max: MAX_GATEWAY_PORT }),
                    );
                  }}
                  onKeyDown={(e) => {
                    if (e.key === "Enter") void handleRestartProxy();
                  }}
                  className="w-24 px-3 py-1.5 rounded-xl border text-xs text-center font-mono font-bold"
                  style={{
                    borderColor: proxyPortError
                      ? "var(--md-sys-color-error)"
                      : "var(--md-sys-color-outline-variant)",
                    backgroundColor: "var(--md-sys-color-surface-variant)",
                    color: "var(--md-sys-color-on-surface)",
                  }}
                />
                <button
                  type="button"
                  onClick={handleRestartProxy}
                  disabled={isRestartingProxy || Boolean(proxyPortError)}
                  className="px-3.5 py-1.5 rounded-xl bg-[var(--md-sys-color-primary)] text-[var(--md-sys-color-on-primary)] text-xs font-bold cursor-pointer disabled:opacity-50 flex items-center gap-1"
                >
                  {isRestartingProxy && <RefreshCw size={12} className="animate-spin" />}
                  <span>{isRestartingProxy ? t("settingsPortApplying") : t("settingsPortApply")}</span>
                </button>
              </div>
            </SettingRow>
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
