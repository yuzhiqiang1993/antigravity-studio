import React, { useEffect, useState } from 'react';
import { UserCircle2, Copy, Check, KeyRound, RotateCw, Zap } from 'lucide-react';
import type { AccountInfo, AccountQuotaSnapshot, HostDetailedStatus, HostKey } from '../../../types';
import type { AccountSwitchRequest } from '../../../types/ipc';

import { StudioApi } from '../../../ipc/bindings';
import { notify } from '../../../stores/useNotificationStore';
import { StudioButton } from '../../../components/ui/StudioButton';
import { StudioTooltip } from '../../../components/ui/StudioTooltip';
import { StudioTierBadge } from '../../../components/ui/StudioTierBadge';
import { StudioCheckbox } from '../../../components/ui/StudioCheckbox';
import { type TranslationContext, useTranslation } from '../../../i18n';
import { COPY_FEEDBACK_MS, useCopyFeedback } from '../../../hooks/useCopyFeedback';
import { StudioDialogScaffold } from '../../../components/ui/StudioDialogScaffold';
import { maskEmail } from '../../../domain/quota/types';
import { HOST_DISPLAY_NAME, normalizeHostKey } from '../../../domain/topology/types';
import { resolveAccountTierBadge } from '../../../domain/quota/tierBadgeStyle';

const RESTART_HOSTS = [
  { key: 'ide', title: HOST_DISPLAY_NAME.ide },
  { key: 'app', title: HOST_DISPLAY_NAME.app },
  { key: 'extension', title: 'VS Code' },
] as const;

type RestartHostKey = (typeof RESTART_HOSTS)[number]['key'];
export type AccountSwitchConfirmPayload = Omit<AccountSwitchRequest, 'targetAccountId'>;

export function buildSwitchPlan(
  hosts: HostDetailedStatus[],
  selection: Record<RestartHostKey, boolean>,
) {
  const running = new Set<HostKey>();
  const stopped = new Set<HostKey>();
  for (const host of hosts) {
    const key = normalizeHostKey(host.type);
    if (key) (host.is_running === true ? running : stopped).add(key);
  }

  // 同一宿主的别名状态冲突时，不展示或提交未经确认的重启选项。
  const conflict = [...running].some((key) => stopped.has(key));
  const runningHosts = RESTART_HOSTS.filter(({ key }) => running.has(key) && !stopped.has(key));
  const restart = (key: RestartHostKey) => selection[key] && runningHosts.some((host) => host.key === key);
  const payload: AccountSwitchConfirmPayload = {
    applyToIde: true,
    applyToAppCli: true,
    restartIde: restart('ide'),
    restartApp: restart('app'),
    restartVsCode: restart('extension'),
  };
  return { runningHosts, cliRunning: running.has('cli'), conflict, payload };
}

interface AccountSwitchDialogProps {
  targetAccount: AccountInfo;
  snapshot?: AccountQuotaSnapshot;
  hosts: HostDetailedStatus[];
  onRefreshHosts: () => Promise<string | null>;
  isPrivacyMode: boolean;
  isSwitching: boolean;
  onConfirm: (payload: AccountSwitchConfirmPayload) => void;
  onReauth: () => void;
  onSynced: () => void;
  onDismiss: () => void;
  isDark: boolean;
}

export function AccountSwitchDialog(props: AccountSwitchDialogProps) {
  return props.targetAccount.needs_aicode_reauth
    ? <AccountAuthorizationDialog {...props} />
    : <SwitchConfirmation {...props} />;
}

function AccountAuthorizationDialog(props: AccountSwitchDialogProps) {
  const { t } = useTranslation();
  const [syncing, setSyncing] = useState(false);
  const [failed, setFailed] = useState(false);
  const sync = async () => {
    setSyncing(true);
    setFailed(false);
    try {
      await StudioApi.syncHostAuthorization(props.targetAccount.id);
    } catch {
      setFailed(true);
      setSyncing(false);
      return;
    }
    props.onDismiss();
    notify.success(t('accountsSyncHostAuthDone'));
    props.onSynced();
  };
  return (
    <StudioDialogScaffold
      title={t('accountsAICodeRequired')}
      icon={<KeyRound size={20} />}
      maxWidth={520}
      onDismiss={() => { if (!syncing) props.onDismiss(); }}
      disableBackdropClose={syncing}
      disableEscapeKey={syncing}
      contentClassName="flex flex-col gap-3.5"
      actionsClassName="justify-end gap-2.5"
      actions={
        <>
          <StudioButton variant="outlined" size="sm" loading={syncing} onClick={sync}>
            {t('accountsSyncHostAuth')}
          </StudioButton>
          <StudioButton size="sm" disabled={syncing} onClick={() => { props.onDismiss(); props.onReauth(); }}>
            {t('accountsAnomalyReauthAction')}
          </StudioButton>
        </>
      }
    >
      <SwitchTarget {...props} />
      <p className="text-[13px] leading-5 text-[var(--studio-text-secondary)]">{t('accountsAICodeHint')}</p>
      {failed && <p role="alert" className="text-[13px] leading-5 text-[var(--md-sys-color-error)]">{t('accountsSyncHostAuthFailed')}</p>}
    </StudioDialogScaffold>
  );
}

const SwitchConfirmation: React.FC<AccountSwitchDialogProps> = ({
  targetAccount,
  snapshot,
  hosts,
  onRefreshHosts,
  isPrivacyMode,
  isSwitching,
  onConfirm,
  onDismiss,
  isDark,
}) => {
  const { t } = useTranslation();
  const [isCheckingHosts, setIsCheckingHosts] = useState(true);
  const [hostCheckFailed, setHostCheckFailed] = useState(false);
  const [hostCheckAttempt, setHostCheckAttempt] = useState(0);
  const [restartSelection, setRestartSelection] = useState<Record<RestartHostKey, boolean>>({
    ide: false,
    app: false,
    extension: false,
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

  const plan = buildSwitchPlan(hostCheckFailed ? [] : hosts, restartSelection);
  const { payload } = plan;
  const hasSelectedRestart = payload.restartIde || payload.restartApp || payload.restartVsCode;
  const setRestartHostSelected = (key: RestartHostKey, next: boolean) => {
    if (isSwitching) return;
    setRestartSelection((prev) => ({ ...prev, [key]: next }));
  };
  const canConfirm = !isSwitching && !isCheckingHosts;
  const refreshHosts = () => {
    setIsCheckingHosts(true);
    setHostCheckAttempt((attempt) => attempt + 1);
  };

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
              onClick={() => onConfirm(payload)}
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
      <SwitchTarget {...{ targetAccount, snapshot, isDark, isPrivacyMode }} />
      <div
        className="flex items-start gap-2 rounded-[10px] border px-3 py-2.5 text-[12.5px] leading-5"
        style={{
          backgroundColor: `color-mix(in srgb, var(--md-sys-color-primary-container) ${isDark ? 45 : 70}%, transparent)`,
          borderColor: `color-mix(in srgb, var(--md-sys-color-primary) ${isDark ? 32 : 24}%, transparent)`,
          color: 'var(--md-sys-color-on-primary-container)',
        }}
      >
        <Zap size={15} aria-hidden="true" className="mt-0.5 shrink-0" />
        <span>{t('accountsSwitchHotReloadHint')}</span>
      </div>
      {renderHostRestartOptions(t, plan, {
        isCheckingHosts, hostCheckFailed: hostCheckFailed || plan.conflict, isSwitching,
        refreshHosts, restartSelection, setRestartHostSelected,
      })}
    </StudioDialogScaffold>
  );
};

function SwitchTarget({ targetAccount, snapshot, isDark, isPrivacyMode }:
  Pick<AccountSwitchDialogProps, 'targetAccount' | 'snapshot' | 'isDark' | 'isPrivacyMode'>) {
  const { t } = useTranslation();
  const { copiedKey, triggerCopy } = useCopyFeedback<'email'>(COPY_FEEDBACK_MS.extended);
  const email = targetAccount.profile?.email || '';
  const displayEmail = isPrivacyMode ? maskEmail(email) : email;
  const badge = snapshot
    ? resolveAccountTierBadge(snapshot, targetAccount.profile?.tier, isDark, targetAccount.ultra_tier)
    : null;
  return <div
    className="flex w-full items-center justify-between rounded-[10px] border px-3 py-2.5"
    style={{
      backgroundColor: `color-mix(in srgb, var(--md-sys-color-surface-variant) ${isDark ? 35 : 45}%, transparent)`,
      borderColor: `color-mix(in srgb, var(--md-sys-color-outline-variant) ${isDark ? 30 : 45}%, transparent)`,
    }}
  >
    <div className="flex min-w-0 flex-1 items-center gap-2.5">
      <span className="flex h-7.5 w-7.5 shrink-0 items-center justify-center rounded-full" style={{ backgroundColor: 'var(--md-sys-color-primary-container)' }}>
        <UserCircle2 size={18} style={{ color: 'var(--md-sys-color-on-primary-container)' }} />
      </span>
      <StudioTooltip text={t('accountsEmailTooltip', { email: displayEmail })}>
        <button
          type="button"
          onClick={() => void triggerCopy('email', email)}
          className="flex max-w-full items-center gap-1 rounded px-1 py-0.5 transition-colors hover:bg-black/5 dark:hover:bg-white/10"
        >
          <span className="truncate text-[14px] font-semibold" style={{ color: 'var(--md-sys-color-on-surface)' }}>{displayEmail}</span>
          {copiedKey === 'email' && <Check size={12} style={{ color: 'var(--studio-status-success)' }} />}
          <Copy size={12} style={{ color: 'var(--md-sys-color-on-surface-variant)' }} />
        </button>
      </StudioTooltip>
    </div>
    {badge && (
      <StudioTierBadge tier={badge.tier} label={t(badge.labelKey)} style={badge.style} size="md" />
    )}
  </div>;
}

function RestartOption({ host, checked, isSwitching, setRestartHostSelected }: {
  host: (typeof RESTART_HOSTS)[number];
  checked: boolean;
  isSwitching: boolean;
  setRestartHostSelected: (key: RestartHostKey, next: boolean) => void;
}) {
  const { t } = useTranslation();
  return (
    <li
      onClick={() => setRestartHostSelected(host.key, !checked)}
      className={`flex items-center justify-between gap-3 rounded-[10px] border px-3 py-2.5 transition-colors ${isSwitching
        ? 'cursor-not-allowed opacity-60'
        : 'cursor-pointer hover:bg-black/[0.02] dark:hover:bg-white/[0.04]'}`}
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
            color: checked ? 'var(--studio-text-accent)' : 'var(--studio-icon-muted)',
          }} />
        <span
          className="truncate text-[14px] font-medium"
          style={{
            color: checked ? 'var(--md-sys-color-on-surface)' : 'var(--studio-text-secondary)',
          }}
        >
          {host.title}
        </span>
      </div>
      <div className="flex shrink-0 items-center gap-2">
        <span
          className="text-[11px] font-medium"
          style={{
            color: checked ? 'var(--studio-text-accent)' : 'var(--studio-text-muted)',
          }}
        >
          {checked ? t('accountsSwitchWillRestart') : t('accountsSwitchSkipRestart')}
        </span>
        <StudioCheckbox
          checked={checked}
          disabled={isSwitching}
          size={18}
          onChange={(next) => setRestartHostSelected(host.key, next)} />
      </div>
    </li>
  );
}

function renderHostRestartOptions(
  t: TranslationContext['t'],
  { runningHosts, cliRunning, payload }: ReturnType<typeof buildSwitchPlan>,
  { isCheckingHosts, hostCheckFailed, isSwitching, refreshHosts, restartSelection, setRestartHostSelected }: {
    isCheckingHosts: boolean;
    hostCheckFailed: boolean;
    isSwitching: boolean;
    refreshHosts: () => void;
    restartSelection: Record<RestartHostKey, boolean>;
    setRestartHostSelected: (key: RestartHostKey, next: boolean) => void;
  },
) {
  const hasRunningClients = runningHosts.length > 0;
  return <div className="flex flex-col gap-2">
    <div className="flex items-center justify-between gap-3">
      <span className="text-[12px] font-semibold" style={{ color: 'var(--md-sys-color-on-surface)' }}>{t(!isCheckingHosts && !hostCheckFailed && hasRunningClients ? 'accountsSwitchRestartTitle' : 'accountsSwitchHostStatusTitle')}</span>
      <button
        type="button"
        disabled={isSwitching || isCheckingHosts}
        onClick={refreshHosts}
        className="rounded px-2 py-1 text-[12px] hover:bg-black/5 disabled:opacity-50 dark:hover:bg-white/10"
        style={{ color: 'var(--studio-text-accent)' }}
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
              {runningHosts.map((host) => (
                <RestartOption
                  key={host.key}
                  host={host}
                  checked={restartSelection[host.key]}
                  isSwitching={isSwitching}
                  setRestartHostSelected={setRestartHostSelected}
                />
              ))}
            </ul>
            {payload.restartVsCode && (
              <p className="text-[12px] leading-relaxed" style={{ color: 'var(--md-sys-color-on-surface-variant)' }}>{t('accountsSwitchVsCodeRestartNotice')}</p>
            )}
          </>
        ) : !hostCheckFailed && !cliRunning && (
          <p className="py-2 text-[12px]" style={{ color: 'var(--md-sys-color-on-surface-variant)' }}>{t('accountsSwitchNoRunningApps')}</p>
        )}
        {cliRunning && (
          <p role="status" className="rounded-[10px] border px-3 py-3 text-[12px] leading-relaxed" style={{ borderColor: 'var(--md-sys-color-outline-variant)', color: 'var(--md-sys-color-on-surface-variant)' }}>
            {t('accountsSwitchCliManualRestart')}
          </p>
        )}
      </>
    )}
  </div>;
}
