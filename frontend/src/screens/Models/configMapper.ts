import { createBindingId } from './providerUtils';
import { normalizeLimitSource } from './policyUtils';
import {
  customMapping,
  encodeReasoningLevels,
  parseReasoningLevels,
  REASONING_LEVEL_ORDER,
  resolveMapping,
} from './reasoningSupport';
import type {
  CatalogModelConfig,
  ModelModality,
  ProviderModelBinding,
  ProviderProtocol,
  ReasoningConfigDraft,
  ReasoningLevel,
  TokenLimitSourceId,
} from './types';
import type { ReasoningCapability } from '../../mygo';

/**
 * Provider 模型目录与配置项的双向转换映射器（1:1 对齐 CMP `ProviderModelConfigMapper.kt`）。
 */

/** 从绑定推导草稿（1:1 对齐 CMP `ReasoningConfigDraft.fromCapabilities`）。 */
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

/** 绑定 → 编辑器配置项（1:1 对齐 CMP `toCatalogModelConfig`）。 */
export function toCatalogModelConfig(model: ProviderModelBinding): CatalogModelConfig {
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
    isVision: model.capabilities?.input_modalities?.includes('image') ?? false,
    inputModalities: model.capabilities?.input_modalities ?? [],
    outputModalities: model.capabilities?.output_modalities ?? [],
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

/** 重新发现时只保护用户明确配置及无法溯源的旧值。 */
export function mergeDiscoveredTokenLimit(
  existingValue: number | null | undefined,
  existingSource: string | null | undefined,
  discoveredValue: number | null | undefined,
): { value: number | null; source: TokenLimitSourceId } {
  const source = normalizeLimitSource(existingSource);
  if (existingValue != null && (source === 'configured' || source === 'unknown')) {
    return { value: existingValue, source };
  }
  if (typeof discoveredValue === 'number' && Number.isFinite(discoveredValue) && discoveredValue > 0) {
    return { value: discoveredValue, source: 'catalog' };
  }
  return { value: existingValue ?? null, source: existingValue != null ? source : 'unknown' };
}

/** 依据已有绑定生成手工配置列表（1:1 对齐 CMP `createManualCatalogConfigs`）。 */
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

/** 远端探测到的模型信息（对齐 CMP `DiscoveredModelInfo` 的消费子集，同时兼容后端下发的 snake_case 字段）。 */
export interface DiscoveredModelInfo {
  id: string;
  displayName?: string | null;
  display_name?: string | null;
  vendor?: string | null;
  context_window?: number | null;
  max_tokens?: number | null;
  inputTokenLimit?: number | null;
  input_token_limit?: number | null;
  inputTokenLimitSource?: TokenLimitSourceId | null;
  outputTokenLimit?: number | null;
  output_token_limit?: number | null;
  outputTokenLimitSource?: TokenLimitSourceId | null;
  supportsVision?: boolean | null;
  supports_vision?: boolean | null;
  supportsTools?: boolean | null;
  supports_tools?: boolean | null;
  supportsReasoning?: boolean | null;
  supports_reasoning?: boolean | null;
  defaultReasoningLevel?: string | null;
  default_reasoning_level?: string | null;
  supportedReasoningLevels?: string[] | null;
  supported_reasoning_levels?: string[] | null;
  thinkingBudget?: number | null;
  thinking_budget?: number | null;
  minThinkingBudget?: number | null;
  min_thinking_budget?: number | null;
  reasoningMappings?: Record<string, unknown> | null;
  reasoning_mappings?: Record<string, unknown> | null;
  inputModalities?: string[] | null;
  input_modalities?: string[] | null;
  outputModalities?: string[] | null;
  output_modalities?: string[] | null;
  inputMimeTypes?: string[] | null;
  roles?: string[] | null;
  isImageGeneration?: boolean | null;
  compressionPolicy?: ProviderModelBinding['compression_policy'];
}

const DISCOVERED_LEVEL_MAP: Record<string, ReasoningLevel> = {
  low: 'LOW',
  medium: 'MEDIUM',
  high: 'HIGH',
  x_high: 'X_HIGH',
  xhigh: 'X_HIGH',
  max: 'MAX',
  adaptive: 'ADAPTIVE',
};

/** 从上游发现的模型信息推导推理草稿与映射表。 */
export function buildDiscoveredReasoningDraft(
  discovered?: DiscoveredModelInfo | null,
  isImageGeneration = false,
): {
  reasoningMappings: Partial<Record<ReasoningLevel, { kind: string; value?: unknown }>>;
  reasoningDraft: ReasoningConfigDraft;
} {
  const rawMappings = discovered?.reasoningMappings ?? discovered?.reasoning_mappings ?? null;
  const reasoningMappings = parseReasoningLevels(rawMappings);
  const rawLevels = discovered?.supportedReasoningLevels ?? discovered?.supported_reasoning_levels ?? [];
  const levels = Array.from(
    new Set(
      rawLevels
        .map((raw) => DISCOVERED_LEVEL_MAP[raw.toLowerCase()])
        .filter((level): level is ReasoningLevel => Boolean(level)),
    ),
  ).sort((a, b) => REASONING_LEVEL_ORDER.indexOf(a) - REASONING_LEVEL_ORDER.indexOf(b));

  const thinkingBudget = discovered?.thinkingBudget ?? discovered?.thinking_budget ?? null;
  const minThinkingBudget = discovered?.minThinkingBudget ?? discovered?.min_thinking_budget ?? null;
  const supportsReasoning =
    (discovered?.supportsReasoning ?? discovered?.supports_reasoning ?? false) ||
    levels.length > 0 ||
    thinkingBudget !== null ||
    minThinkingBudget !== null;

  if (supportsReasoning && !isImageGeneration) {
    return {
      reasoningMappings,
      reasoningDraft: {
        enabled: true,
        levels: levels.length > 0 ? levels : ['LOW', 'MEDIUM', 'HIGH'],
        customValue: null,
        thinkingBudget,
        minThinkingBudget,
        mappings: reasoningMappings,
      },
    };
  }

  return {
    reasoningMappings: {},
    reasoningDraft: {
      enabled: false,
      levels: [],
      customValue: null,
      thinkingBudget: null,
      minThinkingBudget: null,
      mappings: {},
    },
  };
}

/** 合并远端探测结果与既有配置（1:1 对齐 CMP `mergeDiscoveredCatalogConfigs`）。 */
export function mergeDiscoveredCatalogConfigs(
  discoveredList: DiscoveredModelInfo[],
  initialModels: ProviderModelBinding[],
): CatalogModelConfig[] {
  const discoveredMap = new Map(discoveredList.map((item) => [item.id, item]));
  const existingMap = new Map(initialModels.map((item) => [item.provider_model_id, item]));
  const modelIds = Array.from(
    new Set([...discoveredList.map((item) => item.id), ...initialModels.map((item) => item.provider_model_id)]),
  );

  return modelIds.map((modelId) => {
    const existing = existingMap.get(modelId);
    const discovered = discoveredMap.get(modelId);
    const isUnavailable = !discoveredMap.has(modelId);

    const discoveredInputLimit =
      discovered?.inputTokenLimit ??
      discovered?.input_token_limit ??
      discovered?.context_window ??
      null;
    const discoveredOutputLimit =
      discovered?.outputTokenLimit ??
      discovered?.output_token_limit ??
      discovered?.max_tokens ??
      null;

    const existingInputIsContext = existing?.token_limits?.context_window != null;
    const input = mergeDiscoveredTokenLimit(
      existingInputIsContext ? existing?.token_limits?.context_window : existing?.token_limits?.input_token_limit,
      existingInputIsContext ? existing?.token_limits?.context_window_source : existing?.token_limits?.input_token_limit_source,
      discoveredInputLimit,
    );
    const output = mergeDiscoveredTokenLimit(
      existing?.token_limits?.output_token_limit,
      existing?.token_limits?.output_token_limit_source,
      discoveredOutputLimit,
    );
    const inputLimit = input.value;
    const inputSource = input.source;
    const outputLimit = output.value;
    const outputSource = output.source;

    const existingRoles = existing?.capabilities?.roles ?? [];
    const isImageGeneration = existing
      ? existingRoles.includes('image_generation') && !existingRoles.includes('agent')
      : discovered?.isImageGeneration ?? false;

    const discoveredVision = discovered?.supportsVision ?? discovered?.supports_vision;
    const isVision = existing
      ? existing.capabilities?.input_modalities?.includes('image') ?? false
      : discoveredVision ?? !isImageGeneration;

    const discoveredInputModalities = discovered?.inputModalities ?? discovered?.input_modalities ?? [];
    const baseInputModalities =
      existing?.capabilities?.input_modalities?.length
        ? existing.capabilities.input_modalities
        : discoveredInputModalities;
    const inputModalities = Array.from(
      new Set([
        ...(isVision && !isImageGeneration && !baseInputModalities.includes('image')
          ? [...baseInputModalities, 'image' as ModelModality]
          : baseInputModalities),
        'text' as ModelModality,
      ]),
    );

    const baseMimeTypes = existing?.capabilities?.input_mime_types?.length
      ? existing.capabilities.input_mime_types
      : discovered?.inputMimeTypes ?? [];
    const inputMimeTypes =
      isVision && !isImageGeneration && !baseMimeTypes.some((mime) => mime.toLowerCase().startsWith('image/'))
        ? [...baseMimeTypes, 'image/png', 'image/jpeg', 'image/webp']
        : baseMimeTypes;

    const discoveredOutputModalities = discovered?.outputModalities ?? discovered?.output_modalities ?? [];
    const outputModalities = existing?.capabilities?.output_modalities?.length
      ? existing.capabilities.output_modalities
      : discoveredOutputModalities;
    const roles = existingRoles.length ? existingRoles : discovered?.roles ?? [];

    const compressionPolicy = existing?.compression_policy
      ? existing.compression_policy
      : discovered?.compressionPolicy &&
          (inputLimit === null || discovered.compressionPolicy.max_token_limit <= inputLimit) &&
          (outputLimit === null || discovered.compressionPolicy.max_output_tokens <= outputLimit)
        ? discovered.compressionPolicy
        : null;

    const discoveredTools = discovered?.supportsTools ?? discovered?.supports_tools;
    const isTools = existing ? existing.capabilities?.tools ?? false : discoveredTools ?? true;

    const discoveredReasoning = buildDiscoveredReasoningDraft(discovered, isImageGeneration);
    let reasoningMappings = discoveredReasoning.reasoningMappings;
    let reasoningDraft = discoveredReasoning.reasoningDraft;
    if (existing) {
      const existingDraft = draftFromCapabilities(existing);
      // 若存量绑定已有显式推理配置，则优先沿用存量；若存量未配置推理而本次探测发现支持推理，则补齐探测到的推理档位
      if (existingDraft.configuredSupported !== null || existingDraft.enabled) {
        reasoningDraft =
          existingDraft.enabled && existingDraft.levels.length === 0 && discoveredReasoning.reasoningDraft.levels.length > 0
            ? {
                ...existingDraft,
                levels: discoveredReasoning.reasoningDraft.levels,
                mappings: { ...discoveredReasoning.reasoningMappings, ...existingDraft.mappings },
              }
            : existingDraft;
        reasoningMappings = reasoningDraft.mappings;
      }
    }

    const discoveredDisplayName = (discovered?.displayName ?? discovered?.display_name)?.trim();
    return {
      id: modelId,
      name: existing?.display_name?.trim() ? existing.display_name : discoveredDisplayName || modelId,
      vendor: existing?.provider_vendor ?? discovered?.vendor ?? null,
      inputTokenLimit: inputLimit,
      inputTokenLimitSource: inputSource,
      outputTokenLimit: outputLimit,
      outputTokenLimitSource: outputSource,
      isVision,
      inputModalities,
      outputModalities,
      inputMimeTypes,
      roles,
      isImageGeneration,
      compressionPolicy,
      reasoningMappings,
      isReasoning: reasoningDraft.enabled,
      reasoningDraft,
      isTools,
      isUnavailable,
    };
  });
}

/** 草稿 → 后端 capabilities.reasoning（1:1 对齐 CMP `ReasoningConfigDraft.toCapability`）。 */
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

/** 输入 MIME 与模态对齐（1:1 对齐 CMP `normalizeAlignedInputMimeTypes`）。 */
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

/** 编辑器配置项 → 最终绑定（1:1 对齐 CMP `buildFinalProviderModelBindings`）。 */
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
      const useDefaultImageCapabilities = config.isImageGeneration && !existing;

      const inputModalities = useDefaultImageCapabilities
        ? ['text']
        : Array.from(
            new Set([
              ...config.inputModalities,
              'text',
              ...(config.isVision ? ['image'] : []),
            ]),
          ).filter((modality) => (modality === 'image' ? config.isVision : true));

      const inputMimeTypes = useDefaultImageCapabilities
        ? []
        : normalizeAlignedInputMimeTypes(config.inputMimeTypes, inputModalities);

      const effectiveRoles = useDefaultImageCapabilities
        ? ['image_generation']
        : config.roles.filter((role) => role === 'agent' || role === 'image_generation').length > 0
          ? config.roles.filter((role) => role === 'agent' || role === 'image_generation')
          : [config.isImageGeneration ? 'image_generation' : 'agent'];

      const effectiveOutputModalities: string[] = [];
      if (effectiveRoles.includes('agent')) effectiveOutputModalities.push('text');
      if (effectiveRoles.includes('image_generation')) effectiveOutputModalities.push('image');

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
          output_modalities: effectiveOutputModalities,
          tools: useDefaultImageCapabilities ? false : config.isTools,
          input_mime_types: inputMimeTypes,
          reasoning: useDefaultImageCapabilities
            ? { supported: false }
            : draftToReasoningCapability(config.reasoningDraft, protocol, config.outputTokenLimit ?? null),
        },
        token_limits: {
          context_window: useDefaultImageCapabilities ? undefined : config.inputTokenLimit ?? undefined,
          context_window_source: useDefaultImageCapabilities
            ? 'unknown'
            : config.inputTokenLimitSource,
          input_token_limit: useDefaultImageCapabilities ? undefined : config.inputTokenLimit ?? undefined,
          input_token_limit_source: useDefaultImageCapabilities
            ? 'unknown'
            : config.inputTokenLimitSource,
          output_token_limit: useDefaultImageCapabilities ? undefined : config.outputTokenLimit ?? undefined,
          output_token_limit_source: useDefaultImageCapabilities
            ? 'unknown'
            : config.outputTokenLimitSource,
        },
        compression_policy: useDefaultImageCapabilities
          ? undefined
          : config.compressionPolicy ?? existing?.compression_policy ?? undefined,
        tokenizer: existing?.tokenizer ?? null,
        enabled: existing?.enabled ?? true,
      } satisfies ProviderModelBinding;
    });
}

/** 新建手工模型的默认配置（1:1 对齐 CMP `ManualAddModelDialog` 的 onConfirm 分支）。 */
export function createManualCatalogModel(
  id: string,
  name: string,
  vendor: string,
): CatalogModelConfig {
  return {
    id,
    name: name.trim() !== '' ? name.trim() : id,
    vendor: vendor.trim() !== '' ? vendor.trim() : null,
    inputTokenLimit: 131_072,
    inputTokenLimitSource: 'configured',
    outputTokenLimit: 4_096,
    outputTokenLimitSource: 'configured',
    isVision: true,
    inputModalities: ['text', 'image'],
    outputModalities: ['text'],
    inputMimeTypes: ['image/png', 'image/jpeg', 'image/webp'],
    roles: [],
    isImageGeneration: false,
    compressionPolicy: null,
    reasoningMappings: {},
    isReasoning: false,
    reasoningDraft: {
      enabled: false,
      levels: [],
      customValue: null,
      thinkingBudget: null,
      minThinkingBudget: null,
      mappings: {},
    },
    isTools: true,
    isUnavailable: false,
  };
}

export interface ParsedServiceAccountJson {
  clientEmail: string;
  projectId: string;
}

/** 仅在客户端解析拖入的服务账号 JSON 摘要，不在表单中明文回显私钥。 */
export function parseServiceAccountJson(raw: string): ParsedServiceAccountJson | null {
  const trimmed = raw.trim();
  if (!trimmed.startsWith('{')) return null;
  try {
    const parsed = JSON.parse(trimmed) as {
      type?: unknown;
      client_email?: unknown;
      private_key?: unknown;
      project_id?: unknown;
    };
    if (
      parsed.type !== 'service_account' ||
      typeof parsed.client_email !== 'string' ||
      !parsed.client_email.trim() ||
      typeof parsed.private_key !== 'string' ||
      !parsed.private_key.trim()
    ) {
      return null;
    }
    return {
      clientEmail: parsed.client_email.trim(),
      projectId: typeof parsed.project_id === 'string' ? parsed.project_id.trim() : '',
    };
  } catch {
    return null;
  }
}

/** 按协议给出供应商展示名（用于模型卡片副标题）。 */
export function vendorLabelOf(protocol: ProviderProtocol): string {
  switch (protocol) {
    case 'anthropic_messages':
      return 'Anthropic';
    case 'gemini_generate_content':
      return 'Google';
    case 'openai_responses':
    case 'openai_chat_completions':
    default:
      return 'OpenAI';
  }
}

/** 合并上游探测到的模型与编辑器现有模型草稿，保留手工配额与本地模型。 */
export function mergeDiscoveredCatalogModels(
  discovered: DiscoveredModelInfo[],
  existingConfigs: CatalogModelConfig[],
  protocol: ProviderProtocol,
): { models: CatalogModelConfig[]; preservedCount: number } {
  const vendor = vendorLabelOf(protocol);
  const existingById = new Map(existingConfigs.map((config) => [config.id, config]));
  const discoveredModels = discovered.map((item) => {
    const discoveredReasoning = buildDiscoveredReasoningDraft(item, false);
    const prior = existingById.get(item.id);
    const discoveredInput = item.input_token_limit ?? item.inputTokenLimit ?? item.context_window ?? null;
    const discoveredOutput = item.output_token_limit ?? item.outputTokenLimit ?? item.max_tokens ?? null;
    if (prior) {
      existingById.delete(item.id);
      const input = mergeDiscoveredTokenLimit(
        prior.inputTokenLimit,
        prior.inputTokenLimitSource,
        discoveredInput,
      );
      const output = mergeDiscoveredTokenLimit(
        prior.outputTokenLimit,
        prior.outputTokenLimitSource,
        discoveredOutput,
      );
      const updatedPrior = {
        ...prior,
        inputTokenLimit: input.value,
        inputTokenLimitSource: input.source,
        outputTokenLimit: output.value,
        outputTokenLimitSource: output.source,
      };
      // 若存量绑定未显式配置过推理（或仅开启推理但缺失具体档位），则用上游探测到的推理配置补齐
      if (
        (!prior.reasoningDraft.enabled &&
          prior.reasoningDraft.configuredSupported === null &&
          discoveredReasoning.reasoningDraft.enabled) ||
        (prior.reasoningDraft.enabled &&
          prior.reasoningDraft.levels.length === 0 &&
          discoveredReasoning.reasoningDraft.levels.length > 0)
      ) {
        return {
          ...updatedPrior,
          isReasoning: true,
          reasoningMappings: {
            ...discoveredReasoning.reasoningMappings,
            ...prior.reasoningMappings,
          },
          reasoningDraft: {
            ...prior.reasoningDraft,
            enabled: true,
            levels:
              prior.reasoningDraft.levels.length > 0
                ? prior.reasoningDraft.levels
                : discoveredReasoning.reasoningDraft.levels,
            thinkingBudget:
              prior.reasoningDraft.thinkingBudget ?? discoveredReasoning.reasoningDraft.thinkingBudget,
            minThinkingBudget:
              prior.reasoningDraft.minThinkingBudget ?? discoveredReasoning.reasoningDraft.minThinkingBudget,
            mappings: {
              ...discoveredReasoning.reasoningMappings,
              ...prior.reasoningDraft.mappings,
            },
          },
        };
      }
      return updatedPrior;
    }
    const displayName = (item.display_name ?? item.displayName)?.trim() || item.id;
    const base = createManualCatalogModel(item.id, displayName, item.vendor || vendor);
    const input = mergeDiscoveredTokenLimit(null, null, discoveredInput);
    const output = mergeDiscoveredTokenLimit(null, null, discoveredOutput);
    const isVision = item.supports_vision ?? item.supportsVision ?? base.isVision;
    const rawInputModalities =
      item.input_modalities && item.input_modalities.length > 0
        ? item.input_modalities
        : item.inputModalities && item.inputModalities.length > 0
          ? item.inputModalities
          : base.inputModalities;
    const inputModalities = Array.from(
      new Set([
        ...rawInputModalities.filter((modality) => (modality === 'image' ? isVision : true)),
        ...(isVision ? ['image'] : []),
        'text',
      ]),
    );
    const rawOutputModalities =
      item.output_modalities && item.output_modalities.length > 0
        ? item.output_modalities
        : item.outputModalities && item.outputModalities.length > 0
          ? item.outputModalities
          : base.outputModalities;
    return {
      ...base,
      inputTokenLimit: input.value,
      inputTokenLimitSource: input.source,
      outputTokenLimit: output.value,
      outputTokenLimitSource: output.source,
      isVision,
      isTools: item.supports_tools ?? item.supportsTools ?? base.isTools,
      isReasoning: discoveredReasoning.reasoningDraft.enabled,
      reasoningMappings: discoveredReasoning.reasoningMappings,
      reasoningDraft: discoveredReasoning.reasoningDraft,
      inputModalities,
      outputModalities: rawOutputModalities,
    } as CatalogModelConfig;
  });

  const preservedModels = Array.from(existingById.values());
  return {
    models: [...discoveredModels, ...preservedModels],
    preservedCount: preservedModels.length,
  };
}
