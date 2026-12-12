import type { ActivityLog } from '../../types';
import type { ModelDisplayNameConfig } from '../model/modelDisplayName';
import type { OfficialCatalogSnapshot } from '../../types/ipc';
import type { TickerAttribution } from '../topology/tickerAttribution';
import { resolveModelContextProfile } from '../model/contextWindow';
import { parseActivityExtraMetadata, type ActivityMetadata } from './activityMetadata';
import { classifyClientSource } from './clientClassifier';
import { displayActivityEmail } from './displayPrivacy';
import {
  isTabAutocompleteModel,
  parseCompressionState,
  resolveEndpointVisualCategory,
} from './endpointClassifier';
import { FLOW_PHASE_LABELS, resolveLiveSessionActionLabel } from '../../utils/actionLabels.ts';
import {
  activityCompressionMetrics,
  activityCost,
  activityThroughputTps,
  activityTimeParts,
  isActivitySpeedEstimated,
  parseActivityPurposeDetail,
  type ActivityPurposeDetail,
} from './activityRow';
import { type ActivityStreamRowItem, type ActivityStreamLabels } from './streamRowTypes';
import { buildStreamRowFromActivityLog } from './streamRowBuilders';
import { extractActionTarget } from './streamRowActionTarget';
import { resolveRowSessionFields } from './streamRowSession';

/** 精简调度理由摘要（去除重复的账号尾缀） */
function extractConciseDispatchReason(
  reason: string,
  isPending: boolean,
  statusTone: 'pending' | 'success' | 'error' | 'neutral',
): string {
  const trimmed = reason.trim();
  if (!trimmed || isPending) return '';
  let text = trimmed
    .replace(/\s*·\s*(?:账号未记录|服务商未记录|Account unconfirmed|Serving account not recorded|Provider not recorded)$/i, '')
    .replace(/\s*·\s*(?:账号|服务商|Account|Provider)\s+.+$/i, '')
    .trim();
  if (statusTone === 'error' || statusTone === 'neutral') {
    return text;
  }
  text = text
    .replace(/^Assigned to\s+\S+\s+by\s+/i, '')
    .replace(/[，,]\s*分配给\s+.+$/i, '')
    .replace(/\s*分配给\s+.+$/i, '')
    .replace(/[：:]\s*.+$/, '')
    .trim();
  if (!text || /^(?:由账号|Serving account)/i.test(text) || /^Assigned to\s+/i.test(text)) {
    return '';
  }
  return text.charAt(0).toUpperCase() + text.slice(1);
}

interface TickerRowParams {
  dispatch: TickerAttribution;
  rawLog?: ActivityLog;
  en: boolean;
  includeDate?: boolean;
  isPrivacyMode?: boolean;
  modelConfig: ModelDisplayNameConfig | null;
  officialCatalog: OfficialCatalogSnapshot | null;
  sessionTitleMap?: Map<string, string>;
  sessionWorkspaceMap?: Map<string, { name: string; path?: string }>;
  labels?: ActivityStreamLabels;
}

function resolveTickerStatus({ dispatch, rawLog, en, labels, includeDate }: TickerRowParams, extra: ActivityMetadata) {
  const statusCode = rawLog?.status_code ?? 0;
  const isCancelled = !dispatch.isPending && (
    rawLog?.error_source === 'REQUEST_CANCELLED'
    || statusCode === 499
    || dispatch.phase?.toUpperCase() === 'CANCELLED'
  );
  const statusTone: ActivityStreamRowItem['statusTone'] = dispatch.isPending
    ? 'pending'
    : isCancelled
      ? 'cancelled'
      : dispatch.statusTone === 'error'
        ? 'error'
        : dispatch.statusTone === 'neutral'
          ? 'neutral'
          : 'success';
  const statusText = dispatch.isPending
    ? (labels?.pending || (en ? 'Pending' : '请求中'))
    : isCancelled
      ? (labels?.cancelled || (en ? 'Cancelled' : '请求已取消'))
      : dispatch.statusTone === 'error'
        ? (statusCode > 0 ? String(statusCode) : 'Err')
        : String(statusCode > 0 ? statusCode : 200);

  const timeParts = activityTimeParts(rawLog?.timestamp || dispatch.timestamp, includeDate);
  const mainTime = timeParts.time === '-' ? dispatch.timeStr : timeParts.time;
  const millisPart = timeParts.millis;

  const toolCallName = dispatch.toolCallName || rawLog?.tool_call_name;
  const rawAuxState = rawLog ? parseCompressionState(rawLog.compression_state) : 'none';
  const rawAuxKind = rawAuxState !== 'none' && rawAuxState !== 'compressed' ? rawAuxState : undefined;
  const isTabAutocomplete = isTabAutocompleteModel(
    rawLog?.model_id || dispatch.requestedModel || dispatch.upstreamModel,
    extra,
  );
  const hasExplicitAction = Boolean(
    rawAuxKind || dispatch.actionKind || dispatch.toolCallName || rawLog?.tool_call_name || dispatch.actionLabel,
  );
  const isSecondReview = rawAuxKind === 'agent_monitoring' && extra?.is_second_review === true;
  const phaseLabel = dispatch.isPending
    ? (isTabAutocomplete && !hasExplicitAction
        ? (en ? 'Tab Autocomplete' : 'Tab 补全')
        : resolveLiveSessionActionLabel({
            phase: dispatch.phase,
            actionKind: rawAuxKind ?? dispatch.actionKind,
            toolCallName,
            actionLabel: dispatch.actionLabel,
            backgroundTaskCount: dispatch.backgroundTaskCount,
            isSecondReview,
          }, en))
    : toolCallName || dispatch.actionKind
      ? resolveLiveSessionActionLabel({
          phase: 'COMPLETED',
          actionKind: dispatch.actionKind,
          toolCallName,
          actionLabel: dispatch.actionLabel,
          backgroundTaskCount: dispatch.backgroundTaskCount,
        }, en)
      : isTabAutocomplete
        ? (en ? 'Tab Autocomplete' : 'Tab 补全')
        : (en ? FLOW_PHASE_LABELS.COMPLETED.en : FLOW_PHASE_LABELS.COMPLETED.zh);
  const visualCategory = resolveEndpointVisualCategory({
    ...rawLog,
    path: '/v1/generateContent',
    model_id: rawLog?.model_id || dispatch.requestedModel || dispatch.upstreamModel,
    tool_call_name: toolCallName,
  }, extra);
  return { statusCode, statusTone, statusText, mainTime, millisPart, phaseLabel, visualCategory };
}

function resolveTickerRoute({ dispatch, rawLog, en, labels, isPrivacyMode = false }: TickerRowParams) {
  const clientInfo = classifyClientSource(rawLog?.client_source ?? dispatch.source);
  const strategyDisplay = dispatch.official
    ? dispatch.strategyLabel
    : (labels?.thirdPartyService || (en ? 'Third-party' : '第三方服务'));

  const hostDisplay = dispatch.hostAccount ? displayActivityEmail(dispatch.hostAccount, isPrivacyMode, '') : null;
  const routedDisplay = dispatch.account ? displayActivityEmail(dispatch.account, isPrivacyMode, '') : null;
  const accountDisplay = dispatch.official ? routedDisplay : (dispatch.provider || '--');
  const hasDifferentHost = Boolean(
    dispatch.official && dispatch.hostAccount && dispatch.account && dispatch.hostAccount !== dispatch.account,
  );
  const accountTooltip = hasDifferentHost
    ? [
        en ? '【Relayed Dispatch】' : '【代跑调度】',
        hostDisplay && `${en ? 'Host Account' : '宿主账号'}: ${hostDisplay}`,
        `${en ? 'Serving Account' : '承接账号'}: ${accountDisplay}`,
        dispatch.strategyLabel && `${en ? 'Strategy' : '调度策略'}: ${dispatch.strategyLabel}`,
        dispatch.reason && `${en ? 'Reason' : '选号原因'}: ${dispatch.reason}`,
      ].filter(Boolean).join('\n')
    : [
        `${en ? 'Serving Account' : '承接账号'}: ${accountDisplay}`,
        dispatch.strategyLabel && `${en ? 'Strategy' : '调度策略'}: ${dispatch.strategyLabel}`,
        dispatch.reason && dispatch.reason !== dispatch.strategyLabel && `${en ? 'Reason' : '选号原因'}: ${dispatch.reason}`,
      ].filter(Boolean).join('\n');

  const conciseReason = extractConciseDispatchReason(dispatch.reason, dispatch.isPending, dispatch.statusTone);
  return {
    clientKind: clientInfo.kind,
    clientLabel: dispatch.source,
    isOfficial: dispatch.official,
    routingStrategy: rawLog?.routing_strategy,
    strategyLabel: strategyDisplay,
    isRelayed: hasDifferentHost,
    hostAccount: dispatch.official ? hostDisplay : null,
    routedAccount: dispatch.official ? routedDisplay : null,
    routedAccountId: dispatch.official ? (dispatch.accountId || rawLog?.routed_account_id?.trim() || null) : null,
    routedAccountRaw: dispatch.official
      ? (dispatch.accountRaw || rawLog?.routed_account_email?.trim() || rawLog?.host_account_email?.trim() || null)
      : null,
    providerName: dispatch.official ? null : (dispatch.provider || '--'),
    accountTooltip,
    routingReason: conciseReason || undefined,
    routingReasonTitle: dispatch.reason || undefined,
  };
}

function resolveTickerMetrics(
  { dispatch, rawLog, en, modelConfig, officialCatalog }: TickerRowParams,
  upstreamModel: string,
  purpose: ActivityPurposeDetail | null,
  extra: ActivityMetadata,
) {
  const compressionMetrics = rawLog ? activityCompressionMetrics(rawLog, en, purpose) : null;
  const cost = rawLog ? activityCost(rawLog, en, extra) : null;

  const tokenTooltip = [
    dispatch.inputTokens != null && dispatch.inputTokens > 0
      ? `${en ? 'Input (uncached)' : '输入 (未缓存)'}: ${dispatch.inputTokens.toLocaleString()}`
      : null,
    dispatch.cacheReadTokens != null && dispatch.cacheReadTokens > 0
      ? `${en ? 'Cache read' : '缓存读取'}: ${dispatch.cacheReadTokens.toLocaleString()}`
      : null,
    dispatch.cacheWriteTokens != null && dispatch.cacheWriteTokens > 0
      ? `${en ? 'Cache write' : '缓存写入'}: ${dispatch.cacheWriteTokens.toLocaleString()}`
      : null,
    dispatch.outputTokens != null && dispatch.outputTokens > 0
      ? `${en ? 'Output' : '输出'}: ${dispatch.outputTokens.toLocaleString()}`
      : null,
  ].filter(Boolean).join('\n');

  return {
    durationMs: dispatch.durationMs,
    firstTokenMs: dispatch.firstTokenMs,

    inputTokens: dispatch.inputTokens,
    outputTokens: dispatch.outputTokens,
    cacheReadTokens: dispatch.cacheReadTokens,
    totalTokens: dispatch.totalTokens,
    cacheHitPct: dispatch.cacheHitPercent,
    compressionSummary: compressionMetrics?.summaryLabel || null,
    compressionTooltip: compressionMetrics?.tooltip || null,
    tokenTooltip: tokenTooltip || undefined,

    contextTokens: dispatch.contextTokens,
    contextLimitProfile: dispatch.contextTokens != null && dispatch.contextTokens > 0
      ? resolveModelContextProfile(
          [upstreamModel, dispatch.runtimeModel, dispatch.requestedModel, rawLog?.model_id],
          modelConfig,
          officialCatalog,
        )
      : undefined,
    contextBreakdown: dispatch.contextBreakdown,

    tokensPerSecond: dispatch.tokensPerSecond,
    isSpeedEstimated:
      dispatch.tokensPerSecond != null && dispatch.tokensPerSecond > 0
        ? dispatch.isPending || !rawLog
          ? true
          : isActivitySpeedEstimated(rawLog, extra)
        : false,
    speedUnmeasurableReason: rawLog?.speed_unmeasurable_reason?.trim() || null,
    generationDurationMs:
      rawLog?.generation_duration_ms != null && rawLog.generation_duration_ms > 0
        ? rawLog.generation_duration_ms
        : null,
    firstChunkTokens: rawLog?.first_chunk_performance_tokens ?? null,
    endToEndTps: rawLog ? activityThroughputTps(rawLog, extra) : null,
    costLabel: cost?.label || null,
    costTooltip: cost?.tooltip,
  };
}

export function buildStreamRowFromTickerDispatch(params: TickerRowParams): ActivityStreamRowItem {
  const { dispatch, rawLog } = params;
  if (rawLog && !dispatch.isPending) {
    return buildStreamRowFromActivityLog({ ...params, log: rawLog, isPrivacyMode: params.isPrivacyMode ?? false });
  }

  const extra = parseActivityExtraMetadata(rawLog?.extra_metadata_json);
  const purpose = rawLog ? parseActivityPurposeDetail(rawLog, extra) : null;
  const upstreamModel = (dispatch.responseModel || dispatch.upstreamModel || '').replace(/^models\//i, '').trim();
  return {
    id: dispatch.id,
    ...resolveTickerStatus(params, extra),
    actionTarget: extractActionTarget(rawLog, extra) || dispatch.actionTarget || null,
    retryCount: rawLog?.retry_count || 0,
    checkpointIndex: rawLog?.checkpoint_index,
    isCompressionTask: (rawLog?.compression_state || '').trim().toLowerCase() === 'compression_task',
    isSubagent: dispatch.isSubagent || Boolean(rawLog?.is_subagent),
    ...resolveRowSessionFields({ ...params, log: rawLog, purpose, live: dispatch }),

    displayModel: dispatch.displayModel,
    modelRoute: {
      requested: dispatch.requestedModelLabel,
      upstream: dispatch.upstreamModel,
      response: dispatch.responseModel,
    },
    upstreamModel: upstreamModel || undefined,
    ...resolveTickerRoute(params),
    ...resolveTickerMetrics(params, upstreamModel, purpose, extra),

    errorMessage: rawLog?.error_message,
  };
}
