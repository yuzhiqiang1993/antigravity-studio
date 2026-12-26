import { localizedField } from '../../i18n/language.ts';
import { dictionaryFor } from '../../i18n/lookup.ts';
import type { ActivityLog, AppConfig } from '../../types';
import type { OfficialCatalogSnapshot } from '../../types/ipc';
import { HOST_DISPLAY_NAME } from '../host/hostIdentity.ts';
import { resolveLogModelIdentity, resolveLogModelLabel } from '../topology/modelIdentity.ts';
import { resolveModelContextProfile } from '../model/contextWindow.ts';
import { parseContextBreakdownFromMetadata, recordedContextProfile } from '../model/contextBreakdown.ts';
import { parseActivityExtraMetadata, type ActivityMetadata } from './activityMetadata.ts';
import { classifyClientSource } from './clientClassifier.ts';
import { displayActivityEmail, maskActivityTextEmails } from './displayPrivacy.ts';
import { isTabAutocompleteModel, resolveEndpointPresentation } from './endpointClassifier.ts';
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
} from './activityRow.ts';
import { type ActivityStreamRowItem, type ActivityStreamLabels } from './streamRowTypes.ts';
import { extractActionTarget } from './streamRowActionTarget.ts';
import { resolveRowSessionFields, type ActivitySubagentInput } from './streamRowSession.ts';
import { accountPoolStrategyLabel, canonicalAccountPoolStrategy } from '../quota/accountPoolStrategy.ts';

/** 调度策略微标解析 */
function resolveStrategyLabel(
  routingStrategy?: string | null,
  isRelayed?: boolean | null,
  labels?: ActivityStreamLabels,
  language?: string,
): string | null {
  const strategy = canonicalAccountPoolStrategy(routingStrategy);
  const resolved = strategy || (isRelayed ? 'FAILOVER_RELAY' : '');
  switch (resolved) {
    case 'FAILOVER_RELAY': return labels?.relay ?? accountPoolStrategyLabel(resolved, undefined, language);
    case 'STICKY_SESSION': return labels?.sticky ?? accountPoolStrategyLabel(resolved, undefined, language);
    case 'ROUND_ROBIN': return labels?.roundRobin ?? accountPoolStrategyLabel(resolved, undefined, language);
    case 'RESET_FIRST': return labels?.resetFirst ?? accountPoolStrategyLabel(resolved, undefined, language);
    default: return null;
  }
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
  language: string;
  includeDate?: boolean;
  isPrivacyMode: boolean;
  modelConfig: Pick<AppConfig, 'model_route_variants' | 'provider_model_bindings'> | null;
  officialCatalog: OfficialCatalogSnapshot | null;
  sessionTitleMap?: Map<string, string>;
  sessionWorkspaceMap?: Map<string, { name: string; path?: string }>;
  labels?: ActivityStreamLabels;
  activeSession?: StreamRowLiveSession | null;
}

function resolveLiveLogPhase({ log, language, activeSession }: LogRowParams, pending: boolean, extra: ActivityMetadata) {
  if (pending && !resolveAuxiliaryActionLabel(log.compression_state, language)) {
    const hasLiveAction = activeSession?.toolCallName || activeSession?.actionKind || activeSession?.actionLabel;
    const tabOnly = !hasLiveAction && !log.tool_call_name?.trim() && isTabAutocompleteModel(log.model_id, extra);
    if (!tabOnly) {
      if (activeSession) return resolveLiveSessionActionLabel(activeSession, language);
      if (!log.path?.trim()) return localizedField(language, FLOW_PHASE_LABELS.DISPATCHING);
    }
  }
  return null;
}

function resolveLogStatus(params: LogRowParams, extra: ActivityMetadata) {
  const { log, language, labels, activeSession } = params;
  const s = dictionaryFor(language);
  const code = log.status_code || 0;
  const hasError = Boolean(log.error_source?.trim() || log.error_message?.trim());
  const isZero = code === 0 && !hasError;
  const { phaseLabel: recorded, visualCategory } = resolveEndpointPresentation(
    log, language, extra, isZero ? activeSession?.toolCallName : undefined,
  );
  const phaseLabel = resolveLiveLogPhase(params, isZero, extra) ?? recorded;

  const isCancelled = log.error_source === 'REQUEST_CANCELLED' || code === 499;
  const isBodyError = code < 400 && hasError;
  const isError = code >= 400 || isBodyError;
  const statusTone: ActivityStreamRowItem['statusTone'] = isZero
    ? 'pending'
    : isCancelled
      ? 'cancelled'
      : isError
        ? 'error'
        : 'success';
  const statusText = isZero
    ? (labels?.pending || s.activityPending)
    : isCancelled
      ? (labels?.cancelled || s.activityRequestCancelled)
      : isBodyError
        ? `${labels?.statusFailed || s.activityFilterFailedStatus}${code > 0 ? ` (${code})` : ''}`
        : String(code);
  return { statusCode: code, isZero, statusTone, statusText, phaseLabel, visualCategory };
}

function resolveLogRoute(
  { log, language, isPrivacyMode, labels, modelConfig }: LogRowParams,
  isZero: boolean,
  extra: ActivityMetadata,
) {
  const s = dictionaryFor(language);
  const identity = resolveLogModelIdentity(log, extra);
  const modelDisplay = resolveLogModelLabel(log, modelConfig, identity) || s.modelsUnknownName;
  const modelRoute = activityModelRoute(log, modelConfig, identity);
  const isOfficial = Boolean(log.is_official_passthrough || (isZero && !log.provider_name));
  const routingReason = activityRoutingReason(log, extra);
  const direct = isOfficial && !log.routing_strategy?.trim() && /^Relay disabled\b/i.test(routingReason.trim());
  const strategyLabel = isOfficial
    ? resolveStrategyLabel(log.routing_strategy, log.is_relayed, labels, language) ?? (
      direct ? s.hostDirectLabel :
      !isZero ? s.trayDispatchStrategyUnrecorded : null
    )
    : (labels?.thirdPartyService || s.topologyTickerThirdPartyService);
  const displayEmail = (email?: string | null) =>
    displayActivityEmail(email, isPrivacyMode, labels?.officialAccount || s.activityFilterOfficialDirect);
  const accountTooltip = isOfficial ? activityAccountTooltip(
    log,
    strategyLabel ?? undefined,
    language,
    displayEmail,
    isPrivacyMode,
    routingReason,
  ) : undefined;
  const clientInfo = classifyClientSource(log.client_source, language);
  const clientLabel = clientInfo.kind === 'cli' ? HOST_DISPLAY_NAME.cli
    : log.client_source?.trim() ? clientInfo.label
    : s.topologyTickerUnknownSource;
  const hostEmail = log.host_account_email?.trim() ? displayEmail(log.host_account_email) : null;
  const routedEmail = log.routed_account_email?.trim() ? displayEmail(log.routed_account_email) : (direct ? hostEmail : null);
  const isRelayed = Boolean(log.is_relayed || (log.host_account_email && log.routed_account_email && log.host_account_email !== log.routed_account_email));

  return {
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
  };
}

export function buildStreamRowFromActivityLog(params: LogRowParams): ActivityStreamRowItem {
  const {
    log,
    language,
    includeDate = false,
    modelConfig,
    officialCatalog,
    activeSession,
  } = params;
  const { time: mainTime, millis: millisPart } = activityTimeParts(log.timestamp, includeDate);
  const extra = parseActivityExtraMetadata(log.extra_metadata_json);
  const { isZero, ...status } = resolveLogStatus(params, extra);
  const route = resolveLogRoute(params, isZero, extra);
  const tokenTotal = activityTotalTokens(log);
  const contextBreakdown = parseContextBreakdownFromMetadata(extra);
  const ctxTokens = contextBreakdown?.total_tokens || activityContextTokens(log);
  const genTps = activityGenerationTps(log);
  const speedEstimated = genTps != null ? isActivitySpeedEstimated(log, extra) : false;
  const endToEndTps = activityThroughputTps(log, extra);
  const cost = activityCost(log, language, extra);

  const firstTokenMs = activityFirstOutputMs(log);
  const purpose = parseActivityPurposeDetail(log, extra);
  const compressionMetrics = activityCompressionMetrics(log, language, purpose);
  const isCompressionTask = (log.compression_state || '').trim().toLowerCase() === 'compression_task';

  return {
    id: log.id,
    ...status,
    mainTime,
    millisPart,

    actionTarget: extractActionTarget(log, extra),
    retryCount: log.retry_count || 0,
    checkpointIndex: log.checkpoint_index,
    isCompressionTask,
    isSubagent: log.is_subagent,
    ...resolveRowSessionFields({ ...params, purpose, live: activeSession }),

    ...route,

    durationMs: log.duration_ms,
    firstTokenMs,

    inputTokens: log.input_tokens,
    outputTokens: log.output_tokens,
    cacheReadTokens: log.cache_read_tokens,
    totalTokens: tokenTotal,
    cacheHitPct: activityCacheHitPercent(log),
    compressionSummary: compressionMetrics?.summaryLabel || null,
    compressionTooltip: compressionMetrics?.tooltip || null,
    tokenTooltip: activityTokenTooltip(log, tokenTotal, language),

    contextTokens: ctxTokens,
    contextLimitProfile: ctxTokens != null && ctxTokens > 0
      ? recordedContextProfile(contextBreakdown) ?? resolveModelContextProfile([route.modelRoute.response, route.modelRoute.upstream, log.model_id], modelConfig, officialCatalog)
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
