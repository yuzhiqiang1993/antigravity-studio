import { dictionaryFor, translateMessage } from '../../i18n/lookup.ts';
import { unknownModelName, type ModelDisplayNameConfig } from '../model/modelDisplayName.ts';
import type { ActivityLog } from '../../types';
import type { ContextBreakdown } from '../../types/ipc';
import { accountPoolStrategyLabel } from '../quota/accountPoolStrategy.ts';
import { resolveLiveSessionActionLabel } from '../../utils/actionLabels.ts';
import { maskOverviewTextEmails } from '../../utils/privacy.ts';
import { activityFirstOutputMs, activityGenerationTps, selectionReason } from '../activity/activityPresentation.ts';
import { parseActivityExtraMetadata } from '../activity/activityMetadata.ts';
import { activityCacheHitPercent } from '../activity/activityRow.ts';
import {
  formatClockTime,
  HOST_DISPLAY_NAME,
  UNKNOWN_CLIENT,
  identityDisplayName,
  requestedModelDisplayName,
  parseModelIdentity,
  composeModelLabel,
  isPhaseInFlight,
  type TickerQueueItem,
  type TopologySession,
} from './types.ts';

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
  /** 只用于筛选，切换语言时保留当前选项。未记录策略时为空。 */
  strategyKey?: string;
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

function dispatchStrategy(strategy: string, rawReason: string, language: string, mask: (text: string) => string) {
  const s = dictionaryFor(language);
  if (!strategy.trim()) {
    return isRelayDisabledReason(rawReason)
      ? { strategyKey: 'direct', strategyLabel: s.hostDirectLabel }
      : { strategyLabel: s.trayDispatchStrategyUnrecorded };
  }
  let strategyKey: string | undefined;
  const strategyLabel = mask(accountPoolStrategyLabel(strategy, (key) => {
    strategyKey = key;
    return s[key];
  }));
  return { strategyKey: strategyKey ?? `strategy:${strategyLabel}`, strategyLabel };
}

/** 仅说明本次请求的结果，不推断账号剩余额度。 */
function outcomeReason(log: ActivityLog | undefined, status: ReturnType<typeof requestStatus>, language: string): string {
  if (status.isPending || status.statusTone === 'success') return '';
  if (status.statusTone === 'neutral') return status.statusText;
  const s = dictionaryFor(language);
  switch (log?.error_source) {
    case 'REQUEST_CANCELLED': return s.activityRequestCancelled;
    case 'UPSTREAM_TRANSPORT': return s.topologyTickerUpstreamTransport;
    case 'DOWNSTREAM_TRANSPORT': return s.topologyTickerDownstreamTransport;
    case 'UPSTREAM_PROTOCOL': return s.topologyTickerUpstreamProtocol;
    case 'ACCOUNT_POOL_PREFLIGHT': return s.topologyTickerNoEligibleAccount;
    case 'STUDIO_ADAPTER': return s.topologyTickerConversionFailed;
    case 'STUDIO_PROXY': return s.topologyTickerProxyFailed;
    case 'UPSTREAM_RESPONSE':
      if (log.status_code === 429) return s.topologyTickerRateLimited;
      if (log.status_code >= 400) return translateMessage(language, 'topologyTickerUpstreamStatus', { code: log.status_code });
      return s.topologyTickerUpstreamError;
    default: return status.statusText;
  }
}

function requestStatus(
  session: TopologySession | undefined,
  log: ActivityLog | undefined,
  language: string,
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
      language,
    );
    return { isPending: true, statusText, statusTone: 'pending' };
  }
  const s = dictionaryFor(language);
  const code = log?.status_code ?? session?.statusCode;
  const errorSource = log?.error_source?.trim();
  let statusText: string;
  let statusTone: TickerAttribution['statusTone'];
  if (phase === 'CANCELLED' || code === 499 || errorSource === 'REQUEST_CANCELLED') {
    statusText = s.topologyTickerCancelled;
    statusTone = 'neutral';
  } else if (phase === 'INTERRUPTED'
    || (phase !== 'FAILED' && code != null && code >= 200 && code < 300
      && (errorSource === 'UPSTREAM_TRANSPORT' || errorSource === 'DOWNSTREAM_TRANSPORT'))) {
    statusText = s.topologyTickerInterrupted;
    statusTone = 'error';
  } else if (phase === 'FAILED' || (code != null && (code >= 400 || code < 0))
    || errorSource || log?.error_message?.trim()) {
    statusText = code != null && code >= 400
      ? translateMessage(language, 'topologyTickerFailedCode', { code })
      : s.topologyTickerFailed;
    statusTone = 'error';
  } else if ((code != null && code >= 200 && code < 300)
    || phase === 'COMPLETED' || phase === 'FINISHED') {
    statusText = s.topologyTickerSucceeded;
    statusTone = 'success';
  } else {
    statusText = s.topologyTickerUnknownStatus;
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
  const mask = (text: string) => maskOverviewTextEmails(text, privacy);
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
    .map((id) => describeDispatch(id, live.get(id), terminal.get(id), language, mask, config))
    .sort((a, b) => a.timestamp - b.timestamp);
}

function dispatchModels(metadata: Record<string, unknown>, session: TopologySession | undefined,
  log: ActivityLog | undefined, config: ModelDisplayNameConfig | null, language: string) {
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
    displayModel: composeModelLabel(display, tier) || unknownModelName(language) };
}

/** 成功或在途时说明选择原因，失败时先报告实际结果，再标注承接方。 */
function dispatchReason(
  log: ActivityLog | undefined,
  status: ReturnType<typeof requestStatus>,
  official: boolean,
  target: string,
  rawReason: string,
  language: string,
): string {
  const s = dictionaryFor(language);
  const outcome = outcomeReason(log, status, language);
  if (!official) {
    if (outcome) {
      const serving = target
        ? translateMessage(language, 'topologyTickerProvider', { provider: target })
        : s.topologyTickerProviderMissing;
      return `${outcome} · ${serving}`;
    }
    if (!target) return s.topologyTickerProviderMissing;
    return translateMessage(language, status.isPending ? 'topologyTickerCallingVia' : 'topologyTickerCompletedVia', {
      provider: target,
    });
  }

  const direct = isRelayDisabledReason(rawReason);
  if (outcome) {
    const serving = target
      ? translateMessage(language, 'topologyTickerAccount', { account: target })
      : direct ? s.topologyTickerClientDirect : s.topologyTickerAccountMissing;
    return `${outcome} · ${serving}`;
  }
  if (target) return selectionReason(rawReason, target, language);
  return direct ? s.topologyTickerRelayDisabled : s.topologyTickerAccountMissing;
}

function describeDispatch(id: string, session: TopologySession | undefined, log: ActivityLog | undefined,
  language: string, mask: (text: string) => string, config: ModelDisplayNameConfig | null): TickerAttribution {
  const s = dictionaryFor(language);
  const metadata: Record<string, unknown> = {
    ...parseActivityExtraMetadata(log?.extra_metadata_json),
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
  const account = mask(accountKnown ? rawAccount : s.topologyTickerAccountUnconfirmed);
  const provider = mask(rawProvider);
  const official = log?.is_official_passthrough ?? session?.isOfficial ?? false;
  const target = official ? (accountKnown ? account : '') : provider;
  const rawReason = capturedText(metadata.decision_reason, session?.decisionReason);
  const strategy = capturedText(metadata.routing_strategy, log?.routing_strategy, session?.routingStrategy);
  const source = capturedText(log?.client_source, session?.clientSourceName,
    session?.sourceHost ? HOST_DISPLAY_NAME[session.sourceHost] : undefined);
  const timestamp = nonnegative(log?.timestamp) ?? nonnegative(session?.startedAtMs) ?? 0;
  const status = requestStatus(session, log, language);
  const reason = dispatchReason(log, status, official, target, rawReason, language);

  const parentSessionId = firstNonBlankText(metadata.parent_session_id, session?.parentSessionId).trim() || undefined;
  const subagentTask = firstNonBlankText(metadata.subagent_task, session?.subagentTask).trim() || undefined;
  const sessionId = firstNonBlankText(log?.session_id, session?.sessionId, parentSessionId).trim() || undefined;
  const sessionTitle = firstNonBlankText(log?.session_title, session?.sessionTitle).trim() || undefined;

  return {
    id,
    timestamp,
    ...status,
    official,
    source: mask(source && source !== UNKNOWN_CLIENT ? source : s.topologyTickerUnknownSource),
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
    ...dispatchModels(metadata, session, log, config, language),
    account,
    accountRaw: official && accountKnown ? rawAccount.trim() : undefined,
    accountId: official ? (log?.routed_account_id?.trim() || undefined) : undefined,
    hostAccount: mask(firstNonBlankText(log?.host_account_email, session?.hostAccountEmail)),
    provider,
    ...dispatchStrategy(strategy, rawReason, language, mask),
    reason,
    reasonDetail: mask([
      rawReason && translateMessage(language, 'topologyTickerSelectionRecord', { reason: rawReason }),
      log?.error_message && translateMessage(language, 'topologyTickerRequestError', { error: log.error_message }),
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
