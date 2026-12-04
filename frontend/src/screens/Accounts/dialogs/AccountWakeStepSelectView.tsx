import React from 'react';
import { UserSearch } from 'lucide-react';
import type { AccountInfo, AccountQuotaSnapshot } from '../../../types';
import { StudioCheckbox } from '../../../components/StudioCheckbox';
import { TierFilterChips, type TierFilterOption, type TierFilterValue } from '../TierFilterChips';
import { AccountTagSearchField } from '../AccountTagSearchField';
import { TranslationParams, I18nKey, useTranslation } from '../../../i18n';
import { maskEmail } from '../../../domain/quota/types';
import {
  AccountWakeProgress,
  AccountWakeQuotaPills,
  AccountWakeTierBadge,
} from './AccountWakeComponents';

/**
 * 唤醒向导 Step 1：选择账号
 * 对齐账号模块视觉与筛选口径：顶部 TierFilterChips 订阅分组分段筛选，搜索框内联标签下拉，
 * 列表行采用账号卡片同款 Pro/Ultra/Enterprise/Free 档位徽章与备注展示，不外露自定义标签胶囊。
 */
export interface AccountWakeAccountSelection {
  filteredAccounts: AccountInfo[];
  progress: AccountWakeProgress;
  quotas: Record<string, AccountQuotaSnapshot>;
  isPrivacyMode: boolean;
  isDark?: boolean;
  tierFilterOptions: TierFilterOption[];
  tierFilter: TierFilterValue;
  allAvailableTags: string[];
  tagCounts: Record<string, number>;
  selectedTagFilter: string | null;
  searchQuery: string;
  isAllFilteredSelected: boolean;
  onTierFilterChanged: (tier: TierFilterValue) => void;
  onTagFilterChanged: (tag: string | null) => void;
  onSearchQueryChanged: (query: string) => void;
  onSelectAll: () => void;
  onDeselectAll: () => void;
  onSelectOnlyInactive: () => void;
  onToggleAccountSelect: (accountId: string, selected: boolean) => void;
}

export interface AccountWakeStepSelectViewProps extends AccountWakeAccountSelection {
  totalAccountCount: number;
}

export const AccountWakeStepSelectView: React.FC<AccountWakeStepSelectViewProps> = ({
  filteredAccounts,
  totalAccountCount,
  progress,
  quotas,
  isPrivacyMode,
  isDark = false,
  tierFilterOptions,
  tierFilter,
  allAvailableTags,
  tagCounts,
  selectedTagFilter,
  searchQuery,
  isAllFilteredSelected,
  onTierFilterChanged,
  onTagFilterChanged,
  onSearchQueryChanged,
  onSelectAll,
  onDeselectAll,
  onSelectOnlyInactive,
  onToggleAccountSelect,
}) => {
  const { t } = useTranslation();
  const isRunning = progress.isRunning;
  const now = Math.floor(Date.now() / 1000);
  const hasActiveFilter =
    tierFilter !== 'ALL' || selectedTagFilter != null || searchQuery !== '';

  return (
    <div className="flex h-full w-full flex-col gap-3">
      {/* 1. 订阅层级分段筛选条（对齐账号页顶部 TierFilterChips） */}
      {tierFilterOptions.length > 0 && (
        <div className="flex w-full items-center overflow-x-auto pb-0.5 no-scrollbar">
          <TierFilterChips
            options={tierFilterOptions}
            value={tierFilter}
            onChange={(next) => {
              if (!isRunning) onTierFilterChanged(next);
            }}
          />
        </div>
      )}

      {/* 2. 快捷选择 + 搜索/标签行 */}
      {renderWakeFilters(isAllFilteredSelected, onSelectAll, onDeselectAll, isRunning, filteredAccounts, t, onSelectOnlyInactive, searchQuery, onSearchQueryChanged, selectedTagFilter, onTagFilterChanged, allAvailableTags, tagCounts, totalAccountCount)}

      {/* 3. 账号列表 / 空状态 */}
      {filteredAccounts.length === 0 ? (
        <div
          className="flex w-full flex-1 flex-col items-center justify-center gap-2.5 rounded-2xl border"
          style={{
            borderColor:
              'color-mix(in srgb, var(--md-sys-color-outline-variant, #CBD5E1) 25%, transparent)',
            backgroundColor:
              'color-mix(in srgb, var(--md-sys-color-surface-container-low, #F8FAFC) 40%, transparent)',
          }}
        >
          <div
            className="flex h-12 w-12 items-center justify-center rounded-2xl border"
            style={{
              backgroundColor:
                'color-mix(in srgb, var(--md-sys-color-surface-variant, #F1F5F9) 60%, transparent)',
              borderColor:
                'color-mix(in srgb, var(--md-sys-color-outline-variant, #CBD5E1) 30%, transparent)',
            }}
          >
            <UserSearch size={24} style={{ color: 'var(--studio-icon-muted, #4B5B70)' }} />
          </div>
          <span className="text-[13px] font-medium" style={{ color: 'var(--studio-text-secondary, #334155)' }}>
            {t('accountsWakeFilterEmpty')}
          </span>
          {hasActiveFilter && (
            <button
              type="button"
              onClick={() => {
                onTierFilterChanged('ALL');
                onTagFilterChanged(null);
                onSearchQueryChanged('');
              }}
              className="rounded-lg border px-3 py-1 text-[12px] font-medium transition-colors hover:brightness-95"
              style={{
                backgroundColor: 'var(--md-sys-color-surface-container-high, #FFFFFF)',
                borderColor: 'var(--md-sys-color-outline-variant, #CBD5E1)',
                color: 'var(--studio-text-accent, #075985)',
              }}
            >
              {t('accountsWakeResetFilter')}
            </button>
          )}
        </div>
      ) : (
        renderWakeAccounts(filteredAccounts, progress, isPrivacyMode, quotas, isRunning, onToggleAccountSelect, isDark, now)
      )}
    </div>
  );
};

/** 现代微质感快捷操作按钮 */
const FilterActionButton: React.FC<{
  label: string;
  enabled: boolean;
  active?: boolean;
  highlight?: boolean;
  onClick: () => void;
}> = ({ label, enabled, active, highlight, onClick }) => (
  <button
    type="button"
    disabled={!enabled}
    onClick={onClick}
    className={`flex h-7 items-center rounded-lg border px-2.5 text-[11.5px] font-medium transition-all select-none ${enabled
        ? 'cursor-pointer hover:brightness-95 active:scale-[0.98]'
        : 'cursor-not-allowed opacity-50'
      }`}
    style={{
      backgroundColor: active
        ? 'color-mix(in srgb, var(--md-sys-color-primary, #0284C7) 12%, transparent)'
        : highlight
          ? 'color-mix(in srgb, var(--md-sys-color-primary, #0284C7) 6%, transparent)'
          : 'color-mix(in srgb, var(--md-sys-color-surface-container, #F8FAFC) 80%, transparent)',
      borderColor: active
        ? 'color-mix(in srgb, var(--md-sys-color-primary, #0284C7) 40%, transparent)'
        : 'color-mix(in srgb, var(--md-sys-color-outline-variant, #CBD5E1) 35%, transparent)',
      color: active || highlight
        ? 'var(--studio-text-accent, #075985)'
        : 'var(--studio-text-secondary, #334155)',
    }}
  >
    {label}
  </button>
);

function renderWakeFilters(isAllFilteredSelected: boolean, onSelectAll: () => void, onDeselectAll: () => void, isRunning: boolean, filteredAccounts: AccountInfo[], t: (key: I18nKey, params?: TranslationParams) => string, onSelectOnlyInactive: () => void, searchQuery: string, onSearchQueryChanged: (query: string) => void, selectedTagFilter: string | null, onTagFilterChanged: (tag: string | null) => void, allAvailableTags: string[], tagCounts: Record<string, number>, totalAccountCount: number) {
  return <div className="flex w-full items-center justify-between gap-3">
    <div className="flex items-center gap-1.5">
      <div className="flex items-center pr-1">
        <StudioCheckbox
          checked={isAllFilteredSelected}
          onCheckedChange={(checked) => (checked ? onSelectAll() : onDeselectAll())}
          enabled={!isRunning && filteredAccounts.length > 0} />
      </div>
      <FilterActionButton
        label={`${t('accountsWakeSelectAll')} (${filteredAccounts.length})`}
        enabled={!isRunning && filteredAccounts.length > 0}
        active={isAllFilteredSelected}
        onClick={onSelectAll} />
      <FilterActionButton
        label={t('accountsWakeDeselectAll')}
        enabled={!isRunning}
        onClick={onDeselectAll} />
      <FilterActionButton
        label={t('accountsWakeSelectOnlyInactive')}
        enabled={!isRunning}
        onClick={onSelectOnlyInactive}
        highlight />
    </div>

    <AccountTagSearchField
      searchQuery={searchQuery}
      onSearchQueryChange={onSearchQueryChanged}
      selectedTag={selectedTagFilter}
      onSelectTag={onTagFilterChanged}
      allAvailableTags={allAvailableTags}
      tagCounts={tagCounts}
      totalCount={totalAccountCount}
      width={265}
      height={32}
      showTagFilter={allAvailableTags.length > 0}
      showClearButton
      disabled={isRunning}
      placeholder={t('accountsSearchPlaceholder')}
      className="shrink-0" />
  </div>;
}

function renderWakeAccounts(filteredAccounts: AccountInfo[], progress: AccountWakeProgress, isPrivacyMode: boolean, quotas: Record<string, AccountQuotaSnapshot>, isRunning: boolean, onToggleAccountSelect: (accountId: string, selected: boolean) => void, isDark: boolean, now: number): React.ReactNode {
  return <div
    className="flex w-full flex-1 flex-col gap-2 overflow-y-auto rounded-2xl border p-2.5 transition-all"
    style={{
      borderColor: 'color-mix(in srgb, var(--md-sys-color-outline-variant, #CBD5E1) 25%, transparent)',
      backgroundColor: 'color-mix(in srgb, var(--md-sys-color-surface-container-low, #F8FAFC) 55%, transparent)',
    }}
  >
    {filteredAccounts.map((account) => {
      const itemState = progress.states[account.id];
      const isSelected = itemState?.isSelected === true;
      const displayEmail = isPrivacyMode
        ? maskEmail(account.profile?.email || '')
        : account.profile?.email || '';
      const customNote = account.custom_note?.trim() || '';
      const snapshot = quotas[account.id];

      return (
        <div
          key={account.id}
          role={isRunning ? undefined : 'button'}
          onClick={() => {
            if (!isRunning) onToggleAccountSelect(account.id, !isSelected);
          }}
          className={`group relative flex w-full flex-col gap-1.5 rounded-xl border px-3.5 py-2.5 transition-all duration-150 ${isRunning ? 'cursor-not-allowed' : 'cursor-pointer hover:shadow-xs'}`}
          style={{
            backgroundColor: isSelected
              ? 'color-mix(in srgb, var(--md-sys-color-primary, #0284C7) 7%, transparent)'
              : 'color-mix(in srgb, var(--md-sys-color-surface-container-low, #F8FAFC) 65%, transparent)',
            borderColor: isSelected
              ? 'color-mix(in srgb, var(--md-sys-color-primary, #0284C7) 45%, transparent)'
              : 'color-mix(in srgb, var(--md-sys-color-outline-variant, #CBD5E1) 25%, transparent)',
            boxShadow: isSelected
              ? '0 1px 3px color-mix(in srgb, var(--md-sys-color-primary, #0284C7) 14%, transparent)'
              : 'none',
          }}
        >
          {/* 邮箱、备注与统一订阅档位徽章行 */}
          <div className="flex items-center gap-2.5">
            <div className="shrink-0" onClick={(e) => e.stopPropagation()}>
              <StudioCheckbox
                checked={isSelected}
                onCheckedChange={() => {
                  if (!isRunning) onToggleAccountSelect(account.id, !isSelected);
                }}
                enabled={!isRunning} />
            </div>

            <div className="flex min-w-0 flex-1 items-center gap-1.5">
              <span
                className="truncate text-[13.5px] leading-tight transition-colors"
                style={{
                  color: isSelected
                    ? 'var(--studio-text-accent, #0369A1)'
                    : 'var(--studio-text-primary, #0F172A)',
                  fontWeight: isSelected ? 600 : 500,
                }}
              >
                {displayEmail}
              </span>
              {customNote && (
                <span
                  className="truncate text-[12px] font-medium"
                  style={{ color: 'var(--studio-text-secondary, #334155)' }}
                >
                  ({customNote})
                </span>
              )}
            </div>

            <AccountWakeTierBadge account={account} snapshot={snapshot} isDark={isDark} />
          </div>

          {/* 配额状态药丸行：Gemini 5H + Claude 5H */}
          <div className="flex flex-wrap items-center gap-2 pl-[26px]">
            <AccountWakeQuotaPills account={account} snapshot={snapshot} now={now} />
          </div>
        </div>
      );
    })}
  </div>;
}
