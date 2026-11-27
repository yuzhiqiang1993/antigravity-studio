import type { AccountQuotaSnapshot, ModelQuotaInfo } from '../../types';

export type Capability = 'supported' | 'disabled' | 'unknown';
export type NewModelCohort = 'enabled' | 'unopened' | 'partial' | 'unknown';
export type CapabilityFilter = 'all' | 'opus55' | 'hydrogen';
export type SchedulingGroup = 'gemini' | 'claude';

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
  displayName: string;      // 接口返回并去除思考档位后缀的原始名称（如 'Gemini 4 Neon', 'Gemini 4 Argon', 'Gemini 3.8 Flash'）
  family: 'gemini' | 'claude';
  status: 'supported' | 'disabled' | 'notice';
  tagTitle?: string;
  tagDescription?: string;
  sortOrder?: number;
}

function capabilityModelBaseKey(raw?: string | null): string {
  let lower = String(raw || '').trim().toLowerCase().replace(/^models\//, '');
  while (/(?:-(?:low|minimal|medium|mid|high|xhigh|x-high|x_high|max|tiered|thinking|disabled)|@default)$/i.test(lower)) {
    lower = lower.replace(/(?:-(?:low|minimal|medium|mid|high|xhigh|x-high|x_high|max|tiered|thinking|disabled)|@default)$/i, '');
  }
  return lower;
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

/** 判定模型在卡片中所属页签族（'gemini' | 'claude'），完全由接口 family 与配额桶比对决定。 */
function resolveTabFamily(m: ModelQuotaInfo, snapshot: AccountQuotaSnapshot): 'gemini' | 'claude' | null {
  const fam = (m.family || '').toLowerCase();
  const lowerID = String(m.id || '').toLowerCase();
  const lowerName = String(m.displayName || '').toLowerCase();
  if (fam === 'gemini' || lowerID.includes('gemini') || lowerName.includes('gemini') || /\b(?:neon|carbon|hydrogen|argon)\b/i.test(lowerName)) {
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
          /gemini-3\.8\b|orchestrator/i.test(`${lowerID} ${m.displayName || ''}`);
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
      entries.push({
        key,
        displayName: group.displayName,
        family: group.family,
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
        status: 'disabled',
        tagTitle: disabledItem.tagTitle || undefined,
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
  const match = /^(?:models\/)?claude-(opus|sonnet|haiku)-(\d+)(?:[.-](\d+))?(?:-(?:low|minimal|medium|mid|high|xhigh|x-high|x_high|max|tiered|thinking|disabled)|@default)?$/i.exec(lowerID);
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

const ADVANCED_GEMINI_COHORT_ID_RE =
  /^(?:models\/)?(?:gemini-(?:[4-9]|\d{2,})-(?:neon|carbon|hydrogen|argon)|(?:gemini-pro-)?orchestrator-(?:neon|carbon|hydrogen|argon|g1-pro))(?:-(?:low|minimal|medium|mid|high|xhigh|x-high|x_high|max|tiered|thinking|disabled)|@default)?$/i;

const MIN_ADVANCED_OPUS_SCORE = 1550; // Claude Opus 5.5+（排除旧世代 Claude Opus 4.x）

function isAdvancedGeminiCohortModel(model: ModelQuotaInfo): boolean {
  const lowerID = String(model.id || '').trim().toLowerCase();
  if (!lowerID || model.isInternal || isInternalOrSyntheticModel(lowerID) || /^not[-_\s]/i.test(lowerID)) {
    return false;
  }
  if (ADVANCED_GEMINI_COHORT_ID_RE.test(lowerID)) {
    return true;
  }
  const normalizedID = lowerID.replace(/^models\//, '');
  const display = String(model.displayName || '').trim().toLowerCase();
  if (!display || display === normalizedID || /^not[-_\s]/i.test(display) || /\bsonar\b/i.test(display)) {
    return false;
  }
  return /\b(?:neon|carbon|hydrogen|argon)\b/i.test(display);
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
  const highTierModels = (snapshot.models || []).filter((model) => {
    const parsed = scoreClaudeModel(model);
    return parsed !== null && parsed.tier === 'opus' && parsed.score >= MIN_ADVANCED_OPUS_SCORE;
  });
  return resolveModelsCapability(highTierModels);
}

export function accountCapabilities(snapshot?: AccountQuotaSnapshot | null) {
  const advancedGemini = capability(snapshot, isAdvancedGeminiCohortModel);
  const opus55 = highTierClaudeCapability(snapshot);
  const cohort: NewModelCohort = advancedGemini === 'supported' && opus55 === 'supported' ? 'enabled'
    : advancedGemini === 'disabled' && opus55 === 'disabled' ? 'unopened'
    : advancedGemini === 'supported' || opus55 === 'supported' ? 'partial' : 'unknown';
  return { advancedGemini, opus55, cohort };
}
export function matchesCapabilityFilter(snapshot: AccountQuotaSnapshot | undefined, filter: CapabilityFilter): boolean {
  const capabilities = accountCapabilities(snapshot);
  switch (filter) {
    case 'opus55': return capabilities.opus55 === 'supported';
    case 'hydrogen': {
      if (!snapshot) return false;
      const features = extractFeatureCapabilities(snapshot);
      return features.some((f) => /\bhydrogen\b/i.test(`${f.key} ${f.displayName}`) && f.status === 'supported');
    }
    default: return true;
  }
}

/** Runtime records keep their explicit group; all Gemini models share the unified gemini group. */
export function runtimeSchedulingGroup(record: Record<string, unknown>): SchedulingGroup | null {
  const group = String(record.scheduling_group || record.group || '').toLowerCase();
  if (group === 'gemini' || group === 'claude') return group;
  const explicit = String(record.family || record.model_family || '').toLowerCase();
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
  if (id.includes('claude')) return 'claude';
  if (id.includes('gemini')) return 'gemini';
  if (display.includes('claude')) return 'claude';
  if (display.includes('gemini')) return 'gemini';
  return explicit === 'claude' || explicit === 'gemini' ? explicit : null;
}

/** 原样展示接口返回的模型标签与提示文本（tagDescription / tagTitle），不做硬编码翻译或改写。 */
export function formatFeatureCapabilityTooltip(
  feat: Pick<FeatureModelCapability, 'displayName' | 'tagTitle' | 'tagDescription'>,
): string {
  const desc = String(feat.tagDescription || '').trim();
  const title = String(feat.tagTitle || '').trim();
  const detail = desc || title;
  return detail ? `${feat.displayName}: ${detail}` : feat.displayName;
}

/**
 * 在卡片能力区展示时，剥除分区标题已表达的冗余家族前缀，
 * 保留模型核心代号或版本后缀；完整全称仍在悬浮提示中保留。
 */
export function formatCompactFeatureLabel(
  feat: Pick<FeatureModelCapability, 'displayName' | 'family'>,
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

  return label;
}
