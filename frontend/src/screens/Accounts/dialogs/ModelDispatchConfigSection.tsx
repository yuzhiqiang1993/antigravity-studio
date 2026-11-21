import {
  Check,
  Search,
  ChevronDown,
  ChevronUp,
  RotateCcw,
  X,
} from 'lucide-react';
import type { AccountInfo, AccountQuotaSnapshot } from '../../../types';
import type { DispatchAccountAvailability } from '../../../types/ipc';
import { maskEmail } from '../../../domain/quota/types';
import { resolveAccountTierBadge } from '../tierBadge';
import {
  type DispatchAccountUnavailableReason,
  type DispatchModelSeriesOption
} from '../../../domain/quota/modelDispatchLogic';
import { useDispatchEditor, DispatchSeriesProps, seriesSelection } from './useDispatchEditor';

export interface ModelDispatchConfigSectionProps {
  accounts: AccountInfo[];
  quotas: Record<string, AccountQuotaSnapshot>;
  excludedIDs: Set<string>;
  /** 后端 `EvaluateModelDispatch` 返回的权威 `(seriesKey -> accountId -> availability)` 映射。 */
  availabilityBySeries?: Record<string, Record<string, DispatchAccountAvailability>>;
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

function unavailableReasonLabel(
  reason: DispatchAccountUnavailableReason | null,
  t: (key: any) => string,
): string {
  switch (reason) {
    case 'excluded':
      return t('relayDialogPriorityReasonExcluded');
    case 'invalid_credential':
      return t('relayDialogPriorityReasonInvalidCredential');
    case 'forbidden':
      return t('relayDialogPriorityReasonForbidden');
    case 'error':
      return t('relayDialogPriorityReasonError');
    case 'rate_limited':
      return t('relayDialogPriorityReasonRateLimited');
    case 'model_unsupported':
      return t('relayDialogPriorityReasonUnsupported');
    case 'quota_exhausted':
      return t('relayDialogPriorityReasonExhausted');
    default:
      return t('relayDialogPriorityReasonUnavailable');
  }
}

function familyDotColor(family: DispatchModelSeriesOption['family']): string {
  if (family === 'claude') return 'var(--studio-brand-claude, #C2410C)';
  if (family === 'gemini') return 'var(--studio-brand-gemini, #4338CA)';
  return 'var(--studio-text-muted, #4B5B70)';
}

export function ModelDispatchConfigSection(props: ModelDispatchConfigSectionProps) {
  const editor = useDispatchEditor(props);
  const { filteredModels, t } = editor;
  const { modelOptions } = props;
  return (
    <div className="flex min-h-0 flex-1 flex-col gap-2.5 max-sm:flex-none">
      {/* 顶部工具条：搜索模型 + 配置汇总 + 一键清空 */}
      {renderDispatchToolbar(props, editor)}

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
          filteredModels.map((opt) => renderDispatchSeries({ ...props, ...editor, opt }))
        )}
      </div>
    </div>
  );
}

function renderDispatchToolbar({ onChangePreferredAccounts }: ModelDispatchConfigSectionProps,
  { modelQuery, setModelQuery, t, configuredModelCount }: ReturnType<typeof useDispatchEditor>) {
  return (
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
            backgroundColor: 'var(--studio-badge-active-bg)',
            color: 'var(--studio-badge-active-fg)',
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
  );
}

function renderDispatchSeries(props: DispatchSeriesProps) {
  const { opt, t } = props;

  const seriesSelectionState = seriesSelection(props);
  const { isExpanded, hasRule, availableAccounts, selectedIds, selectableAccounts, unavailableSelectedIds } = seriesSelectionState;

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
      {renderSeriesHeading(props, seriesSelectionState)}

      {/* 收起态：已选优先账号胶囊 + 快捷移除 */}
      {!isExpanded && hasRule && (
        renderPreferredAccounts(props, seriesSelectionState)
      )}

      {/* 展开态：当前模型的优先账号选择器（仅展示当前可用账号） */}
      {isExpanded && (
        <div className="border-t border-[color-mix(in_srgb,var(--md-sys-color-outline-variant)_45%,transparent)] px-3 py-2.5">
          {props.accounts.length === 0 ? (
            <p className="py-2 text-center text-[11px] text-[var(--studio-text-muted)]">
              {t('relayDialogCandidateEmptyList')}
            </p>
          ) : availableAccounts.length === 0 && !hasRule ? (
            <p className="py-2 text-center text-[11px] text-[var(--studio-text-muted)]">
              {t('relayDialogPriorityNoAvailableAccounts')}
            </p>
          ) : (
            <>
              {availableAccounts.length > 0 && (
                renderAccountSearch(props, seriesSelectionState)
              )}

              <p className="mb-2 text-[11px] text-[var(--studio-text-muted)]">
                {hasRule
                  ? t('relayDialogPriorityPickerSetHint', { count: selectedIds.length })
                  : t('relayDialogPriorityPickerUnsetHint')}
              </p>

              {availableAccounts.length === 0 ? (
                <p className="py-2 text-center text-[11px] text-[var(--studio-text-muted)]">
                  {t('relayDialogPriorityNoAvailableAccounts')}
                </p>
              ) : selectableAccounts.length === 0 ? (
                <p className="py-2 text-center text-[11px] text-[var(--studio-text-muted)]">
                  {t('relayDialogCandidateEmptySearch')}
                </p>
              ) : (
                renderEligibleAccounts(props, seriesSelectionState)
              )}

              {unavailableSelectedIds.length > 0 && (
                renderUnavailableAccounts(props, seriesSelectionState)
              )}
            </>
          )}
        </div>
      )}
    </div>
  );
}

function renderSeriesHeading(
  { setExpandedSeriesKey, opt, setAccountSearch, t, setModelPreferredList }: DispatchSeriesProps,
  { isExpanded, hasRule, selectedIds }: ReturnType<typeof seriesSelection>
) {
  return (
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
              ? 'var(--studio-badge-active-bg)'
              : 'color-mix(in srgb, var(--md-sys-color-surface-variant) 60%, transparent)',
            color: hasRule
              ? 'var(--studio-badge-active-fg)'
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
  );
}

function renderPreferredAccounts(
  { accountById, isPrivacyMode, quotas, isDark, t, toggleModelAccount, opt }: DispatchSeriesProps,
  { selectedIds, unavailableReasonById }: ReturnType<typeof seriesSelection>
) {
  return (
    <div className="flex flex-wrap gap-1.5 border-t border-[color-mix(in_srgb,var(--md-sys-color-outline-variant)_35%,transparent)] px-3 py-2">
      {selectedIds.map((accId) => {
        const acc = accountById.get(accId);
        const reason = acc ? (unavailableReasonById.get(accId) ?? null) : null;
        const isUnavailable = !acc || reason !== null;
        const label = acc ? accountDisplayLabel(acc, isPrivacyMode) : accId;
        const tier = acc ? resolveAccountTierBadge(quotas[acc.id], acc.profile?.tier, isDark) : null;
        const reasonText = isUnavailable ? unavailableReasonLabel(reason, t) : undefined;
        return (
          <span
            key={accId}
            title={reasonText ? `${label} (${reasonText})` : undefined}
            className={`inline-flex items-center gap-1 rounded-md border px-1.5 py-0.5 text-[10px] font-medium ${isUnavailable ? 'opacity-60' : ''
              }`}
            style={{
              backgroundColor: 'var(--studio-badge-active-bg)',
              borderColor: 'var(--studio-badge-active-border)',
              color: 'var(--studio-badge-active-fg)',
            }}
          >
            {tier && (
              <span className="font-bold opacity-85">[{t(tier.labelKey)}]</span>
            )}
            <span className={isUnavailable ? 'line-through' : ''}>{label}</span>
            {reasonText && (
              <span className="opacity-80">· {reasonText}</span>
            )}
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
  );
}

function renderAccountSearch(
  { accountSearch, setAccountSearch, t, setModelPreferredList, opt }: DispatchSeriesProps,
  { selectableAccounts, hasRule }: ReturnType<typeof seriesSelection>
) {
  return (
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
          disabled={selectableAccounts.length === 0}
          onClick={() =>
            setModelPreferredList(
              opt.seriesKey,
              selectableAccounts.map((acc) => acc.id),
            )
          }
          className="h-6 cursor-pointer rounded border border-[color-mix(in_srgb,var(--md-sys-color-outline-variant)_55%,transparent)] px-2 text-[11px] text-[var(--studio-text-secondary)] hover:text-[var(--studio-text-primary)] disabled:cursor-not-allowed disabled:opacity-40"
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
  );
}

function renderEligibleAccounts(
  { focusAccountId, quotas, isDark, toggleModelAccount, opt, t, isPrivacyMode }: DispatchSeriesProps,
  { selectableAccounts, selectedSet }: ReturnType<typeof seriesSelection>
) {
  return (
    <div className="grid grid-cols-1 gap-1.5 sm:grid-cols-2">
      {selectableAccounts.map((acc) => {
        const checked = selectedSet.has(acc.id);
        const isFocused = focusAccountId === acc.id;
        const tier = resolveAccountTierBadge(quotas[acc.id], acc.profile?.tier, isDark);
        return (
          <button
            key={acc.id}
            type="button"
            onClick={() => toggleModelAccount(opt.seriesKey, acc.id)}
            className="flex cursor-pointer items-center justify-between gap-2 rounded-lg border px-2.5 py-1.5 text-left transition-colors"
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
                      title={tier.tooltipKey ? t(tier.tooltipKey) : undefined}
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
              </span>
            </span>
          </button>
        );
      })}
    </div>
  );
}

function renderUnavailableAccounts(
  { t, accountById, isPrivacyMode, toggleModelAccount, opt }: DispatchSeriesProps,
  { unavailableSelectedIds, unavailableReasonById }: ReturnType<typeof seriesSelection>
) {
  return (
    <div className="mt-2 flex flex-wrap items-center gap-1.5 rounded-lg border border-dashed border-[color-mix(in_srgb,var(--md-sys-color-outline-variant)_55%,transparent)] px-2.5 py-1.5 text-[10px] text-[var(--studio-text-muted)]">
      <span>{t('relayDialogPriorityUnavailableSelectedHint')}</span>
      {unavailableSelectedIds.map((accId) => {
        const acc = accountById.get(accId);
        const reason = acc ? (unavailableReasonById.get(accId) ?? null) : null;
        const label = acc ? accountDisplayLabel(acc, isPrivacyMode) : accId;
        const reasonText = unavailableReasonLabel(reason, t);
        return (
          <span
            key={accId}
            className="inline-flex items-center gap-1 rounded border border-[color-mix(in_srgb,var(--md-sys-color-outline-variant)_55%,transparent)] px-1.5 py-0.5 text-[var(--studio-text-secondary)] opacity-80"
          >
            <span className="line-through">{label}</span>
            <span>· {reasonText}</span>
            <button
              type="button"
              onClick={() => toggleModelAccount(opt.seriesKey, accId)}
              aria-label={`Remove ${label}`}
              className="inline-flex cursor-pointer items-center rounded opacity-75 hover:opacity-100"
            >
              <X size={10} />
            </button>
          </span>
        );
      })}
    </div>
  );
}
