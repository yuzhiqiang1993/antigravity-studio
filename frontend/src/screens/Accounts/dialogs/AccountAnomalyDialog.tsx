import React, { useCallback, useEffect, useRef, useState } from 'react';
import {
  Ban,
  Check,
  CircleAlert,
  Code,
  Copy,
  ExternalLink,
  Lightbulb,
  LogIn,
  Radar,
  RefreshCw,
  ShieldAlert,
  Square,
  TriangleAlert,
} from 'lucide-react';
import { accountAnomalyTone, type AccountAnomaly, type AccountAnomalyLink } from '../../../domain/quota/accountAnomaly';
import type { AccountAvailabilityCheckResult, ExternalURLOpenResult } from '../../../types/ipc';
import { ExternalLinkActions } from '../../../components/browser/ExternalLinkActions';
import { StudioDialogScaffold } from '../../../components/ui/StudioDialogScaffold';
import { AccountDialogOutlineButton, AccountDialogPrimaryButton } from './AccountDialogButtons';
import { COPY_FEEDBACK_MS, useCopyFeedback } from '../../../hooks/useCopyFeedback';
import { useTranslation, type I18nKey, type TranslationParams } from '../../../i18n';
import { notify } from '../../../stores/useNotificationStore';
import { usePrivacyStore } from '../../../stores/usePrivacyStore';
import { displayMaskedEmail } from '../../../utils/privacy';
import { AccountBrowserEnvBar } from '../../../components/browser/AccountBrowserEnvBar';
import {
  useVerificationUnlockPoller,
  type VerificationUnlockPollerState,
} from './useVerificationUnlockPoller';

type TranslateFn = (key: I18nKey, params?: TranslationParams) => string;

interface AccountAnomalyDialogProps {
  accountId: string;
  anomaly: AccountAnomaly;
  accountEmail: string;
  onDismiss: () => void;
  onRefresh?: (() => void) | null;
  onCheckAvailability?: ((accountId: string) => Promise<AccountAvailabilityCheckResult>) | null;
  onReauth?: (() => void) | null;
  onConfigureBrowser?: (() => void) | null;
  onOpenExternalUrl?: ((url: string) => Promise<ExternalURLOpenResult | null>) | null;
}

function useSuspendedRecheck(
  accountId: string,
  accountEmail: string,
  onCheckAvailability: AccountAnomalyDialogProps['onCheckAvailability'],
  t: TranslateFn,
) {
  const [rechecking, setRechecking] = useState(false);
  const mountedRef = useRef(true);
  useEffect(() => {
    mountedRef.current = true;
    return () => {
      mountedRef.current = false;
    };
  }, []);
  const trigger = useCallback(async () => {
    if (!onCheckAvailability || rechecking) return;
    setRechecking(true);
    try {
      const result = await onCheckAvailability(accountId);
      if (mountedRef.current) notifyRecheckOutcome(t, accountEmail, result);
    } catch (err: unknown) {
      if (mountedRef.current) {
        const detail = err instanceof Error ? err.message : String(err || t('commonError'));
        notify.error(t('accountsAvailabilityCheckFailedNotice', { error: detail }));
      }
    } finally {
      if (mountedRef.current) setRechecking(false);
    }
  }, [accountEmail, accountId, onCheckAvailability, rechecking, t]);
  return { rechecking, trigger };
}

export const AccountAnomalyDialog: React.FC<AccountAnomalyDialogProps> = ({
  accountId,
  anomaly,
  accountEmail,
  onDismiss,
  onRefresh,
  onCheckAvailability,
  onReauth,
  onConfigureBrowser,
  onOpenExternalUrl,
}) => {
  const { t } = useTranslation();
  const { copiedKey, triggerCopy } = useCopyFeedback<'url' | 'error'>(COPY_FEEDBACK_MS.extended);
  const privacy = usePrivacyStore((st) => st.isPrivacyMode);
  const displayEmail = displayMaskedEmail(accountEmail, privacy);
  const suspendedRecheck = useSuspendedRecheck(accountId, displayEmail, onCheckAvailability, t);
  const canWatchUnlock = anomaly.kind === 'verification' && Boolean(onCheckAvailability);

  const fallbackCheck = useCallback(async (): Promise<AccountAvailabilityCheckResult> => ({
    accountId,
    email: accountEmail,
    status: 'inconclusive',
    checkedAt: Date.now(),
  }), [accountEmail, accountId]);

  const poller = useVerificationUnlockPoller({
    accountId,
    enabled: canWatchUnlock,
    onCheck: onCheckAvailability ?? fallbackCheck,
    onUnlocked: () => notify.success(t('accountsAnomalyWatchUnlockUnlocked')),
    onStoppedByStatus: () => notify.info(t('accountsAnomalyWatchUnlockStoppedByStatus')),
    onTimeout: () => notify.warning(t('accountsAnomalyWatchUnlockTimeout')),
  });

  const handleOpenLink = useCallback(
    async (url: string, autoWatch: boolean) => {
      const result = await onOpenExternalUrl?.(url);
      if (result?.opened && autoWatch && canWatchUnlock) poller.startWatching(false);
    },
    [canWatchUnlock, onOpenExternalUrl, poller],
  );

  const actionUrl = anomaly.verificationUrl?.trim() || anomaly.directVerifyUrl?.trim() || '';

  return (
    <StudioDialogScaffold
      title={anomaly.title}
      subtitle={displayEmail}
      icon={renderHeaderIcon(anomaly.kind)}
      onDismiss={onDismiss}
      maxWidth={540}
      actions={renderAnomalyActions({
        t,
        anomaly,
        poller,
        canWatchUnlock,
        recheckingSuspended: suspendedRecheck.rechecking,
        onDismiss,
        onRefresh,
        onReauth,
        onOpenExternalUrl,
        onRecheckSuspended: onCheckAvailability ? suspendedRecheck.trigger : null,
      })}
    >
      <div className="flex w-full flex-col gap-3.5">
        <AnomalyGuidanceCard
          t={t}
          anomaly={anomaly}
          actionUrl={actionUrl}
          urlCopied={copiedKey === 'url'}
          onCopyUrl={() => {
            if (actionUrl) void triggerCopy('url', actionUrl);
          }}
          onOpenUrl={onOpenExternalUrl ? handleOpenLink : null}
          poller={canWatchUnlock ? poller : null}
        />
        {onOpenExternalUrl && (actionUrl || (anomaly.checkLinks && anomaly.checkLinks.length > 0)) && (
          <AccountBrowserEnvBar
            accountId={accountId}
            accountEmail={accountEmail}
            onConfigureBrowser={onConfigureBrowser}
          />
        )}
        <RawAnomalyBox
          t={t}
          rawError={anomaly.rawError}
          errorCopied={copiedKey === 'error'}
          onCopyError={() => void triggerCopy('error', anomaly.rawError)}
        />
      </div>
    </StudioDialogScaffold>
  );
};

function notifyRecheckOutcome(t: TranslateFn, email: string, result: AccountAvailabilityCheckResult) {
  if (result.status === 'available') {
    notify.success(
      result.restoredFromSuspension
        ? t('accountsAvailabilityRestoredNotice', { email })
        : t('accountsAnomalyWatchUnlockUnlocked'),
    );
    return;
  }
  if (result.status === 'suspended') {
    notify.error(t('accountsAvailabilitySuspendedNotice', { email }));
  } else if (result.status === 'verification_required') {
    notify.warning(t('accountsAvailabilityVerificationNotice', { email }));
  } else if (result.status === 'restricted') {
    notify.warning(t('accountsAvailabilityRestrictedNotice', { email, detail: result.message || t('commonError') }));
  } else if (result.status === 'expired') {
    notify.warning(t('accountsAvailabilityExpiredNotice', { email }));
  } else {
    notify.info(t('accountsAvailabilityInconclusiveNotice', { email, detail: result.message || t('commonError') }));
  }
}

function renderHeaderIcon(kind: AccountAnomaly['kind']) {
  if (kind === 'suspended') return <Ban size={18} />;
  if (kind === 'expired') return <LogIn size={18} />;
  if (kind === 'verification') return <ShieldAlert size={18} />;
  if (kind === 'region' || kind === 'no_license') return <TriangleAlert size={18} />;
  return <CircleAlert size={18} />;
}

interface RenderActionsParams {
  t: TranslateFn;
  anomaly: AccountAnomaly;
  poller: VerificationUnlockPollerState;
  canWatchUnlock: boolean;
  recheckingSuspended: boolean;
  onDismiss: () => void;
  onRefresh?: (() => void) | null;
  onReauth?: (() => void) | null;
  onOpenExternalUrl?: ((url: string) => Promise<ExternalURLOpenResult | null>) | null;
  onRecheckSuspended?: (() => void) | null;
}

function renderAnomalyActions(p: RenderActionsParams) {
  const { t, anomaly, poller, canWatchUnlock, recheckingSuspended, onDismiss, onRefresh, onReauth, onOpenExternalUrl, onRecheckSuspended } = p;

  if (anomaly.kind === 'expired' && onReauth) {
    return (
      <>
        <AccountDialogOutlineButton onClick={onDismiss}>{t('accountsAnomalyAcknowledge')}</AccountDialogOutlineButton>
        <AccountDialogPrimaryButton className="flex items-center gap-1.5" onClick={() => { onDismiss(); onReauth(); }}>
          <LogIn size={14} />
          {t('accountsAnomalyReauthAction')}
        </AccountDialogPrimaryButton>
      </>
    );
  }

  if (canWatchUnlock) {
    return (
      <>
        <AccountDialogOutlineButton onClick={onDismiss}>{t('accountsAnomalyAcknowledge')}</AccountDialogOutlineButton>
        <AccountDialogOutlineButton className="flex items-center gap-1.5" disabled={poller.checking} onClick={() => void poller.checkNow()}>
          <RefreshCw size={14} className={poller.checking ? 'animate-spin' : undefined} />
          {t('accountsAnomalyWatchUnlockCheckNow')}
        </AccountDialogOutlineButton>
        <AccountDialogPrimaryButton
          className="flex items-center gap-1.5"
          onClick={() => (poller.watching ? poller.stopWatching() : poller.startWatching(true))}
        >
          {poller.watching ? <Square size={12} /> : <Radar size={14} />}
          {t(poller.watching ? 'accountsAnomalyWatchUnlockStop' : 'accountsAnomalyWatchUnlockAction')}
        </AccountDialogPrimaryButton>
      </>
    );
  }

  if ((anomaly.kind === 'suspended' || anomaly.kind === 'region') && anomaly.verificationUrl && onOpenExternalUrl) {
    const primaryLabel =
      anomaly.kind === 'region' ? t('accountsAnomalyChangeRegionAction') : t('accountsAnomalyAppealAction');
    return (
      <>
        {anomaly.kind === 'suspended' && onRecheckSuspended && (
          <AccountDialogOutlineButton className="flex items-center gap-1.5" disabled={recheckingSuspended} onClick={onRecheckSuspended}>
            <RefreshCw size={14} className={recheckingSuspended ? 'animate-spin' : undefined} />
            {t(recheckingSuspended ? 'accountsAnomalyRecheckingAction' : 'accountsAnomalyRecheckSuspensionAction')}
          </AccountDialogOutlineButton>
        )}
        {anomaly.kind === 'region' && onRefresh && (
          <AccountDialogOutlineButton className="flex items-center gap-1.5" onClick={() => { onRefresh(); onDismiss(); }}>
            <RefreshCw size={14} />
            {t('accountsAnomalyRefreshAccount')}
          </AccountDialogOutlineButton>
        )}
        <AccountDialogOutlineButton onClick={onDismiss}>{t('accountsAnomalyAcknowledge')}</AccountDialogOutlineButton>
        <AccountDialogPrimaryButton className="flex items-center gap-1.5" onClick={() => void onOpenExternalUrl(anomaly.verificationUrl!)}>
          <ExternalLink size={14} />
          {primaryLabel}
        </AccountDialogPrimaryButton>
      </>
    );
  }

  const showRefresh = onRefresh && anomaly.kind !== 'suspended' && anomaly.kind !== 'expired';
  return (
    <>
      {showRefresh && (
        <AccountDialogOutlineButton className="flex items-center gap-1.5" onClick={() => { onRefresh(); onDismiss(); }}>
          <RefreshCw size={14} />
          {t('accountsAnomalyRefreshAccount')}
        </AccountDialogOutlineButton>
      )}
      <AccountDialogPrimaryButton onClick={onDismiss}>{t('accountsAnomalyAcknowledge')}</AccountDialogPrimaryButton>
    </>
  );
}

const AnomalyActionUrlBar: React.FC<{
  t: TranslateFn;
  url: string;
  hint?: string;
  copyLabel: string;
  urlCopied: boolean;
  autoWatchOnOpen: boolean;
  onCopyUrl: () => void;
  onOpenUrl: ((url: string, autoWatch: boolean) => void) | null;
}> = ({ t, url, hint, copyLabel, urlCopied, autoWatchOnOpen, onCopyUrl, onOpenUrl }) => (
  <div className="flex w-full flex-col gap-1">
    {hint && (
      <span className="text-[11px] leading-4" style={{ color: 'var(--md-sys-color-on-surface-variant)' }}>
        {hint}
      </span>
    )}
    <div
      className="flex w-full items-center gap-1.5 rounded-lg border py-1.5 pl-2.5 pr-1.5"
      style={{
        backgroundColor: 'color-mix(in srgb, var(--md-sys-color-surface) 85%, transparent)',
        borderColor: 'color-mix(in srgb, var(--md-sys-color-outline-variant) 50%, transparent)',
      }}
    >
      <span className="min-w-0 flex-1 truncate font-mono text-[10px] leading-4" style={{ color: 'var(--studio-text-accent)' }} title={url}>
        {url}
      </span>
      {onOpenUrl && (
        <button
          type="button"
          onClick={() => onOpenUrl(url, autoWatchOnOpen)}
          className="flex shrink-0 cursor-pointer items-center gap-1 rounded-md border px-2 py-1.5 text-[10px] font-semibold transition-colors hover:bg-black/5 dark:hover:bg-white/10"
          style={{
            borderColor: 'color-mix(in srgb, var(--md-sys-color-outline-variant) 60%, transparent)',
            color: 'var(--md-sys-color-on-surface)',
          }}
        >
          <ExternalLink size={12} />
          {t('accountsAnomalyOpenUrl')}
        </button>
      )}
      <button
        type="button"
        onClick={onCopyUrl}
        className="flex shrink-0 cursor-pointer items-center gap-1 rounded-md px-2.5 py-1.5 text-[10px] font-semibold transition-all active:scale-[0.97]"
        style={{
          backgroundColor: urlCopied ? 'var(--studio-badge-success-bg)' : 'var(--md-sys-color-primary)',
          color: urlCopied ? 'var(--studio-badge-success-fg)' : 'var(--md-sys-color-on-primary)',
        }}
      >
        {urlCopied ? <Check size={14} /> : <Copy size={14} />}
        {urlCopied ? t('commonCopied') : copyLabel}
      </button>
    </div>
  </div>
);

const AnomalyCheckLinksRow: React.FC<{
  links: readonly AccountAnomalyLink[];
  onOpenUrl: (url: string, autoWatch: boolean) => void;
}> = ({ links, onOpenUrl }) => (
  <div className="flex flex-wrap items-center gap-1.5">
    {links.map((link) => (
      <ExternalLinkActions
        key={link.url}
        url={link.url}
        label={link.label}
        onOpen={(url) => onOpenUrl(url, false)}
        className="inline-flex cursor-pointer items-center gap-1 rounded-md border border-[var(--md-sys-color-outline-variant)]/55 bg-[var(--md-sys-color-surface)]/80 px-2.5 py-1 text-[11px] font-medium text-[var(--md-sys-color-on-surface)] hover:bg-black/5 dark:hover:bg-white/10"
      >
        <ExternalLink size={11} />
        {link.label}
      </ExternalLinkActions>
    ))}
  </div>
);

const AnomalyGuidanceCard: React.FC<{
  t: TranslateFn;
  anomaly: AccountAnomaly;
  actionUrl: string;
  urlCopied: boolean;
  onCopyUrl: () => void;
  onOpenUrl: ((url: string, autoWatch: boolean) => void) | null;
  poller: VerificationUnlockPollerState | null;
}> = ({ t, anomaly, actionUrl, urlCopied, onCopyUrl, onOpenUrl, poller }) => {
  const isErrorTone = accountAnomalyTone(anomaly.kind) === 'error';
  const cardBg = isErrorTone
    ? 'color-mix(in srgb, var(--studio-status-error-container) 45%, transparent)'
    : 'color-mix(in srgb, var(--md-sys-color-primary-container) 32%, transparent)';
  const cardBorder = isErrorTone
    ? 'color-mix(in srgb, var(--studio-status-error) 30%, transparent)'
    : 'color-mix(in srgb, var(--md-sys-color-primary) 35%, transparent)';
  const iconAccent = isErrorTone ? 'var(--studio-status-error)' : 'var(--md-sys-color-primary)';
  const copyLabel =
    anomaly.kind === 'suspended' ? t('accountsAnomalyCopyAppealUrl') : t('accountsAnomalyCopyVerificationUrl');
  const isDirectVerifyLink = anomaly.kind === 'verification' && Boolean(anomaly.directVerifyUrl);

  return (
    <div className="flex w-full flex-col gap-2.5 rounded-[10px] border p-3" style={{ backgroundColor: cardBg, borderColor: cardBorder }}>
      <div className="flex w-full items-start gap-2.5">
        <span
          className="flex h-6 w-6 shrink-0 items-center justify-center rounded-full"
          style={{ backgroundColor: `color-mix(in srgb, ${iconAccent} 12%, transparent)` }}
        >
          <Lightbulb size={14} style={{ color: iconAccent }} />
        </span>
        <div className="flex min-w-0 flex-1 flex-col gap-1">
          <div className="flex flex-wrap items-center gap-1.5">
            <span className="text-[12px] font-bold" style={{ color: 'var(--md-sys-color-on-surface)' }}>
              {t('accountsAnomalySuggestionLabel')}
            </span>
            {anomaly.reasonCode && (
              <span
                className="rounded border px-1.5 py-0.5 font-mono text-[10px] font-medium leading-none"
                style={{
                  backgroundColor: 'color-mix(in srgb, var(--md-sys-color-surface) 75%, transparent)',
                  borderColor: 'color-mix(in srgb, var(--md-sys-color-outline-variant) 55%, transparent)',
                  color: 'var(--md-sys-color-on-surface-variant)',
                }}
              >
                {anomaly.reasonCode}
              </span>
            )}
          </div>
          <span className="text-[12px] leading-[18px]" style={{ color: 'var(--md-sys-color-on-surface-variant)' }}>
            {anomaly.suggestion}
          </span>
        </div>
      </div>

      {actionUrl && (
        <AnomalyActionUrlBar
          t={t}
          url={actionUrl}
          hint={isDirectVerifyLink ? t('accountsAnomalyDirectVerifyHint') : undefined}
          copyLabel={copyLabel}
          urlCopied={urlCopied}
          autoWatchOnOpen={isDirectVerifyLink}
          onCopyUrl={onCopyUrl}
          onOpenUrl={onOpenUrl}
        />
      )}

      {anomaly.checkLinks && anomaly.checkLinks.length > 0 && onOpenUrl && (
        <AnomalyCheckLinksRow links={anomaly.checkLinks} onOpenUrl={onOpenUrl} />
      )}

      {poller && (poller.watching || poller.checking || poller.notice !== 'none') && (
        <VerificationWatchBar t={t} poller={poller} />
      )}
    </div>
  );
};

const VerificationWatchBar: React.FC<{ t: TranslateFn; poller: VerificationUnlockPollerState }> = ({ t, poller }) => {
  const displayAttempt = Math.max(1, poller.attempt);
  const message = poller.checking
    ? t('accountsAnomalyWatchUnlockChecking', { attempt: displayAttempt, max: poller.maxAttempts })
    : poller.watching
      ? t('accountsAnomalyWatchUnlockRunning', {
          attempt: Math.min(poller.attempt + 1, poller.maxAttempts),
          max: poller.maxAttempts,
          seconds: poller.secondsLeft,
        })
      : poller.notice === 'timeout'
        ? t('accountsAnomalyWatchUnlockTimeout')
        : t('accountsAnomalyWatchUnlockStoppedByStatus');

  return (
    <div
      className="flex w-full items-center gap-2 rounded-lg border px-2.5 py-1.5 text-[11px]"
      style={{
        backgroundColor: 'color-mix(in srgb, var(--md-sys-color-surface) 85%, transparent)',
        borderColor: 'color-mix(in srgb, var(--md-sys-color-primary) 35%, transparent)',
        color: 'var(--md-sys-color-on-surface)',
      }}
    >
      {poller.checking ? (
        <RefreshCw size={12} className="shrink-0 animate-spin" style={{ color: 'var(--md-sys-color-primary)' }} />
      ) : poller.watching ? (
        <span className="h-2 w-2 shrink-0 animate-pulse rounded-full" style={{ backgroundColor: 'var(--md-sys-color-primary)' }} />
      ) : (
        <CircleAlert size={12} className="shrink-0" style={{ color: 'var(--studio-status-warning)' }} />
      )}
      <span className="min-w-0 flex-1 leading-4">{message}</span>
    </div>
  );
};

const RawAnomalyBox: React.FC<{
  t: TranslateFn;
  rawError: string;
  errorCopied: boolean;
  onCopyError: () => void;
}> = ({ t, rawError, errorCopied, onCopyError }) => (
  <div
    className="flex w-full flex-col overflow-hidden rounded-[10px] border"
    style={{
      backgroundColor: 'color-mix(in srgb, var(--md-sys-color-surface-variant) 45%, transparent)',
      borderColor: 'color-mix(in srgb, var(--md-sys-color-outline-variant) 50%, transparent)',
    }}
  >
    <div
      className="flex w-full items-center justify-between px-3 py-1.5"
      style={{ backgroundColor: 'color-mix(in srgb, var(--md-sys-color-surface-variant) 65%, transparent)' }}
    >
      <div className="flex items-center gap-1.5">
        <Code size={14} style={{ color: 'var(--md-sys-color-on-surface-variant)' }} />
        <span className="text-[12px] font-semibold" style={{ color: 'var(--md-sys-color-on-surface-variant)' }}>
          {t('accountsAnomalyRawErrorLabel')}
        </span>
      </div>
      <button
        type="button"
        onClick={onCopyError}
        className="flex cursor-pointer items-center gap-1 rounded-md border px-2 py-1 text-[10px] font-medium transition-colors"
        style={{
          backgroundColor: errorCopied
            ? 'color-mix(in srgb, var(--studio-status-success-container) 50%, transparent)'
            : 'color-mix(in srgb, var(--md-sys-color-surface) 85%, transparent)',
          borderColor: errorCopied
            ? 'color-mix(in srgb, var(--studio-status-success) 50%, transparent)'
            : 'color-mix(in srgb, var(--md-sys-color-outline-variant) 45%, transparent)',
          color: errorCopied ? 'var(--studio-status-success)' : 'var(--md-sys-color-on-surface-variant)',
        }}
      >
        {errorCopied ? <Check size={12} /> : <Copy size={12} />}
        {errorCopied ? t('commonCopied') : t('accountsAnomalyCopyError')}
      </button>
    </div>
    <div className="h-px w-full" style={{ backgroundColor: 'color-mix(in srgb, var(--md-sys-color-outline-variant) 35%, transparent)' }} />
    <div className="w-full p-3">
      <pre
        className="m-0 max-h-[180px] min-h-[60px] w-full select-text overflow-auto whitespace-pre-wrap break-all font-mono text-[10px] leading-4"
        style={{ color: 'var(--md-sys-color-on-surface)' }}
      >
        {rawError}
      </pre>
    </div>
  </div>
);
