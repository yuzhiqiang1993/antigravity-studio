import React, { useState } from 'react';
import { CircleUserRound, Cpu, Loader2, RefreshCw, Sparkles } from 'lucide-react';
import { clsx } from 'clsx';
import { useTranslation } from '../../../i18n';
import { StudioButton } from '../../../components/ui/StudioButton';
import type { CatalogHeaderSummary } from './catalogHeaderLogic';

type CatalogFilterTab = 'all' | 'official' | 'custom';

const OfficialModelsPreviewSection: React.FC<{ summary: CatalogHeaderSummary; showHeading: boolean }> = ({
  summary,
  showHeading,
}) => {
  const { s, t } = useTranslation();
  if (summary.officialItems.length === 0) return null;

  return (
    <div>
      {showHeading && (
        <div className="mb-1.5 flex items-center justify-between px-0.5 text-[11px] font-semibold text-[var(--studio-text-muted)]">
          <span>{s.catalogHeaderOfficialSection}</span>
          <span className="tabular-nums">
            {summary.disabledOfficialCount > 0
              ? t('catalogHeaderOfficialCountWithDisabled', {
                  active: summary.activeOfficialCount,
                  disabled: summary.disabledOfficialCount,
                })
              : t('catalogHeaderOfficialCount', { active: summary.activeOfficialCount })}
          </span>
        </div>
      )}
      <div
        className="overflow-hidden rounded-xl border divide-y"
        style={{
          backgroundColor: 'var(--md-sys-color-surface)',
          borderColor: 'var(--md-sys-color-outline-variant)',
        }}
      >
        {summary.officialItems.map((item) => (
          <div
            key={item.key}
            className={clsx(
              'flex items-center justify-between gap-3 px-3 py-2 transition-colors hover:bg-[var(--md-sys-color-surface-container-low)]',
              item.isDisabled && 'opacity-55',
            )}
            style={{ borderColor: 'var(--md-sys-color-outline-variant)' }}
          >
            <div className="min-w-0 flex-1">
              <div className="flex items-center gap-1.5">
                <span
                  className={clsx(
                    'truncate text-[12.5px] font-semibold leading-snug',
                    item.isDisabled
                      ? 'text-[var(--studio-text-muted)] line-through'
                      : 'text-[var(--studio-text-primary)]',
                  )}
                  title={item.name}
                >
                  {item.name}
                </span>
                {item.isDefault && !item.isDisabled && (
                  <span className="shrink-0 rounded-md bg-[var(--studio-badge-active-bg)] px-1.5 py-[1px] text-[10px] font-semibold text-[var(--studio-badge-active-fg)]">
                    {s.catalogHeaderDefaultBadge}
                  </span>
                )}
                {item.isDisabled && (
                  <span className="shrink-0 rounded-md border border-[var(--md-sys-color-outline-variant)] px-1.5 py-[1px] text-[10px] font-medium text-[var(--studio-text-muted)]">
                    {s.catalogHeaderDisabledBadge}
                  </span>
                )}
              </div>
              {item.variants.length > 0 && (
                <div className="mt-1 flex flex-wrap items-center gap-1">
                  {item.variants.map((level) => (
                    <span
                      key={level}
                      className="rounded-md bg-[var(--md-sys-color-surface-container-low)] px-1.5 py-[1px] text-[10px] font-medium text-[var(--studio-text-secondary)]"
                    >
                      {level}
                    </span>
                  ))}
                </div>
              )}
            </div>
            {item.contextText && (
              <span className="shrink-0 rounded-md bg-[var(--md-sys-color-surface-container-low)] px-1.5 py-0.5 font-mono text-[10px] font-semibold text-[var(--studio-text-muted)] tabular-nums">
                {item.contextText}
              </span>
            )}
          </div>
        ))}
      </div>
    </div>
  );
};

const CustomModelsPreviewSection: React.FC<{ summary: CatalogHeaderSummary; showHeading: boolean }> = ({
  summary,
  showHeading,
}) => {
  const { s, t } = useTranslation();
  if (summary.customItems.length === 0) return null;

  return (
    <div>
      {showHeading && (
        <div className="mb-1.5 flex items-center justify-between px-0.5 text-[11px] font-semibold text-[var(--studio-text-muted)]">
          <span className="inline-flex items-center gap-1">
            <Sparkles size={11} className="text-[var(--studio-text-accent)]" />
            <span>{s.catalogHeaderCustomSection}</span>
          </span>
          <span className="tabular-nums">{t('catalogHeaderCustomCount', { count: summary.customItems.length })}</span>
        </div>
      )}
      <div
        className="overflow-hidden rounded-xl border divide-y"
        style={{
          backgroundColor: 'var(--md-sys-color-surface)',
          borderColor: 'var(--md-sys-color-outline-variant)',
        }}
      >
        {summary.customItems.map((item) => (
          <div
            key={item.key}
            className="flex items-center justify-between gap-3 px-3 py-2 transition-colors hover:bg-[var(--md-sys-color-surface-container-low)]"
            style={{ borderColor: 'var(--md-sys-color-outline-variant)' }}
          >
            <div className="flex min-w-0 items-center gap-2">
              <span className="truncate text-[12.5px] font-semibold text-[var(--studio-text-primary)]" title={item.name}>
                {item.name}
              </span>
              <span className="shrink-0 rounded-md bg-[var(--md-sys-color-surface-container-low)] px-1.5 py-[1px] text-[10px] font-medium text-[var(--studio-text-secondary)]">
                {item.providerName}
              </span>
            </div>
            {item.contextText && (
              <span className="shrink-0 rounded-md bg-[var(--md-sys-color-surface-container-low)] px-1.5 py-0.5 font-mono text-[10px] font-semibold text-[var(--studio-text-muted)] tabular-nums">
                {item.contextText}
              </span>
            )}
          </div>
        ))}
      </div>
    </div>
  );
};

const CatalogFilterBar: React.FC<{
  activeTab: CatalogFilterTab;
  onChange: (tab: CatalogFilterTab) => void;
  summary: CatalogHeaderSummary;
}> = ({ activeTab, onChange, summary }) => {
  const { s } = useTranslation();
  const totalActive = summary.activeOfficialCount + summary.customItems.length;
  const tabs: Array<{ id: CatalogFilterTab; label: string; count: number }> = [
    { id: 'all', label: s.catalogHeaderFilterAll, count: totalActive },
    { id: 'official', label: s.catalogHeaderFilterOfficial, count: summary.activeOfficialCount },
    { id: 'custom', label: s.catalogHeaderFilterCustom, count: summary.customItems.length },
  ];

  return (
    <div className="flex shrink-0 items-center justify-between gap-2 px-4 pt-3">
      <div
        className="inline-flex items-center rounded-lg border p-0.5"
        style={{
          backgroundColor: 'var(--md-sys-color-surface-container-low)',
          borderColor: 'var(--md-sys-color-outline-variant)',
        }}
      >
        {tabs.map((tab) => {
          const selected = activeTab === tab.id;
          return (
            <button
              key={tab.id}
              type="button"
              onClick={() => onChange(tab.id)}
              className={clsx(
                'inline-flex cursor-pointer items-center gap-1 rounded-md px-2 py-1 text-[11px] font-semibold transition-colors',
                selected
                  ? 'bg-[var(--studio-badge-active-bg)] text-[var(--studio-badge-active-fg)] shadow-2xs'
                  : 'text-[var(--studio-text-muted)] hover:text-[var(--studio-text-primary)]',
              )}
            >
              <span>{tab.label}</span>
              <span className="font-mono text-[10px] opacity-75 tabular-nums">{tab.count}</span>
            </button>
          );
        })}
      </div>
      {summary.disabledOfficialCount > 0 && activeTab !== 'custom' && (
        <span className="text-[10.5px] font-medium text-[var(--studio-text-muted)] tabular-nums">
          {summary.disabledOfficialCount} {s.catalogHeaderDisabledBadge}
        </span>
      )}
    </div>
  );
};

interface CatalogModelPreviewListProps {
  summary: CatalogHeaderSummary;
  isRefreshing: boolean;
  onRefresh: () => void;
  onClose: () => void;
  onNavigateToAccounts?: () => void;
  onNavigateToModels?: () => void;
}

export const CatalogModelPreviewList: React.FC<CatalogModelPreviewListProps> = ({
  summary,
  isRefreshing,
  onRefresh,
  onClose,
  onNavigateToAccounts,
  onNavigateToModels,
}) => {
  const { s } = useTranslation();
  const [filterTab, setFilterTab] = useState<CatalogFilterTab>('all');

  if (summary.accountMissingReason && summary.officialItems.length === 0 && summary.customItems.length === 0) {
    const emptyDesc =
      summary.accountMissingReason === 'not_imported'
        ? s.catalogHeaderEmptyNotImported
        : summary.accountMissingReason === 'missing'
          ? s.catalogHeaderEmptyMissingAccount
          : s.catalogHeaderEmptyNotLoggedIn;
    return (
      <div className="flex min-h-0 flex-col items-center gap-2 overflow-y-auto px-4 py-7 text-center">
        <CircleUserRound size={26} className="text-[var(--studio-text-muted)] opacity-70" />
        <div className="text-xs font-semibold text-[var(--studio-text-primary)]">{emptyDesc}</div>
        <div className="mt-1 flex items-center gap-2">
          {onNavigateToAccounts && (
            <StudioButton
              variant="primary"
              size="sm"
              onClick={() => {
                onClose();
                onNavigateToAccounts();
              }}
            >
              {s.modelsGoToAccounts}
            </StudioButton>
          )}
          {onNavigateToModels && (
            <StudioButton
              variant="outlined"
              size="sm"
              onClick={() => {
                onClose();
                onNavigateToModels();
              }}
            >
              {s.catalogHeaderManageModels}
            </StudioButton>
          )}
        </div>
      </div>
    );
  }

  if (summary.officialItems.length === 0 && summary.customItems.length === 0) {
    return (
      <div className="flex min-h-0 flex-col items-center gap-2 overflow-y-auto px-4 py-7 text-center">
        <Cpu size={24} className="text-[var(--studio-text-muted)] opacity-70" />
        <div className="text-xs font-semibold text-[var(--studio-text-primary)]">{s.catalogHeaderEmptyModels}</div>
        <StudioButton
          variant="primary"
          size="sm"
          disabled={isRefreshing}
          onClick={onRefresh}
          icon={isRefreshing ? <Loader2 size={12} className="animate-spin" /> : <RefreshCw size={12} />}
        >
          {s.modelsRefreshOfficial}
        </StudioButton>
      </div>
    );
  }

  const hasBothGroups = summary.officialItems.length > 0 && summary.customItems.length > 0;
  const effectiveTab: CatalogFilterTab = hasBothGroups ? filterTab : 'all';

  return (
    <div className="flex min-h-0 flex-col">
      {hasBothGroups && <CatalogFilterBar activeTab={effectiveTab} onChange={setFilterTab} summary={summary} />}
      <div className="min-h-0 max-h-[296px] space-y-3 overflow-y-auto px-4 py-3">
        {(effectiveTab === 'all' || effectiveTab === 'official') && (
          <OfficialModelsPreviewSection summary={summary} showHeading={!hasBothGroups || effectiveTab === 'all'} />
        )}
        {(effectiveTab === 'all' || effectiveTab === 'custom') && (
          <CustomModelsPreviewSection summary={summary} showHeading={!hasBothGroups || effectiveTab === 'all'} />
        )}
      </div>
    </div>
  );
};
