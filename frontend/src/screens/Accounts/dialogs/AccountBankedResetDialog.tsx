import { formatMessage } from '../../../i18n/lookup.ts';
import React, { useMemo, useState } from 'react';
import { AlertTriangle, CheckCircle2, Clock, Sparkles, Ticket } from 'lucide-react';
import { ConfirmDialog } from '../../../components/ui/ConfirmDialog';
import { StudioDialogScaffold } from '../../../components/ui/StudioDialogScaffold';
import { StudioButton } from '../../../components/ui/StudioButton';
import { StudioApi } from '../../../ipc/bindings';
import { useAccountStore } from '../../../stores/useAccountStore';
import { notify } from '../../../stores/useNotificationStore';
import { useTranslation, type I18nDictionary } from '../../../i18n';
import { fillTemplate } from '../../../i18n/interpolate';
import { maskEmail } from '../../../domain/quota/types';
import {
  describeBankedResetCoverage,
  getActiveBankedResets,
  hasQuotaToSpareForReset,
} from '../../../domain/quota/bankedResetUtils';
import type { AccountInfo, AccountQuotaSnapshot, BankedQuotaReset } from '../../../types';

interface AccountBankedResetDialogProps {
  account: AccountInfo;
  snapshot: AccountQuotaSnapshot | undefined;
  isDark: boolean;
  isPrivacyMode: boolean;
  onClose: () => void;
}

function resolveIneligibleMessage(reason: string | undefined, s: I18nDictionary): string {
  switch ((reason || '').toUpperCase()) {
    case 'USAGE_BELOW_THRESHOLD':
      return s.accountsBankedResetIneligibleUsage;
    case 'PLAN_MANAGER_ONLY':
      return s.accountsBankedResetIneligiblePlanManager;
    default:
      return s.accountsBankedResetIneligibleOther;
  }
}

function formatResetExpiry(reset: BankedQuotaReset, s: I18nDictionary, language: string): string {
  const epoch = reset.expireTimeEpochSeconds;
  const iso = reset.expireTimeIso;
  const ms = epoch && epoch > 0 ? epoch * 1000 : iso ? Date.parse(iso) : NaN;
  if (!Number.isFinite(ms)) return s.accountsBankedResetNoExpiry;
  const formatted = new Intl.DateTimeFormat(language, {
    month: 'short',
    day: 'numeric',
    hour: '2-digit',
    minute: '2-digit',
  }).format(new Date(ms));
  return fillTemplate(s.accountsBankedResetExpiresAt, { time: formatted });
}

function formatResetScope(
  reset: BankedQuotaReset,
  snapshot: AccountQuotaSnapshot | undefined,
  s: I18nDictionary,
): string {
  const coverage = describeBankedResetCoverage(reset, snapshot, s);
  return coverage.length > 0
    ? fillTemplate(s.accountsBankedResetScopeBuckets, { buckets: coverage.join(' · ') })
    : s.accountsBankedResetScopeAll;
}

interface ResetVoucherRowProps {
  reset: BankedQuotaReset;
  snapshot: AccountQuotaSnapshot | undefined;
  missingProject: boolean;
  claimingId: string | null;
  isDark: boolean;
  s: I18nDictionary;
  onRequestConfirm: (resetId: string) => void;
}

const ResetVoucherSpareNotice: React.FC<{ isDark: boolean; text: string }> = ({ isDark, text }) => (
  <div
    className="flex items-start gap-1.5 rounded-lg border px-2.5 py-2 text-[11px]"
    style={{
      backgroundColor: `color-mix(in srgb, var(--studio-status-warning-container) ${isDark ? 35 : 70}%, transparent)`,
      borderColor: 'color-mix(in srgb, var(--studio-status-warning) 30%, transparent)',
      color: 'var(--studio-status-on-warning-container)',
    }}
  >
    <AlertTriangle size={13} className="mt-0.5 shrink-0" />
    <span>{text}</span>
  </div>
);

function VoucherSummary({ reset, snapshot }: Pick<ResetVoucherRowProps, 'reset' | 'snapshot'>) {
  const { s, language } = useTranslation();
  const scopeText = formatResetScope(reset, snapshot, s);
  const remainingLabel = formatMessage(s, 'accountsBankedResetRemaining', {
    count: String(reset.remainingCount),
  });

  return (
    <div className="flex min-w-0 flex-col gap-1">
      <div className="flex flex-wrap items-center gap-2">
        <span
          className="truncate text-[13px] font-semibold"
          style={{ color: 'var(--md-sys-color-on-surface)' }}
        >
          {reset.displayLabel?.trim() || reset.resetId}
        </span>
        <span
          className="inline-flex h-5 items-center rounded-full px-2 text-[11px] font-semibold"
          style={{
            backgroundColor: 'color-mix(in srgb, var(--md-sys-color-primary) 12%, transparent)',
            color: 'var(--md-sys-color-primary)',
          }}
        >
          {remainingLabel}
        </span>
      </div>
      <div className="flex flex-wrap items-center gap-x-3 gap-y-1 text-[11px] text-[var(--studio-text-secondary)]">
        <span className="inline-flex items-center gap-1">
          <Clock size={12} />
          {formatResetExpiry(reset, s, language)}
        </span>
        <span>{scopeText}</span>
      </div>
    </div>
  );
}

const ResetVoucherRow: React.FC<ResetVoucherRowProps> = ({
  reset,
  snapshot,
  missingProject,
  claimingId,
  isDark,
  s,
  onRequestConfirm,
}) => {
  const isClaiming = claimingId === reset.resetId;
  const canClaim = reset.claimable && !missingProject && claimingId === null;
  const spareWarning = reset.claimable && hasQuotaToSpareForReset(reset, snapshot);
  return (
    <div
      className="flex flex-col gap-2.5 rounded-xl border p-3.5"
      style={{
        backgroundColor: reset.claimable
          ? `color-mix(in srgb, var(--md-sys-color-primary-container) ${isDark ? 18 : 30}%, var(--md-sys-color-surface))`
          : 'var(--md-sys-color-surface-container-low)',
        borderColor: reset.claimable
          ? 'color-mix(in srgb, var(--md-sys-color-primary) 30%, transparent)'
          : 'var(--md-sys-color-outline-variant)',
      }}
    >
      <div className="flex items-start justify-between gap-3">
        <VoucherSummary reset={reset} snapshot={snapshot} />

        {reset.claimable && (
          <StudioButton
            type="button"
            variant="primary"
            size="sm"
            disabled={!canClaim}
            onClick={() => onRequestConfirm(reset.resetId)}
          >
            <Sparkles size={13} />
            <span>{isClaiming ? s.accountsBankedResetConfirmingAction : s.accountsBankedResetConfirmAction}</span>
          </StudioButton>
        )}
      </div>

      {!reset.claimable && (
        <div
          className="flex items-center gap-1.5 rounded-lg px-2.5 py-1.5 text-[11px]"
          style={{
            backgroundColor: 'color-mix(in srgb, var(--md-sys-color-surface-variant) 55%, transparent)',
            color: 'var(--studio-text-secondary)',
          }}
        >
          <AlertTriangle size={13} className="shrink-0" />
          <span>{resolveIneligibleMessage(reset.ineligibleReason, s)}</span>
        </div>
      )}

      {spareWarning && <ResetVoucherSpareNotice isDark={isDark} text={s.accountsBankedResetSpareWarning} />}
    </div>
  );
};

const ResetClaimConfirmBody: React.FC<{
  displayEmail: string;
  reset: BankedQuotaReset;
  snapshot: AccountQuotaSnapshot | undefined;
  isDark: boolean;
  s: I18nDictionary;
}> = ({ displayEmail, reset, snapshot, isDark, s }) => {
  const spareWarning = hasQuotaToSpareForReset(reset, snapshot);
  const scopeText = formatResetScope(reset, snapshot, s);
  const remainingLabel = formatMessage(s, 'accountsBankedResetRemaining', {
    count: String(reset.remainingCount),
  });
  return (
    <div className="flex flex-col gap-3">
      <p className="m-0 text-sm leading-relaxed text-[var(--studio-text-secondary)]">
        {s.accountsBankedResetConfirmSpareHint}
      </p>
      <div
        className="flex flex-col gap-1 rounded-xl border px-3 py-2.5 text-xs"
        style={{
          backgroundColor: 'var(--md-sys-color-surface-container-low)',
          borderColor: 'var(--md-sys-color-outline-variant)',
        }}
      >
        <div className="font-semibold text-[var(--md-sys-color-on-surface)]">
          {reset.displayLabel?.trim() || reset.resetId} · {remainingLabel}
        </div>
        <div className="text-[var(--studio-text-secondary)]">{displayEmail}</div>
        <div className="text-[var(--studio-text-secondary)]">{scopeText}</div>
      </div>
      {spareWarning && <ResetVoucherSpareNotice isDark={isDark} text={s.accountsBankedResetSpareWarning} />}
    </div>
  );
};

const ResetVoucherListBody: React.FC<{
  activeResets: BankedQuotaReset[];
  snapshot: AccountQuotaSnapshot | undefined;
  missingProject: boolean;
  claimingId: string | null;
  isDark: boolean;
  s: I18nDictionary;
  onRequestConfirm: (resetId: string) => void;
}> = ({ activeResets, snapshot, missingProject, claimingId, isDark, s, onRequestConfirm }) => (
  <div className="flex flex-col gap-3 py-1">
    <p className="m-0 text-xs leading-5 text-[var(--studio-text-secondary)]">
      {s.accountsBankedResetModalDesc}
    </p>

    {missingProject && (
      <div
        className="flex items-center gap-2 rounded-lg border px-3 py-2 text-xs"
        style={{
          backgroundColor: 'color-mix(in srgb, var(--studio-status-warning-container) 70%, transparent)',
          borderColor: 'color-mix(in srgb, var(--studio-status-warning) 30%, transparent)',
          color: 'var(--studio-status-on-warning-container)',
        }}
      >
        <AlertTriangle size={14} className="shrink-0" />
        <span>{s.accountsBankedResetMissingProject}</span>
      </div>
    )}

    {activeResets.length === 0 ? (
      <div className="flex flex-col items-center gap-2 py-8 text-center text-xs text-[var(--studio-text-muted)]">
        <CheckCircle2 size={28} className="opacity-50" />
        <span>{s.accountsBankedResetEmpty}</span>
      </div>
    ) : (
      <div className="flex flex-col gap-2.5">
        {activeResets.map((reset) => (
          <ResetVoucherRow
            key={reset.resetId}
            reset={reset}
            snapshot={snapshot}
            missingProject={missingProject}
            claimingId={claimingId}
            isDark={isDark}
            s={s}
            onRequestConfirm={onRequestConfirm}
          />
        ))}
      </div>
    )}
  </div>
);

export const AccountBankedResetDialog: React.FC<AccountBankedResetDialogProps> = ({
  account,
  snapshot,
  isDark,
  isPrivacyMode,
  onClose,
}) => {
  const { s } = useTranslation();
  const [claimingId, setClaimingId] = useState<string | null>(null);
  const [confirmingId, setConfirmingId] = useState<string | null>(null);

  const rawEmail = account.profile?.email || account.id;
  const displayEmail = isPrivacyMode ? maskEmail(rawEmail) : rawEmail;
  const missingProject = !account.cloud_code_project_id?.trim();
  const activeResets = useMemo(() => getActiveBankedResets(snapshot), [snapshot]);
  const pendingConfirmReset = useMemo(
    () =>
      confirmingId
        ? activeResets.find((item) => item.resetId === confirmingId && item.claimable) ?? null
        : null,
    [activeResets, confirmingId],
  );
  const lockOuterDismiss = claimingId !== null || pendingConfirmReset !== null;

  const handleClaim = async (reset: BankedQuotaReset) => {
    if (claimingId !== null || missingProject) return;
    setConfirmingId(null);
    setClaimingId(reset.resetId);
    try {
      const updated = await StudioApi.claimAccountBankedQuotaReset(account.id, reset.resetId);
      if (updated) {
        useAccountStore.getState().applyQuotaSnapshot(account.id, updated);
      }
      notify.success(fillTemplate(s.accountsBankedResetSuccess, { email: displayEmail }));
    } catch (error) {
      const message = error instanceof Error ? error.message : String(error);
      notify.error(fillTemplate(s.accountsBankedResetFailed, { error: message }));
    } finally {
      setClaimingId(null);
    }
  };

  return (
    <>
      <StudioDialogScaffold
        title={s.accountsBankedResetModalTitle}
        subtitle={displayEmail}
        icon={<Ticket size={18} style={{ color: 'var(--studio-text-accent)' }} />}
        maxWidth={540}
        maxHeight="80vh"
        disableBackdropClose={lockOuterDismiss}
        disableEscapeKey={lockOuterDismiss}
        onDismiss={() => {
          if (!lockOuterDismiss) onClose();
        }}
        actions={
          <StudioButton type="button" variant="outlined" size="sm" disabled={lockOuterDismiss} onClick={onClose}>
            {s.commonClose}
          </StudioButton>
        }
      >
        <ResetVoucherListBody
          activeResets={activeResets}
          snapshot={snapshot}
          missingProject={missingProject}
          claimingId={claimingId}
          isDark={isDark}
          s={s}
          onRequestConfirm={setConfirmingId}
        />
      </StudioDialogScaffold>

      {pendingConfirmReset && (
        <ConfirmDialog
          title={s.accountsBankedResetConfirmDialogTitle}
          message={
            <ResetClaimConfirmBody
              displayEmail={displayEmail}
              reset={pendingConfirmReset}
              snapshot={snapshot}
              isDark={isDark}
              s={s}
            />
          }
          confirmLabel={s.accountsBankedResetConfirmDialogAction}
          cancelLabel={s.commonCancel}
          isDestructive
          zIndex={10000}
          onConfirm={() => void handleClaim(pendingConfirmReset)}
          onDismiss={() => setConfirmingId(null)}
        />
      )}
    </>
  );
};
