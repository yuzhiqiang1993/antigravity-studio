import type { AccountQuotaSnapshot, ModelQuotaInfo, QuotaGroup } from '../../types';
import { capabilityModelBaseKey, isArgonModel, isIndependentArgonGroup, isMisclassifiedSharedGeminiGroup } from './argonQuota.ts';

export { isArgonModel };

export type Capability = 'supported' | 'disabled' | 'unknown';
export type NewModelCohort = 'enabled' | 'unopened' | 'partial' | 'unknown';
export type CapabilityFilter = 'all' | 'argon' | 'opus55' | 'hydrogen';
export type SchedulingGroup = 'gemini' | 'gemini-argon' | 'claude';

export interface ModelCapabilityCandidate extends Pick<ModelQuotaInfo, 'id'> {
  family?: string;
  displayName?: string;
  display_name?: string;
  modelName?: string;
  model_name?: string;
  scheduling_group?: string;
  schedulingGroup?: string;
}

export interface FeatureModelCapability {
  key: string;              // 基于接口展示名归一化的唯一键
  displayName: string;      // 接口返回并去除思考档位后缀的原始名称（如 'Gemini 4 Argon', 'Orchestrator (Argon)', 'Gemini 3.8 Flash'）
  family: 'gemini' | 'claude';
  quotaPool: 'standard' | 'advanced'; // 'standard' 归属上方主配额块，'advanced' 归属下方高级配额块
  status: 'supported' | 'disabled' | 'notice';
  tagTitle?: string;
  tagDescription?: string;
  sortOrder?: number;
}

/** 仅剥离思考档位后缀，保留完整模型名（如 'Orchestrator (Argon)' 保留 '(Argon)'）。 */
function stripModelEffortSuffix(raw: string): string {
  return String(raw || '')
    .replace(/\s*\((?:low|minimal|medium|mid|high|xhigh|tiered|thinking|disabled)\)\s*$/i, '')
    .trim();
}

/** 根据接口 displayName（回退到 ID）生成干净的展示名，不硬编码裁切版本号。 */
function formatAgentDisplayName(m: ModelQuotaInfo): string {
  const cleaned = stripModelEffortSuffix(m.displayName || '');
  if (cleaned) return cleaned;
  return String(m.id || '')
    .replace(/^models\//i, '')
    .replace(/-(?:low|minimal|medium|mid|high|xhigh|tiered|thinking|disabled)$/i, '')
    .trim();
}

/** 判断是否为需要跳过的基础/内部非模型条目（占位符、汇总桶、tiered 别名、tab/chat 内部键）。 */
function isInternalOrSyntheticModel(id: string): boolean {
  const lower = String(id || '').trim().toLowerCase();
  return !lower || /-weekly$|-5h$|-tiered$/i.test(lower) || /^model_placeholder_m\d+$/i.test(lower) || /^(?:chat|tab)_/i.test(lower);
}

/** 动态提取 Gemini 4+ 旗舰代号（仅用于无 agentSortOrder 的旧快照回退，不限制新模型展示）。 */
export function extractGeminiFeatureCode(id: string): string | null {
  const lower = String(id || '').trim().toLowerCase();
  if (isInternalOrSyntheticModel(lower)) {
    return null;
  }
  const match = /^(?:models\/)?gemini-(?:[4-9]|\d{2,})-([a-z0-9]+)/i.exec(lower);
  if (!match) return null;
  const code = match[1].toLowerCase();
  if (code === 'flash' || code === 'pro' || code === 'ultra' || code === 'lite') {
    return null;
  }
  return code;
}

/** 判断模型 quotaInfo 与汇总配额桶是否匹配（余量与重置窗口均由接口字段比对）。 */
function bucketMatchesModel(model: ModelQuotaInfo, bucket: ModelQuotaInfo): boolean {
  const hasModelReset = model.resetTimeEpochSeconds != null;
  const hasBucketReset = bucket.resetTimeEpochSeconds != null;
  if (hasModelReset && hasBucketReset) {
    if (Math.abs((model.resetTimeEpochSeconds ?? 0) - (bucket.resetTimeEpochSeconds ?? 0)) > 120) {
      return false;
    }
  } else if (hasModelReset !== hasBucketReset && model.remainingFraction === 0 && bucket.remainingFraction !== 0) {
    return false;
  }
  return Math.abs((model.remainingFraction ?? 0) - (bucket.remainingFraction ?? 0)) <= 0.005;
}

function resolveGeminiAdvGroups(snapshot: AccountQuotaSnapshot): { stdGroup?: QuotaGroup; advGroups: QuotaGroup[] } {
  const geminiGroups = (snapshot.groups || []).filter(
    (g) => (g.family || '').toLowerCase() === 'gemini' || (g.id || '').toLowerCase().startsWith('gemini')
  );
  const stdGroup = geminiGroups.find(
    (g) => isMisclassifiedSharedGeminiGroup(g) || (!isIndependentArgonGroup(g) && ((g.id || '').toLowerCase() === 'gemini' || !g.id || !(g.id || '').toLowerCase().includes('-')))
  );
  const advGroups = geminiGroups.filter(
    (g) => !isMisclassifiedSharedGeminiGroup(g) && (isIndependentArgonGroup(g) || (g.id && g.id.toLowerCase() !== 'gemini' && (stdGroup == null || g.id !== stdGroup.id)))
  );
  return { stdGroup, advGroups };
}

/**
 * 纯基于接口返回的配额分组（groups）与基准模型（models）比对，
 * 动态判定已开通模型属于常规 Gemini 配额池（'standard'）还是独立高级周配额池（'advanced'）。
 */
function resolveGeminiQuotaPool(
  activeItems: ModelQuotaInfo[],
  snapshot: AccountQuotaSnapshot,
  baselineStdModels: ModelQuotaInfo[],
): 'standard' | 'advanced' {
  const { stdGroup, advGroups } = resolveGeminiAdvGroups(snapshot);

  const stdBuckets = stdGroup?.buckets || [];
  const stdFiveHourBuckets = stdBuckets.filter((b) => b.window === '5h');
  const advBuckets = advGroups.flatMap((g) => g.buckets || []);

  const matchesStd5h = stdFiveHourBuckets.length > 0 && activeItems.some((m) => stdFiveHourBuckets.some((b) => bucketMatchesModel(m, b)));
  const matchesStd = stdBuckets.length > 0 && activeItems.some((m) => stdBuckets.some((b) => bucketMatchesModel(m, b)));
  const matchesAdv = advBuckets.length > 0 && activeItems.some((m) => advBuckets.some((b) => bucketMatchesModel(m, b)));

  if (matchesStd5h && !matchesAdv) return 'standard';
  if (matchesAdv && (!matchesStd || activeItems.some((m) => m.window === 'weekly'))) return 'advanced';
  if (matchesStd && !matchesAdv) return 'standard';

  // 若 groups 未提供完整桶信息，回退至与常规 Gemini 模型对比 quotaInfo
  if (baselineStdModels.length > 0) {
    const matchesBaseline = activeItems.some((m) => baselineStdModels.some((base) => bucketMatchesModel(m, base)));
    if (matchesBaseline && !matchesAdv) return 'standard';
  }

  return advBuckets.length > 0 || activeItems.some((m) => m.window === 'weekly') ? 'advanced' : 'standard';
}

/**
 * 对未开通模型（无 quotaInfo）决定展示归属区：
 * - 当快照明确处于统一 Gemini 共享池（有 groups 且无独立高级组）时，统一归入 'standard'；
 * - 仅在存在独立高级周池或纯模型旧快照下，才将 Argon / Carbon 等归入 'advanced'。
 */
function resolveDisabledGeminiQuotaPool(
  item: ModelQuotaInfo,
  displayName: string,
  snapshot: AccountQuotaSnapshot,
): 'standard' | 'advanced' {
  const hasGroups = (snapshot.groups || []).length > 0;
  if (hasGroups && resolveGeminiAdvGroups(snapshot).advGroups.length === 0) {
    return 'standard';
  }
  const identity = `${item.id || ''} ${displayName}`;
  if (/\bargon\b/i.test(identity)) {
    return 'advanced';
  }
  const desc = String(item.tagDescription || '');
  if (/\bultra\b/i.test(desc) && !/\bpro\b/i.test(desc)) {
    return 'advanced';
  }
  if (/\bcarbon\b/i.test(identity)) {
    return 'advanced';
  }
  return 'standard';
}

/** 判定模型在卡片中所属页签族（'gemini' | 'claude'），完全由接口 family 与配额桶比对决定。 */
function resolveTabFamily(m: ModelQuotaInfo, snapshot: AccountQuotaSnapshot): 'gemini' | 'claude' | null {
  const fam = (m.family || '').toLowerCase();
  const lowerID = String(m.id || '').toLowerCase();
  const lowerName = String(m.displayName || '').toLowerCase();
  if (fam === 'gemini' || lowerID.includes('gemini') || lowerName.includes('gemini') || lowerName.includes('argon')) {
    return 'gemini';
  }
  // 在 Antigravity 配额汇总中，Claude 与 GPT/3P 共享 Claude 池
  if (fam === 'claude' || fam === 'gpt' || fam === '3p' || lowerID.includes('claude') || lowerName.includes('claude')) {
    return 'claude';
  }
  const geminiBuckets = (snapshot.groups || []).filter((g) => (g.family || '').toLowerCase() === 'gemini').flatMap((g) => g.buckets || []);
  if (geminiBuckets.some((b) => bucketMatchesModel(m, b))) return 'gemini';
  const claudeBuckets = (snapshot.groups || []).filter((g) => (g.family || '').toLowerCase() === 'claude').flatMap((g) => g.buckets || []);
  if (claudeBuckets.some((b) => bucketMatchesModel(m, b))) return 'claude';
  return null;
}

/**
 * 从账号快照完全动态提取卡片展示模型列表（零硬编码）：
 * - 优先依据接口 `agentModelSorts`（即 `agentSortOrder != null`）原样展示与排序（自动覆盖 Gemini 3.8、Orchestrator 等任意新模型）；
 * - 若旧缓存快照尚未包含 `agentSortOrder`，平滑回退提取高阶及显式标记模型。
 */
export function extractFeatureCapabilities(snapshot?: AccountQuotaSnapshot | null): FeatureModelCapability[] {
  if (!snapshot || snapshot.isError || snapshot.isForbidden || !snapshot.models || snapshot.models.length === 0) {
    return [];
  }

  const candidateModels = snapshot.models.filter((m) => !isInternalOrSyntheticModel(m.id));
  const hasAgentSorts = candidateModels.some((m) => m.agentSortOrder != null);

  const baselineStdGeminiModels = candidateModels.filter((m) => {
    const fam = (m.family || '').toLowerCase();
    const id = String(m.id || '').toLowerCase();
    return (fam === 'gemini' || id.includes('gemini')) && !m.disabled && !m.tagTitle && extractGeminiFeatureCode(m.id) === null;
  });

  // 按（页签族 + 去除档位后的模型显示名）归并同一模型的 Low/Med/High/XHigh 变体
  const grouped = new Map<string, {
    family: 'gemini' | 'claude';
    displayName: string;
    items: ModelQuotaInfo[];
    minSortOrder: number;
  }>();

  for (const m of candidateModels) {
    if (hasAgentSorts && m.agentSortOrder == null) {
      continue;
    }
    const family = resolveTabFamily(m, snapshot);
    if (!family) continue;

    if (!hasAgentSorts) {
      // 无 agentSortOrder 的旧缓存或单测快照兼容回退
      const lowerID = String(m.id || '').toLowerCase();
      if (family === 'gemini') {
        const isKeep = Boolean(m.tagTitle) || Boolean(m.disabled) || extractGeminiFeatureCode(m.id) !== null ||
          /gemini-3\.8\b|argon|orchestrator/i.test(`${lowerID} ${m.displayName || ''}`);
        if (!isKeep) continue;
      } else {
        const isKeep = Boolean(m.tagTitle) || Boolean(m.disabled) || /claude-(?:opus|sonnet|haiku)-\d+/i.test(lowerID);
        if (!isKeep) continue;
      }
    }

    const displayName = formatAgentDisplayName(m);
    if (!displayName) continue;
    const groupKey = `${family}:${displayName.toLowerCase()}`;
    const sortOrder = m.agentSortOrder ?? Number.MAX_SAFE_INTEGER;
    const existing = grouped.get(groupKey);
    if (existing) {
      existing.items.push(m);
      if (sortOrder < existing.minSortOrder) existing.minSortOrder = sortOrder;
    } else {
      grouped.set(groupKey, { family, displayName, items: [m], minSortOrder: sortOrder });
    }
  }

  const entries: FeatureModelCapability[] = [];
  for (const group of grouped.values()) {
    const activeItems = group.items.filter((m) => !m.disabled && !/-disabled$/i.test(m.id));
    const disabledItem = group.items.find((m) => m.disabled || /-disabled$/i.test(m.id));
    const sample = activeItems[0] || disabledItem || group.items[0];
    const key = group.displayName.toLowerCase().replace(/[^a-z0-9]+/g, '-').replace(/^-|-$/g, '') || sample.id;

    if (activeItems.length > 0) {
      const noticeItem = activeItems.find((m) => isNoticeTagTitle(m.tagTitle));
      const status: FeatureModelCapability['status'] = noticeItem ? 'notice' : 'supported';
      const quotaPool: 'standard' | 'advanced' = group.family === 'gemini'
        ? resolveGeminiQuotaPool(activeItems, snapshot, baselineStdGeminiModels)
        : 'standard';
      entries.push({
        key,
        displayName: group.displayName,
        family: group.family,
        quotaPool,
        status,
        tagTitle: (noticeItem || sample).tagTitle || undefined,
        tagDescription: (noticeItem || sample).tagDescription || undefined,
        sortOrder: group.minSortOrder,
      });
    } else if (disabledItem) {
      entries.push({
        key,
        displayName: group.displayName,
        family: group.family,
        quotaPool: group.family === 'gemini'
          ? resolveDisabledGeminiQuotaPool(disabledItem, group.displayName, snapshot)
          : 'standard',
        status: 'disabled',
        tagTitle: disabledItem.tagTitle || 'Unavailable',
        tagDescription: disabledItem.tagDescription || undefined,
        sortOrder: group.minSortOrder,
      });
    }
  }

  if (hasAgentSorts) {
    entries.sort((a, b) => (a.sortOrder ?? Number.MAX_SAFE_INTEGER) - (b.sortOrder ?? Number.MAX_SAFE_INTEGER) || a.displayName.localeCompare(b.displayName));
  } else {
    const statusRank = (s: FeatureModelCapability['status']) => (s === 'supported' ? 0 : s === 'notice' ? 1 : 2);
    entries.sort((a, b) => statusRank(a.status) - statusRank(b.status) || a.displayName.localeCompare(b.displayName));
  }

  return entries;
}

/**
 * 通用 Claude 家族 + 版本号算分（零具体型号版本正则）。
 * 家族权重：opus (1000) > sonnet (300) > haiku (100)；版本权重：major * 100 + minor * 10。
 */
export function scoreClaudeModel(model: Pick<ModelQuotaInfo, 'id'>): { tier: string; major: number; minor: number; score: number } | null {
  const lowerID = String(model.id || '').trim().toLowerCase();
  if (!lowerID || /-weekly$|-5h$/i.test(lowerID) || /^model_placeholder_m\d+$/i.test(lowerID)) {
    return null;
  }
  const match = /^(?:models\/)?claude-(opus|sonnet|haiku)-(\d+)(?:[.-](\d+))?(?:-(?:low|minimal|medium|mid|high|xhigh|x-high|x_high|max|tiered|thinking|disabled))?$/i.exec(lowerID);
  if (!match) return null;
  const tier = match[1].toLowerCase();
  const major = Number(match[2]) || 0;
  const minor = Number(match[3] || 0) || 0;
  if (major <= 0 || major >= 20 || minor >= 20) return null;
  const tierScore = tier === 'opus' ? 1000 : tier === 'sonnet' ? 300 : 100;
  return { tier, major, minor, score: tierScore + major * 100 + minor * 10 };
}

function isNoticeTagTitle(raw?: string | null): boolean {
  return /^(?:notice|leaving\s+soon|deprecated|retiring\s+soon)$/i.test(String(raw || '').trim());
}

function isAdvancedGeminiCohortModel(model: ModelQuotaInfo): boolean {
  if (isArgonModel(model)) return true;
  const lowerID = String(model.id || '').trim().toLowerCase();
  if (!lowerID || model.isInternal || isInternalOrSyntheticModel(lowerID) || /^not[-_\s]/i.test(lowerID)) {
    return false;
  }
  const code = extractGeminiFeatureCode(lowerID);
  if (code === 'neon' || code === 'carbon' || code === 'hydrogen' || code === 'argon') {
    return true;
  }
  if (/^(?:models\/)?(?:gemini|[\w.-]+)-[\w.-]*\b(?:neon|carbon|hydrogen|argon)\b(?:-(?:low|minimal|medium|mid|high|xhigh|x-high|x_high|max|tiered|thinking|disabled))?$/i.test(lowerID)) {
    return true;
  }
  const display = String(model.displayName || '').trim().toLowerCase();
  return display !== '' && !/^not[-_\s]/i.test(display) && /\b(?:neon|carbon|hydrogen|argon)\b/i.test(display);
}

function resolveModelsCapability(models: ModelQuotaInfo[]): Capability {
  if (models.length === 0) return 'unknown';
  const disabledBases = new Set(
    models
      .filter((model) => model.disabled && /-disabled$/i.test(model.id))
      .map((model) => capabilityModelBaseKey(model.id)),
  );
  // The model response is permission evidence, not a quota/admission check.
  if (models.some((model) => !model.disabled && !disabledBases.has(capabilityModelBaseKey(model.id)))) {
    return 'supported';
  }
  return 'disabled';
}

function capability(snapshot: AccountQuotaSnapshot | null | undefined, matches: (model: ModelQuotaInfo) => boolean): Capability {
  if (!snapshot || snapshot.isError || snapshot.isForbidden) return 'unknown';
  return resolveModelsCapability((snapshot.models || []).filter(matches));
}

function highTierClaudeCapability(snapshot: AccountQuotaSnapshot | null | undefined): Capability {
  if (!snapshot || snapshot.isError || snapshot.isForbidden) return 'unknown';
  const scored = (snapshot.models || [])
    .map((model) => ({ model, parsed: scoreClaudeModel(model) }))
    .filter((item): item is { model: ModelQuotaInfo; parsed: NonNullable<ReturnType<typeof scoreClaudeModel>> } =>
      item.parsed !== null && item.parsed.tier === 'opus' && item.parsed.score >= 1000
    );
  if (scored.length === 0) return 'unknown';
  const maxScore = Math.max(...scored.map((item) => item.parsed.score));
  return resolveModelsCapability(scored.filter((item) => item.parsed.score === maxScore).map((item) => item.model));
}

export function accountCapabilities(snapshot?: AccountQuotaSnapshot | null) {
  const argon = capability(snapshot, isArgonModel);
  const advancedGemini = capability(snapshot, isAdvancedGeminiCohortModel);
  const opus55 = highTierClaudeCapability(snapshot);
  const cohort: NewModelCohort = advancedGemini === 'supported' && opus55 === 'supported' ? 'enabled'
    : advancedGemini === 'disabled' && opus55 === 'disabled' ? 'unopened'
    : advancedGemini === 'supported' || opus55 === 'supported' ? 'partial' : 'unknown';
  return { argon, opus55, cohort };
}
export function matchesCapabilityFilter(snapshot: AccountQuotaSnapshot | undefined, filter: CapabilityFilter): boolean {
  const capabilities = accountCapabilities(snapshot);
  switch (filter) {
    case 'argon': return capabilities.argon === 'supported';
    case 'opus55': return capabilities.opus55 === 'supported';
    case 'hydrogen': {
      if (!snapshot) return false;
      const features = extractFeatureCapabilities(snapshot);
      return features.some((f) => /\bhydrogen\b/i.test(`${f.key} ${f.displayName}`) && f.status === 'supported');
    }
    default: return true;
  }
}

/** Runtime records keep their explicit group; a Gemini family alone never proves Argon. */
export function runtimeSchedulingGroup(record: Record<string, unknown>): SchedulingGroup | null {
  const group = String(record.scheduling_group || record.group || '').toLowerCase();
  if (group === 'gemini-argon' || group === 'gemini' || group === 'claude') return group;
  const explicit = String(record.family || record.model_family || '').toLowerCase();
  if (explicit === 'gemini-argon') return 'gemini-argon';
  const id = String(
    record.canonical_model_id ||
    record.canonicalModelId ||
    record.runtime_model_id ||
    record.model_id ||
    record.modelId ||
    record.requested_model_id ||
    record.model_name ||
    record.modelName ||
    ''
  ).toLowerCase();
  const display = String(record.display_name || record.displayName || '').toLowerCase();
  if (/argon/.test(id) || /\bargon\b/.test(display) || id.replace(/^models\//, '') === 'gemini-pro-orchestrator-g1-pro') {
    return 'gemini-argon';
  }
  if (id.includes('claude')) return 'claude';
  if (id.includes('gemini')) return 'gemini';
  if (display.includes('claude')) return 'claude';
  if (display.includes('gemini')) return 'gemini';
  return explicit === 'claude' || explicit === 'gemini' ? explicit : null;
}

const MONTH_NAME_TO_NUMBER: Record<string, number> = {
  jan: 1, january: 1,
  feb: 2, february: 2,
  mar: 3, march: 3,
  apr: 4, april: 4,
  may: 5,
  jun: 6, june: 6,
  jul: 7, july: 7,
  aug: 8, august: 8,
  sep: 9, sept: 9, september: 9,
  oct: 10, october: 10,
  nov: 11, november: 11,
  dec: 12, december: 12,
};

function formatLocalizedDate(raw: string): string | null {
  const isoMatch = /\b(\d{4})-(\d{1,2})-(\d{1,2})\b/.exec(raw);
  if (isoMatch) {
    return `${isoMatch[1]}-${isoMatch[2].padStart(2, '0')}-${isoMatch[3].padStart(2, '0')}`;
  }
  const slashMatch = /\b(\d{1,2})\/(\d{1,2})(?:\/(\d{2,4}))?\b/.exec(raw);
  if (slashMatch) {
    const year = slashMatch[3] ? `${slashMatch[3].length === 2 ? '20' : ''}${slashMatch[3]} 年 ` : '';
    return `${year}${Number(slashMatch[1])} 月 ${Number(slashMatch[2])} 日`;
  }
  const textMatch = /\b(Jan(?:uary)?|Feb(?:ruary)?|Mar(?:ch)?|Apr(?:il)?|May|Jun(?:e)?|Jul(?:y)?|Aug(?:ust)?|Sep(?:t(?:ember)?)?|Oct(?:ober)?|Nov(?:ember)?|Dec(?:ember)?)\s+(\d{1,2})(?:,\s*(\d{4}))?\b/i.exec(raw);
  if (textMatch) {
    const month = MONTH_NAME_TO_NUMBER[textMatch[1].toLowerCase()];
    if (month) {
      const year = textMatch[3] ? `${textMatch[3]} 年 ` : '';
      return `${year}${month} 月 ${Number(textMatch[2])} 日`;
    }
  }
  return null;
}

function extractSuccessorModel(desc: string): string | undefined {
  const match = /(?:use|switch\s+to|upgrade\s+to|migrate\s+to|replaced\s+by|try)\s+([A-Za-z0-9][A-Za-z0-9\s._()-]{1,60})/i.exec(desc);
  if (!match?.[1]) return undefined;
  const beforePunct = match[1].split(/\.(?!\d)|[,;!?]/)[0] || '';
  const beforePrep = beforePunct.split(/\s+(?:for|with|on|in|to|at|instead|before|after)\b/)[0] || '';
  const cleaned = beforePrep.replace(/[.!?\s]+$/, '').trim();
  return cleaned.length >= 2 ? cleaned : undefined;
}

function localizeFeatureDescription(feat: FeatureModelCapability, language: 'zh-CN' | 'en-US'): string {
  const desc = (feat.tagDescription || '').trim();
  const title = (feat.tagTitle || '').trim();

  if (language === 'en-US') {
    if (feat.status === 'supported') return desc || 'Available';
    if (feat.status === 'notice') return desc || title || 'Retiring soon';
    return desc || title || 'Unavailable';
  }

  if (/[\u4e00-\u9fff]/.test(desc)) return desc;

  const combined = `${title} ${desc}`.trim();
  if (feat.status === 'notice' || /\b(?:leaving\s+soon|retiring\s+soon|deprecat|retire|sunset|discontinu|remov|shutdown|no\s+longer)\b/i.test(combined)) {
    const dateLabel = formatLocalizedDate(desc);
    const successor = extractSuccessorModel(desc);
    const parts = ['即将停供'];
    if (dateLabel) parts.push(`预计 ${dateLabel}${dateLabel.endsWith('日') ? '' : ' '}下线`);
    if (successor) parts.push(`建议改用 ${successor}`);
    return parts.length > 1 ? `${parts[0]}（${parts.slice(1).join('，')}）` : parts[0];
  }

  const hasUltra = /\bultra\b/i.test(desc);
  const hasPro = /\bpro\b/i.test(desc);
  const hasEnterprise = /\benterprise\b/i.test(desc);
  if (desc && (hasUltra || hasPro || hasEnterprise) && /(?:available\s+to|subscribers|tier|plan|only)/i.test(desc)) {
    if (hasPro && hasUltra) return '当前仅向付费 Pro 和 Ultra 订阅用户开放';
    if (hasUltra) return '当前仅向 Ultra 订阅用户开放';
    if (hasPro) return '当前仅向付费 Pro 订阅用户开放';
    if (hasEnterprise) return '当前仅向 Enterprise 订阅用户开放';
  }

  if (/\b(?:region|country|location|eligible|ineligible)\b/i.test(desc)) {
    return '当前账号所在地区或资格暂不支持';
  }
  if (/\b(?:waitlist|early access|invite)\b/i.test(combined)) {
    return '当前处于受邀或候补测试阶段，暂未开通';
  }

  if (feat.status === 'supported') {
    if (/^new$/i.test(title)) return '新上线 · 当前可用';
    if (/^(?:preview|beta|experimental)$/i.test(title)) return '预览版 · 当前可用';
    return '当前可用';
  }
  if (/[\u4e00-\u9fff]/.test(title)) return title;
  return '暂未开通';
}

/** 格式化模型特性微徽标的悬浮提示，中英文下均避免界面语言混杂。 */
export function formatFeatureCapabilityTooltip(
  feat: FeatureModelCapability,
  language: 'zh-CN' | 'en-US' = 'zh-CN',
): string {
  const detail = localizeFeatureDescription(feat, language);
  return language === 'en-US' ? `${feat.displayName}: ${detail}` : `${feat.displayName}：${detail}`;
}

/**
 * 在卡片能力区展示时，剥除分区标题已表达的冗余家族/池前缀与括号标识，
 * 保留模型核心代号或版本后缀；完整全称仍在悬浮提示中保留。
 */
export function formatCompactFeatureLabel(
  feat: Pick<FeatureModelCapability, 'displayName' | 'family' | 'quotaPool'>,
  siblingFeatures?: ReadonlyArray<Pick<FeatureModelCapability, 'displayName'>>,
): string {
  let label = String(feat.displayName || '').trim();
  if (!label) return '';

  if (feat.family === 'gemini') {
    const namedSeries = /^Gemini\s+\d+(?:\.\d+)?\s+(?!(?:Pro|Flash|Ultra|Lite)\b)([A-Za-z].*)$/i.exec(label);
    if (namedSeries) {
      label = namedSeries[1].trim();
    } else {
      const versioned = /^Gemini\s+(.+)$/i.exec(label);
      if (versioned && versioned[1].trim()) {
        label = versioned[1].trim();
      }
    }
  } else if (feat.family === 'claude') {
    const claudeModel = /^Claude\s+(.+)$/i.exec(label);
    if (claudeModel && claudeModel[1].trim()) {
      label = claudeModel[1].trim();
    }
  }

  if (feat.quotaPool === 'advanced') {
    const roleMatch = /^(Orchestrator|Worker)\s*\(/i.exec(label);
    const hasMultipleSameRole = Boolean(
      roleMatch &&
      siblingFeatures &&
      siblingFeatures.filter((item) =>
        new RegExp(`^${roleMatch[1]}\\b`, 'i').test(String(item.displayName || '').trim()),
      ).length > 1,
    );
    if (!hasMultipleSameRole) {
      const withoutArgonTag = label.replace(/\s*\(Argon\)\s*$/i, '').trim();
      if (withoutArgonTag) {
        label = withoutArgonTag;
      }
    }
  }

  return label;
}
