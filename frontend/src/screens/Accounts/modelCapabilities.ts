import type { AccountQuotaSnapshot, ModelQuotaInfo } from '../../types';

export type Capability = 'supported' | 'disabled' | 'unknown';
export type NewModelCohort = 'enabled' | 'unopened' | 'partial' | 'unknown';
export type CapabilityFilter = 'all' | 'argon' | 'opus55';
export type SchedulingGroup = 'gemini' | 'gemini-argon' | 'claude';

export interface ModelCapabilityCandidate extends Pick<ModelQuotaInfo, 'id'> {
  family?: string;
  displayName?: string;
  scheduling_group?: string;
  schedulingGroup?: string;
}

/** 根据后端调度组、家族标记或规范模型名通用 argon 字根识别 Argon 模型（零版本号/占位符硬编码）。 */
export function isArgonModel(model: ModelCapabilityCandidate): boolean {
  const lowerID = String(model.id || '').trim().toLowerCase();
  if (!lowerID || /-weekly$|-5h$/i.test(lowerID) || /^model_placeholder_m\d+$/i.test(lowerID)) {
    return false;
  }
  const group = String(model.scheduling_group || model.schedulingGroup || '').toLowerCase();
  const family = String(model.family || '').toLowerCase();
  if (group === 'gemini-argon' || family === 'gemini-argon') {
    return true;
  }
  return /^(?:models\/)?gemini-[\w.-]*\bargon\b(?:-(?:low|minimal|medium|mid|high|tiered|thinking|disabled))?$/i.test(lowerID);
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
  const match = /^(?:models\/)?claude-(opus|sonnet|haiku)-(\d+)(?:[.-](\d+))?(?:-(?:low|minimal|medium|mid|high|tiered|thinking|disabled))?$/i.exec(lowerID);
  if (!match) return null;
  const tier = match[1].toLowerCase();
  const major = Number(match[2]) || 0;
  const minor = Number(match[3] || 0) || 0;
  if (major <= 0 || major >= 20 || minor >= 20) return null;
  const tierScore = tier === 'opus' ? 1000 : tier === 'sonnet' ? 300 : 100;
  return { tier, major, minor, score: tierScore + major * 100 + minor * 10 };
}

/** 识别高阶 Claude 旗舰模型（通用 Opus 家族算分 >= 1000，不硬编码具体版本号）。 */
export function isHighTierClaudeModel(model: Pick<ModelQuotaInfo, 'id'>): boolean {
  const parsed = scoreClaudeModel(model);
  return parsed !== null && parsed.tier === 'opus' && parsed.score >= 1000;
}

/** 兼容既有导出名；等价于通用高阶 Claude 模型判定。 */
export const isOpus55Model = isHighTierClaudeModel;

function resolveModelsCapability(models: ModelQuotaInfo[]): Capability {
  if (models.some((model) => model.disabled && /-disabled$/i.test(model.id))) return 'disabled';
  // The model response is permission evidence, not a quota/admission check.
  if (models.some((model) => !model.disabled)) return 'supported';
  return models.length > 0 ? 'disabled' : 'unknown';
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
  const opus55 = highTierClaudeCapability(snapshot);
  const cohort: NewModelCohort = argon === 'supported' && opus55 === 'supported' ? 'enabled'
    : argon === 'disabled' && opus55 === 'disabled' ? 'unopened'
    : argon === 'supported' || opus55 === 'supported' ? 'partial' : 'unknown';
  return { argon, opus55, cohort };
}
export function matchesCapabilityFilter(snapshot: AccountQuotaSnapshot | undefined, filter: CapabilityFilter): boolean {
  const capabilities = accountCapabilities(snapshot);
  switch (filter) {
    case 'argon': return capabilities.argon === 'supported';
    case 'opus55': return capabilities.opus55 === 'supported';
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
  if (/argon/.test(id)) return 'gemini-argon';
  if (id.includes('claude')) return 'claude';
  if (id.includes('gemini')) return 'gemini';
  return explicit === 'claude' || explicit === 'gemini' ? explicit : null;
}
