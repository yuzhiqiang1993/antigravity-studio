import React from 'react';
import { UserSearch, Search, X as ClearIcon } from 'lucide-react';
import type { AccountInfo, AccountQuotaSnapshot } from '../../../types';
import { StudioCheckbox } from '../StudioForm';
import { useTranslation } from '../../../i18n';
import { maskEmail, isClaudeEligibleAccount, resolveAccountTier } from '../types';
import {
  AccountWakeProgress,
  QuotaStatusPill,
  TagFilterPill,
  familyFiveHourCountdown,
  resolveArgonWeeklyInfo,
} from './AccountWakeComponents';

/**
 * 唤醒向导 Step 1：选择账号
 * 视觉优化：对齐 App M3 现代设计语言，融入 Argon 周额度药丸，提升卡片层次与交互触感。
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
  const now = Math.floor(Date.now() / 1000);

  return (
    <div className="flex h-full w-full flex-col gap-3">
      {/* 1. 标签筛选药丸栏 */}
      {allAvailableTags.length > 0 && (
        <div className="flex w-full items-center gap-1.5 overflow-x-auto pb-0.5 no-scrollbar">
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
      <div className="flex w-full items-center justify-between gap-3">
        <div className="flex items-center gap-1.5">
          <div className="flex items-center pr-1">
            <StudioCheckbox
              checked={isAllFilteredSelected}
              onCheckedChange={(checked) => (checked ? onSelectAll() : onDeselectAll())}
              enabled={!isRunning && filteredAccounts.length > 0}
            />
          </div>
          <FilterActionButton
            label={`${t('accountsWakeSelectAll')} (${filteredAccounts.length})`}
            enabled={!isRunning && filteredAccounts.length > 0}
            active={isAllFilteredSelected}
            onClick={onSelectAll}
          />
          <FilterActionButton
            label={t('accountsWakeDeselectAll')}
            enabled={!isRunning}
            onClick={onDeselectAll}
          />
          <FilterActionButton
            label={t('accountsWakeSelectOnlyInactive')}
            enabled={!isRunning}
            onClick={onSelectOnlyInactive}
            highlight
          />
        </div>

        {/* 现代微质感搜索框 */}
        <div
          className="relative flex h-8 w-[210px] shrink-0 items-center gap-1.5 rounded-lg border px-2.5 transition-all focus-within:ring-2"
          style={{
            backgroundColor:
              'color-mix(in srgb, var(--md-sys-color-surface-container, #F8FAFC) 80%, transparent)',
            borderColor:
              'color-mix(in srgb, var(--md-sys-color-outline-variant, #CBD5E1) 40%, transparent)',
          }}
        >
          <Search size={14} style={{ color: 'var(--studio-text-muted, #64748B)' }} className="shrink-0" />
          <input
            type="text"
            value={searchQuery}
            onChange={(e) => onSearchQueryChanged(e.target.value)}
            placeholder={t('accountsWakeSearchPlaceholder')}
            className="w-full min-w-0 bg-transparent text-[12px] outline-none placeholder:text-[var(--studio-text-muted,#64748B)]"
            style={{ color: 'var(--studio-text-primary, #0F172A)' }}
          />
          {searchQuery && (
            <button
              type="button"
              onClick={() => onSearchQueryChanged('')}
              className="flex h-4 w-4 shrink-0 items-center justify-center rounded-full text-slate-400 hover:text-slate-600 dark:hover:text-slate-200"
            >
              <ClearIcon size={12} />
            </button>
          )}
        </div>
      </div>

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
            <UserSearch size={24} style={{ color: 'var(--md-sys-color-outline, #94A3B8)' }} />
          </div>
          <span className="text-[13px] font-medium" style={{ color: 'var(--studio-text-secondary, #334155)' }}>
            {t('accountsWakeFilterEmpty')}
          </span>
          {(selectedTagFilter != null || searchQuery !== '') && (
            <button
              type="button"
              onClick={() => {
                onTagFilterChanged(null);
                onSearchQueryChanged('');
              }}
              className="rounded-lg border px-3 py-1 text-[12px] font-medium transition-colors hover:brightness-95"
              style={{
                backgroundColor: 'var(--md-sys-color-surface-container-high, #FFFFFF)',
                borderColor: 'var(--md-sys-color-outline-variant, #CBD5E1)',
                color: 'var(--md-sys-color-primary, #0284C7)',
              }}
            >
              {t('accountsWakeResetFilter')}
            </button>
          )}
        </div>
      ) : (
        <div
          className="flex w-full flex-1 flex-col gap-2 overflow-y-auto rounded-2xl border p-2.5 transition-all"
          style={{
            borderColor:
              'color-mix(in srgb, var(--md-sys-color-outline-variant, #CBD5E1) 25%, transparent)',
            backgroundColor:
              'color-mix(in srgb, var(--md-sys-color-surface-container-lowest, #FFFFFF) 40%, transparent)',
          }}
        >
          {filteredAccounts.map((account) => {
            const itemState = progress.states[account.id];
            const isSelected = itemState?.isSelected === true;
            const displayEmail = isPrivacyMode
              ? maskEmail(account.profile?.email || '')
              : account.profile?.email || '';
            const snapshot = quotas[account.id];
            const tier = resolveAccountTier(snapshot);

            // 解析 Argon 周配额
            const argonInfo = resolveArgonWeeklyInfo(snapshot, now, {
              shared: t('accountsWakePillShared'),
              exhausted: t('accountsWakePillExhausted'),
            });

            return (
              <div
                key={account.id}
                role={isRunning ? undefined : 'button'}
                onClick={() => {
                  if (!isRunning) onToggleAccountSelect(account.id, !isSelected);
                }}
                className={`group relative flex w-full flex-col gap-1.5 rounded-xl border px-3.5 py-2.5 transition-all duration-150 ${
                  isRunning ? 'cursor-not-allowed' : 'cursor-pointer hover:shadow-xs'
                }`}
                style={{
                  backgroundColor: isSelected
                    ? 'color-mix(in srgb, var(--md-sys-color-primary, #0284C7) 7%, transparent)'
                    : 'color-mix(in srgb, var(--md-sys-color-surface-container-low, #F8FAFC) 65%, transparent)',
                  borderColor: isSelected
                    ? 'color-mix(in srgb, var(--md-sys-color-primary, #0284C7) 45%, transparent)'
                    : 'color-mix(in srgb, var(--md-sys-color-outline-variant, #CBD5E1) 25%, transparent)',
                  boxShadow: isSelected
                    ? '0 1px 3px rgba(2, 132, 199, 0.08)'
                    : 'none',
                }}
              >
                {/* 邮箱与标签行 */}
                <div className="flex items-center gap-2.5">
                  <div className="shrink-0" onClick={(e) => e.stopPropagation()}>
                    <StudioCheckbox
                      checked={isSelected}
                      onCheckedChange={() => {
                        if (!isRunning) onToggleAccountSelect(account.id, !isSelected);
                      }}
                      enabled={!isRunning}
                    />
                  </div>

                  <span
                    className="min-w-0 flex-1 truncate text-[13.5px] leading-tight transition-colors"
                    style={{
                      color: isSelected
                        ? 'var(--studio-text-accent, #0369A1)'
                        : 'var(--studio-text-primary, #0F172A)',
                      fontWeight: isSelected ? 600 : 500,
                    }}
                  >
                    {displayEmail}
                  </span>

                  {/* 账号等级 Badge */}
                  {tier && tier !== 'FREE' && (
                    <span
                      className="shrink-0 rounded-full px-2 py-0.5 text-[10px] font-bold tracking-wider"
                      style={{
                        backgroundColor:
                          tier === 'ULTRA'
                            ? 'color-mix(in srgb, #9333EA 14%, transparent)'
                            : 'color-mix(in srgb, var(--md-sys-color-primary, #0284C7) 14%, transparent)',
                        color:
                          tier === 'ULTRA'
                            ? '#9333EA'
                            : 'var(--md-sys-color-primary, #0284C7)',
                        border: `1px solid color-mix(in srgb, ${tier === 'ULTRA' ? '#9333EA' : 'var(--md-sys-color-primary, #0284C7)'} 30%, transparent)`,
                      }}
                    >
                      {tier}
                    </span>
                  )}

                  {/* 用户自定义标签 */}
                  {(account.tags || []).map((tag) => (
                    <span
                      key={tag}
                      className="shrink-0 rounded-md px-1.5 py-0.5 text-[10px] font-medium"
                      style={{
                        backgroundColor:
                          selectedTagFilter === tag
                            ? 'color-mix(in srgb, var(--md-sys-color-primary, #0284C7) 16%, transparent)'
                            : 'color-mix(in srgb, var(--md-sys-color-surface-variant, #F1F5F9) 70%, transparent)',
                        color:
                          selectedTagFilter === tag
                            ? 'var(--md-sys-color-primary, #0284C7)'
                            : 'var(--studio-text-secondary, #334155)',
                        border: '1px solid color-mix(in srgb, var(--md-sys-color-outline-variant, #CBD5E1) 25%, transparent)',
                      }}
                    >
                      {tag}
                    </span>
                  ))}
                </div>

                {/* 配额状态药丸行：Gemini 5H + Claude 5H + Argon 周额度 */}
                <div className="flex flex-wrap items-center gap-2 pl-[26px]">
                  {/* Gemini 5H */}
                  <QuotaStatusPill
                    label="Gemini"
                    countdown={familyFiveHourCountdown(snapshot, 'gemini', now)}
                    activeColor="var(--studio-model-gemini, #0284C7)"
                    inactiveText={t('accountsWakeWindowInactive')}
                  />

                  {/* Claude 5H (有权限账号展示) */}
                  {isClaudeEligibleAccount(account, snapshot) && (
                    <QuotaStatusPill
                      label="Claude"
                      countdown={familyFiveHourCountdown(snapshot, 'claude', now)}
                      activeColor="var(--studio-model-claude, #6366F1)"
                      inactiveText={t('accountsWakeWindowInactive')}
                    />
                  )}

                  {/* Argon 周额度 (支持 Argon 账号展示) */}
                  {argonInfo && (
                    <QuotaStatusPill
                      label="Argon"
                      windowLabel={t('accountsWakePillArgonWeekly')}
                      valueText={`${t('accountsWakePillArgonWeekly')}: ${argonInfo.displayText}`}
                      activeColor="var(--studio-model-argon, #8B5CF6)"
                      isActive={!argonInfo.isExhausted}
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
    className={`flex h-7 items-center rounded-lg border px-2.5 text-[11.5px] font-medium transition-all select-none ${
      enabled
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
        ? 'var(--md-sys-color-primary, #0284C7)'
        : 'var(--studio-text-secondary, #334155)',
    }}
  >
    {label}
  </button>
);
