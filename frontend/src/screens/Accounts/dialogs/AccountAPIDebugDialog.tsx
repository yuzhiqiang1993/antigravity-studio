import React, { useEffect, useMemo, useRef, useState } from 'react';
import { Braces, Check, Copy, Info, Send, ShieldCheck } from 'lucide-react';
import type { AccountAPIDebugAttempt, AccountAPIDebugResult } from '../../../types/ipc';
import type { AccountDebugEndpoint } from '../../../ipc/bindings';
import { StudioApi } from '../../../ipc/bindings';
import { StudioDialogScaffold } from '../../../components/StudioDialogScaffold';
import { StudioButton } from '../../../components/StudioButton';
import { StudioSegmented } from '../../../components/StudioSegmented';
import { StudioTooltip } from '../../../components/StudioTooltip';
import { StudioInlineAlert } from '../../../components/StudioInlineAlert';
import { useTranslation } from '../../../i18n';
import { copyTextToClipboard } from '../../../utils/clipboard';
import { useAccountStore } from '../../../stores/useAccountStore';
import { useModelStore } from '../../../stores/useModelStore';
import { extractVerificationUrl } from '../../../domain/quota/types';
import { DebugAttemptList } from './DebugAttemptList';
import { DebugResponseInspector } from './DebugResponseInspector';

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

export interface AccountAPIDebugDialogProps {
  accountId: string;
  accountEmail: string;
  onDismiss: () => void;
}

/**
 * 开发者模式单账号接口调试台（焦点陷阱与恢复统一由 StudioDialogScaffold 托管）。
 */
export const AccountAPIDebugDialog: React.FC<AccountAPIDebugDialogProps> = (props) => {
  const { accountEmail, onDismiss } = props;

  const debugModelSelectionState = useDebugModelSelection(props);
  const { t, endpoint } = debugModelSelectionState;

  const debugRequestState = useDebugRequest(props, debugModelSelectionState);
  const { copied, canCopy, copyResult, loading, error, result } = debugRequestState;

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
      <div className="flex min-h-0 flex-col gap-3 pb-1 select-text" aria-busy={loading}>
        {renderDebugForm(debugModelSelectionState, debugRequestState)}

        <div className="flex items-start gap-2 text-[11px] leading-5" style={{ color: 'var(--studio-text-tertiary, #475569)' }}>
          <Info size={13} className="mt-0.75 shrink-0" />
          <p className="min-w-0 flex-1">
            <code className="font-mono font-semibold" style={{ color: 'var(--studio-text-secondary, #334155)' }}>
              {endpoint}
            </code>
            <span className="mx-1.5 opacity-50">·</span>
            {t(endpointHintKeys[endpoint])}
          </p>
          <StudioTooltip text={`${t('accountsDebugApiPrerequisite')}\n${t('accountsDebugApiNotice')}`} maxWidth={420}>
            <button
              type="button"
              aria-label={t('accountsDebugApiNotice')}
              className="mt-0.5 flex h-5 w-5 shrink-0 cursor-help items-center justify-center rounded-md transition-colors hover:bg-black/5 dark:hover:bg-white/10"
            >
              <ShieldCheck size={13} />
            </button>
          </StudioTooltip>
        </div>

        {error && (
          <StudioInlineAlert variant="error" compact>
            <span className="wrap-break-word">{error}</span>
          </StudioInlineAlert>
        )}

        {renderDebugAttempts(debugRequestState)}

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

function useDebugModelSelection(
  { accountId }: AccountAPIDebugDialogProps
) {
  const { t, language } = useTranslation();
  const [endpoint, setEndpoint] = useState<AccountDebugEndpoint>('loadCodeAssist');
  const quotaSnapshot = useAccountStore((state) => state.quotas[accountId]);
  const officialCatalog = useModelStore((state) => state.officialCatalog);

  const availableModels = useMemo(() => {
    const isExcluded = (rawId: string, name = '') => {
      const lower = rawId.trim().toLowerCase();
      if (!lower || lower.endsWith('-disabled') || lower.includes('argon') || name.toLowerCase().includes('argon')) return true;
      if (/^(?:tab_|chat_|internal_)/.test(lower) || lower.includes('checkpointer') || lower.includes('summarizer')) return true;
      return /(?:image|imagen|audio|tts|embedding|veo|live)/.test(lower);
    };
    const list = quotaSnapshot?.models || [];
    let valid = list
      .filter((m) => !m.disabled && m.id?.trim() && !isExcluded(m.id, m.displayName))
      .map((m) => ({ id: m.id, displayName: m.displayName || m.id }));
    if (valid.length === 0 && officialCatalog?.models) {
      valid = officialCatalog.models
        .filter((m) => !m.is_deprecated && m.catalog_model_id?.trim() && !isExcluded(m.catalog_model_id, m.display_name))
        .map((m) => ({ id: m.catalog_model_id, displayName: m.display_name || m.catalog_model_id }));
    }
    return [...valid].sort((a, b) => {
      const score = (id: string) => {
        const lower = id.toLowerCase();
        let s = 0;
        if (lower.includes('flash')) s += 1000;
        else if (lower.includes('pro')) s += 500;
        if (lower.includes('lite')) s += 25;
        else if (lower.includes('-low') || lower.includes('_low')) s += 10;
        if (lower.includes('-high') || lower.includes('_high') || lower.includes('thinking') || lower.includes('-max')) s -= 30;
        const clean = lower.replace(/\b\d+b\b/gi, '').replace(/\b20\d{6}\b/g, '');
        const match = clean.match(/(\d+)(?:[._-](\d+))?/);
        if (match) {
          const major = parseInt(match[1], 10) || 0;
          const minor = parseInt(match[2] || '0', 10) || 0;
          if (major < 20) s += major * 100 + minor * 10;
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
  return { selectedModel, t, endpoint, setEndpoint, setSelectedModel, availableModels, language };
}

function useDebugRequest(
  { accountId }: AccountAPIDebugDialogProps,
  { selectedModel, t, endpoint, setEndpoint }: ReturnType<typeof useDebugModelSelection>
) {
  const [result, setResult] = useState<AccountAPIDebugResult | null>(null);
  const [failure, setFailure] = useState('');
  const [loading, setLoading] = useState(false);
  const [attemptIndex, setAttemptIndex] = useState(0);
  const [detailTab, setDetailTab] = useState<'response' | 'request'>('response');
  const [formatted, setFormatted] = useState(true);
  const [copied, setCopied] = useState<'body' | 'trace' | null>(null);
  const requestSequence = useRef(0);
  const busy = useRef(false);
  const copyTimer = useRef<ReturnType<typeof setTimeout> | null>(null);
  const selectedModelRef = useRef(selectedModel);
  selectedModelRef.current = selectedModel;

  // 关闭弹窗时递增请求序号并清理复制反馈计时器，丢弃迟到响应。
  useEffect(() => {
    return () => {
      requestSequence.current += 1;
      if (copyTimer.current) clearTimeout(copyTimer.current);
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
      if (sequence === requestSequence.current) setFailure(t('accountsDebugApiFailed'));
    } finally {
      if (sequence === requestSequence.current) {
        busy.current = false;
        setLoading(false);
      }
    }
  };

  const sendRequestRef = useRef(sendRequest);
  sendRequestRef.current = sendRequest;

  useEffect(() => {
    const onKeyDown = (event: KeyboardEvent) => {
      if ((event.metaKey || event.ctrlKey) && event.key === 'Enter') {
        event.preventDefault();
        void sendRequestRef.current();
      }
    };
    window.addEventListener('keydown', onKeyDown);
    return () => window.removeEventListener('keydown', onKeyDown);
  }, []);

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
  return {
    copied, canCopy, copyResult, loading, changeEndpoint, sendRequest, result, error, attemptIndex,
    setAttemptIndex, setCopied, attempt, isPreflight, banned, appealUrl, attemptError, detailTab,
    formatted, isStructuredBody, detailBody, setDetailTab, setFormatted
  };
}

function renderDebugForm(
  { t, endpoint, selectedModel, setSelectedModel, availableModels, language }: ReturnType<typeof useDebugModelSelection>,
  { loading, changeEndpoint, sendRequest, result }: ReturnType<typeof useDebugRequest>
) {
  return (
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
          options={endpoints.map((name) => ({ value: name, label: t(endpointLabelKeys[name]) }))}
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
                {language === 'en-US' ? 'No models synced — refresh quota first' : '暂无可用模型，请先刷新配额'}
              </option>
            )}
            {availableModels.length > 0 && <option value="">{t('accountsDebugApiAutoModel')}</option>}
          </select>
        </div>
      )}
      <div className="ml-auto flex shrink-0 items-center gap-2">
        <StudioButton size="sm" loading={loading} icon={<Send size={14} />} onClick={() => void sendRequest()}>
          {t(loading ? 'accountsDebugApiSending' : result ? 'accountsDebugApiResend' : 'accountsDebugApiSend')}
        </StudioButton>
      </div>
    </div>
  );
}

function renderDebugAttempts(
  { result, loading, attemptIndex, setAttemptIndex, setCopied, attempt, isPreflight, banned, appealUrl,
    attemptError, detailTab, formatted, isStructuredBody, detailBody, copied, setDetailTab,
    setFormatted, copyResult, sendRequest }: ReturnType<typeof useDebugRequest>
) {
  return (
    <div className="flex min-h-0 gap-3 h-[clamp(300px,50vh,520px)]">
      <DebugAttemptList
        result={result}
        loading={loading}
        attemptIndex={attemptIndex}
        isBannedAttempt={isBannedAttempt}
        onSelectAttempt={(index) => {
          setAttemptIndex(index);
          setCopied(null);
        }}
      />
      <DebugResponseInspector
        attempt={attempt}
        isPreflight={isPreflight}
        banned={banned}
        appealUrl={appealUrl}
        attemptError={attemptError}
        detailTab={detailTab}
        formatted={formatted}
        isStructuredBody={isStructuredBody}
        detailBody={detailBody}
        copiedBody={copied === 'body'}
        loading={loading}
        onChangeDetailTab={(next) => {
          setDetailTab(next);
          setCopied(null);
        }}
        onChangeFormatted={setFormatted}
        onCopyBody={() => void copyResult('body')}
        onSend={() => void sendRequest()}
      />
    </div>
  );
}
