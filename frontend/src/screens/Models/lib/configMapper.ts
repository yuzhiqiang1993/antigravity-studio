import { createBindingId } from '../../../domain/model/providerUtils';
import { normalizeLimitSource } from '../../../domain/model/policyUtils';
import {
  customMapping,
  encodeReasoningLevels,
  parseReasoningLevels,
  REASONING_LEVEL_ORDER,
  resolveMapping,
} from './reasoningSupport';
import {
  compatibleRoles,
  draftInputs,
  normalizedModalities,
} from './discoveredCatalogMerge';
import type {
  CatalogModelConfig,
  ProviderModelBinding,
  ProviderProtocol,
  ReasoningConfigDraft,
  ReasoningLevel,
  TokenLimitSourceId,
} from '../../../domain/model/types';
import type { ReasoningCapability } from '../../../types/ipc';

export {
  type DiscoveredModelInfo,
  buildDiscoveredReasoningDraft,
  createManualCatalogModel,
  mergeDiscoveredCatalogModels,
  mergeDiscoveredTokenLimit,
  vendorLabelOf,
} from './discoveredCatalogMerge';

/**
 * Provider 模型目录与配置项的双向转换映射器。
 */

/** 从绑定推导草稿。 */
export function draftFromCapabilities(model: ProviderModelBinding): ReasoningConfigDraft {
  const reasoning = model.capabilities?.reasoning ?? {};
  const mappings = parseReasoningLevels(reasoning.levels);
  const levels = (Object.keys(mappings) as ReasoningLevel[])
    .filter((level) => level !== 'OFF' && level !== 'AUTO')
    .sort((a, b) => REASONING_LEVEL_ORDER.indexOf(a) - REASONING_LEVEL_ORDER.indexOf(b));

  const autoMapping = mappings.AUTO;
  const customValue =
    autoMapping?.value !== undefined && autoMapping.value !== null
      ? String(autoMapping.value)
      : null;

  const inferredSupport =
    (reasoning.thinking_budget !== undefined && reasoning.thinking_budget !== null) ||
    (reasoning.min_thinking_budget !== undefined && reasoning.min_thinking_budget !== null) ||
    levels.length > 0 ||
    customValue !== null;

  return {
    enabled: reasoning.supported ?? inferredSupport,
    levels,
    customValue,
    thinkingBudget: reasoning.thinking_budget ?? null,
    minThinkingBudget: reasoning.min_thinking_budget ?? null,
    mappings,
    configuredSupported: reasoning.supported ?? null,
    type: reasoning.type ?? null,
  };
}

/** 绑定 → 编辑器配置项。 */
export function toCatalogModelConfig(model: ProviderModelBinding): CatalogModelConfig {
  const inputModalities = normalizedModalities(model.capabilities?.input_modalities);
  const roles = model.capabilities?.roles ?? [];
  const isImageGeneration = roles.includes('image_generation') && !roles.includes('agent');

  const contextWindow = model.token_limits?.context_window ?? null;
  const inputTokenLimit = model.token_limits?.input_token_limit ?? null;
  const inputLimit = contextWindow ?? inputTokenLimit;
  const inputLimitSource: TokenLimitSourceId = contextWindow !== null
    ? normalizeLimitSource(model.token_limits?.context_window_source)
    : inputTokenLimit !== null
      ? normalizeLimitSource(model.token_limits?.input_token_limit_source)
      : 'unknown';

  const reasoningDraft = draftFromCapabilities(model);

  return {
    id: model.provider_model_id,
    name: model.display_name?.trim() ? model.display_name : model.provider_model_id,
    vendor: model.provider_vendor ?? null,
    inputTokenLimit: inputLimit,
    inputTokenLimitSource: inputLimitSource,
    outputTokenLimit: model.token_limits?.output_token_limit ?? null,
    outputTokenLimitSource: normalizeLimitSource(model.token_limits?.output_token_limit_source),
    isVision: inputModalities.includes('image'),
    visionLocked: inputModalities.length === 1 && inputModalities[0] === 'image',
    inputModalities,
    outputModalities: normalizedModalities(model.capabilities?.output_modalities),
    inputMimeTypes: model.capabilities?.input_mime_types ?? [],
    roles,
    isImageGeneration,
    compressionPolicy: model.compression_policy ?? null,
    reasoningMappings: reasoningDraft.mappings,
    isReasoning: reasoningDraft.enabled,
    reasoningDraft,
    isTools: model.capabilities?.tools ?? false,
    isUnavailable: false,
  };
}

/** 依据已有绑定生成手工配置列表。 */
export function createManualCatalogConfigs(initialModels: ProviderModelBinding[]): CatalogModelConfig[] {
  const seen = new Set<string>();
  const result: CatalogModelConfig[] = [];
  initialModels.forEach((model) => {
    if (seen.has(model.provider_model_id)) return;
    seen.add(model.provider_model_id);
    result.push(toCatalogModelConfig(model));
  });
  return result;
}

/** 草稿 → 后端 capabilities.reasoning。 */
export function draftToReasoningCapability(
  draft: ReasoningConfigDraft,
  protocol: ProviderProtocol,
  outputTokenLimit: number | null,
): ReasoningCapability {
  if (!draft.enabled) {
    const hasExplicitConfiguration =
      draft.levels.length > 0 ||
      draft.customValue !== null && draft.customValue !== undefined ||
      draft.thinkingBudget !== null && draft.thinkingBudget !== undefined ||
      draft.minThinkingBudget !== null && draft.minThinkingBudget !== undefined ||
      draft.configuredSupported !== null && draft.configuredSupported !== undefined;
    return {
      supported: hasExplicitConfiguration ? false : undefined,
      type: draft.type ?? undefined,
    };
  }

  const effectiveMappings: Partial<Record<ReasoningLevel, { kind: string; value?: unknown }>> = {};
  (Object.keys(draft.mappings) as ReasoningLevel[]).forEach((level) => {
    if (level === 'OFF' || draft.levels.includes(level)) {
      const mapping = draft.mappings[level];
      if (mapping) effectiveMappings[level] = mapping;
    }
  });

  draft.levels.forEach((level) => {
    const resolved = resolveMapping(protocol, level, effectiveMappings, outputTokenLimit);
    if (resolved) effectiveMappings[level] = resolved;
  });

  const autoMapping = draft.mappings.AUTO;
  if (draft.customValue !== null && draft.customValue !== undefined && draft.customValue.trim() !== '') {
    const custom = customMapping(protocol, draft.customValue.trim(), outputTokenLimit);
    if (custom) effectiveMappings.AUTO = custom;
  } else if (autoMapping) {
    effectiveMappings.AUTO = autoMapping;
  }

  const encoded = encodeReasoningLevels(effectiveMappings);

  return {
    supported: true,
    thinking_budget: protocol === 'gemini_generate_content' ? draft.thinkingBudget ?? undefined : undefined,
    min_thinking_budget: protocol === 'gemini_generate_content' ? draft.minThinkingBudget ?? undefined : undefined,
    levels: Object.keys(encoded).length > 0 ? encoded : undefined,
    type: draft.type ?? undefined,
  };
}

/** 输入 MIME 与模态对齐。 */
export function normalizeAlignedInputMimeTypes(
  declaredMimeTypes: string[],
  inputModalities: string[],
): string[] {
  const sanitized = Array.from(
    new Set(
      declaredMimeTypes
        .map((mime) => mime.trim().toLowerCase())
        .filter((mime) => mime !== '' && mime.includes('/') && !mime.startsWith('text/')),
    ),
  );

  const aligned = new Set(
    sanitized.filter((mime) => {
      if (mime.startsWith('image/')) return inputModalities.includes('image');
      if (mime.startsWith('audio/') || mime.startsWith('video/audio/')) return inputModalities.includes('audio');
      if (mime.startsWith('video/')) return inputModalities.includes('video');
      return inputModalities.includes('document');
    }),
  );

  const hasImage = Array.from(aligned).some((mime) => mime.startsWith('image/'));
  if (inputModalities.includes('image') && !hasImage) {
    ['image/png', 'image/jpeg', 'image/webp'].forEach((mime) => aligned.add(mime));
  }
  const hasAudio = Array.from(aligned).some(
    (mime) => mime.startsWith('audio/') || mime.startsWith('video/audio/'),
  );
  if (inputModalities.includes('audio') && !hasAudio) aligned.add('audio/wav');
  const hasVideo = Array.from(aligned).some((mime) => mime.startsWith('video/'));
  if (inputModalities.includes('video') && !hasVideo) {
    ['video/mp4', 'video/webm'].forEach((mime) => aligned.add(mime));
  }
  const hasDocument = Array.from(aligned).some(
    (mime) => !mime.startsWith('image/') && !mime.startsWith('audio/') && !mime.startsWith('video/'),
  );
  if (inputModalities.includes('document') && !hasDocument) aligned.add('application/pdf');

  return Array.from(aligned);
}

/** 全量编辑按选择替换；单模型编辑只替换目标，兄弟绑定原样交给后端同步以保留路由和策略。 */
export function resolveProviderBindingsForSave(
  providerId: string,
  submittedBindings: ProviderModelBinding[],
  currentBindings: ProviderModelBinding[],
  editingSingleModel: ProviderModelBinding | null,
): ProviderModelBinding[] {
  if (!editingSingleModel) return submittedBindings;

  const providerBindings = currentBindings.filter((binding) => binding.provider_config_id === providerId);
  const updated = submittedBindings.find((binding) =>
    binding.binding_id === editingSingleModel.binding_id &&
    binding.provider_config_id === providerId &&
    binding.provider_model_id === editingSingleModel.provider_model_id,
  );
  if (editingSingleModel.provider_config_id !== providerId || !updated ||
    !providerBindings.some((binding) => binding.binding_id === editingSingleModel.binding_id)) {
    throw new Error('待编辑模型不存在或编辑结果不匹配，请关闭编辑器后重试');
  }

  return providerBindings.map((binding) =>
    binding.binding_id === editingSingleModel.binding_id ? updated : binding,
  );
}

/** 编辑器配置项 → 最终绑定。 */
export function buildFinalProviderModelBindings(
  fetchedModelConfigs: CatalogModelConfig[],
  selectedModelIds: string[],
  initialModels: ProviderModelBinding[],
  providerId: string,
  protocol: ProviderProtocol,
): ProviderModelBinding[] {
  const selectedSet = new Set(selectedModelIds);

  return fetchedModelConfigs
    .filter((config) => selectedSet.has(config.id))
    .map((config) => {
      const existing = initialModels.find(
        (model) => model.provider_config_id === providerId && model.provider_model_id === config.id,
      );
      const bindingId = existing?.binding_id ?? createBindingId();
      const inputModalities = draftInputs(config);
      const inputMimeTypes = normalizeAlignedInputMimeTypes(config.inputMimeTypes, inputModalities);
      const outputModalities = normalizedModalities(config.outputModalities);
      const effectiveRoles = compatibleRoles(config.roles, outputModalities, config.isImageGeneration);
      if (!outputModalities.length) {
        if (effectiveRoles.includes('agent')) outputModalities.push('text');
        if (effectiveRoles.includes('image_generation')) outputModalities.push('image');
      }

      return {
        binding_id: bindingId,
        provider_config_id: providerId,
        provider_model_id: config.id,
        canonical_model_id: existing?.canonical_model_id ?? null,
        provider_vendor: config.vendor ?? existing?.provider_vendor ?? '',
        display_name: config.name,
        identity_resolution: existing?.identity_resolution ?? {
          status: 'unresolved',
          source: 'user_configured',
          confidence: 'unknown',
        },
        source: 'byok',
        capabilities: {
          roles: effectiveRoles,
          input_modalities: inputModalities,
          output_modalities: outputModalities,
          tools: config.isTools,
          input_mime_types: inputMimeTypes,
          reasoning: draftToReasoningCapability(config.reasoningDraft, protocol, config.outputTokenLimit ?? null),
        },
        token_limits: {
          context_window: config.inputTokenLimit ?? undefined,
          context_window_source: config.inputTokenLimitSource,
          input_token_limit: config.inputTokenLimit ?? undefined,
          input_token_limit_source: config.inputTokenLimitSource,
          output_token_limit: config.outputTokenLimit ?? undefined,
          output_token_limit_source: config.outputTokenLimitSource,
        },
        compression_policy: config.compressionPolicy ?? existing?.compression_policy ?? undefined,
        tokenizer: existing?.tokenizer ?? null,
        enabled: existing?.enabled ?? true,
      } satisfies ProviderModelBinding;
    });
}
