import React, { useEffect, useState } from 'react';
import { UserCircle2, Copy, Check } from 'lucide-react';
import type { AccountInfo, HostDetailedStatus } from '../../../types';
import { StudioTooltip } from '../../../components/StudioTooltip';
import { StudioCheckbox } from '../StudioForm';
import { useTranslation } from '../../../i18n';
import { StudioDialogScaffold } from '../../../components/StudioDialogScaffold';
import { maskEmail, type AccountTier } from '../types';

type RestartHost = 'ide' | 'app' | 'extension';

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
  savedRestartHosts?: Record<string, boolean> | null;
  hosts: HostDetailedStatus[];
  isPrivacyMode: boolean;
  isSwitching: boolean;
  onConfirm: (payload: {
    applyToIde: boolean;
    applyToAppCli: boolean;
    restartIde: boolean;
    restartApp: boolean;
    restartVsCode: boolean;
    rememberChoice: boolean;
  }) => void;
  onDismiss: () => void;
  isDark: boolean;
}

export const AccountSwitchDialog: React.FC<AccountSwitchDialogProps> = ({
  targetAccount,
  tier = null,
  savedRestartHosts,
  hosts,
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

  const [restartHosts, setRestartHosts] = useState<Record<RestartHost, boolean>>({
    ide: savedRestartHosts?.ide ?? false,
    app: savedRestartHosts?.app ?? false,
    extension: savedRestartHosts?.extension ?? false,
  });
  const [rememberChoice, setRememberChoice] = useState(savedRestartHosts != null);
  const [emailCopied, setEmailCopied] = useState(false);

  useEffect(() => {
    setRestartHosts({
      ide: savedRestartHosts?.ide ?? false,
      app: savedRestartHosts?.app ?? false,
      extension: savedRestartHosts?.extension ?? false,
    });
    setRememberChoice(savedRestartHosts != null);
  }, [targetAccount.id, savedRestartHosts]);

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
  const hasRestartSelection = runningHosts.some((host) => restartHosts[host.key]);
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
      actionsClassName="justify-between"
      contentClassName="flex flex-col gap-3.5"
      actions={
        <>
          <StudioCheckbox
            checked={rememberChoice}
            onCheckedChange={setRememberChoice}
            enabled={!isSwitching}
            label={t('accountsSwitchRememberChoice')}
          />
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
              disabled={isSwitching}
              onClick={() => onConfirm({
                applyToIde: ide?.is_installed === true || ide?.is_running === true,
                applyToAppCli: true,
                restartIde: restartHosts.ide && ide?.is_running === true,
                restartApp: restartHosts.app && app?.is_running === true,
                restartVsCode: restartHosts.extension && extension?.is_running === true,
                rememberChoice,
              })}
              className="flex h-9 items-center gap-1.5 rounded-lg px-4 text-[12px] font-semibold transition-colors active:scale-[0.98] disabled:cursor-not-allowed disabled:opacity-50"
              style={{ backgroundColor: 'var(--md-sys-color-primary)', color: 'var(--md-sys-color-on-primary)' }}
            >
              {isSwitching && <span className="h-3.5 w-3.5 animate-spin rounded-full border-2 border-current border-t-transparent" />}
              {isSwitching ? t('accountsSwitching') : hasRestartSelection ? t('accountsSwitchConfirmRestart') : t('accountsSwitchConfirm')}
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
          <span className="text-[12px] font-semibold" style={{ color: 'var(--md-sys-color-on-surface)' }}>{t('accountsSwitchRestartTitle')}</span>
          {runningHosts.length > 0 && (
            <span className="text-[12px]" style={{ color: 'var(--md-sys-color-on-surface-variant)' }}>{t('accountsSwitchSaveWork')}</span>
          )}
        </div>
        {runningHosts.map((host) => (
          <div
            key={host.key}
            className="rounded-[10px] border transition-colors"
            style={{
              borderColor: restartHosts[host.key] ? 'var(--md-sys-color-primary)' : 'var(--md-sys-color-outline-variant)',
              backgroundColor: restartHosts[host.key] ? 'color-mix(in srgb, var(--md-sys-color-primary) 6%, transparent)' : 'transparent',
            }}
          >
            <StudioCheckbox
              id={`switch-restart-${host.key}`}
              checked={restartHosts[host.key]}
              onCheckedChange={(checked) => setRestartHosts((previous) => ({ ...previous, [host.key]: checked }))}
              enabled={!isSwitching}
              className="flex w-full gap-3 px-3 py-3"
              label={<span className="text-[14px] font-medium">{host.title}</span>}
            />
          </div>
        ))}
        {cli?.is_running && (
          <div className="flex items-center justify-between gap-3 rounded-[10px] border px-3 py-3" style={{ borderColor: 'var(--md-sys-color-outline-variant)' }}>
            <span className="text-[14px] font-medium" style={{ color: 'var(--md-sys-color-on-surface)' }}>Antigravity CLI</span>
            <span className="text-[12px]" style={{ color: 'var(--md-sys-color-on-surface-variant)' }}>{t('accountsSwitchCliRestartManually')}</span>
          </div>
        )}
        {runningHosts.length === 0 && !cli?.is_running && (
          <p className="py-2 text-[12px]" style={{ color: 'var(--md-sys-color-on-surface-variant)' }}>{t('accountsSwitchNoRunningApps')}</p>
        )}
      </div>
    </StudioDialogScaffold>
  );
};
