import { formatTokensExact } from '../../utils/format.ts';
import { dictionaryFor } from '../../i18n/lookup.ts';
import type { ActivityLog } from '../../types';
import type { ModelDisplayNameConfig } from '../model/modelDisplayName';
import type { OfficialCatalogSnapshot } from '../../types/ipc';
import type { TickerAttribution } from '../topology/tickerAttribution';
import { resolveModelContextProfile } from '../model/contextWindow.ts';
import { parseActivityExtraMetadata, type ActivityMetadata } from './activityMetadata.ts';
import { classifyClientSource } from './clientClassifier.ts';
import { displayActivityEmail } from './displayPrivacy.ts';
import {
  isTabAutocompleteModel,
  parseCompressionState,
  resolveEndpointVisualCategory,
} from './endpointClassifier.ts';
import { actionLabel, FLOW_PHASE_LABELS, resolveLiveSessionActionLabel } from '../../utils/actionLabels.ts';
import {
  activityCompressionMetrics,
  activityCost,
  formatDispatchAccountTooltip,
  activityThroughputTps,
  activityTimeParts,
  isActivitySpeedEstimated,
  parseActivityPurposeDetail,
  type ActivityPurposeDetail,
} from './activityRow.ts';
import { type ActivityStreamRowItem, type ActivityStreamLabels } from './streamRowTypes.ts';
import { buildStreamRowFromActivityLog } from './streamRowBuilders.ts';
import { extractActionTarget } from './streamRowActionTarget.ts';
import { resolveRowSessionFields } from './streamRowSession.ts';

interface TickerRowParams {
  dispatch: TickerAttribution;
  rawLog?: ActivityLog;
  language: string;
  includeDate?: boolean;
  isPrivacyMode?: boolean;
  modelConfig: ModelDisplayNameConfig | null;
  officialCatalog: OfficialCatalogSnapshot | null;
  sessionTitleMap?: Map<string, string>;
  sessionWorkspaceMap?: Map<string, { name: string; path?: string }>;
  labels?: ActivityStreamLabels;
}

function resolveTickerStatus({ dispatch, rawLog, language, labels, includeDate }: TickerRowParams, extra: ActivityMetadata) {
  const s = dictionaryFor(language);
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
    ? (labels?.pending || s.activityPending)
    : isCancelled
      ? (labels?.cancelled || s.activityRequestCancelled)
      : dispatch.statusTone === 'error'
        ? (statusCode > 0 ? String(statusCode) : s.activityFilterFailedStatus)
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
        ? s.activityTabAutocomplete
        : resolveLiveSessionActionLabel({
            phase: dispatch.phase,
            actionKind: rawAuxKind ?? dispatch.actionKind,
            toolCallName,
            actionLabel: dispatch.actionLabel,
            backgroundTaskCount: dispatch.backgroundTaskCount,
            isSecondReview,
          }, language))
    : toolCallName || rawAuxKind || dispatch.actionKind
      ? resolveLiveSessionActionLabel({
          phase: 'COMPLETED',
          actionKind: rawAuxKind ?? dispatch.actionKind,
          toolCallName,
          actionLabel: dispatch.actionLabel,
          backgroundTaskCount: dispatch.backgroundTaskCount,
          isSecondReview,
        }, language)
      : isTabAutocomplete
        ? s.activityTabAutocomplete
        : actionLabel(language, FLOW_PHASE_LABELS.COMPLETED);
  const visualCategory = resolveEndpointVisualCategory({
    ...rawLog,
    path: '/v1/generateContent',
    model_id: rawLog?.model_id || dispatch.requestedModel || dispatch.upstreamModel,
    tool_call_name: toolCallName,
  }, extra);
  return { statusCode, statusTone, statusText, mainTime, millisPart, phaseLabel, visualCategory };
}

function resolveTickerRoute({ dispatch, rawLog, language, labels, isPrivacyMode = false }: TickerRowParams) {
  const s = dictionaryFor(language);
  const clientInfo = classifyClientSource(rawLog?.client_source ?? dispatch.source, language);
  const strategyDisplay = dispatch.official
    ? dispatch.strategyLabel
    : (labels?.thirdPartyService || s.topologyTickerThirdPartyService);

  const hostDisplay = dispatch.hostAccount ? displayActivityEmail(dispatch.hostAccount, isPrivacyMode, '') : null;
  const routedDisplay = dispatch.account ? displayActivityEmail(dispatch.account, isPrivacyMode, '') : null;
  const accountDisplay = dispatch.official ? routedDisplay : (dispatch.provider || '--');
  const hasDifferentHost = Boolean(
    dispatch.official && dispatch.hostAccount && dispatch.account && dispatch.hostAccount !== dispatch.account,
  );
  const accountTooltip = formatDispatchAccountTooltip({
    language,
    relayed: hasDifferentHost,
    hostAccount: hostDisplay,
    servingAccount: accountDisplay,
    showServing: true,
    strategyLabel: dispatch.strategyLabel,
    reason: dispatch.reason,
  });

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
    routingReason: dispatch.reason || undefined,
  };
}

function resolveTickerMetrics(
  { dispatch, rawLog, language, modelConfig, officialCatalog }: TickerRowParams,
  upstreamModel: string,
  purpose: ActivityPurposeDetail | null,
  extra: ActivityMetadata,
) {
  const compressionMetrics = rawLog ? activityCompressionMetrics(rawLog, language, purpose) : null;
  const cost = rawLog ? activityCost(rawLog, language, extra) : null;

  const s = dictionaryFor(language);
  const tokenTooltip = [
    dispatch.inputTokens != null && dispatch.inputTokens > 0
      ? `${s.activityTokenInputUncached}: ${formatTokensExact(dispatch.inputTokens, language)}`
      : null,
    dispatch.cacheReadTokens != null && dispatch.cacheReadTokens > 0
      ? `${s.usageWbDimCacheRead}: ${formatTokensExact(dispatch.cacheReadTokens, language)}`
      : null,
    dispatch.cacheWriteTokens != null && dispatch.cacheWriteTokens > 0
      ? `${s.activityCacheWriteLabel}: ${formatTokensExact(dispatch.cacheWriteTokens, language)}`
      : null,
    dispatch.outputTokens != null && dispatch.outputTokens > 0
      ? `${s.quotaValueSpectrumOutput}: ${formatTokensExact(dispatch.outputTokens, language)}`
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
