import React from 'react';
import {
  Braces,
  Check,
  CircleAlert,
  Copy,
  ExternalLink,
  Send,
  ShieldAlert,
  TriangleAlert,
} from 'lucide-react';
import type { AccountAPIDebugAttempt } from '../../../types/ipc';
import { StudioButton } from '../../../components/StudioButton';
import { StudioSegmented } from '../../../components/StudioSegmented';
import { StudioTooltip } from '../../../components/StudioTooltip';
import { TranslationParams, I18nKey, useTranslation } from '../../../i18n';
import { DEBUG_DIVIDER_STYLE, DEBUG_PANEL_STYLE, StatusChip } from './DebugAttemptList';

export interface DebugResponseInspectorProps {
  attempt: AccountAPIDebugAttempt | undefined;
  isPreflight: boolean;
  banned: boolean;
  appealUrl: string | null;
  attemptError: string;
  detailTab: 'response' | 'request';
  formatted: boolean;
  isStructuredBody: boolean;
  detailBody: string;
  copiedBody: boolean;
  loading: boolean;
  onChangeDetailTab: (tab: 'response' | 'request') => void;
  onChangeFormatted: (formatted: boolean) => void;
  onCopyBody: () => void;
  onSend: () => void;
}

export const DebugResponseInspector: React.FC<DebugResponseInspectorProps> = ({
  attempt,
  isPreflight,
  banned,
  appealUrl,
  attemptError,
  detailTab,
  formatted,
  isStructuredBody,
  detailBody,
  copiedBody,
  loading,
  onChangeDetailTab,
  onChangeFormatted,
  onCopyBody,
  onSend,
}) => {
  const { t } = useTranslation();

  return (
    <section
      className="flex min-w-0 flex-1 flex-col overflow-hidden rounded-xl border"
      style={DEBUG_PANEL_STYLE}
      aria-label={t('accountsDebugApiResponse')}
    >
      {attempt ? (
        <>
          {renderResponseHeading(attempt, isPreflight, t)}

          {renderInspectorTabs(detailTab, onChangeDetailTab, t, isStructuredBody, formatted, onChangeFormatted, detailBody, onCopyBody, copiedBody)}

          {banned && (
            renderDiagnosticAlert(t, appealUrl)
          )}

          {attempt.truncated && (
            <p
              role="alert"
              className="flex shrink-0 items-start gap-1.5 border-b px-3 py-1.5 text-[10px] leading-4"
              style={{
                ...DEBUG_DIVIDER_STYLE,
                backgroundColor: 'color-mix(in srgb, var(--studio-status-warning-container, #FEF3C7) 40%, transparent)',
                color: 'var(--studio-status-on-warning-container, #78350F)',
              }}
            >
              <TriangleAlert size={12} className="mt-px shrink-0" />
              {t('accountsDebugApiTruncated')}
            </p>
          )}
          {attemptError && (
            <p
              role="alert"
              className="flex shrink-0 items-start gap-1.5 border-b px-3 py-1.5 text-[10px] leading-4"
              style={{
                ...DEBUG_DIVIDER_STYLE,
                backgroundColor: 'color-mix(in srgb, var(--studio-status-error-container, #FEE2E2) 35%, transparent)',
                color: 'var(--studio-status-on-error-container, #7F1D1D)',
              }}
            >
              <CircleAlert size={12} className="mt-px shrink-0" />
              {attemptError}
            </p>
          )}

          <pre
            tabIndex={0}
            aria-label={detailTab === 'response' ? t('accountsDebugApiResponse') : t('accountsDebugApiRequestTab')}
            className="studio-scroll-visible min-h-0 flex-1 overflow-auto overscroll-contain px-4 py-3 font-mono text-[12px] leading-5 whitespace-pre"
            style={{
              backgroundColor: 'var(--md-sys-color-inverse-surface, #0F172A)',
              color: 'var(--md-sys-color-inverse-on-surface, #F8FAFC)',
            }}
          >
            {detailBody || t('accountsDebugApiEmptyBody')}
          </pre>
        </>
      ) : (
        <div className="flex h-full flex-col items-center justify-center gap-2.5 px-6 text-center">
          <div
            className="flex h-11 w-11 items-center justify-center rounded-2xl"
            style={{ backgroundColor: 'color-mix(in srgb, var(--md-sys-color-primary, #0284C7) 10%, transparent)' }}
          >
            <Braces size={20} style={{ color: 'var(--md-sys-color-primary, #0284C7)' }} />
          </div>
          <p className="text-[13px] font-semibold" style={{ color: 'var(--studio-text-primary, #0F172A)' }}>
            {t('accountsDebugApiEmptyTitle')}
          </p>
          <p className="max-w-[320px] text-[11px] leading-5" style={{ color: 'var(--studio-text-tertiary, #475569)' }}>
            {t('accountsDebugApiIdle')}
          </p>
          <StudioButton size="sm" variant="tonal" loading={loading} icon={<Send size={13} />} onClick={onSend}>
            {t('accountsDebugApiSend')}
          </StudioButton>
        </div>
      )}
    </section>
  );
};

function renderResponseHeading(attempt: AccountAPIDebugAttempt, isPreflight: boolean, t: (key: I18nKey, params?: TranslationParams) => string) {
  return <div className="flex h-9 shrink-0 items-center gap-2 border-b px-3" style={DEBUG_DIVIDER_STYLE}>
    <span
      className="shrink-0 rounded px-1.5 py-0.5 font-mono text-[10px] font-semibold"
      style={{
        backgroundColor: 'var(--studio-badge-active-bg)',
        color: 'var(--studio-badge-active-fg)',
      }}
    >
      {attempt.method}
    </span>
    <span
      className="min-w-0 flex-1 truncate font-mono text-[11px]"
      style={{ color: 'var(--studio-text-secondary, #334155)' }}
      title={attempt.url}
    >
      {attempt.url}
    </span>
    {isPreflight && (
      <span
        className="shrink-0 rounded px-1 py-0.5 text-[9px] font-semibold leading-none"
        style={{
          backgroundColor: 'color-mix(in srgb, var(--md-sys-color-surface-variant, #F1F5F9) 85%, transparent)',
          color: 'var(--studio-text-tertiary, #475569)',
        }}
      >
        {t('accountsDebugApiPreflight')}
      </span>
    )}
    <span className="shrink-0">
      <StatusChip code={attempt.statusCode} />
    </span>
  </div>;
}

function renderInspectorTabs(detailTab: 'request' | 'response', onChangeDetailTab: (tab: "response" | "request") => void, t: (key: I18nKey, params?: TranslationParams) => string, isStructuredBody: boolean, formatted: boolean, onChangeFormatted: (formatted: boolean) => void, detailBody: string, onCopyBody: () => void, copiedBody: boolean) {
  return <div className="flex h-10 shrink-0 items-center gap-2 border-b px-2" style={DEBUG_DIVIDER_STYLE}>
    <StudioSegmented
      size="sm"
      value={detailTab}
      onChange={onChangeDetailTab}
      options={[
        { value: 'response', label: t('accountsDebugApiResponseTab') },
        { value: 'request', label: t('accountsDebugApiRequestTab') },
      ]} />
    <div className="ml-auto flex items-center gap-1.5">
      {isStructuredBody && (
        <StudioSegmented
          size="sm"
          value={formatted ? 'formatted' : 'raw'}
          onChange={(next) => onChangeFormatted(next === 'formatted')}
          options={[
            { value: 'formatted', label: t('accountsDebugApiFormatted') },
            { value: 'raw', label: t('accountsDebugApiRaw') },
          ]} />
      )}
      <StudioTooltip text={t(detailTab === 'response' ? 'accountsDebugApiCopyBody' : 'accountsDebugApiCopy')}>
        <button
          type="button"
          aria-label={t(detailTab === 'response' ? 'accountsDebugApiCopyBody' : 'accountsDebugApiCopy')}
          disabled={!detailBody}
          onClick={onCopyBody}
          className="flex h-7 cursor-pointer items-center gap-1 rounded-md px-2 text-[11px] font-medium transition-colors hover:bg-black/5 disabled:cursor-not-allowed disabled:opacity-40 dark:hover:bg-white/10"
          style={{
            color: copiedBody
              ? 'var(--studio-text-success, #064E3B)'
              : 'var(--studio-text-tertiary, #475569)',
          }}
        >
          {copiedBody ? <Check size={13} /> : <Copy size={13} />}
          {t(copiedBody ? 'accountsDebugApiCopied' : 'accountsDebugApiCopy')}
        </button>
      </StudioTooltip>
    </div>
  </div>;
}

function renderDiagnosticAlert(t: (key: I18nKey, params?: TranslationParams) => string, appealUrl: string | null) {
  return <div
    role="alert"
    className="flex shrink-0 flex-col gap-1.5 border-b p-3 text-[11px] leading-5"
    style={{
      ...DEBUG_DIVIDER_STYLE,
      backgroundColor: 'color-mix(in srgb, var(--studio-status-error-container, #FDECEC) 85%, transparent)',
      color: 'var(--studio-status-on-error-container, #7F1D1D)',
    }}
  >
    <div className="flex items-center gap-2 font-semibold">
      <ShieldAlert size={15} className="shrink-0" style={{ color: 'var(--studio-status-on-error-container, #7F1D1D)' }} />
      <span>{t('accountsDebugApiBannedTitle')}</span>
    </div>
    <p className="text-[11px] opacity-90">{t('accountsDebugApiBannedDesc')}</p>
    {appealUrl && (
      <div className="pt-1">
        <a
          href={appealUrl}
          target="_blank"
          rel="noreferrer noopener"
          className="inline-flex items-center gap-1.5 rounded-md px-2.5 py-1 text-[11px] font-medium transition-colors hover:brightness-110 active:brightness-95"
          style={{ backgroundColor: 'var(--studio-status-error, #B91C1C)', color: '#FFFFFF' }}
        >
          <span>{t('accountsDebugApiAppealAction')}</span>
          <ExternalLink size={12} />
        </a>
      </div>
    )}
  </div>;
}
