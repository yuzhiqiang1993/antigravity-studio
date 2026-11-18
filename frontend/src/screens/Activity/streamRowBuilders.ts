import type { ActivityLog, AppConfig } from '../../types';
import type { ContextBreakdown, OfficialCatalogSnapshot } from '../../mygo';
import type { TickerAttribution } from '../Overview/tickerAttribution';
import { resolveModelContextProfile } from '../../utils/modelContextWindow';
import { parseContextBreakdownFromMetadata } from '../../utils/contextBreakdown';
import { readableModelName } from '../../utils/modelDisplayName';
import { classifyClientSource } from './clientClassifier';
import {
  displayActivityEmail,
  maskActivityProject,
  maskActivityTitle,
} from './displayPrivacy';
import {
  classifyAgentAction,
  parseCompressionState,
  resolveEndpointPhaseLabel,
  resolveEndpointVisualCategory,
  type ActivityEndpointVisualCategory,
} from './endpointClassifier';
import {
  FLOW_PHASE_LABELS,
  resolveAuxiliaryActionLabel,
  resolveLiveSessionActionLabel,
} from '../../utils/actionLabels.ts';
import {
  activityAccountTooltip,
  activityCacheHitPercent,
  activityCompressionMetrics,
  activityContextTokens,
  activityCost,
  activityFirstOutputMs,
  activityGenerationTps,
  activityModelSubtitle,
  activityResponseModel,
  activityRoutingReason,
  activityTimeParts,
  activityTokenTooltip,
  activityTotalTokens,
  parseActivityPurposeDetail,
} from './activityRow';

export interface ActivityStreamLabels {
  statusFailed?: string;
  pending?: string;
  cancelled?: string;
  relay?: string;
  sticky?: string;
  roundRobin?: string;
  resetFirst?: string;
  modelDispatch?: string;
  thirdPartyService?: string;
  subagent?: string;
  subagentTitle?: string;
  upstreamModelTooltip?: string;
  officialAccount?: string;
  colTime?: string;
  colAction?: string;
  colSession?: string;
  colModel?: string;
  colAccount?: string;
  colTtft?: string;
  colDuration?: string;
  colRate?: string;
  colContext?: string;
}

export interface ActivityStreamRowItem {
  id: string;
  statusCode: number;
  statusTone: 'pending' | 'success' | 'warning' | 'error' | 'cancelled' | 'neutral';
  statusText: string;
  mainTime: string;
  millisPart?: string;
  dateTimeTitle?: string;

  phaseLabel: string;
  visualCategory: ActivityEndpointVisualCategory;
  actionTarget?: string | null;
  retryCount: number;
  sessionStep?: number | null;
  checkpointIndex?: number | null;
  isCompressionTask?: boolean;
  isSubagent?: boolean;
  parentSessionId?: string;
  subagentTask?: string;

  sessionId?: string;
  sessionTitle?: string;
  workspaceName?: string;
  workspacePath?: string;
  isPrivacyMode?: boolean;

  displayModel: string;
  upstreamModel?: string;
  modelTooltip?: string;

  clientKind: string;
  clientLabel: string;
  isOfficial: boolean;
  routingStrategy?: string | null;
  strategyLabel?: string | null;
  isRelayed?: boolean;
  hostAccount?: string | null;
  routedAccount?: string | null;
  providerName?: string | null;
  accountTooltip?: string;
  routingReason?: string | null;
  routingReasonTitle?: string;

  durationMs: number;
  firstTokenMs?: number | null;

  inputTokens?: number | null;
  outputTokens?: number | null;
  cacheReadTokens?: number | null;
  totalTokens?: number | null;
  cacheHitPct?: number | null;
  compressionSummary?: string | null;
  compressionTooltip?: string | null;
  tokenTooltip?: string;

  contextTokens?: number | null;
  contextLimitProfile?: ReturnType<typeof resolveModelContextProfile>;
  contextBreakdown?: ContextBreakdown | null;

  tokensPerSecond?: number | null;
  costLabel?: string | null;
  costTooltip?: string;

  errorMessage?: string | null;
}

/** 解析子代理对应的根父会话 ID：优先显式 `parentSessionId`，次之拆解 `"parent::child"` 复合格式。 */
export function resolveParentSessionId(
  sessionId?: string | null,
  explicitParentId?: string | null,
): string | undefined {
  const parent = explicitParentId?.trim();
  if (parent) {
    const sep = parent.indexOf('::');
    return (sep > 0 ? parent.slice(0, sep).trim() : parent) || undefined;
  }
  const raw = sessionId?.trim();
  if (!raw) return undefined;
  const sep = raw.indexOf('::');
  if (sep > 0) {
    const root = raw.slice(0, sep).trim();
    if (root && root !== raw) return root;
  }
  return undefined;
}

/** 按会话聚合时使用的统一根会话 ID（将同父会话的主代理与各子代理收敛至同一卡片）。 */
export function resolveClusterSessionId(
  item: Pick<ActivityStreamRowItem, 'sessionId' | 'parentSessionId'>,
): string {
  return resolveParentSessionId(item.sessionId, item.parentSessionId) || item.sessionId?.trim() || '';
}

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
  const modelDispatch = labels?.modelDispatch ?? '模型优先账号';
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
      case 'MODEL_DISPATCH':
        return modelDispatch;
      default:
        return null;
    }
  }
  return isRelayed ? relay : null;
}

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

/** 提取动作的操作目标（如读写的文件名、审查的目标命令等） */
export function extractActionTarget(log?: { extra_metadata_json?: string | null; tool_call_name?: string | null } | null): string | null {
  if (!log?.extra_metadata_json) return null;
  try {
    const meta = JSON.parse(log.extra_metadata_json);
    if (Array.isArray(meta?.tool_calls) && meta.tool_calls.length > 0) {
      for (const tc of meta.tool_calls) {
        if (tc && typeof tc.target === 'string' && tc.target.trim()) {
          return tc.target.trim();
        }
      }
    }
    if (typeof meta?.pending_target === 'string' && meta.pending_target.trim()) {
      return meta.pending_target.trim();
    }
  } catch {
    // ignore
  }
  if (classifyAgentAction(log.tool_call_name) === 'custom_tool' && log.tool_call_name?.trim()) {
    return log.tool_call_name.trim();
  }
  return null;
}

interface StreamRowLiveSession {
  phase?: string | null;
  actionKind?: string | null;
  toolCallName?: string | null;
  actionLabel?: string | null;
  parentSessionId?: string | null;
  subagentTask?: string | null;
}

export function buildStreamRowFromActivityLog(params: {
  log: ActivityLog;
  en: boolean;
  includeDate?: boolean;
  isPrivacyMode: boolean;
  modelConfig: AppConfig | null;
  officialCatalog: OfficialCatalogSnapshot | null;
  sessionTitleMap?: Map<string, string>;
  sessionWorkspaceMap?: Map<string, { name: string; path?: string }>;
  labels?: ActivityStreamLabels;
  activeSession?: StreamRowLiveSession | null;
}): ActivityStreamRowItem {
  const {
    log,
    en,
    includeDate = false,
    isPrivacyMode,
    modelConfig,
    officialCatalog,
    sessionTitleMap,
    sessionWorkspaceMap,
    labels,
    activeSession,
  } = params;
  const { time: mainTime, millis: millisPart } = activityTimeParts(log.timestamp, includeDate);
  const code = log.status_code || 0;
  const hasError = Boolean(log.error_source || log.error_message);
  const isZero = code === 0 && !hasError;
  const auxiliaryLabel = resolveAuxiliaryActionLabel(log.compression_state, en);
  const phaseLabel = isZero && auxiliaryLabel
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
  const modelDisplay = activityModelSubtitle(log, modelConfig, en);
  const upstream = activityResponseModel(log);
  const tokenTotal = activityTotalTokens(log);
  const ctxTokens = activityContextTokens(log);
  const genTps = activityGenerationTps(log);
  const cost = activityCost(log, en);

  const isCancelled = log.error_source === 'REQUEST_CANCELLED';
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

  const strategyLabel = resolveStrategyLabel(log.routing_strategy, log.is_relayed, labels);
  const displayEmail = (email?: string | null) =>
    displayActivityEmail(email, isPrivacyMode, labels?.officialAccount || (en ? 'Official' : '官方直连'));
  const accountTooltip = activityAccountTooltip(
    log,
    strategyLabel ?? undefined,
    en,
    displayEmail,
    isPrivacyMode,
  );
  const clientInfo = classifyClientSource(log.client_source);
  const firstTokenMs = activityFirstOutputMs(log);
  const compressionMetrics = activityCompressionMetrics(log, en);
  const isCompressionTask = (log.compression_state || '').trim().toLowerCase() === 'compression_task';
  const purposeDetail = parseActivityPurposeDetail(log);
  const rawParentId = purposeDetail?.parentSessionId?.trim() || activeSession?.parentSessionId?.trim();
  const sessionId = log.session_id?.trim() || rawParentId || '';
  const parentSessionId = resolveParentSessionId(sessionId, rawParentId);
  const rawSubagentTask = purposeDetail?.subagentTask?.trim() || activeSession?.subagentTask?.trim() || '';
  const sessionTitle =
    log.session_title?.trim() ||
    (sessionId ? sessionTitleMap?.get(sessionId) : undefined) ||
    (parentSessionId ? sessionTitleMap?.get(parentSessionId) : undefined) ||
    '';

  const hostEmail = log.host_account_email?.trim() ? displayEmail(log.host_account_email) : null;
  const routedEmail = log.routed_account_email?.trim() ? displayEmail(log.routed_account_email) : null;
  const isRelayed = Boolean(log.is_relayed || (log.host_account_email && log.routed_account_email && log.host_account_email !== log.routed_account_email));
  const wsInfo =
    (parentSessionId ? sessionWorkspaceMap?.get(parentSessionId) : undefined) ??
    (sessionId ? sessionWorkspaceMap?.get(sessionId) : undefined);

  return {
    id: log.id,
    statusCode: code,
    statusTone,
    statusText,
    mainTime,
    millisPart,

    phaseLabel,
    visualCategory,
    actionTarget: extractActionTarget(log),
    retryCount: log.retry_count || 0,
    sessionStep: purposeDetail?.stepNumber ?? null,
    checkpointIndex: log.checkpoint_index,
    isCompressionTask,
    isSubagent: log.is_subagent,
    parentSessionId,
    subagentTask: rawSubagentTask
      ? (isPrivacyMode ? maskActivityTitle(rawSubagentTask, true) : rawSubagentTask)
      : undefined,

    sessionId: sessionId || undefined,
    sessionTitle: isPrivacyMode ? maskActivityTitle(sessionTitle, true) : (sessionTitle || undefined),
    workspaceName: isPrivacyMode ? maskActivityProject(wsInfo?.name, true) : wsInfo?.name,
    workspacePath: isPrivacyMode ? undefined : wsInfo?.path,
    isPrivacyMode,

    displayModel: modelDisplay,
    upstreamModel: upstream || undefined,
    modelTooltip: upstream && upstream !== modelDisplay
      ? `${labels?.upstreamModelTooltip || (en ? 'Upstream actual model' : '上游实际模型')}: ${upstream}`
      : undefined,

    clientKind: clientInfo.kind,
    clientLabel: clientInfo.label,
    isOfficial: Boolean(log.is_official_passthrough || (isZero && !log.provider_name)),
    providerName: log.provider_name,
    routingStrategy: log.routing_strategy,
    strategyLabel,
    isRelayed,
    hostAccount: hostEmail,
    routedAccount: routedEmail,
    accountTooltip,
    routingReason: activityRoutingReason(log) || undefined,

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
      ? resolveModelContextProfile([upstream, log.model_id], modelConfig, officialCatalog)
      : undefined,
    contextBreakdown: parseContextBreakdownFromMetadata(log.extra_metadata_json),

    tokensPerSecond: genTps,
    costLabel: cost?.label || null,
    costTooltip: cost?.tooltip,

    errorMessage: log.error_message,
  };
}

export function buildStreamRowFromTickerDispatch(params: {
  dispatch: TickerAttribution;
  rawLog?: ActivityLog;
  en: boolean;
  isPrivacyMode?: boolean;
  modelConfig: AppConfig | null;
  officialCatalog: OfficialCatalogSnapshot | null;
  sessionTitleMap?: Map<string, string>;
  sessionWorkspaceMap?: Map<string, { name: string; path?: string }>;
  labels?: ActivityStreamLabels;
}): ActivityStreamRowItem {
  const {
    dispatch,
    rawLog,
    en,
    isPrivacyMode = false,
    modelConfig,
    officialCatalog,
    sessionTitleMap,
    sessionWorkspaceMap,
    labels,
  } = params;
  const statusCode = rawLog?.status_code ?? 0;
  const statusTone: ActivityStreamRowItem['statusTone'] = dispatch.isPending
    ? 'pending'
    : dispatch.statusTone === 'error'
      ? 'error'
      : dispatch.statusTone === 'neutral'
        ? 'neutral'
        : 'success';
  const statusText = dispatch.isPending
    ? (labels?.pending || (en ? 'Pending' : '请求中'))
    : dispatch.statusTone === 'error'
      ? (statusCode > 0 ? String(statusCode) : 'Err')
      : String(statusCode > 0 ? statusCode : 200);

  const timeParts = rawLog?.timestamp ? activityTimeParts(rawLog.timestamp, false) : null;
  const mainTime = timeParts ? timeParts.time : dispatch.timeStr;
  const millisPart = timeParts?.millis || '';

  const syntheticToolLog = !rawLog && dispatch.toolCallName
    ? { path: '/v1/generateContent', tool_call_name: dispatch.toolCallName }
    : null;
  const rawAuxState = rawLog ? parseCompressionState(rawLog.compression_state) : 'none';
  const rawAuxKind = rawAuxState !== 'none' && rawAuxState !== 'compressed' ? rawAuxState : undefined;
  let isSecondReview = false;
  if (rawAuxKind === 'agent_monitoring' && rawLog?.extra_metadata_json) {
    try {
      isSecondReview = JSON.parse(rawLog.extra_metadata_json)?.is_second_review === true;
    } catch {
      // ignore invalid metadata
    }
  }
  const phaseLabel = dispatch.isPending
    ? resolveLiveSessionActionLabel({
        phase: dispatch.phase,
        actionKind: rawAuxKind ?? dispatch.actionKind,
        toolCallName: dispatch.toolCallName || rawLog?.tool_call_name,
        actionLabel: dispatch.actionLabel,
        isSecondReview,
      }, en)
    : rawLog
      ? resolveEndpointPhaseLabel(rawLog, en)
      : syntheticToolLog || dispatch.actionKind
        ? resolveLiveSessionActionLabel({
            phase: 'COMPLETED',
            actionKind: dispatch.actionKind,
            toolCallName: dispatch.toolCallName,
            actionLabel: dispatch.actionLabel,
          }, en)
        : (en ? FLOW_PHASE_LABELS.COMPLETED.en : FLOW_PHASE_LABELS.COMPLETED.zh);
  const visualCategory = rawLog
    ? resolveEndpointVisualCategory(rawLog)
    : syntheticToolLog
      ? resolveEndpointVisualCategory(syntheticToolLog)
      : 'ai_chat';

  const modelDisplay = readableModelName(
    dispatch.requestedModel || dispatch.runtimeModel,
    dispatch.official && dispatch.requestedModel ? dispatch.requestedModel : dispatch.displayModel,
    modelConfig,
  );
  const upstreamModel = (dispatch.responseModel || dispatch.upstreamModel || '').replace(/^models\//i, '').trim();
  const modelTooltip = [
    `${en ? 'Requested model' : '请求模型'}: ${dispatch.requestedModel || modelDisplay}`,
    dispatch.runtimeModel && `${en ? 'Configured mapping' : '配置映射'}: ${dispatch.runtimeModel}`,
    dispatch.upstreamModel && `${en ? 'Sent upstream' : '实际发往'}: ${dispatch.upstreamModel}`,
    dispatch.responseModel && `${en ? 'Reported upstream' : '实际响应'}: ${dispatch.responseModel}`,
  ].filter(Boolean).join('\n');

  const purposeDetail = rawLog ? parseActivityPurposeDetail(rawLog) : null;
  const rawParentId = purposeDetail?.parentSessionId?.trim() || dispatch.parentSessionId?.trim();
  const sessionId = rawLog?.session_id?.trim() || dispatch.sessionId?.trim() || rawParentId || '';
  const parentSessionId = resolveParentSessionId(sessionId, rawParentId);
  const rawSubagentTask = purposeDetail?.subagentTask?.trim() || dispatch.subagentTask?.trim() || '';
  const wsInfo =
    (parentSessionId ? sessionWorkspaceMap?.get(parentSessionId) : undefined) ??
    (sessionId ? sessionWorkspaceMap?.get(sessionId) : undefined);
  const sessionTitle =
    rawLog?.session_title?.trim() ||
    dispatch.sessionTitle?.trim() ||
    (rawLog?.session_id ? sessionTitleMap?.get(rawLog.session_id.trim()) : undefined) ||
    (sessionId ? sessionTitleMap?.get(sessionId) : undefined) ||
    (parentSessionId ? sessionTitleMap?.get(parentSessionId) : undefined) ||
    '';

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

  const compressionMetrics = rawLog ? activityCompressionMetrics(rawLog, en) : null;
  const cost = rawLog ? activityCost(rawLog, en) : null;
  const conciseReason = extractConciseDispatchReason(dispatch.reason, dispatch.isPending, dispatch.statusTone);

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
    id: dispatch.id,
    statusCode,
    statusTone,
    statusText,
    mainTime,
    millisPart,

    phaseLabel,
    visualCategory,
    actionTarget: extractActionTarget(rawLog) || dispatch.actionTarget || null,
    retryCount: rawLog?.retry_count || 0,
    sessionStep: purposeDetail?.stepNumber ?? null,
    checkpointIndex: rawLog?.checkpoint_index,
    isCompressionTask: (rawLog?.compression_state || '').trim().toLowerCase() === 'compression_task',
    isSubagent: dispatch.isSubagent,
    parentSessionId,
    subagentTask: rawSubagentTask
      ? (isPrivacyMode ? maskActivityTitle(rawSubagentTask, true) : rawSubagentTask)
      : undefined,

    sessionId: sessionId || undefined,
    sessionTitle: isPrivacyMode ? maskActivityTitle(sessionTitle, true) : (sessionTitle || undefined),
    workspaceName: isPrivacyMode ? maskActivityProject(wsInfo?.name, true) : wsInfo?.name,
    workspacePath: isPrivacyMode ? undefined : wsInfo?.path,
    isPrivacyMode,

    displayModel: modelDisplay,
    upstreamModel: upstreamModel || undefined,
    modelTooltip,

    clientKind: clientInfo.kind,
    clientLabel: dispatch.source,
    isOfficial: dispatch.official,
    routingStrategy: rawLog?.routing_strategy,
    strategyLabel: strategyDisplay,
    isRelayed: hasDifferentHost,
    hostAccount: dispatch.official ? hostDisplay : null,
    routedAccount: dispatch.official ? routedDisplay : null,
    providerName: dispatch.official ? null : (dispatch.provider || '--'),
    accountTooltip,
    routingReason: conciseReason || undefined,
    routingReasonTitle: dispatch.reason || undefined,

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
    costLabel: cost?.label || null,
    costTooltip: cost?.tooltip,

    errorMessage: rawLog?.error_message,
  };
}
