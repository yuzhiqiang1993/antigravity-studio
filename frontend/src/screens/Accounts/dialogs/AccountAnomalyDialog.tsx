import React, { useState, useRef, useEffect } from 'react';
import {
  Lightbulb,
  Copy,
  Check,
  Code,
  RefreshCw,
  TriangleAlert,
  CircleAlert,
  Ban,
  LogIn,
  ShieldAlert,
  ExternalLink,
} from 'lucide-react';
import { StudioDialogScaffold } from '../../../components/StudioDialogScaffold';
import { TranslationParams, I18nKey, useTranslation } from '../../../i18n';
import { AccountAnomaly } from '../../../domain/quota/types';

/**
 * 账号异常详情与操作建议弹窗
 *
 * 为用户提供可操作的诊断指引：
 * 1. 结构化处理建议与官方申诉/安全验证外链（支持直达打开与复制）；
 * 2. 原始接口报错代码盒（独立滚动，一键复制完整报错文本用于排查）；
 * 3. 按异常类型匹配的主操作（去申诉 / 重新登录 / 刷新账号）。
 */
export interface AccountAnomalyDialogProps {
  anomaly: AccountAnomaly;
  accountEmail: string;
  onDismiss: () => void;
  onRefresh?: (() => void) | null;
  onReauth?: (() => void) | null;
  onOpenExternalUrl?: ((url: string) => void) | null;
}

export const AccountAnomalyDialog: React.FC<AccountAnomalyDialogProps> = ({
  anomaly,
  accountEmail,
  onDismiss,
  onRefresh,
  onReauth,
  onOpenExternalUrl,
}) => {
  const { t } = useTranslation();
  const [errorCopied, setErrorCopied] = useState(false);
  const [urlCopied, setUrlCopied] = useState(false);
  const timersRef = useRef<Map<any, number>>(new Map());

  useEffect(() => {
    return () => {
      timersRef.current.forEach((timer) => window.clearTimeout(timer));
      timersRef.current.clear();
    };
  }, []);

  const headerIcon =
    anomaly.kind === 'suspended' ? (
      <Ban size={18} />
    ) : anomaly.kind === 'expired' ? (
      <LogIn size={18} />
    ) : anomaly.kind === 'verification' ? (
      <ShieldAlert size={18} />
    ) : anomaly.kind === 'region' || anomaly.kind === 'no_license' ? (
      <TriangleAlert size={18} />
    ) : (
      <CircleAlert size={18} />
    );

  const copyWithFeedback = async (
    text: string,
    setter: React.Dispatch<React.SetStateAction<boolean>>
  ) => {
    try {
      await navigator.clipboard.writeText(text);
      setter(true);
      const existing = timersRef.current.get(setter);
      if (existing) window.clearTimeout(existing);
      const timer = window.setTimeout(() => {
        timersRef.current.delete(setter);
        setter(false);
      }, 2000);
      timersRef.current.set(setter, timer);
    } catch {
      // 剪贴板不可用时静默失败，用户仍可手动选中文本
    }
  };

  return (
    <StudioDialogScaffold
      title={anomaly.title}
      subtitle={accountEmail}
      icon={headerIcon}
      onDismiss={onDismiss}
      maxWidth={540}
      actions={renderAnomalyActions(t, anomaly, onDismiss, onRefresh, onReauth, onOpenExternalUrl)}
    >
      <div className="flex w-full flex-col gap-3.5">
        {/* 1. 后续操作建议与外链卡片 */}
        {renderVerificationLink(
          t,
          anomaly,
          copyWithFeedback,
          setUrlCopied,
          urlCopied,
          onOpenExternalUrl
        )}

        {/* 2. 接口原始报错框 */}
        {renderRawAnomaly(t, copyWithFeedback, anomaly, setErrorCopied, errorCopied)}
      </div>
    </StudioDialogScaffold>
  );
};

function renderAnomalyActions(
  t: (key: I18nKey, params?: TranslationParams) => string,
  anomaly: AccountAnomaly,
  onDismiss: () => void,
  onRefresh?: (() => void) | null,
  onReauth?: (() => void) | null,
  onOpenExternalUrl?: ((url: string) => void) | null
) {
  const secondaryButtonStyle = {
    borderColor: 'color-mix(in srgb, var(--md-sys-color-outline-variant, #CBD5E1) 65%, transparent)',
    color: 'var(--md-sys-color-on-surface, #0F172A)',
  };
  const primaryButtonStyle = {
    backgroundColor: 'var(--md-sys-color-primary, #0284C7)',
    color: 'var(--md-sys-color-on-primary, #FFFFFF)',
  };

  if (anomaly.kind === 'expired' && onReauth) {
    return (
      <>
        <button
          type="button"
          onClick={onDismiss}
          className="h-8 cursor-pointer rounded-md border px-3 text-[12px] font-medium transition-colors hover:bg-black/5 dark:hover:bg-white/10"
          style={secondaryButtonStyle}
        >
          {t('accountsAnomalyAcknowledge')}
        </button>
        <button
          type="button"
          onClick={() => {
            onDismiss();
            onReauth();
          }}
          className="flex h-8 cursor-pointer items-center gap-1.5 rounded-md px-3.5 text-[12px] font-semibold transition-all active:scale-[0.98]"
          style={primaryButtonStyle}
        >
          <LogIn size={14} />
          {t('accountsAnomalyReauthAction')}
        </button>
      </>
    );
  }

  if ((anomaly.kind === 'suspended' || anomaly.kind === 'region') && anomaly.verificationUrl && onOpenExternalUrl) {
    const primaryLabel =
      anomaly.kind === 'region' ? t('accountsAnomalyChangeRegionAction') : t('accountsAnomalyAppealAction');
    return (
      <>
        {anomaly.kind === 'region' && onRefresh && (
          <button
            type="button"
            onClick={() => {
              onRefresh();
              onDismiss();
            }}
            className="flex h-8 cursor-pointer items-center gap-1.5 rounded-md border px-3 text-[12px] font-medium transition-colors hover:bg-black/5 dark:hover:bg-white/10"
            style={secondaryButtonStyle}
          >
            <RefreshCw size={14} />
            {t('accountsAnomalyRefreshAccount')}
          </button>
        )}
        <button
          type="button"
          onClick={onDismiss}
          className="h-8 cursor-pointer rounded-md border px-3 text-[12px] font-medium transition-colors hover:bg-black/5 dark:hover:bg-white/10"
          style={secondaryButtonStyle}
        >
          {t('accountsAnomalyAcknowledge')}
        </button>
        <button
          type="button"
          onClick={() => onOpenExternalUrl(anomaly.verificationUrl!)}
          className="flex h-8 cursor-pointer items-center gap-1.5 rounded-md px-3.5 text-[12px] font-semibold transition-all active:scale-[0.98]"
          style={primaryButtonStyle}
        >
          <ExternalLink size={14} />
          {primaryLabel}
        </button>
      </>
    );
  }

  const showRefresh = onRefresh && anomaly.kind !== 'suspended' && anomaly.kind !== 'expired';
  return (
    <>
      {showRefresh && (
        <button
          type="button"
          onClick={() => {
            onRefresh();
            onDismiss();
          }}
          className="flex h-8 cursor-pointer items-center gap-1.5 rounded-md border px-3 text-[12px] font-medium transition-colors hover:bg-black/5 dark:hover:bg-white/10"
          style={secondaryButtonStyle}
        >
          <RefreshCw size={14} />
          {t('accountsAnomalyRefreshAccount')}
        </button>
      )}
      <button
        type="button"
        onClick={onDismiss}
        className="h-8 cursor-pointer rounded-md px-3.5 text-[12px] font-semibold transition-all active:scale-[0.98]"
        style={primaryButtonStyle}
      >
        {t('accountsAnomalyAcknowledge')}
      </button>
    </>
  );
}

function renderVerificationLink(
  t: (key: I18nKey, params?: TranslationParams) => string,
  anomaly: AccountAnomaly,
  copyWithFeedback: (text: string, setter: React.Dispatch<React.SetStateAction<boolean>>) => Promise<void>,
  setUrlCopied: React.Dispatch<React.SetStateAction<boolean>>,
  urlCopied: boolean,
  onOpenExternalUrl?: ((url: string) => void) | null
) {
  const isErrorTone =
    anomaly.kind === 'suspended' || anomaly.kind === 'region' || anomaly.kind === 'no_license';
  const cardBg = isErrorTone
    ? 'color-mix(in srgb, var(--studio-status-error-container, #FDECEC) 45%, transparent)'
    : 'color-mix(in srgb, var(--md-sys-color-primary-container, #E0F2FE) 32%, transparent)';
  const cardBorder = isErrorTone
    ? 'color-mix(in srgb, var(--studio-status-error, #B91C1C) 30%, transparent)'
    : 'color-mix(in srgb, var(--md-sys-color-primary, #0284C7) 35%, transparent)';
  const iconAccent = isErrorTone
    ? 'var(--studio-status-error, #B91C1C)'
    : 'var(--md-sys-color-primary, #0284C7)';
  const copyLabel =
    anomaly.kind === 'suspended'
      ? t('accountsAnomalyCopyAppealUrl')
      : t('accountsAnomalyCopyVerificationUrl');

  return <div
    className="flex w-full flex-col gap-2.5 rounded-[10px] border p-3"
    style={{
      backgroundColor: cardBg,
      borderColor: cardBorder,
    }}
  >
    <div className="flex w-full items-start gap-2.5">
      <span
        className="flex h-6 w-6 shrink-0 items-center justify-center rounded-full"
        style={{
          backgroundColor: `color-mix(in srgb, ${iconAccent} 12%, transparent)`,
        }}
      >
        <Lightbulb size={14} style={{ color: iconAccent }} />
      </span>
      <div className="flex min-w-0 flex-1 flex-col gap-1">
        <span
          className="text-[12px] font-bold"
          style={{ color: 'var(--md-sys-color-on-surface, #0F172A)' }}
        >
          {t('accountsAnomalySuggestionLabel')}
        </span>
        <span
          className="text-[12px] leading-[18px]"
          style={{ color: 'var(--md-sys-color-on-surface-variant, #475569)' }}
        >
          {anomaly.suggestion}
        </span>
      </div>
    </div>

    {anomaly.verificationUrl && anomaly.verificationUrl.trim() !== '' && (
      <div
        className="flex w-full items-center gap-1.5 rounded-lg border py-1.5 pl-2.5 pr-1.5"
        style={{
          backgroundColor: 'color-mix(in srgb, var(--md-sys-color-surface, #FFFFFF) 85%, transparent)',
          borderColor: 'color-mix(in srgb, var(--md-sys-color-outline-variant, #CBD5E1) 50%, transparent)',
        }}
      >
        <span
          className="min-w-0 flex-1 truncate font-mono text-[10px] leading-4"
          style={{ color: 'var(--studio-text-accent, #075985)' }}
          title={anomaly.verificationUrl}
        >
          {anomaly.verificationUrl}
        </span>
        {onOpenExternalUrl && (
          <button
            type="button"
            onClick={() => onOpenExternalUrl(anomaly.verificationUrl!)}
            className="flex shrink-0 cursor-pointer items-center gap-1 rounded-md border px-2 py-1.5 text-[10px] font-semibold transition-colors hover:bg-black/5 dark:hover:bg-white/10"
            style={{
              borderColor: 'color-mix(in srgb, var(--md-sys-color-outline-variant, #CBD5E1) 60%, transparent)',
              color: 'var(--md-sys-color-on-surface, #0F172A)',
            }}
          >
            <ExternalLink size={12} />
            {t('accountsAnomalyOpenUrl')}
          </button>
        )}
        <button
          type="button"
          onClick={() => copyWithFeedback(anomaly.verificationUrl!, setUrlCopied)}
          className="flex shrink-0 cursor-pointer items-center gap-1 rounded-md px-2.5 py-1.5 text-[10px] font-semibold transition-all active:scale-[0.97]"
          style={{
            backgroundColor: urlCopied
              ? 'var(--studio-badge-success-bg, rgba(16, 185, 129, 0.14))'
              : 'var(--md-sys-color-primary, #0284C7)',
            color: urlCopied
              ? 'var(--studio-badge-success-fg, #065F46)'
              : 'var(--md-sys-color-on-primary, #FFFFFF)',
          }}
        >
          {urlCopied ? <Check size={14} /> : <Copy size={14} />}
          {urlCopied ? t('commonCopied') : copyLabel}
        </button>
      </div>
    )}
  </div>;
}

function renderRawAnomaly(t: (key: I18nKey, params?: TranslationParams) => string, copyWithFeedback: (text: string, setter: React.Dispatch<React.SetStateAction<boolean>>) => Promise<void>, anomaly: AccountAnomaly, setErrorCopied: React.Dispatch<React.SetStateAction<boolean>>, errorCopied: boolean) {
  return <div
    className="flex w-full flex-col overflow-hidden rounded-[10px] border"
    style={{
      backgroundColor: 'color-mix(in srgb, var(--md-sys-color-surface-variant, #F1F5F9) 45%, transparent)',
      borderColor: 'color-mix(in srgb, var(--md-sys-color-outline-variant, #CBD5E1) 50%, transparent)',
    }}
  >
    <div
      className="flex w-full items-center justify-between px-3 py-1.5"
      style={{
        backgroundColor: 'color-mix(in srgb, var(--md-sys-color-surface-variant, #F1F5F9) 65%, transparent)',
      }}
    >
      <div className="flex items-center gap-1.5">
        <Code size={14} style={{ color: 'var(--md-sys-color-on-surface-variant, #475569)' }} />
        <span
          className="text-[12px] font-semibold"
          style={{ color: 'var(--md-sys-color-on-surface-variant, #475569)' }}
        >
          {t('accountsAnomalyRawErrorLabel')}
        </span>
      </div>

      <button
        type="button"
        onClick={() => copyWithFeedback(anomaly.rawError, setErrorCopied)}
        className="flex cursor-pointer items-center gap-1 rounded-md border px-2 py-1 text-[10px] font-medium transition-colors"
        style={{
          backgroundColor: errorCopied
            ? 'color-mix(in srgb, var(--studio-status-success-container, #DCFCE7) 50%, transparent)'
            : 'color-mix(in srgb, var(--md-sys-color-surface, #FFFFFF) 85%, transparent)',
          borderColor: errorCopied
            ? 'color-mix(in srgb, var(--studio-status-success, #047857) 50%, transparent)'
            : 'color-mix(in srgb, var(--md-sys-color-outline-variant, #CBD5E1) 45%, transparent)',
          color: errorCopied
            ? 'var(--studio-status-success, #047857)'
            : 'var(--md-sys-color-on-surface-variant, #475569)',
        }}
      >
        {errorCopied ? <Check size={12} /> : <Copy size={12} />}
        {errorCopied ? t('commonCopied') : t('accountsAnomalyCopyError')}
      </button>
    </div>

    <div
      className="h-px w-full"
      style={{
        backgroundColor: 'color-mix(in srgb, var(--md-sys-color-outline-variant, #CBD5E1) 35%, transparent)',
      }} />

    <div className="w-full p-3">
      <pre
        className="m-0 max-h-[180px] min-h-[60px] w-full select-text overflow-auto whitespace-pre-wrap break-all font-mono text-[10px] leading-4"
        style={{ color: 'var(--md-sys-color-on-surface, #0F172A)' }}
      >
        {anomaly.rawError}
      </pre>
    </div>
  </div>;
}
