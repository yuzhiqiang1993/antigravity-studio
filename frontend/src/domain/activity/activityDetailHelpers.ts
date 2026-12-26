import { interpolateMessage, translateMessage } from '../../i18n/lookup.ts';
import type { I18nDictionary, I18nKey } from '../../i18n/types.ts';
import type { ActivityLog, ActivityPayload } from '../../types';
import type { ModelContextConfigSlice } from '../model/contextWindow';
import { canonicalAccountPoolStrategy } from '../quota/accountPoolStrategy.ts';
import type { OfficialCatalogSnapshot } from '../../types/ipc';
import type { StatusBadgeVariant } from '../../components/ui/StatusBadge';
import { DEFAULT_GATEWAY_PORT, formatGatewayOrigin } from '../../utils/gatewayPort.ts';
import { parseContextBreakdownFromMetadata, recordedContextProfile, resolveContextUsage } from '../model/contextBreakdown.ts';
import { resolveModelContextProfile } from '../model/contextWindow.ts';
import { parseModelIdentity, resolveLogModelIdentity } from '../topology/modelIdentity.ts';
import {
  activityContextTokens,
  activityCost,
  activityModelRoute,
  activityRoutingReason,
  activityTotalTokens,
} from './activityRow.ts';
import { parseActivityExtraMetadata } from './activityMetadata.ts';
import { resolveActivityPurposeMeta } from './activityPurposeMeta.ts';

export { parseActivityExtraMetadata, resolveActivityPurposeMeta };

/** 超长报文渲染保护阈值。 */
export const MAX_SAFE_RENDER_CHARS = 24_000;

/** cURL 中请求体命令行长度上限：超过则改用 --data @-（避免命令行过长）。 */
const MAX_INLINE_BODY_CHARS = 2000;

/** 包含历史日志中的 TRANSPORT、PROTOCOL 与 TIMEOUT。 */
export const ERROR_SOURCE_KEYS = new Map<string, I18nKey>([
  ['UPSTREAM_AUTH', 'activityErrorSourceUpstreamAuth'],
  ['UPSTREAM_TIMEOUT', 'activityErrorSourceTimeout'],
  ['UPSTREAM_RESPONSE', 'activityErrorSourceUpstreamResponse'],
  ['UPSTREAM_TRANSPORT', 'activityErrorSourceUpstreamTransport'],
  ['UPSTREAM_PROTOCOL', 'activityErrorSourceUpstreamProtocol'],
  ['ACCOUNT_POOL_PREFLIGHT', 'activityErrorSourceAccountPoolPreflight'],
  ['STUDIO_ADAPTER', 'activityErrorSourceStudioAdapter'],
  ['STUDIO_PROXY', 'activityErrorSourceStudioProxy'],
  ['REQUEST_CANCELLED', 'activityRequestCancelled'],
  ['DOWNSTREAM_TRANSPORT', 'activityErrorSourceDownstreamTransport'],
  ['TRANSPORT', 'activityErrorSourceTransport'],
  ['PROTOCOL', 'activityErrorSourceProtocol'],
  ['TIMEOUT', 'activityErrorSourceTimeout'],
]);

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
 * 组装可离线复现的 cURL 命令：
 * 本地代理地址 + 原始方法与路径 + 脱敏后的请求头 + 请求体。
 */
export function buildCurlCommand(log: ActivityLog, payload: ActivityPayload | null, language?: string): string {
  const url = `${formatGatewayOrigin(DEFAULT_GATEWAY_PORT)}${log.path || ''}`;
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
      parts.push(translateMessage(language, 'activityCurlBodyOmitted', { count: body.length }));
      parts.push(`--data @-`);
    } else {
      parts.push(`--data-raw ${shellQuote(body)}`);
    }
  }
  return parts.join(' \\\n  ');
}

export const SURFACE_CARD = 'var(--md-sys-color-surface)';
export const SURFACE_SUNKEN = 'var(--md-sys-color-surface-container-lowest)';
export const OUTLINE = 'var(--md-sys-color-outline-variant)';
export const TEXT_PRIMARY = 'var(--studio-text-primary)';
export const TEXT_SECONDARY = 'var(--studio-text-secondary)';
export const TEXT_TERTIARY = 'var(--studio-text-tertiary)';

import { formatTokensExact } from '../../utils/format.ts';

/** 空值用 `—`，其余用千分位。 */
export const formatTokens = formatTokensExact;

interface ActivityStatusMeta {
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
  s: I18nDictionary,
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
    ? s.activityPending
    : isCancelled
      ? s.activityRequestCancelled
      : isBodyError
        ? `${s.activityStatusFailed}${statusCode > 0 ? ` (${statusCode})` : ''}`
        : String(statusCode);
  const errorMessage =
    log.error_message ||
    (statusCode >= 400 ? interpolateMessage(s.activityDetailStatus, { code: statusCode }) : '');
  const errorTone = isCancelled
    ? TEXT_SECONDARY
    : 'var(--studio-text-error)';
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

const retryLabels = new Map<string, I18nKey>([
  ['historical_media', 'activityRetryMedia'],
  ['thought_signature', 'activityRetrySignature'],
  ['unsupported_parameters', 'activityRetryParameters'],
  ['tool_correction', 'activityRetryTool'],
]);
const resetLabels = new Map<string, I18nKey>([
  ['rewind', 'activityPrefixRewind'],
  ['history_reset', 'activityPrefixReset'],
  ['system_shift', 'activityPrefixSystemReset'],
  ['update_limit', 'activityPrefixUpdateLimit'],
  ['capability_changed', 'activityPrefixCapability'],
]);

/** 只展示已知的原因和计数，不渲染日志中的自由文本。 */
export function resolveByokDiagnostics(raw: unknown, s: I18nDictionary) {
  if (!raw || typeof raw !== 'object') return null;
  const d = raw as Record<string, unknown>;
  const count = (n: unknown): n is number => typeof n === 'number' && Number.isSafeInteger(n) && n >= 0;
  if (!count(d.post_attempts) || !d.post_attempts || !count(d.generations) || !count(d.usage_reports)) return null;
  const attempts = interpolateMessage(s.activityByokCounts, {
    posts: d.post_attempts, rounds: d.generations, reports: d.usage_reports,
  });
  const reasons: string[] = [];
  if (Array.isArray(d.retry_reasons)) {
    for (const reason of d.retry_reasons) {
      const key = retryLabels.get(reason);
      if (key) reasons.push(s[key]);
    }
  }
  const changes: string[] = [];
  if (d.prefix && typeof d.prefix === 'object') {
    const p = d.prefix as Record<string, unknown>;
    if (p.first === true) changes.push(s.activityPrefixFirst);
    if (p.mode_changed === true) changes.push(s.activityPrefixMode);
    if (p.system_changed === true) changes.push(s.activityPrefixSystem);
    const declChanged = p.tool_declarations_changed === true;
    const permChanged = p.tool_permissions_changed === true;
    if (declChanged && permChanged) {
      changes.push(s.activityPrefixTools);
    } else if (declChanged) {
      changes.push(s.activityPrefixToolDecls);
    } else if (permChanged) {
      changes.push(s.activityPrefixToolPerms);
    } else if (p.tools_changed === true) {
      changes.push(s.activityPrefixTools);
    }
    if (p.shortened === true) changes.push(s.activityPrefixShorter);
    const reset = typeof p.reset_reason === 'string' && resetLabels.get(p.reset_reason);
    if (reset) changes.push(s[reset]);
    if (count(p.matched) && count(p.compared) && p.compared > 0 && p.matched <= p.compared) {
      changes.push(interpolateMessage(s.activityPrefixMatch, { matched: p.matched, compared: p.compared }));
    }
  }
  return { attempts, reasons: reasons.join(' → '), prefix: changes.join(' · ') };
}

/** 计算缓存命中率：分母含缓存写入；多轮工具纠偏仅统计已回报缓存的轮次。 */
export function calculateActivityCacheHitRate(
  log: ActivityLog,
  identity = parseModelIdentity(log.model_identity_json),
): number | null {
  const generations = identity?.generations;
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
  appConfig: ModelContextConfigSlice | null,
  officialCatalog: OfficialCatalogSnapshot | null,
  language: string,
  extraMetadata = parseActivityExtraMetadata(log.extra_metadata_json),
) {
  const cost = activityCost(log, language, extraMetadata);
  const displayTotalTokens = activityTotalTokens(log);
  const identity = parseModelIdentity(log.model_identity_json);
  const savedBreakdown = parseContextBreakdownFromMetadata(extraMetadata);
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
  const savingsUsd = typeof extraMetadata?.savings_usd === 'number' ? extraMetadata.savings_usd : null;
  const cacheHitRate = calculateActivityCacheHitRate(log, identity);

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

const SPEED_REASON_KEYS = new Map<string, I18nKey>([
  ['single_chunk', 'activitySpeedReasonSingleChunk'],
  ['buffered_burst', 'activitySpeedReasonBufferedBurst'],
  ['non_streaming', 'activitySpeedReasonNonStreaming'],
  ['zero_time_span', 'activitySpeedReasonZeroTimeSpan'],
  ['zero_duration', 'activitySpeedReasonZeroDuration'],
  ['missing_observation', 'activitySpeedReasonMissingObservation'],
  ['insufficient_tokens', 'activitySpeedReasonInsufficientTokens'],
  ['unsupported_content', 'activitySpeedReasonUnsupportedContent'],
]);

export function resolveSpeedReasonText(
  reason: string | null | undefined,
  s: I18nDictionary,
): string {
  if (!reason) return '';
  const key = SPEED_REASON_KEYS.get(reason);
  return key ? s[key] || reason : reason;
}

export function activitySpeedNote(estimated: boolean, generationMs: number | null | undefined, s: I18nDictionary) {
  if (generationMs != null && generationMs > 0) {
    return interpolateMessage(estimated ? s.activitySpeedEstimatedNote : s.activitySpeedExactNote, {
      window: `${(generationMs / 1000).toFixed(3)}s`,
    });
  }
  return estimated ? s.activitySpeedEstimatedNoteNoWindow : s.activitySpeedExactNoteNoWindow;
}

interface ActivityTimingSegment {
  label: string;
  ms: number;
  color: string;
}

const TIMING_WAIT = 'var(--md-sys-color-tertiary)';
const TIMING_DELIVERY = 'var(--md-sys-color-primary)';
const TIMING_FINISH = 'var(--md-sys-color-secondary)';

function timingSegment(label: string, ms: number, color: string): ActivityTimingSegment {
  return { label, ms, color };
}

/** 分解请求总耗时为「首批内容前 / 内容交付 / 收尾」段。 */
export function buildActivityTimingSegments(
  durationMs: number,
  firstTokenMs: number | null,
  generationMs: number | null,
  s: I18nDictionary,
): ActivityTimingSegment[] {
  if (durationMs <= 0) return [];

  const wait = s.activityTimingWait;
  const delivery = s.activityTimingDelivery;
  const hasWait = firstTokenMs != null && firstTokenMs > 0 && firstTokenMs < durationMs;
  const hasDelivery = generationMs != null && generationMs > 0 && hasWait &&
    firstTokenMs + generationMs <= durationMs;
  if (hasDelivery) {
    const rest = durationMs - firstTokenMs - generationMs;
    return [
      timingSegment(wait, firstTokenMs, TIMING_WAIT),
      timingSegment(delivery, generationMs, TIMING_DELIVERY),
      ...(rest > 0 ? [timingSegment(s.activityTimingFinish, rest, TIMING_FINISH)] : []),
    ];
  }
  if (hasWait) {
    return [
      timingSegment(wait, firstTokenMs, TIMING_WAIT),
      timingSegment(delivery, durationMs - firstTokenMs, TIMING_DELIVERY),
    ];
  }
  return [timingSegment(s.activityTimingEndToEnd, durationMs, TIMING_WAIT)];
}

/** 解析路由状态、出口账号、模型名称及选号决策原因。 */
export function resolveActivityRouteMeta(
  log: ActivityLog,
  identity: ReturnType<typeof parseModelIdentity>,
  extraMetadata?: Record<string, unknown> | null,
  config: ModelContextConfigSlice | null = null,
) {
  const routeIdentity = extraMetadata === undefined ? undefined : resolveLogModelIdentity(log, extraMetadata, identity);
  const modelRoute = activityModelRoute(log, config, routeIdentity);
  const requestedModel =
    typeof identity?.requested_model_id === 'string' ? identity.requested_model_id.trim() : '';
  const responseModel =
    typeof identity?.response_model_id === 'string' ? identity.response_model_id.trim() : '';

  const rawStrategy = canonicalAccountPoolStrategy(log.routing_strategy);
  const strategy = rawStrategy || (log.is_relayed ? 'FAILOVER_RELAY' : '');
  const isDifferentAccount =
    !!log.routed_account_email &&
    !!log.host_account_email &&
    log.routed_account_email !== log.host_account_email;
  const sameAccountStatus: Partial<Record<string, I18nKey>> = {
    ROUND_ROBIN: 'activityDetailStatusRoundRobin',
    STICKY_SESSION: 'activityDetailStatusSticky',
  };
  const differentAccountStatus: Partial<Record<string, I18nKey>> = {
    RESET_FIRST: 'activityDetailStatusExpiring',
    FAILOVER_RELAY: 'activityDetailStatusRelayed',
  };
  const routeStatusKey = (isDifferentAccount ? differentAccountStatus[strategy] : undefined)
    ?? sameAccountStatus[strategy]
    ?? 'activityDetailStatusDirect';
  // BYOK 没有账号池调度时，不把“主号稳定响应”这种账号池语义套到服务商转发上。
  const showRouteStatus = Boolean(strategy) || log.is_official_passthrough;
  const accountEmail = log.routed_account_email || log.host_account_email;
  const decisionReasonText = activityRoutingReason(log, extraMetadata);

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
