import React, { useState, useEffect, useCallback } from "react";
import type { AppConfig } from "../../types";
import { useTranslation } from "../../i18n";
import { notify } from "../../stores/useNotificationStore";
import { useConfigStore } from "../../stores/useConfigStore";
import { useThemeStore } from "../../stores/useThemeStore";
import { useUpdateStore } from "../../stores/useUpdateStore";
import { configSaveErrorMessage, runConfigSave } from "../../utils/configSave";
import { useGatewayPort } from "./hooks/useGatewayPort";
import { dragRegionStyle } from "../../utils/windowControls";
import { GeneralSettingsSection } from "./sections/GeneralSettingsSection";
import { DataSettingsSection } from "./sections/DataSettingsSection";
import { SubagentModelSettingsSection } from "./sections/SubagentModelSettingsSection";
import { PerformanceSettingsSection } from "./sections/PerformanceSettingsSection";
import { AboutSettingsSection } from "./sections/AboutSettingsSection";
import { StudioSegmented } from "../../components/ui/StudioSegmented";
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

interface SettingsScreenProps {
  config?: AppConfig | null;
  onRefresh?: () => void;
  initialSection?: SettingsSectionId;
  initialSectionNonce?: number;
}

export const SettingsScreen: React.FC<SettingsScreenProps> = ({
  config: propConfig,
  onRefresh = () => {},
  initialSection = "general",
  initialSectionNonce = 0,
}) => {
  const activeConfig = useConfigStore((s) => propConfig ?? s.config);
  const [activeTab, setActiveTab] = useState<SettingsSectionId>(initialSection);

  useEffect(() => {
    setActiveTab(initialSection);
  }, [initialSection, initialSectionNonce]);

  const handleUpdateConfig = useSaveConfig(activeConfig);
  const gateway = useGatewayPort(activeConfig);
  const developerMode = Boolean(activeConfig?.developer_mode);
  const tabContentRef = useTabContentTransition<HTMLDivElement>(activeTab, SETTINGS_SECTION_ORDER);

  useEffect(() => {
    if (!isSectionVisible(activeTab, developerMode)) {
      setActiveTab("general");
    }
  }, [activeTab, developerMode]);

  return (
    <div className="flex flex-col h-full overflow-hidden bg-transparent text-[var(--md-sys-color-on-background)] select-none">
      <SettingsTabHeader
        developerMode={developerMode}
        activeTab={activeTab}
        setActiveTab={setActiveTab}
      />

      <div ref={tabContentRef} className="flex-1 min-h-0 overflow-y-auto px-8 py-5 pb-12">
        <div className="w-full max-w-5xl space-y-6">
          <SettingsTabBody
            activeTab={activeTab}
            activeConfig={activeConfig}
            handleUpdateConfig={handleUpdateConfig}
            gateway={gateway}
            onRefresh={onRefresh}
          />
        </div>
      </div>
    </div>
  );
};

interface SettingsTabBodyProps {
  activeTab: SettingsSectionId;
  activeConfig: AppConfig | null;
  handleUpdateConfig: (patch: Partial<AppConfig> & Record<string, unknown>) => Promise<boolean>;
  gateway: ReturnType<typeof useGatewayPort>;
  onRefresh: () => void;
}

function SettingsTabBody({
  activeTab,
  activeConfig,
  handleUpdateConfig,
  gateway,
  onRefresh,
}: SettingsTabBodyProps) {
  switch (activeTab) {
    case "general":
      return (
        <GeneralSettingsSection
          config={activeConfig}
          onUpdateConfig={handleUpdateConfig}
        />
      );
    case "network":
      return (
        <NetworkSettingsTab
          config={activeConfig}
          onUpdateConfig={handleUpdateConfig}
          gateway={gateway}
          onRefresh={onRefresh}
        />
      );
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
    <div
      className="shrink-0 border-b px-8 pb-4 space-y-4 z-20"
      style={{ borderColor: 'color-mix(in srgb, var(--md-sys-color-outline-variant) 60%, transparent)' }}
    >
      <div className="-mx-8 px-8 pt-8 pb-1 app-region-drag" data-app-region="drag" style={dragRegionStyle}>
        <h1 className="text-2xl font-bold text-[var(--studio-text-accent)] tracking-tight">
          {s.settingsTitle}
        </h1>
      </div>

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
