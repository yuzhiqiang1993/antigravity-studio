import type { AppConfig, ActivityLog } from '../../types';
import { readableModelName } from '../model/modelDisplayName';
import { requestedModelDisplayName, parseModelIdentity, stripDisplayLevelSuffix } from '../topology/types';
import { selectionReason } from './activityPresentation';
import { maskActivityTextEmails } from './displayPrivacy';

export {
  activityFirstOutputMs,
  activityGenerationTps,
  activityThroughputTps,
  isActivitySpeedEstimated,
  medianOfNumbers,
  pickPrimarySplitP50Tps,
} from './activityPresentation';

type ActivityTokenFields = Pick<ActivityLog,
  'total_tokens' | 'input_tokens' | 'output_tokens' | 'reasoning_tokens' |
  'cache_read_tokens' | 'cache_write_tokens' | 'unattributed_tokens'>;

/** 仅用同一次调用的身份与转发记录构造模型链。绑定配置和响应不能补作调用证据。 */
export function activityModelRoute(log: ActivityLog, config: Pick<AppConfig, 'model_route_variants' | 'provider_model_bindings'> | null) {
  const identity = { ...parseModelIdentity(log.extra_metadata_json), ...parseModelIdentity(log.model_identity_json) };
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

export function activityRoutingReason(log: ActivityLog): string {
  if (!log.extra_metadata_json) return '';
  try {
    const reason = JSON.parse(log.extra_metadata_json)?.decision_reason;
    return typeof reason === 'string' ? reason.trim() : '';
  } catch {
    return '';
  }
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

export function activityTokenTooltip(log: ActivityTokenFields, total: number | null, en = false): string {
  const value = (count: number | null) => count == null || count < 0 ? '—' : count.toLocaleString('en-US');
  const ctx = activityContextTokens(log);
  const items = [
    ...(ctx != null ? [`${en ? 'Context (Ctx)' : '上下文 (Ctx)'}: ${value(ctx)}`] : []),
    `${en ? 'Input' : '输入'}: ${value(log.input_tokens)}`,
    `${en ? 'Output' : '输出'}: ${value(log.output_tokens)}`,
    `${en ? 'Reasoning' : '思考'}: ${value(log.reasoning_tokens)}`,
    `${en ? 'Cache read' : '缓存读取'}: ${value(log.cache_read_tokens)}`,
  ];
  if (log.cache_write_tokens != null) items.push(`${en ? 'Cache write' : '缓存写入'}: ${value(log.cache_write_tokens)}`);
  if (log.unattributed_tokens != null) items.push(`${en ? 'Unattributed' : '未归因'}: ${value(log.unattributed_tokens)}`);
  const input = log.input_tokens;
  const read = log.cache_read_tokens;
  const write = log.cache_write_tokens ?? 0;
  if (input != null && input >= 0 && read != null && read >= 0 && write >= 0 && input + read + write > 0) {
    const ratio = read / (input + read + write) * 100;
    items.push(`${en ? 'Cache hit' : '缓存命中率'}: ${Math.round(ratio * 10) / 10}%`);
  }
  items.push(`${en ? 'Total' : '总计'}: ${value(total)}`);
  return items.join('\n');
}

export function activityCost(log: ActivityLog, en = false): { label: string; tooltip: string } | null {
  if (!log.extra_metadata_json) return null;
  try {
    const extra = JSON.parse(log.extra_metadata_json);
    if (!extra?.pricing_matched || !Number.isFinite(extra.cost_usd) || extra.cost_usd <= 0) return null;
    const lower = extra.cost_lower_bound === true;
    const rounded = lower ? Math.floor(extra.cost_usd * 1000) / 1000 : Math.round(extra.cost_usd * 1000) / 1000;
    const label = rounded === 0 ? '<$0.001' : `${lower ? '≥' : '≈'}$${rounded.toFixed(3)}`;
    const tooltip = [
      en ? 'Estimated from the local price catalog; not an actual bill.' : '按本地价格目录估算，不代表实际账单。',
      ...(lower ? [en ? 'Only known costs are included.' : '仅展示已知费用下限。'] : []),
    ].join('\n');
    return { label, tooltip };
  } catch {
    return null;
  }
}

/**
 * 账号调度徽标 Tooltip 文案（1:1 对齐中枢模块 TopologyTickerBar 的调度浮层规范）
 */
export function activityAccountTooltip(
  log: ActivityLog,
  strategyLabel?: string | null,
  en = false,
  displayEmailFn: (email: string) => string = (email) => email,
  isPrivacy = false,
): string {
  const hostAccount = log.host_account_email ? displayEmailFn(log.host_account_email) : '';
  const accountDisplay = log.routed_account_email ? displayEmailFn(log.routed_account_email) : '';
  const rawReason = activityRoutingReason(log);
  const target = accountDisplay || hostAccount;
  const reasonText = target ? selectionReason(rawReason, target, en) : '';
  const reason = isPrivacy ? maskActivityTextEmails(reasonText, true) : reasonText;

  const hasDifferentHost = Boolean(hostAccount && accountDisplay && hostAccount !== accountDisplay);

  if (hasDifferentHost) {
    return [
      en ? '【Relayed Dispatch】' : '【代跑调度】',
      `${en ? 'Host Account' : '宿主账号'}: ${hostAccount}`,
      `${en ? 'Serving Account' : '承接账号'}: ${accountDisplay}`,
      strategyLabel && `${en ? 'Strategy' : '调度策略'}: ${strategyLabel}`,
      reason && `${en ? 'Reason' : '选号原因'}: ${reason}`,
    ].filter(Boolean).join('\n');
  }

  return [
    accountDisplay && `${en ? 'Serving Account' : '承接账号'}: ${accountDisplay}`,
    strategyLabel && `${en ? 'Strategy' : '调度策略'}: ${strategyLabel}`,
    reason && reason !== strategyLabel && `${en ? 'Reason' : '选号原因'}: ${reason}`,
  ].filter(Boolean).join('\n');
}

export interface ActivityPurposeDetail {
  subtype?: string;
  promptOptimizeOperationId?: string;
  titleGenerationOperationId?: string;
  pendingTool?: string;
  pendingTarget?: string;
  stepNumber?: number;
  stepTitle?: string;
  searchQuery?: string;
  generatedTitle?: string;
  verdict?: string;
  severity?: number;
  confidence?: number;
  reason?: string;
  isSecondReview?: boolean;
  parentSessionId?: string;
  subagentTask?: string;
  subagentTypeName?: string;
  subagentRole?: string;
  subagentRoleBucket?: string;
  subagentPolicyMatch?: string;
  compressionBeforeTokens?: number | null;
  compressionAfterTokens?: number | null;
  compressionSummaryTokens?: number | null;
  compressionSavedTokens?: number | null;
  compressionJustHappened?: boolean;
  compressionBeforeEstimated?: boolean;
  compressionTaskLogId?: string | null;
}

/** 结构化上下文压缩指标（包含前后对比与人类可读标签）。 */
export interface ActivityCompressionMetrics {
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
  en = false,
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
    if (summaryTokens != null && summaryTokens > 0) {
      summaryLabel = en
        ? `Before ${activityTokenLabel(beforeTokens)} · Summary ${activityTokenLabel(summaryTokens)}`
        : `压缩前 ${activityTokenLabel(beforeTokens)} · 摘要 ${activityTokenLabel(summaryTokens)}`;
    } else {
      summaryLabel = en
        ? `Before ${activityTokenLabel(beforeTokens)} · Awaiting next turn`
        : `压缩前 ${activityTokenLabel(beforeTokens)} · 待续接确认`;
    }
  }

  const tooltipLines: string[] = [];
  if (beforeTokens != null) {
    tooltipLines.push(
      en
        ? `Before: ${beforeTokens.toLocaleString()} tokens${isEstimatedBefore ? ' (Estimated from previous turn)' : ''}`
        : `压缩前: ${beforeTokens.toLocaleString()} tokens${isEstimatedBefore ? ' (参考上轮估算)' : ''}`,
    );
  }
  if (afterTokens != null) {
    tooltipLines.push(
      en ? `After: ${afterTokens.toLocaleString()} tokens` : `压缩后: ${afterTokens.toLocaleString()} tokens`,
    );
  }
  if (savedTokens != null && savedTokens > 0) {
    const rateText = reductionPercent != null ? ` (${en ? 'Reduction' : '压缩率'} ${reductionPercent}%)` : '';
    tooltipLines.push(
      en ? `Released: ${savedTokens.toLocaleString()} tokens${rateText}` : `释放上下文: ${savedTokens.toLocaleString()} tokens${rateText}`,
    );
  }
  if (summaryTokens != null && summaryTokens > 0) {
    tooltipLines.push(
      en ? `Summary Output: ${summaryTokens.toLocaleString()} tokens` : `摘要输出: ${summaryTokens.toLocaleString()} tokens`,
    );
  }
  if (detail?.compressionTaskLogId) {
    tooltipLines.push(
      en ? `Task ID: ${detail.compressionTaskLogId}` : `关联压缩任务: ${detail.compressionTaskLogId}`,
    );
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

/** 解析后台与辅助请求在 extra_metadata_json 中携带的结构化用途与结果。 */
export function parseActivityPurposeDetail(
  log: Pick<ActivityLog, 'extra_metadata_json'>,
): ActivityPurposeDetail | null {
  if (!log.extra_metadata_json) return null;
  try {
    const raw = JSON.parse(log.extra_metadata_json);
    if (!raw || typeof raw !== 'object') return null;
    const str = (k: string): string | undefined =>
      typeof raw[k] === 'string' && raw[k].trim() ? raw[k].trim() : undefined;
    const num = (k: string): number | undefined =>
      typeof raw[k] === 'number' && Number.isFinite(raw[k]) ? raw[k] : undefined;

    const detail: ActivityPurposeDetail = {
      subtype: str('purpose_subtype'),
      promptOptimizeOperationId: str('prompt_optimize_operation_id'),
      titleGenerationOperationId: str('title_generation_operation_id'),
      pendingTool: str('pending_tool'),
      pendingTarget: str('pending_target'),
      stepNumber: num('step_number'),
      stepTitle: str('step_title'),
      searchQuery: str('search_query'),
      generatedTitle: str('generated_title'),
      verdict: str('verdict'),
      severity: num('severity'),
      confidence: num('confidence'),
      reason: str('reason'),
      isSecondReview: raw.is_second_review === true ? true : undefined,
      parentSessionId: str('parent_session_id'),
      subagentTask: str('subagent_task'),
      subagentTypeName: str('subagent_type_name'),
      subagentRole: str('subagent_role'),
      subagentRoleBucket: str('subagent_role_bucket'),
      subagentPolicyMatch: str('subagent_policy_match'),
      compressionBeforeTokens: num('compression_before_tokens'),
      compressionAfterTokens: num('compression_after_tokens'),
      compressionSummaryTokens: num('compression_summary_tokens'),
      compressionSavedTokens: num('compression_saved_tokens'),
      compressionJustHappened: raw.compression_just_happened === true ? true : undefined,
      compressionBeforeEstimated: raw.compression_before_estimated === true ? true : undefined,
      compressionTaskLogId: str('compression_task_log_id'),
    };
    const hasAny = Object.values(detail).some((v) => v !== undefined);
    return hasAny ? detail : null;
  } catch {
    return null;
  }
}

/** 格式化列表行中“为什么出现、做了什么”的单行紧凑摘要（统一用 ` · ` 分隔）。 */
export function activityPurposeSummary(
  log: Pick<ActivityLog, 'compression_state' | 'checkpoint_index' | 'is_subagent' | 'extra_metadata_json'> &
      Partial<ActivityTokenFields>,
  en = false,
): string | null {
  const state = (log.compression_state || '').trim().toLowerCase();
  const detail = parseActivityPurposeDetail(log);

  if (state === 'agent_monitoring') {
    const prefix = detail?.isSecondReview ? (en ? 'Re-review' : '复审') : (en ? 'Review' : '审查');
    const target = detail?.pendingTool
      ? detail.pendingTarget
        ? `${detail.pendingTool} (${detail.pendingTarget})`
        : detail.pendingTool
      : detail?.stepTitle;
    const head = target ? `${prefix} ${target}` : null;
    const stepPart = detail?.stepNumber != null ? (en ? `Step #${detail.stepNumber}` : `步 #${detail.stepNumber}`) : null;
    const verdictPart =
      detail?.severity != null
        ? detail.severity <= 3
          ? (en ? `Passed (risk ${detail.severity}/10)` : `通过 (风险 ${detail.severity}/10)`)
          : (en ? `Needs review (risk ${detail.severity}/10)` : `需确认 (风险 ${detail.severity}/10)`)
        : null;
    const parts = [head, stepPart, verdictPart].filter(Boolean);
    return parts.length > 0 ? parts.join(' · ') : (en ? 'Background safety guard evaluation' : '工具安全审查 (后台护栏)');
  }

  if (state === 'prompt_optimize') {
    return en ? 'Prompt optimization model call' : '提示词优化模型调用';
  }

  if (state === 'title_generation') {
    if (detail?.generatedTitle) {
      return `${en ? 'Title: ' : '生成标题：'}${detail.generatedTitle}`;
    }
    if (detail?.subtype === 'studio_session_title' || detail?.titleGenerationOperationId) {
      return en ? 'Session title generation model call' : '会话标题生成模型调用';
    }
    return null;
  }

  if (state === 'chapter_title') {
    if (detail?.generatedTitle) {
      return `${en ? 'Chapter: ' : '生成章节：'}${detail.generatedTitle}`;
    }
    return null;
  }

  if (state === 'web_search') {
    if (detail?.searchQuery) {
      return `${en ? 'Search: ' : '检索：'}${detail.searchQuery}`;
    }
    return null;
  }

  if (state === 'compression_task') {
    const parts: string[] = [];
    if (log.checkpoint_index != null) {
      parts.push(en ? `Compress to checkpoint #${log.checkpoint_index}` : `压缩对话至检查点 #${log.checkpoint_index}`);
    }
    if (detail?.parentSessionId) {
      parts.push(en ? `Session ${detail.parentSessionId.slice(0, 8)}` : `会话 ${detail.parentSessionId.slice(0, 8)}`);
    }
    const metrics = activityCompressionMetrics(log, en, detail);
    if (metrics?.summaryLabel) {
      parts.push(metrics.summaryLabel);
    }
    return parts.length > 0 ? parts.join(' · ') : null;
  }

  if (state === 'compressed' && detail?.compressionJustHappened) {
    const metrics = activityCompressionMetrics(log, en, detail);
    if (metrics?.summaryLabel) {
      return en ? `Compressed · ${metrics.summaryLabel}` : `压缩续接 · ${metrics.summaryLabel}`;
    }
  }

  if (state === 'terminal_classifier' && detail?.verdict) {
    return `${en ? 'Terminal verdict: ' : '判定终端状态：'}${detail.verdict}`;
  }

  if (log.is_subagent && detail) {
    const identity = detail.subagentRole || detail.subagentTypeName || '';
    if (identity && detail.subagentTask) {
      return `[${identity}] ${detail.subagentTask}`;
    }
    if (detail.subagentTask) {
      return `${en ? 'Subtask: ' : '子任务：'}${detail.subagentTask}`;
    }
    if (identity) {
      return `${en ? 'Subagent: ' : '子代理：'}${identity}`;
    }
  }

  return null;
}

