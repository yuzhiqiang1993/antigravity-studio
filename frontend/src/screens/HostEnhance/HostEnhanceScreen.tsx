import React, { useMemo, useState } from 'react';
import { FlaskConical, Sparkles } from 'lucide-react';
import { useTranslation } from '../../i18n';
import { useConfigStore } from '../../stores/useConfigStore';
import { summarizeHostCdpOverview } from '../../domain/host/cdpLogic';
import { PageHeader } from '../../components/PageHeader';
import { StudioSegmented, type StudioSegmentedOption } from '../../components/StudioSegmented';
import { HostComposerCdpPanel } from '../../components/HostComposerCdpPanel';
import { useHostCdpHeaderStatus } from '../../components/useHostCdpController';
import { useTabContentTransition } from '../../components/motion/motionPrimitives';
import { dragRegionStyle } from '../../utils/windowControls';
import { HostExperimentsPanel } from './HostExperimentsPanel';
import { normalizeHostExperimentsConfig } from './hostExperimentCatalog';

type HostEnhanceTab = 'experiments' | 'hud';

const HOST_ENHANCE_TAB_ORDER: readonly HostEnhanceTab[] = ['experiments', 'hud'];

export const HostEnhanceScreen: React.FC = () => {
  const { s } = useTranslation();
  const [activeTab, setActiveTab] = useState<HostEnhanceTab>('experiments');
  const rawExpConfig = useConfigStore((st) => st.config?.host_experiments);
  const { statuses } = useHostCdpHeaderStatus();

  const expConfig = useMemo(
    () => normalizeHostExperimentsConfig(rawExpConfig),
    [rawExpConfig],
  );
  const activeExpCount = expConfig.enabled ? Object.keys(expConfig.overrides).length : 0;
  const hudInjectedCount = useMemo(
    () => summarizeHostCdpOverview(statuses).injectedCount,
    [statuses],
  );

  const tabContentRef = useTabContentTransition<HTMLDivElement>(activeTab, HOST_ENHANCE_TAB_ORDER);

  const tabOptions: StudioSegmentedOption<HostEnhanceTab>[] = [
    {
      value: 'experiments',
      label: s.hostEnhanceTabExperiments,
      icon: <FlaskConical size={14} />,
      count: activeExpCount > 0 ? activeExpCount : undefined,
    },
    {
      value: 'hud',
      label: s.hostEnhanceTabHud,
      icon: <Sparkles size={14} />,
      count: hudInjectedCount > 0 ? hudInjectedCount : undefined,
    },
  ];

  return (
    <div className="flex h-full flex-col overflow-hidden bg-transparent text-[var(--md-sys-color-on-background)] select-none">
      <div
        className="shrink-0 space-y-4 px-8 pt-8 pb-4 z-20"
        data-app-region="drag"
        style={dragRegionStyle}
      >
        <PageHeader
          title={s.hostEnhanceTitle}
          subtitle={s.hostEnhanceSubtitle}
          className="pb-0"
        />
        <StudioSegmented<HostEnhanceTab>
          size="md"
          value={activeTab}
          onChange={setActiveTab}
          options={tabOptions}
        />
      </div>

      <div ref={tabContentRef} className="flex-1 min-h-0 overflow-y-auto px-8 pb-12">
        {activeTab === 'experiments' ? (
          <HostExperimentsPanel />
        ) : (
          <HostComposerCdpPanel
            variant="settings"
            onConfigSaved={(cfg) => useConfigStore.getState().patchConfig({ composer_hud: cfg })}
          />
        )}
      </div>
    </div>
  );
};
