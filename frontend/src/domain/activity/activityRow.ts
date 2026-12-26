import { dictionaryFor, translateMessage } from '../../i18n/lookup.ts';
import { formatTokensExact } from '../../utils/format.ts';
import type { AppConfig, ActivityLog } from '../../types';
import { readableModelName } from '../model/modelDisplayName.ts';
import { requestedModelDisplayName, resolveLogModelIdentity, stripDisplayLevelSuffix } from '../topology/modelIdentity.ts';
import { parseActivityExtraMetadata, parseActivityPurposeDetail } from './activityMetadata.ts';
import { selectionReason } from './activityPresentation.ts';
import { maskActivityTextEmails } from './displayPrivacy.ts';

export { parseActivityPurposeDetail, type ActivityPurposeDetail } from './activityMetadata.ts';
export {
  activityFirstOutputMs,
  activityGenerationTps,
  activityThroughputTps,
  isActivitySpeedEstimated,
} from './activityPresentation.ts';

type ActivityTokenFields = Pick<ActivityLog,
  'total_tokens' | 'input_tokens' | 'output_tokens' | 'reasoning_tokens' |
  'cache_read_tokens' | 'cache_write_tokens' | 'unattributed_tokens'>;

/** 仅用同一次调用的身份与转发记录构造模型链。绑定配置和响应不能补作调用证据。 */
export function activityModelRoute(
  log: ActivityLog,
  config: Pick<AppConfig, 'model_route_variants' | 'provider_model_bindings'> | null,
  identity = resolveLogModelIdentity(log),
) {
  const upstream = identity.upstream_model_id?.trim() || '';
  const response = identity.response_model_id?.trim() || '';
  const requested = requestedModelDisplayName({
    ...identity,
    requested_model_id: identity.requested_model_id || log.model_id,
  }, config);
  return { requested, upstream, response };
}

function normalizeModelSlug(value: string): string {
  return value
    .trim()
    .toLowerCase()
    .replace(/\b(?:extra|x)[ _-]?high\b/g, 'xhigh')
    .replace(/[^a-z0-9/]+/g, '-')
    .replace(/^-+|-+$/g, '');
}

function isEquivalentModelLabel(requested: string, response: string): boolean {
  const respSlug = normalizeModelSlug(response);
  if (!respSlug) return true;
  if (respSlug === normalizeModelSlug(requested)) return true;
  const baseSlug = normalizeModelSlug(stripDisplayLevelSuffix(requested));
  return Boolean(baseSlug) && respSlug === baseSlug;
}

export function visibleActivityResponseModel(
  item: { displayModel: string; modelRoute?: { requested?: string | null; response?: string | null } | null },
): string {
  const response = readableModelName('', item.modelRoute?.response || '', null);
  const requested = item.modelRoute?.requested;
  return requested && response && !isEquivalentModelLabel(requested, response) &&
    !isEquivalentModelLabel(item.displayModel, response) ? response : '';
}

export function activityRoutingReason(log: ActivityLog, extra = parseActivityExtraMetadata(log.extra_metadata_json)): string {
  const reason = extra?.decision_reason;
  return typeof reason === 'string' ? reason.trim() : '';
}

export function activityTimeParts(timestamp: number, includeDate = false): { time: string; millis: string } {
  if (!Number.isFinite(timestamp) || timestamp <= 0) return { time: '-', millis: '' };
  const date = new Date(timestamp);
  if (Number.isNaN(date.getTime())) return { time: '-', millis: '' };
  const pad = (value: number, length = 2) => String(value).padStart(length, '0');
  const prefix = includeDate
    ? `${pad(date.getFullYear(), 4)}-${pad(date.getMonth() + 1)}-${pad(date.getDate())} ` : '';
  return {
    time: `${prefix}${pad(date.getHours())}:${pad(date.getMinutes())}:${pad(date.getSeconds())}`,
    millis: `.${pad(date.getMilliseconds(), 3)}`,
  };
}

export function activityDuration(ms: number): string {
  if (!Number.isFinite(ms) || ms < 0) return '0 ms';
  if (ms < 1000) return `${ms} ms`;
  if (ms < 60_000) return `${(ms / 1000).toFixed(2)} s`;
  const minutes = Math.floor(ms / 60_000);
  const seconds = Math.floor(ms % 60_000 / 1000);
  return seconds ? `${minutes}m ${seconds}s` : `${minutes}m`;
}

export function activityTotalTokens(log: ActivityTokenFields): number | null {
  if (log.total_tokens != null && log.total_tokens >= 0) return log.total_tokens;
  const parts = [log.input_tokens, log.output_tokens, log.reasoning_tokens,
    log.cache_read_tokens, log.cache_write_tokens, log.unattributed_tokens]
    .filter((value): value is number => value != null && Number.isFinite(value) && value >= 0);
  return parts.length ? parts.reduce((sum, value) => sum + value, 0) : null;
}

export function activityContextTokens(log: Partial<Pick<ActivityTokenFields, 'input_tokens' | 'cache_read_tokens' | 'cache_write_tokens'>>): number | null {
  const parts = [log.input_tokens, log.cache_read_tokens, log.cache_write_tokens]
    .filter((value): value is number => value != null && Number.isFinite(value) && value >= 0);
  if (!parts.length) return null;
  const sum = parts.reduce((acc, value) => acc + value, 0);
  return sum > 0 ? sum : null;
}

/** 提示词缓存命中率百分比（0~100）；未上报输入或缓存字段、或分母为 0 时返回 null。 */
export function activityCacheHitPercent(
  log: Pick<ActivityTokenFields, 'input_tokens' | 'cache_read_tokens' | 'cache_write_tokens'>,
): number | null {
  const input = log.input_tokens;
  const read = log.cache_read_tokens;
  const write = log.cache_write_tokens ?? 0;
  if (input == null || !Number.isFinite(input) || input < 0) return null;
  if (read == null || !Number.isFinite(read) || read < 0) return null;
  if (!Number.isFinite(write) || write < 0) return null;
  const denom = input + read + write;
  if (denom <= 0) return null;
  return Math.max(0, Math.min(100, (read / denom) * 100));
}

export function activityTokenLabel(total: number): string {
  return total < 1000 ? String(total) : `${Math.round(total / 100) / 10}k`;
}

export function activityTokenTooltip(log: ActivityTokenFields, total: number | null, language?: string): string {
  const s = dictionaryFor(language);
  const ctx = activityContextTokens(log);
  const items = [
    ...(ctx != null ? [`${s.activityDetailContextTokens}: ${formatTokensExact(ctx, language)}`] : []),
    `${s.quotaValueSpectrumInput}: ${formatTokensExact(log.input_tokens, language)}`,
    `${s.quotaValueSpectrumOutput}: ${formatTokensExact(log.output_tokens, language)}`,
    `${s.activityTokenReasoning}: ${formatTokensExact(log.reasoning_tokens, language)}`,
    `${s.usageWbDimCacheRead}: ${formatTokensExact(log.cache_read_tokens, language)}`,
  ];
  if (log.cache_write_tokens != null) items.push(`${s.activityCacheWriteLabel}: ${formatTokensExact(log.cache_write_tokens, language)}`);
  if (log.unattributed_tokens != null) items.push(`${s.usageWbDimUnattributed}: ${formatTokensExact(log.unattributed_tokens, language)}`);
  const input = log.input_tokens;
  const read = log.cache_read_tokens;
  const write = log.cache_write_tokens ?? 0;
  if (input != null && input >= 0 && read != null && read >= 0 && write >= 0 && input + read + write > 0) {
    const ratio = read / (input + read + write) * 100;
    items.push(`${s.activityDetailCacheHitRate}: ${Math.round(ratio * 10) / 10}%`);
  }
  items.push(`${s.activityTokenTotal}: ${formatTokensExact(total, language)}`);
  return items.join('\n');
}

export function activityCost(
  log: ActivityLog,
  language?: string,
  extra = parseActivityExtraMetadata(log.extra_metadata_json),
): { label: string; tooltip: string } | null {
  const cost = extra?.cost_usd;
  if (!extra?.pricing_matched || typeof cost !== 'number' || !Number.isFinite(cost) || cost <= 0) return null;
  const lower = extra.cost_lower_bound === true;
  const rounded = lower ? Math.floor(cost * 1000) / 1000 : Math.round(cost * 1000) / 1000;
  const label = rounded === 0 ? '<$0.001' : `${lower ? '≥' : '≈'}$${rounded.toFixed(3)}`;
  const s = dictionaryFor(language);
  const tooltip = lower ? `${s.activityCostEstimate}\n${s.activityCostLowerBound}` : s.activityCostEstimate;
  return { label, tooltip };
}

/**
 * 账号调度徽标 Tooltip 文案（1:1 对齐中枢模块 TopologyTickerBar 的调度浮层规范）
 */
export function formatDispatchAccountTooltip({
  language,
  relayed,
  hostAccount,
  servingAccount,
  showServing,
  strategyLabel,
  reason,
}: {
  language?: string;
  relayed: boolean;
  hostAccount?: string | null;
  servingAccount?: string | null;
  showServing: boolean;
  strategyLabel?: string | null;
  reason?: string | null;
}): string {
  const s = dictionaryFor(language);
  const showReason = Boolean(reason) && (relayed || reason !== strategyLabel);
  return [
    relayed ? s.activityRelayedDispatch : '',
    relayed && hostAccount ? `${s.activityDetailHostAccount}: ${hostAccount}` : '',
    showServing ? `${s.activityServingAccount}: ${servingAccount}` : '',
    strategyLabel ? `${s.activityDispatchStrategy}: ${strategyLabel}` : '',
    showReason ? `${s.activitySelectionReason}: ${reason}` : '',
  ].filter(Boolean).join('\n');
}

export function activityAccountTooltip(
  log: ActivityLog,
  strategyLabel?: string | null,
  language?: string,
  displayEmailFn: (email: string) => string = (email) => email,
  isPrivacy = false,
  rawReason = activityRoutingReason(log),
): string {
  const hostAccount = log.host_account_email ? displayEmailFn(log.host_account_email) : '';
  const accountDisplay = log.routed_account_email ? displayEmailFn(log.routed_account_email) : '';
  const target = accountDisplay || hostAccount;
  const reasonText = target ? selectionReason(rawReason, target, language) : '';
  const reason = isPrivacy ? maskActivityTextEmails(reasonText, true) : reasonText;

  const hasDifferentHost = Boolean(hostAccount && accountDisplay && hostAccount !== accountDisplay);
  return formatDispatchAccountTooltip({
    language,
    relayed: hasDifferentHost,
    hostAccount,
    servingAccount: accountDisplay,
    showServing: hasDifferentHost || Boolean(accountDisplay),
    strategyLabel,
    reason,
  });
}

/** 结构化上下文压缩指标（包含前后对比与人类可读标签）。 */
interface ActivityCompressionMetrics {
  beforeTokens: number | null;
  afterTokens: number | null;
  summaryTokens: number | null;
  savedTokens: number | null;
  reductionPercent: number | null;
  isEstimatedBefore: boolean;
  isTask: boolean;
  justHappened: boolean;
  summaryLabel: string;
  tooltip: string;
}

/** 解析活动记录中的上下文压缩前后 Token 变化指标。 */
export function activityCompressionMetrics(
  log: Pick<ActivityLog, 'compression_state' | 'checkpoint_index' | 'extra_metadata_json'> &
    Partial<ActivityTokenFields>,
  language?: string,
  detail = parseActivityPurposeDetail(log),
): ActivityCompressionMetrics | null {
  const state = (log.compression_state || '').trim().toLowerCase();
  const isTask = state === 'compression_task';
  const justHappened = detail?.compressionJustHappened === true;

  let beforeTokens: number | null = detail?.compressionBeforeTokens ?? null;
  if (isTask && beforeTokens == null) {
    // 兼容历史存量压缩任务：若当时尚未记录 before 字段，使用该行自身上下文 Token 兜底
    beforeTokens = activityContextTokens(log);
  }

  const afterTokens: number | null =
    detail?.compressionAfterTokens ??
    (justHappened ? activityContextTokens(log) : null);

  if (beforeTokens == null && !isTask && !justHappened) {
    return null;
  }

  const summaryTokens: number | null =
    detail?.compressionSummaryTokens ??
    (isTask && typeof log.output_tokens === 'number' && log.output_tokens > 0 ? log.output_tokens : null);

  const savedTokens: number | null =
    detail?.compressionSavedTokens ??
    (beforeTokens != null && afterTokens != null ? Math.max(0, beforeTokens - afterTokens) : null);

  const reductionPercent: number | null =
    beforeTokens != null && beforeTokens > 0 && afterTokens != null && afterTokens <= beforeTokens
      ? Math.round(((beforeTokens - afterTokens) / beforeTokens) * 100)
      : null;

  const isEstimatedBefore = detail?.compressionBeforeEstimated === true;

  let summaryLabel = '';
  if (beforeTokens != null && afterTokens != null) {
    const change = `${activityTokenLabel(beforeTokens)} → ${activityTokenLabel(afterTokens)}`;
    summaryLabel = reductionPercent != null ? `${change} (-${reductionPercent}%)` : change;
  } else if (beforeTokens != null) {
    const before = activityTokenLabel(beforeTokens);
    summaryLabel = summaryTokens != null && summaryTokens > 0
      ? translateMessage(language, 'activityCompressionSummary', { before, summary: activityTokenLabel(summaryTokens) })
      : translateMessage(language, 'activityCompressionWaiting', { before });
  }

  const tooltipLines: string[] = [];
  if (beforeTokens != null) {
    tooltipLines.push(translateMessage(language,
      isEstimatedBefore ? 'activityCompressionBeforeEstimated' : 'activityCompressionBefore',
      { count: beforeTokens.toLocaleString(language), rawCount: beforeTokens },
    ));
  }
  if (afterTokens != null) {
    tooltipLines.push(translateMessage(language, 'activityCompressionAfter', { count: afterTokens.toLocaleString(language), rawCount: afterTokens }));
  }
  if (savedTokens != null && savedTokens > 0) {
    const count = savedTokens.toLocaleString(language);
    tooltipLines.push(reductionPercent != null
      ? translateMessage(language, 'activityCompressionReduction', { count, rawCount: savedTokens, percent: reductionPercent })
      : translateMessage(language, 'activityCompressionSaved', { count, rawCount: savedTokens }));
  }
  if (summaryTokens != null && summaryTokens > 0) {
    tooltipLines.push(translateMessage(language, 'activityCompressionOutput', { count: summaryTokens.toLocaleString(language), rawCount: summaryTokens }));
  }
  if (detail?.compressionTaskLogId) {
    tooltipLines.push(`${dictionaryFor(language).activityDetailCompressionLinkedTask}: ${detail.compressionTaskLogId}`);
  }

  return {
    beforeTokens,
    afterTokens,
    summaryTokens,
    savedTokens,
    reductionPercent,
    isEstimatedBefore,
    isTask,
    justHappened,
    summaryLabel,
    tooltip: tooltipLines.join('\n'),
  };
}
