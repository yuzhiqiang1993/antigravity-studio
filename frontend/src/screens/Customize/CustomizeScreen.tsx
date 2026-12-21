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

type HostEnhanceTabId = 'themes' | 'host' | 'experiments';
const HOST_ENHANCE_TAB_ORDER: HostEnhanceTabId[] = ['themes', 'host', 'experiments'];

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
      className="z-20 shrink-0 border-b px-4 pt-5 pb-3 sm:px-6 lg:px-8 app-region-drag"
      data-app-region="drag"
      style={{
        ...dragRegionStyle,
        borderColor: 'color-mix(in srgb, var(--md-sys-color-outline-variant) 55%, transparent)',
      }}
    >
      <div className="flex w-full flex-wrap items-center gap-x-5 gap-y-2.5">
        <h1 className="shrink-0 text-xl font-bold tracking-tight text-[var(--studio-text-accent)] sm:text-2xl">
          {s.hostEnhancePageTitle}
        </h1>

        <div data-app-region="no-drag" style={noDragStyle}>
          <StudioSegmented<HostEnhanceTabId>
            size="md"
            value={activeTab}
            onChange={onSelectTab}
            className="w-fit flex-wrap"
            options={[
              { value: 'themes', label: s.hostEnhanceTabThemes, icon: <Palette size={14} /> },
              { value: 'host', label: s.hostEnhanceTabConfig, icon: <Monitor size={14} /> },
              { value: 'experiments', label: s.settingsExperimentsTab, icon: <FlaskConical size={14} /> },
            ]}
          />
        </div>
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

  return (
    <>
      {workbenchOpen && <ThemeWorkbench controller={workbench} />}
      <React.Activity mode={workbenchOpen ? 'hidden' : 'visible'}>
        <div className="flex h-full flex-col overflow-hidden bg-transparent text-[var(--md-sys-color-on-background)] select-none">
          <HostEnhanceHeader activeTab={activeTab} onSelectTab={setActiveTab} />

          <div ref={tabContentRef} className="@container min-h-0 flex-1 overflow-y-auto px-4 pt-3.5 pb-12 sm:px-6 lg:px-8">
            <div className="w-full">
              {activeTab === 'host' && (
                <HostSettingsSection config={activeConfig} onConfigureHostPath={openHostPathDialog} />
              )}
              {activeTab === 'themes' && <HostThemesSection controller={workbench} />}
              {activeTab === 'experiments' && <HostDeveloperModeCard config={activeConfig} />}
            </div>
          </div>

          {hostPathDialog}
        </div>
      </React.Activity>
    </>
  );
};
