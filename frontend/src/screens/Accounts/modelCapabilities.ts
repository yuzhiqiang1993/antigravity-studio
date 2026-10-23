import type { AccountQuotaSnapshot, ModelQuotaInfo } from '../../types';

export type Capability = 'supported' | 'disabled' | 'unknown';
export type NewModelCohort = 'enabled' | 'unopened' | 'partial' | 'unknown';
export type CapabilityFilter = 'all' | 'argon' | 'opus55';
export type SchedulingGroup = 'gemini' | 'gemini-argon' | 'claude';

// This cohort is deliberately fixed, not “the latest” model or a subscription tier.
export function isArgonModel(model: Pick<ModelQuotaInfo, 'id'>): boolean {
  return /^gemini-4-argon(?:-(?:low|medium|high|disabled))?$/i.test(model.id);
}
export function isOpus55Model(model: Pick<ModelQuotaInfo, 'id'>): boolean {
  return /^claude-opus-5[.-]5(?:-(?:low|medium|high|thinking|disabled))?$/i.test(model.id);
}

function capability(snapshot: AccountQuotaSnapshot | null | undefined, matches: (model: ModelQuotaInfo) => boolean): Capability {
  if (!snapshot || snapshot.isError || snapshot.isForbidden) return 'unknown';
  const models = (snapshot.models || []).filter(matches);
  if (models.some((model) => model.disabled && /-disabled$/i.test(model.id))) return 'disabled';
  // The model response is permission evidence, not a quota/admission check.
  if (models.some((model) => !model.disabled)) return 'supported';
  return models.length > 0 ? 'disabled' : 'unknown';
}
export function accountCapabilities(snapshot?: AccountQuotaSnapshot | null) {
  const argon = capability(snapshot, isArgonModel);
  const opus55 = capability(snapshot, isOpus55Model);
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
  const id = String(record.runtime_model_id || record.model_id || record.modelId || record.requested_model_id || record.model_name || record.modelName || '').toLowerCase();
  if (/argon|^model_placeholder_m41[789]$/.test(id)) return 'gemini-argon';
  if (id.includes('claude')) return 'claude';
  if (id.includes('gemini')) return 'gemini';
  return explicit === 'claude' || explicit === 'gemini' ? explicit : null;
}
