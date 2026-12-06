import React, { useEffect, useMemo, useState } from 'react';
import { Check, RefreshCw, ShieldCheck } from 'lucide-react';
import type { AccountInfo, AccountQuotaSnapshot } from '../../../types';
import { StudioDialogScaffold } from '../../../components/ui/StudioDialogScaffold';
import { AccountDialogOutlineButton, AccountDialogPrimaryButton } from './AccountDialogButtons';
import { useTranslation } from '../../../i18n';
import { isAccountNeedsReauth } from '../../../domain/quota/accountAnomaly';
import {
  maskEmail,
  resolveAccountAnomaly,
  toUiModel,
} from '../../../domain/quota/types';
import { useAccountViewStore } from '../../../stores/useAccountViewStore';

export type QuotaRefreshConfirmTarget =
  | { mode: 'batch' }
  | { mode: 'single'; accountId: string };

export interface QuotaRefreshConfirmDialogProps {
  target: QuotaRefreshConfirmTarget;
  accounts: readonly AccountInfo[];
  quotas: Record<string, AccountQuotaSnapshot | undefined>;
  isPrivacyMode: boolean;
  onConfirmBatch: (checkAvailability: boolean) => void;
  onConfirmSingle: (accountId: string, checkAvailability: boolean) => void;
  onDismiss: () => void;
}

function resolveConfirmPresentation(params: {
  target: QuotaRefreshConfirmTarget;
  accounts: readonly AccountInfo[];
  quotas: Record<string, AccountQuotaSnapshot | undefined>;
  isPrivacyMode: boolean;
  savedBatchCheck: boolean;
  savedSingleCheck: boolean;
  s: ReturnType<typeof useTranslation>['s'];
  t: ReturnType<typeof useTranslation>['t'];
}) {
  const { target, accounts, quotas, isPrivacyMode, savedBatchCheck, savedSingleCheck, s, t } = params;
  const isBatch = target.mode === 'batch';
  const singleAccount = isBatch ? null : accounts.find((acc) => acc.id === target.accountId) ?? null;
  const singleIsSuspended = singleAccount
    ? resolveAccountAnomaly(toUiModel(singleAccount), quotas[singleAccount.id], s)?.kind === 'suspended'
    : false;
  let skippedCount = 0;
  if (isBatch) {
    for (const acc of accounts) {
      const snap = quotas[acc.id];
      const isSuspended = resolveAccountAnomaly(toUiModel(acc), snap, s)?.kind === 'suspended';
      if (isAccountNeedsReauth(acc, snap) || isSuspended) skippedCount += 1;
    }
  }
  const refreshableCount = Math.max(0, accounts.length - skippedCount);
  const rawEmail = singleAccount?.profile?.email || (target.mode === 'single' ? target.accountId : '');
  const displayEmail = isPrivacyMode ? maskEmail(rawEmail) : rawEmail;
  const subtitle = isBatch
    ? refreshableCount === 0 && skippedCount > 0
      ? t('accountsRefreshConfirmBatchEmptySubtitle', { skippedCount })
      : skippedCount > 0
        ? t('accountsRefreshConfirmBatchSubtitle', { refreshableCount, skippedCount })
        : t('accountsRefreshConfirmBatchSubtitleNoSkip', { refreshableCount })
    : displayEmail;
  const hintText = isBatch
    ? t('accountsRefreshConfirmBatchCheckHint')
    : singleIsSuspended
      ? t('accountsRefreshConfirmSuspendedCheckHint')
      : t('accountsRefreshConfirmSingleCheckHint');
  const defaultChecked = isBatch
    ? savedBatchCheck
    : singleIsSuspended
      ? true
      : savedSingleCheck;
  return {
    isBatch,
    singleIsSuspended,
    defaultChecked,
    checkboxDisabled: isBatch && refreshableCount === 0,
    subtitle,
    hintText,
  };
}

const AvailabilityCheckOptionCard: React.FC<{
  checked: boolean;
  disabled: boolean;
  label: string;
  hintText: string;
  onToggle: () => void;
}> = ({ checked, disabled, label, hintText, onToggle }) => (
  <button
    type="button"
    role="checkbox"
    aria-checked={checked}
    disabled={disabled}
    onClick={onToggle}
    className={`group flex w-full flex-col gap-2 rounded-xl border p-3.5 text-left transition-colors select-none focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-[var(--md-sys-color-primary,#0284C7)] ${
      disabled ? 'cursor-not-allowed opacity-55' : 'cursor-pointer'
    }`}
    style={{
      backgroundColor: checked
        ? 'color-mix(in srgb, var(--md-sys-color-primary, #0284C7) 7%, color-mix(in srgb, var(--md-sys-color-surface-variant, #F1F5F9) 40%, transparent))'
        : 'color-mix(in srgb, var(--md-sys-color-surface-variant, #F1F5F9) 45%, transparent)',
      borderColor: checked
        ? 'color-mix(in srgb, var(--md-sys-color-primary, #0284C7) 42%, transparent)'
        : 'color-mix(in srgb, var(--md-sys-color-outline-variant, #CBD5E1) 60%, transparent)',
    }}
  >
    <div className="flex items-center gap-2">
      <span
        aria-hidden="true"
        className="flex h-4 w-4 shrink-0 items-center justify-center rounded transition-all duration-150 group-active:scale-95"
        style={{
          backgroundColor: checked ? 'var(--md-sys-color-primary, #0284C7)' : 'transparent',
          border: checked
            ? '1px solid var(--md-sys-color-primary, #0284C7)'
            : '1px solid color-mix(in srgb, var(--md-sys-color-outline-variant, #CBD5E1) 90%, transparent)',
        }}
      >
        {checked && (
          <Check
            size={12}
            strokeWidth={3.2}
            style={{ color: 'var(--md-sys-color-on-primary, #FFFFFF)' }}
          />
        )}
      </span>
      <span className="inline-flex items-center gap-1.5 text-xs font-medium text-[var(--md-sys-color-on-surface,#0F172A)]">
        <ShieldCheck size={14} style={{ color: 'var(--md-sys-color-primary, #0284C7)' }} />
        <span>{label}</span>
      </span>
    </div>
    <p
      className="m-0 pl-6 text-[12px] leading-relaxed"
      style={{ color: 'var(--studio-text-secondary, #475569)' }}
    >
      {hintText}
    </p>
  </button>
);

export const QuotaRefreshConfirmDialog: React.FC<QuotaRefreshConfirmDialogProps> = ({
  target,
  accounts,
  quotas,
  isPrivacyMode,
  onConfirmBatch,
  onConfirmSingle,
  onDismiss,
}) => {
  const { t, s } = useTranslation();
  const savedBatchCheck = useAccountViewStore((st) => st.refreshBatchCheckAvailability);
  const savedSingleCheck = useAccountViewStore((st) => st.refreshSingleCheckAvailability);
  const setSavedBatchCheck = useAccountViewStore((st) => st.setRefreshBatchCheckAvailability);
  const setSavedSingleCheck = useAccountViewStore((st) => st.setRefreshSingleCheckAvailability);

  const presentation = useMemo(
    () =>
      resolveConfirmPresentation({
        target,
        accounts,
        quotas,
        isPrivacyMode,
        savedBatchCheck,
        savedSingleCheck,
        s,
        t,
      }),
    [accounts, isPrivacyMode, quotas, s, savedBatchCheck, savedSingleCheck, t, target],
  );
  const { isBatch, singleIsSuspended, defaultChecked, checkboxDisabled, subtitle, hintText } = presentation;
  const targetKey = target.mode === 'batch' ? 'batch' : `single:${target.accountId}`;
  const [checkAvailability, setCheckAvailability] = useState(defaultChecked);

  useEffect(() => {
    setCheckAvailability(defaultChecked);
    // 仅在切换弹窗目标时按记忆/默认策略初始化，避免打开期间外部刷新覆盖用户的手动勾选。
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [targetKey]);

  const effectiveChecked = checkboxDisabled ? false : checkAvailability;
  const handleToggleOption = () => {
    if (checkboxDisabled) return;
    setCheckAvailability((prev) => !prev);
  };

  const handleConfirm = () => {
    if (target.mode === 'batch') {
      if (!checkboxDisabled) setSavedBatchCheck(effectiveChecked);
      onDismiss();
      onConfirmBatch(effectiveChecked);
    } else {
      if (!singleIsSuspended) setSavedSingleCheck(effectiveChecked);
      onDismiss();
      onConfirmSingle(target.accountId, effectiveChecked);
    }
  };

  return (
    <StudioDialogScaffold
      title={t(isBatch ? 'accountsRefreshConfirmBatchTitle' : 'accountsRefreshConfirmSingleTitle')}
      subtitle={subtitle}
      icon={<RefreshCw size={18} />}
      onDismiss={onDismiss}
      maxWidth={440}
      actions={
        <>
          <AccountDialogOutlineButton onClick={onDismiss}>
            {t('commonCancel')}
          </AccountDialogOutlineButton>
          <AccountDialogPrimaryButton
            onClick={handleConfirm}
            className="flex items-center gap-1.5"
          >
            <RefreshCw size={14} />
            {t('accountsRefreshConfirmSubmit')}
          </AccountDialogPrimaryButton>
        </>
      }
    >
      <AvailabilityCheckOptionCard
        checked={effectiveChecked}
        disabled={checkboxDisabled}
        label={t('accountsRefreshConfirmCheckOption')}
        hintText={hintText}
        onToggle={handleToggleOption}
      />
    </StudioDialogScaffold>
  );
};
