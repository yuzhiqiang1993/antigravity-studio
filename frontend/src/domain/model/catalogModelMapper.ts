import type { OfficialCatalogModel as IpcCatalogModel } from '../../types/ipc';
import type { OfficialCatalogModel } from './types';

type CatalogModelInput = Partial<IpcCatalogModel & OfficialCatalogModel> &
  (Pick<IpcCatalogModel, 'catalog_model_id'> | Pick<OfficialCatalogModel, 'catalogModelId'>);

/** 将后端 snake_case 官方模型映射成前端分组与设置页共用结构。 */
export function toFrontendOfficialModel(m: CatalogModelInput): OfficialCatalogModel {
  return {
    catalogModelId: m.catalog_model_id || m.catalogModelId || '',
    runtimeModelId: m.runtime_model_id || m.runtimeModelId || null,
    providerModelId: m.provider_model_id || m.providerModelId || null,
    canonicalModelId: m.canonical_model_id || m.canonicalModelId || null,
    displayName: m.display_name || m.displayName || m.catalog_model_id || '',
    providerVendor: m.provider_vendor || m.providerVendor || null,
    catalogApiProvider: m.catalog_api_provider || m.catalogApiProvider || null,
    contextWindow: m.context_window ?? m.contextWindow ?? null,
    maxTokens: m.max_tokens ?? m.maxTokens ?? null,
    inputTokenLimit: m.input_token_limit ?? m.inputTokenLimit ?? null,
    outputTokenLimit: m.output_token_limit ?? m.outputTokenLimit ?? null,
    supportsVision: Boolean(m.supports_vision ?? m.supportsVision),
    supportsTools: Boolean(m.supports_tools ?? m.supportsTools),
    supportsReasoning: Boolean(m.supports_reasoning ?? m.supportsReasoning),
    isRecommended: Boolean(m.is_recommended ?? m.isRecommended),
    isDeprecated: Boolean(m.is_deprecated ?? m.isDeprecated),
    replacementCatalogId: m.replacement_catalog_model_id || m.replacementCatalogId || null,
    agentSortOrder: m.agent_sort_order ?? m.agentSortOrder ?? null,
    roles: m.roles || [],
    tierGroupIds: m.tier_group_ids || m.tierGroupIds || [],
    compressionPolicy: m.compression_policy ?? m.compressionPolicy ?? null,
  };
}
