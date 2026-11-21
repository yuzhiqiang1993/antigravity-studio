import React from 'react';
import { Check, Search, TriangleAlert } from 'lucide-react';
import { StudioSelect } from '../../../components/StudioMenu';
import { TranslationParams, I18nKey, useTranslation } from '../../../i18n';
import type { AccountInfo, AccountQuotaSnapshot } from '../../../types';
import { formatQuotaPercent, maskEmail } from '../../../domain/quota/types';
import {
  isRelayTokenInvalid,
  relayAccountPercent,
  relayCandidateRank,
  type RelayCandidateContext,
} from '../../../domain/quota/accountPoolRelayLogic';
import type { SchedulingGroup } from '../../../domain/quota/modelCapabilities';
import { resolveAccountTierBadge } from '../tierBadge';

export interface RelayCandidatePoolSectionProps {
  candidates: AccountInfo[];
  filteredCandidates: AccountInfo[];
  quotas: Record<string, AccountQuotaSnapshot>;
  excludedIDs: Set<string>;
  relayContext: RelayCandidateContext;
  primaryStandbyID: string | null;
  hasClaudeAccounts: boolean;
  candidateTags: string[];
  candidateTagCounts: Map<string, number>;
  searchQuery: string;
  selectedTag: string | null;
  visibleSelection: {
    selectedCount: number;
    selectableCount: number;
    allSelected: boolean;
    noneSelected: boolean;
  };
  selectedCandidateCount: number;
  enabled: boolean;
  previewGroup: SchedulingGroup;
  previewMatchesDraft: boolean;
  isPrivacyMode: boolean;
  isDark: boolean;
  onSearchQueryChange: (query: string) => void;
  onSelectedTagChange: (tag: string | null) => void;
  onPreviewGroupChange: (group: SchedulingGroup) => void;
  onSetCandidateSelected: (accountId: string, selected: boolean) => void;
  onSetVisibleCandidatesSelected: (selected: boolean) => void;
}

export const RelayCandidatePoolSection: React.FC<RelayCandidatePoolSectionProps> = ({
  candidates,
  filteredCandidates,
  quotas,
  excludedIDs,
  relayContext,
  primaryStandbyID,
  hasClaudeAccounts,
  candidateTags,
  candidateTagCounts,
  searchQuery,
  selectedTag,
  visibleSelection,
  selectedCandidateCount,
  enabled,
  previewGroup,
  previewMatchesDraft,
  isPrivacyMode,
  isDark,
  onSearchQueryChange,
  onSelectedTagChange,
  onPreviewGroupChange,
  onSetCandidateSelected,
  onSetVisibleCandidatesSelected,
}) => {
  const { t } = useTranslation();

  return (
    <section
      className="flex min-h-0 flex-1 flex-col gap-2 max-sm:flex-none"
      aria-label={t('relayDialogCandidateSectionTitle')}
    >
      {renderCandidateSearch(searchQuery, onSearchQueryChange, t, visibleSelection, onSetVisibleCandidatesSelected)}

      {candidateTags.length > 0 && (
        <div className="flex shrink-0 flex-wrap items-center gap-1.5 text-[11px] text-[var(--studio-text-secondary)]">
          <span className="shrink-0 text-[var(--studio-text-muted,#64748B)]">
            {t('accountsTagSection')}:
          </span>
          <FilterChip
            label={`${t('accountsTagAll')} (${candidates.length})`}
            selected={selectedTag == null}
            onClick={() => onSelectedTagChange(null)}
          />
          {candidateTags.map((tag) => (
            <FilterChip
              key={tag}
              label={`${tag} (${candidateTagCounts.get(tag) || 0})`}
              selected={selectedTag === tag}
              onClick={() => onSelectedTagChange(selectedTag === tag ? null : tag)}
            />
          ))}
        </div>
      )}

      <div
        className="flex shrink-0 flex-wrap items-center gap-x-2 gap-y-1 text-[11px] text-[var(--studio-text-secondary)]"
        title={t('accountsUnifiedPoolHint')}
      >
        <span className="shrink-0 text-[var(--studio-text-muted,#64748B)]">
          {t('relayDialogPreviewGroup')}
        </span>
        <StudioSelect
          value={previewGroup}
          onChange={onPreviewGroupChange}
          size="sm"
          options={[
            { value: 'gemini' as const, label: 'Gemini' },
            { value: 'gemini-argon' as const, label: 'Argon' },
            ...(hasClaudeAccounts ? [{ value: 'claude' as const, label: 'Claude' }] : []),
          ]}
        />
        <span className="text-[var(--studio-text-muted)] max-sm:hidden">
          {t(previewMatchesDraft ? 'relayDialogPreviewHint' : 'relayDialogPreviewDraftHint')}
        </span>
      </div>

      {enabled && selectedCandidateCount === 0 && (
        <div
          role="status"
          className="flex shrink-0 items-center gap-2 rounded-lg border px-3 py-2 text-[11px]"
          style={{
            backgroundColor:
              'color-mix(in srgb, var(--studio-status-warning-container, #FEF3C7) 55%, transparent)',
            borderColor:
              'color-mix(in srgb, var(--studio-status-warning, #92400E) 40%, transparent)',
            color: 'var(--studio-status-on-warning-container, #78350F)',
          }}
        >
          <TriangleAlert size={14} />
          {t('relayDialogEmptyCandidateWarning')}
        </div>
      )}

      {renderPoolMembers(t, candidates, filteredCandidates, selectedTag, searchQuery, quotas, excludedIDs, isDark, relayContext, primaryStandbyID, isPrivacyMode, onSetCandidateSelected, hasClaudeAccounts)}
    </section>
  );
};

export const FilterChip: React.FC<{
  label: string;
  selected: boolean;
  onClick: () => void;
  disabled?: boolean;
  title?: string;
}> = ({ label, selected, onClick, disabled = false, title }) => (
  <button
    type="button"
    onClick={onClick}
    aria-pressed={selected}
    disabled={disabled}
    title={title}
    className="inline-flex h-7 shrink-0 items-center justify-center gap-1 rounded-lg border px-2.5 text-[11px] font-medium transition-colors focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-[var(--md-sys-color-primary)] disabled:cursor-not-allowed disabled:opacity-40 motion-reduce:transition-none"
    style={{
      backgroundColor: selected
        ? 'var(--md-sys-color-primary, #0284C7)'
        : 'color-mix(in srgb, var(--md-sys-color-surface-variant, #F1F5F9) 45%, transparent)',
      borderColor: selected
        ? 'var(--md-sys-color-primary, #0284C7)'
        : 'var(--md-sys-color-outline-variant, #CBD5E1)',
      color: selected
        ? 'var(--md-sys-color-on-primary, #FFFFFF)'
        : 'var(--studio-text-secondary, #334155)',
    }}
  >
    <span aria-hidden="true" className="flex w-3 shrink-0 justify-center">
      {selected && <Check size={12} strokeWidth={2.5} />}
    </span>
    {label}
  </button>
);

export const EmptyCandidate: React.FC<{ text: string }> = ({ text }) => (
  <div className="flex min-h-[72px] items-center justify-center px-4 text-center text-[11px] text-[var(--studio-text-muted,#64748B)]">
    {text}
  </div>
);

export const QuotaPill: React.FC<{ label: string; percent: number | null }> = ({ label, percent }) => {
  const badgeClass =
    percent == null
      ? 'studio-badge-neutral'
      : percent > 20
        ? 'studio-badge-success'
        : percent > 0
          ? 'studio-badge-warning'
          : 'studio-badge-error';
  return (
    <span
      className={`shrink-0 rounded border px-1.5 py-px font-mono text-[10px] tabular-nums ${badgeClass}`}
    >
      {label}: {percent == null ? '--' : `${formatQuotaPercent(percent)}%`}
    </span>
  );
};

export const RankBadge: React.FC<{ rank: ReturnType<typeof relayCandidateRank> }> = ({ rank }) => {
  const { t } = useTranslation();
  const labels: Record<string, string> = {
    PRIMARY: t('relayDialogStandbyPrimary'),
    SECONDARY: t('relayDialogStandbySecondary'),
    STANDBY: t('relayDialogStandbyNormal'),
    LOW_QUOTA: t('relayDialogStandbyLowQuota'),
    INVALID_TOKEN: t('relayDialogStandbyInvalidToken'),
    EXCLUDED: t('relayDialogStandbyExcluded'),
    SERVING: t('relayDialogHostAccount'),
  };
  const badgeClass =
    rank === 'PRIMARY'
      ? 'studio-badge-success'
      : rank === 'LOW_QUOTA'
        ? 'studio-badge-warning'
        : rank === 'INVALID_TOKEN'
          ? 'studio-badge-error'
          : 'studio-badge-neutral';
  return (
    <span
      className={`shrink-0 rounded border px-1.5 py-px text-[10px] font-semibold ${badgeClass}`}
    >
      {labels[rank] || labels.STANDBY}
    </span>
  );
};

function renderCandidateSearch(searchQuery: string, onSearchQueryChange: (query: string) => void, t: (key: I18nKey, params?: TranslationParams) => string, visibleSelection: { selectedCount: number; selectableCount: number; allSelected: boolean; noneSelected: boolean; }, onSetVisibleCandidatesSelected: (selected: boolean) => void) {
  return <div className="flex shrink-0 flex-wrap items-center gap-1.5">
    <label
      className="flex h-7 min-w-[180px] flex-1 items-center gap-1.5 rounded-lg border px-2.5 transition-colors focus-within:border-[var(--md-sys-color-primary)]"
      style={{
        borderColor: 'var(--md-sys-color-outline-variant, #CBD5E1)',
        backgroundColor: 'var(--md-sys-color-surface, #FFFFFF)',
      }}
    >
      <Search size={13} style={{ color: 'var(--studio-text-muted, #64748B)' }} />
      <input
        value={searchQuery}
        onChange={(event) => onSearchQueryChange(event.target.value)}
        placeholder={t('relayDialogSearchPlaceholder')}
        aria-label={t('relayDialogSearchPlaceholder')}
        className="min-w-0 flex-1 bg-transparent text-xs outline-none placeholder:text-[var(--studio-text-muted,#64748B)]"
        style={{ color: 'var(--studio-text-primary, #0F172A)' }} />
    </label>
    <FilterChip
      label={t('relayDialogSelectAll')}
      selected={visibleSelection.allSelected}
      disabled={visibleSelection.selectableCount === 0}
      title={t('relayDialogSelectionScopeHint')}
      onClick={() => onSetVisibleCandidatesSelected(true)} />
    <FilterChip
      label={t('relayDialogDeselectAll')}
      selected={visibleSelection.noneSelected}
      disabled={visibleSelection.selectableCount === 0}
      title={t('relayDialogSelectionScopeHint')}
      onClick={() => onSetVisibleCandidatesSelected(false)} />
  </div>;
}

function renderPoolMembers(t: (key: I18nKey, params?: TranslationParams) => string, candidates: AccountInfo[], filteredCandidates: AccountInfo[], selectedTag: string | null, searchQuery: string, quotas: Record<string, AccountQuotaSnapshot>, excludedIDs: Set<string>, isDark: boolean, relayContext: RelayCandidateContext, primaryStandbyID: string | null, isPrivacyMode: boolean, onSetCandidateSelected: (accountId: string, selected: boolean) => void, hasClaudeAccounts: boolean) {
  return <div
    className="min-h-0 flex-1 divide-y divide-[color-mix(in_srgb,var(--md-sys-color-outline-variant)_28%,transparent)] overflow-y-auto overscroll-contain rounded-xl border p-1 max-md:h-[320px] max-md:flex-none"
    tabIndex={0}
    role="group"
    aria-label={t('relayDialogCandidateSectionTitle')}
    style={{
      borderColor: 'color-mix(in srgb, var(--md-sys-color-outline-variant, #CBD5E1) 45%, transparent)',
      backgroundColor: 'var(--md-sys-color-surface, #FFFFFF)',
    }}
  >
    {candidates.length === 0 ? (
      <EmptyCandidate text={t('relayDialogCandidateEmptyList')} />
    ) : filteredCandidates.length === 0 ? (
      <EmptyCandidate
        text={selectedTag && searchQuery.trim() === ''
          ? t('relayDialogEmptyTagCandidate')
          : t('relayDialogCandidateEmptySearch')} />
    ) : (
      filteredCandidates.map((account) => {
        const snapshot = quotas[account.id];
        const invalidToken = isRelayTokenInvalid(account, snapshot);
        const included = !invalidToken && !excludedIDs.has(account.id);
        const tierBadge = resolveAccountTierBadge(snapshot, account.profile?.tier, isDark);
        const rank = relayCandidateRank(account, relayContext, primaryStandbyID);
        const geminiPercent = relayAccountPercent(account, snapshot, 'gemini');
        const claudePercent = relayAccountPercent(account, snapshot, 'claude');
        return (
          <div
            key={account.id}
            data-selected={included}
            className={`flex min-h-9 flex-wrap items-center gap-x-2 gap-y-1 rounded-lg px-2.5 py-1.5 transition-colors hover:bg-[color-mix(in_srgb,var(--md-sys-color-primary)_8%,transparent)] focus-within:bg-[color-mix(in_srgb,var(--md-sys-color-primary)_8%,transparent)] motion-reduce:transition-none ${included ? '' : 'opacity-70'} ${invalidToken ? 'opacity-50' : ''}`}
          >
            <input
              type="checkbox"
              checked={included}
              disabled={invalidToken}
              aria-label={isPrivacyMode
                ? maskEmail(account.profile?.email || '')
                : account.profile?.email || account.id}
              onChange={(event) => onSetCandidateSelected(account.id, event.target.checked)}
              className="h-3.5 w-3.5 accent-[var(--md-sys-color-primary)] disabled:cursor-not-allowed" />
            <div className="min-w-0 flex-1 max-sm:basis-[calc(100%-32px)]">
              <div className="flex min-w-0 items-center gap-2">
                <span
                  title={tierBadge.tooltipKey ? t(tierBadge.tooltipKey) : undefined}
                  className="inline-flex h-[18px] shrink-0 items-center rounded border px-1.5 text-[10px] font-bold leading-none tracking-wide"
                  style={{
                    backgroundColor: tierBadge.style.bg,
                    color: tierBadge.style.text,
                    borderColor: tierBadge.style.border,
                  }}
                >
                  {t(tierBadge.labelKey)}
                </span>
                <span
                  className="truncate font-mono text-[12px] text-[var(--studio-text-primary,#0F172A)]"
                  title={isPrivacyMode
                    ? maskEmail(account.profile?.email || '')
                    : account.profile?.email || account.id}
                >
                  {isPrivacyMode
                    ? maskEmail(account.profile?.email || '')
                    : account.profile?.email || account.id}
                </span>
                {account.custom_note && (
                  <span
                    title={account.custom_note}
                    className="min-w-0 max-w-[35%] truncate text-[11px] text-[var(--studio-text-secondary,#334155)]"
                  >
                    {account.custom_note}
                  </span>
                )}
              </div>
            </div>
            <QuotaPill label="Gemini" percent={geminiPercent} />
            {hasClaudeAccounts && <QuotaPill label="Claude" percent={claudePercent} />}
            <RankBadge rank={rank} />
          </div>
        );
      })
    )}
  </div>;
}
