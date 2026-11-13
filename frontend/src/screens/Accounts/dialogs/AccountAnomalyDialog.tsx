import React, { useState, useRef, useEffect } from 'react';
import { Lightbulb, Copy, Check, Code, RefreshCw, TriangleAlert, CircleAlert } from 'lucide-react';
import { StudioDialogScaffold } from '../../../components/StudioDialogScaffold';
import { useTranslation } from '../../../i18n';
import { AccountAnomaly } from '../types';

/**
 * 账号异常详情与操作建议弹窗
 * （1:1 对齐 CMP `dialogs/AccountAnomalyDialog.kt`，maxWidth 540）
 *
 * 为用户提供可操作的诊断指引：
 * 1. 结构化建议与官方安全验证直达外链复制；
 * 2. 原始接口报错代码盒（独立滚动，一键复制完整报错文本用于技术支持）；
 * 3. 快捷刷新账号配额操作。
 */
export interface AccountAnomalyDialogProps {
  anomaly: AccountAnomaly;
  accountEmail: string;
  onDismiss: () => void;
  onRefresh?: (() => void) | null;
}

export const AccountAnomalyDialog: React.FC<AccountAnomalyDialogProps> = ({
  anomaly,
  accountEmail,
  onDismiss,
  onRefresh,
}) => {
  const { t } = useTranslation();
  const [errorCopied, setErrorCopied] = useState(false);
  const [urlCopied, setUrlCopied] = useState(false);
  const timersRef = useRef<Map<any, number>>(new Map());

  useEffect(() => {
    return () => {
      timersRef.current.forEach((t) => window.clearTimeout(t));
      timersRef.current.clear();
    };
  }, []);

  const isForbidden = anomaly.rawError.includes('403') || anomaly.title.includes('403');
  const headerIcon = isForbidden ? <TriangleAlert size={18} /> : <CircleAlert size={18} />;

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
      actions={
        <>
          {onRefresh && (
            <button
              type="button"
              onClick={() => {
                onRefresh();
                onDismiss();
              }}
              className="flex h-8 cursor-pointer items-center gap-1.5 rounded-md border px-3 text-[12px] font-medium transition-colors hover:bg-black/5 dark:hover:bg-white/10"
              style={{
                borderColor:
                  'color-mix(in srgb, var(--md-sys-color-outline-variant, #CBD5E1) 65%, transparent)',
                color: 'var(--md-sys-color-on-surface, #0F172A)',
              }}
            >
              <RefreshCw size={14} />
              {t('accountsAnomalyRefreshAccount')}
            </button>
          )}
          <button
            type="button"
            onClick={onDismiss}
            className="h-8 cursor-pointer rounded-md px-3.5 text-[12px] font-semibold transition-all active:scale-[0.98]"
            style={{
              backgroundColor: 'var(--md-sys-color-primary, #0284C7)',
              color: 'var(--md-sys-color-on-primary, #FFFFFF)',
            }}
          >
            {t('accountsAnomalyAcknowledge')}
          </button>
        </>
      }
    >
      <div className="flex w-full flex-col gap-3.5">
        {/* 1. 后续操作建议与验证链接卡片 */}
        <div
          className="flex w-full flex-col gap-2.5 rounded-[10px] border p-3"
          style={{
            backgroundColor:
              'color-mix(in srgb, var(--md-sys-color-primary-container, #E0F2FE) 32%, transparent)',
            borderColor:
              'color-mix(in srgb, var(--md-sys-color-primary, #0284C7) 35%, transparent)',
          }}
        >
          <div className="flex w-full items-start gap-2.5">
            <span
              className="flex h-6 w-6 shrink-0 items-center justify-center rounded-full"
              style={{
                backgroundColor:
                  'color-mix(in srgb, var(--md-sys-color-primary, #0284C7) 10%, transparent)',
              }}
            >
              <Lightbulb size={14} style={{ color: 'var(--md-sys-color-primary, #0284C7)' }} />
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
              className="flex w-full items-center gap-2 rounded-lg border py-1.5 pl-2.5 pr-1.5"
              style={{
                backgroundColor:
                  'color-mix(in srgb, var(--md-sys-color-surface, #FFFFFF) 85%, transparent)',
                borderColor:
                  'color-mix(in srgb, var(--md-sys-color-outline-variant, #CBD5E1) 50%, transparent)',
              }}
            >
              <span
                className="min-w-0 flex-1 truncate font-mono text-[10px] leading-4"
                style={{ color: 'var(--md-sys-color-primary, #0284C7)' }}
                title={anomaly.verificationUrl}
              >
                {anomaly.verificationUrl}
              </span>
              <button
                type="button"
                onClick={() => copyWithFeedback(anomaly.verificationUrl!, setUrlCopied)}
                className="flex shrink-0 cursor-pointer items-center gap-1 rounded-md px-2.5 py-1.5 text-[10px] font-semibold transition-all active:scale-[0.97]"
                style={{
                  backgroundColor: urlCopied
                    ? 'color-mix(in srgb, var(--studio-status-success-container, #DCFCE7) 50%, transparent)'
                    : 'var(--md-sys-color-primary, #0284C7)',
                  color: urlCopied
                    ? 'var(--studio-status-success, #047857)'
                    : 'var(--md-sys-color-on-primary, #FFFFFF)',
                }}
              >
                {urlCopied ? <Check size={14} /> : <Copy size={14} />}
                {urlCopied ? t('commonCopied') : t('accountsAnomalyCopyVerificationUrl')}
              </button>
            </div>
          )}
        </div>

        {/* 2. 接口原始报错框 */}
        <div
          className="flex w-full flex-col overflow-hidden rounded-[10px] border"
          style={{
            backgroundColor:
              'color-mix(in srgb, var(--md-sys-color-surface-variant, #F1F5F9) 45%, transparent)',
            borderColor:
              'color-mix(in srgb, var(--md-sys-color-outline-variant, #CBD5E1) 50%, transparent)',
          }}
        >
          <div
            className="flex w-full items-center justify-between px-3 py-1.5"
            style={{
              backgroundColor:
                'color-mix(in srgb, var(--md-sys-color-surface-variant, #F1F5F9) 65%, transparent)',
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
              backgroundColor:
                'color-mix(in srgb, var(--md-sys-color-outline-variant, #CBD5E1) 35%, transparent)',
            }}
          />

          <div className="w-full p-3">
            <pre
              className="m-0 max-h-[180px] min-h-[60px] w-full select-text overflow-auto whitespace-pre-wrap break-all font-mono text-[10px] leading-4"
              style={{ color: 'var(--md-sys-color-on-surface, #0F172A)' }}
            >
              {anomaly.rawError}
            </pre>
          </div>
        </div>
      </div>
    </StudioDialogScaffold>
  );
};
