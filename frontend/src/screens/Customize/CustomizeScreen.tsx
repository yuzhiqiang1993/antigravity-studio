import React, { useEffect, useState } from 'react';
import { FlaskConical, Monitor, Palette } from 'lucide-react';
import { useTranslation } from '../../i18n';
import { useConfigStore } from '../../stores/useConfigStore';
import { useThemeWorkbenchStore } from '../../stores/useThemeWorkbenchStore';
import { dragRegionStyle, noDragStyle } from '../../utils/windowControls';
import { StudioSegmented } from '../../components/ui/StudioSegmented';
import { useCustomHostPathDialog } from '../../components/host/CustomHostPathDialog';
import { useTabContentTransition } from '../../components/motion/motionPrimitives';
import { useThemeWorkbench } from './workbench/hooks/useThemeWorkbench';
import { ThemeWorkbench } from './workbench/ThemeWorkbench';
import { HostThemesSection } from './sections/HostThemesSection';
import { HostSettingsSection } from './sections/HostSettingsSection';
import { HostDeveloperModeCard } from './sections/HostDeveloperModeCard';

type HostEnhanceTabId = 'host' | 'themes' | 'experiments';
const HOST_ENHANCE_TAB_ORDER: HostEnhanceTabId[] = ['host', 'themes', 'experiments'];

interface CustomizeScreenProps {
  onRefresh?: () => void;
}

function HostEnhanceHeader({
  activeTab,
  onSelectTab,
}: {
  activeTab: HostEnhanceTabId;
  onSelectTab: (tab: HostEnhanceTabId) => void;
}) {
  const { s } = useTranslation();
  return (
    <header
      className="flex min-h-[60px] shrink-0 flex-wrap items-center justify-between gap-x-4 gap-y-2 border-b px-4 py-2.5 sm:px-6 app-region-drag"
      data-app-region="drag"
      style={{
        ...dragRegionStyle,
        borderColor: 'color-mix(in srgb, var(--md-sys-color-outline-variant) 70%, transparent)',
      }}
    >
      <h1 className="shrink-0 text-[18px] font-bold tracking-tight text-[var(--studio-text-accent)] sm:text-[20px]">
        {s.hostEnhancePageTitle}
      </h1>

      <div className="flex max-w-full shrink-0 items-center overflow-x-auto" data-app-region="no-drag" style={noDragStyle}>
        <StudioSegmented<HostEnhanceTabId>
          size="sm"
          value={activeTab}
          onChange={onSelectTab}
          options={[
            { value: 'host', label: s.hostEnhanceTabConfig, icon: <Monitor size={14} /> },
            { value: 'themes', label: s.hostEnhanceTabThemes, icon: <Palette size={14} /> },
            { value: 'experiments', label: s.settingsExperimentsTab, icon: <FlaskConical size={14} /> },
          ]}
        />
      </div>
    </header>
  );
}

/**
 * 宿主增强一级页面：统一承载 Antigravity 宿主配置、宿主主题插件库与宿主实验开关。
 */
export const CustomizeScreen: React.FC<CustomizeScreenProps> = ({ onRefresh = () => {} }) => {
  const activeConfig = useConfigStore((st) => st.config);
  const fetchCatalog = useThemeWorkbenchStore((st) => st.fetchCatalog);
  const workbenchOpen = useThemeWorkbenchStore((st) => st.isOpen);

  const [activeTab, setActiveTab] = useState<HostEnhanceTabId>('themes');
  const tabContentRef = useTabContentTransition<HTMLDivElement>(activeTab, HOST_ENHANCE_TAB_ORDER);
  const workbench = useThemeWorkbench();
  const { openHostPathDialog, hostPathDialog } = useCustomHostPathDialog({
    config: activeConfig,
    onSaved: onRefresh,
  });

  useEffect(() => {
    void fetchCatalog();
  }, [fetchCatalog]);

  if (workbenchOpen) {
    return <ThemeWorkbench controller={workbench} />;
  }

  return (
    <div className="flex h-full flex-col overflow-hidden bg-transparent text-[var(--md-sys-color-on-background)] select-none">
      <HostEnhanceHeader activeTab={activeTab} onSelectTab={setActiveTab} />

      <div ref={tabContentRef} className="@container min-h-0 flex-1 overflow-y-auto px-4 py-5 pb-12 sm:px-6 lg:px-8">
        <div className="mx-auto w-full max-w-[1440px]">
          {activeTab === 'host' && (
            <HostSettingsSection config={activeConfig} onConfigureHostPath={openHostPathDialog} />
          )}
          {activeTab === 'themes' && <HostThemesSection controller={workbench} />}
          {activeTab === 'experiments' && <HostDeveloperModeCard config={activeConfig} />}
        </div>
      </div>

      {hostPathDialog}
    </div>
  );
};
