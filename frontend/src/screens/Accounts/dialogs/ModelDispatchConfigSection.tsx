import React, { useEffect, useMemo, useState } from 'react';
import {
  Check,
  Search,
  ChevronDown,
  ChevronUp,
  RotateCcw,
  X,
} from 'lucide-react';
import { useTranslation } from '../../../i18n';
import type { AccountInfo, AccountQuotaSnapshot } from '../../../types';
import { maskEmail } from '../types';
import { resolveAccountTierBadge } from '../tierBadge';
import {
  accountSupportsSeriesSnapshot,
  modelSeriesKey,
  type DispatchModelSeriesOption,
} from './modelDispatchLogic';

export interface ModelDispatchConfigSectionProps {
  accounts: AccountInfo[];
  quotas: Record<string, AccountQuotaSnapshot>;
  excludedIDs: Set<string>;
  modelOptions: DispatchModelSeriesOption[];
  preferredAccounts: Record<string, string[]>;
  focusAccountId?: string | null;
  isPrivacyMode: boolean;
  isDark: boolean;
  onChangePreferredAccounts: (next: Record<string, string[]>) => void;
}

function accountDisplayLabel(account: AccountInfo, isPrivacyMode: boolean): string {
  const email = account.profile?.email || account.id;
  return isPrivacyMode ? maskEmail(email) : email;
}

function familyDotColor(family: DispatchModelSeriesOption['family']): string {
  if (family === 'claude') return '#E06C4C';
  if (family === 'gemini') return '#3B82F6';
  return '#64748B';
}

export const ModelDispatchConfigSection: React.FC<ModelDispatchConfigSectionProps> = ({
  accounts,
  quotas,
  excludedIDs,
  modelOptions,
  preferredAccounts,
  focusAccountId,
  isPrivacyMode,
  isDark,
  onChangePreferredAccounts,
}) => {
  const { t } = useTranslation();
  const [modelQuery, setModelQuery] = useState('');
  const [accountSearch, setAccountSearch] = useState('');
  const [expandedSeriesKey, setExpandedSeriesKey] = useState<string | null>(() => {
    if (focusAccountId) {
      const matched = modelOptions.find((opt) =>
        (preferredAccounts[opt.seriesKey] ?? []).includes(focusAccountId),
      );
      if (matched) return matched.seriesKey;
    }
    return modelOptions[0]?.seriesKey ?? null;
  });

  useEffect(() => {
    if (focusAccountId) {
      const matched = modelOptions.find((opt) =>
        (preferredAccounts[opt.seriesKey] ?? []).includes(focusAccountId),
      );
      if (matched) {
        setExpandedSeriesKey(matched.seriesKey);
        return;
      }
    }
    if (expandedSeriesKey && modelOptions.some((opt) => opt.seriesKey === expandedSeriesKey)) {
      return;
    }
    setExpandedSeriesKey(modelOptions[0]?.seriesKey ?? null);
  }, [focusAccountId, modelOptions, preferredAccounts, expandedSeriesKey]);

  const accountById = useMemo(() => {
    const map = new Map<string, AccountInfo>();
    for (const acc of accounts) {
      map.set(acc.id, acc);
    }
    return map;
  }, [accounts]);

  const filteredModels = useMemo(() => {
    const q = modelQuery.trim().toLowerCase();
    if (!q) return modelOptions;
    return modelOptions.filter(
      (opt) =>
        opt.displayName.toLowerCase().includes(q) ||
        opt.seriesKey.toLowerCase().includes(q) ||
        opt.aliases.some((alias) => alias.toLowerCase().includes(q)),
    );
  }, [modelOptions, modelQuery]);

  const filteredAccounts = useMemo(() => {
    const q = accountSearch.trim().toLowerCase();
    if (!q) return accounts;
    return accounts.filter((acc) => {
      const hay = [
        acc.profile?.email || '',
        acc.custom_note || '',
        ...(acc.tags || []),
      ]
        .join(' ')
        .toLowerCase();
      return hay.includes(q);
    });
  }, [accounts, accountSearch]);

  const configuredModelCount = useMemo(
    () =>
      Object.entries(preferredAccounts).filter(
        ([k, list]) => modelSeriesKey(k) !== '' && Array.isArray(list) && list.length > 0,
      ).length,
    [preferredAccounts],
  );

  const setModelPreferredList = (seriesKey: string, list: string[]) => {
    const key = modelSeriesKey(seriesKey);
    if (!key) return;
    const next = { ...preferredAccounts };
    const clean = Array.from(new Set(list.map((id) => id.trim()).filter(Boolean)));
    if (clean.length === 0) {
      delete next[key];
    } else {
      next[key] = clean;
    }
    onChangePreferredAccounts(next);
  };

  const toggleModelAccount = (seriesKey: string, accountId: string) => {
    const key = modelSeriesKey(seriesKey);
    if (!key) return;
    const current = new Set(preferredAccounts[key] ?? []);
    if (current.has(accountId)) {
      current.delete(accountId);
    } else {
      current.add(accountId);
    }
    setModelPreferredList(key, Array.from(current));
  };

  return (
    <div className="flex min-h-0 flex-1 flex-col gap-2.5 max-sm:flex-none">
      {/* 顶部工具条：搜索模型 + 配置汇总 + 一键清空 */}
      <div className="flex shrink-0 flex-wrap items-center gap-2">
        <label
          className="flex h-7 min-w-[200px] flex-1 items-center gap-1.5 rounded-lg border px-2.5 transition-colors focus-within:border-[var(--md-sys-color-primary)]"
          style={{
            backgroundColor: 'var(--md-sys-color-surface-container-low)',
            borderColor: 'color-mix(in srgb, var(--md-sys-color-outline-variant) 55%, transparent)',
          }}
        >
          <Search size={13} className="shrink-0 text-[var(--studio-text-muted)]" />
          <input
            type="text"
            value={modelQuery}
            onChange={(e) => setModelQuery(e.target.value)}
            placeholder={t('relayDialogDispatchSelectModelPlaceholder')}
            className="w-full min-w-0 bg-transparent text-xs text-[var(--studio-text-primary)] placeholder:text-[var(--studio-text-muted)] focus:outline-none"
          />
        </label>

        {configuredModelCount > 0 && (
          <span
            className="rounded-md px-2 py-1 text-[11px] font-medium whitespace-nowrap"
            style={{
              backgroundColor: 'color-mix(in srgb, var(--md-sys-color-primary) 12%, transparent)',
              color: 'var(--md-sys-color-primary)',
            }}
          >
            {t('relayDialogPriorityConfiguredSummary', { count: configuredModelCount })}
          </span>
        )}

        {configuredModelCount > 0 && (
          <button
            type="button"
            onClick={() => onChangePreferredAccounts({})}
            className="inline-flex h-7 shrink-0 cursor-pointer items-center gap-1 rounded-lg border px-2 text-[11px] font-medium text-[var(--studio-text-secondary)] transition-colors hover:text-[var(--studio-text-primary)]"
            style={{
              backgroundColor: 'var(--md-sys-color-surface-container-low)',
              borderColor: 'color-mix(in srgb, var(--md-sys-color-outline-variant) 60%, transparent)',
            }}
          >
            <RotateCcw size={11} />
            <span>{t('relayDialogPriorityClearAllRules')}</span>
          </button>
        )}
      </div>

      {/* 模型列表主体 */}
      <div className="min-h-0 flex-1 space-y-2 overflow-y-auto overscroll-contain pr-1 max-md:max-h-[40vh]">
        {modelOptions.length === 0 ? (
          <div className="rounded-xl border border-dashed border-[color-mix(in_srgb,var(--md-sys-color-outline-variant)_60%,transparent)] px-4 py-8 text-center text-xs text-[var(--studio-text-muted)]">
            {t('relayDialogDispatchNoModelsAvailable')}
          </div>
        ) : filteredModels.length === 0 ? (
          <div className="py-8 text-center text-xs text-[var(--studio-text-muted)]">
            {t('relayDialogCandidateEmptySearch')}
          </div>
        ) : (
          filteredModels.map((opt) => {
            const selectedIds = preferredAccounts[opt.seriesKey] ?? [];
            const selectedSet = new Set(selectedIds);
            const hasRule = selectedIds.length > 0;
            const isExpanded = expandedSeriesKey === opt.seriesKey;

            const selectableAccounts = filteredAccounts.filter((acc) => {
              if (excludedIDs.has(acc.id)) return false;
              return accountSupportsSeriesSnapshot(quotas[acc.id], opt.seriesKey, opt.aliases) !== 'disabled';
            });

            return (
              <div
                key={opt.seriesKey}
                className="rounded-xl border transition-colors"
                style={{
                  backgroundColor: isExpanded
                    ? 'var(--md-sys-color-surface-container-low)'
                    : 'color-mix(in srgb, var(--md-sys-color-surface-container-low) 55%, transparent)',
                  borderColor: hasRule
                    ? 'color-mix(in srgb, var(--md-sys-color-primary) 34%, transparent)'
                    : 'color-mix(in srgb, var(--md-sys-color-outline-variant) 50%, transparent)',
                }}
              >
                {/* 模型摘要行 */}
                <div className="flex flex-wrap items-center justify-between gap-2 px-3 py-2.5">
                  <button
                    type="button"
                    onClick={() => {
                      setExpandedSeriesKey(isExpanded ? null : opt.seriesKey);
                      setAccountSearch('');
                    }}
                    className="flex min-w-0 flex-1 cursor-pointer items-center gap-2 text-left"
                  >
                    <span
                      className="h-2 w-2 shrink-0 rounded-full"
                      style={{ backgroundColor: familyDotColor(opt.family) }}
                    />
                    <span className="truncate text-xs font-semibold text-[var(--studio-text-primary)]">
                      {opt.displayName}
                    </span>
                    <span className="hidden truncate text-[10px] text-[var(--studio-text-muted)] sm:inline">
                      {opt.seriesKey}
                    </span>
                  </button>

                  <div className="flex shrink-0 items-center gap-1.5">
                    <span
                      className="rounded-md px-2 py-0.5 text-[11px] font-medium"
                      style={{
                        backgroundColor: hasRule
                          ? 'color-mix(in srgb, var(--md-sys-color-primary) 13%, transparent)'
                          : 'color-mix(in srgb, var(--md-sys-color-surface-variant) 60%, transparent)',
                        color: hasRule
                          ? 'var(--md-sys-color-primary)'
                          : 'var(--studio-text-muted)',
                      }}
                    >
                      {hasRule
                        ? t('relayDialogPriorityModelCount', { count: selectedIds.length })
                        : t('relayDialogPriorityModelUnset')}
                    </span>

                    {hasRule && (
                      <button
                        type="button"
                        onClick={() => setModelPreferredList(opt.seriesKey, [])}
                        className="inline-flex h-6 cursor-pointer items-center gap-1 rounded-md border px-2 text-[11px] text-[var(--studio-text-secondary)] hover:text-[var(--studio-text-primary)]"
                        style={{
                          borderColor: 'color-mix(in srgb, var(--md-sys-color-outline-variant) 55%, transparent)',
                        }}
                      >
                        <RotateCcw size={10} />
                        <span>{t('relayDialogPriorityClearModel')}</span>
                      </button>
                    )}

                    <button
                      type="button"
                      onClick={() => {
                        setExpandedSeriesKey(isExpanded ? null : opt.seriesKey);
                        setAccountSearch('');
                      }}
                      className="inline-flex h-6 cursor-pointer items-center gap-1 rounded-md border px-2 text-[11px] font-medium text-[var(--studio-text-primary)] transition-colors hover:bg-[var(--md-sys-color-surface-variant)]"
                      style={{
                        borderColor: 'color-mix(in srgb, var(--md-sys-color-outline-variant) 55%, transparent)',
                      }}
                    >
                      <span>{t('relayDialogPriorityConfigureAccountsBtn')}</span>
                      {isExpanded ? <ChevronUp size={12} /> : <ChevronDown size={12} />}
                    </button>
                  </div>
                </div>

                {/* 收起态：已选优先账号胶囊 + 快捷移除 */}
                {!isExpanded && hasRule && (
                  <div className="flex flex-wrap gap-1.5 border-t border-[color-mix(in_srgb,var(--md-sys-color-outline-variant)_35%,transparent)] px-3 py-2">
                    {selectedIds.map((accId) => {
                      const acc = accountById.get(accId);
                      const isExcluded = excludedIDs.has(accId);
                      const label = acc ? accountDisplayLabel(acc, isPrivacyMode) : accId;
                      const tier = acc ? resolveAccountTierBadge(quotas[acc.id], acc.profile?.tier, isDark) : null;
                      return (
                        <span
                          key={accId}
                          className={`inline-flex items-center gap-1 rounded-md border px-1.5 py-0.5 text-[10px] font-medium ${
                            isExcluded ? 'opacity-60' : ''
                          }`}
                          style={{
                            backgroundColor: 'color-mix(in srgb, var(--md-sys-color-primary) 10%, transparent)',
                            borderColor: 'color-mix(in srgb, var(--md-sys-color-primary) 26%, transparent)',
                            color: 'var(--md-sys-color-primary)',
                          }}
                        >
                          {tier && (
                            <span className="font-bold opacity-85">[{t(tier.labelKey)}]</span>
                          )}
                          <span className={isExcluded ? 'line-through' : ''}>{label}</span>
                          <button
                            type="button"
                            onClick={() => toggleModelAccount(opt.seriesKey, accId)}
                            aria-label={`Remove ${label}`}
                            className="ml-0.5 inline-flex cursor-pointer items-center rounded opacity-75 hover:opacity-100"
                          >
                            <X size={10} />
                          </button>
                        </span>
                      );
                    })}
                  </div>
                )}

                {/* 展开态：当前模型的优先账号选择器 */}
                {isExpanded && (
                  <div className="border-t border-[color-mix(in_srgb,var(--md-sys-color-outline-variant)_45%,transparent)] px-3 py-2.5">
                    {accounts.length === 0 ? (
                      <p className="py-2 text-center text-[11px] text-[var(--studio-text-muted)]">
                        {t('relayDialogCandidateEmptySearch')}
                      </p>
                    ) : (
                      <>
                        <div className="mb-2 flex flex-wrap items-center justify-between gap-2">
                          <label
                            className="flex h-7 min-w-[160px] flex-1 items-center gap-1.5 rounded-lg border px-2 focus-within:border-[var(--md-sys-color-primary)]"
                            style={{
                              backgroundColor: 'var(--md-sys-color-surface)',
                              borderColor: 'color-mix(in srgb, var(--md-sys-color-outline-variant) 55%, transparent)',
                            }}
                          >
                            <Search size={12} className="shrink-0 text-[var(--studio-text-muted)]" />
                            <input
                              type="text"
                              value={accountSearch}
                              onChange={(e) => setAccountSearch(e.target.value)}
                              placeholder={t('relayDialogPrioritySelectAccountPlaceholder')}
                              className="w-full min-w-0 bg-transparent text-[11px] text-[var(--studio-text-primary)] placeholder:text-[var(--studio-text-muted)] focus:outline-none"
                            />
                          </label>
                          <div className="flex items-center gap-1.5">
                            <button
                              type="button"
                              onClick={() =>
                                setModelPreferredList(
                                  opt.seriesKey,
                                  selectableAccounts.map((acc) => acc.id),
                                )
                              }
                              className="h-6 cursor-pointer rounded border border-[color-mix(in_srgb,var(--md-sys-color-outline-variant)_55%,transparent)] px-2 text-[11px] text-[var(--studio-text-secondary)] hover:text-[var(--studio-text-primary)]"
                            >
                              {t('relayDialogPrioritySelectAllSupported')}
                            </button>
                            {hasRule && (
                              <button
                                type="button"
                                onClick={() => setModelPreferredList(opt.seriesKey, [])}
                                className="h-6 cursor-pointer rounded border border-[color-mix(in_srgb,var(--md-sys-color-outline-variant)_55%,transparent)] px-2 text-[11px] text-[var(--studio-text-secondary)] hover:text-[var(--studio-text-primary)]"
                              >
                                {t('relayDialogPriorityClearModel')}
                              </button>
                            )}
                          </div>
                        </div>

                        <p className="mb-2 text-[11px] text-[var(--studio-text-muted)]">
                          {hasRule
                            ? t('relayDialogPriorityPickerSetHint', { count: selectedIds.length })
                            : t('relayDialogPriorityPickerUnsetHint')}
                        </p>

                        <div className="grid grid-cols-1 gap-1.5 sm:grid-cols-2">
                          {filteredAccounts.map((acc) => {
                            const checked = selectedSet.has(acc.id);
                            const isExcluded = excludedIDs.has(acc.id);
                            const support = accountSupportsSeriesSnapshot(quotas[acc.id], opt.seriesKey, opt.aliases);
                            const unsupported = support === 'disabled';
                            const isFocused = focusAccountId === acc.id;
                            const tier = resolveAccountTierBadge(quotas[acc.id], acc.profile?.tier, isDark);
                            return (
                              <button
                                key={acc.id}
                                type="button"
                                onClick={() => toggleModelAccount(opt.seriesKey, acc.id)}
                                className={`flex cursor-pointer items-center justify-between gap-2 rounded-lg border px-2.5 py-1.5 text-left transition-colors ${
                                  isExcluded || unsupported ? 'opacity-65' : ''
                                }`}
                                style={{
                                  backgroundColor: checked
                                    ? 'color-mix(in srgb, var(--md-sys-color-primary) 11%, transparent)'
                                    : 'var(--md-sys-color-surface)',
                                  borderColor: checked
                                    ? 'color-mix(in srgb, var(--md-sys-color-primary) 45%, transparent)'
                                    : isFocused
                                      ? 'color-mix(in srgb, var(--md-sys-color-primary) 30%, transparent)'
                                      : 'color-mix(in srgb, var(--md-sys-color-outline-variant) 50%, transparent)',
                                }}
                              >
                                <span className="flex min-w-0 items-center gap-2">
                                  <span
                                    className="flex h-3.5 w-3.5 shrink-0 items-center justify-center rounded border"
                                    style={{
                                      backgroundColor: checked ? 'var(--md-sys-color-primary)' : 'transparent',
                                      borderColor: checked
                                        ? 'var(--md-sys-color-primary)'
                                        : 'var(--md-sys-color-outline-variant)',
                                      color: 'var(--md-sys-color-on-primary, #FFFFFF)',
                                    }}
                                  >
                                    {checked && <Check size={10} strokeWidth={3} />}
                                  </span>

                                  <span className="min-w-0 flex-1">
                                    <span className="flex items-center gap-1.5">
                                      {tier && (
                                        <span
                                          className="inline-flex h-4 shrink-0 items-center rounded border px-1 text-[9px] font-bold"
                                          style={{
                                            backgroundColor: tier.style.bg,
                                            color: tier.style.text,
                                            borderColor: tier.style.border,
                                          }}
                                        >
                                          {t(tier.labelKey)}
                                        </span>
                                      )}
                                      <span className="truncate text-[11px] font-medium text-[var(--studio-text-primary)]">
                                        {accountDisplayLabel(acc, isPrivacyMode)}
                                      </span>
                                    </span>
                                    {(isExcluded || unsupported) && (
                                      <span className="block text-[10px] text-[var(--studio-text-muted)]">
                                        {isExcluded
                                          ? t('relayDialogPriorityAccountExcludedHint')
                                          : t('relayDialogDispatchModelUnavailableHint')}
                                      </span>
                                    )}
                                  </span>
                                </span>
                              </button>
                            );
                          })}
                        </div>
                      </>
                    )}
                  </div>
                )}
              </div>
            );
          })
        )}
      </div>
    </div>
  );
};
