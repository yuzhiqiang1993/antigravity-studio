import type { AppConfig, ModelRouteVariant, Provider, ProviderModelBinding } from '../../types/ipc';
import type { I18nDictionary } from '../../i18n';
import { groupOfficialModels } from '../../domain/model/grouping.ts';
import type { OfficialCatalogModel } from '../../domain/model/types';

export type SubagentModelMode = 'official_default' | 'inherit' | 'custom';

/** Antigravity 客户端读取的三个子代理档位键。 */
export const SUBAGENT_TIER_KEYS = ['flash', 'pro', 'flashLite'] as const;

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
  const enabledBindings = (config.provider_model_bindings || []).filter((binding) => binding.enabled);
  const enabledVariants = (config.model_route_variants || []).filter(
    (variant: ModelRouteVariant) =>
      variant.kind !== 'tiered' && variant.enabled && variant.catalog_model_id.trim() !== '',
  );

  for (const binding of enabledBindings as ProviderModelBinding[]) {
    const provider = providersById.get(binding.provider_config_id);
    if (!provider || provider.enabled === false) continue;
    for (const variant of enabledVariants) {
      if ((variant.binding_id ?? '') !== binding.binding_id) continue;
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

/**
 * 从实时官方目录解析官方档位当前指向的模型名。
 * 同一档位命中多个模型时只取第一个，避免展示过长。
 */
export function resolveOfficialTierModelNames(officialModels: OfficialCatalogModel[]): string[] {
  if (officialModels.length === 0) return [];
  const names = SUBAGENT_TIER_KEYS.map((tier) => {
    const model = officialModels.find((item) =>
      item.tierGroupIds.some((group) => group.toLowerCase() === tier.toLowerCase()),
    );
    return model ? model.displayName.trim() || model.catalogModelId : null;
  }).filter((name): name is string => name !== null);
  return Array.from(new Set(names));
}
