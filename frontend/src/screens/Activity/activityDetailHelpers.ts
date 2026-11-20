import type { ActivityLog, ActivityPayload, AppConfig, SessionItem } from '../../types';
import type { OfficialCatalogSnapshot } from '../../mygo';
import type { StatusBadgeVariant } from '../../components/StatusBadge';
import { DEFAULT_GATEWAY_PORT } from '../../utils/gatewayPort';
import { resolveToolActionLabel } from '../../utils/actionLabels.ts';
import { parseContextBreakdownFromMetadata, resolveContextUsage } from '../../utils/contextBreakdown';
import { resolveModelContextProfile } from '../../utils/modelContextWindow';
import { identityDisplayName, parseModelIdentity } from '../Overview/types';
import {
  activityCompressionMetrics,
  activityContextTokens,
  activityCost,
  activityRoutingReason,
  activityTotalTokens,
  parseActivityPurposeDetail,
} from './activityRow';
import { parseCompressionState } from './endpointClassifier';

/** 超长报文渲染保护阈值（1:1 对齐 CMP ActivityDetailPayloadBlocks 的 MAX_SAFE_RENDER_CHARS）。 */
export const MAX_SAFE_RENDER_CHARS = 24_000;

/** cURL 中请求体命令行长度上限：超过则改用 --data @-（避免命令行过长）。 */
export const MAX_INLINE_BODY_CHARS = 2000;

/** error_source 语义中文化（1:1 对齐 CMP ErrorSource 的展示口径）。 */
export const ERROR_SOURCE_LABELS: Record<string, string> = {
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
export const ERROR_SOURCE_KEYS: Record<string, string> = {
  UPSTREAM_RESPONSE: 'activityErrorSourceUpstreamResponse',
  UPSTREAM_TRANSPORT: 'activityErrorSourceUpstreamTransport',
  UPSTREAM_PROTOCOL: 'activityErrorSourceUpstreamProtocol',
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

/** cURL 请求头黑名单（1:1 对齐 CMP CurlCommandGenerator 的 skip 集）。 */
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
 * 组装可离线复现的 cURL 命令（1:1 对齐 CMP CurlCommandGenerator）：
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

/** 空值用 `—`，其余用千分位（与 CMP `formatTokens` 的缺失语义一致）。 */
export function formatTokens(value?: number | null): string {
  return value == null || value < 0 ? '—' : value.toLocaleString('en-US');
}

export type ActivityLabelLookup = (key: string, fallback: string) => string;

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

/** 计算缓存命中率：分母含缓存写入（1:1 对齐 CMP calculateCacheHitRate）。 */
export function calculateActivityCacheHitRate(log: ActivityLog): number | null {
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
  const displayContextTokens = activityContextTokens(log);
  const identity = parseModelIdentity(log.model_identity_json);
  const contextProfile = resolveModelContextProfile(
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
  const savedBreakdown = parseContextBreakdownFromMetadata(log.extra_metadata_json);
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

const COMPRESSION_KEYS: Record<string, string> = {
  compression_task: 'activityContextCompressionTaskDesc',
  prompt_optimize: 'activityContextPromptOptimizeDesc',
  compressed: 'activityContextCompressedDesc',
  title_generation: 'activityContextTitleGenDesc',
  chapter_title: 'activityContextChapterTitleDesc',
  terminal_classifier: 'activityContextTerminalClassifierDesc',
  web_search: 'activityContextWebSearchDesc',
  none: 'activityContextNormal',
};

/** 解析调用用途、触发原因、处理对象、判定结论与上下文压缩展示数据。 */
export function resolveActivityPurposeMeta(
  log: ActivityLog,
  storeSessions: SessionItem[],
  en: boolean,
  label: ActivityLabelLookup,
) {
  const purpose = parseActivityPurposeDetail(log);
  const compressionMetrics = activityCompressionMetrics(log, en);
  const compression = parseCompressionState(log.compression_state);
  const sessionLookupId = (log.session_id || purpose?.parentSessionId || '').trim();
  const sessionTitle =
    log.session_title?.trim() ||
    (sessionLookupId ? storeSessions.find((item) => item.id === sessionLookupId)?.title?.trim() : '') ||
    '';

  const isStudioTitleGen =
    compression === 'title_generation' &&
    (purpose?.subtype === 'studio_session_title' ||
      Boolean(purpose?.titleGenerationOperationId) ||
      (log.path || '').trim().replace(/^\/+/, '').toLowerCase() === 'studio/session-title');

  const compressionKey =
    compression === 'agent_monitoring'
      ? purpose?.isSecondReview
        ? 'activityContextAgentReviewDesc'
        : 'activityContextAgentMonitoringDesc'
      : isStudioTitleGen
        ? 'activityContextStudioTitleGenDesc'
        : COMPRESSION_KEYS[compression] ?? 'activityContextNormal';
  const fallbackCompressionText =
    compression === 'agent_monitoring'
      ? (purpose?.isSecondReview ? '工具安全复审 (二级校验)' : '工具安全审查 (后台护栏)')
      : isStudioTitleGen
        ? (en ? 'Auxiliary Model Call for Session Title Generation' : '会话标题生成辅助模型调用')
        : compression === 'chapter_title'
          ? '对话章节标题生成'
          : '完整上下文';
  const compressionText =
    label(compressionKey, fallbackCompressionText) +
    ((compression === 'compressed' || compression === 'compression_task') && log.checkpoint_index != null
      ? ` [#${log.checkpoint_index}]`
      : '');

  let purposeTriggerReason = '';
  if (compression === 'agent_monitoring') {
    const base = purpose?.pendingTool
      ? (en
          ? `Triggered before calling ${purpose.pendingTool}`
          : `主代理准备调用 ${purpose.pendingTool} 前自动触发护栏评估`)
      : (en ? 'Background tool safety evaluation' : '后台安全护栏自动触发');
    purposeTriggerReason =
      purpose?.stepNumber != null
        ? `${base} · ${en ? `Step #${purpose.stepNumber}` : `步 #${purpose.stepNumber}`}`
        : base;
  } else if (compression === 'prompt_optimize') {
    purposeTriggerReason = label('activityPromptOptimizeTrigger', en ? 'Prompt optimization initiated from this session' : '由当前会话发起的提示词优化');
  } else if (isStudioTitleGen) {
    purposeTriggerReason = label('activitySessionTitleTrigger', en ? 'Session title generation initiated from this session' : '由当前会话发起的会话标题生成');
  } else if (compression === 'title_generation') {
    purposeTriggerReason = en ? 'Automatic naming after first conversation turn' : '新会话首轮完成后自动生成标题';
  } else if (compression === 'chapter_title') {
    purposeTriggerReason = en ? 'Automatic chapter naming for trajectory segment' : '对话阶段片段自动提取章节标题';
  } else if (compression === 'compression_task') {
    purposeTriggerReason = en ? 'Checkpointer context summarization task' : '对话达到阈值时触发 Checkpointer 上下文压缩';
  } else if (compression === 'web_search') {
    purposeTriggerReason = en ? 'Background search engine query for assistant' : '辅助主代理执行的后台搜索引擎检索';
  } else if (compression === 'terminal_classifier') {
    purposeTriggerReason = en ? 'Detect whether terminal command awaits stdin' : '检测终端命令是否在等待交互输入';
  }

  const inspectTargetText = purpose?.pendingTool
    ? purpose.pendingTarget
      ? `${purpose.pendingTool} (${purpose.pendingTarget})`
      : purpose.pendingTool
    : purpose?.pendingTarget || purpose?.stepTitle || '';

  let verdictText = '';
  if (compression === 'agent_monitoring' && purpose?.severity != null) {
    const outcome = purpose.severity <= 3 ? (en ? 'Passed' : '通过') : (en ? 'Needs review' : '需确认');
    verdictText = [
      outcome,
      `${en ? 'Risk' : '风险'} ${purpose.severity}/10`,
      purpose.confidence != null ? `${en ? 'Confidence' : '置信度'} ${purpose.confidence}/10` : '',
    ]
      .filter(Boolean)
      .join(' · ');
  } else if (compression === 'terminal_classifier' && purpose?.verdict) {
    verdictText = purpose.verdict;
  }

  const showPurposeSection =
    compression === 'agent_monitoring' ||
    compression === 'chapter_title' ||
    compression === 'title_generation' ||
    compression === 'web_search' ||
    compression === 'terminal_classifier' ||
    compression === 'compression_task' ||
    compression === 'prompt_optimize' ||
    Boolean(compressionMetrics) ||
    Boolean(purpose?.subagentTask) ||
    Boolean(purpose?.pendingTarget);

  const toolName = (log.tool_call_name || '').trim();
  const actionText = toolName ? `${resolveToolActionLabel(toolName, en)} (${toolName})` : '';

  return {
    purpose,
    compressionMetrics,
    sessionTitle,
    compression,
    isStudioTitleGen,
    compressionText,
    purposeTriggerReason,
    inspectTargetText,
    verdictText,
    showPurposeSection,
    toolName,
    actionText,
  };
}

/** 解析路由状态、出口账号、模型名称及选号决策原因。 */
export function resolveActivityRouteMeta(
  log: ActivityLog,
  identity: ReturnType<typeof parseModelIdentity>,
  extraMetadata?: Record<string, unknown> | null,
) {
  const targetModel = identityDisplayName(identity).trim() || (log.model_id || '').trim();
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
            : strategy === 'MODEL_DISPATCH'
              ? 'activityDetailStatusModelDispatch'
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
    targetModel,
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
