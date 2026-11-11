import React, { useEffect, useMemo, useRef, useState } from 'react';
import {
  Braces,
  Check,
  CircleAlert,
  Copy,
  ExternalLink,
  Info,
  Loader2,
  Send,
  ShieldAlert,
  ShieldCheck,
  TriangleAlert,
} from 'lucide-react';
import type { AccountAPIDebugAttempt, AccountAPIDebugResult } from '../../../mygo';
import type { AccountDebugEndpoint } from '../../../ipc/bindings';
import { StudioApi } from '../../../ipc/bindings';
import { StudioDialogScaffold } from '../../../components/StudioDialogScaffold';
import { StudioButton } from '../../../components/StudioButton';
import { StudioSegmented } from '../../../components/StudioSegmented';
import { StudioTooltip } from '../../../components/StudioTooltip';
import { useTranslation } from '../../../i18n';
import { copyTextToClipboard } from '../../../utils/clipboard';
import { useAccountStore } from '../../../stores/useAccountStore';
import { useModelStore } from '../../../stores/useModelStore';
import { extractVerificationUrl } from '../types';

const endpoints: AccountDebugEndpoint[] = [
  'loadCodeAssist',
  'retrieveUserQuotaSummary',
  'fetchAvailableModels',
  'streamGenerateContent',
];

const endpointLabelKeys = {
  loadCodeAssist: 'accountsDebugApiEndpointLoadCodeAssist',
  retrieveUserQuotaSummary: 'accountsDebugApiEndpointRetrieveUserQuotaSummary',
  fetchAvailableModels: 'accountsDebugApiEndpointFetchAvailableModels',
  streamGenerateContent: 'accountsDebugApiEndpointStreamGenerateContent',
} as const;

const endpointHintKeys = {
  loadCodeAssist: 'accountsDebugApiHintLoadCodeAssist',
  retrieveUserQuotaSummary: 'accountsDebugApiHintRetrieveUserQuotaSummary',
  fetchAvailableModels: 'accountsDebugApiHintFetchAvailableModels',
  streamGenerateContent: 'accountsDebugApiHintStreamGenerateContent',
} as const;

const BANNED_PATTERNS = /\b(?:tos_violation|terms of service|service has been disabled|project_suspended|consumer_suspended|service_disabled|billing_disabled|account has been suspended|violation of terms)\b/i;

function isBannedAttempt(attempt?: AccountAPIDebugAttempt): boolean {
  if (!attempt) return false;
  const isErrStatus = attempt.statusCode === 403 || attempt.statusCode === 400;
  return isErrStatus && (BANNED_PATTERNS.test(attempt.body) || BANNED_PATTERNS.test(attempt.error));
}

function formatBody(body: string): string {
  try {
    return JSON.stringify(JSON.parse(body), null, 2);
  } catch {
    return body;
  }
}

type StatusTone = 'success' | 'warning' | 'error' | 'neutral';

function statusTone(code: number): StatusTone {
  if (!code) return 'neutral';
  if (code < 300) return 'success';
  if (code < 400 || code === 401 || code === 429) return 'warning';
  return 'error';
}

const toneStyle: Record<StatusTone, React.CSSProperties> = {
  success: {
    backgroundColor: 'color-mix(in srgb, var(--studio-status-success-container, #DCFCE7) 70%, transparent)',
    color: 'var(--studio-status-on-success-container, #064E3B)',
  },
  warning: {
    backgroundColor: 'color-mix(in srgb, var(--studio-status-warning-container, #FEF3C7) 70%, transparent)',
    color: 'var(--studio-status-on-warning-container, #78350F)',
  },
  error: {
    backgroundColor: 'color-mix(in srgb, var(--studio-status-error-container, #FEE2E2) 70%, transparent)',
    color: 'var(--studio-status-on-error-container, #7F1D1D)',
  },
  neutral: {
    backgroundColor: 'color-mix(in srgb, var(--md-sys-color-surface-variant, #F1F5F9) 75%, transparent)',
    color: 'var(--studio-text-secondary, #334155)',
  },
};

const StatusChip: React.FC<{ code: number }> = ({ code }) => {
  const { t } = useTranslation();
  return (
    <span
      className="inline-flex h-4.5 shrink-0 items-center rounded-full px-1.5 font-mono text-[10px] font-semibold leading-none"
      style={toneStyle[statusTone(code)]}
    >
      {code ? `HTTP ${code}` : t('accountsDebugApiNoHttp')}
    </span>
  );
};

const panelStyle: React.CSSProperties = {
  backgroundColor: 'var(--md-sys-color-surface-container-low, #F8FAFC)',
  borderColor: 'var(--md-sys-color-outline-variant, #CBD5E1)',
};

const dividerStyle: React.CSSProperties = {
  borderColor: 'var(--md-sys-color-outline-variant, #CBD5E1)',
};

export interface AccountAPIDebugDialogProps {
  accountId: string;
  accountEmail: string;
  onDismiss: () => void;
}

/**
 * 开发者模式单账号接口调试台。
 *
 * 交互设计：
 * 1. 顶部选择白名单接口，手动发送（⌘/Ctrl + Enter），打开弹窗不联网；
 * 2. 左侧按顺序列出全部请求（前置查询、401、续期重试），右侧切换响应或完整请求；
 * 3. 保留原始状态码、耗时、请求凭据、非 JSON 正文与截断提示；
 * 4. 关闭弹窗后递增请求序号，丢弃迟到响应与剪贴板反馈，避免串线。
 */
export const AccountAPIDebugDialog: React.FC<AccountAPIDebugDialogProps> = ({
  accountId,
  accountEmail,
  onDismiss,
}) => {
  const { t, language } = useTranslation();
  const [endpoint, setEndpoint] = useState<AccountDebugEndpoint>('loadCodeAssist');
  const quotaSnapshot = useAccountStore((state) => state.quotas[accountId]);
  const officialCatalog = useModelStore((state) => state.officialCatalog);
  const availableModels = useMemo(() => {
    const list = quotaSnapshot?.models || [];
    let valid = list
      .filter((m) => !m.disabled && m.id?.trim())
      .map((m) => ({ id: m.id, displayName: m.displayName || m.id }));
    if (valid.length === 0 && officialCatalog?.models) {
      valid = officialCatalog.models
        .filter((m) => !m.is_deprecated && m.catalog_model_id?.trim())
        .map((m) => ({ id: m.catalog_model_id, displayName: m.display_name || m.catalog_model_id }));
    }
    return [...valid].sort((a, b) => {
      const score = (id: string) => {
        const lower = id.toLowerCase();
        let s = 0;
        if (lower.includes('flash')) s += 1000;
        else if (lower.includes('pro')) s += 500;
        // 排除大参数标（如 120b）、长日期与纯占位符
        const clean = lower.replace(/\b\d+b\b/gi, '').replace(/\b20\d{6}\b/g, '');
        const match = clean.match(/(\d+)(?:[._-](\d+))?/);
        if (match) {
          const major = parseInt(match[1], 10) || 0;
          const minor = parseInt(match[2] || '0', 10) || 0;
          if (major < 20) {
            s += major * 100 + minor * 10;
          }
        }
        return s;
      };
      return score(b.id) - score(a.id);
    });
  }, [quotaSnapshot, officialCatalog]);

  const [selectedModel, setSelectedModel] = useState<string>('');

  useEffect(() => {
    if (availableModels.length > 0 && !selectedModel) {
      setSelectedModel(availableModels[0].id);
    }
  }, [availableModels, selectedModel]);

  const [result, setResult] = useState<AccountAPIDebugResult | null>(null);
  const [failure, setFailure] = useState('');
  const [loading, setLoading] = useState(false);
  const [attemptIndex, setAttemptIndex] = useState(0);
  const [detailTab, setDetailTab] = useState<'response' | 'request'>('response');
  const [formatted, setFormatted] = useState(true);
  const [copied, setCopied] = useState<'body' | 'trace' | null>(null);
  const requestSequence = useRef(0);
  const busy = useRef(false);
  const contentRef = useRef<HTMLDivElement>(null);
  const copyTimer = useRef<ReturnType<typeof setTimeout> | null>(null);
  const selectedModelRef = useRef(selectedModel);
  selectedModelRef.current = selectedModel;

  useEffect(() => {
    const previousFocus = document.activeElement;
    const dialog = contentRef.current?.closest<HTMLElement>('[role="dialog"]');
    const trapFocus = (event: KeyboardEvent) => {
      if (event.key !== 'Tab' || !dialog) return;
      const elements = Array.from(dialog.querySelectorAll<HTMLElement>(
        'button:not(:disabled), select:not(:disabled), input:not(:disabled), [tabindex="0"]',
      ));
      const first = elements[0];
      const last = elements[elements.length - 1];
      if (event.shiftKey && (document.activeElement === first || document.activeElement === dialog)) {
        event.preventDefault();
        last?.focus();
      } else if (!event.shiftKey && document.activeElement === last) {
        event.preventDefault();
        first?.focus();
      }
    };
    dialog?.addEventListener('keydown', trapFocus);
    return () => {
      // IPC 请求无法中途取消：关闭弹窗时递增序号，丢弃迟到响应。
      requestSequence.current += 1;
      if (copyTimer.current) clearTimeout(copyTimer.current);
      dialog?.removeEventListener('keydown', trapFocus);
      if (previousFocus instanceof HTMLElement && previousFocus.isConnected) previousFocus.focus();
    };
  }, []);

  const attempt: AccountAPIDebugAttempt | undefined = result?.attempts[attemptIndex];
  const banned = isBannedAttempt(attempt);
  const appealUrl = banned && attempt ? extractVerificationUrl(attempt.body) : null;
  const requestDetail = attempt
    ? `${t('accountsDebugApiRequestHeaders')}\n${attempt.requestHeaders}\n\n${t('accountsDebugApiRequest')}\n${attempt.requestBody}`
    : '';
  const rawDetailBody = detailTab === 'response' ? (attempt?.body ?? '') : requestDetail;
  const prettyDetailBody = useMemo(() => formatBody(rawDetailBody), [rawDetailBody]);
  const isStructuredBody = detailTab === 'response' && rawDetailBody.trim() !== '' && prettyDetailBody !== rawDetailBody;
  const detailBody = formatted && isStructuredBody ? prettyDetailBody : rawDetailBody;
  const error = failure || result?.error || '';
  const canCopy = !!result && !loading;

  const sendRequest = async () => {
    if (busy.current) return;
    busy.current = true;
    const sequence = ++requestSequence.current;
    setLoading(true);
    setFailure('');
    setCopied(null);
    try {
      const targetModel = endpoint === 'streamGenerateContent' ? selectedModelRef.current : '';
      const next = targetModel
        ? await StudioApi.debugAccountAPI(accountId, endpoint, targetModel)
        : await StudioApi.debugAccountAPI(accountId, endpoint);
      if (sequence !== requestSequence.current) return;
      if (next.accountId !== accountId || next.endpoint !== endpoint) {
        setFailure(t('accountsDebugApiAccountMismatch'));
        return;
      }
      setResult(next);
      setAttemptIndex(Math.max(0, next.attempts.length - 1));
    } catch {
      // 不展示也不记录底层异常，避免把可能含凭据的传输错误带到界面。
      if (sequence === requestSequence.current) setFailure(t('accountsDebugApiFailed'));
    } finally {
      if (sequence === requestSequence.current) {
        busy.current = false;
        setLoading(false);
      }
    }
  };

  // 快捷键：⌘/Ctrl + Enter 直接发送，避免频繁移动鼠标。
  useEffect(() => {
    const onKeyDown = (event: KeyboardEvent) => {
      if ((event.metaKey || event.ctrlKey) && event.key === 'Enter') {
        event.preventDefault();
        void sendRequest();
      }
    };
    window.addEventListener('keydown', onKeyDown);
    return () => window.removeEventListener('keydown', onKeyDown);
    // sendRequest 只依赖固定账号与当前接口。
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [endpoint]);

  const copyResult = async (kind: 'body' | 'trace') => {
    if (!result) return;
    const sequence = requestSequence.current;
    const text = kind === 'trace' ? JSON.stringify(result, null, 2) : detailBody;
    if (await copyTextToClipboard(text)) {
      if (sequence !== requestSequence.current) return;
      setCopied(kind);
      if (copyTimer.current) clearTimeout(copyTimer.current);
      copyTimer.current = setTimeout(() => setCopied(null), 1800);
    }
  };

  const changeEndpoint = (next: AccountDebugEndpoint) => {
    if (loading || next === endpoint) return;
    requestSequence.current += 1;
    setEndpoint(next);
    setResult(null);
    setFailure('');
    setCopied(null);
    setAttemptIndex(0);
    setDetailTab('response');
  };

  const isPreflight = attempt ? attempt.endpoint !== result?.endpoint : false;
  const attemptError = attempt && attempt.error && !attempt.error.startsWith('HTTP ') ? attempt.error : '';

  return (
    <StudioDialogScaffold
      title={t('accountsDebugApiTitle')}
      subtitle={accountEmail}
      icon={<Braces size={18} />}
      maxWidth={1040}
      contentClassName="flex min-h-0 flex-col"
      onDismiss={onDismiss}
      actions={
        <>
          <StudioButton
            variant="outlined"
            size="sm"
            icon={copied === 'trace' ? <Check size={14} /> : <Copy size={14} />}
            disabled={!canCopy}
            onClick={() => void copyResult('trace')}
          >
            {t(copied === 'trace' ? 'accountsDebugApiCopied' : 'accountsDebugApiCopyTrace')}
          </StudioButton>
          <StudioButton variant="tonal" size="sm" onClick={onDismiss}>
            {t('commonClose')}
          </StudioButton>
        </>
      }
    >
      <div ref={contentRef} className="flex min-h-0 flex-col gap-3 pb-1 select-text" aria-busy={loading}>
        {/* 1. 工具栏：接口切换 + 发送 */}
        <div className="flex flex-wrap items-center gap-2">
          <div
            role="group"
            aria-label={t('accountsDebugApiEndpoint')}
            className={`min-w-0 transition-opacity ${loading ? 'pointer-events-none opacity-60' : ''}`}
          >
            <StudioSegmented
              size="sm"
              value={endpoint}
              onChange={changeEndpoint}
              options={endpoints.map((name) => ({
                value: name,
                label: t(endpointLabelKeys[name]),
              }))}
            />
          </div>
          {endpoint === 'streamGenerateContent' && (
            <div className={`flex items-center gap-1.5 transition-opacity ${loading ? 'pointer-events-none opacity-60' : ''}`}>
              <span className="text-[11px] font-medium" style={{ color: 'var(--studio-text-secondary, #334155)' }}>
                {t('accountsDebugApiModelSelect')}:
              </span>
              <select
                aria-label={t('accountsDebugApiModelSelect')}
                value={selectedModel}
                onChange={(e) => setSelectedModel(e.target.value)}
                disabled={loading}
                className="h-7.5 max-w-[220px] rounded-lg border px-2 py-0 font-mono text-[11px] transition-colors focus:outline-none focus:ring-1 focus:ring-(--md-sys-color-primary)"
                style={{
                  backgroundColor: 'var(--md-sys-color-surface-container-low, #F8FAFC)',
                  borderColor: 'var(--md-sys-color-outline-variant, #CBD5E1)',
                  color: 'var(--studio-text-primary, #0F172A)',
                }}
              >
                {availableModels.map((m) => (
                  <option key={m.id} value={m.id}>
                    {m.id}
                  </option>
                ))}
                {availableModels.length === 0 && (
                  <option value="" disabled>
                    {language === 'en-US'
                      ? 'No models synced — refresh quota first'
                      : '暂无可用模型，请先刷新配额'}
                  </option>
                )}
                {availableModels.length > 0 && (
                  <option value="">{t('accountsDebugApiAutoModel')}</option>
                )}
              </select>
            </div>
          )}
          <div className="ml-auto flex shrink-0 items-center gap-2">
            <StudioButton
              size="sm"
              loading={loading}
              icon={<Send size={14} />}
              onClick={() => void sendRequest()}
            >
              {t(loading
                ? 'accountsDebugApiSending'
                : result
                  ? 'accountsDebugApiResend'
                  : 'accountsDebugApiSend')}
            </StudioButton>
          </div>
        </div>

        {/* 2. 当前接口说明 */}
        <div className="flex items-start gap-2 text-[11px] leading-5" style={{ color: 'var(--studio-text-tertiary, #475569)' }}>
          <Info size={13} className="mt-0.75 shrink-0" />
          <p className="min-w-0 flex-1">
            <code className="font-mono font-semibold" style={{ color: 'var(--studio-text-secondary, #334155)' }}>
              {endpoint}
            </code>
            <span className="mx-1.5 opacity-50">·</span>
            {t(endpointHintKeys[endpoint])}
          </p>
          <StudioTooltip
            text={`${t('accountsDebugApiPrerequisite')}\n${t('accountsDebugApiNotice')}`}
            maxWidth={420}
          >
            <button
              type="button"
              aria-label={t('accountsDebugApiNotice')}
              className="mt-0.5 flex h-5 w-5 shrink-0 cursor-help items-center justify-center rounded-md transition-colors hover:bg-black/5 dark:hover:bg-white/10"
            >
              <ShieldCheck size={13} />
            </button>
          </StudioTooltip>
        </div>

        {/* 3. 失败提示 */}
        {error && (
          <div
            role="alert"
            className="flex items-start gap-2 rounded-lg border px-3 py-2 text-[11px] leading-5"
            style={{
              backgroundColor: 'color-mix(in srgb, var(--studio-status-error-container, #FEE2E2) 45%, transparent)',
              borderColor: 'color-mix(in srgb, var(--studio-status-error, #B91C1C) 32%, transparent)',
              color: 'var(--studio-status-on-error-container, #7F1D1D)',
            }}
          >
            <CircleAlert size={14} className="mt-0.5 shrink-0" />
            <span className="min-w-0 flex-1 wrap-break-word">{error}</span>
          </div>
        )}

        {/* 4. 请求记录 + 详情 */}
        <div className="flex min-h-0 gap-3 h-[clamp(300px,50vh,520px)]">
          <section
            className="flex w-66 shrink-0 flex-col overflow-hidden rounded-xl border"
            style={panelStyle}
            aria-label={t('accountsDebugApiAttempts')}
          >
            <header className="flex h-9 shrink-0 items-center justify-between gap-2 border-b px-3" style={dividerStyle}>
              <StudioTooltip text={t('accountsDebugApiAttemptsTooltip')}>
                <span className="text-[11px] font-semibold" style={{ color: 'var(--studio-text-secondary, #334155)' }}>
                  {t('accountsDebugApiAttempts')}
                </span>
              </StudioTooltip>
              {loading ? (
                <Loader2 size={13} className="animate-spin motion-reduce:animate-none" style={{ color: 'var(--md-sys-color-primary, #0284C7)' }} />
              ) : (
                <span className="font-mono text-[10px]" style={{ color: 'var(--studio-text-muted, #64748B)' }}>
                  {result?.attempts.length ?? 0}
                </span>
              )}
            </header>
            <div className="studio-scroll-visible min-h-0 flex-1 overflow-y-auto p-1.5">
              {result && result.attempts.length > 0 ? (
                <ol className="flex flex-col gap-1">
                  {result.attempts.map((item, index) => {
                    const selected = index === attemptIndex;
                    const preflight = item.endpoint !== result.endpoint;
                    return (
                      <li key={index}>
                        <button
                          type="button"
                          aria-current={selected ? 'true' : undefined}
                          aria-label={`#${index + 1} ${item.endpoint} ${item.statusCode ? `HTTP ${item.statusCode}` : t('accountsDebugApiNoHttp')} ${item.durationMs} ms`}
                          onClick={() => {
                            setAttemptIndex(index);
                            setCopied(null);
                          }}
                          className={`flex w-full cursor-pointer flex-col gap-1 rounded-lg border px-2 py-1.5 text-left transition-colors ${
                            selected ? 'border-transparent' : 'border-transparent hover:bg-black/3 dark:hover:bg-white/5'
                          }`}
                          style={selected ? {
                            backgroundColor: 'color-mix(in srgb, var(--md-sys-color-primary, #0284C7) 10%, transparent)',
                            boxShadow: 'inset 2px 0 0 var(--md-sys-color-primary, #0284C7)',
                          } : undefined}
                        >
                          <span className="flex w-full items-center gap-1.5">
                            <span className="font-mono text-[10px]" style={{ color: 'var(--studio-text-muted, #64748B)' }}>
                              #{index + 1}
                            </span>
                            <span
                              className="min-w-0 flex-1 truncate font-mono text-[11px]"
                              style={{ color: 'var(--studio-text-primary, #0F172A)' }}
                              title={item.endpoint}
                            >
                              {item.endpoint}
                            </span>
                            {preflight && (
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
                          </span>
                          <span className="flex w-full items-center gap-1.5">
                            <StatusChip code={item.statusCode} />
                            {isBannedAttempt(item) ? (
                              <ShieldAlert size={12} style={{ color: 'var(--studio-status-error, #B91C1C)' }} />
                            ) : (item.truncated || (item.error && !item.error.startsWith('HTTP '))) ? (
                              <TriangleAlert size={11} style={{ color: 'var(--studio-status-warning, #92400E)' }} />
                            ) : null}
                            <span className="ml-auto font-mono text-[10px]" style={{ color: 'var(--studio-text-muted, #64748B)' }}>
                              {item.durationMs} ms
                            </span>
                          </span>
                        </button>
                      </li>
                    );
                  })}
                </ol>
              ) : (
                <p className="px-2 py-8 text-center text-[11px]" style={{ color: 'var(--studio-text-muted, #64748B)' }}>
                  {t('accountsDebugApiIdle')}
                </p>
              )}
            </div>
          </section>

          <section
            className="flex min-w-0 flex-1 flex-col overflow-hidden rounded-xl border"
            style={panelStyle}
            aria-label={t('accountsDebugApiResponse')}
          >
            {attempt ? (
              <>
                <div className="flex h-9 shrink-0 items-center gap-2 border-b px-3" style={dividerStyle}>
                  <span
                    className="shrink-0 rounded px-1.5 py-0.5 font-mono text-[10px] font-semibold"
                    style={{
                      backgroundColor: 'color-mix(in srgb, var(--md-sys-color-primary, #0284C7) 12%, transparent)',
                      color: 'var(--md-sys-color-primary, #0284C7)',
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
                </div>

                <div className="flex h-10 shrink-0 items-center gap-2 border-b px-2" style={dividerStyle}>
                  <StudioSegmented
                    size="sm"
                    value={detailTab}
                    onChange={(next) => {
                      setDetailTab(next);
                      setCopied(null);
                    }}
                    options={[
                      { value: 'response', label: t('accountsDebugApiResponseTab') },
                      { value: 'request', label: t('accountsDebugApiRequestTab') },
                    ]}
                  />
                  <div className="ml-auto flex items-center gap-1.5">
                    {isStructuredBody && (
                      <StudioSegmented
                        size="sm"
                        value={formatted ? 'formatted' : 'raw'}
                        onChange={(next) => setFormatted(next === 'formatted')}
                        options={[
                          { value: 'formatted', label: t('accountsDebugApiFormatted') },
                          { value: 'raw', label: t('accountsDebugApiRaw') },
                        ]}
                      />
                    )}
                    <StudioTooltip text={t(detailTab === 'response' ? 'accountsDebugApiCopyBody' : 'accountsDebugApiCopy')}>
                      <button
                        type="button"
                        aria-label={t(detailTab === 'response' ? 'accountsDebugApiCopyBody' : 'accountsDebugApiCopy')}
                        disabled={!detailBody}
                        onClick={() => void copyResult('body')}
                        className="flex h-7 cursor-pointer items-center gap-1 rounded-md px-2 text-[11px] font-medium transition-colors hover:bg-black/5 disabled:cursor-not-allowed disabled:opacity-40 dark:hover:bg-white/10"
                        style={{ color: copied === 'body' ? 'var(--studio-status-success, #047857)' : 'var(--studio-text-tertiary, #475569)' }}
                      >
                        {copied === 'body' ? <Check size={13} /> : <Copy size={13} />}
                        {t(copied === 'body' ? 'accountsDebugApiCopied' : 'accountsDebugApiCopy')}
                      </button>
                    </StudioTooltip>
                  </div>
                </div>

                {banned && (
                  <div
                    role="alert"
                    className="flex shrink-0 flex-col gap-1.5 border-b p-3 text-[11px] leading-5"
                    style={{
                      ...dividerStyle,
                      backgroundColor: 'color-mix(in srgb, var(--studio-status-error-container, #FEE2E2) 80%, transparent)',
                      color: 'var(--studio-status-on-error-container, #7F1D1D)',
                    }}
                  >
                    <div className="flex items-center gap-2 font-semibold">
                      <ShieldAlert size={15} className="shrink-0 text-red-600 dark:text-red-400" />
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
                          style={{
                            backgroundColor: 'var(--studio-status-error, #B91C1C)',
                            color: '#FFFFFF',
                          }}
                        >
                          <span>{t('accountsDebugApiAppealAction')}</span>
                          <ExternalLink size={12} />
                        </a>
                      </div>
                    )}
                  </div>
                )}

                {attempt.truncated && (
                  <p
                    role="alert"
                    className="flex shrink-0 items-start gap-1.5 border-b px-3 py-1.5 text-[10px] leading-4"
                    style={{
                      ...dividerStyle,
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
                      ...dividerStyle,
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
                <StudioButton size="sm" variant="tonal" loading={loading} icon={<Send size={13} />} onClick={() => void sendRequest()}>
                  {t('accountsDebugApiSend')}
                </StudioButton>
              </div>
            )}
          </section>
        </div>

        {/* 5. 隐私与影响提示 */}
        <p
          className="line-clamp-2 text-[10px] leading-4"
          style={{ color: 'var(--studio-text-muted, #64748B)' }}
          title={t('accountsDebugApiNotice')}
        >
          {t('accountsDebugApiNotice')}
        </p>

        <div role="status" aria-live="polite" className="sr-only">
          {error || (loading ? t('accountsDebugApiSending') : result ? t('accountsDebugApiComplete') : '')}
        </div>
      </div>
    </StudioDialogScaffold>
  );
};
