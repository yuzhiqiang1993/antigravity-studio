import React, { useEffect, useState } from 'react';
import { UserCircle2, Copy, Check, RotateCw } from 'lucide-react';
import type { AccountInfo, HostDetailedStatus } from '../../../types';

import { StudioTooltip } from '../../../components/StudioTooltip';
import { StudioCheckbox } from '../../../components/StudioCheckbox';
import { useTranslation } from '../../../i18n';
import { StudioDialogScaffold } from '../../../components/StudioDialogScaffold';
import { maskEmail, type AccountTier } from '../types';

export type RestartHostKey = 'ide' | 'app' | 'extension';

export function buildSwitchConfirmPayload(
  hosts: HostDetailedStatus[],
  restartSelection: Record<RestartHostKey, boolean>,
) {
  const ideRunning = hosts.some((host) => host.type === 'ide' && host.is_running === true);
  const appRunning = hosts.some((host) => host.type === 'app' && host.is_running === true);
  const vsCodeRunning = hosts.some(
    (host) => (host.type === 'extension' || host.type === 'vscode') && host.is_running === true,
  );
  return {
    applyToIde: true,
    applyToAppCli: true,
    restartIde: ideRunning && restartSelection.ide,
    restartApp: appRunning && restartSelection.app,
    restartVsCode: vsCodeRunning && restartSelection.extension,
  };
}

function tierLabel(tier: AccountTier): string {
  switch (tier) {
    case 'ULTRA': return 'Ultra';
    case 'PRO': return 'Pro';
    case 'ENTERPRISE': return 'Enterprise';
    default: return 'Free';
  }
}

function tierBadgeStyle(tier: AccountTier, isDark: boolean) {
  switch (tier) {
    case 'ULTRA':
      return isDark
        ? { bg: 'rgba(180,83,9,0.22)', text: '#FDE68A', border: 'rgba(251,191,36,0.40)' }
        : { bg: '#FEF3C7', text: '#92400E', border: 'rgba(245,158,11,0.40)' };
    case 'ENTERPRISE':
      return isDark
        ? { bg: 'rgba(8,145,178,0.22)', text: '#A5F3FC', border: 'rgba(34,211,238,0.35)' }
        : { bg: '#ECFEFF', text: '#0E7490', border: 'rgba(6,182,212,0.35)' };
    case 'PRO':
      return isDark
        ? { bg: 'rgba(79,70,229,0.22)', text: '#C7D2FE', border: 'rgba(129,140,248,0.35)' }
        : { bg: '#EEF2FF', text: '#4338CA', border: 'rgba(129,140,248,0.35)' };
    default:
      return isDark
        ? { bg: 'rgba(255,255,255,0.06)', text: '#94A3B8', border: 'rgba(255,255,255,0.12)' }
        : { bg: '#F1F5F9', text: '#64748B', border: 'rgba(203,213,225,0.60)' };
  }
}

export interface AccountSwitchDialogProps {
  targetAccount: AccountInfo;
  tier?: AccountTier | null;
  hosts: HostDetailedStatus[];
  onRefreshHosts: () => Promise<string | null>;
  isPrivacyMode: boolean;
  isSwitching: boolean;
  onConfirm: (payload: {
    applyToIde: boolean;
    applyToAppCli: boolean;
    restartIde: boolean;
    restartApp: boolean;
    restartVsCode: boolean;
  }) => void;
  onDismiss: () => void;
  isDark: boolean;
}

export const AccountSwitchDialog: React.FC<AccountSwitchDialogProps> = ({
  targetAccount,
  tier = null,
  hosts,
  onRefreshHosts,
  isPrivacyMode,
  isSwitching,
  onConfirm,
  onDismiss,
  isDark,
}) => {
  const { t } = useTranslation();
  const ide = hosts.find((host) => host.type === 'ide');
  const app = hosts.find((host) => host.type === 'app');
  const extension = hosts.find((host) => host.type === 'extension' || host.type === 'vscode');
  const cli = hosts.find((host) => host.type === 'cli');

  const [emailCopied, setEmailCopied] = useState(false);
  const [isCheckingHosts, setIsCheckingHosts] = useState(true);
  const [hostCheckFailed, setHostCheckFailed] = useState(false);
  const [hostCheckAttempt, setHostCheckAttempt] = useState(0);
  const [restartSelection, setRestartSelection] = useState<Record<RestartHostKey, boolean>>({
    ide: true,
    app: true,
    extension: true,
  });

  useEffect(() => {
    let disposed = false;
    setIsCheckingHosts(true);
    setHostCheckFailed(false);
    onRefreshHosts().then(
      (error) => { if (!disposed) setHostCheckFailed(error !== null); },
      () => { if (!disposed) setHostCheckFailed(true); },
    ).finally(() => { if (!disposed) setIsCheckingHosts(false); });
    return () => { disposed = true; };
  }, [onRefreshHosts, hostCheckAttempt]);

  useEffect(() => {
    if (!emailCopied) return;
    const timer = window.setTimeout(() => setEmailCopied(false), 2000);
    return () => window.clearTimeout(timer);
  }, [emailCopied]);

  const runningHosts = [
    { key: 'ide' as const, title: 'Antigravity IDE', running: ide?.is_running === true },
    { key: 'app' as const, title: 'Antigravity App', running: app?.is_running === true },
    { key: 'extension' as const, title: 'VS Code', running: extension?.is_running === true },
  ].filter((host) => host.running);
  const hasRunningClients = runningHosts.length > 0;
  const hasSelectedRestart = runningHosts.some((host) => restartSelection[host.key]);
  const setRestartHostSelected = (key: RestartHostKey, next: boolean) => {
    if (isSwitching) return;
    setRestartSelection((prev) => ({ ...prev, [key]: next }));
  };
  const canConfirm = !isSwitching && !isCheckingHosts;
  const displayEmail = isPrivacyMode ? maskEmail(targetAccount.profile?.email || '') : targetAccount.profile?.email || '';
  const tierStyle = tier ? tierBadgeStyle(tier, isDark) : null;

  return (
    <StudioDialogScaffold
      title={t('accountsSwitchDialogTitle')}
      icon={<UserCircle2 size={22} />}
      maxWidth={560}
      onDismiss={onDismiss}
      disableBackdropClose={isSwitching}
      disableEscapeKey={isSwitching}
      actionsClassName="justify-end"
      contentClassName="flex flex-col gap-3.5"
      actions={
        <>
          <div className="flex shrink-0 items-center gap-2.5">
            <button
              type="button"
              disabled={isSwitching}
              onClick={onDismiss}
              className="h-9 rounded-lg border px-3.5 text-[12px] font-semibold transition-colors hover:bg-black/5 disabled:cursor-not-allowed disabled:opacity-50 dark:hover:bg-white/10"
              style={{ borderColor: 'var(--md-sys-color-outline-variant)', color: 'var(--md-sys-color-on-surface)' }}
            >
              {t('commonCancel')}
            </button>
            <button
              type="button"
              disabled={!canConfirm}
              onClick={() => onConfirm(buildSwitchConfirmPayload(hosts, restartSelection))}
              className="flex h-9 items-center gap-1.5 rounded-lg px-4 text-[12px] font-semibold transition-colors active:scale-[0.98] disabled:cursor-not-allowed disabled:opacity-50"
              style={{ backgroundColor: 'var(--md-sys-color-primary)', color: 'var(--md-sys-color-on-primary)' }}
            >
              {isSwitching && <span className="h-3.5 w-3.5 animate-spin rounded-full border-2 border-current border-t-transparent" />}
              {isSwitching ? t('accountsSwitching') : hasSelectedRestart ? t('accountsSwitchConfirmRestart') : t('accountsSwitchConfirm')}
            </button>
          </div>
        </>
      }
    >
      <div
        className="flex w-full items-center justify-between rounded-[10px] border px-3 py-2.5"
        style={{
          backgroundColor: `color-mix(in srgb, var(--md-sys-color-surface-variant, #F1F5F9) ${isDark ? 35 : 45}%, transparent)`,
          borderColor: `color-mix(in srgb, var(--md-sys-color-outline-variant, #CBD5E1) ${isDark ? 30 : 45}%, transparent)`,
        }}
      >
        <div className="flex min-w-0 flex-1 items-center gap-2.5">
          <span className="flex h-7.5 w-7.5 shrink-0 items-center justify-center rounded-full" style={{ backgroundColor: 'var(--md-sys-color-primary-container)' }}>
            <UserCircle2 size={18} style={{ color: 'var(--md-sys-color-primary)' }} />
          </span>
          <StudioTooltip text={t('accountsEmailTooltip', { email: displayEmail })}>
            <button
              type="button"
              onClick={async () => {
                try {
                  await navigator.clipboard.writeText(targetAccount.profile?.email || '');
                  setEmailCopied(true);
                } catch {
                  // 剪贴板不可用不影响切号。
                }
              }}
              className="flex max-w-full items-center gap-1 rounded px-1 py-0.5 transition-colors hover:bg-black/5 dark:hover:bg-white/10"
            >
              <span className="truncate text-[14px] font-semibold" style={{ color: 'var(--md-sys-color-on-surface)' }}>{displayEmail}</span>
              {emailCopied && <Check size={12} style={{ color: 'var(--studio-status-success)' }} />}
              <Copy size={12} style={{ color: 'var(--md-sys-color-on-surface-variant)' }} />
            </button>
          </StudioTooltip>
        </div>
        {tier != null && tierStyle && (
          <span className="shrink-0 rounded border px-1.5 py-0.5 text-[11px] font-bold" style={{ backgroundColor: tierStyle.bg, color: tierStyle.text, borderColor: tierStyle.border }}>
            {tierLabel(tier)}
          </span>
        )}
      </div>

      <div className="flex flex-col gap-2">
        <div className="flex items-center justify-between gap-3">
          <span className="text-[12px] font-semibold" style={{ color: 'var(--md-sys-color-on-surface)' }}>{t(!isCheckingHosts && !hostCheckFailed && hasRunningClients ? 'accountsSwitchRestartTitle' : 'accountsSwitchHostStatusTitle')}</span>
          <button
            type="button"
            disabled={isSwitching || isCheckingHosts}
            onClick={() => {
              setIsCheckingHosts(true);
              setHostCheckAttempt((attempt) => attempt + 1);
            }}
            className="rounded px-2 py-1 text-[12px] hover:bg-black/5 disabled:opacity-50 dark:hover:bg-white/10"
            style={{ color: 'var(--md-sys-color-primary)' }}
          >
            {t('accountsSwitchRefreshHosts')}
          </button>
        </div>
        {isCheckingHosts ? (
          <p role="status" className="py-2 text-[12px]" style={{ color: 'var(--md-sys-color-on-surface-variant)' }}>{t('accountsSwitchCheckingHosts')}</p>
        ) : (
          <>
            {hostCheckFailed && (
              <p role="status" className="rounded-[10px] border px-3 py-3 text-[12px] leading-relaxed" style={{ borderColor: 'var(--md-sys-color-outline-variant)', color: 'var(--md-sys-color-on-surface-variant)' }}>{t('accountsSwitchHostCheckFailed')}</p>
            )}
            {hasRunningClients ? (
              <>
                <p className="text-[12px] leading-relaxed" style={{ color: 'var(--md-sys-color-on-surface-variant)' }}>{t('accountsSwitchAutoRestartNotice')}</p>
                <ul className="flex flex-col gap-2">
                  {runningHosts.map((host) => {
                    const checked = restartSelection[host.key];
                    return (
                      <li
                        key={host.key}
                        onClick={() => setRestartHostSelected(host.key, !checked)}
                        className={`flex items-center justify-between gap-3 rounded-[10px] border px-3 py-2.5 transition-colors ${
                          isSwitching
                            ? 'cursor-not-allowed opacity-60'
                            : 'cursor-pointer hover:bg-black/[0.02] dark:hover:bg-white/[0.04]'
                        }`}
                        style={{
                          borderColor: checked
                            ? 'color-mix(in srgb, var(--md-sys-color-primary) 45%, var(--md-sys-color-outline-variant))'
                            : 'var(--md-sys-color-outline-variant)',
                        }}
                      >
                        <div className="flex min-w-0 items-center gap-2.5">
                          <RotateCw
                            size={15}
                            aria-hidden="true"
                            className="shrink-0 transition-colors"
                            style={{
                              color: checked ? 'var(--md-sys-color-primary)' : 'var(--md-sys-color-on-surface-variant)',
                              opacity: checked ? 1 : 0.45,
                            }}
                          />
                          <span
                            className="truncate text-[14px] font-medium transition-opacity"
                            style={{
                              color: 'var(--md-sys-color-on-surface)',
                              opacity: checked ? 1 : 0.65,
                            }}
                          >
                            {host.title}
                          </span>
                        </div>
                        <div className="flex shrink-0 items-center gap-2">
                          <span
                            className="text-[11px]"
                            style={{
                              color: checked ? 'var(--md-sys-color-primary)' : 'var(--md-sys-color-on-surface-variant)',
                              opacity: checked ? 0.9 : 0.7,
                            }}
                          >
                            {checked ? t('accountsSwitchWillRestart') : t('accountsSwitchSkipRestart')}
                          </span>
                          <StudioCheckbox
                            checked={checked}
                            disabled={isSwitching}
                            size={18}
                            onChange={(next) => setRestartHostSelected(host.key, next)}
                          />
                        </div>
                      </li>
                    );
                  })}
                </ul>
                {extension?.is_running && restartSelection.extension && (
                  <p className="text-[12px] leading-relaxed" style={{ color: 'var(--md-sys-color-on-surface-variant)' }}>{t('accountsSwitchVsCodeRestartNotice')}</p>
                )}
              </>
            ) : !hostCheckFailed && !cli?.is_running && (
              <p className="py-2 text-[12px]" style={{ color: 'var(--md-sys-color-on-surface-variant)' }}>{t('accountsSwitchNoRunningApps')}</p>
            )}
            {cli?.is_running && (
              <p role="status" className="rounded-[10px] border px-3 py-3 text-[12px] leading-relaxed" style={{ borderColor: 'var(--md-sys-color-outline-variant)', color: 'var(--md-sys-color-on-surface-variant)' }}>
                {t('accountsSwitchCliManualRestart')}
              </p>
            )}
          </>
        )}
      </div>
    </StudioDialogScaffold>
  );
};
