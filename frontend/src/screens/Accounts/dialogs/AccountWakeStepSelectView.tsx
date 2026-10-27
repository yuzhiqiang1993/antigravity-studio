import React from 'react';
import { UserSearch, Search } from 'lucide-react';
import type { AccountInfo, AccountQuotaSnapshot } from '../../../types';
import { StudioCheckbox, StudioTextField } from '../StudioForm';
import { useTranslation } from '../../../i18n';
import { maskEmail, isClaudeEligibleAccount } from '../types';
import {
  AccountWakeProgress,
  QuotaStatusPill,
  TagFilterPill,
  familyFiveHourCountdown,
} from './AccountWakeComponents';

/**
 * 唤醒向导 Step 1：选择账号
 * （1:1 对齐 CMP `dialogs/AccountWakeStepSelectView.kt`）
 *
 * 标签筛选药丸栏 → 快捷选择行（全选/全不选/仅未激活 5H + 搜索）→ 账号卡片列表。
 */
export interface AccountWakeStepSelectViewProps {
  filteredAccounts: AccountInfo[];
  progress: AccountWakeProgress;
  quotas: Record<string, AccountQuotaSnapshot>;
  isPrivacyMode: boolean;
  allAvailableTags: string[];
  selectedTagFilter: string | null;
  searchQuery: string;
  isAllFilteredSelected: boolean;
  onTagFilterChanged: (tag: string | null) => void;
  onSearchQueryChanged: (query: string) => void;
  onSelectAll: () => void;
  onDeselectAll: () => void;
  onSelectOnlyInactive: () => void;
  onToggleAccountSelect: (accountId: string, selected: boolean) => void;
}

export const AccountWakeStepSelectView: React.FC<AccountWakeStepSelectViewProps> = ({
  filteredAccounts,
  progress,
  quotas,
  isPrivacyMode,
  allAvailableTags,
  selectedTagFilter,
  searchQuery,
  isAllFilteredSelected,
  onTagFilterChanged,
  onSearchQueryChanged,
  onSelectAll,
  onDeselectAll,
  onSelectOnlyInactive,
  onToggleAccountSelect,
}) => {
  const { t } = useTranslation();
  const isRunning = progress.isRunning;

  return (
    <div className="flex h-full w-full flex-col gap-2.5">
      {/* 1. 标签筛选药丸栏 */}
      {allAvailableTags.length > 0 && (
        <div className="flex w-full items-center gap-1.5 overflow-x-auto pb-0.5">
          <TagFilterPill
            label={t('accountsTagAll')}
            selected={selectedTagFilter == null}
            enabled={!isRunning}
            onClick={() => onTagFilterChanged(null)}
          />
          {allAvailableTags.map((tag) => (
            <TagFilterPill
              key={tag}
              label={tag}
              selected={selectedTagFilter === tag}
              enabled={!isRunning}
              onClick={() => onTagFilterChanged(selectedTagFilter === tag ? null : tag)}
            />
          ))}
        </div>
      )}

      {/* 2. 快捷选择 + 搜索行 */}
      <div className="flex w-full items-center justify-between">
        <div className="flex items-center gap-1.5">
          <StudioCheckbox
            checked={isAllFilteredSelected}
            onCheckedChange={(checked) => (checked ? onSelectAll() : onDeselectAll())}
            enabled={!isRunning && filteredAccounts.length > 0}
          />
          <QuickButton
            label={`${t('accountsWakeSelectAll')} (${filteredAccounts.length})`}
            enabled={!isRunning && filteredAccounts.length > 0}
            onClick={onSelectAll}
          />
          <QuickButton label={t('accountsWakeDeselectAll')} enabled={!isRunning} onClick={onDeselectAll} />
          <QuickButton
            label={t('accountsWakeSelectOnlyInactive')}
            enabled={!isRunning}
            onClick={onSelectOnlyInactive}
          />
        </div>

        <StudioTextField
          value={searchQuery}
          onValueChange={onSearchQueryChanged}
          placeholder={t('accountsWakeSearchPlaceholder')}
          leadingIcon={<Search size={14} style={{ color: 'var(--studio-text-muted, #64748B)' }} />}
          height={28}
          fontSize={12}
          className="w-[180px] shrink-0"
        />
      </div>

      {/* 3. 账号列表 / 空状态 */}
      {filteredAccounts.length === 0 ? (
        <div
          className="flex w-full flex-1 flex-col items-center justify-center gap-2 rounded-xl border"
          style={{
            borderColor:
              'color-mix(in srgb, var(--md-sys-color-outline-variant, #CBD5E1) 25%, transparent)',
          }}
        >
          <UserSearch size={32} style={{ color: 'var(--md-sys-color-outline, #94A3B8)' }} />
          <span className="text-[12px]" style={{ color: 'var(--md-sys-color-on-surface-variant, #475569)' }}>
            {t('accountsWakeFilterEmpty')}
          </span>
          {(selectedTagFilter != null || searchQuery !== '') && (
            <QuickButton
              label={t('accountsWakeResetFilter')}
              enabled
              onClick={() => {
                onTagFilterChanged(null);
                onSearchQueryChanged('');
              }}
            />
          )}
        </div>
      ) : (
        <div
          className="flex w-full flex-1 flex-col gap-1.5 overflow-y-auto rounded-xl border p-2"
          style={{
            borderColor:
              'color-mix(in srgb, var(--md-sys-color-outline-variant, #CBD5E1) 25%, transparent)',
          }}
        >
          {filteredAccounts.map((account) => {
            const itemState = progress.states[account.id];
            const isSelected = itemState?.isSelected === true;
            const displayEmail = isPrivacyMode
              ? maskEmail(account.profile?.email || '')
              : account.profile?.email || '';
            const snapshot = quotas[account.id];
            const now = Math.floor(Date.now() / 1000);

            return (
              <div
                key={account.id}
                role={isRunning ? undefined : 'button'}
                onClick={() => {
                  if (!isRunning) onToggleAccountSelect(account.id, !isSelected);
                }}
                className={`flex w-full flex-col gap-1.5 rounded-[10px] border px-3 py-2 transition-colors ${
                  isRunning ? 'cursor-not-allowed' : 'cursor-pointer'
                }`}
                style={{
                  backgroundColor: isSelected
                    ? `color-mix(in srgb, var(--md-sys-color-primary, #0284C7) 8%, transparent)`
                    : 'color-mix(in srgb, var(--md-sys-color-surface-variant, #F1F5F9) 28%, transparent)',
                  borderColor: isSelected
                    ? 'color-mix(in srgb, var(--md-sys-color-primary, #0284C7) 50%, transparent)'
                    : 'color-mix(in srgb, var(--md-sys-color-outline-variant, #CBD5E1) 20%, transparent)',
                }}
              >
                <div className="flex items-center gap-2">
                  <StudioCheckbox
                    checked={isSelected}
                    onCheckedChange={() => {
                      if (!isRunning) onToggleAccountSelect(account.id, !isSelected);
                    }}
                    enabled={!isRunning}
                  />
                  <span
                    className="min-w-0 flex-1 truncate text-[14px]"
                    style={{
                      color: 'var(--md-sys-color-on-surface, #0F172A)',
                      fontWeight: isSelected ? 600 : 500,
                    }}
                  >
                    {displayEmail}
                  </span>
                  {(account.tags || []).map((tag) => (
                    <span
                      key={tag}
                      className="shrink-0 rounded px-1.5 py-px text-[10px]"
                      style={{
                        backgroundColor:
                          selectedTagFilter === tag
                            ? 'color-mix(in srgb, var(--md-sys-color-primary, #0284C7) 15%, transparent)'
                            : 'color-mix(in srgb, var(--md-sys-color-surface-variant, #F1F5F9) 60%, transparent)',
                        color:
                          selectedTagFilter === tag
                            ? 'var(--md-sys-color-primary, #0284C7)'
                            : 'var(--md-sys-color-on-surface-variant, #475569)',
                      }}
                    >
                      {tag}
                    </span>
                  ))}
                </div>

                <div className="flex items-center gap-2 pl-[26px]">
                  <QuotaStatusPill
                    label="Gemini"
                    countdown={familyFiveHourCountdown(snapshot, 'gemini', now)}
                    activeColor="var(--md-sys-color-primary, #0284C7)"
                    inactiveText={t('accountsWakeWindowInactive')}
                  />
                  {isClaudeEligibleAccount(account, snapshot) && (
                    <QuotaStatusPill
                      label="Claude"
                      countdown={familyFiveHourCountdown(snapshot, 'claude', now)}
                      activeColor="var(--md-sys-color-secondary, #6366F1)"
                      inactiveText={t('accountsWakeWindowInactive')}
                    />
                  )}
                </div>
              </div>
            );
          })}
        </div>
      )}
    </div>
  );
};

/** 快捷选择小按钮（1:1 对齐 CMP `StudioTonalButton` 的紧凑形态） */
const QuickButton: React.FC<{
  label: string;
  enabled: boolean;
  onClick: () => void;
}> = ({ label, enabled, onClick }) => (
  <button
    type="button"
    disabled={!enabled}
    onClick={onClick}
    className={`flex h-7 items-center rounded-md px-2 text-[12px] font-medium transition-colors ${
      enabled ? 'cursor-pointer hover:brightness-[0.97]' : 'cursor-not-allowed opacity-50'
    }`}
    style={{
      backgroundColor:
        'color-mix(in srgb, var(--md-sys-color-surface-variant, #F1F5F9) 70%, transparent)',
      color: 'var(--md-sys-color-on-surface-variant, #475569)',
    }}
  >
    {label}
  </button>
);
