import React, { useState, useEffect, useCallback } from "react";
import type { AppConfig } from "../../types";
import { useTranslation } from "../../i18n";
import { notify } from "../../stores/useNotificationStore";
import { useConfigStore } from "../../stores/useConfigStore";
import { useThemeStore } from "../../stores/useThemeStore";
import { useUpdateStore } from "../../stores/useUpdateStore";
import { configSaveErrorMessage, runConfigSave } from "../../utils/configSave";
import { useGatewayPort } from "./hooks/useGatewayPort";
import { dragRegionStyle, noDragStyle, titleBarRightSafePadding } from "../../utils/windowControls";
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

      <div ref={tabContentRef} className="@container flex-1 min-h-0 overflow-y-auto px-4 pt-4 pb-12 sm:px-6 lg:px-8">
        <div className="w-full">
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
    <header
      className="z-20 shrink-0 border-b px-4 pt-5 pb-3 sm:px-6 lg:px-8 app-region-drag"
      data-app-region="drag"
      style={{
        ...dragRegionStyle,
        borderColor: 'color-mix(in srgb, var(--md-sys-color-outline-variant) 55%, transparent)',
      }}
    >
      <div
        className="flex w-full flex-wrap items-center gap-x-5 gap-y-2.5"
        style={{ paddingRight: titleBarRightSafePadding() }}
      >
        <h1 className="shrink-0 text-xl font-bold tracking-tight text-[var(--studio-text-accent)] sm:text-2xl">
          {s.settingsTitle}
        </h1>

        <div data-app-region="no-drag" style={noDragStyle}>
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
      </div>
    </header>
  );
}
