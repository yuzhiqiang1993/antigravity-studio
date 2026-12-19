import type { AppConfig, ModelRouteVariant, Provider, SubagentRoleRule } from '../../../types/ipc';
import type { I18nDictionary } from '../../../i18n';
import { groupOfficialModels } from '../../../domain/model/grouping.ts';
import type { OfficialCatalogModel } from '../../../domain/model/types';

export type SubagentModelMode = 'official_default' | 'inherit' | 'custom';

export const SUBAGENT_ROLE_BUCKETS = ['research', 'coder', 'auditor', 'browser', 'image', 'self'] as const;
export type SubagentRoleBucket = (typeof SUBAGENT_ROLE_BUCKETS)[number];

export function normalizeSubagentMode(raw?: string | null): SubagentModelMode {
  if (raw === 'custom' || raw === 'inherit' || raw === 'official_default') return raw;
  return 'official_default';
}

export function resolveSubagentModelSelection(
  policy: { mode: string; model_id: string | null } | undefined,
  candidates: readonly SubagentModelCandidate[],
) {
  const selectedMode = normalizeSubagentMode(policy?.mode);
  const selectedModelId = policy?.model_id ?? null;
  const isCurrentModelAvailable =
    selectedMode !== 'custom' ||
    !selectedModelId?.trim() ||
    candidates.some((candidate) => candidate.id === selectedModelId);
  const modelForMode = (mode: SubagentModelMode) =>
    mode === 'custom' ? selectedModelId || candidates[0]?.id || null : selectedModelId;
  return { selectedMode, selectedModelId, isCurrentModelAvailable, modelForMode };
}

export function normalizeSubagentRuleMatch(raw: string): string {
  const trimmed = raw.trim();
  if (!trimmed) return '';
  if (trimmed.toLowerCase().startsWith('role:')) {
    return `role:${trimmed.slice(5).trim().toLowerCase()}`;
  }
  if (trimmed.toLowerCase().startsWith('type:')) {
    return `type:${trimmed.slice(5).trim()}`;
  }
  if ((SUBAGENT_ROLE_BUCKETS as readonly string[]).includes(trimmed.toLowerCase())) {
    return `role:${trimmed.toLowerCase()}`;
  }
  return `type:${trimmed}`;
}

function upsertSubagentRoleRule(
  rules: SubagentRoleRule[] | undefined,
  nextRule: SubagentRoleRule,
): SubagentRoleRule[] {
  const normalizedMatch = normalizeSubagentRuleMatch(nextRule.match);
  const current = Array.isArray(rules) ? [...rules] : [];
  const idx = current.findIndex(
    (item) => normalizeSubagentRuleMatch(item.match).toLowerCase() === normalizedMatch.toLowerCase(),
  );
  const sanitized: SubagentRoleRule = {
    ...nextRule,
    id: nextRule.id || normalizedMatch,
    match: normalizedMatch,
    mode: normalizeSubagentMode(nextRule.mode),
    model_id: nextRule.mode === 'custom' ? (nextRule.model_id ?? undefined) : undefined,
  };
  if (idx >= 0) {
    current[idx] = sanitized;
    return current;
  }
  return [...current, sanitized];
}

export function removeSubagentRoleRule(
  rules: SubagentRoleRule[] | undefined,
  match: string,
): SubagentRoleRule[] {
  const normalizedMatch = normalizeSubagentRuleMatch(match).toLowerCase();
  return (rules || []).filter((item) => normalizeSubagentRuleMatch(item.match).toLowerCase() !== normalizedMatch);
}

export function patchSubagentRoleRule(
  rules: SubagentRoleRule[] | undefined,
  match: string,
  patch: Partial<SubagentRoleRule>,
  defaultCandidateId?: string,
): SubagentRoleRule[] {
  const key = normalizeSubagentRuleMatch(match).toLowerCase();
  const existing = (rules || []).find(
    (item) => normalizeSubagentRuleMatch(item.match).toLowerCase() === key,
  );
  const nextMode = normalizeSubagentMode(patch.mode ?? existing?.mode ?? (defaultCandidateId ? 'custom' : 'inherit'));
  const nextModelId =
    nextMode === 'custom'
      ? (patch.model_id ?? existing?.model_id ?? defaultCandidateId)
      : undefined;
  return upsertSubagentRoleRule(rules, {
    id: existing?.id || key,
    match: patch.match ?? existing?.match ?? match,
    label: patch.label ?? existing?.label,
    mode: nextMode,
    model_id: nextModelId,
    enabled: patch.enabled ?? existing?.enabled ?? true,
  });
}

export interface SubagentModelCandidate {
  id: string;
  displayName: string;
  sourceName: string;
  isOfficial: boolean;
}

/**
 * 解析宿主当前可见且已启用的子代理模型候选。
 * 官方模型对齐模型中心分组，自定义模型只取启用供应商下启用绑定的生效变体。
 */
export function resolveHostVisibleSubagentCandidates(
  config: AppConfig,
  officialModels: OfficialCatalogModel[],
  s: I18nDictionary,
): SubagentModelCandidate[] {
  const candidates: SubagentModelCandidate[] = [];
  const disabledOfficialIds = new Set(config.disabled_official_catalog_model_ids || []);

  for (const group of groupOfficialModels(officialModels)) {
    for (const variant of group.variants) {
      if (disabledOfficialIds.has(variant.model.catalogModelId)) continue;
      const name =
        variant.model.displayName.trim() ||
        (variant.label && variant.label !== 'Default' ? `${group.baseName} (${variant.label})` : group.baseName);
      candidates.push({
        id: variant.model.catalogModelId,
        displayName: name,
        sourceName: s.modelsOfficialDefault,
        isOfficial: true,
      });
    }
  }

  const providersById = new Map<string, Provider>(
    (config.providers || []).map((provider) => [provider.id, provider]),
  );
  // 变体按绑定索引，仍以绑定和各绑定内变体的原始顺序展示。
  const variants = new Map<string, ModelRouteVariant[]>();
  for (const variant of config.model_route_variants ?? []) {
    if (variant.kind === 'tiered' || !variant.enabled || !variant.catalog_model_id.trim()) continue;
    const id = variant.binding_id ?? '';
    const group = variants.get(id);
    if (group) group.push(variant);
    else variants.set(id, [variant]);
  }
  for (const binding of config.provider_model_bindings ?? []) {
    if (!binding.enabled) continue;
    const provider = providersById.get(binding.provider_config_id);
    if (!provider || provider.enabled === false) continue;
    for (const variant of variants.get(binding.binding_id) ?? []) {
      candidates.push({
        id: variant.catalog_model_id,
        displayName: variant.display_name.trim() || binding.display_name,
        sourceName: provider.name.trim() || 'Custom',
        isOfficial: false,
      });
    }
  }

  const seen = new Set<string>();
  return candidates.filter((candidate) => {
    if (seen.has(candidate.id)) return false;
    seen.add(candidate.id);
    return true;
  });
}
