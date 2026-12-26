/**
 * Overview 账号模型配额聚合与模型展示格式化纯函数
 */

import { LEGACY_LANGUAGE } from '../../i18n/language.ts';
import { dictionaryFor } from '../../i18n/lookup.ts';
import type { AccountInfo, AccountQuotaSnapshot, ModelQuotaInfo } from '../../types';
export * from './modelIdentity.ts';
import { lowestQuota } from '../quota/quotaBuckets.ts';
import {
  formatQuotaPercent,
  isValidQuotaItem,
  resolveQuotaPercent,
} from '../quota/quotaFormat.ts';
import type { SessionFlowPhase, TargetCardNode, TopologySession } from './topologyTypes.ts';
import { deduplicateClientSourceNames, targetCardKey } from './topologyTypes.ts';

const PHASE_WEIGHTS: Record<SessionFlowPhase, number> = {
  STREAMING_BACK: 0,
  THINKING: 1,
  DISPATCHING: 2,
  INTERRUPTED: 3,
  FAILED: 4,
  CANCELLED: 5,
  UNKNOWN: 6,
  COMPLETED: 7,
  FINISHED: 8,
};

interface ResolvedModelQuota {
  percent: number;
  window: '5h' | 'weekly';
  badgeText: string;
}

function modelQuotaFamily(modelName?: string, schedulingGroup?: string | null) {
  return String(schedulingGroup || '').toLowerCase() === 'claude' || (modelName || '').toLowerCase().includes('claude')
    ? 'claude'
    : 'gemini';
}

function quotaEmail(email: string) {
  return email.toLowerCase().trim();
}

// 沿用账号列表首次匹配的优先级。没有官方会话时无需跟踪账号与额度变化。
export function createTopologyAccountSelector(sessions: TopologySession[]) {
  const emails = new Set<string>();
  for (const session of sessions) {
    if (session.isOfficial && session.accountEmailOrProvider) emails.add(quotaEmail(session.accountEmailOrProvider));
  }
  let previous: AccountInfo[] | undefined;
  let selected: AccountInfo[] = [];
  return ({ accounts }: { accounts: AccountInfo[] }) => {
    if (!emails.size || accounts === previous) return selected;
    previous = accounts;
    const remaining = new Set(emails);
    selected = [];
    for (const account of accounts) {
      const email = account.profile?.email;
      if (email != null && remaining.delete(quotaEmail(email))) selected.push(account);
      if (!remaining.size) break;
    }
    return selected;
  };
}

function findAccountQuotaSnapshot(
  accounts?: AccountInfo[],
  quotas?: Record<string, AccountQuotaSnapshot>,
  email?: string,
): AccountQuotaSnapshot | undefined {
  if (!email || !accounts || !quotas) return undefined;
  const targetEmail = quotaEmail(email);
  const account = accounts.find((a) => a.profile?.email != null && quotaEmail(a.profile.email) === targetEmail);
  return account ? quotas[account.id] : undefined;
}

function toWindowQuota(
  items: ModelQuotaInfo[],
  window: '5h' | 'weekly',
): ResolvedModelQuota | null {
  const slot = lowestQuota(items.filter((b) => b.window === window && !b.disabled));
  if (!isValidQuotaItem(slot)) return null;
  const pct = resolveQuotaPercent(slot);
  return { percent: pct, window, badgeText: quotaBadge(pct, window) };
}

/**
 * 从全局账号与配额池中解析指定账号目标模型的额度（优先 5 小时，次选周配额）。
 * 规则：
 * 1. 如果能获取到目标模型族的 5 小时额度，就显示 5 小时额度；
 * 2. 否则尝试获取周额度显示；
 * 3. 都获取不到或者是三方模型，就不显示。
 */
export function resolveAccountModelQuota(
  accounts?: AccountInfo[],
  quotas?: Record<string, AccountQuotaSnapshot>,
  email?: string,
  modelName?: string,
  schedulingGroup?: string | null,
): ResolvedModelQuota | null {
  const snapshot = findAccountQuotaSnapshot(accounts, quotas, email);
  if (!snapshot || snapshot.isError || snapshot.isForbidden) return null;

  const family = modelQuotaFamily(modelName, schedulingGroup);
  const groups = snapshot.groups || [];
  const familyGroups = groups.filter(
    (g) => g.family?.toLowerCase() === family || g.id?.toLowerCase() === family,
  );
  const familyBuckets = familyGroups.flatMap((g) => g.buckets || []);

  const fromFamilyGroups = toWindowQuota(familyBuckets, '5h') ?? toWindowQuota(familyBuckets, 'weekly');
  if (fromFamilyGroups) return fromFamilyGroups;

  // 若 groups 无匹配，查 models
  const familyModels = (snapshot.models || []).filter((m) => {
    if (m.disabled) return false;
    if (m.family) return m.family.toLowerCase() === family;
    return m.id.toLowerCase().includes(family) || m.displayName.toLowerCase().includes(family);
  });

  return toWindowQuota(familyModels, '5h') ?? toWindowQuota(familyModels, 'weekly');
}

function resolveSessionQuotaKey(session: TopologySession): string {
  const groupKey = modelQuotaFamily(session.modelName);
  return `${quotaEmail(session.accountEmailOrProvider || '')}@@${groupKey}`;
}

// 聚合时保留旧快照的徽章格式，卡片渲染时传入当前词典。
export function quotaBadge(percent: number, window: TopologySession['quotaWindow'], s = dictionaryFor(LEGACY_LANGUAGE)): string {
  const label = window === 'weekly' ? s.accountsPoolQuotaWeeklyLabel : s.accountsPoolQuotaFiveHourLabel;
  return `${label} ${formatQuotaPercent(percent)}%`;
}

function hasQuota(session: TopologySession): boolean {
  return session.quotaPercent != null || session.fiveHourQuotaPercent != null;
}

/** 同一账号和模型族共用最新的官方会话额度，开始时间相等时保留原顺序。 */
function groupTargets(sessions: TopologySession[]) {
  const latest = new Map<string, TopologySession>();
  const groups = new Map<string, TopologySession[]>();
  for (const session of sessions) {
    const key = targetCardKey(session);
    const bucket = groups.get(key);
    if (bucket) bucket.push(session);
    else groups.set(key, [session]);

    if (!session.isOfficial || !hasQuota(session)) continue;
    const quotaKey = resolveSessionQuotaKey(session);
    const previous = latest.get(quotaKey);
    if (!previous || session.startedAtMs > previous.startedAtMs) latest.set(quotaKey, session);
  }
  return { groups, latest };
}

function quotaForTarget(
  list: TopologySession[],
  latest: Map<string, TopologySession>,
  resolved: Map<string, ResolvedModelQuota | null>,
  accounts?: AccountInfo[],
  quotas?: Record<string, AccountQuotaSnapshot>,
) {
  const first = list[0];
  if (!first.isOfficial) return null;
  const key = resolveSessionQuotaKey(first);
  if (accounts && quotas && first.accountEmailOrProvider) {
    let globalQuota = resolved.get(key);
    if (globalQuota === undefined) {
      globalQuota = resolveAccountModelQuota(accounts, quotas, first.accountEmailOrProvider, first.modelName);
      resolved.set(key, globalQuota);
    }
    if (globalQuota) return globalQuota;
  }

  const shared = latest.get(key);
  let local: TopologySession | undefined;
  if (!shared) {
    for (const session of list) {
      if (hasQuota(session) && (!local || session.startedAtMs > local.startedAtMs)) local = session;
    }
  }
  const selected = shared ?? local;
  if (!selected) return null;
  const percent = selected.quotaPercent ?? selected.fiveHourQuotaPercent;
  if (percent == null) return null;
  const window = shared
    ? (shared.quotaPercent != null ? shared.quotaWindow ?? '5h' : '5h')
    : selected.quotaWindow ?? (selected.fiveHourQuotaPercent !== null ? '5h' : null);
  return { percent, window, badgeText: selected.quotaBadgeText || quotaBadge(percent, window) };
}

function actionPriority(session: TopologySession): number {
  if (session.isActivelyWorking && session.toolCallName) return 3;
  if (session.isActivelyWorking && (session.actionKind || session.actionLabel)) return 2;
  return session.toolCallName ? 1 : 0;
}

/** 每组只累加一次时延和用量，速度沿用输入顺序中最后一次有效采样。 */
function targetActivity(list: TopologySession[]) {
  const sessionIds = new Set<string>();
  const requestIds = new Set<string>();
  const sources: string[] = [];
  let active = list[0];
  let priority = 0;
  let phase = active.phase;
  let elapsedSeconds = active.elapsedSeconds;
  let tokenCount: number | null = null;
  let contextTokens: number | null = null;
  let tokensPerSecond: number | null = null;
  let timeToFirstTokenMs: number | null = null;
  let exitAlpha = 0;
  let isSubagent = false;
  let isActivelyWorking = false;
  for (const session of list) {
    sessionIds.add(session.sessionId);
    requestIds.add(session.requestId);
    sources.push(session.clientSourceName);
    elapsedSeconds = Math.max(elapsedSeconds, session.elapsedSeconds);
    exitAlpha = Math.max(exitAlpha, session.exitAlpha);
    if (session.tokenCount != null) tokenCount = (tokenCount ?? 0) + session.tokenCount;
    if (session.contextTokens != null && session.contextTokens > (contextTokens ?? 0)) contextTokens = session.contextTokens;
    if (session.tokensPerSecond != null && session.tokensPerSecond > 0) tokensPerSecond = session.tokensPerSecond;
    const ttft = session.timeToFirstTokenMs;
    if (ttft != null && ttft > 0) timeToFirstTokenMs = Math.min(timeToFirstTokenMs ?? ttft, ttft);
    const weight = PHASE_WEIGHTS[session.phase] ?? PHASE_WEIGHTS.UNKNOWN;
    if (weight < (PHASE_WEIGHTS[phase] ?? PHASE_WEIGHTS.UNKNOWN)) phase = session.phase;
    const rank = actionPriority(session);
    if (rank > priority) {
      active = session;
      priority = rank;
    }
    if (session.isSubagent) isSubagent = true;
    if (session.isActivelyWorking) isActivelyWorking = true;
  }
  const contextBreakdown =
    list.find((s) => s.contextTokens === contextTokens && s.contextBreakdown)?.contextBreakdown ??
    list.find((s) => s.contextBreakdown)?.contextBreakdown ??
    null;
  return {
    activeSessionCount: sessionIds.size, elapsedSeconds, tokenCount, contextTokens, contextBreakdown,
    tokensPerSecond, timeToFirstTokenMs, exitAlpha, sessionIds: [...sessionIds], requestIds: [...requestIds],
    phase, clientSourceNames: deduplicateClientSourceNames(sources), isSubagent, isActivelyWorking,
    actionKind: active.actionKind, actionLabel: active.actionLabel, toolCallName: active.toolCallName,
    actionTarget: active.actionTarget, backgroundTaskCount: active.backgroundTaskCount,
  };
}

/** 将活跃会话列表按宿主、账号、模型和子代理身份聚合为目标卡片。 */
export function aggregateByAccountAndModel(
  sessions: TopologySession[],
  accounts?: AccountInfo[],
  quotas?: Record<string, AccountQuotaSnapshot>,
): TargetCardNode[] {
  if (sessions.length === 0) return [];
  const { groups, latest } = groupTargets(sessions);
  // 只在本次聚合内复用账号和模型族的快照，切号或额度事件不会命中旧结果。
  const resolved = new Map<string, ResolvedModelQuota | null>();
  const result: TargetCardNode[] = [];
  for (const [key, list] of groups) {
    const first = list[0];
    const quota = quotaForTarget(list, latest, resolved, accounts, quotas);
    result.push({
      key,
      accountEmailOrProvider: first.accountEmailOrProvider,
      modelName: first.modelName,
      inferenceTier: first.inferenceTier,
      sourceHost: first.sourceHost,
      ...targetActivity(list),
      isOfficial: Boolean(first.isOfficial),
      quotaBadgeText: quota?.badgeText ?? '',
      fiveHourQuotaPercent: quota?.window === '5h' ? quota.percent : null,
      quotaPercent: quota?.percent ?? null,
      quotaWindow: quota?.window ?? null,
    });
  }
  return result;
}

/** 5 小时额度徽章共享语义类（使用 index.css 统一 `--studio-badge-*` 令牌） */
export function quotaBadgeClass(percent: number): string {
  if (percent <= 20) return 'studio-badge-error';
  if (percent <= 50) return 'studio-badge-warning';
  return 'studio-badge-success';
}
