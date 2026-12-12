import type { ActivityLog, ActivityPayload, AppConfig } from '../../types';
import type { OfficialCatalogSnapshot } from '../../types/ipc';
import type { StatusBadgeVariant } from '../../components/ui/StatusBadge';
import { DEFAULT_GATEWAY_PORT } from '../../utils/gatewayPort';
import { parseContextBreakdownFromMetadata, recordedContextProfile, resolveContextUsage } from '../model/contextBreakdown';
import { resolveModelContextProfile } from '../model/contextWindow';
import { parseModelIdentity } from '../topology/types';
import {
  activityContextTokens,
  activityCost,
  activityModelRoute,
  activityRoutingReason,
  activityTotalTokens,
} from './activityRow';
import { resolveActivityPurposeMeta, type ActivityLabelLookup } from './activityPurposeMeta.ts';

export { resolveActivityPurposeMeta, type ActivityLabelLookup };

/** 超长报文渲染保护阈值。 */
export const MAX_SAFE_RENDER_CHARS = 24_000;

/** cURL 中请求体命令行长度上限：超过则改用 --data @-（避免命令行过长）。 */
export const MAX_INLINE_BODY_CHARS = 2000;

/** error_source 语义中文化。 */
export const ERROR_SOURCE_LABELS: Record<string, string> = {
  UPSTREAM_RESPONSE: '上游响应错误',
  UPSTREAM_TRANSPORT: '上游网络传输错误',
  UPSTREAM_PROTOCOL: '上游协议错误',
  ACCOUNT_POOL_PREFLIGHT: '账号配额与权限预检',
  STUDIO_ADAPTER: 'Studio 协议适配错误',
  STUDIO_PROXY: 'Studio 代理错误',
  REQUEST_CANCELLED: '客户端取消',
  DOWNSTREAM_TRANSPORT: '客户端网络传输错误',
  TRANSPORT: '网络传输错误',
  PROTOCOL: '协议解析错误',
  TIMEOUT: '请求超时',
};

/** error_source 到 i18n key 的映射（值缺失时回退到中文兜底）。 */
export const ERROR_SOURCE_KEYS: Record<string, string> = {
  UPSTREAM_RESPONSE: 'activityErrorSourceUpstreamResponse',
  UPSTREAM_TRANSPORT: 'activityErrorSourceUpstreamTransport',
  UPSTREAM_PROTOCOL: 'activityErrorSourceUpstreamProtocol',
  ACCOUNT_POOL_PREFLIGHT: 'activityErrorSourceAccountPoolPreflight',
  STUDIO_ADAPTER: 'activityErrorSourceStudioAdapter',
  STUDIO_PROXY: 'activityErrorSourceStudioProxy',
  REQUEST_CANCELLED: 'activityRequestCancelled',
  DOWNSTREAM_TRANSPORT: 'activityErrorSourceDownstreamTransport',
};

/** 尝试把字符串按 JSON 美化，失败时原样返回。 */
export function tryPrettyJson(raw: string): string {
  const trimmed = raw.trim();
  if (!trimmed.startsWith('{') && !trimmed.startsWith('[')) return raw;
  try {
    return JSON.stringify(JSON.parse(trimmed), null, 2);
  } catch {
    return raw;
  }
}

/** cURL 请求头黑名单。 */
export const CURL_SKIP_HEADERS = new Set([
  'content-length',
  'host',
  'authorization',
  'cookie',
  'connection',
  'accept-encoding',
  'proxy-authorization',
]);

export function shellQuote(value: string): string {
  return `'${value.replace(/'/g, `'\\''`)}'`;
}

/**
 * 组装可离线复现的 cURL 命令：
 * 本地代理地址 + 原始方法与路径 + 脱敏后的请求头 + 请求体。
 */
export function buildCurlCommand(log: ActivityLog, payload: ActivityPayload | null): string {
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

export const SURFACE_CARD = 'var(--md-sys-color-surface, #FFFFFF)';
export const SURFACE_SUNKEN = 'var(--md-sys-color-surface-container-lowest, #F8FAFC)';
export const OUTLINE = 'var(--md-sys-color-outline-variant, #CBD5E1)';
export const TEXT_PRIMARY = 'var(--studio-text-primary, #0F172A)';
export const TEXT_SECONDARY = 'var(--studio-text-secondary, #334155)';
export const TEXT_TERTIARY = 'var(--studio-text-tertiary, #475569)';

import { formatTokensExact } from '../../utils/format';

/** 空值用 `—`，其余用千分位。 */
export const formatTokens = formatTokensExact;

export interface ActivityStatusMeta {
  statusCode: number;
  hasError: boolean;
  isCancelled: boolean;
  isPending: boolean;
  isBodyError: boolean;
  statusVariant: StatusBadgeVariant;
  statusText: string;
  errorMessage: string;
  errorTone: string;
  errorSurface: string;
}

/** 计算详情弹窗顶部状态徽章与错误卡语义展示元数据。 */
export function resolveActivityStatusMeta(
  log: ActivityLog,
  label: ActivityLabelLookup,
  statusFailedLabel: string,
): ActivityStatusMeta {
  const statusCode = log.status_code ?? 0;
  const hasError = Boolean(log.error_message || log.error_source) || statusCode >= 400;
  const isCancelled = log.error_source === 'REQUEST_CANCELLED';
  const isPending = statusCode === 0 && !hasError;
  const isBodyError = statusCode < 400 && hasError;
  const statusVariant: StatusBadgeVariant = isPending
    ? 'active'
    : isCancelled
      ? 'neutral'
      : isBodyError || statusCode >= 500
        ? 'error'
        : statusCode < 300
          ? 'success'
          : 'warning';
  const statusText = isPending
    ? label('activityPending', '请求中')
    : isCancelled
      ? label('activityRequestCancelled', '请求已取消')
      : isBodyError
        ? `${statusFailedLabel}${statusCode > 0 ? ` (${statusCode})` : ''}`
        : String(statusCode);
  const errorMessage =
    log.error_message ||
    (statusCode >= 400 ? `${label('activityDetailStatusPrefix', '上游返回状态码')} ${statusCode}` : '');
  const errorTone = isCancelled
    ? 'var(--studio-text-secondary, #334155)'
    : 'var(--studio-text-error, #7F1D1D)';
  const errorSurface = isCancelled
    ? 'var(--studio-badge-neutral-bg)'
    : 'var(--studio-badge-error-bg)';

  return {
    statusCode,
    hasError,
    isCancelled,
    isPending,
    isBodyError,
    statusVariant,
    statusText,
    errorMessage,
    errorTone,
    errorSurface,
  };
}

/** 解析活动日志扩展元数据 JSON；非对象或非法 JSON 返回 null。 */
export function parseActivityExtraMetadata(raw?: string | null): Record<string, unknown> | null {
  if (!raw) return null;
  try {
    const parsed = JSON.parse(raw);
    return parsed && typeof parsed === 'object' && !Array.isArray(parsed)
      ? (parsed as Record<string, unknown>)
      : null;
  } catch {
    return null;
  }
}

const retryLabels = new Map([
  ['historical_media', 'activityRetryMedia'],
  ['thought_signature', 'activityRetrySignature'],
  ['unsupported_parameters', 'activityRetryParameters'],
  ['tool_correction', 'activityRetryTool'],
]);
const resetLabels = new Map([
  ['rewind', 'activityPrefixRewind'],
  ['history_reset', 'activityPrefixReset'],
  ['system_shift', 'activityPrefixSystemReset'],
  ['update_limit', 'activityPrefixUpdateLimit'],
  ['capability_changed', 'activityPrefixCapability'],
]);

/** 只展示已知的原因和计数，不渲染日志中的自由文本。 */
export function resolveByokDiagnostics(raw: unknown, label: ActivityLabelLookup) {
  if (!raw || typeof raw !== 'object') return null;
  const d = raw as Record<string, unknown>;
  const count = (n: unknown): n is number => typeof n === 'number' && Number.isSafeInteger(n) && n >= 0;
  if (!count(d.post_attempts) || !d.post_attempts || !count(d.generations) || !count(d.usage_reports)) return null;
  const attempts = label('activityByokCounts', '发送 $posts 次 · 生成 $rounds 轮 · 用量回报 $reports 次')
    .replace('$posts', String(d.post_attempts))
    .replace('$rounds', String(d.generations))
    .replace('$reports', String(d.usage_reports));
  const reasons: string[] = [];
  if (Array.isArray(d.retry_reasons)) {
    for (const reason of d.retry_reasons) {
      const key = retryLabels.get(reason);
      if (key) reasons.push(label(key, ''));
    }
  }
  const changes: string[] = [];
  if (d.prefix && typeof d.prefix === 'object') {
    const p = d.prefix as Record<string, unknown>;
    if (p.first === true) changes.push(label('activityPrefixFirst', '暂无上一轮记录'));
    if (p.mode_changed === true) changes.push(label('activityPrefixMode', '模式切换'));
    if (p.system_changed === true) changes.push(label('activityPrefixSystem', '系统指令变化'));
    const declChanged = p.tool_declarations_changed === true;
    const permChanged = p.tool_permissions_changed === true;
    if (declChanged && permChanged) {
      changes.push(label('activityPrefixTools', '工具声明或权限变化'));
    } else if (declChanged) {
      changes.push(label('activityPrefixToolDecls', '工具声明变化'));
    } else if (permChanged) {
      changes.push(label('activityPrefixToolPerms', '工具权限变化'));
    } else if (p.tools_changed === true) {
      changes.push(label('activityPrefixTools', '工具声明或权限变化'));
    }
    if (p.shortened === true) changes.push(label('activityPrefixShorter', '历史缩短'));
    const reset = typeof p.reset_reason === 'string' && resetLabels.get(p.reset_reason);
    if (reset) changes.push(label(reset, ''));
    if (count(p.matched) && count(p.compared) && p.compared > 0 && p.matched <= p.compared) {
      changes.push(label('activityPrefixMatch', '历史前缀匹配 $matched/$compared 条')
        .replace('$matched', String(p.matched)).replace('$compared', String(p.compared)));
    }
  }
  return { attempts, reasons: reasons.join(' → '), prefix: changes.join(' · ') };
}

/** 计算缓存命中率：分母含缓存写入；多轮工具纠偏仅统计已回报缓存的轮次。 */
export function calculateActivityCacheHitRate(log: ActivityLog): number | null {
  const generations = parseModelIdentity(log.model_identity_json)?.generations;
  if (Array.isArray(generations) && generations.length > 0) {
    let reportedRead = 0;
    let reportedDenom = 0;
    for (const g of generations) {
      if (!g || g.cache_reported !== true) continue;
      const input = typeof g.input === 'number' ? g.input : -1;
      const read = typeof g.cache_read === 'number' ? g.cache_read : -1;
      const write = typeof g.cache_write === 'number' ? g.cache_write : 0;
      if (input < 0 || read < 0 || write < 0) continue;
      reportedRead += read;
      reportedDenom += input + read + write;
    }
    return reportedDenom > 0 ? (reportedRead / reportedDenom) * 100 : null;
  }
  const inputTokens = log.input_tokens;
  const cacheRead = log.cache_read_tokens;
  const cacheWrite = log.cache_write_tokens;
  const cacheDenom =
    inputTokens != null && inputTokens >= 0 && cacheRead != null && cacheRead >= 0 && (cacheWrite ?? 0) >= 0
      ? inputTokens + cacheRead + (cacheWrite ?? 0)
      : 0;
  return cacheDenom > 0 ? ((cacheRead ?? 0) / cacheDenom) * 100 : null;
}

/** 计算详情弹窗中的费用、上下文占用、Token 汇总与缓存命中率指标。 */
export function resolveActivityTokenMetrics(
  log: ActivityLog,
  appConfig: AppConfig | null,
  officialCatalog: OfficialCatalogSnapshot | null,
  en: boolean,
  extraMetadata?: Record<string, unknown> | null,
) {
  const cost = activityCost(log, en);
  const displayTotalTokens = activityTotalTokens(log);
  const identity = parseModelIdentity(log.model_identity_json);
  const savedBreakdown = parseContextBreakdownFromMetadata(log.extra_metadata_json);
  const displayContextTokens = savedBreakdown?.total_tokens || activityContextTokens(log);
  const contextProfile = recordedContextProfile(savedBreakdown) ?? resolveModelContextProfile(
    [
      identity?.variant_id,
      identity?.provider_model_id,
      identity?.runtime_model_id,
      identity?.catalog_model_id,
      identity?.upstream_model_id,
      identity?.response_model_id,
      identity?.requested_model_id,
      identity?.display_name,
      log.model_id,
    ],
    appConfig,
    officialCatalog,
  );
  const resolvedContextUsage =
    displayContextTokens != null && displayContextTokens > 0
      ? resolveContextUsage(displayContextTokens, contextProfile, savedBreakdown)
      : null;
  const modelContextWindow =
    resolvedContextUsage?.contextLimit && resolvedContextUsage.contextLimit > 0
      ? resolvedContextUsage.contextLimit
      : contextProfile.workingLimit;
  const contextUsagePercent =
    displayContextTokens != null && modelContextWindow != null && modelContextWindow > 0
      ? (displayContextTokens / modelContextWindow) * 100
      : null;
  const hasTokenInfo =
    displayTotalTokens != null ||
    log.input_tokens != null ||
    log.output_tokens != null ||
    log.cache_read_tokens != null ||
    log.cache_write_tokens != null ||
    log.reasoning_tokens != null ||
    log.unattributed_tokens != null;
  const resolvedExtra = extraMetadata !== undefined ? extraMetadata : parseActivityExtraMetadata(log.extra_metadata_json);
  const savingsUsd = typeof resolvedExtra?.savings_usd === 'number' ? resolvedExtra.savings_usd : null;
  const cacheHitRate = calculateActivityCacheHitRate(log);

  return {
    cost,
    displayTotalTokens,
    displayContextTokens,
    identity,
    resolvedContextUsage,
    modelContextWindow,
    contextUsagePercent,
    hasTokenInfo,
    savingsUsd,
    cacheHitRate,
  };
}

export const SPEED_REASON_KEYS: Record<string, string> = {
  single_chunk: 'activitySpeedReasonSingleChunk',
  buffered_burst: 'activitySpeedReasonBufferedBurst',
  non_streaming: 'activitySpeedReasonNonStreaming',
  zero_time_span: 'activitySpeedReasonZeroTimeSpan',
  zero_duration: 'activitySpeedReasonZeroDuration',
  missing_observation: 'activitySpeedReasonMissingObservation',
  insufficient_tokens: 'activitySpeedReasonInsufficientTokens',
  unsupported_content: 'activitySpeedReasonUnsupportedContent',
};

export function resolveSpeedReasonText(
  reason: string | null | undefined,
  label: ActivityLabelLookup,
): string {
  if (!reason) return '';
  return label(SPEED_REASON_KEYS[reason] ?? 'activitySpeedReasonUnknown', reason);
}

export interface ActivityTimingSegment {
  label: string;
  ms: number;
  color: string;
}

/** 分解请求总耗时为「首批内容前 / 内容交付 / 收尾」段。 */
export function buildActivityTimingSegments(
  durationMs: number,
  firstTokenMs: number | null,
  generationMs: number | null,
  en: boolean,
  label: ActivityLabelLookup,
): ActivityTimingSegment[] {
  const segments: ActivityTimingSegment[] = [];
  if (durationMs <= 0) return segments;

  if (
    firstTokenMs != null &&
    firstTokenMs > 0 &&
    generationMs != null &&
    generationMs > 0 &&
    firstTokenMs + generationMs <= durationMs
  ) {
    const rest = durationMs - firstTokenMs - generationMs;
    segments.push({
      label: label('activityTimingWait', '首批内容前'),
      ms: firstTokenMs,
      color: 'var(--md-sys-color-tertiary, #0284C7)',
    });
    segments.push({
      label: label('activityTimingDelivery', '内容交付'),
      ms: generationMs,
      color: 'var(--md-sys-color-primary, #4F46E5)',
    });
    if (rest > 0) {
      segments.push({
        label: label('activityTimingFinish', '收尾'),
        ms: rest,
        color: 'var(--md-sys-color-secondary, #64748B)',
      });
    }
    return segments;
  }

  if (firstTokenMs != null && firstTokenMs > 0 && firstTokenMs < durationMs) {
    segments.push({
      label: label('activityTimingWait', '首批内容前'),
      ms: firstTokenMs,
      color: 'var(--md-sys-color-tertiary, #0284C7)',
    });
    segments.push({
      label: label('activityTimingDelivery', '内容交付'),
      ms: durationMs - firstTokenMs,
      color: 'var(--md-sys-color-primary, #4F46E5)',
    });
    return segments;
  }

  segments.push({
    label: en ? 'End to end' : '端到端',
    ms: durationMs,
    color: 'var(--md-sys-color-tertiary, #0284C7)',
  });
  return segments;
}

/** 解析路由状态、出口账号、模型名称及选号决策原因。 */
export function resolveActivityRouteMeta(
  log: ActivityLog,
  identity: ReturnType<typeof parseModelIdentity>,
  extraMetadata?: Record<string, unknown> | null,
  config: AppConfig | null = null,
) {
  const modelRoute = activityModelRoute(log, config);
  const requestedModel =
    typeof identity?.requested_model_id === 'string' ? identity.requested_model_id.trim() : '';
  const responseModel =
    typeof identity?.response_model_id === 'string' ? identity.response_model_id.trim() : '';

  const rawStrategy = (log.routing_strategy || '').trim().toUpperCase();
  const strategy =
    rawStrategy === 'SWRR' ? 'ROUND_ROBIN' : rawStrategy || (log.is_relayed ? 'FAILOVER_RELAY' : '');
  const isDifferentAccount =
    !!log.routed_account_email &&
    !!log.host_account_email &&
    log.routed_account_email !== log.host_account_email;
  const routeStatusKey =
    strategy === 'RESET_FIRST'
      ? isDifferentAccount
        ? 'activityDetailStatusExpiring'
        : 'activityDetailStatusDirect'
      : strategy === 'FAILOVER_RELAY'
        ? isDifferentAccount
          ? 'activityDetailStatusRelayed'
          : 'activityDetailStatusDirect'
        : strategy === 'ROUND_ROBIN'
          ? 'activityDetailStatusRoundRobin'
          : strategy === 'STICKY_SESSION'
            ? 'activityDetailStatusSticky'
            : 'activityDetailStatusDirect';
  // BYOK 没有账号池调度时，不把“主号稳定响应”这种账号池语义套到服务商转发上。
  const showRouteStatus = Boolean(strategy) || log.is_official_passthrough;
  const accountEmail = log.routed_account_email || log.host_account_email;
  const decisionReasonText =
    extraMetadata !== undefined
      ? typeof extraMetadata?.decision_reason === 'string'
        ? extraMetadata.decision_reason.trim()
        : ''
      : activityRoutingReason(log);

  return {
    modelRoute,
    byokDiagnostics: extraMetadata?.byok_diagnostics,
    requestedFast: identity?.requested_service_tier === 'priority' || identity?.requested_service_tier === 'fast',
    reportedTier: identity?.response_service_tier,
    requestedModel,
    responseModel,
    strategy,
    isDifferentAccount,
    routeStatusKey,
    showRouteStatus,
    accountEmail,
    decisionReasonText,
  };
}

/** 构造用于复制与导出的活动详情 JSON 字符串。 */
export function buildActivityExportDoc(log: ActivityLog, payload: ActivityPayload | null): string {
  return JSON.stringify({ log, payload, exported_at: new Date().toISOString() }, null, 2);
}

/** 触发下载活动调用详情 JSON 文件。 */
export function exportActivityDetailJson(log: ActivityLog, payload: ActivityPayload | null): void {
  const blob = new Blob([buildActivityExportDoc(log, payload)], { type: 'application/json' });
  const url = URL.createObjectURL(blob);
  const a = document.createElement('a');
  a.href = url;
  a.download = `activity-${log.id}.json`;
  a.click();
  URL.revokeObjectURL(url);
}

/** 解析请求/响应 Headers JSON 文本为有序键值对；解析失败返回空数组。 */
export function parseHeaderEntries(raw?: string | null): [string, string][] {
  if (!raw || raw.trim() === '') return [];
  try {
    return Object.entries(JSON.parse(raw) as Record<string, unknown>).map(([k, v]) => [
      k,
      typeof v === 'string' ? v : JSON.stringify(v),
    ]);
  } catch {
    return [];
  }
}
