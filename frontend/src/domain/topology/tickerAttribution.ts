import { unknownModelName, type ModelDisplayNameConfig } from '../model/modelDisplayName';
import type { ActivityLog } from '../../types';
import type { ContextBreakdown } from '../../types/ipc';
import { accountPoolStrategyLabel } from '../quota/accountPoolStrategy';
import { resolveLiveSessionActionLabel } from '../../utils/actionLabels.ts';
import { activityFirstOutputMs, activityGenerationTps, selectionReason } from '../activity/activityPresentation';
import { activityCacheHitPercent } from '../activity/activityRow';
import {
  formatClockTime,
  HOST_DISPLAY_NAME,
  identityDisplayName,
  requestedModelDisplayName,
  parseModelIdentity,
  composeModelLabel,
  isPhaseInFlight,
  maskOverviewEmail,
  type TickerQueueItem,
  type TopologySession,
} from './types';

export interface TickerAttribution extends TickerQueueItem {
  official: boolean;
  source: string;
  sessionId?: string;
  parentSessionId?: string;
  subagentTask?: string;
  subagentTypeName?: string;
  subagentRole?: string;
  subagentRoleBucket?: string;
  subagentPolicyMatch?: string;
  sessionTitle?: string;
  isSubagent: boolean;
  isRelayed: boolean;
  requestedModel: string;
  requestedModelLabel: string;
  runtimeModel: string;
  displayModel: string;
  upstreamModel: string;
  responseModel: string;
  account: string;
  /** 未脱敏的原始官方账号邮箱（仅用于查找账号等级等内部匹配，不直接渲染） */
  accountRaw?: string;
  /** 实际路由账号 ID（用于精准匹配账号池与配额快照） */
  accountId?: string;
  hostAccount: string;
  provider: string;
  strategyLabel: string;
  reason: string;
  reasonDetail: string;
  statusText: string;
  statusTone: 'pending' | 'success' | 'error' | 'neutral';
  durationMs: number;
  contextTokens: number | null;
  contextBreakdown?: ContextBreakdown | null;
  inputTokens: number | null;
  outputTokens: number | null;
  cacheReadTokens: number | null;
  cacheWriteTokens: number | null;
  totalTokens: number | null;
  tokensPerSecond: number | null;
  firstTokenMs: number | null;
  cacheHitPercent: number | null;
  timeStr: string;
  phase?: string;
  actionKind?: string;
  actionLabel?: string;
  toolCallName?: string;
  actionTarget?: string;
  backgroundTaskCount?: number;
}

function parseMetadata(raw: string | null | undefined): Record<string, unknown> {
  try {
    const value: unknown = JSON.parse(raw || '{}');
    return value && typeof value === 'object' && !Array.isArray(value)
      ? value as Record<string, unknown>
      : {};
  } catch {
    return {};
  }
}

// Empty strings are captured values, not permission to reuse an older snapshot.
function capturedText(...values: unknown[]): string {
  return values.find((value): value is string => typeof value === 'string') ?? '';
}

function firstNonBlankText(...values: unknown[]): string {
  for (const value of values) {
    if (typeof value === 'string' && value.trim() !== '') return value;
  }
  return '';
}

function isRelayDisabledReason(rawReason: string): boolean {
  return /^Relay disabled\b/i.test(rawReason.trim());
}

function nonnegative(value: number | null | undefined): number | null {
  return typeof value === 'number' && Number.isFinite(value) && value >= 0 ? value : null;
}

function strategyLabel(strategy: string, en: boolean, rawReason = ''): string {
  if (strategy.trim()) {
    return accountPoolStrategyLabel(strategy, undefined, en ? 'en-US' : 'zh-CN');
  }
  if (isRelayDisabledReason(rawReason)) {
    return en ? 'Direct' : '官方直连';
  }
  return en ? 'Strategy not recorded' : '策略未记录';
}

/** Only describe the observed request outcome, never infer an account's remaining quota. */
function outcomeReason(log: ActivityLog | undefined, status: ReturnType<typeof requestStatus>, en: boolean): string {
  if (status.isPending || status.statusTone === 'success') return '';
  if (status.statusTone === 'neutral') return status.statusText;
  switch (log?.error_source) {
    case 'REQUEST_CANCELLED': return en ? 'Request cancelled' : '请求已取消';
    case 'UPSTREAM_TRANSPORT': return en ? 'Communication with upstream failed' : '与模型服务通信失败';
    case 'DOWNSTREAM_TRANSPORT': return en ? 'Connection interrupted while returning the reply' : '回传结果时网络中断';
    case 'UPSTREAM_PROTOCOL': return en ? 'Could not parse the upstream response' : '模型返回数据解析失败';
    case 'ACCOUNT_POOL_PREFLIGHT': return en ? 'No eligible account (quota, rate limit, or model permission)' : '无符合额度或模型权限的可用账号';
    case 'STUDIO_ADAPTER': return en ? 'Response conversion failed' : '响应数据格式转换失败';
    case 'STUDIO_PROXY': return en ? 'The local proxy could not complete the request' : '本地代理处理请求失败';
    case 'UPSTREAM_RESPONSE':
      if (log.status_code === 429) return en ? 'Upstream returned HTTP 429 (rate limited)' : '模型服务触发 429 限流';
      if (log.status_code >= 400) return en ? `Upstream returned HTTP ${log.status_code}` : `模型服务返回 HTTP ${log.status_code}`;
      return en ? 'Upstream reported an error' : '模型服务返回异常';
    default: return status.statusText;
  }
}

function requestStatus(
  session: TopologySession | undefined,
  log: ActivityLog | undefined,
  en: boolean,
): Pick<TickerAttribution, 'isPending' | 'statusText' | 'statusTone'> {
  const phase = session?.phase;
  if (!log && phase && isPhaseInFlight(phase)) {
    const statusText = resolveLiveSessionActionLabel(
      {
        phase,
        actionKind: session?.actionKind,
        toolCallName: session?.toolCallName,
        actionLabel: session?.actionLabel,
        backgroundTaskCount: session?.backgroundTaskCount,
      },
      en,
    );
    return { isPending: true, statusText, statusTone: 'pending' };
  }
  const code = log?.status_code ?? session?.statusCode;
  const errorSource = log?.error_source?.trim();
  let statusText: string;
  let statusTone: TickerAttribution['statusTone'];
  if (phase === 'CANCELLED' || code === 499 || errorSource === 'REQUEST_CANCELLED') {
    statusText = en ? 'Cancelled' : '已取消';
    statusTone = 'neutral';
  } else if (phase === 'INTERRUPTED'
    || (phase !== 'FAILED' && code != null && code >= 200 && code < 300
      && (errorSource === 'UPSTREAM_TRANSPORT' || errorSource === 'DOWNSTREAM_TRANSPORT'))) {
    statusText = en ? 'Interrupted' : '连接中断';
    statusTone = 'error';
  } else if (phase === 'FAILED' || (code != null && (code >= 400 || code < 0))
    || errorSource || log?.error_message?.trim()) {
    const codeText = code != null && code >= 400 ? ` (${code})` : '';
    statusText = (en ? 'Request failed' : '请求失败') + codeText;
    statusTone = 'error';
  } else if ((code != null && code >= 200 && code < 300)
    || phase === 'COMPLETED' || phase === 'FINISHED') {
    statusText = en ? 'Request succeeded' : '请求成功';
    statusTone = 'success';
  } else {
    statusText = en ? 'Status unknown' : '状态待确认';
    statusTone = 'neutral';
  }
  return { isPending: false, statusText, statusTone };
}

function tickerUsage(session: TopologySession | undefined, log: ActivityLog | undefined) {
  const totalTokens = nonnegative(log?.total_tokens) ?? nonnegative(session?.tokenCount);
  const inputTokens = nonnegative(log?.input_tokens);
  const cacheTokens = nonnegative(log?.cache_read_tokens);
  const cacheWriteTokens = nonnegative(log?.cache_write_tokens);
  const logContextSum =
    inputTokens !== null || cacheTokens !== null || cacheWriteTokens !== null
      ? (inputTokens ?? 0) + (cacheTokens ?? 0) + (cacheWriteTokens ?? 0)
      : null;
  const contextTokens =
    (logContextSum !== null && logContextSum > 0 ? logContextSum : null) ??
    nonnegative(session?.contextTokens);
  const tokensPerSecond =
    (log ? activityGenerationTps(log) : null) ?? nonnegative(session?.tokensPerSecond);
  const firstTokenMs =
    (log ? activityFirstOutputMs(log) : null) ?? nonnegative(session?.timeToFirstTokenMs);
  return {
    inputTokens,
    outputTokens: nonnegative(log?.output_tokens),
    cacheReadTokens: cacheTokens,
    cacheWriteTokens,
    totalTokens,
    tokensPerSecond,
    firstTokenMs,
    cacheHitPercent: activityCacheHitPercent({
      input_tokens: inputTokens,
      cache_read_tokens: cacheTokens,
      cache_write_tokens: cacheWriteTokens,
    }),
    contextTokens,
  };
}

/** One snapshot per request; the queue, not this builder, decides which requests enter. */
export function buildTickerAttributions(
  sessions: TopologySession[],
  logs: ActivityLog[],
  language: string,
  privacy: boolean,
  config: ModelDisplayNameConfig | null = null,
): TickerAttribution[] {
  const en = language === 'en-US';
  const mask = (text: string): string => privacy
    ? text.replace(/[A-Z0-9.!#$%&'*+/=?^_`{|}~-]+@[A-Z0-9-]+(?:\.[A-Z0-9-]+)*/gi,
      (email) => maskOverviewEmail(email))
    : text;
  const live = new Map<string, TopologySession>();
  for (const session of sessions) {
    if (!session.requestId) continue;
    const previous = live.get(session.requestId);
    if (!previous || isPhaseInFlight(previous.phase) || !isPhaseInFlight(session.phase)) {
      live.set(session.requestId, session);
    }
  }
  const terminal = new Map<string, ActivityLog>();
  for (const log of logs) {
    if (!log.id || log.status_code === 0) continue;
    const previous = terminal.get(log.id);
    if (!previous || log.timestamp > previous.timestamp
      || (log.timestamp === previous.timestamp && log.duration_ms > previous.duration_ms)) {
      terminal.set(log.id, log);
    }
  }

  return [...new Set([...live.keys(), ...terminal.keys()])]
    .map((id) => describeDispatch(id, live.get(id), terminal.get(id), en, mask, config))
    .sort((a, b) => a.timestamp - b.timestamp);
}

function dispatchModels(metadata: Record<string, unknown>, session: TopologySession | undefined,
  log: ActivityLog | undefined, config: ModelDisplayNameConfig | null, en: boolean) {
  const requestedModel = capturedText(metadata.requested_model_id, session?.requestModelId);
  const runtimeModel = capturedText(metadata.runtime_model_id, session?.runtimeModelId);
  const upstreamModel = capturedText(metadata.upstream_model_id, session?.upstreamModelId);
  const responseModel = capturedText(metadata.response_model_id, session?.responseModelId);
  const identity = {
    ...metadata,
    display_name: capturedText(metadata.display_name, session?.requestedModelLabel ?? session?.modelName),
    requested_model_id: requestedModel,
    runtime_model_id: runtimeModel,
    upstream_model_id: upstreamModel,
    response_model_id: responseModel,
  };
  const tier = metadata.reasoning_profile ? '' : session?.inferenceTier ?? '';
  const requestedModelLabel = composeModelLabel(requestedModelDisplayName(identity, config), tier);
  const display = identityDisplayName({ ...identity, display_name: capturedText(metadata.display_name, session?.modelName) },
    config, log?.model_id ?? '');
  return { requestedModel, requestedModelLabel, runtimeModel, upstreamModel, responseModel,
    displayModel: composeModelLabel(display, tier) || unknownModelName(en) };
}

function describeDispatch(id: string, session: TopologySession | undefined, log: ActivityLog | undefined,
  en: boolean, mask: (text: string) => string, config: ModelDisplayNameConfig | null): TickerAttribution {
  const metadata: Record<string, unknown> = {
    ...parseMetadata(log?.extra_metadata_json),
    ...parseModelIdentity(log?.model_identity_json),
  };
  const rawProvider = capturedText(log?.provider_name, session?.providerName);
  const rawAccount = firstNonBlankText(
    log?.routed_account_email,
    session?.accountEmailOrProvider,
    log?.host_account_email,
    session?.hostAccountEmail,
  );
  const accountKnown = rawAccount.trim() && rawAccount !== rawProvider
    && !/^(BYOK|官方账号|Official Account)$/i.test(rawAccount.trim());
  const account = mask(accountKnown ? rawAccount : (en ? 'Account unconfirmed' : '账号待确认'));
  const provider = mask(rawProvider);
  const official = log?.is_official_passthrough ?? session?.isOfficial ?? false;
  const target = official ? account : provider;
  const rawReason = capturedText(metadata.decision_reason, session?.decisionReason);
  const relayDisabled = isRelayDisabledReason(rawReason);
  const strategy = capturedText(metadata.routing_strategy, log?.routing_strategy, session?.routingStrategy);
  const source = capturedText(log?.client_source, session?.clientSourceName,
    session?.sourceHost ? HOST_DISPLAY_NAME[session.sourceHost] : undefined);
  const timestamp = nonnegative(log?.timestamp) ?? nonnegative(session?.startedAtMs) ?? 0;
  const status = requestStatus(session, log, en);
  const outcome = outcomeReason(log, status, en);
  const serving = official
    ? accountKnown
      ? (en ? `Account ${account}` : `账号 ${account}`)
      : relayDisabled
        ? (en ? 'Client direct passthrough' : '客户端凭据直连')
        : (en ? 'Serving account not recorded' : '账号未记录')
    : provider ? (en ? `Provider ${provider}` : `服务商 ${provider}`) : (en ? 'Provider not recorded' : '服务商未记录');
  const reason = outcome
    ? `${outcome} · ${serving}`
    : official
      ? accountKnown
        ? selectionReason(rawReason, target, en)
        : relayDisabled
          ? (en ? 'Relay disabled, passing through client credentials' : '未开启账号轮换，按客户端凭据直连')
          : (en ? 'Serving account not recorded' : '尚未记录账号')
      : provider
        ? status.isPending
          ? (en ? `Calling via ${provider}` : `正在通过 ${provider} 发起请求`)
          : (en ? `Call completed via ${provider}` : `已通过 ${provider} 完成调用`)
        : (en ? 'Provider not recorded' : '未记录服务商');

  const parentSessionId = [metadata.parent_session_id, session?.parentSessionId]
    .find((value): value is string => typeof value === 'string' && value.trim() !== '')?.trim();
  const subagentTask = [metadata.subagent_task, session?.subagentTask]
    .find((value): value is string => typeof value === 'string' && value.trim() !== '')?.trim();
  const sessionId = [log?.session_id, session?.sessionId, parentSessionId]
    .find((value): value is string => typeof value === 'string' && value.trim() !== '')?.trim();
  const sessionTitle = [log?.session_title, session?.sessionTitle]
    .find((value): value is string => typeof value === 'string' && value.trim() !== '')?.trim();

  return {
    id,
    timestamp,
    ...status,
    official,
    source: mask(source || (en ? 'Unknown source' : '来源未知')),
    sessionId,
    parentSessionId,
    subagentTask,
    subagentTypeName: session?.subagentTypeName,
    subagentRole: session?.subagentRole,
    subagentRoleBucket: session?.subagentRoleBucket,
    subagentPolicyMatch: session?.subagentPolicyMatch,
    sessionTitle,
    isSubagent: log?.is_subagent ?? session?.isSubagent ?? false,
    isRelayed: log?.is_relayed ?? session?.isRelayed ?? false,
    ...dispatchModels(metadata, session, log, config, en),
    account,
    accountRaw: official && accountKnown ? rawAccount.trim() : undefined,
    accountId: official ? (log?.routed_account_id?.trim() || undefined) : undefined,
    hostAccount: mask(firstNonBlankText(log?.host_account_email, session?.hostAccountEmail)),
    provider,
    strategyLabel: mask(strategyLabel(strategy, en, rawReason)),
    reason,
    reasonDetail: mask([
      rawReason && `${en ? 'Selection record' : '选号记录'}: ${rawReason}`,
      log?.error_message && `${en ? 'Request error' : '请求错误'}: ${log.error_message}`,
      log?.error_source,
    ].filter(Boolean).join('\n')),
    durationMs: nonnegative(log?.duration_ms) ?? nonnegative((session?.elapsedSeconds ?? 0) * 1000) ?? 0,
    ...tickerUsage(session, log),
    contextBreakdown:
      (metadata.context_breakdown as ContextBreakdown | undefined) ??
      session?.contextBreakdown ??
      null,
    timeStr: formatClockTime(timestamp),
    phase: session?.phase,
    actionKind: session?.actionKind,
    actionLabel: session?.actionLabel,
    toolCallName: log?.tool_call_name ?? session?.toolCallName,
    actionTarget: session?.actionTarget,
    backgroundTaskCount: session?.backgroundTaskCount,
  };
}
