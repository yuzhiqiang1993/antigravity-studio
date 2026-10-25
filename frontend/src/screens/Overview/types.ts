/**
 * Overview 全景调度驾驶舱领域模型与纯函数工具集
 *
 * 严格 1:1 对齐 CMP 侧 domain/model/routing/RouteTopologyModels.kt 与
 * domain/model/host/HostTypes.kt，作为 React 侧唯一的数据真理源。
 */

import type { AccountInfo, AccountQuotaSnapshot } from '../../types';

// =============================================================================
// 1. 宿主类型（严格限定 4 种：app / extension / cli / ide，绝不引入第三方 IDE）
// =============================================================================

export type HostKey = 'app' | 'extension' | 'cli' | 'ide';

/** 拓扑大盘与宿主看板固定自上而下的视觉展示优先级：App -> VS Code -> CLI -> IDE */
export const HOST_DISPLAY_ORDER: Record<HostKey, number> = {
  app: 0,
  extension: 1,
  cli: 2,
  ide: 3,
};

export const HOST_KEYS: HostKey[] = ['app', 'extension', 'cli', 'ide'];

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

/** CLI 代理启动命令（1:1 对齐 CMP `hostViewModel.copyCliLaunchCommand`） */
export const CLI_LAUNCH_COMMAND = 'agy-studio --dangerously-skip-permissions';

/**
 * 将后端任意宿主标识归一化为 4 种标准宿主键。
 * 明确拒绝 cursor / windsurf / trae 等非官方宿主，返回 null 交由调用方忽略。
 *
 * 同时兼容**客户端展示名**（"Antigravity App" / "Antigravity CLI" / "VS Code" / "Cockpit Plugin"…）：
 * 后端 `DetectClientSource` 返回的是展示名，若直接当作 `source_host` 下发，
 * 早期实现会因为匹配不到宿主而丢掉整条光缆。
 */
export function normalizeHostKey(raw: unknown): HostKey | null {
  const value = String(raw ?? '')
    .trim()
    .toLowerCase();
  if (!value) return null;

  // App：Antigravity App 桌面端
  if (
    value === 'app' ||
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
    value === 'extension' ||
    value.includes('vscode') ||
    value.includes('vs code') ||
    value.includes('vs-code') ||
    value.includes('visual studio code') ||
    value.includes('cockpit') ||
    value.includes('extension')
  ) {
    return 'extension';
  }
  // CLI / IDE 用单词边界判断，避免 "Other Client" 里的 client 被误判成 cli
  const words = value.split(/[^a-z0-9]+/).filter(Boolean);
  const hasWord = (word: string) => words.includes(word);

  // CLI
  if (value === 'cli' || hasWord('cli') || value.startsWith('agy')) return 'cli';
  // IDE：Antigravity IDE / Cursor / JetBrains / Zed / Xcode
  if (
    value === 'ide' ||
    value === 'antigravity_ide' ||
    hasWord('ide') ||
    value.includes('cursor') ||
    value.includes('jetbrains') ||
    value.includes('intellij') ||
    value.includes('zed') ||
    value.includes('xcode') ||
    value.includes('codeium')
  ) {
    return 'ide';
  }
  // 兜底：任何包含 antigravity 的未知展示名都归入桌面端
  if (value.includes('antigravity')) return 'app';
  return null;
}

/** 宿主键对应的客户端展示名（与 CMP `HostType.displayName` 一致） */
export const HOST_DISPLAY_NAME: Record<HostKey, string> = {
  app: 'Antigravity App',
  extension: 'Antigravity for VS Code',
  cli: 'Antigravity CLI',
  ide: 'Antigravity IDE',
};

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

export function isPhaseFailure(phase: SessionFlowPhase): boolean {
  return phase === 'FAILED' || phase === 'INTERRUPTED' || phase === 'CANCELLED';
}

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
export function dominantFlowPhase(phases: SessionFlowPhase[]): SessionFlowPhase | null {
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

export function normalizePhase(raw: unknown): SessionFlowPhase {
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
  /** 如 "Fast 推理" */
  inferenceTier: string;
  elapsedSeconds: number;
  tokenCount: number | null;
  /** 退场过渡透明度 */
  exitAlpha: number;
  startedAtMs: number;
  phase: SessionFlowPhase;
  clientSourceName: string;
  requestId: string;
  isSubagent: boolean;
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
  return `${hostPart}@@${session.accountEmailOrProvider}@@${session.modelName}@@${session.isSubagent}`;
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
  exitAlpha: number;
  sessionIds: string[];
  /** 该卡片上当前活跃请求的 requestId（与光缆锚点、端点圆环一一对应） */
  requestIds: string[];
  phase: SessionFlowPhase;
  clientSourceNames: string[];
  sourceHost: HostKey | null;
  isSubagent: boolean;
  isActivelyWorking: boolean;
}

export interface ResolvedModelQuota {
  percent: number;
  window: '5h' | 'weekly';
  badgeText: string;
}

export function isArgonModelName(modelName?: string): boolean {
  return /argon|^model_placeholder_m41[789]$/i.test(modelName || '');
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
  modelName?: string
): ResolvedModelQuota | null {
  if (!email || !accounts || !quotas) return null;
  const targetEmail = email.toLowerCase().trim();
  const account = accounts.find((a) => a.profile?.email?.toLowerCase().trim() === targetEmail);
  if (!account) return null;

  const snapshot = quotas[account.id];
  if (!snapshot || snapshot.isError || snapshot.isForbidden) return null;

  const isArgon = isArgonModelName(modelName);
  const isClaude = !isArgon && (modelName || '').toLowerCase().includes('claude');

  if (isArgon) {
    // 1. Argon 模型：优先检查是否有具体 5 小时配额桶（前瞻兼容）
    const groups = snapshot.groups || [];
    const argonBuckets = groups.flatMap((g) =>
      g.id?.toLowerCase() === 'gemini-argon'
        ? g.buckets || []
        : (g.buckets || []).filter((b) => isArgonModelName(b.id))
    );
    const fiveHourBucket = argonBuckets.find((b) => b.window === '5h' && !b.disabled);
    if (fiveHourBucket && typeof fiveHourBucket.percentage === 'number') {
      const pct = fiveHourBucket.isExhausted ? 0 : Math.max(0, Math.min(100, fiveHourBucket.percentage));
      return { percent: pct, window: '5h', badgeText: `5h ${pct}%` };
    }

    // 2. 检查是否有周配额（Argon 独立池）
    const weeklyBucket = argonBuckets.find((b) => b.window === 'weekly' && !b.disabled);
    if (weeklyBucket && typeof weeklyBucket.percentage === 'number') {
      const pct = weeklyBucket.isExhausted ? 0 : Math.max(0, Math.min(100, weeklyBucket.percentage));
      return { percent: pct, window: 'weekly', badgeText: `周 ${pct}%` };
    }

    // 若 groups 未命中，检查 models（兼容未带 groups 的轻量快照）
    const argonModels = (snapshot.models || []).filter((m) => isArgonModelName(m.id) && !m.disabled);
    const fiveHourModel = argonModels.find((m) => m.window === '5h');
    if (fiveHourModel && typeof fiveHourModel.percentage === 'number') {
      const pct = fiveHourModel.isExhausted ? 0 : Math.max(0, Math.min(100, fiveHourModel.percentage));
      return { percent: pct, window: '5h', badgeText: `5h ${pct}%` };
    }
    const weeklyModel = argonModels.find((m) => m.window === 'weekly');
    if (weeklyModel && typeof weeklyModel.percentage === 'number') {
      const pct = weeklyModel.isExhausted ? 0 : Math.max(0, Math.min(100, weeklyModel.percentage));
      return { percent: pct, window: 'weekly', badgeText: `周 ${pct}%` };
    }

    // 3. 若为 Argon 共享池（无独立 Argon 配额，但有 Gemini 共享额度），按共享池取 5h 或周配额
    const hasEnabledArgon = (snapshot.models || []).some((m) => isArgonModelName(m.id) && !m.disabled);
    if (hasEnabledArgon) {
      const geminiGroups = groups.filter((g) => g.family?.toLowerCase() === 'gemini' && g.id?.toLowerCase() !== 'gemini-argon');
      const geminiBuckets = geminiGroups.flatMap((g) => g.buckets || []);
      const gemini5h = geminiBuckets.find((b) => b.window === '5h' && !b.disabled);
      if (gemini5h && typeof gemini5h.percentage === 'number') {
        const pct = gemini5h.isExhausted ? 0 : Math.max(0, Math.min(100, gemini5h.percentage));
        return { percent: pct, window: '5h', badgeText: `5h ${pct}%` };
      }
      const geminiWeekly = geminiBuckets.find((b) => b.window === 'weekly' && !b.disabled);
      if (geminiWeekly && typeof geminiWeekly.percentage === 'number') {
        const pct = geminiWeekly.isExhausted ? 0 : Math.max(0, Math.min(100, geminiWeekly.percentage));
        return { percent: pct, window: 'weekly', badgeText: `周 ${pct}%` };
      }
    }

    return null;
  }

  // 非 Argon 模型（标准 Gemini / Claude 模型）
  const family = isClaude ? 'claude' : 'gemini';
  const groups = snapshot.groups || [];
  const familyGroups = groups.filter(
    (g) => (g.family?.toLowerCase() === family || g.id?.toLowerCase() === family) && g.id?.toLowerCase() !== 'gemini-argon'
  );
  const familyBuckets = familyGroups.flatMap((g) => (g.buckets || []).filter((b) => !isArgonModelName(b.id)));

  // 1. 优先尝试 5 小时额度
  const fiveHourBucket = familyBuckets.find((b) => b.window === '5h' && !b.disabled);
  if (fiveHourBucket && typeof fiveHourBucket.percentage === 'number') {
    const pct = fiveHourBucket.isExhausted ? 0 : Math.max(0, Math.min(100, fiveHourBucket.percentage));
    return { percent: pct, window: '5h', badgeText: `5h ${pct}%` };
  }

  // 2. 次选周额度
  const weeklyBucket = familyBuckets.find((b) => b.window === 'weekly' && !b.disabled);
  if (weeklyBucket && typeof weeklyBucket.percentage === 'number') {
    const pct = weeklyBucket.isExhausted ? 0 : Math.max(0, Math.min(100, weeklyBucket.percentage));
    return { percent: pct, window: 'weekly', badgeText: `周 ${pct}%` };
  }

  // 若 groups 无匹配，查 models
  const familyModels = (snapshot.models || []).filter((m) => {
    if (isArgonModelName(m.id)) return false;
    if (m.disabled) return false;
    if (m.family) return m.family.toLowerCase() === family;
    return m.id.toLowerCase().includes(family) || m.displayName.toLowerCase().includes(family);
  });

  const fiveHourModel = familyModels.find((m) => m.window === '5h');
  if (fiveHourModel && typeof fiveHourModel.percentage === 'number') {
    const pct = fiveHourModel.isExhausted ? 0 : Math.max(0, Math.min(100, fiveHourModel.percentage));
    return { percent: pct, window: '5h', badgeText: `5h ${pct}%` };
  }

  const weeklyModel = familyModels.find((m) => m.window === 'weekly');
  if (weeklyModel && typeof weeklyModel.percentage === 'number') {
    const pct = weeklyModel.isExhausted ? 0 : Math.max(0, Math.min(100, weeklyModel.percentage));
    return { percent: pct, window: 'weekly', badgeText: `周 ${pct}%` };
  }

  return null;
}

/**
 * 从全局账号与配额池中解析指定账号目标模型的当前 5 小时剩余百分比。
 * 作为前端拓扑大盘与会话节点的 Single Source of Truth，彻底避免各卡片数据因发起时间差而出现不一致。
 */
export function resolveAccountFiveHourQuota(
  accounts?: AccountInfo[],
  quotas?: Record<string, AccountQuotaSnapshot>,
  email?: string,
  modelName?: string
): number | null {
  const resolved = resolveAccountModelQuota(accounts, quotas, email, modelName);
  return resolved?.percent ?? null;
}

/** 将活跃会话列表按 (宿主, 账号, 模型) 聚合为目标卡片列表 */
export function aggregateByAccountAndModel(
  sessions: TopologySession[],
  accounts?: AccountInfo[],
  quotas?: Record<string, AccountQuotaSnapshot>
): TargetCardNode[] {
  if (sessions.length === 0) return [];

  // 1. 扫描当前同屏所有会话，按 (账号邮箱, 模型分组) 建立最新会话配额映射。
  const latestSessionQuotaMap = new Map<string, { percent: number; window: '5h' | 'weekly'; badgeText: string }>();
  const sortedSessions = [...sessions].sort((a, b) => b.startedAtMs - a.startedAtMs);
  for (const s of sortedSessions) {
    if (!s.isOfficial) continue;
    const isArgon = isArgonModelName(s.modelName);
    const isClaude = !isArgon && (s.modelName || '').toLowerCase().includes('claude');
    const groupKey = isArgon ? 'argon' : isClaude ? 'claude' : 'gemini';
    const quotaKey = `${(s.accountEmailOrProvider || '').toLowerCase().trim()}@@${groupKey}`;
    if (!latestSessionQuotaMap.has(quotaKey)) {
      if (s.quotaPercent !== null && s.quotaPercent !== undefined) {
        latestSessionQuotaMap.set(quotaKey, {
          percent: s.quotaPercent,
          window: s.quotaWindow ?? '5h',
          badgeText: s.quotaBadgeText || (s.quotaWindow === 'weekly' ? `周 ${s.quotaPercent}%` : `5h ${s.quotaPercent}%`),
        });
      } else if (s.fiveHourQuotaPercent !== null && s.fiveHourQuotaPercent !== undefined) {
        latestSessionQuotaMap.set(quotaKey, {
          percent: s.fiveHourQuotaPercent,
          window: '5h',
          badgeText: s.quotaBadgeText || `5h ${s.fiveHourQuotaPercent}%`,
        });
      }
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
    const distinctSessions = Array.from(new Set(list.map((s) => s.sessionId)));
    const dominant = dominantFlowPhase(list.map((s) => s.phase)) ?? first.phase;

    // 三方模型：都获取不到或者是三方模型，就不显示
    if (!first.isOfficial) {
      result.push({
        key,
        accountEmailOrProvider: first.accountEmailOrProvider,
        modelName: first.modelName,
        inferenceTier: first.inferenceTier,
        isOfficial: false,
        quotaBadgeText: '',
        fiveHourQuotaPercent: null,
        quotaPercent: null,
        quotaWindow: null,
        activeSessionCount: distinctSessions.length,
        elapsedSeconds: list.reduce((acc, s) => Math.max(acc, s.elapsedSeconds), first.elapsedSeconds),
        tokenCount: totalTokens.length > 0 ? totalTokens.reduce((a, b) => a + b, 0) : null,
        exitAlpha: list.reduce((acc, s) => Math.max(acc, s.exitAlpha), 0),
        sessionIds: distinctSessions,
        requestIds: Array.from(new Set(list.map((s) => s.requestId))),
        phase: dominant,
        clientSourceNames: Array.from(new Set(list.map((s) => s.clientSourceName))),
        sourceHost: first.sourceHost,
        isSubagent: list.some((s) => s.isSubagent),
        isActivelyWorking: list.some((s) => s.isActivelyWorking),
      });
      return;
    }

    // 官方模型：优先从全局真理源解析目标模型的 5h 或周配额
    const globalQuota = resolveAccountModelQuota(accounts, quotas, first.accountEmailOrProvider, first.modelName);

    // 备选 2: 同屏同账号最新发起的会话携带的配额
    const isArgon = isArgonModelName(first.modelName);
    const isClaude = !isArgon && (first.modelName || '').toLowerCase().includes('claude');
    const groupKey = isArgon ? 'argon' : isClaude ? 'claude' : 'gemini';
    const quotaKey = `${(first.accountEmailOrProvider || '').toLowerCase().trim()}@@${groupKey}`;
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
      finalBadgeText = localSession.quotaBadgeText || (finalPercent !== null ? (finalWindow === 'weekly' ? `周 ${finalPercent}%` : `5h ${finalPercent}%`) : '');
    }

    result.push({
      key,
      accountEmailOrProvider: first.accountEmailOrProvider,
      modelName: first.modelName,
      inferenceTier: first.inferenceTier,
      isOfficial: true,
      quotaBadgeText: finalBadgeText,
      fiveHourQuotaPercent: finalWindow === '5h' ? finalPercent : null,
      quotaPercent: finalPercent,
      quotaWindow: finalWindow,
      activeSessionCount: distinctSessions.length,
      elapsedSeconds: list.reduce((acc, s) => Math.max(acc, s.elapsedSeconds), first.elapsedSeconds),
      tokenCount: totalTokens.length > 0 ? totalTokens.reduce((a, b) => a + b, 0) : null,
      exitAlpha: list.reduce((acc, s) => Math.max(acc, s.exitAlpha), 0),
      sessionIds: distinctSessions,
      requestIds: Array.from(new Set(list.map((s) => s.requestId))),
      phase: dominant,
      clientSourceNames: Array.from(new Set(list.map((s) => s.clientSourceName))),
      sourceHost: first.sourceHost,
      isSubagent: list.some((s) => s.isSubagent),
      isActivelyWorking: list.some((s) => s.isActivelyWorking),
    });
  });
  return result;
}

// =============================================================================
// 5. 后端载荷归一化（同时兼容 ActiveSessionNodeState 与 SessionItem 两种形状）
// =============================================================================

function firstNonEmpty(...values: unknown[]): string {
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

/** 将后端任意形状的在途会话载荷归一化为 TopologySession */
export function normalizeTopologySession(raw: any, startedAtMs: number): TopologySession | null {
  if (!raw || typeof raw !== 'object') return null;

  const sessionId = firstNonEmpty(raw.session_id, raw.sessionId, raw.id, raw.request_id, raw.requestId);
  if (!sessionId) return null;

  const requestId = firstNonEmpty(raw.request_id, raw.requestId, sessionId);
  const modelName = firstNonEmpty(raw.model_name, raw.modelName, raw.model_id, raw.modelId, raw.title);
  const account = firstNonEmpty(
    raw.account_email,
    raw.accountEmail,
    raw.account_name,
    raw.accountName,
    raw.host_detail,
    raw.hostDetail
  );
  const quotaBadgeText = firstNonEmpty(raw.quota_badge_text, raw.quotaBadgeText, raw.quota_badge);

  // 5h / 周额度百分比：优先取显式字段，其次从 "5h 92%" 或 "周 85%" 形式的徽章文案解析
  let fiveHourQuotaPercent = toNullableNumber(raw.five_hour_quota_percent ?? raw.fiveHourQuotaPercent);
  let quotaPercent = toNullableNumber(raw.quota_percent ?? raw.quotaPercent ?? fiveHourQuotaPercent);
  let quotaWindow: '5h' | 'weekly' | null = (raw.quota_window ?? raw.quotaWindow) || null;

  if (quotaPercent === null && quotaBadgeText) {
    if (/^5h\s+/i.test(quotaBadgeText)) {
      const parsed = Number.parseInt(quotaBadgeText.replace(/^5h\s+/i, '').replace('%', '').trim(), 10);
      if (Number.isFinite(parsed)) {
        quotaPercent = parsed;
        quotaWindow = '5h';
      }
    } else if (/^(?:周|7d|weekly)\s+/i.test(quotaBadgeText)) {
      const parsed = Number.parseInt(quotaBadgeText.replace(/^(?:周|7d|weekly)\s+/i, '').replace('%', '').trim(), 10);
      if (Number.isFinite(parsed)) {
        quotaPercent = parsed;
        quotaWindow = 'weekly';
      }
    }
  }

  if (quotaWindow === '5h' && fiveHourQuotaPercent === null) {
    fiveHourQuotaPercent = quotaPercent;
  }

  const elapsedSeconds = toNumber(raw.elapsed_seconds ?? raw.elapsedSeconds ?? raw.step_count, 0);
  const phase = normalizePhase(raw.flow_phase ?? raw.flowPhase ?? raw.phase);

  // 宿主判定优先级：后端权威字段 `source_host` / `source_type` 优先，
  // 前端派生字段 `sourceHost` 仅作兜底（它可能被上游 map 逻辑统一写成 app）。
  const sourceHost = normalizeHostKey(
    raw.source_host ?? raw.source_type ?? raw.sourceType ?? raw.sourceHost ?? raw.client
  );

  const isOfficial =
    raw.is_official !== undefined
      ? Boolean(raw.is_official)
      : quotaBadgeText === 'BYOK' || raw.quota_badge_text === 'BYOK' || raw.quotaBadgeText === 'BYOK'
        ? false
        : true;

  return {
    sessionId,
    sourceHost,
    isOfficial,
    accountEmailOrProvider: account || firstNonEmpty(raw.provider_name, raw.providerName),
    quotaBadgeText,
    fiveHourQuotaPercent: isOfficial ? fiveHourQuotaPercent : null,
    quotaPercent: isOfficial ? quotaPercent : null,
    quotaWindow: isOfficial ? quotaWindow : null,
    modelName,
    inferenceTier: firstNonEmpty(raw.inference_tier, raw.inferenceTier),
    elapsedSeconds,
    tokenCount: toNullableNumber(raw.token_count ?? raw.tokenCount ?? raw.total_tokens),
    exitAlpha: Math.max(0, Math.min(1, toNumber(raw.exit_alpha ?? raw.exitAlpha, 1))),
    startedAtMs,
    phase,
    clientSourceName: firstNonEmpty(
      raw.client_source_name,
      raw.clientSourceName,
      sourceHost ? HOST_DISPLAY_NAME[sourceHost] : '',
      raw.source_host,
      raw.client,
      'Unknown Client'
    ),
    requestId,
    isSubagent: Boolean(raw.is_subagent ?? raw.isSubagent),
    isActivelyWorking: isPhaseInFlight(phase),
    isRelayed: Boolean(raw.is_relayed ?? raw.isRelayed),
    requestModelId: firstNonEmpty(raw.requested_model_id, raw.requestModelId),
    runtimeModelId: firstNonEmpty(raw.runtime_model_id, raw.runtimeModelId),
    upstreamModelId: firstNonEmpty(raw.upstream_model_id, raw.upstreamModelId),
    responseModelId: firstNonEmpty(raw.response_model_id, raw.responseModelId),
    routingStrategy: firstNonEmpty(raw.routing_strategy, raw.routingStrategy),
    decisionReason: firstNonEmpty(raw.decision_reason, raw.decisionReason),
    hostAccountEmail: firstNonEmpty(raw.host_account_email, raw.hostAccountEmail),
    providerName: firstNonEmpty(raw.provider_name, raw.providerName),
    statusCode: toNullableNumber(raw.status_code ?? raw.statusCode),
  };
}

/**
 * 归一化整个在途会话数组。
 * `startedAt` 由调用方提供，保证同一 requestId 的起飞时刻在会话生命周期内恒定。
 */
export function normalizeTopologySessions(
  payload: unknown,
  startedAt: (requestId: string, elapsedSeconds: number) => number
): TopologySession[] {
  const list = Array.isArray(payload)
    ? payload
    : payload && typeof payload === 'object' && Array.isArray((payload as any).sessions)
      ? (payload as any).sessions
      : [];
  const result: TopologySession[] = [];
  for (const item of list) {
    const requestId = firstNonEmpty(item?.request_id, item?.requestId, item?.session_id, item?.sessionId, item?.id);
    const elapsedSeconds = toNumber(item?.elapsed_seconds ?? item?.elapsedSeconds ?? item?.step_count, 0);
    const session = normalizeTopologySession(item, startedAt(requestId, elapsedSeconds));
    if (session) result.push(session);
  }
  return result;
}

// =============================================================================
// 6. 通用小工具
// =============================================================================

/** 邮箱脱敏（1:1 对齐 CMP `AppLog.maskEmail`） */
export function maskEmail(email: string | null | undefined): string {
  const value = String(email ?? '').trim();
  if (!value) return '<empty>';
  const atIndex = value.indexOf('@');
  if (atIndex <= 0) return '***';
  const prefix = value.slice(0, atIndex);
  const domain = value.slice(atIndex);
  const maskedPrefix = prefix.length <= 3 ? `${prefix.slice(0, 1)}***` : `${prefix.slice(0, 3)}***`;
  return `${maskedPrefix}${domain}`;
}

/** 已是脱敏态则原样返回，避免二次打码 */
export function maskOverviewEmail(account: string): string {
  const value = String(account ?? '');
  if (!value.includes('@')) return value;
  if (value.slice(0, value.indexOf('@')).includes('*')) return value;
  return maskEmail(value);
}

/** 把已脱敏的邮箱回填进原文，保持文案与展示口径一致 */
export function replaceRawEmailWithMasked(text: string, rawAccount: string, maskedAccount: string): string {
  if (!text) return text;
  if (rawAccount.includes('@') && rawAccount !== maskedAccount) {
    return text.split(rawAccount).join(maskedAccount);
  }
  return text;
}

/** 仅时分秒（1:1 对齐 CMP `formatTimeOnly`） */
export function formatClockTime(timestampMs: number): string {
  if (!timestampMs || timestampMs <= 0) return '--:--:--';
  const date = new Date(timestampMs);
  const pad = (n: number) => String(n).padStart(2, '0');
  return `${pad(date.getHours())}:${pad(date.getMinutes())}:${pad(date.getSeconds())}`;
}

/** 千分位整数格式化（1:1 对齐 CMP `String.format(Locale.US, "%,d", ...)`） */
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
const REASONING_LEVEL_LABELS: Record<string, string> = {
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
  const tokens = ['thinking', 'adaptive', 'x-high', 'x_high', 'xhigh', 'medium', 'auto', 'custom', 'default', 'high', 'max', 'low', 'off'];
  for (;;) {
    const lower = value.toLowerCase();
    let matched = false;
    for (const token of tokens) {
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
    identity.catalog_model_id ?? identity.runtime_model_id ?? identity.variant_id ?? identity.provider_model_id ?? ''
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

/** 5 小时额度徽章配色（1:1 对齐 SessionCompactColumn 的三档阈值） */
export function quotaBadgeColor(percent: number, isDark: boolean): string {
  if (percent <= 20) return isDark ? '#F87171' : '#DC2626';
  if (percent <= 50) return isDark ? '#FBBF24' : '#D97706';
  return isDark ? '#34D399' : '#059669';
}

/**
 * 模板插值：同时支持 `{{name}}` 与 Kotlin 风格的 `$name` 占位符。
 * 使用 `\b` 词边界，避免 `$provider` 误伤 `$providerCount`。
 */
export function interpolate(template: string, params: Record<string, string | number>): string {
  let output = String(template ?? '');
  const keys = Object.keys(params).sort((a, b) => b.length - a.length);
  for (const key of keys) {
    const value = String(params[key]);
    output = output.split(`{{${key}}}`).join(value);
    output = output.replace(new RegExp(`\\$${key}\\b`, 'g'), value);
  }
  return output;
}

/** 将整段文本中的关键实体精准提取并应用高亮样式（1:1 对齐 CMP `buildHighlightedText`） */
export interface HighlightSegment {
  text: string;
  highlighted: boolean;
}

export function buildHighlightSegments(fullText: string, targets: string[]): HighlightSegment[] {
  const text = String(fullText ?? '');
  if (!text) return [];
  const validTargets = Array.from(new Set(targets.filter((t) => t && t.trim()))).sort(
    (a, b) => b.length - a.length
  );
  if (validTargets.length === 0) return [{ text, highlighted: false }];

  const ranges: Array<[number, number]> = [];
  for (const target of validTargets) {
    let startIndex = 0;
    while (startIndex < text.length) {
      const idx = text.indexOf(target, startIndex);
      if (idx === -1) break;
      const range: [number, number] = [idx, idx + target.length - 1];
      const overlaps = ranges.some((existing) => Math.max(existing[0], range[0]) <= Math.min(existing[1], range[1]));
      if (!overlaps) ranges.push(range);
      startIndex = idx + target.length;
    }
  }
  if (ranges.length === 0) return [{ text, highlighted: false }];

  ranges.sort((a, b) => a[0] - b[0]);
  const segments: HighlightSegment[] = [];
  let lastIndex = 0;
  for (const [start, end] of ranges) {
    if (start > lastIndex) segments.push({ text: text.slice(lastIndex, start), highlighted: false });
    segments.push({ text: text.slice(start, end + 1), highlighted: true });
    lastIndex = end + 1;
  }
  if (lastIndex < text.length) segments.push({ text: text.slice(lastIndex), highlighted: false });
  return segments;
}

// =============================================================================
// 7. 几何基础类型
// =============================================================================

export interface Point {
  x: number;
  y: number;
}

export interface Bounds {
  x: number;
  y: number;
  width: number;
  height: number;
}

export const ZERO_POINT: Point = { x: 0, y: 0 };

export function isZeroPoint(point: Point | null | undefined): boolean {
  return !point || (point.x === 0 && point.y === 0);
}

export function centerRight(bounds: Bounds): Point {
  return { x: bounds.x + bounds.width, y: bounds.y + bounds.height / 2 };
}

export function centerLeft(bounds: Bounds): Point {
  return { x: bounds.x, y: bounds.y + bounds.height / 2 };
}

export function centerOf(bounds: Bounds): Point {
  return { x: bounds.x + bounds.width / 2, y: bounds.y + bounds.height / 2 };
}

/** 把屏幕坐标点换算为容器内相对坐标 */
export function toLocalPoint(rect: DOMRect, containerRect: DOMRect): Point {
  return { x: rect.left - containerRect.left, y: rect.top - containerRect.top };
}

export function toLocalBounds(rect: DOMRect, containerRect: DOMRect): Bounds {
  return {
    x: rect.left - containerRect.left,
    y: rect.top - containerRect.top,
    width: rect.width,
    height: rect.height,
  };
}

/**
 * 以「布局盒」测量元素边界，同时满足两个硬约束：
 *
 * 1. **不受 transform 影响**：卡片入场动画、悬停放大都会让 `getBoundingClientRect()`
 *    的宽高与位置瞬时变化，直接用来算锚点会让连线抖动；
 * 2. **坐标系与画布完全一致**：画布是 `absolute inset-0`，原点在容器的 padding box
 *    左上角（不含 1px 边框）。`offsetLeft/offsetTop` 沿 `offsetParent` 链累加后，
 *    正是相对容器 padding box 的布局偏移。
 *
 * 早期实现用「rect 中心 − offsetWidth/2」反推左上角，只有在「以中心为原点的纯缩放」
 * 时才成立；一旦存在缩放或容器边框，就会把锚点算到卡片外面，形成肉眼可见的接线缝隙。
 */
export function toStableLocalBounds(el: HTMLElement, container: HTMLElement): Bounds {
  const elRect = el.getBoundingClientRect();
  const containerRect = container.getBoundingClientRect();

  const width = el.offsetWidth || elRect.width;
  const height = el.offsetHeight || elRect.height;

  let borderLeft = 0;
  let borderTop = 0;
  try {
    const cs = window.getComputedStyle(container);
    borderLeft = parseFloat(cs.borderLeftWidth) || 0;
    borderTop = parseFloat(cs.borderTopWidth) || 0;
  } catch {
    // 忽略样式查询异常
  }

  const centerX = (elRect.left + elRect.right) / 2;
  const centerY = (elRect.top + elRect.bottom) / 2;

  const x = centerX - (containerRect.left + borderLeft) - width / 2;
  const y = centerY - (containerRect.top + borderTop) - height / 2;

  return {
    x,
    y,
    width,
    height,
  };
}
