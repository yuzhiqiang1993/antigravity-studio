import React, { useEffect, useState } from 'react';
import { X, UserCircle2, Copy, Check } from 'lucide-react';
import type { AccountInfo, HostDetailedStatus } from '../../../types';
import { StudioTooltip } from '../../../components/StudioTooltip';
import { StudioCheckbox } from '../StudioForm';
import { useTranslation } from '../../../i18n';
import { StudioModalBackdrop } from '../../../components/StudioModalBackdrop';
import { maskEmail, type AccountTier } from '../types';

/** 默认切换目标（1:1 对齐 CMP `DefaultSwitchTarget`） */
export type DefaultSwitchTarget = 'ALL' | 'IDE_ONLY' | 'APP_CLI_ONLY' | 'REMEMBER_LAST';

function fromValue(value?: string | null): DefaultSwitchTarget {
  switch ((value || '').trim().toUpperCase()) {
    case 'IDE_ONLY':
      return 'IDE_ONLY';
    case 'APP_CLI_ONLY':
      return 'APP_CLI_ONLY';
    case 'REMEMBER_LAST':
      return 'REMEMBER_LAST';
    default:
      return 'ALL';
  }
}

function tierLabel(tier: AccountTier): string {
  switch (tier) {
    case 'ULTRA':
      return 'Ultra';
    case 'PRO':
      return 'Pro';
    case 'ENTERPRISE':
      return 'Enterprise';
    default:
      return 'Free';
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

/** 宿主应用选择交互卡片（1:1 对齐 CMP `HostOptionCard`） */
const HostOptionCard: React.FC<{
  title: string;
  statusText: string;
  statusColor: string;
  checked: boolean;
  enabled: boolean;
  onCheckedChange: (checked: boolean) => void;
  isDark: boolean;
}> = ({ title, statusText, statusColor, checked, enabled, onCheckedChange, isDark }) => {
  const cardBg = !enabled
    ? `color-mix(in srgb, var(--md-sys-color-surface-variant, #F1F5F9) 20%, transparent)`
    : checked
      ? `color-mix(in srgb, var(--md-sys-color-primary, #0284C7) ${isDark ? 12 : 6}%, transparent)`
      : `color-mix(in srgb, var(--md-sys-color-surface-variant, #F1F5F9) ${isDark ? 25 : 35}%, transparent)`;

  const borderColor = !enabled
    ? 'color-mix(in srgb, var(--md-sys-color-outline-variant, #CBD5E1) 20%, transparent)'
    : checked
      ? `color-mix(in srgb, var(--md-sys-color-primary, #0284C7) ${isDark ? 55 : 65}%, transparent)`
      : `color-mix(in srgb, var(--md-sys-color-outline-variant, #CBD5E1) ${isDark ? 30 : 45}%, transparent)`;

  return (
    <div
      role={enabled ? 'button' : undefined}
      onClick={() => {
        if (enabled) onCheckedChange(!checked);
      }}
      className={`flex w-full items-center justify-between rounded-[10px] border px-3 py-2.5 transition-colors ${
        enabled ? 'cursor-pointer' : 'cursor-not-allowed'
      }`}
      style={{ backgroundColor: cardBg, borderColor }}
    >
      <div className="flex min-w-0 flex-1 items-center gap-2.5">
        <StudioCheckbox
          checked={checked && enabled}
          onCheckedChange={onCheckedChange}
          enabled={enabled}
        />
        <div className="flex min-w-0 flex-col gap-0.5">
          <span
            className="truncate text-[14px] font-semibold"
            style={{
              color: enabled
                ? checked
                  ? 'var(--md-sys-color-primary, #0284C7)'
                  : 'var(--md-sys-color-on-surface, #0F172A)'
                : 'color-mix(in srgb, var(--md-sys-color-on-surface-variant, #475569) 55%, transparent)',
            }}
          >
            {title}
          </span>
          <div className="flex items-center gap-1.5">
            <span
              className="h-1.5 w-1.5 shrink-0 rounded-full"
              style={{ backgroundColor: statusColor }}
            />
            <span
              className="text-[12px]"
              style={{
                color: `color-mix(in srgb, var(--md-sys-color-on-surface-variant, #475569) ${
                  enabled ? 100 : 60
                }%, transparent)`,
              }}
            >
              {statusText}
            </span>
          </div>
        </div>
      </div>
    </div>
  );
};

/**
 * 账号切换与宿主确认弹窗
 * （1:1 对齐 CMP `dialogs/AccountSwitchDialog.kt`，maxWidth 500~560）
 *
 * 智能自适应：仅安装 IDE / 仅安装 App / 仅安装 CLI / 均未安装 等场景；
 * 支持开箱默认全勾选、弹窗即时「记住选择」与设置页持久化配置。
 */
export interface AccountSwitchDialogProps {
  targetAccount: AccountInfo;
  /** 目标账号的订阅层级（由配额快照解析）；为 null 时不显示徽章 */
  tier?: AccountTier | null;
  /** 当前配置（用于读取 defaultSwitchTarget / lastSwitchApplyTo*） */
  defaultSwitchTarget?: string | null;
  lastSwitchApplyToIde?: boolean | null;
  lastSwitchApplyToAppCli?: boolean | null;
  hosts: HostDetailedStatus[];
  isIdeActive: boolean;
  isPrivacyMode: boolean;
  isSwitching: boolean;
  onConfirm: (payload: {
    applyToIde: boolean;
    applyToAppCli: boolean;
    restartIde: boolean;
    restartApp: boolean;
    rememberChoice: boolean;
  }) => void;
  onDismiss: () => void;
  isDark: boolean;
}

export const AccountSwitchDialog: React.FC<AccountSwitchDialogProps> = ({
  targetAccount,
  tier = null,
  defaultSwitchTarget,
  lastSwitchApplyToIde,
  lastSwitchApplyToAppCli,
  hosts,
  isIdeActive,
  isPrivacyMode,
  isSwitching,
  onConfirm,
  onDismiss,
  isDark,
}) => {
  const { t } = useTranslation();

  const hostOf = (type: string) => hosts.find((h) => h.type === type);
  const ide = hostOf('ide');
  const app = hostOf('app');
  const cli = hostOf('cli');
  const extension = hostOf('extension');

  const isIdeInstalled = ide?.is_installed ?? false;
  const isAppInstalled = app?.is_installed ?? false;
  const isCliInstalled = cli?.is_installed ?? false;
  const isExtensionInstalled = extension?.is_installed ?? false;
  const isIdeRunning = ide?.is_running ?? false;
  const isAppRunning = app?.is_running ?? false;
  const isExtensionRunning = extension?.is_running ?? false;

  const defaultTarget = fromValue(defaultSwitchTarget);

  const initialApplyToIde = (() => {
    switch (defaultTarget) {
      case 'ALL':
      case 'IDE_ONLY':
        return isIdeInstalled;
      case 'APP_CLI_ONLY':
        return false;
      case 'REMEMBER_LAST':
        return (lastSwitchApplyToIde ?? true) && isIdeInstalled;
      default:
        return isIdeInstalled;
    }
  })();

  const initialApplyToAppCli = (() => {
    switch (defaultTarget) {
      case 'ALL':
        return true;
      case 'IDE_ONLY':
        return !isIdeInstalled;
      case 'APP_CLI_ONLY':
        return true;
      case 'REMEMBER_LAST':
        return lastSwitchApplyToAppCli ?? true;
      default:
        return true;
    }
  })();

  const [applyToIde, setApplyToIde] = useState(initialApplyToIde);
  const [applyToAppCli, setApplyToAppCli] = useState(initialApplyToAppCli);
  const [rememberChoice, setRememberChoice] = useState(defaultTarget === 'REMEMBER_LAST');
  const [emailCopied, setEmailCopied] = useState(false);

  useEffect(() => {
    setApplyToIde(initialApplyToIde);
    setApplyToAppCli(initialApplyToAppCli);
    setRememberChoice(defaultTarget === 'REMEMBER_LAST');
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [targetAccount.id]);

  const hasRunningTarget =
    (applyToIde && isIdeRunning) || (applyToAppCli && (isAppRunning || isExtensionRunning));
  const [autoRestartRunningHosts, setAutoRestartRunningHosts] = useState(true);

  useEffect(() => {
    setAutoRestartRunningHosts(true);
  }, [targetAccount.id, hasRunningTarget]);

  const displayEmail = isPrivacyMode ? maskEmail(targetAccount.profile?.email || '') : targetAccount.profile?.email || '';
  const tierStyle = tier ? tierBadgeStyle(tier, isDark) : null;

  // 共享卡片标题（根据安装组合自适应）
  const sharedCardTitle = (() => {
    if (isAppInstalled && isCliInstalled && isExtensionInstalled)
      return t('accountsSwitchTargetAllShared');
    if (isAppInstalled && isCliInstalled) return t('accountsSwitchTargetAppCli');
    if (isCliInstalled && isExtensionInstalled) return t('accountsSwitchSharedTitleCliExtension');
    if (isAppInstalled) return t('hostAppTitle');
    if (isCliInstalled) return t('accountsSwitchSharedTitleCli');
    if (isExtensionInstalled) return t('accountsSwitchSharedTitleExtension');
    return t('accountsSwitchSharedTitleSystem');
  })();

  const sharedCardStatusText = (() => {
    if (isAppRunning && isExtensionRunning) return t('accountsSwitchStatusAppAndExtensionRunning');
    if (isAppRunning) return t('accountsSwitchStatusAppRunning');
    if (isExtensionRunning) return t('accountsSwitchStatusExtensionRunning');
    if (isAppInstalled) return t('accountsSwitchStatusAppStopped');
    if (isCliInstalled) return t('accountsSwitchStatusCliOnly');
    return t('accountsSwitchStatusNone');
  })();

  const sharedCardStatusColor =
    isAppRunning || isExtensionRunning
      ? 'var(--studio-status-success, #047857)'
      : isAppInstalled || isCliInstalled || isExtensionInstalled
        ? 'color-mix(in srgb, var(--md-sys-color-on-surface-variant, #475569) 70%, transparent)'
        : 'color-mix(in srgb, var(--md-sys-color-on-surface-variant, #475569) 45%, transparent)';

  const canConfirm = (applyToIde || applyToAppCli) && !isSwitching;

  const confirmButtonText = isSwitching
    ? t('accountsSwitching')
    : hasRunningTarget && autoRestartRunningHosts
      ? t('accountsSwitchConfirmRestart')
      : t('accountsSwitchConfirm');

  const [visible, setVisible] = useState(false);
  useEffect(() => {
    const frame = requestAnimationFrame(() => setVisible(true));
    return () => cancelAnimationFrame(frame);
  }, []);

  useEffect(() => {
    const handleKeyDown = (e: KeyboardEvent) => {
      if (e.key === 'Escape' && !isSwitching) {
        e.preventDefault();
        onDismiss();
      }
    };
    window.addEventListener('keydown', handleKeyDown);
    return () => window.removeEventListener('keydown', handleKeyDown);
  }, [isSwitching, onDismiss]);

  return (
    <StudioModalBackdrop
      onDismiss={onDismiss}
      disableBackdropClose={isSwitching}
      disableEscapeKey={isSwitching}
    >
      <div
        className="flex max-h-[88vh] w-full flex-col overflow-hidden rounded-3xl border shadow-2xl outline-none transition-all duration-200 ease-out"
        style={{
          width: 'min(560px, 92vw)',
          minWidth: 500,
          backgroundColor: 'var(--md-sys-color-surface-container-high, #FFFFFF)',
          borderColor: 'var(--md-sys-color-outline-variant, #CBD5E1)',
          color: 'var(--studio-text-primary, #0F172A)',
          boxShadow:
            '0 25px 50px -12px rgba(0, 0, 0, 0.28), 0 0 0 1px color-mix(in srgb, var(--md-sys-color-outline-variant, #CBD5E1) 50%, transparent)',
          transform: visible ? 'scale(1)' : 'scale(0.96)',
          opacity: visible ? 1 : 0,
        }}
        role="dialog"
        aria-modal="true"
        aria-label={t('accountsSwitchDialogTitle')}
      >
        {/* 1. Header */}
        <div className="flex w-full items-center justify-between px-4.5 py-3.5">
          <div className="flex items-center gap-2.5">
            <span
              className="flex h-5.5 w-5.5 items-center justify-center"
              style={{ color: 'var(--md-sys-color-primary, #0284C7)' }}
            >
              <UserCircle2 size={22} />
            </span>
            <span
              className="text-[16px] font-bold"
              style={{ color: 'var(--md-sys-color-on-surface, #0F172A)' }}
            >
              {t('accountsSwitchDialogTitle')}
            </span>
          </div>
          <button
            type="button"
            disabled={isSwitching}
            onClick={onDismiss}
            className={`flex h-6.5 w-6.5 items-center justify-center rounded-full transition-colors ${
              isSwitching ? 'cursor-not-allowed opacity-50' : 'cursor-pointer hover:bg-black/5 dark:hover:bg-white/10'
            }`}
            aria-label={t('commonClose')}
          >
            <X size={16} style={{ color: 'var(--md-sys-color-on-surface-variant, #475569)' }} />
          </button>
        </div>

        <div
          className="h-px w-full"
          style={{
            backgroundColor:
              'color-mix(in srgb, var(--md-sys-color-outline-variant, #CBD5E1) 35%, transparent)',
          }}
        />

        {/* 2. 内容区 */}
        <div className="flex w-full flex-1 flex-col gap-3.5 overflow-y-auto px-4.5 py-3.5">
          {/* 目标账号信息卡片 */}
          <div
            className="flex w-full items-center justify-between rounded-[10px] border px-3 py-2.5"
            style={{
              backgroundColor: `color-mix(in srgb, var(--md-sys-color-surface-variant, #F1F5F9) ${
                isDark ? 35 : 45
              }%, transparent)`,
              borderColor: `color-mix(in srgb, var(--md-sys-color-outline-variant, #CBD5E1) ${
                isDark ? 30 : 45
              }%, transparent)`,
            }}
          >
            <div className="flex min-w-0 flex-1 items-center gap-2.5">
              <span
                className="flex h-7.5 w-7.5 shrink-0 items-center justify-center rounded-full"
                style={{
                  backgroundColor: 'var(--md-sys-color-primary-container, #E0F2FE)',
                }}
              >
                <UserCircle2 size={18} style={{ color: 'var(--md-sys-color-primary, #0284C7)' }} />
              </span>
              <StudioTooltip text={t('accountsEmailTooltip', { email: targetAccount.profile?.email || '' })}>
                <button
                  type="button"
                  onClick={async () => {
                    try {
                      await navigator.clipboard.writeText(targetAccount.profile?.email || '');
                      setEmailCopied(true);
                      window.setTimeout(() => setEmailCopied(false), 2000);
                    } catch {
                      // 忽略剪贴板不可用
                    }
                  }}
                  className="flex max-w-full cursor-pointer items-center gap-1 rounded px-1 py-0.5 transition-colors hover:bg-black/5 dark:hover:bg-white/10"
                >
                  <span
                    className="truncate text-[14px] font-semibold"
                    style={{ color: 'var(--md-sys-color-on-surface, #0F172A)' }}
                  >
                    {displayEmail}
                  </span>
                  {emailCopied && (
                    <Check size={12} style={{ color: 'var(--studio-status-success, #047857)' }} />
                  )}
                  <Copy
                    size={12}
                    style={{ color: 'color-mix(in srgb, var(--md-sys-color-on-surface-variant, #475569) 60%, transparent)' }}
                  />
                </button>
              </StudioTooltip>
            </div>

            {tier !== null && tier !== undefined && tierStyle && (
              <span
                className="shrink-0 rounded border px-1.5 py-0.5 text-[11px] font-bold"
                style={{
                  backgroundColor: tierStyle.bg,
                  color: tierStyle.text,
                  borderColor: tierStyle.border,
                }}
              >
                {tierLabel(tier)}
              </span>
            )}
          </div>

          {/* 选择目标应用 */}
          <div className="flex flex-col gap-2">
            <span
              className="text-[12px] font-semibold"
              style={{ color: 'var(--md-sys-color-on-surface, #0F172A)' }}
            >
              {t('accountsSwitchSelectTargetTitle')}
            </span>

            {/* 1. IDE 选项 */}
            <HostOptionCard
              title={t('accountsSwitchTargetIde')}
              statusText={
                !isIdeInstalled
                  ? t('accountsSwitchStatusIdeNotInstalled')
                  : isIdeRunning
                    ? t('accountsSwitchStatusIdeRunning')
                    : t('accountsSwitchStatusIdeStopped')
              }
              statusColor={
                !isIdeInstalled
                  ? 'color-mix(in srgb, var(--md-sys-color-on-surface-variant, #475569) 45%, transparent)'
                  : isIdeRunning
                    ? 'var(--studio-status-success, #047857)'
                    : 'color-mix(in srgb, var(--md-sys-color-on-surface-variant, #475569) 70%, transparent)'
              }
              checked={applyToIde && isIdeInstalled}
              enabled={isIdeInstalled && !isSwitching}
              onCheckedChange={setApplyToIde}
              isDark={isDark}
            />

            {/* 2. App & CLI / 扩展共享凭据选项 */}
            <HostOptionCard
              title={sharedCardTitle}
              statusText={sharedCardStatusText}
              statusColor={sharedCardStatusColor}
              checked={applyToAppCli}
              enabled={!isSwitching}
              onCheckedChange={setApplyToAppCli}
              isDark={isDark}
            />

            {/* 3. 运行中宿主的自动重启选项 */}
            {hasRunningTarget && (
              <div
                className="flex w-full cursor-pointer items-center gap-2.5 rounded-lg border px-3 py-2.5"
                style={{
                  backgroundColor: `color-mix(in srgb, var(--md-sys-color-primary, #0284C7) ${
                    isDark ? 12 : 8
                  }%, transparent)`,
                  borderColor: `color-mix(in srgb, var(--md-sys-color-primary, #0284C7) ${
                    isDark ? 35 : 25
                  }%, transparent)`,
                }}
                onClick={() => {
                  if (!isSwitching) setAutoRestartRunningHosts((v) => !v);
                }}
              >
                <StudioCheckbox
                  checked={autoRestartRunningHosts}
                  onCheckedChange={setAutoRestartRunningHosts}
                  enabled={!isSwitching}
                />
                <div className="flex min-w-0 flex-1 flex-col">
                  <span
                    className="text-[12px] font-semibold"
                    style={{ color: 'var(--md-sys-color-on-surface, #0F172A)' }}
                  >
                    {t('accountsSwitchAutoRestartTitle')}
                  </span>
                  <span
                    className="text-[10px]"
                    style={{ color: 'var(--md-sys-color-on-surface-variant, #475569)' }}
                  >
                    {t('accountsSwitchAutoRestartSubtitle')}
                  </span>
                </div>
              </div>
            )}
          </div>
        </div>

        <div
          className="h-px w-full"
          style={{
            backgroundColor:
              'color-mix(in srgb, var(--md-sys-color-outline-variant, #CBD5E1) 35%, transparent)',
          }}
        />

        {/* 3. 底部操作栏 */}
        <div className="flex w-full items-center justify-between px-4.5 py-3">
          <button
            type="button"
            disabled={isSwitching}
            onClick={() => setRememberChoice((v) => !v)}
            className={`flex min-w-0 items-center gap-1.5 rounded-md px-0.5 py-0.5 transition-colors ${
              isSwitching ? 'cursor-not-allowed' : 'cursor-pointer'
            }`}
          >
            <StudioCheckbox
              checked={rememberChoice}
              onCheckedChange={setRememberChoice}
              enabled={!isSwitching}
            />
            <span
              className="truncate text-[12px] font-medium"
              style={{ color: 'var(--md-sys-color-on-surface, #0F172A)' }}
            >
              {t('accountsSwitchRememberChoice')}
            </span>
          </button>

          <div className="flex shrink-0 items-center gap-2.5">
            <button
              type="button"
              disabled={isSwitching}
              onClick={onDismiss}
              className={`h-9 rounded-lg border px-3.5 text-[12px] font-semibold transition-colors ${
                isSwitching ? 'cursor-not-allowed opacity-50' : 'cursor-pointer hover:bg-black/5 dark:hover:bg-white/10'
              }`}
              style={{
                borderColor:
                  'color-mix(in srgb, var(--md-sys-color-outline-variant, #CBD5E1) 65%, transparent)',
                color: 'var(--md-sys-color-on-surface, #0F172A)',
              }}
            >
              {t('commonCancel')}
            </button>

            <button
              type="button"
              disabled={!canConfirm}
              onClick={() => {
                const shouldRestartIde = applyToIde && isIdeRunning && autoRestartRunningHosts;
                const shouldRestartApp =
                  applyToAppCli && (isAppRunning || isExtensionRunning) && autoRestartRunningHosts;
                onConfirm({
                  applyToIde,
                  applyToAppCli,
                  restartIde: shouldRestartIde,
                  restartApp: shouldRestartApp,
                  rememberChoice,
                });
              }}
              className={`flex h-9 items-center gap-1.5 rounded-lg px-4 text-[12px] font-semibold transition-all ${
                canConfirm ? 'cursor-pointer active:scale-[0.98]' : 'cursor-not-allowed'
              }`}
              style={{
                backgroundColor: isSwitching
                  ? 'var(--md-sys-color-primary, #0284C7)'
                  : canConfirm
                    ? 'var(--md-sys-color-primary, #0284C7)'
                    : 'var(--md-sys-color-surface-variant, #F1F5F9)',
                color: isSwitching
                  ? 'var(--md-sys-color-on-primary, #FFFFFF)'
                  : canConfirm
                    ? 'var(--md-sys-color-on-primary, #FFFFFF)'
                    : 'color-mix(in srgb, var(--md-sys-color-on-surface-variant, #475569) 38%, transparent)',
              }}
            >
              {isSwitching && (
                <span
                  className="h-3.5 w-3.5 shrink-0 animate-spin rounded-full border-2 border-t-transparent"
                  style={{ borderColor: 'var(--md-sys-color-on-primary, #FFFFFF)' }}
                />
              )}
              {confirmButtonText}
            </button>
          </div>
        </div>
      </div>
    </StudioModalBackdrop>
  );
};
