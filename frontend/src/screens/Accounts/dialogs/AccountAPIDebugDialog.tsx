import React, { useEffect, useMemo, useRef, useState } from 'react';
import {
  Braces,
  Check,
  CircleAlert,
  Copy,
  Info,
  Loader2,
  Send,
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

const endpoints: AccountDebugEndpoint[] = [
  'loadCodeAssist',
  'retrieveUserQuotaSummary',
  'fetchAvailableModels',
];

const endpointLabelKeys = {
  loadCodeAssist: 'accountsDebugApiEndpointLoadCodeAssist',
  retrieveUserQuotaSummary: 'accountsDebugApiEndpointRetrieveUserQuotaSummary',
  fetchAvailableModels: 'accountsDebugApiEndpointFetchAvailableModels',
} as const;

const endpointHintKeys = {
  loadCodeAssist: 'accountsDebugApiHintLoadCodeAssist',
  retrieveUserQuotaSummary: 'accountsDebugApiHintRetrieveUserQuotaSummary',
  fetchAvailableModels: 'accountsDebugApiHintFetchAvailableModels',
} as const;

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
 * 2. 左侧按顺序列出全部请求（前置查询、401、续期重试），右侧查看单条请求/响应；
 * 3. 保留原始状态码、耗时、非 JSON 正文与截断提示，便于定位真实上游行为；
 * 4. 关闭弹窗后递增请求序号，丢弃迟到响应与剪贴板反馈，避免串线。
 */
export const AccountAPIDebugDialog: React.FC<AccountAPIDebugDialogProps> = ({
  accountId,
  accountEmail,
  onDismiss,
}) => {
  const { t } = useTranslation();
  const [endpoint, setEndpoint] = useState<AccountDebugEndpoint>('loadCodeAssist');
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
  const prettyResponse = useMemo(() => (attempt ? formatBody(attempt.body) : ''), [attempt]);
  const isStructuredBody = !!attempt && attempt.body.trim() !== '' && prettyResponse !== attempt.body;
  const responseBody = attempt
    ? formatted && isStructuredBody
      ? prettyResponse
      : attempt.body
    : '';
  const requestBody = attempt ? formatBody(attempt.requestBody) : '';
  const detailBody = detailTab === 'response' ? responseBody : requestBody;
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
      const next = await StudioApi.debugAccountAPI(accountId, endpoint);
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
          <div className="ml-auto flex shrink-0 items-center gap-2">
            <StudioTooltip text={t('accountsDebugApiShortcutTooltip')}>
              <kbd
                className="inline-flex h-6 items-center rounded-md border px-1.5 font-mono text-[10px] font-medium"
                style={{ ...dividerStyle, color: 'var(--studio-text-tertiary, #475569)' }}
              >
                {t('accountsDebugApiShortcut')}
              </kbd>
            </StudioTooltip>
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
                            {(item.truncated || (item.error && !item.error.startsWith('HTTP '))) && (
                              <TriangleAlert size={11} style={{ color: 'var(--studio-status-warning, #92400E)' }} />
                            )}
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
                    {detailTab === 'response' && isStructuredBody && (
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
                  aria-label={detailTab === 'response' ? t('accountsDebugApiResponse') : t('accountsDebugApiRequest')}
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
