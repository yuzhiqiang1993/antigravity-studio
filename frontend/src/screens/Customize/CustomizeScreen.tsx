import React, { useEffect, useState } from 'react';
import { ArrowUpRight, FlaskConical, Monitor, Palette, Star } from 'lucide-react';
import { useTranslation } from '../../i18n';
import { useConfigStore } from '../../stores/useConfigStore';
import { useThemeWorkbenchStore } from '../../stores/useThemeWorkbenchStore';
import { THEMES_REPO_URL } from '../../domain/update/projectLinks';
import { dragRegionStyle, noDragStyle, titleBarRightSafePadding } from '../../utils/windowControls';
import { StudioSegmented } from '../../components/ui/StudioSegmented';
import { StudioTooltip } from '../../components/ui/StudioTooltip';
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

function ThemesRepoStarPill({
  repoUrl,
  onOpenExternal,
}: {
  repoUrl: string;
  onOpenExternal: (url: string) => void;
}) {
  const { s } = useTranslation();
  return (
    <div
      data-app-region="no-drag"
      style={{ ...noDragStyle, marginRight: titleBarRightSafePadding() }}
      className="ml-auto shrink-0"
    >
      <StudioTooltip text={s.hostThemeRepoStarTooltip} position="below" delay={200}>
        <button
          type="button"
          onClick={() => onOpenExternal(repoUrl)}
          className="group inline-flex h-[32px] cursor-pointer items-center gap-1.5 rounded-xl border border-[var(--md-sys-color-outline-variant)]/85 bg-[var(--md-sys-color-surface)] px-2.5 text-[12px] font-medium text-[var(--studio-text-primary)] shadow-2xs transition-[border-color,background-color,color,transform] duration-150 hover:border-amber-500/45 hover:bg-amber-500/[0.07] active:scale-[0.98] dark:bg-[var(--md-sys-color-surface-container)] dark:hover:border-amber-400/45 dark:hover:bg-amber-400/10"
        >
          <Star
            size={13}
            className="shrink-0 fill-amber-400 text-amber-500 transition-transform duration-200 group-hover:scale-110 dark:fill-amber-300 dark:text-amber-400"
          />
          <span className="hidden font-mono text-[11.5px] text-[var(--studio-text-secondary)] sm:inline">
            {s.hostThemeCommunityRepoLink}
          </span>
          <span aria-hidden="true" className="hidden h-3 w-px bg-[var(--md-sys-color-outline-variant)]/80 sm:inline-block" />
          <span className="font-semibold text-amber-700 dark:text-amber-300">{s.hostThemeRepoStarAction}</span>
          <ArrowUpRight size={12} className="shrink-0 opacity-65 transition-transform duration-150 group-hover:translate-x-0.5 group-hover:-translate-y-0.5 group-hover:opacity-100" />
        </button>
      </StudioTooltip>
    </div>
  );
}

function HostEnhanceHeader({
  activeTab,
  themesRepoUrl,
  onSelectTab,
  onOpenExternal,
}: {
  activeTab: HostEnhanceTabId;
  themesRepoUrl: string;
  onSelectTab: (tab: HostEnhanceTabId) => void;
  onOpenExternal: (url: string) => void;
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

        {activeTab === 'themes' && (
          <ThemesRepoStarPill repoUrl={themesRepoUrl} onOpenExternal={onOpenExternal} />
        )}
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
  const themesRepoUrl = useThemeWorkbenchStore((st) => st.communityCatalog?.repository) || THEMES_REPO_URL;

  const [activeTab, setActiveTab] = useState<HostEnhanceTabId>('themes');
  const tabContentRef = useTabContentTransition<HTMLDivElement>(activeTab, HOST_ENHANCE_TAB_ORDER);
  const workbench = useThemeWorkbench();
  const { openHostPathDialog, hostPathDialog } = useCustomHostPathDialog({
    config: activeConfig,
    onSaved: onRefresh,
  });

  useEffect(() => {
    const hasCatalog = useThemeWorkbenchStore.getState().catalog !== null;
    void fetchCatalog({ syncCommunity: false, silent: hasCatalog });
  }, [fetchCatalog]);

  return (
    <>
      {workbenchOpen && <ThemeWorkbench controller={workbench} />}
      <React.Activity mode={workbenchOpen ? 'hidden' : 'visible'}>
        <div className="flex h-full flex-col overflow-hidden bg-transparent text-[var(--md-sys-color-on-background)] select-none">
          <HostEnhanceHeader
            activeTab={activeTab}
            themesRepoUrl={themesRepoUrl}
            onSelectTab={setActiveTab}
            onOpenExternal={workbench.openExternalUrl}
          />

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
