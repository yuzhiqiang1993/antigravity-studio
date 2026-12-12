/**
 * Overview 全景调度驾驶舱基础领域模型与会话载荷归一化工具。
 */

import type { ContextBreakdown } from '../../types/ipc';
import { composeModelLabel, resolveCapturedModelName } from './modelIdentity.ts';
import type { ModelDisplayNameConfig } from '../model/modelDisplayName.ts';
import type { HostKey } from '../../types';

// =============================================================================
// 1. 宿主类型（严格限定 4 种：app / extension / cli / ide，绝不引入第三方 IDE）
// =============================================================================

/** 宿主官方下载页（1:1 对齐 HostType.officialUrl） */
export const HOST_OFFICIAL_URL: Record<HostKey, string> = {
  app: 'https://antigravity.google/download#antigravity-2',
  extension: 'https://marketplace.visualstudio.com/items?itemName=google.google-antigravity',
  cli: 'https://antigravity.google/download?os=mac#antigravity-cli',
  ide: 'https://antigravity.google/download#antigravity-ide',
};

export const HOST_DOWNLOAD_URL: Record<HostKey, string> = {
  app: 'https://antigravity.google/download#antigravity-2',
  extension: 'http://antigravity.google/docs/ide/extensions',
  cli: 'https://antigravity.google/download?os=mac#antigravity-cli',
  ide: 'https://antigravity.google/download#antigravity-ide',
};

/** 宿主官方矢量图标（public 资源） */
export const HOST_ICON_SRC: Record<HostKey, string> = {
  app: '/ic_host_antigravity_app.svg',
  extension: '/ic_host_antigravity_extension.svg',
  cli: '/ic_host_antigravity_cli.svg',
  ide: '/ic_host_antigravity_ide.svg',
};

/** CLI 代理启动命令 */
export const CLI_LAUNCH_COMMAND = 'agy-studio --dangerously-skip-permissions';

/**
 * 将后端任意宿主标识归一化为 4 种标准宿主键。
 * 明确拒绝 cursor / windsurf / trae 等非官方宿主，返回 null 交由调用方忽略。
 *
 * 同时兼容客户端展示名（"Antigravity App" / "Antigravity CLI" / "VS Code" / "Cockpit Plugin"…）：
 * 后端 `DetectClientSource` 返回的是展示名，若直接当作 `source_host` 下发，
 * 早期实现会因为匹配不到宿主而丢掉整条光缆。
 */
const THIRD_PARTY_HOST_SUBSTRINGS = [
  'cursor',
  'windsurf',
  'jetbrains',
  'intellij',
  'vscodium',
  'xcode',
  'chrome',
  'browser',
] as const;
const THIRD_PARTY_HOST_WORDS = ['zed', 'trae', 'firefox', 'safari', 'sublime', 'neovim'] as const;

export function normalizeHostKey(raw: unknown): HostKey | null {
  const value = String(raw ?? '')
    .trim()
    .toLowerCase();
  if (!value) return null;
  if (value === 'app' || value === 'extension' || value === 'cli' || value === 'ide') return value;

  const words = value.split(/[^a-z0-9]+/).filter(Boolean);
  const wordSet = new Set(words);
  const hasWord = (word: string) => wordSet.has(word);

  if (
    THIRD_PARTY_HOST_SUBSTRINGS.some((kw) => value.includes(kw)) ||
    THIRD_PARTY_HOST_WORDS.some((word) => wordSet.has(word))
  ) {
    return null;
  }

  // App：Antigravity App 桌面端
  if (
    value === 'antigravity' ||
    value === 'standalone_app' ||
    value.includes('antigravity app') ||
    value.includes('antigravity-2') ||
    value.includes('antigravity 2')
  ) {
    return 'app';
  }
  // Extension：VS Code 插件（含 Cockpit）
  if (
    value.includes('vscode') ||
    value.includes('vs code') ||
    value.includes('vs-code') ||
    value.includes('visual studio code') ||
    value.includes('cockpit') ||
    (hasWord('extension') && hasWord('antigravity'))
  ) {
    return 'extension';
  }

  // CLI
  if (hasWord('cli') || value.startsWith('agy')) return 'cli';
  // IDE：Antigravity IDE（含 codeium UA 特征）
  if (
    value === 'antigravity_ide' ||
    hasWord('ide') ||
    value.includes('codeium')
  ) {
    return 'ide';
  }
  // 兜底：任何包含 antigravity 的未知展示名都归入桌面端
  if (value.includes('antigravity')) return 'app';
  return null;
}

/** 宿主键对应的客户端展示名 */
export const HOST_DISPLAY_NAME: Record<HostKey, string> = {
  app: 'Antigravity App',
  extension: 'Antigravity for VS Code',
  cli: 'Antigravity CLI',
  ide: 'Antigravity IDE',
};

const COMPACT_CLIENT_SOURCE_ALIASES: Record<string, string> = {
  app: 'Antigravity App',
  antigravity: 'Antigravity App',
  'standalone app': 'Antigravity App',
  'antigravity app': 'Antigravity App',
  'antigravity 2.0': 'Antigravity App',
  'antigravity 2': 'Antigravity App',
  extension: 'VS Code',
  vscode: 'VS Code',
  'vs code': 'VS Code',
  'visual studio code': 'VS Code',
  'antigravity for vs code': 'VS Code',
  cockpit: 'VS Code',
  'antigravity cockpit': 'VS Code',
  cli: 'Antigravity CLI',
  'antigravity cli': 'Antigravity CLI',
  agy: 'Antigravity CLI',
  ide: 'Antigravity IDE',
  'antigravity ide': 'Antigravity IDE',
};

/** 将同一宿主的多种客户端别名归一化为紧凑卡片展示名，避免聚合时出现重复标签 */
export function canonicalClientSourceName(rawName: unknown): string {
  const trimmed = String(rawName ?? '').trim();
  if (!trimmed) return '';
  const normalized = trimmed.toLowerCase().replace(/[_-]+/g, ' ').replace(/\s+/g, ' ');
  return COMPACT_CLIENT_SOURCE_ALIASES[normalized] ?? trimmed;
}

/** 按规范客户端名去重，保留首次出现顺序 */
export function deduplicateClientSourceNames(names: Iterable<unknown>): string[] {
  const seen = new Set<string>();
  const result: string[] = [];
  for (const raw of names) {
    const canonical = canonicalClientSourceName(raw);
    if (!canonical) continue;
    const key = canonical.toLowerCase();
    if (seen.has(key)) continue;
    seen.add(key);
    result.push(canonical);
  }
  return result;
}

// =============================================================================
// 2. 会话流转阶段（1:1 对齐 SessionFlowPhase）
// =============================================================================

export type SessionFlowPhase =
  | 'DISPATCHING'
  | 'THINKING'
  | 'STREAMING_BACK'
  | 'COMPLETED'
  | 'FINISHED'
  | 'FAILED'
  | 'CANCELLED'
  | 'INTERRUPTED'
  | 'UNKNOWN';

/** 请求阶段仅来自代理观察；代理写出不能证明宿主已经渲染。 */
export function isPhaseInFlight(phase: SessionFlowPhase): boolean {
  return phase === 'DISPATCHING' || phase === 'THINKING' || phase === 'STREAMING_BACK';
}

export function hasDeliveredReply(phase: SessionFlowPhase): boolean {
  return phase === 'STREAMING_BACK' || phase === 'COMPLETED';
}

function normalizePhase(raw: unknown): SessionFlowPhase {
  const value = String(raw ?? '')
    .trim()
    .toUpperCase()
    .replace(/[\s-]+/g, '_');
  switch (value) {
    case 'DISPATCHING':
    case 'FORWARD':
    case 'FORWARDING':
    case 'REQUEST_START':
      return 'DISPATCHING';
    case 'THINKING':
    case 'WAITING':
    case 'PENDING':
      return 'THINKING';
    case 'STREAMING_BACK':
    case 'STREAMING':
    case 'TOKEN_CHUNK':
    case 'RELAYING':
      return 'STREAMING_BACK';
    case 'COMPLETED':
      return 'COMPLETED';
    case 'FINISHED':
      return 'FINISHED';
    case 'FAILED':
    case 'ERROR':
      return 'FAILED';
    case 'CANCELLED':
    case 'CANCELED':
      return 'CANCELLED';
    case 'INTERRUPTED':
      return 'INTERRUPTED';
    default:
      return 'UNKNOWN';
  }
}

// =============================================================================
// 3. 拓扑在途会话节点（1:1 对齐 ActiveSessionNodeState）
// =============================================================================

export interface TopologySession {
  sessionId: string;
  sessionTitle?: string;
  sourceHost: HostKey | null;
  isOfficial: boolean;
  accountEmailOrProvider: string;
  /** 如 "5h 92%" 或 "周 85%" */
  quotaBadgeText: string;
  /** 官方模型 5 小时额度百分比 (0~100) */
  fiveHourQuotaPercent: number | null;
  /** 模型额度百分比 (0~100) */
  quotaPercent?: number | null;
  /** 配额窗口类型 */
  quotaWindow?: '5h' | 'weekly' | null;
  modelName: string;
  requestedModelLabel?: string;
  /** 如 "Fast 推理" */
  inferenceTier: string;
  elapsedSeconds: number;
  tokenCount: number | null;
  contextTokens?: number | null;
  contextBreakdown?: ContextBreakdown | null;
  tokensPerSecond?: number | null;
  timeToFirstTokenMs?: number | null;
  /** 退场过渡透明度 */
  exitAlpha: number;
  startedAtMs: number;
  phase: SessionFlowPhase;
  clientSourceName: string;
  requestId: string;
  isSubagent: boolean;
  parentSessionId?: string;
  subagentTask?: string;
  subagentTypeName?: string;
  subagentRole?: string;
  subagentRoleBucket?: string;
  subagentPolicyMatch?: string;
  isActivelyWorking: boolean;
  isRelayed?: boolean;
  requestModelId?: string;
  runtimeModelId?: string;
  upstreamModelId?: string;
  responseModelId?: string;
  routingStrategy?: string;
  decisionReason?: string;
  hostAccountEmail?: string;
  providerName?: string;
  statusCode?: number | null;
  actionKind?: string;
  actionLabel?: string;
  toolCallName?: string;
  actionTarget?: string;
  backgroundTaskCount?: number;
}

/** 会话在宿主侧与目标卡片侧的唯一固定槽位标识（生命周期内绝对静止） */
export function topologySlotKey(session: TopologySession): string {
  return `${session.sessionId}@@${session.accountEmailOrProvider}@@${session.modelName}`;
}

/** 右侧目标卡片聚合键（宿主 + 账号 + 模型 + 子代理标记） */
export function targetCardKey(session: TopologySession): string {
  const normalizedHost = session.sourceHost ? normalizeHostKey(session.sourceHost) : null;
  const hostPart =
    normalizedHost ??
    normalizeHostKey(session.clientSourceName) ??
    session.sourceHost ??
    session.clientSourceName ??
    'unknown';
  return `${hostPart}@@${session.accountEmailOrProvider}@@${composeModelLabel(session.modelName, session.inferenceTier)}@@${session.isSubagent}`;
}

// =============================================================================
// 4. 右侧目标节点卡片（1:1 对齐 TargetAccountModelNodeState）
// =============================================================================

export interface TargetCardNode {
  key: string;
  accountEmailOrProvider: string;
  modelName: string;
  inferenceTier: string;
  isOfficial: boolean;
  quotaBadgeText: string;
  fiveHourQuotaPercent: number | null;
  quotaPercent?: number | null;
  quotaWindow?: '5h' | 'weekly' | null;
  activeSessionCount: number;
  elapsedSeconds: number;
  tokenCount: number | null;
  contextTokens?: number | null;
  contextBreakdown?: ContextBreakdown | null;
  tokensPerSecond?: number | null;
  timeToFirstTokenMs?: number | null;
  exitAlpha: number;
  sessionIds: string[];
  /** 该卡片上当前活跃请求的 requestId（与光缆锚点、端点圆环一一对应） */
  requestIds: string[];
  phase: SessionFlowPhase;
  clientSourceNames: string[];
  sourceHost: HostKey | null;
  isSubagent: boolean;
  isActivelyWorking: boolean;
  actionKind?: string;
  actionLabel?: string;
  toolCallName?: string;
  actionTarget?: string;
  backgroundTaskCount?: number;
}

// =============================================================================
// 5. 后端载荷归一化（同时兼容 ActiveSessionNodeState 与 SessionItem 两种形状）
// =============================================================================

export function firstNonEmpty(...values: unknown[]): string {
  for (const value of values) {
    if (value === null || value === undefined) continue;
    const text = String(value).trim();
    if (text) return text;
  }
  return '';
}

function toNumber(value: unknown, fallback = 0): number {
  const parsed = typeof value === 'number' ? value : Number(value);
  return Number.isFinite(parsed) ? parsed : fallback;
}

function toNullableNumber(value: unknown): number | null {
  if (value === null || value === undefined || value === '') return null;
  const parsed = typeof value === 'number' ? value : Number(value);
  return Number.isFinite(parsed) ? parsed : null;
}

// 5h / 周额度百分比：优先取显式字段，其次从 "5h 92%" 或 "周 85%" 形式的徽章文案解析
function resolveSessionQuota(raw: Record<string, unknown>, quotaBadgeText: string) {
  let fiveHourQuotaPercent = toNullableNumber(raw.five_hour_quota_percent ?? raw.fiveHourQuotaPercent);
  let quotaPercent = toNullableNumber(raw.quota_percent ?? raw.quotaPercent ?? fiveHourQuotaPercent);
  const rawWindow = raw.quota_window ?? raw.quotaWindow;
  let quotaWindow: '5h' | 'weekly' | null =
    rawWindow === '5h' || rawWindow === 'weekly' ? rawWindow : null;

  if (quotaPercent === null && quotaBadgeText) {
    if (/^5h\s+/i.test(quotaBadgeText)) {
      const parsed = Number.parseFloat(quotaBadgeText.replace(/^5h\s+/i, '').replace('%', '').trim());
      if (Number.isFinite(parsed)) {
        quotaPercent = parsed;
        quotaWindow = '5h';
      }
    } else if (/^(?:周|7d|weekly)\s+/i.test(quotaBadgeText)) {
      const parsed = Number.parseFloat(quotaBadgeText.replace(/^(?:周|7d|weekly)\s+/i, '').replace('%', '').trim());
      if (Number.isFinite(parsed)) {
        quotaPercent = parsed;
        quotaWindow = 'weekly';
      }
    }
  }
  if (quotaWindow === '5h' && fiveHourQuotaPercent === null) {
    fiveHourQuotaPercent = quotaPercent;
  }
  return { fiveHourQuotaPercent, quotaPercent, quotaWindow };
}

/** 将后端任意形状的在途会话载荷归一化为 TopologySession */
function normalizeTopologySession(raw: Record<string, unknown>, startedAtMs: number, config: ModelDisplayNameConfig | null): TopologySession | null {
  if (!raw || typeof raw !== 'object') return null;

  const sessionId = firstNonEmpty(raw.session_id, raw.sessionId, raw.id, raw.request_id, raw.requestId);
  if (!sessionId) return null;

  const requestId = firstNonEmpty(raw.request_id, raw.requestId, sessionId);
  const names = [raw.model_name, raw.modelName, raw.title];
  const requestIds = [raw.requested_model_id, raw.requestModelId, raw.runtime_model_id, raw.runtimeModelId,
    raw.model_id, raw.modelId];
  const requestedModelLabel = resolveCapturedModelName(names, requestIds, config);
  const modelName = resolveCapturedModelName(names, [...requestIds, raw.upstream_model_id, raw.upstreamModelId,
    raw.response_model_id, raw.responseModelId], config);
  const account = firstNonEmpty(
    raw.account_email,
    raw.accountEmail,
    raw.account_name,
    raw.accountName,
    raw.host_detail,
    raw.hostDetail,
    raw.host_account_email,
    raw.hostAccountEmail,
  );
  const providerName = firstNonEmpty(raw.provider_name, raw.providerName);
  const quotaBadgeText = firstNonEmpty(raw.quota_badge_text, raw.quotaBadgeText, raw.quota_badge);
  const { fiveHourQuotaPercent, quotaPercent, quotaWindow } = resolveSessionQuota(raw, quotaBadgeText);

  const elapsedSeconds = toNumber(raw.elapsed_seconds ?? raw.elapsedSeconds ?? raw.step_count, 0);
  const phase = normalizePhase(raw.flow_phase ?? raw.flowPhase ?? raw.phase);

  // 宿主判定优先级：后端权威字段 `source_host` / `source_type` 优先，
  // 前端派生字段 `sourceHost` 仅作兜底（它可能被上游 map 逻辑统一写成 app）。
  const sourceHost = normalizeHostKey(
    firstNonEmpty(raw.source_host, raw.source_type, raw.sourceType, raw.sourceHost, raw.client),
  );

  const isOfficial =
    raw.is_official !== undefined
      ? Boolean(raw.is_official)
      : raw.isOfficial !== undefined
        ? Boolean(raw.isOfficial)
        : quotaBadgeText === 'BYOK' || raw.quota_badge_text === 'BYOK' || raw.quotaBadgeText === 'BYOK'
          ? false
          : !providerName;

  return {
    sessionId,
    sessionTitle: firstNonEmpty(raw.session_title, raw.sessionTitle) || undefined,
    sourceHost,
    isOfficial,
    accountEmailOrProvider: isOfficial ? account : providerName,
    quotaBadgeText,
    fiveHourQuotaPercent: isOfficial ? fiveHourQuotaPercent : null,
    quotaPercent: isOfficial ? quotaPercent : null,
    quotaWindow: isOfficial ? quotaWindow : null,
    modelName,
    requestedModelLabel,
    inferenceTier: firstNonEmpty(raw.inference_tier, raw.inferenceTier),
    elapsedSeconds,
    tokenCount: toNullableNumber(raw.token_count ?? raw.tokenCount ?? raw.total_tokens),
    contextTokens: toNullableNumber(raw.context_tokens ?? raw.contextTokens),
    contextBreakdown: (raw.context_breakdown ?? raw.contextBreakdown ?? null) as ContextBreakdown | null,
    tokensPerSecond: toNullableNumber(raw.tokens_per_second ?? raw.tokensPerSecond ?? raw.speedTps),
    timeToFirstTokenMs: toNullableNumber(raw.time_to_first_token_ms ?? raw.timeToFirstTokenMs),
    exitAlpha: Math.max(0, Math.min(1, toNumber(raw.exit_alpha ?? raw.exitAlpha, 1))),
    startedAtMs,
    phase,
    clientSourceName: firstNonEmpty(
      raw.client_source_name,
      raw.clientSourceName,
      sourceHost ? HOST_DISPLAY_NAME[sourceHost] : '',
      raw.source_host,
      raw.client,
      'Unknown Client',
    ),
    requestId,
    isSubagent: Boolean(raw.is_subagent ?? raw.isSubagent),
    parentSessionId: firstNonEmpty(raw.parent_session_id, raw.parentSessionId) || undefined,
    subagentTask: firstNonEmpty(raw.subagent_task, raw.subagentTask) || undefined,
    subagentTypeName: firstNonEmpty(raw.subagent_type_name, raw.subagentTypeName) || undefined,
    subagentRole: firstNonEmpty(raw.subagent_role, raw.subagentRole) || undefined,
    subagentRoleBucket: firstNonEmpty(raw.subagent_role_bucket, raw.subagentRoleBucket) || undefined,
    subagentPolicyMatch: firstNonEmpty(raw.subagent_policy_match, raw.subagentPolicyMatch) || undefined,
    isActivelyWorking: isPhaseInFlight(phase),
    isRelayed: Boolean(raw.is_relayed ?? raw.isRelayed),
    requestModelId: firstNonEmpty(raw.requested_model_id, raw.requestModelId),
    runtimeModelId: firstNonEmpty(raw.runtime_model_id, raw.runtimeModelId),
    upstreamModelId: firstNonEmpty(raw.upstream_model_id, raw.upstreamModelId),
    responseModelId: firstNonEmpty(raw.response_model_id, raw.responseModelId),
    routingStrategy: firstNonEmpty(raw.routing_strategy, raw.routingStrategy),
    decisionReason: firstNonEmpty(raw.decision_reason, raw.decisionReason),
    hostAccountEmail: firstNonEmpty(raw.host_account_email, raw.hostAccountEmail),
    providerName,
    statusCode: toNullableNumber(raw.status_code ?? raw.statusCode),
    actionKind: firstNonEmpty(raw.action_kind, raw.actionKind) || undefined,
    actionLabel: firstNonEmpty(raw.action_label, raw.actionLabel) || undefined,
    toolCallName: firstNonEmpty(raw.tool_call_name, raw.toolCallName) || undefined,
    actionTarget: firstNonEmpty(raw.action_target, raw.actionTarget) || undefined,
    backgroundTaskCount: toNullableNumber(raw.background_task_count ?? raw.backgroundTaskCount) ?? undefined,
  };
}

/**
 * 归一化整个在途会话数组。
 * `startedAt` 由调用方提供，保证同一 requestId 的起飞时刻在会话生命周期内恒定。
 */
export function normalizeTopologySessions(
  payload: unknown,
  startedAt: (requestId: string, elapsedSeconds: number) => number,
  config: ModelDisplayNameConfig | null = null,
): TopologySession[] {
  const list: unknown[] = Array.isArray(payload)
    ? payload
    : payload && typeof payload === 'object' && Array.isArray((payload as { sessions?: unknown[] }).sessions)
      ? ((payload as { sessions: unknown[] }).sessions)
      : [];
  const result: TopologySession[] = [];
  for (const item of list) {
    if (!item || typeof item !== 'object') continue;
    const raw = item as Record<string, unknown>;
    const requestId = firstNonEmpty(raw.request_id, raw.requestId, raw.session_id, raw.sessionId, raw.id);
    const elapsedSeconds = toNumber(raw.elapsed_seconds ?? raw.elapsedSeconds ?? raw.step_count, 0);
    const session = normalizeTopologySession(raw, startedAt(requestId, elapsedSeconds), config);
    if (session) result.push(session);
  }
  return result;
}

/**
 * 带 requestId 起飞时间缓存的在途会话列表归一化，并自动回收已离开集合的旧键。
 */
export function normalizeTopologySessionsWithCache(
  payload: unknown,
  startedAtCache: Map<string, number>,
  config: ModelDisplayNameConfig | null = null,
): TopologySession[] {
  const now = Date.now();
  const activeIds = new Set<string>();
  const sessions = normalizeTopologySessions(payload, (requestId, elapsedSeconds) => {
    const key = requestId || 'default';
    activeIds.add(key);
    const cached = startedAtCache.get(key);
    if (cached !== undefined) return cached;
    const estimated = Math.max(0, now - Math.max(0, elapsedSeconds) * 1000);
    startedAtCache.set(key, estimated);
    return estimated;
  }, config);
  for (const key of startedAtCache.keys()) {
    if (!activeIds.has(key)) startedAtCache.delete(key);
  }
  return sessions;
}

// =============================================================================
// 6. 通用小工具
// =============================================================================

export { maskEmail, maskOverviewEmail } from '../../utils/privacy.ts';

/** 实时调度播报队列元素最小契约。 */
export interface TickerQueueItem {
  id: string;
  isPending: boolean;
  timestamp: number;
  responseModel: string;
}

/** 仅时分秒 */
export function formatClockTime(timestampMs: number): string {
  if (!timestampMs || timestampMs <= 0) return '--:--:--';
  const date = new Date(timestampMs);
  const pad = (n: number) => String(n).padStart(2, '0');
  return `${pad(date.getHours())}:${pad(date.getMinutes())}:${pad(date.getSeconds())}`;
}

/** 千分位整数格式化 */
export function formatGroupedInt(value: number): string {
  return Math.trunc(Number.isFinite(value) ? value : 0).toLocaleString('en-US');
}

/** 解析后端 `avg_latency_text`（如 "1.4 s" / "320ms" / "--"）为数值 + 单位 */
export function splitLatencyText(rawText: string): { value: string; unit: string } {
  const raw = String(rawText ?? '').trim();
  if (raw.endsWith('ms')) return { value: raw.slice(0, -2).trim(), unit: 'ms' };
  if (raw.endsWith('s')) return { value: raw.slice(0, -1).trim(), unit: 's' };
  if (raw && raw !== '--') return { value: raw, unit: 'ms' };
  return { value: '--', unit: 'ms' };
}
