import React, { useState, useEffect, useCallback } from "react";
import type { AppConfig, SystemSummary } from "../../types";
import { useTranslation } from "../../i18n";
import { StudioApi } from "../../ipc/bindings";
import { notify } from "../../stores/useNotificationStore";
import { useModelStore } from "../../stores/useModelStore";
import { useThemeStore } from "../../stores/useThemeStore";
import { useUpdateStore } from "../../stores/useUpdateStore";
import { configSaveErrorMessage, runConfigSave } from "../../utils/configSave";
import { useGatewayPort } from "./useGatewayPort";
import { dragRegionStyle } from "../../utils/windowControls";
import { GeneralSettingsSection, type HostPathKey } from "./sections/GeneralSettingsSection";
import { DataSettingsSection } from "./sections/DataSettingsSection";
import { SubagentModelSettingsSection } from "./sections/SubagentModelSettingsSection";
import { PerformanceSettingsSection } from "./sections/PerformanceSettingsSection";
import { AboutSettingsSection } from "./sections/AboutSettingsSection";
import { CustomHostPathDialog } from "../../components/CustomHostPathDialog";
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
import { NetworkSettingsTab } from './NetworkSettingsTab';
import { useOutboundProxySettings } from './useOutboundProxySettings';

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

  const [activeTab, setActiveTab] = useState<SettingsSectionId>(initialSection);
  const [localConfig, setLocalConfig] = useState<AppConfig | null>(activeConfig);

  useEffect(() => {
    setActiveTab(initialSection);
  }, [initialSection]);

  const handleUpdateConfig = useSaveConfig({ localConfig, setLocalConfig });
  const gateway = useGatewayPort(activeConfig, handleUpdateConfig);
  const outbound = useOutboundProxySettings({ activeTab, localConfig, setLocalConfig, onRefresh });

  // 自定义宿主路径弹窗状态
  const [customHostPathDialogState, setCustomHostPathDialogState] = useState<{
    key: HostPathKey;
    title: string;
    path: string;
  } | null>(null);

  useEffect(() => {
    if (activeConfig) {
      setLocalConfig(activeConfig);
    }
  }, [activeConfig]);

  const developerMode = Boolean(localConfig?.developer_mode);
  const tabContentRef = useTabContentTransition<HTMLDivElement>(activeTab, SETTINGS_SECTION_ORDER);

  useEffect(() => {
    if (!isSectionVisible(activeTab, developerMode)) {
      setActiveTab("general");
    }
  }, [activeTab, developerMode]);

  return (
    <div className="flex flex-col h-full overflow-hidden bg-transparent text-[var(--md-sys-color-on-background)] select-none">
      {/* 顶部固定吸顶区（标题 + 6 大 Tab 切换栏，固定在顶部不参与滚动） */}
      <SettingsTabHeader
        developerMode={developerMode}
        activeTab={activeTab}
        setActiveTab={setActiveTab}
      />

      {/* 下方设置内容独立滚动容器 */}
      <div ref={tabContentRef} className="flex-1 min-h-0 overflow-y-auto px-8 pb-12 space-y-6">
        <SettingsTabBody
          activeTab={activeTab}
          localConfig={localConfig}
          setLocalConfig={setLocalConfig}
          handleUpdateConfig={handleUpdateConfig}
          gateway={gateway}
          outbound={outbound}
          onConfigureHostPath={(key, title) => {
            const currentPath = (localConfig?.custom_host_paths as any)?.[key] || "";
            setCustomHostPathDialogState({ key, title, path: currentPath });
          }}
        />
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

interface SettingsTabBodyProps {
  activeTab: SettingsSectionId;
  localConfig: AppConfig | null;
  setLocalConfig: React.Dispatch<React.SetStateAction<AppConfig | null>>;
  handleUpdateConfig: (patch: Partial<AppConfig> & Record<string, unknown>) => Promise<boolean>;
  gateway: ReturnType<typeof useGatewayPort>;
  outbound: ReturnType<typeof useOutboundProxySettings>;
  onConfigureHostPath: (key: HostPathKey, title: string) => void;
}

function SettingsTabBody({
  activeTab,
  localConfig,
  setLocalConfig,
  handleUpdateConfig,
  gateway,
  outbound,
  onConfigureHostPath,
}: SettingsTabBodyProps) {
  switch (activeTab) {
    case "general":
      return (
        <div className="flex w-full flex-col gap-4">
          <GeneralSettingsSection
            config={localConfig}
            onUpdateConfig={handleUpdateConfig}
            onConfigureHostPath={onConfigureHostPath}
          />
          <HostComposerCdpPanel
            variant="settings"
            onConfigSaved={(cfg) =>
              setLocalConfig((prev) => (prev ? { ...prev, composer_hud: cfg } : prev))
            }
          />
        </div>
      );
    case "network":
      return <NetworkSettingsTab gateway={gateway} outbound={outbound} localConfig={localConfig} />;
    case "subagent":
      return <SubagentModelSettingsSection config={localConfig} onUpdateConfig={handleUpdateConfig} />;
    case "data":
      return <DataSettingsSection config={localConfig} onUpdateConfig={handleUpdateConfig} />;
    case "performance":
      return <PerformanceSettingsSection enabled={Boolean(localConfig?.developer_mode)} />;
    case "about":
      return <AboutSettingsSection config={localConfig} onUpdateConfig={handleUpdateConfig} />;
  }
}

interface UseSaveConfigProps {
  localConfig: AppConfig | null;
  setLocalConfig: React.Dispatch<React.SetStateAction<AppConfig | null>>;
}

function useSaveConfig({ localConfig, setLocalConfig }: UseSaveConfigProps) {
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

  return handleUpdateConfig;
}

interface SettingsTabHeaderProps {
  developerMode: boolean;
  activeTab: SettingsSectionId;
  setActiveTab: React.Dispatch<React.SetStateAction<SettingsSectionId>>;
}

function SettingsTabHeader({ developerMode, activeTab, setActiveTab }: SettingsTabHeaderProps) {
  const { s } = useTranslation();
  const showUpdateBadge = useUpdateStore((s) => s.hasNewVersionBadge || s.downloadState.status === "downloading");

  const sections = visibleSections(developerMode);

  return (
    <div className="shrink-0 px-8 pt-7 pb-4 space-y-4 z-20">
      <div className="py-1 app-region-drag" data-app-region="drag" style={dragRegionStyle}>
        <h1 className="text-2xl font-bold text-[var(--studio-text-accent)] tracking-tight">
          {s.settingsTitle || "应用偏好与配置"}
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
  );
}
