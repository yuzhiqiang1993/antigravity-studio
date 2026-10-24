import React, { useEffect } from 'react';
import { createPortal } from 'react-dom';
import { X, Clock, Zap, FileCode, Braces, Copy, Check, Terminal, AlertTriangle, Sparkles } from 'lucide-react';
import type { ActivityLog, ActivityPayload } from '../../types';
import { getModelBrandColor } from '../../utils/colors';
import { DEFAULT_GATEWAY_PORT } from '../../utils/gatewayPort';
import { formatDuration, formatDateTime } from '../../utils/format';
import { accountPoolStrategyLabel } from '../../utils/accountPoolStrategy';
import { readableModelName } from '../../utils/modelDisplayName';
import { useModelStore } from '../../stores/useModelStore';
import { resolveLogModelLabel } from '../Overview/types';
import { displayActivityEmail, maskActivityTextEmails } from './displayPrivacy';
import { activityCost, activityTotalTokens } from './activityRow';
import { useTranslation } from '../../i18n';
import {
  extractToolCalls,
  classifyAgentAction,
  type ActivityToolCall,
} from './endpointClassifier';

interface ActivityDetailDrawerProps {
  log: ActivityLog | null;
  payload: ActivityPayload | null;
  loadingPayload: boolean;
  isPrivacyMode: boolean;
  onClose: () => void;
  onOpenNetworkSettings?: () => void;
}

/** 超长报文渲染保护阈值（1:1 对齐 CMP ActivityDetailPayloadBlocks 的 MAX_SAFE_RENDER_CHARS）。 */
const MAX_SAFE_RENDER_CHARS = 24_000;

/** cURL 中请求体命令行长度上限：超过则改用 --data @-（避免命令行过长）。 */
const MAX_INLINE_BODY_CHARS = 2000;

/** error_source 语义中文化（1:1 对齐 CMP ErrorSource 的展示口径）。 */
const ERROR_SOURCE_LABELS: Record<string, string> = {
  UPSTREAM_RESPONSE: '上游响应错误',
  UPSTREAM_TRANSPORT: '上游网络传输错误',
  UPSTREAM_PROTOCOL: '上游协议错误',
  STUDIO_ADAPTER: 'Studio 协议适配错误',
  STUDIO_PROXY: 'Studio 代理错误',
  REQUEST_CANCELLED: '客户端取消',
  DOWNSTREAM_TRANSPORT: '客户端网络传输错误',
  TRANSPORT: '网络传输错误',
  PROTOCOL: '协议解析错误',
  TIMEOUT: '请求超时',
};

/** error_source 到 i18n key 的映射（值缺失时回退到中文兜底）。 */
const ERROR_SOURCE_KEYS: Record<string, string> = {
  UPSTREAM_RESPONSE: 'activityErrorSourceUpstreamResponse',
  UPSTREAM_TRANSPORT: 'activityErrorSourceUpstreamTransport',
  UPSTREAM_PROTOCOL: 'activityErrorSourceUpstreamProtocol',
  STUDIO_ADAPTER: 'activityErrorSourceStudioAdapter',
  STUDIO_PROXY: 'activityErrorSourceStudioProxy',
  REQUEST_CANCELLED: 'activityRequestCancelled',
  DOWNSTREAM_TRANSPORT: 'activityErrorSourceDownstreamTransport',
};

/** 尝试把字符串按 JSON 美化，失败时原样返回。 */
function tryPrettyJson(raw: string): string {
  const trimmed = raw.trim();
  if (!trimmed.startsWith('{') && !trimmed.startsWith('[')) return raw;
  try {
    return JSON.stringify(JSON.parse(trimmed), null, 2);
  } catch {
    return raw;
  }
}

/** cURL 请求头黑名单（1:1 对齐 CMP CurlCommandGenerator 的 skip 集）。 */
const CURL_SKIP_HEADERS = new Set([
  'content-length',
  'host',
  'authorization',
  'cookie',
  'connection',
  'accept-encoding',
  'proxy-authorization',
]);

function shellQuote(value: string): string {
  return `'${value.replace(/'/g, `'\\''`)}'`;
}

/**
 * 组装可离线复现的 cURL 命令（1:1 对齐 CMP CurlCommandGenerator）：
 * 本地代理地址 + 原始方法与路径 + 脱敏后的请求头 + 请求体。
 */
function buildCurlCommand(log: ActivityLog, payload: ActivityPayload | null): string {
  const url = `http://127.0.0.1:${DEFAULT_GATEWAY_PORT}${log.path || ''}`;
  const parts: string[] = [`curl -X ${log.method || 'POST'} ${shellQuote(url)}`];
  parts.push(`-H ${shellQuote('Content-Type: application/json')}`);

  if (payload?.request_headers_json) {
    try {
      const headers = JSON.parse(payload.request_headers_json) as Record<string, unknown>;
      for (const [key, value] of Object.entries(headers)) {
        if (CURL_SKIP_HEADERS.has(key.toLowerCase())) continue;
        const v = typeof value === 'string' ? value : JSON.stringify(value);
        parts.push(`-H ${shellQuote(`${key}: ${v}`)}`);
      }
    } catch {
      /* 头解析失败时跳过，仅保留基础头 */
    }
  }

  const body = payload?.request_body;
  if (body && body.trim() !== '') {
    if (body.length > MAX_INLINE_BODY_CHARS) {
      parts.push(`# 请求体过长（${body.length} 字符），已省略；可用 --data @file.json 从文件注入`);
      parts.push(`--data @-`);
    } else {
      parts.push(`--data-raw ${shellQuote(body)}`);
    }
  }
  return parts.join(' \\\n  ');
}

/** 请求/响应报文块：JSON 美化切换 + 超长截断保护（1:1 对齐 CMP ActivityDetailPayloadBlocks）。 */
const PayloadBodyBlock: React.FC<{
  label: string;
  raw: string;
  textClass: string;
  onCopy: (text: string, field: string) => void;
  copiedField: string | null;
}> = ({ label, raw, textClass, onCopy, copiedField }) => {
  const [prettyMode, setPrettyMode] = React.useState(true);
  const [showFull, setShowFull] = React.useState(false);

  const pretty = React.useMemo(() => tryPrettyJson(raw), [raw]);
  const isJson = pretty !== raw;
  const rendered = prettyMode && isJson ? pretty : raw;
  const truncated = rendered.length > MAX_SAFE_RENDER_CHARS && !showFull;
  const display = truncated ? rendered.slice(0, MAX_SAFE_RENDER_CHARS) : rendered;
  const copyField = `body-${label}`;

  return (
    <div>
      <div className="flex items-center justify-between mb-1">
        <div className="text-[11px] text-slate-400 font-medium">{label}</div>
        <div className="flex items-center gap-1.5">
          {isJson && (
            <div className="flex rounded-md border border-slate-700 overflow-hidden text-[10px]">
              <button
                onClick={() => setPrettyMode(true)}
                className={`px-1.5 py-0.5 cursor-pointer transition-colors ${
                  prettyMode ? 'bg-sky-600 text-white' : 'bg-slate-900 text-slate-400 hover:text-slate-200'
                }`}
              >
                美化
              </button>
              <button
                onClick={() => setPrettyMode(false)}
                className={`px-1.5 py-0.5 cursor-pointer transition-colors ${
                  !prettyMode ? 'bg-sky-600 text-white' : 'bg-slate-900 text-slate-400 hover:text-slate-200'
                }`}
              >
                原始
              </button>
            </div>
          )}
          <button
            onClick={() => onCopy(pretty, copyField)}
            className="flex items-center gap-1 text-[10px] text-slate-500 hover:text-slate-200 cursor-pointer"
            title="复制该段内容"
          >
            {copiedField === copyField ? <Check className="w-3 h-3" /> : <Copy className="w-3 h-3" />}
            <span>{copiedField === copyField ? '已复制' : '复制'}</span>
          </button>
        </div>
      </div>
      <pre
        className={`p-3 rounded-xl bg-slate-950 border border-slate-800 text-[11px] font-mono max-h-48 overflow-y-auto select-text whitespace-pre-wrap break-all ${textClass}`}
      >
        {display}
        {truncated && `\n...（已截断，共 ${rendered.length} 字符）`}
      </pre>
      {truncated && (
        <button
          onClick={() => setShowFull(true)}
          className="mt-1 text-[10px] text-sky-400 hover:text-sky-300 cursor-pointer"
        >
          显示全文（{rendered.length} 字符）
        </button>
      )}
    </div>
  );
};

/** 结构化工具调用进度卡片（1:1 对齐 CMP ActivityToolProgress）。 */
const ToolProgressBlock: React.FC<{
  toolCalls: ActivityToolCall[];
  toolCallName?: string | null;
  isPrivacyMode: boolean;
  onCopy: (text: string, field: string) => void;
  copiedField: string | null;
}> = ({ toolCalls, toolCallName, isPrivacyMode, onCopy, copiedField }) => {
  const { s, language } = useTranslation();
  const en = language === 'en-US';
  const label = (key: string, fallback: string) => (s as any)[key] || fallback;
  const displayToolText = (text: string) => maskActivityTextEmails(text, isPrivacyMode);
  const items: ActivityToolCall[] =
    toolCalls.length > 0
      ? toolCalls
      : toolCallName
      ? [{ name: toolCallName }]
      : [];

  if (items.length === 0) return null;

  return (
    <div className="p-4 rounded-xl bg-slate-950/70 border border-slate-800 space-y-3">
      <h4 className="text-xs font-bold text-slate-300 uppercase tracking-wider flex items-center justify-between">
        <div className="flex items-center gap-1.5">
          <Terminal className="w-3.5 h-3.5 text-amber-400" />
          <span>{label('activityToolProgressTitle', '工具调用交付')}</span>
        </div>
        <span className="text-[11px] font-normal text-slate-400">
          {label('activityToolCount', '共 $count 个动作').replace('$count', String(items.length))}
        </span>
      </h4>

      <div className="space-y-2.5">
        {items.map((tool, idx) => {
          const action = classifyAgentAction(tool.name);
          const friendlyAction =
            action === 'command_exec'
              ? label('activityEndpointCommandExec', '执行命令')
              : action === 'code_edit'
              ? label('activityEndpointCodeEdit', '修改代码')
              : action === 'file_read'
              ? label('activityEndpointFileRead', '查看文件')
              : action === 'code_search'
              ? label('activityEndpointCodeSearch', '搜索代码')
              : action === 'web_search'
              ? label('activityEndpointWebSearchTool', '网页搜索')
              : action === 'subagent'
              ? label('activityEndpointSubagent', '子代理')
              : displayToolText(tool.name);

          const copyKey = `tool-target-${idx}`;
          const displayId = tool.id ? displayToolText(tool.id) : '';

          return (
            <div
              key={tool.id || `${tool.name}-${idx}`}
              className="p-3 rounded-lg bg-slate-900 border border-slate-800/90 space-y-2"
            >
              <div className="flex items-center justify-between">
                <div className="flex items-center gap-2">
                  <span className="px-2 py-0.5 rounded text-[11px] font-bold bg-amber-500/15 text-amber-400 border border-amber-500/30">
                    {friendlyAction}
                  </span>
                  <span className="font-mono text-xs text-slate-300 font-medium">
                    {displayToolText(tool.name)}
                  </span>
                </div>
                {tool.id && (
                  <span className="font-mono text-[10px] text-slate-500">
                    ID: {displayId.length > 18 ? `${displayId.slice(0, 18)}…` : displayId}
                  </span>
                )}
              </div>

              {tool.target && (
                <div>
                  {action === 'command_exec' ? (
                    <div className="relative group">
                      <pre className="p-2.5 pr-14 rounded-md bg-black/60 border border-slate-800 font-mono text-[11px] text-amber-300/90 whitespace-pre-wrap break-all select-text">
                        $ {displayToolText(tool.target)}
                      </pre>
                      <button
                        type="button"
                        onClick={() => onCopy(displayToolText(tool.target!), copyKey)}
                        className="absolute right-2 top-2 px-1.5 py-0.5 rounded bg-slate-800/80 hover:bg-slate-700 text-slate-400 hover:text-slate-200 text-[10px] font-mono flex items-center gap-1 cursor-pointer transition-colors"
                        title={en ? 'Copy command' : '复制命令'}
                      >
                        {copiedField === copyKey ? (
                          <Check className="w-3 h-3 text-emerald-400" />
                        ) : (
                          <Copy className="w-3 h-3" />
                        )}
                        <span>{copiedField === copyKey ? label('commonCopied', '已复制') : (en ? 'Copy' : '复制')}</span>
                      </button>
                    </div>
                  ) : (
                    <div className="flex items-center justify-between p-2 rounded-md bg-black/40 border border-slate-800/80 font-mono text-xs text-sky-300 select-text">
                      <span className="truncate">{displayToolText(tool.target)}</span>
                      <button
                        type="button"
                        onClick={() => onCopy(displayToolText(tool.target!), copyKey)}
                        className="ml-2 text-slate-500 hover:text-slate-300 cursor-pointer shrink-0"
                        title={en ? 'Copy target' : '复制目标'}
                      >
                        {copiedField === copyKey ? (
                          <Check className="w-3 h-3 text-emerald-400" />
                        ) : (
                          <Copy className="w-3 h-3" />
                        )}
                      </button>
                    </div>
                  )}
                </div>
              )}

              {tool.summary && (
                <div className="text-xs text-slate-400 leading-relaxed font-sans">
                  {displayToolText(tool.summary)}
                </div>
              )}
            </div>
          );
        })}
      </div>
    </div>
  );
};

export const ActivityDetailDrawer: React.FC<ActivityDetailDrawerProps> = ({
  log,
  payload,
  loadingPayload,
  isPrivacyMode,
  onClose,
  onOpenNetworkSettings,
}) => {
  const [copiedField, setCopiedField] = React.useState<string | null>(null);
  const modelConfig = useModelStore((state) => state.config);
  const { s, language } = useTranslation();
  const en = language === 'en-US';
  const label = (key: string, fallback: string) => (s as any)[key] || fallback;
  const tokenValue = (value?: number | null) =>
    value == null || value < 0 ? '—' : value.toLocaleString('en-US');

  const handleCopy = (text: string, field: string) => {
    navigator.clipboard.writeText(text);
    setCopiedField(field);
    setTimeout(() => setCopiedField(null), 1500);
  };

  // 结构化 Headers 展示：后端已持久化 request_headers_json / response_headers_json
  const renderHeaderBlock = (label: string, raw?: string | null) => {
    if (!raw || raw.trim() === '') return null;
    let pretty = raw;
    try {
      pretty = JSON.stringify(JSON.parse(raw), null, 2);
    } catch {
      /* 非 JSON 时原样展示 */
    }
    const entries: [string, string][] = Object.entries(
      (() => {
        try {
          return JSON.parse(raw) as Record<string, unknown>;
        } catch {
          return {};
        }
      })()
    ).map(([k, v]) => [k, typeof v === 'string' ? v : JSON.stringify(v)]);

    return (
      <div>
        <div className="flex items-center justify-between mb-1">
          <div className="text-[11px] text-slate-400 font-medium">{label}</div>
          <button
            onClick={() => handleCopy(pretty, `hdr-${label}`)}
            className="flex items-center gap-1 text-[10px] text-slate-500 hover:text-slate-200 cursor-pointer"
            title="复制该段内容"
          >
            {copiedField === `hdr-${label}` ? <Check className="w-3 h-3" /> : <Copy className="w-3 h-3" />}
            <span>{copiedField === `hdr-${label}` ? '已复制' : '复制'}</span>
          </button>
        </div>
        {entries.length > 0 ? (
          <div className="rounded-xl bg-slate-950 border border-slate-800 divide-y divide-slate-800/70 max-h-44 overflow-y-auto select-text">
            {entries.map(([k, v]) => (
              <div key={k} className="flex gap-2 px-3 py-1.5 text-[11px] font-mono">
                <span className="text-sky-400/90 shrink-0">{k}:</span>
                <span className="text-slate-300 break-all">{v}</span>
              </div>
            ))}
          </div>
        ) : (
          <pre className="p-3 rounded-xl bg-slate-950 border border-slate-800 text-[11px] font-mono text-slate-300 max-h-44 overflow-y-auto select-text">
            {pretty}
          </pre>
        )}
      </div>
    );
  };

  // 结构化导出文档（1:1 对齐 CMP ActivityLogJsonExt / ActivityDetailJsonExporter）
  const buildExportDoc = () =>
    JSON.stringify(
      {
        log: log ?? null,
        payload: payload ?? null,
        exported_at: new Date().toISOString(),
      },
      null,
      2
    );

  // JSON 导出下载：整条日志的完整结构化导出
  const handleExportJson = () => {
    const blob = new Blob([buildExportDoc()], { type: 'application/json' });
    const url = URL.createObjectURL(blob);
    const a = document.createElement('a');
    a.href = url;
    a.download = `activity-${log?.id ?? 'log'}.json`;
    a.click();
    URL.revokeObjectURL(url);
  };

  // cURL 一键复现（1:1 对齐 CMP CurlCommandGenerator）
  const handleCopyCurl = () => {
    if (!log) return;
    handleCopy(buildCurlCommand(log, payload), 'curl');
  };

  // 复制完整 JSON（与下载同一份结构化文档）
  const handleCopyJson = () => {
    handleCopy(buildExportDoc(), 'json-doc');
  };

  // 监听 Esc 键关闭
  useEffect(() => {
    if (!log) return;
    const onKeyDown = (e: KeyboardEvent) => {
      if (e.key === 'Escape') {
        e.preventDefault();
        onClose();
      }
    };
    window.addEventListener('keydown', onKeyDown);
    return () => window.removeEventListener('keydown', onKeyDown);
  }, [log, onClose]);

  if (!log) return null;

  const mountTarget =
    (typeof document !== 'undefined' &&
      (document.getElementById('studio-dialog-root') || document.body)) ||
    null;

  if (!mountTarget) return null;

  const brand = getModelBrandColor(log.model_id);

  // ===== 错误区块数据（1:1 对齐 CMP ActivityDetailDialog 错误卡）=====
  const isCancelled = log.error_source === 'REQUEST_CANCELLED';
  const hasError =
    !!log.error_message || !!log.error_source || (log.status_code >= 400 && log.status_code > 0);
  const errorMessage =
    log.error_message ||
    (log.status_code >= 400
      ? `${label('activityDetailStatusPrefix', '上游返回状态码')} ${log.status_code}`
      : '');
  const displayEmail = (email?: string | null) =>
    displayActivityEmail(email, isPrivacyMode, label('activityDetailOfficialAccount', '官方直连'));

  // ===== 成本估算：与列表同一口径（pricing_matched + 正数 + 下界）=====
  const cost = activityCost(log, en);
  const displayTotalTokens = activityTotalTokens(log);
  const hasTokenInfo =
    displayTotalTokens != null ||
    log.input_tokens != null ||
    log.output_tokens != null ||
    log.cache_read_tokens != null ||
    log.cache_write_tokens != null ||
    log.reasoning_tokens != null ||
    log.unattributed_tokens != null;
  let savingsUsd: number | null = null;
  if (log.extra_metadata_json) {
    try {
      const extra =
        typeof log.extra_metadata_json === 'string'
          ? JSON.parse(log.extra_metadata_json)
          : log.extra_metadata_json;
      if (typeof extra?.savings_usd === 'number') savingsUsd = extra.savings_usd;
    } catch {
      /* 元数据非 JSON 时忽略 */
    }
  }

  // 缓存命中率：分母含缓存写入（1:1 对齐 CMP calculateCacheHitRate）
  const inputTokens = log.input_tokens;
  const cacheRead = log.cache_read_tokens;
  const cacheWrite = log.cache_write_tokens;
  const cacheDenom =
    inputTokens != null && inputTokens >= 0 && cacheRead != null && cacheRead >= 0 && (cacheWrite ?? 0) >= 0
      ? inputTokens + cacheRead + (cacheWrite ?? 0)
      : 0;
  const cacheHitRate = cacheDenom > 0 ? ((cacheRead ?? 0) / cacheDenom) * 100 : null;

  // ===== 时延分解：不单独断言 Prefill，CMP 明确无法区分排队/预填充/思考 =====
  const durationMs = log.duration_ms ?? 0;
  const firstTokenMs = log.first_token_ms != null ? Number(log.first_token_ms) : null;
  const generationMs = log.generation_duration_ms != null ? Number(log.generation_duration_ms) : null;

  const segments: { label: string; ms: number; color: string }[] = [];
  if (durationMs > 0) {
    if (
      firstTokenMs != null &&
      firstTokenMs > 0 &&
      generationMs != null &&
      generationMs > 0 &&
      firstTokenMs + generationMs <= durationMs
    ) {
      const rest = durationMs - firstTokenMs - generationMs;
      segments.push({ label: label('activityTimingWait', '首批内容前'), ms: firstTokenMs, color: 'bg-sky-500' });
      segments.push({ label: label('activityTimingDelivery', '内容交付'), ms: generationMs, color: 'bg-indigo-500' });
      if (rest > 0) {
        segments.push({ label: label('activityTimingFinish', '收尾'), ms: rest, color: 'bg-slate-600' });
      }
    } else if (firstTokenMs != null && firstTokenMs > 0 && firstTokenMs < durationMs) {
      segments.push({ label: label('activityTimingWait', '首批内容前'), ms: firstTokenMs, color: 'bg-sky-500' });
      segments.push({
        label: label('activityTimingDelivery', '内容交付'),
        ms: durationMs - firstTokenMs,
        color: 'bg-indigo-500',
      });
    } else {
      segments.push({ label: en ? 'End to end' : '端到端', ms: durationMs, color: 'bg-sky-500' });
    }
  }

  return createPortal(
    <>
      {/* 1. 物理全屏毛玻璃与景深遮罩 */}
      <div
        className="fixed inset-0 z-[9100] transition-opacity duration-200"
        style={{
          width: '100vw',
          height: '100vh',
          backgroundColor: 'var(--studio-modal-scrim)',
          backgroundImage: 'var(--studio-modal-scrim-glow)',
          WebkitBackdropFilter: 'blur(12px) saturate(160%)',
          backdropFilter: 'blur(12px) saturate(160%)',
        }}
        onClick={onClose}
      />

      {/* 2. 抽屉本体 */}
      <div
        className="fixed inset-y-0 right-0 w-[540px] max-w-[92vw] h-screen bg-slate-900/95 border-l border-slate-800 shadow-2xl z-[9101] flex flex-col select-none animate-in slide-in-from-right duration-200"
        style={{
          WebkitBackdropFilter: 'blur(20px)',
          backdropFilter: 'blur(20px)',
        }}
      >
        {/* 抽屉头部 */}
        <div className="p-5 border-b border-slate-800 flex items-center justify-between">
        <div className="flex items-center gap-2.5">
          <span
            className="text-xs font-bold px-2 py-0.5 rounded border"
            style={{
              backgroundColor: brand.badgeBg,
              borderColor: brand.badgeBorder,
              color: brand.badgeText,
            }}
          >
            {readableModelName(log.model_id || '', resolveLogModelLabel(log), modelConfig) ||
              label('activityDetailUnidentifiedModel', '未标识模型')}
          </span>
          <span
            className={`text-xs font-bold px-2 py-0.5 rounded ${
              log.status_code === 200
                ? 'bg-emerald-500/15 text-emerald-400'
                : log.status_code === 0
                ? 'bg-sky-500/15 text-sky-400'
                : 'bg-rose-500/15 text-rose-400'
            }`}
          >
            {log.status_code === 0 ? 'PENDING' : log.status_code}
          </span>
          <span className="text-xs text-slate-400 font-mono">{formatDateTime(log.timestamp)}</span>
        </div>

        <div className="flex items-center gap-1">
          {/* cURL 一键复现 */}
          <button
            onClick={handleCopyCurl}
            title={label('activityDetailCopyCurl', '复制 cURL')}
            className="flex items-center gap-1 px-2 py-1 rounded-lg text-[11px] text-slate-400 hover:text-slate-100 hover:bg-slate-800 transition-colors cursor-pointer"
          >
            {copiedField === 'curl' ? <Check className="w-3.5 h-3.5" /> : <Terminal className="w-3.5 h-3.5" />}
            <span>{copiedField === 'curl' ? label('commonCopied', '已复制') : 'cURL'}</span>
          </button>
          {/* 复制完整 JSON */}
          <button
            onClick={handleCopyJson}
            title={label('activityDetailCopyJson', '复制完整 JSON')}
            className="flex items-center gap-1 px-2 py-1 rounded-lg text-[11px] text-slate-400 hover:text-slate-100 hover:bg-slate-800 transition-colors cursor-pointer"
          >
            {copiedField === 'json-doc' ? <Check className="w-3.5 h-3.5" /> : <Copy className="w-3.5 h-3.5" />}
            <span>{copiedField === 'json-doc' ? label('commonCopied', '已复制') : (en ? 'Copy' : '复制')}</span>
          </button>
          <button
            onClick={handleExportJson}
            title={en ? 'Export as JSON file' : '导出为 JSON 文件'}
            className="flex items-center gap-1 px-2 py-1 rounded-lg text-[11px] text-slate-400 hover:text-slate-100 hover:bg-slate-800 transition-colors cursor-pointer"
          >
            <Braces className="w-3.5 h-3.5" />
            <span>JSON</span>
          </button>
          <button
            onClick={onClose}
            className="p-1.5 rounded-lg text-slate-400 hover:text-slate-100 hover:bg-slate-800 transition-colors"
          >
            <X className="w-4 h-4" />
          </button>
        </div>
      </div>

      {/* 详细指标内容 */}
      <div className="flex-1 overflow-y-auto p-5 space-y-5">
        {/* 错误区块（1:1 对齐 CMP 错误卡：来源映射 + 全文 + 复制） */}
        {hasError && (
          <div
            className={`p-4 rounded-xl border space-y-2 ${
              isCancelled ? 'bg-slate-900/70 border-slate-700/70' : 'bg-rose-950/40 border-rose-900/60'
            }`}
          >
            <div className="flex items-center justify-between">
              <div
                className={`flex items-center gap-1.5 text-xs font-bold uppercase tracking-wider ${
                  isCancelled ? 'text-slate-300' : 'text-rose-300'
                }`}
              >
                <AlertTriangle className="w-3.5 h-3.5" />
                <span>
                  {isCancelled
                    ? label('activityRequestCancelled', '请求已取消')
                    : label('activityDetailErrorSection', '错误诊断 (Error Trace)')}
                </span>
              </div>
              <button
                onClick={() => handleCopy(errorMessage, 'error-msg')}
                className={`flex items-center gap-1 text-[10px] cursor-pointer ${
                  isCancelled ? 'text-slate-400 hover:text-slate-200' : 'text-rose-300/80 hover:text-rose-100'
                }`}
              >
                {copiedField === 'error-msg' ? <Check className="w-3 h-3" /> : <Copy className="w-3 h-3" />}
                <span>{copiedField === 'error-msg' ? label('commonCopied', '已复制') : (en ? 'Copy' : '复制')}</span>
              </button>
            </div>
            {log.error_source && (
              <div className={`text-[11px] font-medium ${isCancelled ? 'text-slate-300/90' : 'text-rose-300/90'}`}>
                {label('activityDetailErrorSource', '错误来源')}：
                {label(
                  ERROR_SOURCE_KEYS[log.error_source] ?? '',
                  ERROR_SOURCE_LABELS[log.error_source] ?? log.error_source
                )}
                <span className="ml-1.5 font-mono text-[10px] opacity-60">{log.error_source}</span>
              </div>
            )}
            {log.error_source === 'UPSTREAM_TRANSPORT' && onOpenNetworkSettings && (
              <button
                type="button"
                onClick={() => {
                  onClose();
                  onOpenNetworkSettings();
                }}
                className={`rounded-lg border px-2.5 py-1.5 text-[11px] ${
                  isCancelled
                    ? 'border-slate-600/60 text-slate-200 hover:bg-slate-800/60'
                    : 'border-rose-700/60 text-rose-200 hover:bg-rose-900/40'
                }`}
              >
                {label('activityDetailOpenNetworkSettings', '打开网络设置')}
              </button>
            )}
            <pre
              className={`p-3 rounded-lg border text-[11px] font-mono whitespace-pre-wrap break-all max-h-40 overflow-y-auto select-text ${
                isCancelled
                  ? 'bg-slate-950 border-slate-700/60 text-slate-300'
                  : 'bg-slate-950 border-rose-900/40 text-rose-200/90'
              }`}
            >
              {tryPrettyJson(errorMessage)}
            </pre>
          </div>
        )}

        {/* 基本路由元数据 */}
        <div className="p-4 rounded-xl bg-slate-950/70 border border-slate-800 space-y-2">
          <div className="flex justify-between text-xs">
            <span className="text-slate-400">{label('activityDetailRequestId', '请求 ID')}</span>
            <span className="font-mono text-slate-200 select-text">{log.id}</span>
          </div>
          <div className="flex justify-between text-xs">
            <span className="text-slate-400">{label('activityDetailClientSource', '调用客户端')}</span>
            <span className="text-slate-200 capitalize font-medium">
              {log.client_source || label('activityDetailUnknownHost', '未知宿主')}
            </span>
          </div>
          <div className="flex justify-between text-xs">
            <span className="text-slate-400">{label('activityDetailPath', '请求接口路径')}</span>
            <span className="font-mono text-sky-400">{log.method} {log.path}</span>
          </div>
          <div className="flex justify-between text-xs">
            <span className="text-slate-400">{label('activityDetailRoutedAccount', '调度承载账号')}</span>
            <span className="text-slate-200 font-medium">{displayEmail(log.routed_account_email || log.host_account_email)}</span>
          </div>
          <div className="flex justify-between text-xs">
            <span className="text-slate-400">{label('activityDetailStrategy', '调度策略')}</span>
            <span className="text-emerald-400 font-medium">
              {log.routing_strategy
                ? accountPoolStrategyLabel(log.routing_strategy)
                : log.is_relayed
                ? accountPoolStrategyLabel('FAILOVER_RELAY')
                : label('activityDetailUnrecorded', '未记录')}
            </span>
          </div>
          {log.session_id && (
            <div className="flex justify-between text-xs">
              <span className="text-slate-400">{label('activityDetailStickySession', '粘性会话')}</span>
              <span className="font-mono text-slate-300 select-text" title={log.session_id}>
                {log.session_id.length > 18 ? `${log.session_id.slice(0, 18)}…` : log.session_id}
              </span>
            </div>
          )}
          {(log.stall_count ?? 0) > 0 && (
            <div className="flex justify-between text-xs">
              <span className="text-slate-400">{label('activityDetailStall', '流式卡顿')}</span>
              <span className="text-amber-400 font-medium">
                {label('activityDetailStallCount', '$count 次').replace('$count', String(log.stall_count))}
                {log.max_chunk_gap_ms != null &&
                  ` · ${label('activityDetailStallMaxGap', '最大间隔')} ${log.max_chunk_gap_ms}ms`}
              </span>
            </div>
          )}
        </div>

        {/* 工具调用交付进度（1:1 对齐 CMP ActivityToolProgress） */}
        <ToolProgressBlock
          toolCalls={extractToolCalls(log.extra_metadata_json)}
          toolCallName={log.tool_call_name}
          isPrivacyMode={isPrivacyMode}
          onCopy={handleCopy}
          copiedField={copiedField}
        />

        {/* 性能与延迟分解 */}
        <div className="p-4 rounded-xl bg-slate-950/70 border border-slate-800">
          <h4 className="text-xs font-bold text-slate-300 uppercase tracking-wider mb-3 flex items-center gap-1.5">
            <Clock className="w-3.5 h-3.5 text-sky-400" />
            <span>{label('activityDetailTimingTitle', '时延与吞吐细分')}</span>
          </h4>

          <div className="grid grid-cols-2 gap-3">
            <div className="p-3 rounded-lg bg-slate-900 border border-slate-800/80">
              <div className="text-[11px] text-slate-400">{label('activityDetailDuration', '端到端总延迟')}</div>
              <div className="text-base font-bold font-mono text-sky-400 mt-0.5">
                {formatDuration(log.duration_ms)}
              </div>
            </div>

            <div className="p-3 rounded-lg bg-slate-900 border border-slate-800/80">
              <div className="text-[11px] text-slate-400">{label('activityDetailFirstToken', '首字生成延迟 (TTFT)')}</div>
              <div className="text-base font-bold font-mono text-indigo-400 mt-0.5">
                {firstTokenMs != null ? formatDuration(firstTokenMs) : '—'}
              </div>
            </div>

            <div className="p-3 rounded-lg bg-slate-900 border border-slate-800/80">
              <div className="text-[11px] text-slate-400">{label('activityDetailGenerationDuration', '生成吐字耗时')}</div>
              <div className="text-base font-bold font-mono text-purple-400 mt-0.5">
                {generationMs != null ? formatDuration(generationMs) : '—'}
              </div>
            </div>

            <div className="p-3 rounded-lg bg-slate-900 border border-slate-800/80">
              <div className="text-[11px] text-slate-400">{label('activityDetailTps', '生成速率 (TPS)')}</div>
              <div className="text-base font-bold font-mono text-emerald-400 mt-0.5">
                {log.tokens_per_second ? `${log.tokens_per_second.toFixed(1)} tok/s` : '—'}
              </div>
            </div>
          </div>

          {/* 三段式耗时堆叠条（1:1 对齐 CMP ActivityTimingBreakdown） */}
          {segments.length > 0 && (
            <div className="mt-3 space-y-1.5">
              <div className="flex h-2.5 rounded-full overflow-hidden bg-slate-800">
                {segments.map((seg) => (
                  <div
                    key={seg.label}
                    className={seg.color}
                    style={{ width: `${Math.max(2, (seg.ms / durationMs) * 100)}%` }}
                    title={`${seg.label}: ${seg.ms}ms`}
                  />
                ))}
              </div>
              <div className="flex flex-wrap gap-x-3 gap-y-0.5 text-[10px] text-slate-400">
                {segments.map((seg) => (
                  <span key={seg.label} className="flex items-center gap-1">
                    <span className={`w-2 h-2 rounded-sm ${seg.color}`} />
                    {seg.label} · {seg.ms}ms
                  </span>
                ))}
              </div>
              <p className="text-[10px] leading-relaxed text-slate-500">
                {label(
                  'activityTimingExplanation',
                  '按代理实际交付时间划分，内容可能包含思考、正文和工具调用；目前无法单独区分排队、预填充与思考耗时。'
                )}
              </p>
            </div>
          )}

          {/* 流式卡顿抖动诊断 */}
          {(log.stall_count ?? 0) > 0 && (
            <div className="mt-3 p-2.5 rounded-lg bg-amber-950/30 border border-amber-800/50 flex items-start gap-2 text-xs text-amber-200/90">
              <AlertTriangle className="w-4 h-4 text-amber-400 shrink-0 mt-0.5" />
              <div className="space-y-0.5">
                <div className="font-semibold text-amber-300">
                  {label('activityDetailStallDetected', '观测到流式传输卡顿 $count 次').replace(
                    '$count',
                    String(log.stall_count)
                  )}
                </div>
                <div className="text-[11px] text-amber-400/80">
                  {label('activityDetailStallDetail', '卡顿累计时长 $duration · 最大单分片等待间隔 $gap')
                    .replace('$duration', formatDuration(log.stall_duration_ms ?? 0))
                    .replace('$gap', `${log.max_chunk_gap_ms ?? 0}ms`)}
                </div>
              </div>
            </div>
          )}
        </div>

        {/* Token 消耗明细 */}
        {hasTokenInfo && (
          <div className="p-4 rounded-xl bg-slate-950/70 border border-slate-800">
            <h4 className="text-xs font-bold text-slate-300 uppercase tracking-wider mb-3 flex items-center gap-1.5">
              <Zap className="w-3.5 h-3.5 text-purple-400" />
              <span>{label('activityDetailTokenSection', 'Token 消耗明细')}</span>
            </h4>

            <div className="grid grid-cols-3 gap-3 text-center">
              <div className="p-2.5 rounded-lg bg-slate-900 border border-slate-800">
                <div className="text-[10px] text-slate-400">{label('activityDetailPromptTokens', '输入 (Prompt)')}</div>
                <div className="text-sm font-bold font-mono text-slate-200 mt-0.5">
                  {tokenValue(log.input_tokens)}
                </div>
              </div>
              <div className="p-2.5 rounded-lg bg-slate-900 border border-slate-800">
                <div className="text-[10px] text-slate-400">{label('activityDetailCompletionTokens', '输出 (Completion)')}</div>
                <div className="text-sm font-bold font-mono text-slate-200 mt-0.5">
                  {tokenValue(log.output_tokens)}
                </div>
              </div>
              <div className="p-2.5 rounded-lg bg-slate-900 border border-slate-800">
                <div className="text-[10px] text-slate-400">{label('activityDetailTotalTokens', '总计 (Total)')}</div>
                <div className="text-sm font-bold font-mono text-purple-400 mt-0.5">
                  {tokenValue(displayTotalTokens)}
                </div>
              </div>
            </div>

            {(log.reasoning_tokens != null ||
              log.cache_read_tokens != null ||
              log.cache_write_tokens != null ||
              log.unattributed_tokens != null ||
              cacheHitRate != null) && (
              <div className="mt-3 grid grid-cols-3 gap-3 text-center">
                <div className="p-2.5 rounded-lg bg-slate-900 border border-slate-800">
                  <div className="text-[10px] text-slate-400">{label('activityDetailReasoningTokens', '推理 (Thinking)')}</div>
                  <div className="text-sm font-bold font-mono text-fuchsia-400 mt-0.5">
                    {tokenValue(log.reasoning_tokens)}
                  </div>
                </div>
                <div className="p-2.5 rounded-lg bg-slate-900 border border-slate-800">
                  <div className="text-[10px] text-slate-400">{label('activityDetailCacheReadTokens', '缓存读取 (Read)')}</div>
                  <div className="text-sm font-bold font-mono text-emerald-400 mt-0.5">
                    {tokenValue(log.cache_read_tokens)}
                  </div>
                </div>
                {log.cache_write_tokens != null && (
                  <div className="p-2.5 rounded-lg bg-slate-900 border border-slate-800">
                    <div className="text-[10px] text-slate-400">{label('activityCacheWriteLabel', '缓存写入')}</div>
                    <div className="text-sm font-bold font-mono text-emerald-400 mt-0.5">
                      {tokenValue(log.cache_write_tokens)}
                    </div>
                  </div>
                )}
                {log.unattributed_tokens != null && (
                  <div className="p-2.5 rounded-lg bg-slate-900 border border-slate-800">
                    <div className="text-[10px] text-slate-400">
                      {label('activityDetailUnattributedTokens', '未归因')}
                    </div>
                    <div className="text-sm font-bold font-mono text-slate-300 mt-0.5">
                      {tokenValue(log.unattributed_tokens)}
                    </div>
                  </div>
                )}
                {cacheHitRate != null && (
                  <div className="p-2.5 rounded-lg bg-slate-900 border border-slate-800">
                    <div className="text-[10px] text-slate-400">
                      {label('activityDetailCacheHitRate', '缓存命中率')}
                    </div>
                    <div className="text-sm font-bold font-mono text-sky-400 mt-0.5">
                      {cacheHitRate.toFixed(1)}%
                    </div>
                  </div>
                )}
              </div>
            )}
          </div>
        )}

        {/* 成本估算：与列表同口径，仅展示真实匹配且为正的估算 */}
        {cost && (
          <div className="p-4 rounded-xl bg-slate-950/70 border border-slate-800">
            <h4 className="text-xs font-bold text-slate-300 uppercase tracking-wider mb-3 flex items-center gap-1.5">
              <Sparkles className="w-3.5 h-3.5 text-amber-400" />
              <span>{label('activityCostLabel', '估算费用')}</span>
            </h4>
            <div className="grid grid-cols-3 gap-3 text-center">
              <div className="p-2.5 rounded-lg bg-slate-900 border border-slate-800">
                <div className="text-[10px] text-slate-400">{label('activityCostLabel', '估算费用')}</div>
                <div className="text-sm font-bold font-mono text-amber-400 mt-0.5">{cost.label}</div>
              </div>
              {savingsUsd != null && savingsUsd > 0 && (
                <div className="p-2.5 rounded-lg bg-slate-900 border border-slate-800">
                  <div className="text-[10px] text-slate-400">{label('activityDetailSavings', '缓存节省')}</div>
                  <div className="text-sm font-bold font-mono text-emerald-400 mt-0.5">
                    {savingsUsd < 0.001 ? '<$0.001' : `≈$${savingsUsd.toFixed(3)}`}
                  </div>
                </div>
              )}
              {cacheHitRate != null && (
                <div className="p-2.5 rounded-lg bg-slate-900 border border-slate-800">
                  <div className="text-[10px] text-slate-400">{label('activityDetailCacheHitRate', '缓存命中率')}</div>
                  <div className="text-sm font-bold font-mono text-sky-400 mt-0.5">
                    {cacheHitRate.toFixed(1)}%
                  </div>
                </div>
              )}
            </div>
            <p className="mt-2 text-[10px] leading-relaxed text-slate-500">{cost.tooltip}</p>
          </div>
        )}

        {/* 结构化请求/响应 Headers（后端已持久化，前端此前未渲染） */}
        {(payload?.request_headers_json || payload?.response_headers_json) && (
          <div className="space-y-3">
            <h4 className="text-xs font-bold text-slate-300 uppercase tracking-wider flex items-center gap-1.5">
              <Braces className="w-3.5 h-3.5 text-indigo-400" />
              <span>{label('activityDetailHeadersTitle', '请求 / 响应 Headers')}</span>
            </h4>
            <div className="space-y-3">
              {renderHeaderBlock(label('activityDetailRequestHeaders', '请求 Headers'), payload?.request_headers_json)}
              {renderHeaderBlock(label('activityDetailResponseHeaders', '响应 Headers'), payload?.response_headers_json)}
            </div>
          </div>
        )}

        {/* 请求/响应 Payload 查看 */}
        <div className="space-y-3">
          <h4 className="text-xs font-bold text-slate-300 uppercase tracking-wider flex items-center gap-1.5">
            <FileCode className="w-3.5 h-3.5 text-sky-400" />
            <span>{label('activityDetailPayloadTitle', '请求报文与模型响应')}</span>
          </h4>

          {loadingPayload ? (
            <div className="p-6 text-center text-xs text-slate-500">
              {label('activityDetailPayloadLoading', '正在检索存储报文...')}
            </div>
          ) : payload ? (
            <div className="space-y-3">
              {payload.request_body && (
                <PayloadBodyBlock
                  label={label('activityDetailRequestBody', '请求内容 (Request Body)')}
                  raw={payload.request_body}
                  textClass="text-slate-300"
                  onCopy={handleCopy}
                  copiedField={copiedField}
                />
              )}
              {payload.response_body && (
                <PayloadBodyBlock
                  label={label('activityDetailResponseBody', '响应内容 (Response Body)')}
                  raw={payload.response_body}
                  textClass="text-emerald-300/90"
                  onCopy={handleCopy}
                  copiedField={copiedField}
                />
              )}
            </div>
          ) : (
            <div className="p-4 rounded-xl bg-slate-950/40 border border-dashed border-slate-800 text-center text-xs text-slate-500">
              {label(
                'activityDetailPayloadDisabled',
                '未开启开发者模式 Payload 采集或该请求无持久化报文'
              )}
            </div>
          )}
        </div>
      </div>
      </div>
    </>,
    mountTarget
  );
};
