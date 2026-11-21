import { Info, ChevronDown } from 'lucide-react';
import { useTranslation } from '../../../../i18n';
import { accountPoolStrategyLabel } from '../../../../utils/accountPoolStrategy';
import { STRATEGY_DETAILS } from '../RelayStrategySidebar';
import { FilterChip, type RelayCandidatePoolSectionProps } from '../RelayCandidatePoolSection';
import type { RelayDialogDraftState } from './relayDraft';

interface HeaderProps {
  draft: RelayDialogDraftState;
  pool: RelayCandidatePoolSectionProps;
  configuredPriorityModelCount: number;
  onSelectTab: (tab: RelayDialogDraftState['dispatchTab']) => void;
}

function RulesHelp({ strategy, modelDispatchEnabled }: Pick<RelayDialogDraftState, 'strategy' | 'modelDispatchEnabled'>) {
  const { t } = useTranslation();
  const strategyDetails = STRATEGY_DETAILS[strategy];
  return (
    <details className="group relative shrink-0 text-[11px] text-[var(--studio-text-secondary)]">
      <summary className="flex cursor-pointer list-none items-center gap-1 rounded-md px-1.5 py-1 text-[var(--studio-text-accent)] hover:bg-[color-mix(in_srgb,var(--md-sys-color-primary)_8%,transparent)] focus-visible:outline-2 focus-visible:outline-offset-2">
        <Info size={12} className="shrink-0" />
        <span>{t('relayDialogStrategyRulesHelp')}</span>
        <ChevronDown size={12} className="transition-transform group-open:rotate-180 motion-reduce:transition-none" />
      </summary>
      <div className="absolute right-0 top-full z-30 mt-2 max-h-[min(360px,40vh)] w-[min(420px,72vw)] overflow-y-auto overscroll-contain rounded-xl border border-[var(--md-sys-color-outline-variant)] bg-[var(--md-sys-color-surface-container-high)] p-4 text-xs leading-relaxed text-[var(--studio-text-secondary)] shadow-lg max-sm:max-h-[min(300px,35vh)]">
        {modelDispatchEnabled && (
          <div className="mb-3 border-b border-[var(--md-sys-color-outline-variant)] pb-3">
            <p className="mb-1.5 font-semibold text-[var(--studio-text-primary)]">{t('accountsPoolModelDispatchLabel')}</p>
            <p>{t('relayDialogStrategyModelDispatchDesc')}</p>
          </div>
        )}
        <p className="mb-2 font-semibold text-[var(--studio-text-primary)]">{accountPoolStrategyLabel(strategy, t)}</p>
        <p>{t(strategyDetails.descKey)}</p>
        <p className="mt-3 border-t border-[var(--md-sys-color-outline-variant)] pt-3">{t('accountsRelayThresholdHint')}</p>
      </div>
    </details>
  );
}

export function RelayWorkspaceHeader({ draft, pool, configuredPriorityModelCount, onSelectTab }: HeaderProps) {
  const { t } = useTranslation();
  const { modelDispatchEnabled, dispatchTab, strategy } = draft;
  const { candidates, selectedCandidateCount, filteredCandidates, visibleSelection } = pool;
  const isFiltered = pool.selectedTag != null || pool.searchQuery.trim() !== '';
  const candidateCountPill = (
    <span className="rounded-md bg-[var(--md-sys-color-surface-variant)] px-2 py-0.5 text-[11px] font-medium text-[var(--md-sys-color-on-surface-variant)]">
      {t('relayDialogCandidateCount', {
        selected: selectedCandidateCount,
        total: candidates.length,
      })}
      {isFiltered && (
        <span className="ml-2 text-[var(--studio-text-accent)]">
          {t('relayDialogVisibleSelectionCount', {
            selected: visibleSelection.selectedCount,
            total: filteredCandidates.length,
          })}
        </span>
      )}
    </span>
  );
  return (
    <div className="flex shrink-0 flex-wrap items-center justify-between gap-2 border-b border-[color-mix(in_srgb,var(--md-sys-color-outline-variant)_45%,transparent)] pb-2">
      {modelDispatchEnabled ? (
        <div className="flex items-center gap-1.5" role="tablist" aria-label={t('accountsPoolModelDispatchLabel')}>
          <FilterChip
            label={
              configuredPriorityModelCount > 0
                ? `${t('relayDialogDispatchTabModels')} (${configuredPriorityModelCount})`
                : t('relayDialogDispatchTabModels')
            }
            selected={dispatchTab === 'accounts'}
            onClick={() => onSelectTab('accounts')}
          />
          <FilterChip
            label={`${t('relayDialogCandidateSectionTitle')} (${selectedCandidateCount}/${candidates.length})`}
            selected={dispatchTab === 'pool'}
            onClick={() => onSelectTab('pool')}
          />
        </div>
      ) : (
        <div className="flex items-center gap-2">
          <span className="text-xs font-semibold text-[var(--studio-text-primary,#0F172A)]">
            {t('relayDialogCandidateSectionTitle')}
          </span>
          {candidateCountPill}
        </div>
      )}

      <div className="flex items-center gap-2">
        {modelDispatchEnabled && dispatchTab === 'pool' && candidateCountPill}
        <RulesHelp strategy={strategy} modelDispatchEnabled={modelDispatchEnabled} />
      </div>
    </div>
  );
}
