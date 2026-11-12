import React, { useMemo } from 'react';
import {
  Activity,
  AppWindow,
  Bolt,
  Bot,
  Braces,
  Check,
  Clock,
  Code2,
  Copy,
  Cpu,
  Folder,
  Link2,
  MessageSquare,
  Minimize2,
  Monitor,
  RefreshCw,
  Terminal,
  Zap,
} from 'lucide-react';
import type { LucideIcon } from 'lucide-react';
import type { ActivityLog, AppConfig } from '../../types';
import type { ContextBreakdown, OfficialCatalogSnapshot } from '../../mygo';
import type { TickerAttribution } from '../Overview/tickerAttribution';
import { StudioTooltip } from '../../components/StudioTooltip';
import { ContextUsageIndicator } from '../../components/ContextUsageIndicator';
import { resolveModelContextProfile } from '../../utils/modelContextWindow';
import {
  formatContextTokensUpper,
  parseContextBreakdownFromMetadata,
  resolveContextUsage,
} from '../../utils/contextBreakdown';
import { readableModelName } from '../../utils/modelDisplayName';
import { classifyClientSource } from './clientClassifier';
import {
  displayActivityEmail,
  maskActivityProject,
  maskActivityTitle,
  maskActivitySessionId,
} from './displayPrivacy';
import { EndpointBadge } from './EndpointBadge';
import {
  resolveEndpointPhaseLabel,
  resolveEndpointVisualCategory,
  type ActivityEndpointVisualCategory,
} from './endpointClassifier';
import {
  activityAccountTooltip,
  activityCacheHitPercent,
  activityCompressionMetrics,
  activityContextTokens,
  activityCost,
  activityDuration,
  activityFirstOutputMs,
  activityGenerationTps,
  activityModelSubtitle,
  activityResponseModel,
  activityRoutingReason,
  activityTimeParts,
  activityTokenLabel,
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
  thirdPartyService?: string;
  subagent?: string;
  subagentTitle?: string;
  upstreamModelTooltip?: string;
  officialAccount?: string;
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

/** 客户端来源徽章图标 */
function clientSourceIcon(kind: string): LucideIcon {
  switch (kind) {
    case 'vscode':
      return Braces;
    case 'jetbrains':
    case 'ide':
      return Code2;
    case 'zed':
      return Zap;
    case 'xcode':
      return Monitor;
    case 'app':
      return AppWindow;
    case 'cli':
      return Terminal;
    default:
      return Code2;
  }
}

/** 路由策略徽章图标 */
function strategyIcon(strategy?: string | null, isRelayed?: boolean | null): LucideIcon {
  const raw = (strategy || '').trim().toUpperCase();
  const normalized = raw === 'SWRR' ? 'ROUND_ROBIN' : raw;
  switch (normalized) {
    case 'RESET_FIRST':
      return Clock;
    case 'ROUND_ROBIN':
      return RefreshCw;
    case 'STICKY_SESSION':
      return Link2;
    case 'FAILOVER_RELAY':
      return Bolt;
    default:
      return isRelayed ? Bolt : Activity;
  }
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

/** 搜索命中高亮 */
function highlightMatch(text: string, keyword: string): React.ReactNode {
  const kw = keyword.trim();
  if (!kw || !text) return text;
  const idx = text.toLowerCase().indexOf(kw.toLowerCase());
  if (idx < 0) return text;
  return (
    <>
      {text.slice(0, idx)}
      <mark className="bg-amber-100 text-amber-800 rounded px-0.5">{text.slice(idx, idx + kw.length)}</mark>
      {text.slice(idx + kw.length)}
    </>
  );
}

function compactDuration(ms: number): string {
  return activityDuration(ms).replace(' s', 's').replace(' ms', 'ms');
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
  return null;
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
}): ActivityStreamRowItem {
  const { log, en, includeDate = false, isPrivacyMode, modelConfig, officialCatalog, sessionTitleMap, sessionWorkspaceMap, labels } = params;
  const { time: mainTime, millis: millisPart } = activityTimeParts(log.timestamp, includeDate);
  const phaseLabel = log.status_code === 0 && !log.path?.trim()
    ? (labels?.pending || (en ? 'Request in progress' : '请求处理中'))
    : resolveEndpointPhaseLabel(log, en);
  const visualCategory = resolveEndpointVisualCategory(log);
  const modelDisplay = activityModelSubtitle(log, modelConfig, en);
  const upstream = activityResponseModel(log);
  const tokenTotal = activityTotalTokens(log);
  const ctxTokens = activityContextTokens(log);
  const genTps = activityGenerationTps(log);
  const cost = activityCost(log, en);

  const code = log.status_code || 0;
  const hasError = Boolean(log.error_source || log.error_message);
  const isCancelled = log.error_source === 'REQUEST_CANCELLED';
  const isZero = code === 0 && !hasError;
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
  const sessionId = log.session_id?.trim() || purposeDetail?.parentSessionId?.trim() || '';
  const sessionTitle =
    log.session_title?.trim() ||
    (log.session_id ? sessionTitleMap?.get(log.session_id.trim()) : undefined) ||
    (purposeDetail?.parentSessionId ? sessionTitleMap?.get(purposeDetail.parentSessionId.trim()) : undefined) ||
    '';

  const hostEmail = log.host_account_email?.trim() ? displayEmail(log.host_account_email) : null;
  const routedEmail = log.routed_account_email?.trim() ? displayEmail(log.routed_account_email) : null;
  const isRelayed = Boolean(log.is_relayed || (log.host_account_email && log.routed_account_email && log.host_account_email !== log.routed_account_email));
  const wsInfo = sessionId ? sessionWorkspaceMap?.get(sessionId) : undefined;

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
    isOfficial: true,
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
    tokenTooltip: activityTokenTooltip(log, tokenTotal ?? ((log.input_tokens ?? 0) + (log.output_tokens ?? 0)), en),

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

  const phaseLabel = rawLog
    ? (statusCode === 0 && !rawLog.path?.trim()
      ? (en ? 'Request in progress' : '请求处理中')
      : resolveEndpointPhaseLabel(rawLog, en))
    : (dispatch.isPending
      ? (en ? 'Generating' : '对话生成')
      : (en ? 'Chat reply' : '会话回复'));
  const visualCategory = rawLog ? resolveEndpointVisualCategory(rawLog) : 'ai_chat';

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
  const sessionId = rawLog?.session_id?.trim() || purposeDetail?.parentSessionId?.trim() || dispatch.sessionId?.trim() || '';
  const wsInfo = sessionId ? sessionWorkspaceMap?.get(sessionId) : undefined;
  const sessionTitle =
    rawLog?.session_title?.trim() ||
    dispatch.sessionTitle?.trim() ||
    (rawLog?.session_id ? sessionTitleMap?.get(rawLog.session_id.trim()) : undefined) ||
    (purposeDetail?.parentSessionId ? sessionTitleMap?.get(purposeDetail.parentSessionId.trim()) : undefined) ||
    (dispatch.sessionId ? sessionTitleMap?.get(dispatch.sessionId.trim()) : undefined) ||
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
    actionTarget: extractActionTarget(rawLog),
    retryCount: rawLog?.retry_count || 0,
    sessionStep: purposeDetail?.stepNumber ?? null,
    checkpointIndex: rawLog?.checkpoint_index,
    isCompressionTask: (rawLog?.compression_state || '').trim().toLowerCase() === 'compression_task',
    isSubagent: dispatch.isSubagent,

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

export interface ActivityStreamRowProps {
  item: ActivityStreamRowItem;
  en: boolean;
  isSelected?: boolean;
  clickable?: boolean;
  searchTerm?: string;
  copiedSessionId?: string | null;
  ariaLabel?: string;
  labels?: ActivityStreamLabels;
  onClick?: () => void;
  onCopySessionId?: (sessionId: string, e: React.MouseEvent) => void;
}

/**
 * 方案 B（优化版）：会话聚落时间线 + 显式上下文占比进度条统一视图。
 * 供「调用日志」与「中枢最近调度记录」共同复用。
 */
const ActivityStreamRowComponent: React.FC<ActivityStreamRowProps> = ({
  item,
  en,
  isSelected = false,
  clickable = true,
  searchTerm = '',
  copiedSessionId,
  ariaLabel,
  labels,
  onClick,
  onCopySessionId,
}) => {
  const ClientIcon = clientSourceIcon(item.clientKind);
  const StrategyIcon = strategyIcon(item.routingStrategy, item.isRelayed);
  const highlight = (text: string) => highlightMatch(text, searchTerm);

  const isPending = item.statusTone === 'pending';
  const isError = item.statusTone === 'error';
  const isCancelled = item.statusTone === 'cancelled';

  const firstTokenMs = item.firstTokenMs ?? null;
  const firstTone = firstTokenMs === null || firstTokenMs === 0
    ? 'text-[var(--studio-text-muted)]'
    : firstTokenMs <= 3000
      ? 'text-emerald-600 dark:text-emerald-400'
      : firstTokenMs <= 8000
        ? 'text-[var(--studio-text-primary)]'
        : firstTokenMs <= 15000
          ? 'text-amber-600 dark:text-amber-400'
          : 'text-rose-600 dark:text-rose-400';

  const durationTone = item.durationMs <= 0
    ? 'text-[var(--studio-text-muted)]'
    : item.durationMs <= 6000
      ? 'text-[var(--studio-text-primary)]'
      : item.durationMs <= 18000
        ? 'text-amber-600 dark:text-amber-400'
        : 'text-rose-600 dark:text-rose-400';

  const latencyIconTone =
    (firstTokenMs !== null && firstTokenMs > 15000) || item.durationMs > 18000
      ? 'text-rose-500'
      : (firstTokenMs !== null && firstTokenMs > 8000) || item.durationMs > 6000
        ? 'text-amber-500'
        : 'text-emerald-500';

  const isUpstreamDifferent = Boolean(
    item.upstreamModel &&
    item.upstreamModel.replace(/^models\//i, '').toLowerCase() !==
    item.displayModel.replace(/^models\//i, '').toLowerCase(),
  );

  // 解析上下文真实配额与占比
  const contextTokens = item.contextTokens != null && item.contextTokens > 0 ? item.contextTokens : 0;
  const contextUsage = useMemo(
    () => (contextTokens > 0 ? resolveContextUsage(contextTokens, item.contextLimitProfile, item.contextBreakdown) : null),
    [contextTokens, item.contextLimitProfile, item.contextBreakdown],
  );

  const hasLimit = Boolean(contextUsage && contextUsage.contextLimit > 0);
  const totalPct = contextUsage?.totalPct ?? 0;
  const pctRatio = hasLimit ? Math.min(100, Math.max(0, totalPct)) : 0;
  const pctStr = hasLimit ? (totalPct >= 10 ? `${Math.round(totalPct)}%` : `${totalPct.toFixed(1)}%`) : '';
  const usedTokensUpper = contextTokens > 0 ? formatContextTokensUpper(contextTokens) : '';
  const limitTokensUpper = hasLimit ? formatContextTokensUpper(contextUsage!.contextLimit) : '';

  const isHighContext = totalPct >= 90;
  const isMediumContext = totalPct >= 75 && totalPct < 90;

  const pctToneColor = isHighContext
    ? 'text-rose-600 dark:text-rose-400'
    : isMediumContext
      ? 'text-amber-600 dark:text-amber-400'
      : 'text-[var(--md-sys-color-primary)] dark:text-sky-400';

  const barFillColor = isHighContext
    ? 'bg-rose-500 dark:bg-rose-400'
    : isMediumContext
      ? 'bg-amber-500 dark:bg-amber-400'
      : 'bg-[var(--md-sys-color-primary)]';

  const barTrackColor = isHighContext
    ? 'bg-rose-100 dark:bg-rose-950/60'
    : isMediumContext
      ? 'bg-amber-100 dark:bg-amber-950/50'
      : 'bg-slate-200/80 dark:bg-slate-700/60';

  const indicatorBoxTone = isHighContext
    ? 'border-rose-200 dark:border-rose-900/60 bg-rose-50/40 dark:bg-rose-950/25 hover:bg-rose-50/70 dark:hover:bg-rose-900/35'
    : isMediumContext
      ? 'border-amber-200 dark:border-amber-900/50 bg-amber-50/25 dark:bg-amber-950/15 hover:bg-amber-50/60 dark:hover:bg-amber-900/30'
      : 'border-[color-mix(in_srgb,var(--md-sys-color-outline-variant)_80%,transparent)] hover:bg-[var(--md-sys-color-surface)]';

  const hasIn = item.inputTokens != null && item.inputTokens > 0;
  const hasOut = item.outputTokens != null && item.outputTokens > 0;
  const hasCache = Boolean(item.compressionSummary) || (item.cacheHitPct != null && item.cacheHitPct > 0);
  const hasTps = item.tokensPerSecond != null && item.tokensPerSecond > 0;
  const hasLeftTelemetry = hasIn || hasOut || hasCache || (firstTokenMs != null && firstTokenMs > 0) || hasTps;

  const accountLabel = item.isOfficial ? item.routedAccount : item.providerName;
  const showRelayedHost = Boolean(
    item.isOfficial && item.isRelayed && item.hostAccount && item.routedAccount && item.hostAccount !== item.routedAccount,
  );

  const isPrivacy = Boolean(item.isPrivacyMode);

  const sessionBody = item.sessionTitle ? (
    <>
      <MessageSquare size={13} className="shrink-0 text-[var(--studio-text-accent)] opacity-85" />
      <span className="truncate font-bold text-[13.5px] text-[var(--studio-text-primary)]">
        {highlight(item.sessionTitle)}
      </span>
    </>
  ) : item.sessionId ? (
    <span className="font-mono text-xs text-[var(--studio-text-secondary)] font-medium truncate opacity-85">
      ID: {isPrivacy ? maskActivitySessionId(item.sessionId, true) : item.sessionId.slice(0, 8)}
    </span>
  ) : (
    <span className="font-sans text-xs text-[var(--studio-text-secondary)] font-medium opacity-70 select-none">
      {en ? 'System Task' : '系统任务'}
    </span>
  );

  const sessionCopyTooltip = copiedSessionId === item.sessionId
    ? (en ? 'Copied to clipboard' : '已复制')
    : item.sessionTitle
      ? `${en ? 'Click to copy session ID' : '点击复制会话 ID'}${item.sessionId ? `\nID: ${isPrivacy ? maskActivitySessionId(item.sessionId, true) : item.sessionId}` : ''}`
      : (en ? 'Click to copy session ID' : '点击复制会话 ID');

  const sessionTooltip = item.sessionTitle
    ? `${en ? 'Session' : '所属会话'}: ${item.sessionTitle}${item.sessionId ? `\nID: ${isPrivacy ? maskActivitySessionId(item.sessionId, true) : item.sessionId}` : ''}${item.sessionStep != null ? `\n${en ? 'Turn Step' : '关联步数'}: #${item.sessionStep}` : ''}${onCopySessionId && item.sessionId ? `\n${en ? 'Click to copy session ID' : '点击复制完整会话 ID'}` : ''}`
    : item.sessionId
      ? `${en ? 'Session ID' : '会话 ID'}: ${isPrivacy ? maskActivitySessionId(item.sessionId, true) : item.sessionId}${item.sessionStep != null ? `\n${en ? 'Turn Step' : '关联步数'}: #${item.sessionStep}` : ''}${onCopySessionId ? `\n${en ? 'Click to copy' : '点击复制'}` : ''}`
      : (en ? 'System Task' : '系统任务');

  const statusDotClass = isPending
    ? 'bg-sky-500 ring-2 ring-sky-500/30 animate-pulse'
    : isError
      ? 'bg-rose-500'
      : isCancelled || item.statusTone === 'neutral'
        ? 'bg-slate-400'
        : 'bg-emerald-500';

  const statusToneClass = isPending
    ? 'text-sky-700 dark:text-sky-400'
    : isError
      ? 'text-rose-700 dark:text-rose-400'
      : isCancelled || item.statusTone === 'neutral'
        ? 'text-[var(--studio-text-secondary)]'
        : 'text-emerald-700 dark:text-emerald-400';

  return (
    <div
      data-log-item="true"
      onClick={clickable ? onClick : undefined}
      aria-label={ariaLabel}
      className={`dispatch-table-row group relative py-1.5 select-text ${
        clickable ? 'cursor-pointer' : ''
      }`}
    >
      {/* 核心卡片容器（去除外部左轨，卡片占满宽度；三层清晰结构） */}
      <div
        className={`@container w-full rounded-xl border border-[color-mix(in_srgb,var(--md-sys-color-outline-variant)_85%,transparent)] bg-[var(--md-sys-color-surface)] shadow-2xs transition-all duration-150 overflow-hidden ${
          isSelected
            ? 'ring-2 ring-[var(--md-sys-color-primary)] border-[var(--md-sys-color-primary)] bg-[color-mix(in_srgb,var(--md-sys-color-primary-container)_25%,var(--md-sys-color-surface))] shadow-xs'
            : isError
              ? 'border-rose-300 dark:border-rose-900/70 bg-[color-mix(in_srgb,var(--md-sys-color-error-container)_12%,var(--md-sys-color-surface))] hover:border-rose-400'
              : 'hover:border-[var(--md-sys-color-primary)]/50 hover:bg-[color-mix(in_srgb,var(--md-sys-color-surface-container-high)_35%,var(--md-sys-color-surface))] hover:shadow-xs'
        } ${isPending ? 'bg-[color-mix(in_srgb,var(--md-sys-color-primary)_6%,transparent)]' : ''}`}
      >
        {/* 卡片主内容区（内衬两层） */}
        <div className="px-4 pt-3 pb-2.5 flex flex-col gap-2">
          {/* 首行：客户端 · 会话标题 · 调度策略 · 账号信息  <--->  时间 · 状态 */}
          <div className="flex items-center justify-between gap-3 text-xs min-w-0">
            {/* 左侧信息流：客户端 会话标题 调度策略 账号信息 */}
            <div className="flex items-center gap-2 min-w-0 flex-1 text-[var(--studio-text-secondary)] font-mono text-xs overflow-hidden whitespace-nowrap">
              {/* 1. 客户端 */}
              <span className="inline-flex items-center gap-1 font-semibold text-[var(--studio-text-primary)] shrink-0 whitespace-nowrap">
                <ClientIcon size={12.5} className="text-[var(--studio-text-secondary)] shrink-0" />
                <span>{item.clientLabel}</span>
              </span>

              {/* 所属工作区 / 工程目录 */}
              {item.workspaceName && (
                <>
                  <span className="text-[var(--studio-text-tertiary)] opacity-60 font-bold select-none">·</span>
                  <span
                    className="inline-flex items-center gap-1 font-mono text-xs text-[var(--studio-text-secondary)] font-medium shrink-0 max-w-[150px] @[900px]:max-w-[240px] @[1180px]:max-w-[340px] @[1360px]:max-w-[460px] @[1540px]:max-w-none truncate select-text cursor-default"
                    title={item.workspacePath ? `${item.workspaceName}\n${item.workspacePath}` : item.workspaceName}
                  >
                    <Folder size={12} className="shrink-0 text-[var(--studio-text-secondary)] opacity-75" />
                    <span className="truncate">{highlight(item.workspaceName)}</span>
                  </span>
                </>
              )}

              {/* 2. 会话标题或系统任务槽位（宽屏时自适应展开完整显示） */}
              <span className="text-[var(--studio-text-tertiary)] opacity-60 font-bold select-none">·</span>
              <div className="min-w-0 shrink max-w-[280px] @[820px]:max-w-[440px] @[1120px]:max-w-[640px] @[1360px]:max-w-[880px] @[1540px]:max-w-none overflow-hidden">
                {item.sessionId && onCopySessionId ? (
                  <StudioTooltip
                    position="above"
                    maxWidth={460}
                    className="min-w-0 flex items-center overflow-hidden"
                    text={sessionCopyTooltip}
                  >
                    <button
                      type="button"
                      onClick={(e) => {
                        e.stopPropagation();
                        onCopySessionId(item.sessionId!, e);
                      }}
                      className="inline-flex items-center gap-1.5 text-left hover:text-[var(--studio-text-accent)] transition-colors cursor-pointer group/title max-w-full"
                    >
                      {sessionBody}
                      {copiedSessionId === item.sessionId ? (
                        <Check size={12} className="shrink-0 text-emerald-600" />
                      ) : (
                        <Copy size={11} className="shrink-0 opacity-0 group-hover/title:opacity-85 transition-opacity text-[var(--studio-text-secondary)]" />
                      )}
                    </button>
                  </StudioTooltip>
                ) : (
                  <div className="inline-flex items-center gap-1.5 max-w-full" title={sessionTooltip}>
                    {sessionBody}
                  </div>
                )}
              </div>

              {/* 子代理会话身份微标（标在会话旁，明确调用者身份） */}
              {item.isSubagent && (
                <span
                  className="inline-flex shrink-0 items-center gap-1 rounded px-1.5 py-[1px] text-[11px] font-semibold bg-indigo-500/15 text-indigo-700 dark:text-indigo-300 border border-indigo-200 dark:border-indigo-800/40 select-none"
                  title={labels?.subagentTitle || (en ? 'Subagent session' : '该请求来自子代理（Subagent）会话')}
                >
                  <Bot size={11} className="shrink-0" />
                  <span>{labels?.subagent || (en ? 'Subagent' : '子代理')}</span>
                </span>
              )}
            </div>

            {/* 右侧：时间和状态 */}
            <div className="shrink-0 flex items-center gap-2 font-mono text-xs tabular-nums whitespace-nowrap">
              <span className="text-[var(--studio-text-secondary)] font-semibold tabular-nums">
                {item.mainTime}
                {item.millisPart && <span className="text-[10.5px] text-[var(--studio-text-tertiary)] font-normal">{item.millisPart}</span>}
              </span>

              <span className="text-[var(--studio-text-tertiary)] opacity-60 font-bold select-none">·</span>

              <span className={`inline-flex items-center gap-1.5 font-bold tabular-nums ${statusToneClass}`}>
                <span className={`size-2 rounded-full ${statusDotClass} shrink-0`} />
                <span>{item.statusText}</span>
              </span>
            </div>
          </div>

          {/* 第二行：动作微标 → 调度与账号 → 模型路由（按分段分隔块展示） */}
          <div className="flex items-center gap-3 min-w-0 pt-0.5 min-h-[26px]">
            {/* 左侧分段信息流：动作微标 · 调度策略与账号 · 模型路由 */}
            <div className="flex items-center gap-2 @[900px]:gap-2.5 min-w-0 flex-1 overflow-hidden font-mono text-xs whitespace-nowrap">
              {/* 1. 动作微标 */}
              <div className="inline-flex shrink-0 items-center gap-1.5 min-w-0">
                <EndpointBadge
                  label={item.phaseLabel}
                  category={item.visualCategory}
                  target={item.actionTarget}
                  retryCount={item.retryCount}
                  retryLabel={`${en ? 'Retry' : '重试'} ${item.retryCount}`}
                />

                {item.isCompressionTask && item.checkpointIndex != null && (
                  <span
                    className="shrink-0 font-mono text-xs font-bold text-teal-800 dark:text-teal-300 bg-teal-50 dark:bg-teal-950/40 px-1.5 py-[1px] rounded border border-teal-200 dark:border-teal-800/40 select-none"
                    title={`${en ? 'Checkpoint' : '检查点序号'}: #${item.checkpointIndex}`}
                  >
                    #{item.checkpointIndex}
                  </span>
                )}
              </div>

              {/* 2. 调度策略与账号信息（独立分段胶囊块，宽屏时充分展开账号邮箱） */}
              {(item.strategyLabel || accountLabel) && (
                <div className="inline-flex shrink-0 @[1540px]:shrink items-center gap-1.5 px-2 py-0.5 rounded-lg text-xs bg-[color-mix(in_srgb,var(--md-sys-color-surface-variant)_45%,transparent)] border border-[color-mix(in_srgb,var(--md-sys-color-outline-variant)_50%,transparent)]">
                  {item.strategyLabel && (
                    <span className="inline-flex items-center gap-1 font-semibold text-[var(--studio-text-primary)]">
                      <StrategyIcon size={11} className="text-[var(--studio-text-secondary)] shrink-0" />
                      <span className="whitespace-nowrap">{item.strategyLabel}</span>
                    </span>
                  )}

                  {item.strategyLabel && accountLabel && (
                    <span className="text-[var(--studio-text-tertiary)] opacity-40 font-bold select-none">·</span>
                  )}

                  {accountLabel && (
                    <StudioTooltip
                      position="above"
                      maxWidth={560}
                      className="min-w-0 flex items-center shrink"
                      text={item.accountTooltip}
                    >
                      {showRelayedHost ? (
                        <div className="flex items-center gap-1 min-w-0 cursor-help font-mono text-xs">
                          <span
                            className="hidden @[960px]:inline text-[var(--studio-text-secondary)] opacity-80 max-w-[140px] @[1000px]:max-w-[200px] @[1180px]:max-w-[280px] @[1360px]:max-w-[380px] @[1540px]:max-w-none truncate"
                            title={item.hostAccount || undefined}
                          >
                            {item.hostAccount}
                          </span>
                          <span className="hidden @[960px]:inline text-emerald-600 dark:text-emerald-400 font-bold text-[11px] shrink-0 mx-0.5">
                            ➔
                          </span>
                          <span
                            className="font-mono text-xs text-[var(--studio-text-primary)] font-bold truncate max-w-[160px] @[1000px]:max-w-[220px] @[1180px]:max-w-[300px] @[1360px]:max-w-[400px] @[1540px]:max-w-none"
                            title={item.routedAccount || undefined}
                          >
                            {item.routedAccount}
                          </span>
                        </div>
                      ) : (
                        <span
                          className={`font-mono text-xs truncate cursor-help max-w-[200px] @[1000px]:max-w-[280px] @[1180px]:max-w-[380px] @[1360px]:max-w-[500px] @[1540px]:max-w-none ${
                            accountLabel === '--'
                              ? 'text-[var(--studio-text-tertiary)]'
                              : 'text-[var(--studio-text-primary)] font-semibold'
                          }`}
                        >
                          {accountLabel}
                        </span>
                      )}
                    </StudioTooltip>
                  )}
                </div>
              )}

              {/* 3. 模型路由（独立分段胶囊块，宽屏时完整展示模型全称） */}
              {(item.displayModel || item.upstreamModel) && (
                <div className="inline-flex items-center gap-1.5 px-2 py-0.5 rounded-lg text-xs bg-[color-mix(in_srgb,var(--md-sys-color-surface-variant)_45%,transparent)] border border-[color-mix(in_srgb,var(--md-sys-color-outline-variant)_50%,transparent)] min-w-0 shrink overflow-hidden">
                  <Cpu size={12} className="text-[var(--studio-text-secondary)] shrink-0" />
                  <StudioTooltip
                    position="above"
                    maxWidth={560}
                    className="min-w-0 flex items-center gap-1.5 overflow-hidden shrink"
                    text={item.modelTooltip}
                  >
                    {isUpstreamDifferent ? (
                      <div className="flex items-center gap-1.5 font-mono text-xs">
                        <span className="hidden @[800px]:inline text-[var(--studio-text-secondary)] font-medium truncate max-w-[180px] @[1000px]:max-w-[240px] @[1180px]:max-w-[320px] @[1360px]:max-w-[420px] @[1540px]:max-w-none">
                          {highlight(item.displayModel)}
                        </span>
                        <span className="hidden @[800px]:inline text-[var(--studio-text-accent)] font-bold shrink-0 mx-0.5">➔</span>
                        <span className="font-bold text-[var(--studio-text-primary)] truncate max-w-[240px] @[1000px]:max-w-[320px] @[1180px]:max-w-[420px] @[1360px]:max-w-[560px] @[1540px]:max-w-none">
                          {highlight(item.upstreamModel!)}
                        </span>
                      </div>
                    ) : (
                      <span className="font-mono text-xs font-bold text-[var(--studio-text-primary)] truncate max-w-[320px] @[1000px]:max-w-[440px] @[1180px]:max-w-[580px] @[1360px]:max-w-[760px] @[1540px]:max-w-none">
                        {highlight(item.displayModel)}
                      </span>
                    )}
                  </StudioTooltip>
                </div>
              )}
            </div>
          </div>
        </div>

        {/* 第三行：Token 消耗 + 费用 + 缓存 + 耗时 + 首字 + 速率  <--->  右侧 上下文水位仪与占比条 */}
        <div
          className="flex items-center justify-between gap-3 px-4 py-2 bg-[color-mix(in_srgb,var(--md-sys-color-surface-variant)_45%,transparent)] border-t border-[color-mix(in_srgb,var(--md-sys-color-outline-variant)_70%,transparent)] font-mono text-xs tabular-nums whitespace-nowrap"
          title={item.tokenTooltip}
        >
          {/* 左侧度量集群：Token 消耗后面紧跟费用 */}
          <div className="flex items-center gap-3 @[800px]:gap-3.5 min-w-0 text-[var(--studio-text-secondary)] overflow-x-auto">
            {(hasIn || hasOut) && (
              <span className="inline-flex items-center gap-1">
                {hasIn && (
                  <span>
                    <span className="text-[11px] text-[var(--studio-text-secondary)] font-medium">In </span>
                    <strong className="font-bold text-[var(--studio-text-primary)]">{activityTokenLabel(item.inputTokens!)}</strong>
                  </span>
                )}
                {hasIn && hasOut && <span className="text-[var(--studio-text-tertiary)] opacity-50 select-none">/</span>}
                {hasOut && (
                  <span>
                    <span className="text-[11px] text-[var(--studio-text-secondary)] font-medium">Out </span>
                    <strong className="font-bold text-[var(--studio-text-primary)]">{activityTokenLabel(item.outputTokens!)}</strong>
                  </span>
                )}
              </span>
            )}

            {/* 费用展示在 Token 消耗后面 */}
            {item.costLabel && (
              <span
                className="font-bold text-[var(--studio-text-accent)] cursor-help text-xs"
                title={item.costTooltip}
              >
                {item.costLabel}
              </span>
            )}

            {item.compressionSummary ? (
              <span
                className="inline-flex items-center gap-1 font-bold text-teal-700 dark:text-teal-300"
                title={item.compressionTooltip || undefined}
              >
                <Minimize2 size={11} className="shrink-0" />
                <span>{item.compressionSummary}</span>
              </span>
            ) : item.cacheHitPct != null && item.cacheHitPct > 0 ? (
              <span className="inline-flex items-center gap-1 font-bold text-emerald-700 dark:text-emerald-400">
                <span>{en ? 'Cache' : '缓存命中'} <strong className="font-extrabold">{Math.round(item.cacheHitPct)}%</strong></span>
                {item.cacheReadTokens != null && item.cacheReadTokens > 0 && (
                  <span className="hidden @[1040px]:inline font-medium text-[var(--studio-text-secondary)]">
                    ({activityTokenLabel(item.cacheReadTokens)})
                  </span>
                )}
              </span>
            ) : null}

            {/* 首字 (TTFT) */}
            {firstTokenMs != null && firstTokenMs > 0 && (
              <span className="hidden @[680px]:inline">
                <span className="text-[11px] text-[var(--studio-text-secondary)] font-medium">{en ? 'TTFT ' : '首字 '}</span>
                <strong className={`font-bold ${firstTone}`}>{compactDuration(firstTokenMs)}</strong>
              </span>
            )}

            {/* 耗时 (Duration) */}
            <span className="inline-flex items-center gap-1">
              <Zap size={11} className={`shrink-0 ${latencyIconTone}`} />
              <span className="text-[11px] text-[var(--studio-text-secondary)] font-medium">{en ? 'Duration ' : '耗时 '}</span>
              <strong className={`font-bold ${durationTone}`}>{compactDuration(item.durationMs)}</strong>
            </span>

            {item.tokensPerSecond != null && item.tokensPerSecond > 0 && (
              <span className="hidden @[860px]:inline text-sky-700 dark:text-sky-300 font-bold">
                {Math.round(item.tokensPerSecond)} tok/s
              </span>
            )}

            {!hasLeftTelemetry && !item.costLabel && (
              <span className="text-[var(--studio-text-secondary)] font-medium">
                {isPending ? (en ? 'Awaiting metrics...' : '指标收集中...') : '—'}
              </span>
            )}
          </div>

          {/* 右侧上下文水位仪：移除左侧圆环，仅保留横向进度条与清晰占比，支持点击打开拆解弹窗 */}
          <div className="shrink-0 flex items-center">
            {contextTokens > 0 ? (
              <ContextUsageIndicator
                contextTokens={contextTokens}
                contextLimit={item.contextLimitProfile}
                breakdown={item.contextBreakdown}
                size="xs"
                hideRing={true}
                className={`shadow-2xs border !py-1 !px-2.5 rounded-lg transition-colors cursor-pointer ${indicatorBoxTone}`}
              >
                <div className="inline-flex items-center gap-2 font-mono text-xs leading-none">
                  {/* 文字说明：已用 / 配置上限 */}
                  <span className="text-[var(--studio-text-primary)]">
                    <span className="text-[var(--studio-text-secondary)] font-medium text-[11px]">{en ? 'Ctx ' : '上下文 '}</span>
                    <strong className="font-bold text-[var(--studio-text-primary)]">{usedTokensUpper}</strong>
                    {hasLimit && (
                      <span className="text-[var(--studio-text-tertiary)] text-[11px] font-semibold ml-0.5">
                        / {limitTokensUpper}
                      </span>
                    )}
                  </span>

                  {/* 显式横向进度条与清晰百分比 */}
                  {hasLimit && (
                    <div className="flex items-center gap-2 pl-2 border-l border-[var(--md-sys-color-outline-variant)]">
                      {/* 微型横向进度条 */}
                      <div className={`w-14 h-2 rounded-full overflow-hidden shrink-0 ${barTrackColor}`}>
                        <div
                          className={`h-full rounded-full transition-all duration-300 ${barFillColor}`}
                          style={{ width: `${pctRatio}%` }}
                        />
                      </div>
                      {/* 百分比数字 */}
                      <span className={`font-bold text-xs min-w-[30px] text-right ${pctToneColor}`}>
                        {pctStr}
                      </span>
                    </div>
                  )}
                </div>
              </ContextUsageIndicator>
            ) : item.totalTokens != null && item.totalTokens > 0 ? (
              <span className="font-bold text-[var(--studio-text-primary)] text-xs">
                {activityTokenLabel(item.totalTokens)} tok
              </span>
            ) : null}
          </div>
        </div>

        {/* 可选错误说明条 */}
        {item.errorMessage?.trim() && (
          <div className="line-clamp-2 break-all font-mono text-xs text-rose-700 dark:text-rose-300 bg-rose-50 dark:bg-rose-950/40 px-4 py-2 border-t border-rose-200 dark:border-rose-900/60 font-medium">
            {highlight(item.errorMessage)}
          </div>
        )}
      </div>
    </div>
  );
};

export const ActivityStreamRow = React.memo(ActivityStreamRowComponent);
