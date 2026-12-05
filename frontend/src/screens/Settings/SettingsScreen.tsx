import React, { useState, useEffect, useCallback } from "react";
import type { AppConfig, SystemSummary } from "../../types";
import { useTranslation } from "../../i18n";
import { notify } from "../../stores/useNotificationStore";
import { useConfigStore } from "../../stores/useConfigStore";
import { useThemeStore } from "../../stores/useThemeStore";
import { useUpdateStore } from "../../stores/useUpdateStore";
import { configSaveErrorMessage, runConfigSave } from "../../utils/configSave";
import { useGatewayPort } from "./hooks/useGatewayPort";
import { dragRegionStyle } from "../../utils/windowControls";
import { GeneralSettingsSection, type HostPathKey } from "./sections/GeneralSettingsSection";
import { DataSettingsSection } from "./sections/DataSettingsSection";
import { SubagentModelSettingsSection } from "./sections/SubagentModelSettingsSection";
import { PerformanceSettingsSection } from "./sections/PerformanceSettingsSection";
import { AboutSettingsSection } from "./sections/AboutSettingsSection";
import { useCustomHostPathDialog } from "../../components/host/CustomHostPathDialog";
import { HostComposerCdpPanel } from "../../components/host/HostComposerCdpPanel";
import { StudioSegmented } from "../../components/ui/StudioSegmented";
import { HostDeveloperModeCard } from "./sections/HostDeveloperModeCard";
import { useTabContentTransition } from "../../components/motion/motionPrimitives";
import {
  SETTINGS_SECTION_ORDER,
  isSectionVisible,
  settingsSectionIcon,
  settingsSectionTitle,
  visibleSections,
  type SettingsSectionId,
} from "./components/SettingsSection";
import { NetworkSettingsTab } from './sections/NetworkSettingsTab';
import { useOutboundProxySettings } from './hooks/useOutboundProxySettings';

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
  const storeConfig = useConfigStore((s) => s.config);
  const activeConfig = propConfig ?? storeConfig;

  const [activeTab, setActiveTab] = useState<SettingsSectionId>(initialSection);

  useEffect(() => {
    setActiveTab(initialSection);
  }, [initialSection]);

  const handleUpdateConfig = useSaveConfig(activeConfig);
  const gateway = useGatewayPort(activeConfig, handleUpdateConfig);
  const outbound = useOutboundProxySettings({ activeTab, activeConfig, onRefresh });
  const { openHostPathDialog, hostPathDialog } = useCustomHostPathDialog({
    config: activeConfig,
    onSaved: onRefresh,
  });

  const developerMode = Boolean(activeConfig?.developer_mode);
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
          activeConfig={activeConfig}
          handleUpdateConfig={handleUpdateConfig}
          gateway={gateway}
          outbound={outbound}
          onConfigureHostPath={openHostPathDialog}
        />
      </div>

      {hostPathDialog}
    </div>
  );
};

interface SettingsTabBodyProps {
  activeTab: SettingsSectionId;
  activeConfig: AppConfig | null;
  handleUpdateConfig: (patch: Partial<AppConfig> & Record<string, unknown>) => Promise<boolean>;
  gateway: ReturnType<typeof useGatewayPort>;
  outbound: ReturnType<typeof useOutboundProxySettings>;
  onConfigureHostPath: (key: HostPathKey, title: string) => void;
}

function SettingsTabBody({
  activeTab,
  activeConfig,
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
            config={activeConfig}
            onUpdateConfig={handleUpdateConfig}
            onConfigureHostPath={onConfigureHostPath}
          />
          <HostComposerCdpPanel
            variant="settings"
            onConfigSaved={(cfg) => useConfigStore.getState().patchConfig({ composer_hud: cfg })}
          />
          {Boolean(activeConfig?.developer_mode) && (
            <HostDeveloperModeCard config={activeConfig} />
          )}
        </div>
      );
    case "network":
      return <NetworkSettingsTab gateway={gateway} outbound={outbound} />;
    case "subagent":
      return <SubagentModelSettingsSection config={activeConfig} onUpdateConfig={handleUpdateConfig} />;
    case "data":
      return <DataSettingsSection config={activeConfig} onUpdateConfig={handleUpdateConfig} />;
    case "performance":
      return <PerformanceSettingsSection enabled={Boolean(activeConfig?.developer_mode)} />;
    case "about":
      return <AboutSettingsSection config={activeConfig} onUpdateConfig={handleUpdateConfig} />;
  }
}

function useSaveConfig(activeConfig: AppConfig | null) {
  const { t, s } = useTranslation();
  return useCallback(
    async (patch: Partial<AppConfig> & Record<string, unknown>) => {
      if (!activeConfig) return false;
      return runConfigSave(
        () => useConfigStore.getState().patchAndSave(patch, activeConfig),
        () => {
          notify.success(s.settingsConfigSaved);
        },
        (error) => {
          // 常规分区会先预览动效开关，失败时恢复已保存值。
          if ('reduce_motion' in patch) {
            useThemeStore.getState().setReduceMotion(Boolean(activeConfig.reduce_motion));
          }
          notify.error(t('settingsConfigSaveFailed', { error: configSaveErrorMessage(error) }));
        },
      );
    },
    [activeConfig, s.settingsConfigSaved, t],
  );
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
    <div className="shrink-0 px-8 pb-4 space-y-4 z-20">
      <div className="-mx-8 px-8 pt-8 pb-1 app-region-drag" data-app-region="drag" style={dragRegionStyle}>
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
