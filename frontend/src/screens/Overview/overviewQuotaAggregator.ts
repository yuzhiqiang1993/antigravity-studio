/**
 * Overview 账号模型配额聚合、Argon 池判定与模型展示格式化纯函数
 */

import type { AccountInfo, AccountQuotaSnapshot, ModelQuotaInfo } from '../../types';
import { DISPLAY_LEVEL_TOKENS } from '../Accounts/dialogs/modelDispatchLogic.ts';
import { lowestQuota } from '../Accounts/quotaBuckets.ts';
import {
  formatQuotaPercent,
  isValidQuotaItem,
  resolveQuotaPercent,
} from '../../utils/quotaFormat.ts';
import type { SessionFlowPhase, TargetCardNode, TopologySession } from './types.ts';
import { deduplicateClientSourceNames, targetCardKey } from './types.ts';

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

/** 宿主、会话与模型卡片使用相同优先级，活跃传输优先于终态。 */
function dominantFlowPhase(phases: SessionFlowPhase[]): SessionFlowPhase | null {
  let best: SessionFlowPhase | null = null;
  let bestWeight = Number.POSITIVE_INFINITY;
  for (const phase of phases) {
    const weight = PHASE_WEIGHTS[phase] ?? PHASE_WEIGHTS.UNKNOWN;
    if (weight < bestWeight) {
      bestWeight = weight;
      best = phase;
    }
  }
  return best;
}

export interface ResolvedModelQuota {
  percent: number;
  window: '5h' | 'weekly';
  badgeText: string;
}

export function isArgonModelName(modelName?: string): boolean {
  return /argon/i.test(modelName || '');
}

export function normalizeOverviewModelKey(raw?: string | null): string {
  return String(raw || '').trim().toLowerCase().replace(/^models\//, '');
}

export function isQuotaModelArgon(m: ModelQuotaInfo): boolean {
  const family = (m.family || '').toLowerCase();
  if (family === 'gemini-argon') return true;
  const candidate = m as ModelQuotaInfo & { schedulingGroup?: string; scheduling_group?: string };
  const group = String(candidate.schedulingGroup || candidate.scheduling_group || '').toLowerCase();
  if (group === 'gemini-argon') return true;
  return isArgonModelName(m.id) || isArgonModelName(m.runtimeModelId) || isArgonModelName(m.displayName);
}

export function findAccountQuotaSnapshot(
  accounts?: AccountInfo[],
  quotas?: Record<string, AccountQuotaSnapshot>,
  email?: string,
): AccountQuotaSnapshot | undefined {
  if (!email || !accounts || !quotas) return undefined;
  const targetEmail = email.toLowerCase().trim();
  const account = accounts.find((a) => a.profile?.email?.toLowerCase().trim() === targetEmail);
  return account ? quotas[account.id] : undefined;
}

export function isAccountModelArgon(
  snapshot: AccountQuotaSnapshot | undefined,
  modelName?: string,
  schedulingGroup?: string | null,
): boolean {
  if (String(schedulingGroup || '').toLowerCase() === 'gemini-argon') return true;
  if (isArgonModelName(modelName)) return true;
  const target = normalizeOverviewModelKey(modelName);
  if (!target || !snapshot?.models?.length) return false;
  return snapshot.models.some((m) => {
    const keys = [m.id, m.runtimeModelId, m.displayName].map(normalizeOverviewModelKey).filter(Boolean);
    return keys.includes(target) && isQuotaModelArgon(m);
  });
}

function toWindowQuota(
  items: ModelQuotaInfo[],
  window: '5h' | 'weekly',
): ResolvedModelQuota | null {
  const slot = lowestQuota(items.filter((b) => b.window === window && !b.disabled));
  if (!isValidQuotaItem(slot)) return null;
  const pct = resolveQuotaPercent(slot);
  const prefix = window === 'weekly' ? '周' : '5h';
  return { percent: pct, window, badgeText: `${prefix} ${formatQuotaPercent(pct)}%` };
}

/**
 * 从全局账号与配额池中解析指定账号目标模型的额度（优先 5 小时，次选周配额）。
 * 规则：
 * 1. 如果能获取到目标模型的 5 小时额度，就显示 5 小时额度；
 * 2. 否则就尝试获取周额度显示（如 Argon 独立池）；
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

  const isArgon = isAccountModelArgon(snapshot, modelName, schedulingGroup);
  const isClaude = !isArgon && (modelName || '').toLowerCase().includes('claude');

  if (isArgon) {
    // 1. Argon 模型：优先检查是否有具体 5 小时配额桶（前瞻兼容），其次检查独立周配额
    const groups = snapshot.groups || [];
    const argonBuckets = groups.flatMap((g) =>
      g.id?.toLowerCase() === 'gemini-argon'
        ? g.buckets || []
        : (g.buckets || []).filter((b) => isQuotaModelArgon(b)),
    );
    const fromArgonGroup = toWindowQuota(argonBuckets, '5h') ?? toWindowQuota(argonBuckets, 'weekly');
    if (fromArgonGroup) return fromArgonGroup;

    // 若 groups 未命中，仅在无 summary groups 时检查 models（兼容未带 groups 的轻量快照）
    if (groups.length === 0) {
      const argonModels = (snapshot.models || []).filter((m) => isQuotaModelArgon(m) && !m.disabled);
      const fromArgonModels = toWindowQuota(argonModels, '5h') ?? toWindowQuota(argonModels, 'weekly');
      if (fromArgonModels) return fromArgonModels;
    }

    // 3. 若为 Argon 共享池（无独立 Argon 配额，但有启用的 Argon 5h 模型与 Gemini 共享额度），按共享池取 5h 或周配额
    const hasEnabledArgon = (snapshot.models || []).some((m) => isQuotaModelArgon(m) && !m.disabled);
    if (hasEnabledArgon) {
      const geminiGroups = groups.filter(
        (g) => g.family?.toLowerCase() === 'gemini' && g.id?.toLowerCase() !== 'gemini-argon',
      );
      const geminiBuckets = geminiGroups.flatMap((g) =>
        (g.buckets || []).filter((b) => !isQuotaModelArgon(b)),
      );
      const fromShared = toWindowQuota(geminiBuckets, '5h') ?? toWindowQuota(geminiBuckets, 'weekly');
      if (fromShared) return fromShared;
    }

    return null;
  }

  // 非 Argon 模型（标准 Gemini / Claude 模型）
  const family = isClaude ? 'claude' : 'gemini';
  const groups = snapshot.groups || [];
  const familyGroups = groups.filter(
    (g) => (g.family?.toLowerCase() === family || g.id?.toLowerCase() === family) && g.id?.toLowerCase() !== 'gemini-argon',
  );
  const familyBuckets = familyGroups.flatMap((g) => (g.buckets || []).filter((b) => !isQuotaModelArgon(b)));

  const fromFamilyGroups = toWindowQuota(familyBuckets, '5h') ?? toWindowQuota(familyBuckets, 'weekly');
  if (fromFamilyGroups) return fromFamilyGroups;

  // 若 groups 无匹配，查 models
  const familyModels = (snapshot.models || []).filter((m) => {
    if (isQuotaModelArgon(m)) return false;
    if (m.disabled) return false;
    if (m.family) return m.family.toLowerCase() === family;
    return m.id.toLowerCase().includes(family) || m.displayName.toLowerCase().includes(family);
  });

  return toWindowQuota(familyModels, '5h') ?? toWindowQuota(familyModels, 'weekly');
}

function resolveSessionQuotaKey(
  session: TopologySession,
  accounts?: AccountInfo[],
  quotas?: Record<string, AccountQuotaSnapshot>,
): string {
  const isArgon = isAccountModelArgon(
    findAccountQuotaSnapshot(accounts, quotas, session.accountEmailOrProvider),
    session.modelName,
  );
  const isClaude = !isArgon && (session.modelName || '').toLowerCase().includes('claude');
  const groupKey = isArgon ? 'argon' : isClaude ? 'claude' : 'gemini';
  return `${(session.accountEmailOrProvider || '').toLowerCase().trim()}@@${groupKey}`;
}

/** 将活跃会话列表按 (宿主, 账号, 模型) 聚合为目标卡片列表 */
export function aggregateByAccountAndModel(
  sessions: TopologySession[],
  accounts?: AccountInfo[],
  quotas?: Record<string, AccountQuotaSnapshot>,
): TargetCardNode[] {
  if (sessions.length === 0) return [];

  // 1. 扫描当前同屏所有会话，按 (账号邮箱, 模型分组) 建立最新会话配额映射。
  const latestSessionQuotaMap = new Map<string, ResolvedModelQuota>();
  const sortedSessions = [...sessions].sort((a, b) => b.startedAtMs - a.startedAtMs);
  for (const s of sortedSessions) {
    if (!s.isOfficial) continue;
    const quotaKey = resolveSessionQuotaKey(s, accounts, quotas);
    if (latestSessionQuotaMap.has(quotaKey)) continue;
    if (s.quotaPercent !== null && s.quotaPercent !== undefined) {
      latestSessionQuotaMap.set(quotaKey, {
        percent: s.quotaPercent,
        window: s.quotaWindow ?? '5h',
        badgeText:
          s.quotaBadgeText ||
          (s.quotaWindow === 'weekly'
            ? `周 ${formatQuotaPercent(s.quotaPercent)}%`
            : `5h ${formatQuotaPercent(s.quotaPercent)}%`),
      });
    } else if (s.fiveHourQuotaPercent !== null && s.fiveHourQuotaPercent !== undefined) {
      latestSessionQuotaMap.set(quotaKey, {
        percent: s.fiveHourQuotaPercent,
        window: '5h',
        badgeText: s.quotaBadgeText || `5h ${formatQuotaPercent(s.fiveHourQuotaPercent)}%`,
      });
    }
  }

  const groups = new Map<string, TopologySession[]>();
  for (const session of sessions) {
    const key = targetCardKey(session);
    const bucket = groups.get(key);
    if (bucket) bucket.push(session);
    else groups.set(key, [session]);
  }

  const result: TargetCardNode[] = [];
  groups.forEach((list, key) => {
    const first = list[0];
    const totalTokens = list.map((s) => s.tokenCount).filter((v): v is number => v !== null && v !== undefined);
    const contextTokensList = list.map((s) => s.contextTokens).filter((v): v is number => v !== null && v !== undefined && v > 0);
    const tpsList = list.map((s) => s.tokensPerSecond).filter((v): v is number => v !== null && v !== undefined && v > 0);
    const ttftList = list.map((s) => s.timeToFirstTokenMs).filter((v): v is number => v !== null && v !== undefined && v > 0);
    const maxContextTokens = contextTokensList.length > 0 ? Math.max(...contextTokensList) : null;
    const maxContextBreakdown =
      list.find((s) => s.contextTokens === maxContextTokens && s.contextBreakdown)?.contextBreakdown ??
      list.find((s) => s.contextBreakdown)?.contextBreakdown ??
      null;
    const latestTps = tpsList.length > 0 ? tpsList[tpsList.length - 1] : null;
    const minTtft = ttftList.length > 0 ? Math.min(...ttftList) : null;
    const distinctSessions = Array.from(new Set(list.map((s) => s.sessionId)));
    const dominant = dominantFlowPhase(list.map((s) => s.phase)) ?? first.phase;
    const activeToolSession =
      list.find((s) => s.isActivelyWorking && s.toolCallName) ??
      list.find((s) => s.isActivelyWorking && (s.actionKind || s.actionLabel)) ??
      list.find((s) => s.toolCallName) ??
      first;

    const baseNode = {
      key,
      accountEmailOrProvider: first.accountEmailOrProvider,
      modelName: first.modelName,
      inferenceTier: first.inferenceTier,
      activeSessionCount: distinctSessions.length,
      elapsedSeconds: list.reduce((acc, s) => Math.max(acc, s.elapsedSeconds), first.elapsedSeconds),
      tokenCount: totalTokens.length > 0 ? totalTokens.reduce((a, b) => a + b, 0) : null,
      contextTokens: maxContextTokens,
      contextBreakdown: maxContextBreakdown,
      tokensPerSecond: latestTps,
      timeToFirstTokenMs: minTtft,
      exitAlpha: list.reduce((acc, s) => Math.max(acc, s.exitAlpha), 0),
      sessionIds: distinctSessions,
      requestIds: Array.from(new Set(list.map((s) => s.requestId))),
      phase: dominant,
      clientSourceNames: deduplicateClientSourceNames(list.map((s) => s.clientSourceName)),
      sourceHost: first.sourceHost,
      isSubagent: list.some((s) => s.isSubagent),
      isActivelyWorking: list.some((s) => s.isActivelyWorking),
      actionKind: activeToolSession?.actionKind,
      actionLabel: activeToolSession?.actionLabel,
      toolCallName: activeToolSession?.toolCallName,
    };

    // 三方模型：都获取不到或者是三方模型，就不显示
    if (!first.isOfficial) {
      result.push({
        ...baseNode,
        isOfficial: false,
        quotaBadgeText: '',
        fiveHourQuotaPercent: null,
        quotaPercent: null,
        quotaWindow: null,
      });
      return;
    }

    // 官方模型：优先从全局真理源解析目标模型的 5h 或周配额
    const globalQuota = resolveAccountModelQuota(accounts, quotas, first.accountEmailOrProvider, first.modelName);

    // 备选 2: 同屏同账号最新发起的会话携带的配额
    const quotaKey = resolveSessionQuotaKey(first, accounts, quotas);
    const latestSessionQuota = latestSessionQuotaMap.get(quotaKey) ?? null;

    // 备选 3: 本组内会话携带的配额
    const localSession = list
      .slice()
      .sort((a, b) => b.startedAtMs - a.startedAtMs)
      .find((s) => (s.quotaPercent !== null && s.quotaPercent !== undefined) || (s.fiveHourQuotaPercent !== null && s.fiveHourQuotaPercent !== undefined));

    let finalPercent: number | null = null;
    let finalWindow: '5h' | 'weekly' | null = null;
    let finalBadgeText = '';

    if (globalQuota) {
      finalPercent = globalQuota.percent;
      finalWindow = globalQuota.window;
      finalBadgeText = globalQuota.badgeText;
    } else if (latestSessionQuota) {
      finalPercent = latestSessionQuota.percent;
      finalWindow = latestSessionQuota.window;
      finalBadgeText = latestSessionQuota.badgeText;
    } else if (localSession) {
      finalPercent = localSession.quotaPercent ?? localSession.fiveHourQuotaPercent ?? null;
      finalWindow = localSession.quotaWindow ?? (localSession.fiveHourQuotaPercent !== null ? '5h' : null);
      finalBadgeText =
        localSession.quotaBadgeText ||
        (finalPercent !== null
          ? finalWindow === 'weekly'
            ? `周 ${formatQuotaPercent(finalPercent)}%`
            : `5h ${formatQuotaPercent(finalPercent)}%`
          : '');
    }

    result.push({
      ...baseNode,
      isOfficial: true,
      quotaBadgeText: finalBadgeText,
      fiveHourQuotaPercent: finalWindow === '5h' ? finalPercent : null,
      quotaPercent: finalPercent,
      quotaWindow: finalWindow,
    });
  });
  return result;
}

/** 把模型名与推理档位拼合为展示文本（1:1 对齐 SessionCompactColumn 的档位清洗逻辑） */
export function composeModelLabel(modelName: string, inferenceTier: string): string {
  const rawTier = String(inferenceTier ?? '').trim();
  const cleanTier = rawTier.replace(/推理/g, '').trim();
  if (
    !cleanTier ||
    cleanTier.toLowerCase() === 'off' ||
    cleanTier.toLowerCase() === 'fast' ||
    cleanTier === '标准'
  ) {
    return modelName;
  }
  if (modelName.toLowerCase().includes(`(${cleanTier.toLowerCase()})`)) return modelName;
  return `${modelName} (${cleanTier})`;
}

/** 推理档位展示标签（对齐 CMP `ReasoningLevel.label`）。 */
export const REASONING_LEVEL_LABELS: Record<string, string> = {
  off: 'Off',
  low: 'Low',
  medium: 'Medium',
  high: 'High',
  x_high: 'X-High',
  max: 'Max',
  adaptive: 'Adaptive',
  auto: 'Auto',
};

/** 去掉展示名末尾的档位后缀（对齐 CMP `stripDisplayLevelSuffix`）。 */
export function stripDisplayLevelSuffix(displayName: string): string {
  let value = String(displayName ?? '').trim();
  for (;;) {
    const lower = value.toLowerCase();
    let matched = false;
    for (const token of DISPLAY_LEVEL_TOKENS) {
      if (lower.endsWith(` (${token})`)) {
        value = value.slice(0, value.length - token.length - 3).trim();
        matched = true;
        break;
      }
      if (lower.endsWith(` ${token}`)) {
        value = value.slice(0, value.length - token.length - 1).trim();
        matched = true;
        break;
      }
    }
    if (!matched) return value;
  }
}

/** 解析活动日志的 model_identity_json，失败返回 null。 */
export function parseModelIdentity(raw: unknown): any | null {
  if (!raw) return null;
  try {
    return typeof raw === 'string' ? JSON.parse(raw) : raw;
  } catch {
    return null;
  }
}

/** 由模型身份计算展示名（对齐 CMP `detailedDisplayName`）。 */
export function identityDisplayName(identity: any): string {
  if (!identity) return '';
  const base = String(identity.display_name ?? '').trim();
  const primary = String(
    identity.catalog_model_id ?? identity.runtime_model_id ?? identity.variant_id ?? identity.provider_model_id ?? '',
  )
    .replace(/^(official-variant:|official-binding:|variant:|binding:|catalog:|runtime:|models\/)/, '')
    .trim();
  const name = base || primary;
  if (!name) return '';

  const level = String(identity?.reasoning_profile?.level ?? '').toLowerCase();
  const label = REASONING_LEVEL_LABELS[level];
  if (!label || level === 'off') return name;
  if (name.toLowerCase().includes(label.toLowerCase())) return name;
  return `${stripDisplayLevelSuffix(name)} (${label})`;
}

/** 活动日志的可读模型名：优先身份展示名，兜底原始 model_id。 */
export function resolveLogModelLabel(log: { model_identity_json?: string | null; model_id?: string | null } | null): string {
  if (!log) return '';
  return identityDisplayName(parseModelIdentity(log.model_identity_json)) || String(log.model_id ?? '');
}

/** 5 小时额度徽章共享语义类（使用 index.css 统一 `--studio-badge-*` 令牌） */
export function quotaBadgeClass(percent: number): string {
  if (percent <= 20) return 'studio-badge-error';
  if (percent <= 50) return 'studio-badge-warning';
  return 'studio-badge-success';
}
