import type { ActivityLog, AppConfig } from '../../types';
import type { OfficialCatalogSnapshot } from '../../types/ipc';
import { HOST_DISPLAY_NAME } from '../topology/topologyTypes';
import { unknownModelName } from '../model/modelDisplayName';
import { resolveLogModelLabel } from '../topology/modelIdentity';
import { resolveModelContextProfile } from '../model/contextWindow';
import { parseContextBreakdownFromMetadata, recordedContextProfile } from '../model/contextBreakdown';
import { classifyClientSource } from './clientClassifier';
import { displayActivityEmail, maskActivityTextEmails } from './displayPrivacy';
import { isTabAutocompleteModel, resolveEndpointPhaseLabel, resolveEndpointVisualCategory } from './endpointClassifier';
import { FLOW_PHASE_LABELS, resolveAuxiliaryActionLabel, resolveLiveSessionActionLabel } from '../../utils/actionLabels.ts';
import {
  activityAccountTooltip,
  activityCacheHitPercent,
  activityCompressionMetrics,
  activityContextTokens,
  activityCost,
  activityFirstOutputMs,
  activityGenerationTps,
  activityModelRoute,
  activityRoutingReason,
  activityThroughputTps,
  activityTimeParts,
  activityTokenTooltip,
  activityTotalTokens,
  isActivitySpeedEstimated,
  parseActivityPurposeDetail,
} from './activityRow';
import { type ActivityStreamRowItem, type ActivityStreamLabels } from './streamRowTypes';
import { extractActionTarget } from './streamRowActionTarget';
import { resolveRowSessionFields, type ActivitySubagentInput } from './streamRowSession';

/** 调度策略微标解析 */
function resolveStrategyLabel(
  routingStrategy?: string | null,
  isRelayed?: boolean | null,
  labels?: ActivityStreamLabels,
): string | null {
  const raw = (routingStrategy || '').trim().toUpperCase();
  const strategy = raw === 'SWRR' ? 'ROUND_ROBIN' : raw;
  const relay = labels?.relay ?? '故障转移';
  const sticky = labels?.sticky ?? '粘性会话';
  const roundRobin = labels?.roundRobin ?? '负载均衡';
  const resetFirst = labels?.resetFirst ?? '重置优先';
  if (strategy) {
    switch (strategy) {
      case 'FAILOVER_RELAY':
        return relay;
      case 'STICKY_SESSION':
        return sticky;
      case 'ROUND_ROBIN':
        return roundRobin;
      case 'RESET_FIRST':
        return resetFirst;
      default:
        return null;
    }
  }
  return isRelayed ? relay : null;
}

interface StreamRowLiveSession extends ActivitySubagentInput {
  phase?: string | null;
  actionKind?: string | null;
  toolCallName?: string | null;
  actionLabel?: string | null;
  backgroundTaskCount?: number | null;
}

interface LogRowParams {
  log: ActivityLog;
  en: boolean;
  includeDate?: boolean;
  isPrivacyMode: boolean;
  modelConfig: Pick<AppConfig, 'model_route_variants' | 'provider_model_bindings'> | null;
  officialCatalog: OfficialCatalogSnapshot | null;
  sessionTitleMap?: Map<string, string>;
  sessionWorkspaceMap?: Map<string, { name: string; path?: string }>;
  labels?: ActivityStreamLabels;
  activeSession?: StreamRowLiveSession | null;
}

function resolveLogStatus({ log, en, labels, activeSession }: LogRowParams) {
  const code = log.status_code || 0;
  const hasError = Boolean(log.error_source?.trim() || log.error_message?.trim());
  const isZero = code === 0 && !hasError;
  const auxiliaryLabel = resolveAuxiliaryActionLabel(log.compression_state, en);
  const isTabAutocomplete = isTabAutocompleteModel(log.model_id, log.extra_metadata_json);
  const hasActiveToolOrAux = Boolean(
    activeSession && (activeSession.toolCallName || activeSession.actionKind || activeSession.actionLabel),
  );
  const phaseLabel = isZero && auxiliaryLabel
    ? resolveEndpointPhaseLabel(log, en)
    : isZero && isTabAutocomplete && !log.tool_call_name?.trim() && !hasActiveToolOrAux
      ? resolveEndpointPhaseLabel(log, en)
    : isZero && activeSession
    ? resolveLiveSessionActionLabel(activeSession, en)
    : isZero && !log.path?.trim()
      ? (en ? FLOW_PHASE_LABELS.DISPATCHING.en : FLOW_PHASE_LABELS.DISPATCHING.zh)
      : resolveEndpointPhaseLabel(log, en);
  const visualCategory = resolveEndpointVisualCategory(
    isZero && activeSession && !log.tool_call_name && activeSession.toolCallName
      ? { ...log, tool_call_name: activeSession.toolCallName }
      : log
  );

  const isCancelled = log.error_source === 'REQUEST_CANCELLED' || code === 499;
  const isBodyError = code < 400 && hasError;
  const isError = code >= 500 || code >= 400 || isBodyError;
  const statusTone: ActivityStreamRowItem['statusTone'] = isZero
    ? 'pending'
    : isCancelled
      ? 'cancelled'
      : isError
        ? 'error'
        : 'success';
  const statusText = isZero
    ? (labels?.pending || (en ? 'Pending' : '请求中'))
    : isCancelled
      ? (labels?.cancelled || (en ? 'Cancelled' : '请求已取消'))
      : isBodyError
        ? `${labels?.statusFailed || (en ? 'Failed' : '失败')}${code > 0 ? ` (${code})` : ''}`
        : String(code);
  return { statusCode: code, isZero, statusTone, statusText, phaseLabel, visualCategory };
}

export function buildStreamRowFromActivityLog(params: LogRowParams): ActivityStreamRowItem {
  const {
    log,
    en,
    includeDate = false,
    isPrivacyMode,
    modelConfig,
    officialCatalog,
    labels,
    activeSession,
  } = params;
  const { time: mainTime, millis: millisPart } = activityTimeParts(log.timestamp, includeDate);
  const { isZero, ...status } = resolveLogStatus(params);
  const modelDisplay = resolveLogModelLabel(log, modelConfig) || unknownModelName(en);
  const modelRoute = activityModelRoute(log, modelConfig);
  const tokenTotal = activityTotalTokens(log);
  const contextBreakdown = parseContextBreakdownFromMetadata(log.extra_metadata_json);
  const ctxTokens = contextBreakdown?.total_tokens || activityContextTokens(log);
  const genTps = activityGenerationTps(log);
  const speedEstimated = genTps != null ? isActivitySpeedEstimated(log) : false;
  const endToEndTps = activityThroughputTps(log);
  const cost = activityCost(log, en);

  const isOfficial = Boolean(log.is_official_passthrough || (isZero && !log.provider_name));
  const routingReason = activityRoutingReason(log);
  const direct = isOfficial && !log.routing_strategy?.trim() && /^Relay disabled\b/i.test(routingReason.trim());
  const strategyLabel = isOfficial
    ? resolveStrategyLabel(log.routing_strategy, log.is_relayed, labels) ?? (
      direct ? (en ? 'Direct' : '官方直连') :
      !isZero ? (en ? 'Strategy not recorded' : '策略未记录') : null
    )
    : (labels?.thirdPartyService || (en ? 'Third-party' : '第三方服务'));
  const displayEmail = (email?: string | null) =>
    displayActivityEmail(email, isPrivacyMode, labels?.officialAccount || (en ? 'Official' : '官方直连'));
  const accountTooltip = isOfficial ? activityAccountTooltip(
    log,
    strategyLabel ?? undefined,
    en,
    displayEmail,
    isPrivacyMode,
  ) : undefined;
  const clientInfo = classifyClientSource(log.client_source);
  const clientLabel = clientInfo.kind === 'cli' ? HOST_DISPLAY_NAME.cli
    : log.client_source?.trim() ? (en ? clientInfo.labelEn : clientInfo.label)
    : (en ? 'Unknown source' : '来源未知');
  const firstTokenMs = activityFirstOutputMs(log);
  const purpose = parseActivityPurposeDetail(log);
  const compressionMetrics = activityCompressionMetrics(log, en, purpose);
  const isCompressionTask = (log.compression_state || '').trim().toLowerCase() === 'compression_task';

  const hostEmail = log.host_account_email?.trim() ? displayEmail(log.host_account_email) : null;
  const routedEmail = log.routed_account_email?.trim() ? displayEmail(log.routed_account_email) : (direct ? hostEmail : null);
  const isRelayed = Boolean(log.is_relayed || (log.host_account_email && log.routed_account_email && log.host_account_email !== log.routed_account_email));

  return {
    id: log.id,
    ...status,
    mainTime,
    millisPart,

    actionTarget: extractActionTarget(log),
    retryCount: log.retry_count || 0,
    checkpointIndex: log.checkpoint_index,
    isCompressionTask,
    isSubagent: log.is_subagent,
    ...resolveRowSessionFields({ ...params, purpose, live: activeSession }),

    displayModel: modelDisplay,
    modelRoute,
    upstreamModel: modelRoute.response || undefined,
    clientKind: clientInfo.kind,
    clientLabel,
    isOfficial,
    providerName: log.provider_name,
    routingStrategy: log.routing_strategy,
    strategyLabel,
    isRelayed,
    hostAccount: hostEmail,
    routedAccount: routedEmail,
    routedAccountId: log.routed_account_id?.trim() || null,
    routedAccountRaw: (log.routed_account_email?.trim() || log.host_account_email?.trim()) || null,
    accountTooltip,
    routingReason: maskActivityTextEmails(routingReason, isPrivacyMode) || undefined,

    durationMs: log.duration_ms,
    firstTokenMs,

    inputTokens: log.input_tokens,
    outputTokens: log.output_tokens,
    cacheReadTokens: log.cache_read_tokens,
    totalTokens: tokenTotal,
    cacheHitPct: activityCacheHitPercent(log),
    compressionSummary: compressionMetrics?.summaryLabel || null,
    compressionTooltip: compressionMetrics?.tooltip || null,
    tokenTooltip: activityTokenTooltip(log, tokenTotal, en),

    contextTokens: ctxTokens,
    contextLimitProfile: ctxTokens != null && ctxTokens > 0
      ? recordedContextProfile(contextBreakdown) ?? resolveModelContextProfile([modelRoute.response, modelRoute.upstream, log.model_id], modelConfig, officialCatalog)
      : undefined,
    contextBreakdown,

    tokensPerSecond: genTps,
    isSpeedEstimated: speedEstimated,
    speedUnmeasurableReason: log.speed_unmeasurable_reason?.trim() || null,
    generationDurationMs:
      log.generation_duration_ms != null && log.generation_duration_ms > 0
        ? log.generation_duration_ms
        : null,
    firstChunkTokens: log.first_chunk_performance_tokens ?? null,
    endToEndTps,
    costLabel: cost?.label || null,
    costTooltip: cost?.tooltip,

    errorMessage: log.error_message,
  };
}

export type { ActivityStreamLabels, ActivityStreamRowItem } from './streamRowTypes';
export { extractActionTarget } from './streamRowActionTarget';
