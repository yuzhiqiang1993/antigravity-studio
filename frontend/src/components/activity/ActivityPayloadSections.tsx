import React, { useState } from 'react';
import { Check, Copy, FileCode } from 'lucide-react';
import type { ActivityPayload } from '../../types';
import {
  MAX_SAFE_RENDER_CHARS,
  parseHeaderEntries,
  tryPrettyJson,
  SURFACE_SUNKEN,
  OUTLINE,
  TEXT_SECONDARY,
  TEXT_TERTIARY,
} from '../../domain/activity/activityDetailHelpers';
import { SectionCard } from './ActivityDetailPrimitives';

const MAX_AUTO_PRETTY_CHARS = 256_000;

/** 请求/响应报文块：JSON 美化切换 + 超长截断保护。 */
export const PayloadBodyBlock: React.FC<{
  label: string;
  raw: string;
  onCopy: (text: string, field: string) => void;
  copiedField: string | null;
}> = ({ label, raw, onCopy, copiedField }) => {
  const [prettyMode, setPrettyMode] = useState(true);
  const [showFull, setShowFull] = useState(false);

  const skipEagerPretty = raw.length > MAX_AUTO_PRETTY_CHARS && !showFull;
  const pretty = React.useMemo(
    () => (skipEagerPretty || !prettyMode ? raw : tryPrettyJson(raw)),
    [raw, skipEagerPretty, prettyMode],
  );
  const looksLikeJson = React.useMemo(() => {
    const trimmed = raw.slice(0, 64).trimStart();
    return trimmed.startsWith('{') || trimmed.startsWith('[');
  }, [raw]);
  const isJson = skipEagerPretty ? looksLikeJson : prettyMode ? pretty !== raw : looksLikeJson;
  const rendered = !skipEagerPretty && prettyMode && isJson ? pretty : raw;
  const truncated = rendered.length > MAX_SAFE_RENDER_CHARS && !showFull;
  const display = truncated ? rendered.slice(0, MAX_SAFE_RENDER_CHARS) : rendered;
  const copyField = `body-${label}`;

  return (
    <div>
      <div className="mb-1 flex items-center justify-between gap-2">
        <div className="text-[11px] font-medium" style={{ color: TEXT_SECONDARY }}>
          {label}
        </div>
        <div className="flex items-center gap-1.5">
          {isJson && (
            <div className="flex overflow-hidden rounded-md border text-[10px]" style={{ borderColor: OUTLINE }}>
              {[true, false].map((prettyValue) => (
                <button
                  key={String(prettyValue)}
                  onClick={() => setPrettyMode(prettyValue)}
                  className="cursor-pointer px-1.5 py-0.5 transition-colors"
                  style={
                    prettyMode === prettyValue
                      ? { backgroundColor: 'var(--md-sys-color-primary)', color: 'var(--md-sys-color-on-primary)' }
                      : { backgroundColor: 'transparent', color: TEXT_TERTIARY }
                  }
                >
                  {prettyValue ? '美化' : '原始'}
                </button>
              ))}
            </div>
          )}
          <button
            onClick={() => onCopy(prettyMode && raw.length <= MAX_AUTO_PRETTY_CHARS ? tryPrettyJson(raw) : raw, copyField)}
            className="flex cursor-pointer items-center gap-1 text-[10px]"
            style={{ color: TEXT_TERTIARY }}
            title="复制该段内容"
          >
            {copiedField === copyField ? <Check className="h-3 w-3" /> : <Copy className="h-3 w-3" />}
            <span>{copiedField === copyField ? '已复制' : '复制'}</span>
          </button>
        </div>
      </div>
      <pre
        className="max-h-48 select-text overflow-y-auto whitespace-pre-wrap break-all rounded-xl border p-3 font-mono text-[11px]"
        style={{ backgroundColor: SURFACE_SUNKEN, borderColor: OUTLINE, color: TEXT_SECONDARY }}
      >
        {display}
        {truncated && `\n...（已截断，共 ${rendered.length} 字符）`}
      </pre>
      {truncated && (
        <button
          onClick={() => setShowFull(true)}
          className="mt-1 cursor-pointer text-[10px]"
          style={{ color: 'var(--studio-text-accent, #075985)' }}
        >
          显示全文（{rendered.length} 字符）
        </button>
      )}
    </div>
  );
};

/** 请求/响应 Headers 展示块：键值对列表 + 原始文本回退 + 复制。 */
export const PayloadHeaderBlock: React.FC<{
  title: string;
  raw?: string | null;
  onCopy: (text: string, field: string) => void;
  copiedField: string | null;
}> = ({ title, raw, onCopy, copiedField }) => {
  if (!raw || raw.trim() === '') return null;
  const entries = parseHeaderEntries(raw);
  const copyField = `hdr-${title}`;

  return (
    <div>
      <div className="mb-1 flex items-center justify-between gap-2">
        <div className="text-[11px] font-medium" style={{ color: TEXT_SECONDARY }}>
          {title}
        </div>
        <button
          onClick={() => onCopy(tryPrettyJson(raw), copyField)}
          className="flex cursor-pointer items-center gap-1 text-[10px]"
          style={{ color: TEXT_TERTIARY }}
          title="复制该段内容"
        >
          {copiedField === copyField ? <Check className="h-3 w-3" /> : <Copy className="h-3 w-3" />}
          <span>{copiedField === copyField ? '已复制' : '复制'}</span>
        </button>
      </div>
      {entries.length > 0 ? (
        <div
          className="max-h-44 select-text divide-y overflow-y-auto rounded-xl border"
          style={{ backgroundColor: SURFACE_SUNKEN, borderColor: OUTLINE }}
        >
          {entries.map(([k, v]) => (
            <div key={k} className="flex gap-2 px-3 py-1.5 font-mono text-[11px]">
              <span className="shrink-0" style={{ color: 'var(--md-sys-color-primary)' }}>
                {k}:
              </span>
              <span className="break-all" style={{ color: TEXT_SECONDARY }}>
                {v}
              </span>
            </div>
          ))}
        </div>
      ) : (
        <pre
          className="max-h-44 select-text overflow-y-auto whitespace-pre-wrap break-all rounded-xl border p-3 font-mono text-[11px]"
          style={{ backgroundColor: SURFACE_SUNKEN, borderColor: OUTLINE, color: TEXT_SECONDARY }}
        >
          {raw}
        </pre>
      )}
    </div>
  );
};

/** 7. 调试明细板块 */
export const ActivityDebugSection: React.FC<{
  isDebugMode: boolean;
  loadingPayload: boolean;
  payload: ActivityPayload | null;
  copiedField: string | null;
  onCopy: (text: string, field: string) => void;
  label: (key: string, fallback: string) => string;
}> = ({ isDebugMode, loadingPayload, payload, copiedField, onCopy, label }) => {
  if (!isDebugMode) return null;

  return (
    <SectionCard
      title={
        <span className="flex items-center gap-1.5">
          <FileCode className="h-3.5 w-3.5" style={{ color: 'var(--md-sys-color-primary)' }} />
          {label('activityDetailDebugSection', '调试明细 (Debug)')}
        </span>
      }
    >
      {loadingPayload ? (
        <div className="py-6 text-center text-xs" style={{ color: TEXT_TERTIARY }}>
          {label('activityDetailPayloadLoading', '正在检索存储报文...')}
        </div>
      ) : (
        <>
          {payload?.request_headers_json && (
            <PayloadHeaderBlock
              title={label('activityDetailRequestHeaders', '请求 Headers')}
              raw={payload.request_headers_json}
              onCopy={onCopy}
              copiedField={copiedField}
            />
          )}
          {payload?.response_headers_json && (
            <PayloadHeaderBlock
              title={label('activityDetailResponseHeaders', '响应 Headers')}
              raw={payload.response_headers_json}
              onCopy={onCopy}
              copiedField={copiedField}
            />
          )}
          {payload?.request_body && (
            <PayloadBodyBlock
              label={label('activityDetailRequestBody', '请求内容 (Request Body)')}
              raw={payload.request_body}
              onCopy={onCopy}
              copiedField={copiedField}
            />
          )}
          {payload?.response_body && (
            <PayloadBodyBlock
              label={label('activityDetailResponseBody', '响应内容 (Response Body)')}
              raw={payload.response_body}
              onCopy={onCopy}
              copiedField={copiedField}
            />
          )}
          {!payload?.request_headers_json &&
            !payload?.response_headers_json &&
            !payload?.request_body &&
            !payload?.response_body && (
              <div
                className="rounded-lg border border-dashed p-4 text-center text-xs"
                style={{ borderColor: OUTLINE, color: TEXT_TERTIARY }}
              >
                {label(
                  'activityDetailPayloadDisabled',
                  '该请求没有可用的持久化报文（可能已被保留期清理）',
                )}
              </div>
            )}
        </>
      )}
    </SectionCard>
  );
};
